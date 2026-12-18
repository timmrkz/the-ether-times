package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/keys"
	"ethertimes/internal/publish"
	"ethertimes/internal/publish/x"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
)

// Connecting X in Settings: the user pastes the OAuth 2.0 Client ID of
// their app in console.x.com and presses Connect, X's page opens in the
// browser profile links open in, they let the app post, and X sends them
// back to the app, which keeps the sign-in in the key file of
// keys.XPosting. See docs/decisions/2026-12-18-each-brief-a-thread-on-x.md.

// xWaits is how long a sign-in waits for X to send the user back, long
// enough to sign in to X first, short enough that a tab closed unanswered
// does not hold the callback's address for the rest of the day.
const xWaits = 10 * time.Minute

// xSigning is the sign-in to X under way, one at a time, and why the
// last one failed, which the row of X says until the next Connect or a
// restart. A test hands in its own X, listener and browser.
type xSigning struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	failed string
	// x, listen and open stand in for X, the callback's address and the
	// browser when a test sets them.
	x      *x.X
	listen func() (net.Listener, error)
	open   func(string) error
	// poster is X in the account's name, made once, see xPosting.
	once   sync.Once
	poster *x.X
	// background and sleepUntil stand in for a goroutine and the clock
	// in a test, see shareAfter.
	background func(func())
	sleepUntil func(time.Time)
}

// waiting says whether a sign-in waits for X, and why the last failed.
func (g *xSigning) waiting() (bool, string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cancel != nil, g.failed
}

// theX is X's API for a sign-in, through the client every source reads
// with.
func (s *EtherTimes) theX() *x.X {
	if s.xSign.x != nil {
		return s.xSign.x
	}
	return &x.X{Client: sources.Client()}
}

// ConnectX signs in to X with the app clientID and keeps the sign-in, so
// the brief can be posted in that account's name. It returns once X sent
// the user back, the sign-in was called off with CancelConnectX, which
// is no failure, or no answer came within ten minutes. Settings hears
// the keys event when the sign-in starts and when it ends, so the row
// of X says Connecting, and then how it went, on whatever screen was
// open meanwhile.
func (s *EtherTimes) ConnectX(clientID string) error {
	sign, err := x.NewSignIn(clientID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), xWaits) //nolint:forbidigo // how long a person may take to sign in to X
	defer cancel()
	s.xSign.mu.Lock()
	if s.xSign.cancel != nil {
		s.xSign.mu.Unlock()
		return errors.New("X is being connected already")
	}
	s.xSign.cancel, s.xSign.failed = cancel, ""
	s.xSign.mu.Unlock()
	keysEvent.to(s.tell, s.Keys())
	err = s.connectX(ctx, sign)
	s.xSign.mu.Lock()
	s.xSign.cancel = nil
	switch {
	case errors.Is(err, context.Canceled):
		err = nil
		theLog.line(zerolog.InfoLevel, "keys").Msg("the sign-in to X was called off")
	case err != nil:
		s.xSign.failed = err.Error()
		theLog.line(zerolog.WarnLevel, "keys").Err(err).Msg("X was not connected")
	default:
		theLog.line(zerolog.InfoLevel, "keys").Msg("X was connected")
	}
	s.xSign.mu.Unlock()
	keysEvent.to(s.tell, s.Keys())
	return err
}

// connectX is the sign-in itself, from the callback's address taken to
// the sign-in kept.
func (s *EtherTimes) connectX(ctx context.Context, sign x.SignIn) error {
	listen, open := s.xSign.listen, s.xSign.open
	if listen == nil {
		listen = func() (net.Listener, error) {
			u, _ := url.Parse(x.Callback)
			return net.Listen("tcp", u.Host)
		}
	}
	if open == nil {
		open = s.openWeb
	}
	ln, err := listen()
	if err != nil {
		return fmt.Errorf("another program holds the address X sends you back to, %s, so X cannot be connected now: %w", x.Callback, err)
	}
	saved, err := s.theX().Connect(ctx, sign, ln, open)
	if err != nil {
		return err
	}
	return s.store.keys.Keep(keys.XPosting, saved.Text())
}

// CancelConnectX calls off the sign-in to X under way, if there is one.
func (s *EtherTimes) CancelConnectX() {
	s.xSign.mu.Lock()
	defer s.xSign.mu.Unlock()
	if s.xSign.cancel != nil {
		s.xSign.cancel()
	}
}

// xAccount is the account the kept sign-in to X posts as, "" for none
// or for a sign-in the app cannot read, which is no sign-in.
func (s *EtherTimes) xAccount() string {
	saved, err := s.xSaved()
	if err != nil {
		return ""
	}
	return saved.Account
}

