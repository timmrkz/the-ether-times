package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/keys"
	"ethertimes/internal/publish/x"
	"ethertimes/internal/sources"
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
