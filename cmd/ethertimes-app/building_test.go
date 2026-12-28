package main

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"ethertimes/updates"
	"ethertimes/updates/build"
	"ethertimes/updates/github"
)

const (
	pushed  = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"
	running = "1111111c5b4a39281706f5e4d3c2b1a098765432"
)

// fakeBuilder is a builder that runs nothing: it answers the newest commit
// it is told, and a build of it, or the failure it is told. hold, when set,
// keeps each build in hand until it is closed, and started hears each
// build begin. pulls is the open pull requests GitHub's API answers, pull
// request 20 of this repository when it is nil, or openFail.
type fakeBuilder struct {
	mu       sync.Mutex
	newest   string
	fail     error
	built    []string
	hold     chan struct{}
	started  chan string
	pulls    []github.Pull
	openFail error
	// openFault makes what the app does with the open pull requests panic.
	openFault bool
	// stopped is why a build held in hand ended before it was let go.
	stopped error
}

func (f *fakeBuilder) Open(context.Context) ([]github.Pull, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.openFault {
		panic("a pull request with no head")
	}
	if f.openFail != nil {
		return nil, f.openFail
	}
	if f.pulls == nil {
		return []github.Pull{{Number: 20, Title: "twenty", Head: pushed, Ours: true}}, nil
	}
	return slices.Clone(f.pulls), nil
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
			f.mu.Lock()
			f.stopped = ctx.Err()
			f.mu.Unlock()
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
	c.builder, c.github = f, &fakeGitHub{pulls: f}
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

// A look that ends on a fault says so on the page, and never stays in
// Checking. The app goes on, the fault is in its log with its stack, and
// the next look starts over, issue 630.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func TestALookThatFaultsSaysSoAndTheNextOneLooks(t *testing.T) {
	_, read := testLog(t)
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"pr-20", "0.4.0-pr20.1111111", "twenty"})
	f := &fakeBuilder{newest: pushed, openFault: true}
	c := buildingAs(t, cs, f, "pr-20")
	c.checkNow()
	if s := c.State(); s.Phase != "failed" || s.Problem != "The look for a newer build stopped unexpectedly." ||
		s.Detail != "a pull request with no head" || s.Checked.IsZero() {
		t.Fatalf("after a look that faulted: %+v", s)
	}
	line := find(read(), "the look for a newer build stopped unexpectedly")
	has(t, line, map[string]any{"level": "error", "from": "updates"})
	if stack, _ := line["stack"].(string); !strings.Contains(stack, "readPulls") {
		t.Errorf("the log does not say where: %q", stack)
	}
	f.mu.Lock()
	f.openFault = false
	f.mu.Unlock()
	c.check()
	if s := c.State(); s.Phase != "ready" || s.Problem != "" || s.NextCommit != pushed {
		t.Errorf("the look after: %+v", s)
	}
}

// A pull request is built only when GitHub's API says its branch is in
// this repository, which a fork's never is, whatever the channel list
// says.
func TestAPullRequestFromAForkIsNotBuilt(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"pr-20", "0.4.0-pr20.1111111", "twenty"})
	f := &fakeBuilder{newest: pushed, pulls: []github.Pull{{Number: 20, Title: "twenty", Head: pushed}}}
	c := buildingAs(t, cs, f, "pr-20")
	c.checkNow()
	if s := c.State(); s.Phase != "gone" || len(f.builds()) != 0 {
		t.Errorf("%+v, built %v", c.State(), f.builds())
	}
	if got := channelIDs(c.State()); got != "main" {
		t.Errorf("built here, the page lists %s", got)
	}
}