// xSaved is the sign-in to X kept.
func (s *EtherTimes) xSaved() (x.Saved, error) {
	raw, err := s.store.keys.Get(keys.XPosting)
	if err != nil {
		return x.Saved{}, err
	}
	return x.ReadSaved(raw)
}

// removeX removes the sign-in to X, tells Settings at once, and then
// tells X to take its tokens no more, so a copy left in a backup of the
// Mac posts nothing. X not answering leaves the sign-in removed here,
// and is only logged: what Remove promised, on this Mac, is done.
func (s *EtherTimes) removeX() error {
	saved, readErr := s.xSaved()
	if err := s.store.keys.Remove(keys.XPosting); err != nil {
		return err
	}
	keysEvent.to(s.tell, s.Keys())
	if readErr != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), xRevokeWaits) //nolint:forbidigo // how long Remove waits on X
	defer cancel()
	for _, token := range []string{saved.Refresh, saved.Access} {
		if token == "" {
			continue
		}
		if err := s.theX().Revoke(ctx, saved.ClientID, token); err != nil {
			theLog.line(zerolog.WarnLevel, "keys").Err(err).Msg("X was not told to take the removed sign-in no more")
			return nil
		}
	}
	theLog.line(zerolog.InfoLevel, "keys").Msg("X was told to take the removed sign-in no more")
	return nil
}

// xRevokeWaits is how long Remove waits for X to take back the tokens.
const xRevokeWaits = 20 * time.Second

// xPosting is X in the name of the account connected in Settings, with
// one x.Session for the whole app: X takes a refresh token once, so two
// sessions refreshing apart would sign the account out.
func (s *EtherTimes) xPosting() *x.X {
	s.xSign.once.Do(func() {
		poster := *s.theX()
		session := &x.Session{
			X:    s.theX(),
			Load: s.xSaved,
			Keep: func(saved x.Saved) error { return s.store.keys.Keep(keys.XPosting, saved.Text()) },
		}
		poster.Token = session.Token
		s.xSign.poster = &poster
	})
	return s.xSign.poster
}

// networks are the social networks the app is signed in to now, where
// Publish tells the brief as a thread once its email went out: X once
// it is connected in Settings.
func (s *EtherTimes) networks() []publish.Network {
	if _, err := s.xSaved(); err != nil {
		return nil
	}
	return []publish.Network{s.xPosting()}
}

// shareAfter posts the threads of the brief b, which Publish just sent
// or scheduled, once its email went out, see publish.Share: now for a
// brief sent now, and for one scheduled, once its send time came, by
// one wait Publish started, as Tim chose on 18 December 2026. A brief
// whose time came while the app was closed is posted by Post again, by
// hand, never by itself later.
func (s *EtherTimes) shareAfter(b istore.Brief) {
	if !slices.ContainsFunc(b.Threads, func(t istore.Thread) bool { return !t.Posted() }) {
		return
	}
	s.background(func() {
		if b.Step == istore.StepScheduled {
			s.waitSent(b.ID, b.SendAt)
		}
		s.share(b.ID)
	})
}

// sentLooks are how long after its send time a scheduled brief is
// looked for in Kit, one look after another, before its thread is left
// to Post again.
var sentLooks = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute}

// waitSent waits until Kit says the brief id, scheduled for at, went
// out, or its looks ran out.
func (s *EtherTimes) waitSent(id string, at time.Time) {
	for _, after := range sentLooks {
		s.sleepUntil(at.Add(after))
		b, err := s.publisher().Settle(context.Background(), id)
		if err == nil && (b.Step == istore.StepSent || b.Step == istore.StepSending) {
			return
		}
	}
}

// background runs fn on a goroutine of its own, or as a test hands it.
func (s *EtherTimes) background(fn func()) {
	if s.xSign.background != nil {
		s.xSign.background(fn)
		return
	}
	go fn()
}

// sleepUntil waits until at, or not at all in a test.
func (s *EtherTimes) sleepUntil(at time.Time) {
	if s.xSign.sleepUntil != nil {
		s.xSign.sleepUntil(at)
		return
	}
	time.Sleep(time.Until(at)) //nolint:forbidigo // a scheduled brief's send time, the one wait Publish starts
}

// share posts the threads of the brief id, behind a recover, since it
// reaches out to the web.
func (s *EtherTimes) share(id string) {
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "brief").Str("stack", string(debug.Stack())).Msgf("posting the brief's thread stopped unexpectedly: %v", v)
		}
	}()
	b, err := s.publisher().Share(context.Background(), id)
	switch {
	case err != nil:
		theLog.line(zerolog.WarnLevel, "brief").Err(err).Msg("the brief's thread was not posted whole")
	case len(b.Threads) > 0:
		theLog.line(zerolog.InfoLevel, "brief").Int("threads", len(b.Threads)).Msg("the brief's thread was posted")
	}
	s.storiesChanged()
}
