package github

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// GitHub's answers of 18 December 2026, cut to the fields read: pull
// request 240 open, 211 merged, the run of builds.yml for 240's commit,
// what that run left, and the commit's statuses.
var (
	//go:embed testdata/pull-open.json
	pullOpen []byte
	//go:embed testdata/pull-merged.json
	pullMerged []byte
	//go:embed testdata/runs.json
	runsAnswer []byte
	//go:embed testdata/artifacts.json
	artifactsAnswer []byte
	//go:embed testdata/status.json
	statusAnswer []byte
)

// built is pull request 240's commit, whose build ended well and was
// published.
const built = "764324c24b251e4fbd3be33b10c22556b992e0f0"

// fakeGitHub answers by path, the way GitHub does: an ETag on each answer
// and an answer of no change to a request that names it. It counts the
// requests each path was asked.
type fakeGitHub struct {
	srv     *httptest.Server
	mu      sync.Mutex
	answers map[string][]byte
	asked   map[string]int
	keys    []string
}

func newFakeGitHub(t *testing.T, answers map[string][]byte) *fakeGitHub {
	t.Helper()
	g := &fakeGitHub{answers: answers, asked: map[string]int{}}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/repos/timmrkz/the-ether-times/")
		g.mu.Lock()
		g.asked[path]++
		g.keys = append(g.keys, r.Header.Get("Authorization"))
		data, ok := g.answers[path]
		g.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		etag := `"` + path + `"`
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		_, _ = w.Write(data)
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *fakeGitHub) client(key string) *Client {
	return &Client{
		API:  g.srv.URL + "/repos/timmrkz/the-ether-times",
		Repo: ours,
		HTTP: g.srv.Client(),
		Key:  func() string { return key },
		Now:  func() time.Time { return time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC) },
	}
}

func (g *fakeGitHub) times(path string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.asked[path]
}

const (
	runsPath      = "actions/workflows/builds.yml/runs"
	artifactsPath = "actions/runs/50307373228/artifacts"
	statusPath    = "commits/" + built + "/status"
)

// answers is GitHub as it was for 240's commit, with what changes swapped
// in: old=>new in an answer, or a whole answer of its own.
func answers(swap map[string]string) map[string][]byte {
	a := map[string][]byte{runsPath: runsAnswer, artifactsPath: artifactsAnswer, statusPath: statusAnswer}
	for path, from := range swap {
		old, repl, ok := strings.Cut(from, "=>")
		if !ok {
			a[path] = []byte(from)
			continue
		}
		a[path] = bytes.Replace(a[path], []byte(old), []byte(repl), 1)
	}
	return a
}

// What became of a commit's build, by the rules the channel list went by
// before: a run still going is coming, one that failed or whose publish
// was refused failed, one that needed no build or never started is
// nothing, and one that ended well is coming until its entry is up.
func TestWhatBecameOfACommitsBuild(t *testing.T) {
	for _, c := range []struct {
		name string
		swap map[string]string
		want Coming
	}{
		{"ended well and published, until the app reads its entry", nil, Building},
		{"still running", map[string]string{runsPath: `"status": "completed"=>"status": "in_progress"`}, Building},
		{"queued", map[string]string{runsPath: `"status": "completed"=>"status": "queued"`}, Building},
		{"failed", map[string]string{runsPath: `"conclusion": "success"=>"conclusion": "failure"`}, Failed},
		{"cancelled", map[string]string{runsPath: `"conclusion": "success"=>"conclusion": "cancelled"`}, Failed},
		{"its publish was refused", map[string]string{statusPath: `{"statuses": [{"context": "Ready to update to", "state": "failure"}]}`}, Failed},
		{"being published", map[string]string{statusPath: `"Ready to update to"=>"Something else"`}, Building},
		{"needed no build", map[string]string{artifactsPath: `"name": "build"=>"name": "logs"`}, Nothing},
		{"its build expired", map[string]string{artifactsPath: `"expired": false=>"expired": true`}, Nothing},
		{"no build started", map[string]string{runsPath: `"head_sha": "` + built + `"=>"head_sha": "` + strings.Repeat("0", 40) + `"`}, Nothing},
		{"only a fork's run", map[string]string{runsPath: `"full_name": "timmrkz/the-ether-times"=>"full_name": "stranger/the-ether-times"`}, Nothing},
		{"only a run started by hand", map[string]string{runsPath: `"event": "push"=>"event": "workflow_dispatch"`}, Nothing},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := newFakeGitHub(t, answers(c.swap))
			got, err := g.client("a-token").Coming(context.Background(), built)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("said %d, want %d", got, c.want)
			}
		})
	}
}

// A build that is still running is said from its run alone, so a look
// while a build runs costs one call, and none that counts once GitHub
// answers that nothing changed.
func TestARunningBuildCostsOneCall(t *testing.T) {
	g := newFakeGitHub(t, answers(map[string]string{runsPath: `"status": "completed"=>"status": "in_progress"`}))
	c := g.client("a-token")
	for range 3 {
		if got, err := c.Coming(context.Background(), built); err != nil || got != Building {
			t.Fatalf("said %d, %v", got, err)
		}
	}
	if g.times(runsPath) != 3 || g.times(artifactsPath) != 0 || g.times(statusPath) != 0 {
		t.Errorf("asked runs %d, artifacts %d, status %d times", g.times(runsPath), g.times(artifactsPath), g.times(statusPath))
	}
}