// Built here, the page lists the open pull requests GitHub's API names,
// whether a build of them was published or not, and builds one: on 18
// December 2026 the workflows had used up their calls to GitHub, no build
// of pull request 209 was published, and Tim could not pick it. From
// GitHub, the page lists those with a build published, and the one
// followed while it is open.
func TestAPullRequestWithNoBuildPublishedIsBuiltHere(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.4.0-main.1111111", "main"})
	f := &fakeBuilder{newest: pushed, pulls: []github.Pull{
		{Number: 209, Title: "Keep a brief that did not go out on its own day", Head: pushed, Ours: true},
		{Number: 208, Title: "From a fork", Head: pushed},
	}}
	c := buildingAs(t, cs, f, "main")
	c.checkNow()
	if got := channelIDs(c.State()); got != "main pr-209" {
		t.Errorf("built here, the page lists %s", got)
	}
	if err := c.Follow("pr-209"); err != nil {
		t.Fatal(err)
	}
	s := waitDone(t, c, "pr-209 ready", func(s UpdateState) bool { return s.Phase == "ready" && s.Follows == "pr-209" })
	if s.Next != "0.4.0-pr209.9f8e7d6" {
		t.Errorf("%+v", s)
	}

	if err := c.SetMode(""); err != nil {
		t.Fatal(err)
	}
	s = waitDone(t, c, "from GitHub", func(s UpdateState) bool { return s.Mode == "" && s.Phase != "checking" })
	if got := channelIDs(s); got != "main pr-209" || s.Gone != "" || s.Follows != "pr-209" {
		t.Errorf("from GitHub, the page lists %s and has gone %q", got, s.Gone)
	}
}

// Turned over from Build on this Mac to Update from GitHub, the page says
// a channel has no build yet only once its entry was looked for and was
// not there. Built here no entry is read, and on 24 December 2026 every
// channel in Tim's list said no build yet until the look ended. The same
// for a build published while the app built here, after a look before
// had found none.
func TestBackFromBuildingHereNoBuildIsSaidOnlyOnceLookedFor(t *testing.T) {
	cs := newChannelServer(t)
	builds := [][3]string{{"main", "0.4.0-main.1111111", "main"}, {"pr-20", "0.4.0-pr20.2222222", "twenty"}}
	cs.publish(t, builds...)
	ours := func(n int) github.Pull { return github.Pull{Number: n, Head: pushed, Ours: true} }
	f := &fakeBuilder{newest: running, pulls: []github.Pull{ours(20), ours(21), ours(22)}}
	c, _ := testUpdatingAs(t, cs, "main", "", "0.4.0-main.1111111")
	c.after = never
	c.builder, c.github = f, &fakeGitHub{pulls: f}
	c.state.CanBuild, c.state.Mode, c.state.Commit = true, "build", running
	var mu sync.Mutex
	told := map[string]bool{}
	c.emit = func(s UpdateState) {
		mu.Lock()
		defer mu.Unlock()
		for _, ch := range s.Channels {
			told[ch.ID] = told[ch.ID] || ch.NoBuild
		}
	}
	turn := func(mode string) string {
		t.Helper()
		mu.Lock()
		clear(told)
		mu.Unlock()
		if err := c.SetMode(mode); err != nil {
			t.Fatal(err)
		}
		waitDone(t, c, "the look in the mode "+modeName(mode), func(s UpdateState) bool { return s.Mode == mode && s.Phase == "current" })
		mu.Lock()
		defer mu.Unlock()
		var said []string
		for _, id := range []string{"main", "pr-20", "pr-21", "pr-22"} {
			if no, listed := told[id]; !listed {
				t.Errorf("%s was not listed", id)
			} else if no {
				said = append(said, id)
			}
		}
		return strings.Join(said, " ")
	}
	c.checkNow()
	if got := turn(""); got != "pr-21 pr-22" {
		t.Errorf("no build yet was said of %q, want pr-21 and pr-22 alone, whose entries are not there", got)
	}
	if got := turn("build"); got != "" {
		t.Errorf("built here, no build yet was said of %q", got)
	}
	cs.publish(t, append(builds, [3]string{"pr-21", "0.4.0-pr21.3333333", "twenty-one"})...)
	if got := turn(""); got != "pr-22" {
		t.Errorf("with pr-21 published meanwhile, no build yet was said of %q, want pr-22 alone", got)
	}
}

