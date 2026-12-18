package build

import (
	"context"
	_ "embed"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// GitHub's answer of the open pull requests on 18 December 2026, cut to
// the fields read, with two made up after them: one from a fork and one
// from a fork since deleted, whose repository GitHub answers as null.
//
//go:embed testdata/pulls.json
var openPulls []byte

const ours = "timmrkz/the-ether-times"

// pullsServer answers the open pull requests as GitHub does, with an ETag
// and an answer of no change to a request that names it, and keeps what
// each request carried.
type pullsServer struct {
	srv *httptest.Server
	mu  sync.Mutex
	// asked is each request's Authorization and If-None-Match.
	asked  [][2]string
	status int
}

func newPullsServer(t *testing.T) *pullsServer {
	t.Helper()
	s := &pullsServer{}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked = append(s.asked, [2]string{r.Header.Get("Authorization"), r.Header.Get("If-None-Match")})
		status := s.status
		s.mu.Unlock()
		if r.URL.Path != "/repos/timmrkz/the-ether-times/pulls" || r.URL.Query().Get("state") != "open" {
			http.NotFound(w, r)
			return
		}
		if status != 0 && (status != http.StatusUnauthorized || r.Header.Get("Authorization") != "") {
			w.WriteHeader(status)
			return
		}
		// GitHub's ETag differs for each key.
		etag := `W/"` + r.Header.Get("Authorization") + `"`
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		_, _ = w.Write(openPulls)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *pullsServer) requests() [][2]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][2]string(nil), s.asked...)
}

// clock is a time the test moves.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func (s *pullsServer) pulls(key *string, at *clock) *Pulls {
	return &Pulls{
		API:    s.srv.URL + "/repos/timmrkz/the-ether-times",
		Repo:   ours,
		Client: s.srv.Client(),
		Key:    func() string { return *key },
		Now:    at.Now,
	}
}

func channels(pulls []Pull) string {
	var out []string
	for _, p := range pulls {
		mark := ""
		if p.Ours {
			mark = "*"
		}
		out = append(out, p.Channel()+mark)
	}
	return strings.Join(out, " ")
}

// Every open pull request is listed, the newest first, and only the ones
// whose branch is in the repository are ours: pull request 209 was missing
// from Build on this Mac while the workflows had no calls left, and a
// fork's must never be built.
func TestTheOpenPullRequestsAreReadAndTheForksAreNotOurs(t *testing.T) {
	s := newPullsServer(t)
	key := "a-token"
	p := s.pulls(&key, &clock{now: time.Date(2026, 12, 18, 13, 30, 0, 0, time.UTC)})
	pulls, err := p.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := channels(pulls), "pr-215* pr-214* pr-212* pr-209* pr-208 pr-207"; got != want {
		t.Errorf("read %s, want %s", got, want)
	}
	p209, ok := Find(pulls, "pr-209")
	if !ok || p209.Head != "2ce41fc56cce8eeb60d3e3231c657c46496ebf37" || p209.Title == "" {
		t.Errorf("pull request 209: %+v", p209)
	}
	if got := s.requests(); len(got) != 1 || got[0][0] != "Bearer a-token" {
		t.Errorf("asked %v", got)
	}
}

