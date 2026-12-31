package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/keys"
	"ethertimes/internal/publish"
	"ethertimes/internal/publish/x"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
)

// xServer is X's token, account and revoke addresses, as its reference
// says they answer, taking any code. It sends the tokens it is told to
// take no more on revoked.
func xServer(t *testing.T, revoked chan<- string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/2/oauth2/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"token_type": "bearer", "expires_in": 7200,
				"access_token": "access-1", "refresh_token": "refresh-1"})
		case "/2/oauth2/revoke":
			_ = r.ParseForm()
			if revoked != nil {
				revoked <- r.PostForm.Get("token")
			}
			_, _ = w.Write([]byte(`{"revoked":true}`))
		case "/2/users/me":
			if r.Header.Get("Authorization") != "Bearer access-1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"data":{"id":"42","username":"ethertimes"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// xRow is the row of X as Settings is told it.
func xRow(s *EtherTimes) KeyState {
	for _, k := range s.Keys() {
		if k.Kind == keys.XPosting {
			return k
		}
	}
	return KeyState{}
}

// heardKeys is the window, keeping the rows of X each keys event carried.
type heardKeys struct {
	mu   sync.Mutex
	rows []KeyState
}

func (h *heardKeys) Emit(name string, data ...any) bool {
	if name != string(keysEvent) {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, k := range data[0].([]KeyState) {
		if k.Kind == keys.XPosting {
			h.rows = append(h.rows, k)
		}
	}
	return true
}

// Connect in Settings keeps the sign-in in its key file, Settings then
// says which account posts and never shows a token, and a second Connect
// while one waits is refused rather than started twice. The window hears
// the row say Connecting when the sign-in starts and Connected when it
// ends, whatever screen it shows. Remove takes the sign-in back at X.
func TestConnectXKeepsTheSignInAndNamesTheAccount(t *testing.T) {
	for _, a := range keys.All {
		t.Setenv(a.Env, "")
	}
	revoked := make(chan string, 2)
	srv := xServer(t, revoked)
	heard := &heardKeys{}
	s := &EtherTimes{store: memoryStore(), tell: heard}
	s.xSign.x = &x.X{Client: srv.Client(), Base: srv.URL, Now: testClock}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// The address is taken once: a second sign-in that got past the
	// guard fails here rather than waiting on X.
	listens := 0
	s.xSign.listen = func() (net.Listener, error) {
		if listens++; listens > 1 {
			return nil, errors.New("the callback's address was taken twice")
		}
		return ln, nil
	}
	opened := make(chan string, 1)
	s.xSign.open = func(page string) error {
		opened <- page
		u, _ := url.Parse(page)
		// The second Connect, pressed while X's page is open.
		if err := s.ConnectX("client-id"); err == nil || !strings.Contains(err.Error(), "already") {
			t.Errorf("a second Connect gave %v", err)
		}
		if row := xRow(s); !row.Connecting {
			t.Errorf("while X's page is open Settings shows %+v", row)
		}
		go func() {
			resp, err := http.Get("http://" + ln.Addr().String() + "/x?state=" + url.QueryEscape(u.Query().Get("state")) + "&code=the-code")
			if err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
	if err := s.ConnectX("client-id"); err != nil {
		t.Fatal(err)
	}
	if page := <-opened; !strings.HasPrefix(page, "https://x.com/i/oauth2/authorize?") {
		t.Errorf("the page opened was %s", page)
	}
	row := xRow(s)
	if !row.Saved || row.Account != "ethertimes" || !row.Connect || row.Connecting || row.Failed != "" {
		t.Errorf("Settings shows %+v", row)
	}
	if len(heard.rows) != 2 || !heard.rows[0].Connecting || heard.rows[1].Connecting || heard.rows[1].Account != "ethertimes" {
		t.Errorf("the window heard the rows %+v", heard.rows)
	}
	raw, _ := json.Marshal(s.Keys())
	if strings.Contains(string(raw), "access-1") || strings.Contains(string(raw), "refresh-1") {
		t.Errorf("what Settings is told holds a token: %s", raw)
	}
	kept, err := s.store.keys.Get(keys.XPosting)
	if err != nil || !strings.Contains(kept, `"refresh":"refresh-1"`) {
		t.Errorf("the key file holds %q, %v", kept, err)
	}
	if err := s.RemoveKey(string(keys.XPosting)); err != nil || s.store.keys.Has(keys.XPosting) {
		t.Errorf("Remove left the sign-in: %v", err)
	}
	close(revoked)
	var taken []string
	for token := range revoked {
		taken = append(taken, token)
	}
	if !slices.Equal(taken, []string{"refresh-1", "access-1"}) {
		t.Errorf("X was told to take back %v", taken)
	}
	if last := heard.rows[len(heard.rows)-1]; last.Saved {
		t.Errorf("after Remove the window heard %+v", last)
	}
}

// An account connected before the app read bookmarks still posts, and
// its bookmarks are not read: Settings asks for Connect once more, which
// needs no Client ID, and the bookmarks are then read with the app's one
// session. With no account the source says to connect one.
func TestAnAccountConnectedBeforeBookmarksIsConnectedOnceMore(t *testing.T) {
	for _, a := range keys.All {
		t.Setenv(a.Env, "")
	}
	srv := xServer(t, nil)
	s := &EtherTimes{store: memoryStore(), tell: &heardKeys{}}
	s.xSign.x = &x.X{Client: srv.Client(), Base: srv.URL}
	var not sources.NotAsked
	if _, err := s.xOwner(context.Background()); !errors.As(err, &not) || !strings.HasPrefix(string(not), "Connect X in Settings") {
		t.Fatalf("with no account the bookmarks gave %v", err)
	}
	old := x.Saved{ClientID: "client-id", Access: "old", Refresh: "refresh-0", Account: "ethertimes"}
	if err := s.store.keys.Keep(keys.XPosting, old.Text()); err != nil {
		t.Fatal(err)
	}
	if row := xRow(s); !row.Again || row.Account != "ethertimes" {
		t.Errorf("Settings shows %+v, want it to ask for Connect again", row)
	}
	if _, err := s.xOwner(context.Background()); !errors.As(err, &not) || !strings.Contains(string(not), "once more") {
		t.Errorf("with the old sign-in the bookmarks gave %v", err)
	}
	if n := s.networks(); len(n) != 1 {
		t.Errorf("the old sign-in posts on %v, want X still", n)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.xSign.listen = func() (net.Listener, error) { return ln, nil }
	s.xSign.open = func(page string) error {
		u, _ := url.Parse(page)
		if q := u.Query(); q.Get("client_id") != "client-id" || !strings.Contains(q.Get("scope"), "bookmark.read") {
			t.Errorf("X was asked with %s", page)
		}
		go func() {
			resp, err := http.Get("http://" + ln.Addr().String() + "/x?state=" + url.QueryEscape(u.Query().Get("state")) + "&code=the-code")
			if err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
	if err := s.ConnectX(""); err != nil {
		t.Fatal(err)
	}
	if row := xRow(s); !row.Saved || row.Again {
		t.Errorf("after Connect Settings shows %+v", row)
	}
	if owner, err := s.xOwner(context.Background()); err != nil || owner.User != "42" || owner.Token != "access-1" {
		t.Errorf("the bookmarks are read as %+v, %v", owner, err)
	}
}

// Connecting pressed again calls the sign-in off: that is no failure,
// so the row goes back to Not connected with nothing in red. A sign-in
// that failed says why on the row until the next Connect.
func TestConnectXCalledOffByHandIsNoFailure(t *testing.T) {
	for _, a := range keys.All {
		t.Setenv(a.Env, "")
	}
	s := &EtherTimes{store: memoryStore()}
	s.xSign.listen = func() (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }
	s.xSign.open = func(string) error {
		s.CancelConnectX()
		return nil
	}
	if err := s.ConnectX("client-id"); err != nil {
		t.Errorf("a sign-in called off gave %v", err)
	}
	if row := xRow(s); row.Saved || row.Connecting || row.Failed != "" {
		t.Errorf("after the sign-in was called off Settings shows %+v", row)
	}
	s.xSign.open = func(string) error { return errors.New("no browser") }
	if err := s.ConnectX("client-id"); err == nil {
		t.Error("a sign-in whose page did not open gave no error")
	}
	if row := xRow(s); row.Failed != "no browser" {
		t.Errorf("after a failed sign-in Settings shows %+v", row)
	}
}

// A Client ID that is none is said at the field, before any page opens,
// and Cancel with no sign-in under way does nothing.
func TestConnectXRefusesAClientIDThatIsNone(t *testing.T) {
	s := &EtherTimes{store: memoryStore()}
	s.xSign.open = func(string) error { t.Error("a page opened"); return nil }
	s.xSign.listen = func() (net.Listener, error) { t.Error("the callback's address was taken"); return nil, nil }
	if err := s.ConnectX("not one"); err == nil || !strings.Contains(err.Error(), "Client ID") {
		t.Errorf("ConnectX gave %v", err)
	}
	s.CancelConnectX()
}

// Publish posts on X only once X is connected, through one sign-in for
// the whole app: a token that ran out is refreshed once and the new pair
// kept, whoever posts with it.
func TestTheBriefPostsOnXOnlyOnceConnected(t *testing.T) {
	for _, a := range keys.All {
		t.Setenv(a.Env, "")
	}
	srv := xServer(t, nil)
	s := &EtherTimes{store: memoryStore()}
	s.xSign.x = &x.X{Client: srv.Client(), Base: srv.URL, Now: testClock}
	if n := s.networks(); len(n) != 0 {
		t.Fatalf("with X not connected the brief is posted on %v", n)
	}
	saved := x.Saved{ClientID: "client-id", Access: "old", Refresh: "refresh-0", Account: "ethertimes"}
	if err := s.store.keys.Keep(keys.XPosting, saved.Text()); err != nil {
		t.Fatal(err)
	}
	n := s.networks()
	if len(n) != 1 || n[0].Name() != istore.PaidX || n[0] != s.networks()[0] {
		t.Fatalf("connected, the brief is posted on %v", n)
	}
	// The kept token ran out: the post's call refreshes it first.
	account, _, err := s.xPosting().Me(context.Background())
	kept, _ := s.xSaved()
	if err != nil || account != "ethertimes" || kept.Refresh != "refresh-1" || kept.Access != "access-1" {
		t.Errorf("the call gave %q, %v, and the key file keeps %+v", account, err, kept)
	}
}

// xPosts is X taking posts, as its reference says it answers: each post
// gets the next ID, kept with what it said and what it answers.
type xPosts struct {
	mu    sync.Mutex
	posts []string
	// stopAt answers the post after stopAt posts with an error of X's,
	// once, 0 for never.
	stopAt int
	// taken holds each post until it is let go, none for never.
	taken *gate
}

func (p *xPosts) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			http.NotFound(w, r)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/2/users/me":
			_, _ = w.Write([]byte(`{"data":{"id":"7","username":"ethertimes"}}`))
			return
		case r.Method == http.MethodGet && r.URL.Path == "/2/users/7/tweets":
			// The account's posts, the newest first, as X lists them.
			type ref struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			}
			type post struct {
				ID   string `json:"id"`
				Text string `json:"text"`
				Refs []ref  `json:"referenced_tweets,omitempty"`
			}
			var page struct {
				Data []post   `json:"data"`
				Meta struct{} `json:"meta"`
			}
			for i, said := range slices.Backward(p.said()) {
				to, text, _ := strings.Cut(said, ">")
				pp := post{ID: fmt.Sprint(101 + i), Text: text}
				if to != "" {
					pp.Refs = []ref{{"replied_to", to}}
				}
				page.Data = append(page.Data, pp)
			}
			_ = json.NewEncoder(w).Encode(page)
			return
		case r.URL.Path != "/2/tweets":
			http.NotFound(w, r)
			return
		}
		var in struct {
			Text  string `json:"text"`
			Reply *struct {
				To string `json:"in_reply_to_tweet_id"`
			} `json:"reply"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if p.taken != nil && p.taken.wait(r.Context()) != nil {
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.stopAt > 0 && len(p.posts) == p.stopAt {
			p.stopAt = 0
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"title":"Service Unavailable","detail":"X is over capacity."}`))
			return
		}
		to := ""
		if in.Reply != nil {
			to = in.Reply.To
		}
		p.posts = append(p.posts, to+">"+in.Text)
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, `{"data":{"id":"%d","text":"x"}}`, 100+len(p.posts))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (p *xPosts) said() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.posts)
}