// A pull request GitHub's API no longer names as open has been merged or
// closed, and nothing is built of it. GitHub says which.
func TestAPullRequestNoLongerOpenIsNotBuilt(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.4.0-main.1111111", "main"})
	f := &fakeBuilder{newest: pushed, pulls: []github.Pull{}}
	c := buildingAs(t, cs, f, "pr-20")
	c.github = &fakeGitHub{pulls: f, states: map[int]github.State{20: {Merged: true}}}
	c.checkNow()
	if s := c.State(); s.Phase != "gone" || s.Gone != "pr-20" || len(f.builds()) != 0 {
		t.Errorf("%+v, built %v", s, f.builds())
	}
	waitFor(t, c, "merged", func(s UpdateState) bool { return s.Ended == "merged" })
}

// With the GitHub token, built here, GitHub says which of our pull
// requests conflicts.
func TestGitHubSaysWhichConflictsBuiltHere(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.4.0-main.1111111", "main"}, [3]string{"pr-20", "0.4.0-pr20.1111111", "twenty"})
	f := &fakeBuilder{newest: pushed}
	c := buildingAs(t, cs, f, "main")
	c.github = &fakeGitHub{pulls: f, states: map[int]github.State{20: {Open: true, Conflict: true}}}
	c.checkNow()
	waitFor(t, c, "pr-20 in conflict", func(s UpdateState) bool {
		return slices.ContainsFunc(s.Channels, func(ch UpdateChannel) bool { return ch.ID == "pr-20" && ch.Conflict })
	})
}

