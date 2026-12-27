package github

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// GitHub's answers of 18 December 2026, cut to the fields read: pull
// request 240 open, main's branch, the run of builds.yml for 240's
// commit, what that run left, and the commit's statuses.
var (
	//go:embed testdata/pull-open.json
	pullOpen []byte
	//go:embed testdata/ref-main.json
	refMain []byte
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
	// same counts the answers of no change.
	same int
}

func newFakeGitHub(t *testing.T, answers map[string][]byte) *fakeGitHub {
	t.Helper()
	g := &fakeGitHub{answers: answers, asked: map[string]int{}}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/repos/timmrkz/the-ether-times/")
		g.mu.Lock()
		g.asked[path]++
		data, ok := g.answers[path]
		g.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		etag := `"` + path + `"`
		if r.Header.Get("If-None-Match") == etag {
			g.mu.Lock()
			g.same++
			g.mu.Unlock()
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

// What became of a commit's build, by the rules the channel list went by:
// a run still going is coming, one that failed or whose publish was
// refused failed, one that needed no build or never started is nothing,
// and one that ended well is coming until its entry is up.
func TestWhatBecameOfACommitsBuild(t *testing.T) {
	t.Parallel()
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
		{"its statuses cannot be read", map[string]string{statusPath: `not json`}, Building},
		{"needed no build", map[string]string{artifactsPath: `"name": "build"=>"name": "logs"`}, Nothing},
		{"its build expired", map[string]string{artifactsPath: `"expired": false=>"expired": true`}, Nothing},
		{"no build started", map[string]string{runsPath: `"head_sha": "` + built + `"=>"head_sha": "` + strings.Repeat("0", 40) + `"`}, Nothing},
		{"only a fork's run", map[string]string{runsPath: `"full_name": "timmrkz/the-ether-times"=>"full_name": "stranger/the-ether-times"`}, Nothing},
		{"the owner written otherwise", map[string]string{runsPath: `"full_name": "timmrkz/the-ether-times"=>"full_name": "Timmrkz/The-Ether-Times"`}, Building},
		{"only a run started by hand", map[string]string{runsPath: `"event": "push"=>"event": "workflow_dispatch"`}, Nothing},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			g := newFakeGitHub(t, answers(c.swap))
			got, err := g.client("a-token").Coming(context.Background(), built)
			if err != nil {
				t.Fatal(err)
			}
			if got.What != c.want {
				t.Errorf("said %d, want %d", got.What, c.want)
			}
		})
	}
}

// A build that is still running is said from its run and its jobs alone,
// so a look while a build runs costs two calls, and none that counts once
// GitHub answers that nothing changed.
func TestARunningBuildCostsTwoCalls(t *testing.T) {
	t.Parallel()
	g := newFakeGitHub(t, answers(map[string]string{runsPath: `"status": "completed"=>"status": "in_progress"`, jobsPath: string(jobsAnswer)}))
	c := g.client("a-token")
	for range 3 {
		if got, err := c.Coming(context.Background(), built); err != nil || got.What != Building {
			t.Fatalf("said %+v, %v", got, err)
		}
	}
	if g.times(runsPath) != 3 || g.times(jobsPath) != 3 || g.times(artifactsPath) != 0 || g.times(statusPath) != 0 {
		t.Errorf("asked runs %d, jobs %d, artifacts %d, status %d times", g.times(runsPath), g.times(jobsPath), g.times(artifactsPath), g.times(statusPath))
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.same != 4 {
		t.Errorf("%d of the four calls after the first look were answered as no change", g.same)
	}
}

// Without a key, or with one GitHub refuses, nothing about a build is
// asked: GitHub allows an address 60 calls an hour, and the open pull
// requests take half of that.
func TestWithNoKeyNoBuildIsAsked(t *testing.T) {
	t.Parallel()
	g := newFakeGitHub(t, answers(map[string]string{"git/ref/heads/main": string(refMain)}))
	c := g.client("")
	if _, err := c.Coming(context.Background(), built); !errors.Is(err, ErrNoKey) {
		t.Errorf("a build asked with no key: %v", err)
	}
	if _, err := c.Head(context.Background(), "main"); !errors.Is(err, ErrNoKey) {
		t.Errorf("main asked with no key: %v", err)
	}
	if g.times(runsPath)+g.times("git/ref/heads/main") != 0 {
		t.Error("GitHub was asked")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	expired := &Client{API: srv.URL, Repo: ours, HTTP: srv.Client(), Key: func() string { return "expired" }, Now: c.Now}
	if _, err := expired.Coming(context.Background(), built); !errors.Is(err, ErrNoKey) {
		t.Errorf("an expired key gave %v", err)
	}
}

// The newest commit of main is its branch's, and of a pull request its
// head's, each from an answer about what was asked and no other.
func TestTheNewestCommitOfAChannel(t *testing.T) {
	t.Parallel()
	g := newFakeGitHub(t, map[string][]byte{
		"git/ref/heads/main": refMain,
		"pulls/240":          pullOpen,
		"pulls/241":          pullOpen,
	})
	c := g.client("a-token")
	if got, err := c.Head(context.Background(), "main"); err != nil || got != "9626ac1d4f3b0a7e2c5d8f1b6e3a9c7d2f4e8b10" {
		t.Errorf("main is at %q, %v", got, err)
	}
	if got, err := c.Head(context.Background(), "pr-240"); err != nil || got != built {
		t.Errorf("240 is at %q, %v", got, err)
	}
	if _, err := c.Head(context.Background(), "pr-241"); err == nil {
		t.Error("240's answer was read as 241's")
	}
	for _, bad := range []string{"", "pr-0", "pr-1/../../x", "feature"} {
		if _, err := c.Head(context.Background(), bad); err == nil {
			t.Errorf("%q was asked", bad)
		}
	}
}

// Whatever GitHub answers of a commit's runs, what became of its build is
// one of the three, and a run is only ever one of that commit.
func FuzzParseRuns(f *testing.F) {
	f.Add(runsAnswer, built)
	f.Fuzz(func(t *testing.T, data []byte, commit string) {
		r, err := ParseRuns(data, ours, commit)
		if err != nil {
			return
		}
		if r.ID == 0 && (r.Status != "" || r.Conclusion != "") {
			t.Fatalf("no run, but %+v", r)
		}
		what, why, _ := Became(commit, r, func() (bool, error) { return true, nil }, func() (string, error) { return "", nil })
		if what != Nothing && what != Building && what != Failed || why == "" {
			t.Fatalf("%+v became %d, %q", r, what, why)
		}
	})
}

func FuzzParseHeadAndRef(f *testing.F) {
	f.Add(pullOpen, 240)
	f.Add(refMain, 0)
	f.Fuzz(func(t *testing.T, data []byte, number int) {
		if head, err := ParseHead(data, number); err == nil && !FullCommit.MatchString(head) {
			t.Fatalf("read %q", head)
		}
		if ref, err := ParseRef(data); err == nil && !FullCommit.MatchString(ref) {
			t.Fatalf("read %q", ref)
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