// Without a key nothing but the open pull requests is asked: GitHub
// allows an address 60 calls an hour, and the open pull requests take
// half of that.
func TestWithNoKeyOnlyThePullRequestsAreAsked(t *testing.T) {
	g := newFakeGitHub(t, answers(nil))
	c := g.client("")
	if _, err := c.Coming(context.Background(), built); !errors.Is(err, ErrNoKey) {
		t.Errorf("a build asked with no key: %v", err)
	}
	if _, err := c.State(context.Background(), 240); !errors.Is(err, ErrNoKey) {
		t.Errorf("a pull request asked with no key: %v", err)
	}
	if g.times(runsPath)+g.times("pulls/240") != 0 {
		t.Error("GitHub was asked")
	}
}

func TestAKeyGitHubRefusesIsNoKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	c := &Client{API: srv.URL, Repo: ours, HTTP: srv.Client(), Key: func() string { return "expired" }, Now: time.Now}
	if _, err := c.State(context.Background(), 240); !errors.Is(err, ErrNoKey) {
		t.Errorf("an expired key gave %v", err)
	}
}

func TestWhatBecameOfAPullRequest(t *testing.T) {
	g := newFakeGitHub(t, map[string][]byte{
		"pulls/240": pullOpen,
		"pulls/211": pullMerged,
		"pulls/212": bytes.Replace(bytes.Replace(pullOpen, []byte(`"clean"`), []byte(`"dirty"`), 1), []byte("240"), []byte("212"), 1),
		"pulls/213": bytes.Replace(bytes.Replace(pullMerged, []byte(`"2026-12-18T13:26:45Z"`), []byte("null"), 1), []byte("211"), []byte("213"), 1),
	})
	c := g.client("a-token")
	for _, w := range []struct {
		number int
		want   State
		ended  string
	}{
		{240, State{Open: true}, ""},
		{211, State{Merged: true}, "merged"},
		{212, State{Open: true, Conflict: true}, ""},
		{213, State{}, "closed"},
	} {
		got, err := c.State(context.Background(), w.number)
		if err != nil {
			t.Fatalf("%d: %v", w.number, err)
		}
		if got != w.want || got.Ended() != w.ended {
			t.Errorf("%d: %+v, ended %q", w.number, got, got.Ended())
		}
	}
	if _, err := c.State(context.Background(), 999); err == nil {
		t.Error("a pull request GitHub has not was read")
	}
}

// An answer about another pull request than the one asked, or in a state
// no pull request has, is an error and never taken as merged or closed.
func TestAnAnswerAboutAnotherPullRequestIsNotTaken(t *testing.T) {
	if _, err := ParseState(pullOpen, 241); err == nil {
		t.Error("240's answer read as 241's")
	}
	if _, err := ParseState(bytes.Replace(pullOpen, []byte(`"open"`), []byte(`"gone"`), 1), 240); err == nil {
		t.Error("a state no pull request has was read")
	}
}

// Every answer of the same address is kept once, and the oldest go, so an
// app left open for days does not keep one for every commit pushed.
func TestOnlyTheNewestAnswersAreKept(t *testing.T) {
	g := newFakeGitHub(t, map[string][]byte{})
	c := g.client("a-token")
	at := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return at }
	for n := range maxSeen + 10 {
		at = at.Add(time.Second)
		g.answers["pulls/"+strconv.Itoa(n+1)] = bytes.Replace(pullOpen, []byte("240"), []byte(strconv.Itoa(n+1)), 1)
		if _, err := c.State(context.Background(), n+1); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.seen) != maxSeen {
		t.Errorf("kept %d answers", len(c.seen))
	}
	if _, ok := c.seen["pulls/1"]; ok {
		t.Error("the oldest answer was kept")
	}
}

func FuzzParseState(f *testing.F) {
	f.Add(pullOpen, 240)
	f.Add(pullMerged, 211)
	f.Fuzz(func(t *testing.T, data []byte, number int) {
		s, err := ParseState(data, number)
		if err != nil {
			return
		}
		if s.Open && s.Merged || !s.Open && s.Conflict {
			t.Fatalf("read %+v", s)
		}
	})
}

func FuzzParseRuns(f *testing.F) {
	f.Add(runsAnswer, built)
	f.Fuzz(func(t *testing.T, data []byte, commit string) {
		r, err := ParseRuns(data, ours, commit)
		if err != nil || r.ID == 0 {
			return
		}
		if r.ID < 0 {
			t.Fatalf("read %+v", r)
		}
	})
}

func FuzzParseArtifactsAndReady(f *testing.F) {
	f.Add(artifactsAnswer)
	f.Add(statusAnswer)
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseArtifacts(data)
		_, _ = ParseReady(data)
	})
}
