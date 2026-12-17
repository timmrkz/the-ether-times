package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"ethertimes/updates"
	"ethertimes/updates/build"
)

const (
	pushed  = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"
	running = "1111111c5b4a39281706f5e4d3c2b1a098765432"
)

// fakeBuilder is a builder that runs nothing: it answers the newest commit
// it is told, and a build of it, or the failure it is told. hold, when set,
// keeps each build in hand until it is closed, and started hears each
// build begin.
type fakeBuilder struct {
	mu      sync.Mutex
	newest  string
	fail    error
	built   []string
	hold    chan struct{}
	started chan string
}

func (f *fakeBuilder) Newest(context.Context, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.newest == "" {
		return "", errors.New("git did not answer")
	}
	return f.newest, nil
}

func (f *fakeBuilder) Build(ctx context.Context, channel, commit string) (build.Built, error) {
	f.mu.Lock()
	f.built = append(f.built, commit)
	hold, started, fail := f.hold, f.started, f.fail
	f.mu.Unlock()
	if started != nil {
		started <- commit
	}
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return build.Built{}, ctx.Err()
		}
	}
	if fail != nil {
		return build.Built{}, fail
	}
	return build.Built{
		// A folder that is never made, so the step that tidies a staged
		// build away, os.RemoveAll in unstage, finds nothing to remove.
		App:     filepath.Join("/nonexistent-ethertimes-test", build.StagePrefix+"1", "The Ether Times.app"),
		Version: updates.VersionOf("0.4.0", channel, commit),
		Commit:  commit,
	}, nil
}

func (f *fakeBuilder) builds() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.built)
}

// buildingAs is an updating that follows channel in the mode build,
// running the commit running, with the builder f.
func buildingAs(t *testing.T, cs *channelServer, f *fakeBuilder, channel string) *updating {
	t.Helper()
	c, _ := testUpdating(t, cs, false, channel, "")
	c.after = never
	c.builder = f
	c.state.CanBuild, c.state.Mode, c.state.Commit = true, "build", running
	return c
}

func TestANewerCommitIsBuiltHereAndReady(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"pr-20", "0.4.0-pr20.1111111", "twenty"})
	f := &fakeBuilder{newest: pushed}
	c := buildingAs(t, cs, f, "pr-20")
	var phases []string
	c.emit = func(s UpdateState) {
		if s.Phase != "" && (len(phases) == 0 || phases[len(phases)-1] != s.Phase) {
			phases = append(phases, s.Phase)
		}
	}
	c.checkNow()
	s := c.State()
	if s.Phase != "ready" || s.Next != "0.4.0-pr20.9f8e7d6" || s.NextCommit != pushed || s.Step != "" {
		t.Fatalf("after the build: %+v", s)
	}
	if !strings.HasPrefix(filepath.Base(filepath.Dir(c.staged())), build.StagePrefix) {
		t.Errorf("held %q, want the build made here", c.staged())
	}
	if !slices.Equal(f.builds(), []string{pushed}) {
		t.Errorf("built %v", f.builds())
	}
	if strings.Join(phases, " ") != "checking building ready" {
		t.Errorf("went through %v", phases)
	}
	// Relaunch puts the build made here in place, the way it does a
	// download.
	var from string
	c.install = func(_, staged, _ string, _ bool) error { from = staged; return nil }
	c.app = inApplications
	if err := c.Restart(); err != nil || from != c.staged() {
		t.Errorf("Relaunch: %v, put in %q", err, from)
	}
}

func TestTheCommitRunningIsNotBuiltAgain(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.4.0-main.1111111", "main"})
	f := &fakeBuilder{newest: running}
	c := buildingAs(t, cs, f, "main")
	c.checkNow()
	if s := c.State(); s.Phase != "current" || len(f.builds()) != 0 {
		t.Errorf("%+v, built %v", s, f.builds())
	}
}