// With a key every look asks GitHub, naming the answer it has, and an
// answer of no change, which GitHub counts against no limit, gives the
// list it had. Another key asks afresh, since its ETag is another.
func TestAnAnswerOfNoChangeGivesTheListBefore(t *testing.T) {
	s := newPullsServer(t)
	key := "a-token"
	p := s.pulls(&key, &clock{now: time.Date(2026, 12, 18, 13, 30, 0, 0, time.UTC)})
	first, err := p.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	again, err := p.Open(context.Background())
	if err != nil || channels(again) != channels(first) {
		t.Fatalf("again: %s, %v", channels(again), err)
	}
	key = "another-token"
	if _, err := p.Open(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := s.requests()
	want := [][2]string{
		{"Bearer a-token", ""},
		{"Bearer a-token", `W/"Bearer a-token"`},
		{"Bearer another-token", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("asked %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("request %d carried %v, want %v", i+1, got[i], want[i])
		}
	}
}

// With no key GitHub allows an address 60 calls an hour and the app looks
// every minute, so an answer is used again for two minutes.
func TestWithNoKeyAnAnswerIsUsedAgainForTwoMinutes(t *testing.T) {
	s := newPullsServer(t)
	key := ""
	at := &clock{now: time.Date(2026, 12, 18, 13, 30, 0, 0, time.UTC)}
	p := s.pulls(&key, at)
	for range 2 {
		if _, err := p.Open(context.Background()); err != nil {
			t.Fatal(err)
		}
		at.now = at.now.Add(time.Minute)
	}
	if got := s.requests(); len(got) != 1 || got[0][0] != "" {
		t.Errorf("within two minutes asked %v", got)
	}
	at.now = at.now.Add(time.Minute)
	if _, err := p.Open(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s.requests(); len(got) != 2 {
		t.Errorf("after two minutes asked %v", got)
	}
}

// An answer that is no list is a failure, never an empty list, which
// would say every pull request had gone.
func TestARefusalIsAFailureNotAnEmptyList(t *testing.T) {
	s := newPullsServer(t)
	s.status = http.StatusForbidden
	key := "a-token"
	p := s.pulls(&key, &clock{now: time.Date(2026, 12, 18, 13, 30, 0, 0, time.UTC)})
	if pulls, err := p.Open(context.Background()); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("read %v, %v", pulls, err)
	}
	if _, err := ParsePulls([]byte(`{"message":"API rate limit exceeded"}`), ours); err == nil {
		t.Error("an object read as a list")
	}
}

// A key GitHub refuses, one that has expired, is left out, so the build
// here goes on while the key in Settings is renewed.
func TestARefusedKeyIsLeftOut(t *testing.T) {
	s := newPullsServer(t)
	s.status = http.StatusUnauthorized
	key := "an-expired-token"
	p := s.pulls(&key, &clock{now: time.Date(2026, 12, 18, 13, 30, 0, 0, time.UTC)})
	pulls, err := p.Open(context.Background())
	if err != nil || len(pulls) == 0 {
		t.Fatalf("read %v, %v", pulls, err)
	}
	want := [][2]string{{"Bearer an-expired-token", ""}, {"", ""}}
	if got := s.requests(); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("asked %v, want %v", got, want)
	}
}

func TestWhatCannotBeAPullRequestIsLeftOut(t *testing.T) {
	data := `[
		{"number": 0, "head": {"sha": "e18f51bfe086cd2fe87c992a3e1e8e81b79ae8de", "repo": {"full_name": "timmrkz/the-ether-times"}}},
		{"number": 3, "head": {"sha": "e18f51b", "repo": {"full_name": "timmrkz/the-ether-times"}}},
		{"number": 4, "title": "two\nlines", "head": {"sha": "e18f51bfe086cd2fe87c992a3e1e8e81b79ae8de", "repo": {"full_name": "TimMrkz/The-Ether-Times"}}},
		{"number": 4, "title": "again", "head": {"sha": "e18f51bfe086cd2fe87c992a3e1e8e81b79ae8de", "repo": {"full_name": "stranger/x"}}}
	]`
	pulls, err := ParsePulls([]byte(data), ours)
	if err != nil {
		t.Fatal(err)
	}
	if len(pulls) != 1 || pulls[0].Number != 4 || pulls[0].Title != "" || !pulls[0].Ours {
		t.Errorf("read %+v", pulls)
	}
}

func FuzzParsePulls(f *testing.F) {
	f.Add(openPulls)
	f.Add([]byte(`[{"number": 1, "head": {"sha": "e18f51bfe086cd2fe87c992a3e1e8e81b79ae8de", "repo": null}}]`))
	f.Fuzz(func(t *testing.T, data []byte) {
		pulls, err := ParsePulls(data, ours)
		if err != nil {
			return
		}
		for i, p := range pulls {
			if !fullCommit.MatchString(p.Head) || p.Number < 1 || strings.ContainsAny(p.Title, "\n\r\x00") || len(p.Title) > 200 {
				t.Fatalf("read %+v", p)
			}
			if i > 0 && pulls[i-1].Number <= p.Number {
				t.Fatalf("not newest first: %+v", pulls)
			}
		}
	})
}