// connectedToX is the app after a collection, Ghost stood in for, with X
// connected and posts paid from the app's months.
func connectedToX(t *testing.T) (*EtherTimes, *fakeGhost, *xPosts) {
	t.Helper()
	for _, a := range keys.All {
		t.Setenv(a.Env, "")
	}
	s, ghost := publishingWith(t)
	posts := &xPosts{}
	srv := posts.server(t)
	s.xSign.x = &x.X{Client: srv.Client(), Base: srv.URL, Now: testClock}
	s.budgets = &collect.Budgets{Store: s.store.data}
	saved := x.Saved{ClientID: "client-id", Access: "good", Refresh: "refresh-0", Account: "ethertimes", Expires: testNow.Add(time.Hour)}
	if err := s.store.keys.Keep(keys.XPosting, saved.Text()); err != nil {
		t.Fatal(err)
	}
	s.xSign.background = func(fn func()) { fn() }
	// A second story, so the thread has a reply under its first post.
	if err := s.store.data.UpdateBrief(s.newest(), func(b *istore.Brief) error {
		b.Stories = append(b.Stories, istore.Story{ID: "fees", Headline: "Fees fall", State: istore.StateAccept, Drafts: []istore.Draft{{Headline: "Fees fall", Blurb: "Swaps cost cents."}}})
		b.Order = append(b.Order, "fees")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return s, ghost, posts
}

// With Ghost and Substack both off, Publish posts the brief on X alone,
// now, as the user chose on 19 December 2026, with no email: Ghost is
// never called, the brief is out, and a time to send at is refused.
func TestPublishWithNoEmailPostsOnXAlone(t *testing.T) {
	s, ghost, posts := connectedToX(t)
	if err := s.store.data.Update(func(d *istore.Data) error {
		return d.SetSetting(istore.PublishGhost, json.RawMessage("false"), testNow)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish("2099-01-01T13:00:00Z", seen(t, s)); err == nil {
		t.Error("a brief on X alone was taken for a set time")
	}
	p, err := s.Publish("", seen(t, s))
	if err != nil || ghost.sends != 0 {
		t.Fatalf("Publish gave %v with %d sends through Ghost", err, ghost.sends)
	}
	b, _ := s.store.data.Brief(p.Brief)
	said := posts.said()
	if !b.Out() || len(b.Threads) != 1 || !b.Threads[0].Posted() || len(said) != len(b.Threads[0].Posts) {
		t.Fatalf("the brief is at %s with %+v, X took %q", b.Step, b.Threads, said)
	}
}

// Publish with X connected posts the brief on X as a thread once Ghost took
// the send: the first story, then a reply for each other story, each to
// the one before.
func TestPublishPostsTheThreadOnceSent(t *testing.T) {
	s, ghost, posts := connectedToX(t)
	p, err := s.Publish("", seen(t, s))
	if err != nil || ghost.sends != 1 {
		t.Fatalf("Publish gave %v with %d sends", err, ghost.sends)
	}
	b, _ := s.store.data.Brief(p.Brief)
	said := posts.said()
	if len(b.Threads) != 1 || !b.Threads[0].Posted() || len(said) != len(b.Threads[0].Posts) || len(said) < 2 {
		t.Fatalf("the brief keeps %+v, X took %q", b.Threads, said)
	}
	if !strings.HasPrefix(said[0], ">") || !strings.HasPrefix(said[1], b.Threads[0].Posts[0].ID+">") {
		t.Errorf("X took %q", said)
	}
	var spent int64
	s.store.data.Read(func(d *istore.Data) { spent = d.SpentIn(istore.PaidX, testNow) })
	if spent < int64(len(said))*x.PostCost {
		t.Errorf("X's month spent %d for %d posts", spent, len(said))
	}
}

// A brief whose send Ghost took without an answer has its thread posted
// too, once, when following it finds that out.
func TestAThreadIsPostedOnceASendIsFoundOut(t *testing.T) {
	s, ghost, posts := connectedToX(t)
	// The one try of the send and its look, each unanswered.
	ghost.away, ghost.takes = 2, true
	s.publisher().After = nil
	ticks := make(chan time.Time)
	s.again = func(time.Duration) <-chan time.Time { return ticks }
	posted := make(chan struct{}, 10)
	s.xSign.background = func(fn func()) { fn(); posted <- struct{}{} }
	if _, err := s.Publish("", seen(t, s)); !errors.Is(err, publish.ErrAway) || len(posts.said()) != 0 {
		t.Fatalf("Publish answered %v, and X took %q", err, posts.said())
	}
	ticks <- testNow
	<-posted
	b, _ := s.store.data.Brief(s.newest())
	if said := posts.said(); b.Step != istore.StepSent || len(b.Threads) != 1 || !b.Threads[0].Posted() || len(said) != len(b.Threads[0].Posts) || ghost.sends != 1 {
		t.Errorf("the brief is %q with %+v, X took %q, %d emails", b.Step, b.Threads, said, ghost.sends)
	}
}

// Once the thread is out, the preview links its first post, which the
// head of the preview lists with the brief's own page, and OpenThread
// opens it from the brief, as Tim asked on 19 December 2026. A network
// the brief has no thread on has nothing to open.
func TestThePreviewLinksTheThreadOnceOut(t *testing.T) {
	s, _, _ := connectedToX(t)
	p, err := s.Publish("", seen(t, s))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.store.data.Brief(p.Brief)
	if len(p.Threads) != 1 || p.Threads[0].Link != "https://x.com/i/status/"+b.Threads[0].Posts[0].ID {
		t.Fatalf("the preview says %+v, the brief keeps %+v", p.Threads, b.Threads)
	}
	if err := s.OpenThread(p.Brief, "Farcaster"); err == nil || !strings.Contains(err.Error(), "not out yet") {
		t.Errorf("a thread the brief has not opened with %v", err)
	}
	// The window this test has opens nothing: the link got as far as
	// opening, past every check of the brief.
	if err := s.OpenThread(p.Brief, "X"); err == nil || err.Error() != "there is no app to open it from" {
		t.Errorf("the thread on X did not open: %v", err)
	}
}

// A brief scheduled for later keeps its thread and posts nothing by
// itself, as Tim chose: Post the rest posts it.
func TestAScheduledBriefIsNotPostedByItself(t *testing.T) {
	s, _, posts := connectedToX(t)
	// A set time on the same day in Berlin, as the window offers one: an
	// email is dated the day it goes out, so another day's is refused.
	at := testNow.Add(3 * time.Hour)
	p, err := s.Publish(at.Format(time.RFC3339), seen(t, s))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.store.data.Brief(p.Brief)
	if b.Step != istore.StepScheduled || len(b.Threads) != 1 || b.Threads[0].Posts[0].Asked || len(posts.said()) != 0 {
		t.Errorf("a scheduled brief is %s, keeps %+v, and X took %d", b.Step, b.Threads, len(posts.said()))
	}
	if _, err := s.PostAgain(); err == nil || len(posts.said()) != 0 {
		t.Errorf("Post the rest before the email went gave %v and X took %d", err, len(posts.said()))
	}
	// Ghost sent it at its time, as a look at Ghost reads it.
	if err := s.store.data.UpdateBrief(p.Brief, func(b *istore.Brief) error { b.Step = istore.StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	p, err = s.Preview()
	if err != nil || len(p.Threads) != 1 || p.Threads[0].Failed != "" || p.Threads[0].Posting || p.Threads[0].Posts[0].Posted {
		t.Fatalf("sent at its time, the preview says %+v, %v", p.Threads, err)
	}
	p, err = s.PostAgain()
	b, _ = s.store.data.Brief(p.Brief)
	if err != nil || !b.Threads[0].Posted() || len(posts.said()) != len(b.Threads[0].Posts) {
		t.Errorf("Post the rest gave %v, the brief keeps %+v, X took %d", err, b.Threads, len(posts.said()))
	}
}

// A thread X stopped says so in the preview, where it stopped and why,
// and Post the rest posts what is missing: the preview says it is posting at
// once, a second press while it posts starts nothing, the window is
// told each post as it goes, and the preview after it says all went.
func TestPostAgainPostsWhatIsLeftOfAThreadThatStopped(t *testing.T) {
	s, _, posts := connectedToX(t)
	posts.stopAt = 1
	p, err := s.Publish("", seen(t, s))
	if err != nil {
		t.Fatal(err)
	}
	p, err = s.Preview()
	if err != nil || len(p.Threads) != 1 || p.Threads[0].Network != "X" || p.Threads[0].Posting {
		t.Fatalf("the preview says %+v, %v", p.Threads, err)
	}
	th := p.Threads[0]
	if !strings.Contains(th.Failed, "over capacity") || !th.Posts[0].Posted || th.Posts[1].Posted || th.Posts[0].Line == "" {
		t.Fatalf("a thread that stopped says %+v", th)
	}
	var later []func()
	s.xSign.background = func(fn func()) { later = append(later, fn) }
	told := 0
	s.tell = emitterFunc(func(name string, _ ...any) bool {
		if name == string(previewEvent) {
			told++
		}
		return true
	})
	if p, err = s.PostAgain(); err != nil || !p.Threads[0].Posting {
		t.Fatalf("Post the rest gave %+v, %v", p.Threads, err)
	}
	if _, err := s.PostAgain(); err != nil || len(later) != 1 {
		t.Fatalf("Post the rest pressed twice gave %v and posts %d times", err, len(later))
	}
	later[0]()
	p, err = s.Preview()
	left := len(th.Posts) - 1
	if err != nil || p.Threads[0].Posting || p.Threads[0].Failed != "" || len(posts.said()) != len(th.Posts) || told != left+1 {
		t.Errorf("after Post the rest the preview says %+v, X took %d, the window was told %d times for %d posts", p.Threads, len(posts.said()), told, left)
	}
	if _, err := s.PostAgain(); err == nil {
		t.Error("Post the rest on a thread posted whole went through")
	}
}

// The post X refused is given whole in the preview, the one post of the
// thread that is, and the words the user gives it are what Post the rest
// posts, issue 419. While the thread posts its words stay.
func TestThePostXRefusedIsRewordedAndPosted(t *testing.T) {
	s, _, posts := connectedToX(t)
	posts.stopAt = 1
	if _, err := s.Publish("", seen(t, s)); err != nil {
		t.Fatal(err)
	}
	p, err := s.Preview()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.store.data.Brief(p.Brief)
	for i, post := range p.Threads[0].Posts {
		want := ""
		if i == 1 {
			want = b.Threads[0].Posts[1].Text
		}
		if post.Words != want {
			t.Errorf("post %d gives the words %q, want %q", i, post.Words, want)
		}
	}
	if _, err := s.RewordPost(p.Brief, "Farcaster", "Mine"); err == nil {
		t.Error("a thread the brief has not was reworded")
	}
	p, err = s.RewordPost(p.Brief, "X", "My headline\n\nMy words.")
	if err != nil || p.Threads[0].Posts[1].Line != "My headline" || p.Threads[0].Posts[1].Words != "My headline\n\nMy words." || p.Threads[0].Failed != "" {
		t.Fatalf("reworded, the preview says %+v, %v", p.Threads, err)
	}
	var later []func()
	s.xSign.background = func(fn func()) { later = append(later, fn) }
	if _, err := s.PostAgain(); err != nil || len(later) != 1 {
		t.Fatal(err)
	}
	if _, err := s.RewordPost(p.Brief, "X", "Too late"); !errors.Is(err, publish.ErrPosting) {
		t.Errorf("while the thread posts, rewording gave %v", err)
	}
	later[0]()
	if said := posts.said(); len(said) != len(p.Threads[0].Posts) || said[1] != "101>My headline\n\nMy words." {
		t.Errorf("X took %q", said)
	}
}

// Post the rest pressed from many places at once, while the window reads
// the preview and is told it, posts each post once, on goroutines of
// their own as in the app, and leaves the brief not posting.
func TestPostAgainAtOnceWithThePreviewPostsEachPostOnce(t *testing.T) {
	s, _, posts := connectedToX(t)
	posts.stopAt = 1
	p, err := s.Publish("", seen(t, s))
	if err != nil {
		t.Fatal(err)
	}
	var shares sync.WaitGroup
	s.xSign.background = func(fn func()) { shares.Go(fn) }
	var presses sync.WaitGroup
	for range 16 {
		presses.Go(func() {
			// Refused once every post is out, which is fine.
			_, _ = s.PostAgain()
			if _, err := s.Preview(); err != nil {
				t.Error(err)
			}
			s.previewChanged(p.Brief)
		})
	}
	presses.Wait()
	shares.Wait()
	b, _ := s.store.data.Brief(p.Brief)
	if !b.Threads[0].Posted() || len(posts.said()) != len(b.Threads[0].Posts) || s.xSign.posting.on(p.Brief) {
		t.Errorf("the brief keeps %+v, X took %d, posting %v", b.Threads, len(posts.said()), s.xSign.posting.on(p.Brief))
	}
}

// X switched off under Publish to posts nothing, connected or not, and
// the preview says X is no place the brief goes. Switched on, a brief
// sent through Substack alone is posted on X once Mark sent is pressed,
// as one sent now through Ghost is, and the preview names X while it is
// connected.
func TestXPostsOnlyWhileSwitchedOnAndAfterMarkSent(t *testing.T) {
	s, _, posts := connectedToX(t)
	setX := func(on bool) {
		t.Helper()
		if err := s.store.data.Update(func(d *istore.Data) error {
			return d.SetSetting(istore.PublishX, json.RawMessage(strconv.FormatBool(on)), testNow)
		}); err != nil {
			t.Fatal(err)
		}
	}
	setX(false)
	if n := s.networks(); len(n) != 0 {
		t.Fatalf("with X switched off the brief is posted on %v", n)
	}
	setX(true)
	if err := s.store.data.Update(substackOnly); err != nil {
		t.Fatal(err)
	}
	s.clipboard = func(string) bool { return true }
	s.richClipboard = func(string, string) bool { return true }
	feed := &substackFeed{}
	s.substackFeed = feed
	p, err := s.CopyEmail(s.newest())
	if err != nil {
		t.Fatal(err)
	}
	if !p.Places.X || len(posts.said()) != 0 {
		t.Fatalf("copied, the preview names X %v and X took %q", p.Places.X, posts.said())
	}
	feed.mu.Lock()
	feed.title, feed.link, feed.at = p.Title, "https://theethertimes.substack.com/p/one", testNow
	feed.mu.Unlock()
	m, err := s.MarkSent(false)
	if err != nil || m.Missing != "" {
		t.Fatalf("Mark sent gave %v, %q", err, m.Missing)
	}
	b, _ := s.store.data.Brief(p.Brief)
	said := posts.said()
	if len(b.Threads) != 1 || !b.Threads[0].Posted() || len(said) != len(b.Threads[0].Posts) {
		t.Fatalf("marked sent, the brief keeps %+v, X took %q", b.Threads, said)
	}
	setX(false)
	if p, err := s.Preview(); err != nil || p.Places.X {
		t.Errorf("switched off, the preview names X %v (%v)", p.Places.X, err)
	}
}

// A report names no bookmark of the user's, which X shows to nobody
// else, and leaves the app's own cursor as it is.
func TestAReportNamesNoBookmark(t *testing.T) {
	st := memoryStore().data
	if err := st.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources, &istore.Source{ID: 1, Kind: istore.KindBookmarks, Address: "https://x.com/i/bookmarks", Cursor: `{"user":"42","known":["2003000000000000004"]}`},
			&istore.Source{ID: 2, Kind: istore.KindX, Address: "https://x.com/a", Cursor: "since-7"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := string(reportSources(st)); strings.Contains(got, "2003000000000000004") || !strings.Contains(got, "i/bookmarks") || !strings.Contains(got, "since-7") {
		t.Errorf("sources.json is %s", got)
	}
	st.Read(func(d *istore.Data) {
		if d.Sources[0].Cursor == "" {
			t.Error("making a report took the app's own cursor away")
		}
	})
}