// A commit whose build failed is built again only by Check, not by every
// look the app takes by itself, which would take the processor every
// minute for a commit that does not build.
func TestABuildThatFailedIsNotMadeAgainByItself(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.4.0-main.1111111", "main"})
	f := &fakeBuilder{newest: pushed, fail: errors.New("make stopped: exit status 2: src/lib/today.ts(214,7): error TS2322")}
	c := buildingAs(t, cs, f, "main")
	c.checkNow()
	s := c.State()
	if s.Phase != "failed" || !strings.HasSuffix(s.Problem, " did not build. Retry builds it again.") || !strings.Contains(s.Detail, "TS2322") {
		t.Fatalf("after a failed build: %+v", s)
	}
	c.check()
	if len(f.builds()) != 1 || c.State().Phase != "failed" {
		t.Errorf("a look by itself built again: %v, %+v", f.builds(), c.State())
	}
	c.checkNow()
	if len(f.builds()) != 2 {
		t.Errorf("Check did not build again: %v", f.builds())
	}
}

// A pull request is built only when the channel list names it with a
// claim of the update key, which a fork's pull request never has.
func TestAPullRequestWithoutAClaimIsNotBuilt(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"pr-20", "0.4.0-pr20.1111111", "twenty"})
	f := &fakeBuilder{newest: pushed}
	c := buildingAs(t, cs, f, "pr-20")
	// A list signed with another key: its claims are nobody's.
	other := newChannelServer(t)
	c.src.Key = other.key.Public().(ed25519.PublicKey)
	c.checkNow()
	if s := c.State(); s.Phase != "failed" || !strings.Contains(s.Problem, "not one of this repository's own") || len(f.builds()) != 0 {
		t.Errorf("%+v, built %v", c.State(), f.builds())
	}
}

// Picking the mode keeps it and looks at once, the new way, and a Mac
// without what a build needs is refused it.
func TestTheModeIsKeptAndLooksAtOnce(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.4.0-main.1111111", "main"})
	f := &fakeBuilder{newest: pushed, started: make(chan string, 1)}
	c, _ := testUpdating(t, cs, false, "main", "")
	c.after = never
	c.state.Commit = running
	var kept string
	c.saveMode = func(m string) error { kept = m; return nil }
	if err := c.SetMode("build"); err == nil {
		t.Error("a Mac with no builder took the mode build")
	}
	c.builder = f
	c.state.CanBuild = true
	if err := c.SetMode("nonsense"); err == nil {
		t.Error("SetMode took a mode that is none")
	}
	if err := c.SetMode("build"); err != nil {
		t.Fatal(err)
	}
	if s := c.State(); s.Mode != "build" || kept != "build" {
		t.Errorf("mode %q, kept %q", s.Mode, kept)
	}
	if got := <-f.started; got != pushed {
		t.Errorf("built %s", got)
	}
	waitDone(t, c, "ready", func(s UpdateState) bool { return s.Phase == "ready" })
	if err := c.SetMode(""); err != nil || kept != "" || c.State().Mode != "" {
		t.Errorf("back to GitHub: %v, kept %q, mode %q", err, kept, c.State().Mode)
	}
}

// Another channel picked while a build runs stops it, and what it would
// have made is never shown.
func TestAPickStopsTheBuildInHand(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.4.0-main.1111111", "main"}, [3]string{"pr-20", "0.4.0-pr20.1111111", "twenty"})
	f := &fakeBuilder{newest: pushed, hold: make(chan struct{}), started: make(chan string, 2)}
	c := buildingAs(t, cs, f, "main")
	go c.checkNow()
	<-f.started
	if s := c.State(); s.Phase != "building" || s.Step != build.StepFetch || s.NextCommit != pushed {
		t.Errorf("while building: %+v", s)
	}
	f.mu.Lock()
	f.hold = nil
	f.mu.Unlock()
	if err := c.Follow("pr-20"); err != nil {
		t.Fatal(err)
	}
	s := waitDone(t, c, "pr-20 ready", func(s UpdateState) bool { return s.Phase == "ready" && s.Follows == "pr-20" })
	if s.Next != "0.4.0-pr20.9f8e7d6" {
		t.Errorf("%+v", s)
	}
}

// In the mode from GitHub, a build made here of the commit GitHub is
// still building is newer than the build the list names, which is not
// taken in its place.
func TestABuildMadeHereIsNotReplacedByAnOlderDownload(t *testing.T) {
	cs := newChannelServer(t)
	cs.newest = map[string]string{"main": running}
	cs.publish(t, [3]string{"main", "0.4.0-main.0000000", "main before"})
	c, _ := testUpdating(t, cs, false, "main", "")
	c.after = never
	c.state.Commit, c.state.Here = running, true
	cleanStaged(t, c)
	c.checkNow()
	if s := c.State(); s.Phase != "current" || c.staged() != "" {
		t.Errorf("%+v, staged %q", s, c.staged())
	}
}