func channelIDs(s UpdateState) string {
	var ids []string
	for _, ch := range s.Channels {
		ids = append(ids, ch.ID)
	}
	return strings.Join(ids, " ")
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
	c.builder, c.github = f, &fakeGitHub{pulls: f}
	c.state.CanBuild = true
	if err := c.SetMode("nonsense"); err == nil {
		t.Error("SetMode took a mode that is none")
	}
	readied := make(chan struct{}, 1)
	c.readied = func() { readied <- struct{}{} }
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
	// The app wakes what the new build waits for as it opens, see soundparts.go.
	<-readied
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

// Quitting while a build is made here ends the build before the app is
// gone, make and all it started with it. It ran on under a context
// nothing cancelled but the tests, and the next start built over it in
// the same folder while it still wrote there. The test quits the way
// Cmd+Q and the shutdown hook do, through closeDown.
func TestQuittingEndsTheBuildInHand(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.4.0-main.1111111", "main"})
	f := &fakeBuilder{newest: pushed, hold: make(chan struct{}), started: make(chan string, 2)}
	c := buildingAs(t, cs, f, "main")
	c.install = func(_, staged, _ string, _ bool) error {
		t.Errorf("put %q in place with no build ready", staged)
		return nil
	}
	go c.checkNow()
	<-f.started
	app := &EtherTimes{store: memoryStore(), updates: c}
	app.closeDown()
	f.mu.Lock()
	stopped := f.stopped
	f.mu.Unlock()
	if !errors.Is(stopped, context.Canceled) {
		t.Errorf("the build in hand was still running when the app had closed down: %v", stopped)
	}
	// Nothing starts another build on the way out.
	c.checkNow()
	if got := f.builds(); len(got) != 1 {
		t.Errorf("built %v", got)
	}
}

// In the mode from GitHub, on a Mac with no git to ask any more, a build
// made here is replaced only by GitHub's build of the channel's newest
// commit, as GitHub's API names it. With no answer, as with no token, the
// build made here stays.
func TestABuildMadeHereIsNotReplacedByAnOlderDownload(t *testing.T) {
	for _, c := range []struct {
		name, newest string
		taken        bool
	}{
		{"GitHub names the commit made here", running, false},
		{"GitHub names the commit of its build", "abc1234" + pushed[7:], true},
		{"GitHub cannot be asked", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cs := newChannelServer(t)
			cs.publish(t, [3]string{"main", "0.4.0-main.abc1234", "main"})
			u, _ := testUpdating(t, cs, false, "main", "")
			u.github = &fakeGitHub{pulls: cs, newest: c.newest}
			u.after = never
			u.state.Commit, u.state.Here = running, true
			cleanStaged(t, u)
			u.checkNow()
			s := u.State()
			if c.taken && (s.Phase != "ready" || s.Next != "0.4.0-main.abc1234") {
				t.Errorf("GitHub's build of the newest commit was not taken: %+v", s)
			}
			if !c.taken && (s.Phase != "current" || u.staged() != "") {
				t.Errorf("%+v, staged %q", s, u.staged())
			}
		})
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
			c2.builder, c2.github = f, &fakeGitHub{pulls: f}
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

// A build made here holds its place only on its own channel. Picking
// another gets the build GitHub has of that one at once, though its newest
// commit is still being built, and that commit's build once it is there.
// Tim built pull request 441 here, merged it and picked main, and was kept
// on the pull request's build until main's newest was built, on 22 December
// 2026.
//
// On the real disk: an update is a program that is downloaded, unpacked and run.
func TestPickingAnotherChannelLeavesTheBuildMadeHereAtOnce(t *testing.T) {
	for _, c := range []struct{ name, own, to, newest string }{
		{"a pull request to main, its newest being built", "pr-20", "main", pushed},
		{"a pull request to main, git does not answer", "pr-20", "main", ""},
		{"main to a pull request, its newest being built", "main", "pr-21", pushed},
		{"one pull request to another, its newest being built", "pr-20", "pr-21", pushed},
	} {
		t.Run(c.name, func(t *testing.T) {
			cs := newChannelServer(t)
			before, after := "0.4.0-"+c.to+".abc1234", "0.4.0-"+c.to+".9f8e7d6"
			publish := func(version string) {
				cs.publish(t, [3]string{"pr-20", "0.4.0-pr20.abc1234", "twenty"}, [3]string{c.to, version, c.to})
			}
			publish(before)
			f := &fakeBuilder{newest: c.newest}
			u, _ := testUpdating(t, cs, false, c.own, c.own)
			u.after = never
			u.builder, u.github = f, &fakeGitHub{pulls: cs, newest: c.newest, build: github.Build{What: github.Building}}
			u.state.Commit, u.state.Here = running, true
			cleanStaged(t, u)
			if err := u.Follow(c.to); err != nil {
				t.Fatal(err)
			}
			looked := func(s UpdateState) bool { return s.Phase != "checking" && s.Phase != "downloading" }
			if s := waitDone(t, u, "the look to end", looked); s.Phase != "ready" || s.Next != before {
				t.Fatalf("the build there is was not taken: %+v", s)
			}
			publish(after)
			u.check()
			if s := u.State(); s.Phase != "ready" || s.Next != after {
				t.Errorf("the newest commit's build did not take its place: %+v", s)
			}
		})
	}
}

// GitHub's build that is ready on a build made here of the same channel
// stays ready when a newer commit is pushed, also after the way updates
// come or the channel was turned over and back, and the next build GitHub
// has takes its place, whatever was pushed since. On 22 December 2026 Tim
// lost main's ready build that way on a pull request's build made here:
// another pull request was merged two minutes later, and quitting
// installed nothing. Picking another channel no longer asks the question,
// see above, and this is the same loss on the build's own channel.
//
// On the real disk: an update is a program that is downloaded, unpacked and run.
func TestAPushLeavesTheBuildThatIsReady(t *testing.T) {
	const first, second = "0.4.0-main.abc1234", "0.4.0-main.abc1235"
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", first, "one"})
	f := &fakeBuilder{newest: "abc1234" + pushed[7:]}
	u, _ := testUpdating(t, cs, false, "main", "")
	u.after = never
	u.builder, u.github = f, &fakeGitHub{pulls: cs}
	u.state.Commit, u.state.Here = running, true
	cleanStaged(t, u)
	u.check()
	if s := u.State(); s.Phase != "ready" || s.Next != first {
		t.Fatalf("the newest commit's build was not taken: %+v", s)
	}
	staged := u.staged()

	f.mu.Lock()
	f.newest = pushed
	f.mu.Unlock()
	u.check()
	if s := u.State(); s.Phase != "ready" || s.Next != first || staged == "" || u.staged() != staged {
		t.Errorf("after a push: %+v, staged %q, was %q", s, u.staged(), staged)
	}

	// There and back, each looking at once by itself.
	ready := func(s UpdateState) bool { return s.Phase == "ready" || s.Phase == "current" }
	for _, turn := range []struct {
		name string
		do   func() error
	}{
		{"to Build on this Mac and back", func() error { return errors.Join(u.SetMode("build"), u.SetMode("")) }},
		{"to a pull request and back", func() error { return errors.Join(u.Follow("pr-20"), u.Follow("main")) }},
	} {
		if err := turn.do(); err != nil {
			t.Fatal(err)
		}
		if s := waitDone(t, u, turn.name, ready); s.Phase != "ready" || s.Next != first {
			t.Errorf("after a push, %s: %+v", turn.name, s)
		}
	}
	staged = u.staged()

	cs.publish(t, [3]string{"main", second, "two"})
	u.check()
	if s := u.State(); s.Phase != "ready" || s.Next != second || u.staged() == staged {
		t.Errorf("after the next build, with a newer commit pushed: %+v, staged %q", s, u.staged())
	}
}

// In the mode from GitHub, GitHub's build of the very commit a build made
// here was made of takes its place: the same code, signed with the
// Developer ID, so macOS keeps the app's permissions. Tim switched back
// from Build on this Mac on 19 December 2026 and was told Up to date. A
// build of the same commit that came from GitHub is the one running, and
// is not downloaded again.
func TestGitHubsBuildOfTheCommitMadeHereTakesItsPlace(t *testing.T) {
	const version = "0.4.0-main.abc1234"
	for _, c := range []struct {
		name  string
		here  bool
		taken bool
	}{
		{"made here", true, true},
		{"from GitHub", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cs := newChannelServer(t)
			cs.publish(t, [3]string{"main", version, "main"})
			u, _ := testUpdatingAs(t, cs, "main", "", version)
			// GitHub's API names no newer commit: the build of the one
			// running is taken all the same.
			u.github = &fakeGitHub{pulls: cs, newest: ""}
			u.after = never
			u.state.Commit, u.state.Here = "abc1234"+pushed[7:], c.here
			cleanStaged(t, u)
			u.checkNow()
			s := u.State()
			if c.taken && (s.Phase != "ready" || s.Next != version) {
				t.Errorf("GitHub's build of the commit made here was not taken: %+v", s)
			}
			if !c.taken && (s.Phase != "current" || u.staged() != "") {
				t.Errorf("the build running was downloaded again: %+v, staged %q", s, u.staged())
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

// A look that could not reach GitHub says so only until one that did: the
// build made here waits with nothing beside it again, and a commit that
// did not build is what the line says, as before the look. "Could not
// reach GitHub" stood there for good, issue 471.
func TestGitHubAnsweringAgainPutsTheLineBack(t *testing.T) {
	broken := "2222222" + pushed[7:]
	for name, c := range map[string]struct {
		ready, fails   bool
		phase, problem string
	}{
		"a build ready":                             {ready: true, phase: "ready"},
		"a commit that did not build":               {fails: true, phase: "failed", problem: "2222222 did not build. Retry builds it again."},
		"a build ready and a newer one that failed": {ready: true, fails: true, phase: "ready", problem: "2222222 did not build. Check builds it again."},
	} {
		t.Run(name, func(t *testing.T) {
			cs := newChannelServer(t)
			cs.publish(t, [3]string{"main", "0.4.0-main.1111111", "main"})
			f := &fakeBuilder{}
			u := buildingAs(t, cs, f, "main")
			github := func(newest string, fail error) {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.newest, f.fail = newest, fail
			}
			newest, builds := pushed, 0
			if c.ready {
				github(pushed, nil)
				u.check()
				builds++
			}
			if c.fails {
				newest = broken
				github(broken, errors.New("make: *** [app] Error 2"))
				u.check()
				builds++
			}
			said := u.State()
			if said.Phase != c.phase || said.Problem != c.problem {
				t.Fatalf("before the look that failed: %+v", said)
			}
			github("", nil)
			u.check()
			if s := u.State(); s.Phase != c.phase || !strings.HasPrefix(s.Problem, "Could not reach GitHub") {
				t.Fatalf("with GitHub out of reach: %+v", s)
			}
			github(newest, errors.New("nothing is built again"))
			u.check()
			if s := u.State(); s.Phase != said.Phase || s.Problem != said.Problem || s.Detail != said.Detail {
				t.Errorf("GitHub answering again says %q %q %q, want %q %q %q", s.Phase, s.Problem, s.Detail, said.Phase, said.Problem, said.Detail)
			}
			if got := f.builds(); len(got) != builds {
				t.Errorf("built %v, want no build again", got)
			}
		})
	}
}

// A newer commit found while a build is ready takes the line's words away
// as its own build starts: they were of the look or the commit before.
func TestANewerCommitBuildingBesideAReadyOneSaysNothingOfTheLast(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.4.0-main.1111111", "main"})
	f := &fakeBuilder{newest: pushed}
	c := buildingAs(t, cs, f, "main")
	c.check()
	f.mu.Lock()
	f.newest = ""
	f.mu.Unlock()
	c.check()
	f.mu.Lock()
	f.newest = "2222222" + pushed[7:]
	f.hold, f.started = make(chan struct{}), make(chan string)
	f.mu.Unlock()
	done := make(chan struct{})
	go func() { defer close(done); c.check() }()
	<-f.started
	if s := c.State(); s.Phase != "ready" || s.Problem != "" {
		t.Errorf("while the newer commit is built: %+v", s)
	}
	close(f.hold)
	<-done
}

// Whether a pull request is this repository's own never changes, so one
// found to be is built while GitHub's API cannot be asked, and the build
// here is all there is. One never found to be is not. The channel list
// plays no part: built here, a pull request is built while the list is
// down too.
func TestAPullRequestFoundOursIsBuiltWhileTheAPIIsDown(t *testing.T) {
	cs := newChannelServer(t)
	cs.mu.Lock()
	cs.status = http.StatusServiceUnavailable
	cs.mu.Unlock()
	f := &fakeBuilder{newest: pushed}
	c := buildingAs(t, cs, f, "pr-20")
	c.checkNow()
	later := "2222222" + pushed[7:]
	f.mu.Lock()
	f.newest, f.openFail = later, errors.New("GitHub answered 403 Forbidden to the open pull requests")
	f.mu.Unlock()
	c.checkNow()
	if s := c.State(); s.Phase != "ready" || s.NextCommit != later {
		t.Errorf("with the API down: %+v, built %v", s, f.builds())
	}

	// Another app, whose folder keeps no list of GitHub's.
	cs.mu.Lock()
	cs.kept = nil
	cs.mu.Unlock()
	other := buildingAs(t, cs, &fakeBuilder{newest: pushed, openFail: errors.New("GitHub answered 403 Forbidden")}, "pr-20")
	other.checkNow()
	if s := other.State(); s.Phase != "failed" || len(other.builder.(*fakeBuilder).builds()) != 0 {
		t.Errorf("a pull request never found ours was built with the API down: %+v", s)
	}
}

// Built here, a Check keeps the open pull requests GitHub named, and an
// app started again while its API cannot be asked lists them and says
// GitHub did not answer, rather than main alone. Issue 340.
func TestBuiltHereThePullRequestsNamedLastAreListedWhileTheAPIIsDown(t *testing.T) {
	cs := newChannelServer(t)
	first := buildingAs(t, cs, &fakeBuilder{newest: pushed}, "main")
	first.checkNow()
	cs.mu.Lock()
	kept := slices.Clone(cs.kept)
	cs.mu.Unlock()
	if len(kept) != 1 || kept[0].Number != 20 || !kept[0].Ours {
		t.Fatalf("a Check kept %+v, want pr-20, ours", kept)
	}
	first.shutDown()

	c := buildingAs(t, cs, &fakeBuilder{newest: pushed, openFail: errors.New("GitHub answered 503 Service Unavailable to the open pull requests")}, "main")
	c.checkNow()
	if s := c.State(); channelIDs(s) != "main pr-20" || !s.Unlisted {
		t.Errorf("with the API down after a restart: listed %q, unlisted %v", channelIDs(s), s.Unlisted)
	}
}
