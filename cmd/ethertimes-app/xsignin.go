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

// xSigning is the sign-in to X under way, one at a time. A test hands in
// its own X, listener and browser.
type xSigning struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	// x, listen and open stand in for X, the callback's address and the
	// browser when a test sets them.
	x      *x.X
	listen func() (net.Listener, error)
	open   func(string) error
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
// the user back, the sign-in was called off with CancelConnectX, or no
// answer came within ten minutes.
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
	s.xSign.cancel = cancel
	s.xSign.mu.Unlock()
	defer func() {
		s.xSign.mu.Lock()
		s.xSign.cancel = nil
		s.xSign.mu.Unlock()
	}()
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
		theLog.line(zerolog.WarnLevel, "keys").Err(err).Msg("X was not connected")
		return err
	}
	if err := s.store.keys.Keep(keys.XPosting, saved.Text()); err != nil {
		return err
	}
	theLog.line(zerolog.InfoLevel, "keys").Msg("X was connected")
	return nil
}

// CancelConnectX calls off the sign-in to X under way, if there is one.
func (s *EtherTimes) CancelConnectX() {
	s.xSign.mu.Lock()
	defer s.xSign.mu.Unlock()
	if s.xSign.cancel != nil {
		s.xSign.cancel()
	}
}

// xAccount is the account the kept sign-in to X posts as, "" for none.
func (s *EtherTimes) xAccount() string {
	raw, err := s.store.keys.Get(keys.XPosting)
	if err != nil {
		return ""
	}
	saved, err := x.ReadSaved(raw)
	if err != nil {
		return ""
	}
	return saved.Account
}
