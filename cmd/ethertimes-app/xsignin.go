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
	"ethertimes/internal/publish/farcaster"
	"ethertimes/internal/publish/x"
	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	xsource "ethertimes/internal/sources/x"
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
	// background stands in for a goroutine in a test, see shareAfter.
	background func(func())
	// posting is the briefs whose threads are being posted now.
	posting posting
}

// posting is the briefs whose threads are being posted now, each by one
// Share at a time, see startPosting, apart from the sign-in's lock.
type posting struct {
	mu  sync.Mutex
	ids map[string]bool
}

// start marks the brief id as posting, and says false when it was.
func (p *posting) start(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ids[id] {
		return false
	}
	if p.ids == nil {
		p.ids = map[string]bool{}
	}
	p.ids[id] = true
	return true
}

// end takes the mark off the brief id.
func (p *posting) end(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.ids, id)
}

// on says whether the brief id is posting.
func (p *posting) on(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ids[id]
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
// open meanwhile. No clientID is the one of the sign-in kept, for
// Connect pressed on an account connected before the app read bookmarks,
// see KeyState.Again.
func (s *EtherTimes) ConnectX(clientID string) error {
	if saved, err := s.xSaved(); clientID == "" && err == nil {
		clientID = saved.ClientID
	}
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
	// What X takes holds the brief from now on, see Review.OnX.
	s.storiesChanged()
	s.lookAtSetup()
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

// xSaved is the sign-in to X kept.
func (s *EtherTimes) xSaved() (x.Saved, error) {
	raw, err := s.store.keys.Get(keys.XPosting)
	if err != nil {
		return x.Saved{}, err
	}
	return x.ReadSaved(raw)
}

// xOwner is the account whose bookmarks a Collect reads, with a token
// from the app's one session, see xPosting. A sign-in from before 22
// December 2026 may not read them and says what to do, and posts on.
func (s *EtherTimes) xOwner(ctx context.Context) (xsource.Owner, error) {
	saved, err := s.xSaved()
	if errors.Is(err, keys.ErrNoKey) {
		return xsource.Owner{}, xsource.NotConnected
	}
	if err != nil {
		return xsource.Owner{}, err
	}
	if !saved.ReadsBookmarks() {
		return xsource.Owner{}, sources.NotAsked("Press Connect on X account in Settings once more, and the posts you bookmark go into the brief")
	}
	token, err := s.xPosting().Token(ctx)
	return xsource.Owner{User: saved.User, Token: token}, err
}

// xAuthors is the accounts on X the sources name, so a Collect pays for
// none of them again when a post of theirs is bookmarked.
func (s *EtherTimes) xAuthors() (authors map[string]xsource.Author) {
	s.store.data.Read(func(d *istore.Data) { authors = xsource.AuthorsOf(d.Sources) })
	return authors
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
	s.storiesChanged()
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
// Publish tells the brief as a thread once its email went out, or with
// no email when no place that emails is on: X once
// it is connected, and Farcaster once its key and signer are saved,
// each switched on under Publish to in Settings.
func (s *EtherTimes) networks() []publish.Network {
	var out []publish.Network
	if s.xOn() {
		out = append(out, s.xPosting())
	}
	if s.farcasterOn() {
		out = append(out, s.theFarcaster())
	}
	return out
}

// xOn says X is switched on under Publish to and connected.
func (s *EtherTimes) xOn() bool {
	var on bool
	s.store.data.Read(func(d *istore.Data) { on = d.On(istore.PublishX) })
	if !on {
		return false
	}
	_, err := s.xSaved()
	return err == nil
}

// shareAfter posts the threads of the brief b, which Publish just sent,
// once its email went out or at once with no email, see publish.Share. Only a brief sent now is
// posted by itself: one scheduled keeps its thread for Post the rest, by
// hand, since nothing runs on a timer, as Tim chose on 18 December 2026.
func (s *EtherTimes) shareAfter(b istore.Brief) {
	if !unposted(b) || s.publisher().Shareable(b.ID) != nil {
		return
	}
	s.startPosting(b.ID)
}

// unposted says whether a thread of b still has a post to make.
func unposted(b istore.Brief) bool {
	return slices.ContainsFunc(b.Threads, func(t istore.Thread) bool { return !t.Posted() })
}

// PostAgain posts what is left of the threads of the brief shown, once
// its email is on its way or out: a thread that stopped, or one of a
// brief scheduled, which is never posted by itself. Each post is posted
// once, see publish.Share. It gives the preview at once, saying it is
// posting, and the window is told each post as it goes.
func (s *EtherTimes) PostAgain() (review.Preview, error) {
	id := s.shown()
	if id == "" {
		return review.Preview{}, errors.New("there is no brief yet")
	}
	if err := s.publisher().Shareable(id); err != nil {
		return review.Preview{}, err
	}
	b, err := s.store.data.Brief(id)
	if err != nil {
		return review.Preview{}, err
	}
	if !unposted(b) {
		return review.Preview{}, errors.New("every post of the brief's thread is out")
	}
	s.startPosting(id)
	return s.previewOf(id)
}

// RewordPost gives the post the thread of the brief id on network, as
// people name it, stopped at the words text, typed in the panel of the
// preview's head, see publish.Reword, and gives the preview with them.
func (s *EtherTimes) RewordPost(id, network, text string) (review.Preview, error) {
	if s.xSign.posting.on(id) {
		return review.Preview{}, publish.ErrPosting
	}
	b, err := s.store.data.Brief(id)
	if err != nil {
		return review.Preview{}, err
	}
	i := slices.IndexFunc(b.Threads, func(t istore.Thread) bool { return istore.NetworkTitle(t.Network) == network })
	if i < 0 {
		return review.Preview{}, fmt.Errorf("the brief has no thread on %s", network)
	}
	if err := s.publisher().Reword(id, b.Threads[i].Network, text); err != nil {
		return review.Preview{}, err
	}
	return s.previewOf(id)
}

// startPosting marks the brief id as posting and posts its threads in the
// background, unless they are posting already.
func (s *EtherTimes) startPosting(id string) {
	if s.xSign.posting.start(id) {
		s.background(func() { s.share(id) })
	}
}

// previewOf is the preview of the brief id, its threads saying whether
// they are posting now. A thread left to post shows only once it may be
// posted, see publish.Shareable, which reads the log, so only then.
func (s *EtherTimes) previewOf(id string) (review.Preview, error) {
	p, err := s.review.Preview(id)
	if err != nil {
		return p, err
	}
	p.Places.Farcaster = p.Places.Farcaster && s.farcasterOn()
	p.Test = s.tested.of(id)
	if slices.ContainsFunc(p.Threads, func(t review.PreviewThread) bool {
		return slices.ContainsFunc(t.Posts, func(post review.PreviewPost) bool { return !post.Posted })
	}) && s.publisher().Shareable(id) != nil {
		p.Threads = []review.PreviewThread{}
	}
	if s.xSign.posting.on(id) {
		for i := range p.Threads {
			p.Threads[i].Posting = slices.ContainsFunc(p.Threads[i].Posts, func(post review.PreviewPost) bool { return !post.Posted })
		}
	}
	// The page of each thread's first post, which the review names in
	// the brief's order of threads, every one or none.
	if b, err := s.store.data.Brief(id); err == nil && len(b.Threads) == len(p.Threads) {
		for i, t := range b.Threads {
			p.Threads[i].Link = threadLink(t)
		}
	}
	return p, nil
}

// threadLink is the page of the first post of t, where its thread
// starts, as its network makes it, x.Link or farcaster.Link, "" until
// it is out, whether or not the network is switched on now.
func threadLink(t istore.Thread) string {
	if len(t.Posts) == 0 {
		return ""
	}
	switch t.Network {
	case istore.PaidX:
		return x.Link(t.Posts[0].ID)
	case istore.NetworkFarcaster:
		return farcaster.Link(t.Posts[0].ID)
	}
	return ""
}

// background runs fn on a goroutine of its own, or as a test hands it.
func (s *EtherTimes) background(fn func()) {
	if s.xSign.background != nil {
		s.xSign.background(fn)
		return
	}
	// No recover: share and checkWords, which it runs, have their own.
	go fn()
}

// share posts the threads of the brief id, behind a recover, since it
// reaches out to the web, and then tells the window how they stand.
func (s *EtherTimes) share(id string) {
	ctx, timing := startTimed(context.Background(), jobPost, false)
	defer func() {
		if v := recover(); v != nil {
			timing.End(failedWith("stopped unexpectedly"))
			theLog.line(zerolog.ErrorLevel, "brief").Str("stack", string(debug.Stack())).Msgf("posting the brief's thread stopped unexpectedly: %v", v)
		}
		s.xSign.posting.end(id)
		s.previewChanged(id)
	}()
	b, err := s.publisher().Share(ctx, id)
	timing.End(err)
	switch {
	case err != nil:
		theLog.line(zerolog.WarnLevel, "brief").Err(err).Msg("the brief's thread was not posted whole")
	case len(b.Threads) > 0:
		theLog.line(zerolog.InfoLevel, "brief").Int("threads", len(b.Threads)).Msg("the brief's thread was posted")
	}
	s.storiesChanged()
}