// GitHub's builds of a channel lag behind its commits, by minutes when
// Actions waits. A build made here is of a commit newer than any of them,
// so in the mode from GitHub it is replaced only by GitHub's build of the
// channel's newest commit, as git names it. Tim's build made here was
// replaced by GitHub's build of the commit before, which went in when he
// quit, found by the review.
func TestABuildMadeHereIsReplacedOnlyByTheNewestCommitsBuild(t *testing.T) {
	newestIsGitHubs := "abc1234" + pushed[7:]
	for _, c := range []struct {
		name, newest string
		taken        bool
	}{
		{"GitHub has built an older commit", pushed, false},
		{"GitHub has built the newest commit", newestIsGitHubs, true},
		{"git does not answer", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cs := newChannelServer(t)
			cs.publish(t, [3]string{"main", "0.4.0-main.abc1234", "main"})
			f := &fakeBuilder{newest: c.newest}
			c2, _ := testUpdating(t, cs, false, "main", "")
			c2.after = never
			c2.builder = f
			c2.state.Commit, c2.state.Here = running, true
			cleanStaged(t, c2)
			c2.checkNow()
			s := c2.State()
			if c.taken && (s.Phase != "ready" || s.Next != "0.4.0-main.abc1234") {
				t.Errorf("GitHub's build of the newest commit was not taken: %+v", s)
			}
			if !c.taken && (s.Phase != "current" || c2.staged() != "") {
				t.Errorf("the build made here was replaced: %+v, staged %q", s, c2.staged())
			}
			if len(f.builds()) != 0 {
				t.Errorf("built %v in the mode from GitHub", f.builds())
			}
		})
	}
}

func TestTwoCommitsAreOneWhenEitherIsShortened(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{pushed, pushed, true},
		{pushed, pushed[:7], true},
		{pushed[:12], pushed, true},
		{pushed, running, false},
		{"", "", false},
		{pushed[:6], pushed, false},
	} {
		if got := sameCommit(c.a, c.b); got != c.same {
			t.Errorf("sameCommit(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

// A newer commit that does not build while an older build made here is
// ready leaves that one ready, and the line under it says so: an outcome
// stays where its work was. It said nothing, found by the review.
func TestANewerCommitThatDoesNotBuildIsSaidBesideTheReadyOne(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"pr-20", "0.4.0-pr20.1111111", "twenty"})
	f := &fakeBuilder{newest: pushed}
	c := buildingAs(t, cs, f, "pr-20")
	c.checkNow()
	later := "2222222" + pushed[7:]
	f.mu.Lock()
	f.newest, f.fail = later, errors.New("make: *** [app] Error 2")
	f.mu.Unlock()
	c.checkNow()
	s := c.State()
	if s.Phase != "ready" || s.NextCommit != pushed || s.Problem != "2222222 did not build. Check builds it again." {
		t.Errorf("after the newer commit failed: %+v", s)
	}
}

// Whether a pull request is this repository's own never changes, so one
// found to be is built while the list cannot be read, when Actions, which
// writes the list, is down and the build here is all there is. One never
// found to be is not.
func TestAPullRequestFoundOursIsBuiltWhileTheListIsDown(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"pr-20", "0.4.0-pr20.1111111", "twenty"})
	f := &fakeBuilder{newest: pushed}
	c := buildingAs(t, cs, f, "pr-20")
	c.checkNow()
	cs.mu.Lock()
	cs.status = http.StatusServiceUnavailable
	cs.mu.Unlock()
	later := "2222222" + pushed[7:]
	f.mu.Lock()
	f.newest = later
	f.mu.Unlock()
	c.checkNow()
	if s := c.State(); s.Phase != "ready" || s.NextCommit != later {
		t.Errorf("with the list down: %+v, built %v", s, f.builds())
	}

	other := buildingAs(t, cs, &fakeBuilder{newest: pushed}, "pr-20")
	other.checkNow()
	if s := other.State(); s.Phase != "failed" {
		t.Errorf("a pull request never found ours was built with the list down: %+v", s)
	}
}
