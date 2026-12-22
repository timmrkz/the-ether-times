package x

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// listen is the callback on a port of the test's own, since the real
// one, 47817, may be taken on the machine running the tests.
func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

// browser is the user's browser at X's page: it reads the page the app
// opened and comes back to the callback with what then gives, the way X
// sends the user back. It gives what the callback answered.
func browser(t *testing.T, f *fake, ln net.Listener, back func(q url.Values) string) (func(string) error, chan string) {
	t.Helper()
	pages := make(chan string, 4)
	return func(page string) error {
		u, err := url.Parse(page)
		if err != nil {
			return err
		}
		q := u.Query()
		f.mu.Lock()
		f.challenge = q.Get("code_challenge")
		f.mu.Unlock()
		go func() {
			resp, err := http.Get("http://" + ln.Addr().String() + "/x?" + back(q))
			if err != nil {
				pages <- err.Error()
				return
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			pages <- string(body)
		}()
		return nil
	}, pages
}

// Connect opens X's page, takes the answer X sends the user back with,
// and gives the tokens and the account that signed in, and the browser
// says X is connected.
func TestConnectSignsInAndNamesTheAccount(t *testing.T) {
	t.Parallel()
	f := &fake{}
	x := client(t, f)
	x.Token = nil
	s, err := NewSignIn("client-id")
	if err != nil {
		t.Fatal(err)
	}
	ln := listen(t)
	open, pages := browser(t, f, ln, func(q url.Values) string {
		return url.Values{"state": {q.Get("state")}, "code": {"the-code"}}.Encode()
	})
	got, err := x.Connect(context.Background(), s, ln, open)
	if err != nil {
		t.Fatal(err)
	}
	want := Saved{ClientID: "client-id", Access: "good-token", Refresh: "refresh-1", Expires: time.Date(2026, 12, 18, 15, 2, 0, 0, time.UTC), Account: "ethertimes", User: "42", Scope: "tweet.read tweet.write users.read bookmark.read offline.access"}
	if got != want {
		t.Errorf("Connect gave %+v, want %+v", got, want)
	}
	if !got.ReadsBookmarks() || (Saved{User: "42", Scope: "tweet.read users.read"}).ReadsBookmarks() || (Saved{Scope: Scopes}).ReadsBookmarks() {
		t.Error("only a sign-in with the scope and the user ID reads bookmarks")
	}
	if page := <-pages; !strings.Contains(page, "X is connected") {
		t.Errorf("the browser shows %q", page)
	}
	if back, err := ReadSaved(got.Text()); err != nil || back != want {
		t.Errorf("the kept sign-in reads back as %+v, %v", back, err)
	}
}

// An answer with another sign-in's state is no answer: the browser is
// told so and the sign-in goes on waiting. A cancel on X's page ends it
// and says so, and a sign-in nobody answers ends with its context.
func TestConnectTakesOnlyItsOwnAnswer(t *testing.T) {
	t.Parallel()
	f := &fake{}
	x := client(t, f)
	s, _ := NewSignIn("client-id")
	ln := listen(t)
	open, pages := browser(t, f, ln, func(q url.Values) string {
		return url.Values{"state": {"someone-else"}, "code": {"the-code"}}.Encode()
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := x.Connect(ctx, s, ln, open)
		done <- err
	}()
	if page := <-pages; !strings.Contains(page, "404") {
		t.Errorf("an answer of another sign-in shows %q", page)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "no answer") {
		t.Errorf("a sign-in called off gave %v", err)
	}

	ln = listen(t)
	open, pages = browser(t, f, ln, func(q url.Values) string {
		return url.Values{"state": {q.Get("state")}, "error": {"access_denied"}}.Encode()
	})
	if _, err := x.Connect(context.Background(), s, ln, open); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("a cancel on X's page gave %v", err)
	}
	if page := <-pages; !strings.Contains(page, "X is not connected") {
		t.Errorf("the browser shows %q after a cancel", page)
	}
}

// A token that runs out within a minute is refreshed once, however many
// ask for it at once, and the new pair is kept before the token is
// given: X takes a refresh token once, so a second refresh from the same
// one would sign the account out.
func TestARunOutTokenIsRefreshedOnceAndKeptFirst(t *testing.T) {
	t.Parallel()
	f := &fake{refresh: "refresh-7", refreshes: 7}
	x := client(t, f)
	var mu sync.Mutex
	kept := Saved{ClientID: "client-id", Access: "old-token", Refresh: "refresh-7", Expires: time.Date(2026, 12, 18, 13, 2, 30, 0, time.UTC)}
	keeps := 0
	session := &Session{
		X:    x,
		Load: func() (Saved, error) { mu.Lock(); defer mu.Unlock(); return kept, nil },
		Keep: func(s Saved) error { mu.Lock(); defer mu.Unlock(); kept = s; keeps++; return nil },
	}
	var wg sync.WaitGroup
	tokens := make(chan string, 8)
	for range 8 {
		wg.Go(func() {
			token, err := session.Token(context.Background())
			if err != nil {
				t.Error(err)
			}
			tokens <- token
		})
	}
	wg.Wait()
	close(tokens)
	n := 0
	for token := range tokens {
		n++
		if token != "good-token" {
			t.Errorf("a caller got %q", token)
		}
	}
	if n != 8 || keeps != 1 || kept.Refresh != "refresh-8" || f.refreshes != 8 {
		t.Errorf("%d callers, %d kept, refresh %q, X refreshed to %d, want 8, 1, refresh-8, 8", n, keeps, kept.Refresh, f.refreshes)
	}
	// A token good for longer than a minute is used as it is.
	kept.Access, kept.Expires = "still-good", time.Date(2026, 12, 18, 13, 4, 0, 0, time.UTC)
	if token, err := session.Token(context.Background()); err != nil || token != "still-good" {
		t.Errorf("a good token gave %q, %v", token, err)
	}
	// A pair that cannot be kept is not used.
	kept.Expires = time.Time{}
	session.Keep = func(Saved) error { return errors.New("disk full") }
	if token, err := session.Token(context.Background()); err == nil {
		t.Errorf("a pair that was not kept gave the token %q", token)
	}
}

// stopping ends a Collect as X has taken the refresh token and its
// answer is still on the way, the moment Stop would lose the new pair.
type stopping struct {
	next http.RoundTripper
	stop func()
}

func (s stopping) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := s.next.RoundTrip(r)
	s.stop()
	if r.Context().Err() != nil {
		return nil, r.Context().Err()
	}
	return resp, err
}

