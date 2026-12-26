package x

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Saved is the sign-in to X as the app keeps it, in the key file of
// keys.XPosting: the app's Client ID, the pair of tokens and when the
// access token runs out, the account it posts as with its user ID, and
// what X lets it do. The last two are empty for a sign-in from before 22
// December 2026.
type Saved struct {
	ClientID string    `json:"client_id"`
	Access   string    `json:"access"`
	Refresh  string    `json:"refresh"`
	Expires  time.Time `json:"expires"`
	Account  string    `json:"account"`
	User     string    `json:"user,omitempty"`
	Scope    string    `json:"scope,omitempty"`
}

// ReadsBookmarks says whether the sign-in may read the account's
// bookmarks. One from before the app asked for it may not until X is
// connected again.
func (s Saved) ReadsBookmarks() bool {
	return s.User != "" && slices.Contains(strings.Fields(s.Scope), bookmarkRead)
}

// ReadSaved is a kept sign-in, read from what the key file holds.
func ReadSaved(raw string) (Saved, error) {
	var s Saved
	if err := json.Unmarshal([]byte(raw), &s); err != nil || !tokenLike.MatchString(s.ClientID) || !tokenLike.MatchString(s.Refresh) ||
		!handle.MatchString(s.Account) || (s.User != "" && !userID.MatchString(s.User)) || (s.Access != "" && !tokenLike.MatchString(s.Access)) {
		return Saved{}, ErrSignedOut
	}
	return s, nil
}

// Text is s as the key file keeps it.
func (s Saved) Text() string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

// Session gives the access token of the sign-in kept, refreshed when it
// runs out within a minute. X takes a refresh token once, so a refresh
// is made by one caller at a time, and the new pair is kept before the
// access token is used: a pair lost would sign the account out.
type Session struct {
	// X makes the refresh, at its token address.
	X *X
	// Load reads the kept sign-in, and Keep keeps a new one.
	Load func() (Saved, error)
	Keep func(Saved) error
	mu   sync.Mutex
}

// Token is the access token to call X with.
func (s *Session) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.Load()
	if err != nil {
		return "", err
	}
	if s.X.now().Add(time.Minute).Before(saved.Expires) && saved.Access != "" {
		return saved.Access, nil
	}
	// A Collect stopped by hand ends its calls. This one runs to its end,
	// within the client's own time: X takes the old token as it answers,
	// so an answer cut off would sign the account out.
	t, err := s.X.Refresh(context.WithoutCancel(ctx), saved.ClientID, saved.Refresh)
	if err != nil {
		return "", err
	}
	saved.Access, saved.Refresh, saved.Expires = t.Access, t.Refresh, t.Expires
	if err := s.Keep(saved); err != nil {
		return "", fmt.Errorf("X gave a new sign-in that could not be kept, so connect X again in Settings: %w", err)
	}
	return saved.Access, nil
}

func (x *X) now() time.Time {
	if x.Now != nil {
		return x.Now()
	}
	return time.Now()
}

// handle is an account's name on X, as X allows it.
var handle = regexp.MustCompile(`^[A-Za-z0-9_]{1,15}$`)

// userID is an account's number on X.
var userID = regexp.MustCompile(`^[0-9]{1,20}$`)

// Me is the name of the account the token is for, and its user ID.
func (x *X) Me(ctx context.Context) (name, user string, err error) {
	var me struct {
		Data *struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"data"`
	}
	if err := x.call(ctx, http.MethodGet, "/2/users/me", nil, nil, &me); err != nil {
		return "", "", err
	}
	if me.Data == nil || !handle.MatchString(me.Data.Username) || !userID.MatchString(me.Data.ID) {
		return "", "", errors.New("X did not say which account signed in")
	}
	return me.Data.Username, me.Data.ID, nil
}

// Connect signs in to X for s: it opens X's page with open, waits on ln
// for X to send the user back with this sign-in's answer, turns its code
// into tokens and reads which account signed in. It ends with ctx, so a
// sign-in nobody answers is called off: the error then wraps ctx's, so
// context.Canceled says it was called off by hand.
func (x *X) Connect(ctx context.Context, s SignIn, ln net.Listener, open func(string) error) (Saved, error) {
	answers := make(chan answer, 1)
	srv := &http.Server{Handler: backHandler(s, answers), ReadHeaderTimeout: 10 * time.Second}
	served := make(chan struct{})
	// No recover: the server holds a fault in a request to that request.
	go func() {
		defer close(served)
		_ = srv.Serve(ln)
	}()
	defer func() {
		_ = srv.Close()
		<-served
	}()
	if err := open(s.URL()); err != nil {
		return Saved{}, err
	}
	var code string
	select {
	case <-ctx.Done():
		return Saved{}, fmt.Errorf("X sent no answer, so X is not connected: %w", ctx.Err())
	case a := <-answers:
		if a.err != nil {
			return Saved{}, a.err
		}
		code = a.code
	}
	t, err := x.Exchange(ctx, s, code)
	if err != nil {
		return Saved{}, err
	}
	signed := *x
	signed.Token = func(context.Context) (string, error) { return t.Access, nil }
	account, user, err := signed.Me(ctx)
	if err != nil {
		return Saved{}, err
	}
	// X leaves the scopes out when it lets the app do all it asked.
	return Saved{ClientID: s.ClientID, Access: t.Access, Refresh: t.Refresh, Expires: t.Expires, Account: account, User: user, Scope: cmp.Or(t.Scope, Scopes)}, nil
}

// answer is what X sent the user back with: a code, or why there is none.
type answer struct {
	code string
	err  error
}

// backHandler serves Callback's path: the first answer carrying the
// sign-in's state is taken, and the browser told how it went, in a page
// of its own. Anything else is no answer of this sign-in's. The page is
// sent whole before the answer is handed on, since Connect closes the
// server once it has one.
func backHandler(s SignIn, answers chan<- answer) http.Handler {
	var once sync.Once
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/x" || r.URL.Query().Get("state") != s.State {
			http.NotFound(w, r)
			return
		}
		code, err := s.Code(r.URL)
		took := false
		once.Do(func() { took = true })
		says := "X is connected. You can close this tab and go back to The Ether Times."
		switch {
		case !took:
			says = "This sign-in was answered already. You can close this tab."
		case err != nil:
			says = "X is not connected: " + err.Error()
		}
		page := fmt.Sprintf("<!doctype html><meta charset=utf-8><title>The Ether Times</title><p style=\"font:16px -apple-system,sans-serif;margin:48px\">%s</p>\n", html.EscapeString(says))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.Header().Set("Content-Length", strconv.Itoa(len(page)))
		_, _ = io.WriteString(w, page)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		if took {
			answers <- answer{code, err}
		}
	})
}