// Stop pressed on a Collect while the sign-in is refreshed for it keeps
// the new pair: X takes the old one no more, so without it the account
// would be signed out.
func TestAStopWhileTheTokenIsRefreshedKeepsTheNewPair(t *testing.T) {
	t.Parallel()
	f := &fake{refresh: "refresh-7", refreshes: 7}
	x := client(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	c := *x.Client
	next := c.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	c.Transport = stopping{next, cancel}
	x.Client = &c
	kept := Saved{ClientID: "client-id", Refresh: "refresh-7", Account: "me"}
	session := &Session{X: x, Load: func() (Saved, error) { return kept, nil }, Keep: func(s Saved) error { kept = s; return nil }}
	if token, err := session.Token(ctx); err != nil || token != "good-token" || kept.Refresh != "refresh-8" || ctx.Err() == nil {
		t.Errorf("stopped mid-refresh it gave %q, %v, and keeps %q", token, err, kept.Refresh)
	}
}

// What the key file holds is read as untrusted: a file that is no
// sign-in asks to connect again.
func TestAKeptSignInThatIsNoneAsksToConnect(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"", "token", `{"client_id":"a"}`, `{"client_id":"a b","refresh":"r","account":"me"}`,
		`{"client_id":"a","refresh":"r"}`, `{"client_id":"a","refresh":"r","account":"no one"}`,
		`{"client_id":"a","refresh":"r","account":"me","access":"a b"}`} {
		if _, err := ReadSaved(raw); !errors.Is(err, ErrSignedOut) {
			t.Errorf("ReadSaved(%q) gave %v", raw, err)
		}
	}
}

// The callback reads queries from any program on the Mac and any page
// in its browser: whatever comes, only an answer with the sign-in's own
// state is taken, at most once, and nothing is taken for a code that is
// not one.
func FuzzTheCallback(f *testing.F) {
	s := SignIn{ClientID: "client-id", Verifier: "verifier", State: "the-state"}
	for _, seed := range []string{"/x?state=the-state&code=the-code", "/x?state=other&code=c", "/x?state=the-state&error=access_denied",
		"/x?state=the-state&code=a%20b", "/y?state=the-state&code=c", "/x?state=the-state&state=other&code=c", "/x?code=c", "/x?state=&code=c"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, target string) {
		req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:47817"+target, nil)
		if err != nil {
			return
		}
		answers := make(chan answer, 2)
		h := backHandler(s, answers)
		for range 2 {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if strings.Contains(w.Body.String(), "<script") {
				t.Fatalf("the page carries a script: %q", w.Body.String())
			}
		}
		mine := req.URL.Path == "/x" && req.URL.Query().Get("state") == s.State
		switch {
		case !mine && len(answers) > 0:
			t.Fatalf("%q was taken as an answer", target)
		case mine && len(answers) != 1:
			t.Fatalf("%q was taken %d times", target, len(answers))
		case mine:
			if a := <-answers; a.err == nil && !tokenLike.MatchString(a.code) {
				t.Fatalf("%q gave the code %q", target, a.code)
			}
		}
	})
}
