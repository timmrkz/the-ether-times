package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"ethertimes/engine"
	"ethertimes/internal/keys"
	"ethertimes/internal/wake"
	"ethertimes/updates"
	"ethertimes/updates/build"
	"ethertimes/updates/github"
)

// What the build workflow says about a build, with -ldflags -X. A build
// made by make leaves them empty: it has no channel, and its version is the
// engine's with -local after it. buildHere is 1 in a build the app made of
// a channel on this Mac, which says the rest as the workflow would, see
// updates/build.
var (
	buildVersion string
	buildChannel string
	buildCommit  string
	buildHere    string
)

// The public half of the update key. Every build trusts this key and no
// other. Empty until the key is made, see docs/UPDATES.md.
//
//go:embed update-key.txt
var updateKeyText string

// checkEvery is how often a build from a channel looks for a newer one. The
// channel list is a few hundred bytes, and a pull request gets a new build
// a few minutes after each push. It was ten minutes, and the app learned
// that a commit was being built only at that look: a build that took four
// minutes reached the app up to ten minutes after it was published. Once a
// minute, the app hears of a push while its build is still running, and
// from then on looks every checkBuilding.
const checkEvery = time.Minute

// checkBuilding is how often it looks while the channel followed has a
// commit being built. A build takes a few minutes, and at the pace above
// it was found up to a minute after it was there. A look is one small
// file and, with the GitHub token, a few calls to GitHub's API, one for
// each pull request listed among them. Most are answers of no change,
// which count against no limit, so about three a minute at this pace
// count against the token's 5,000 an hour, and one more for each pull
// request a push moved and each step the build comes on by. Only a build
// it does not have yet is downloaded. How long the build still takes is
// worked out again on each look, see github.Left.
const checkBuilding = 20 * time.Second

// nextCheck is how long to wait before looking again.
func nextCheck(s UpdateState) time.Duration {
	if s.Building != "" {
		return checkBuilding
	}
	return checkEvery
}

func runningVersion() string {
	if buildVersion != "" {
		return buildVersion
	}
	return engine.Version + "-local"
}

// UpdateState is everything the interface shows about updates.
type UpdateState struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	// Channel is where the running build came from, empty for one made by
	// make.
	Channel string `json:"channel"`
	// Off says why this build does not update itself, empty when it does.
	Off      string          `json:"off"`
	Channels []UpdateChannel `json:"channels"`
	// Unlisted says GitHub did not answer which pull requests are open
	// the last time it was asked, so Channels lists those it named last,
	// kept in updates.json over a restart, or main alone when it never
	// has. The next look asks again. On 20 December 2026 GitHub answered
	// 503 for a minute, and Tim saw main alone with nothing saying why.
	Unlisted bool `json:"unlisted"`
	// Picked is the channel picked in the app, and Follows the one followed
	// now: the one picked, or with none picked the one this build came from.
	Picked  string `json:"picked"`
	Follows string `json:"follows"`
	// Gone is the channel followed when it is not open any more, a
	// pull request merged or closed. Nothing is downloaded for it, and
	// nothing else is either until another channel is picked. Whenever it
	// is set, Phase is gone, see settle.
	Gone string `json:"gone"`
	// Ended is what became of the pull request in Gone, as GitHub says:
	// merged, closed, or empty when it does not say.
	Ended string `json:"ended"`
	// Building is the newest commit of the channel followed when its build
	// has not come yet, so the page does not offer the build there is as
	// the newest. Empty when the build is the newest.
	Building string `json:"building"`
	// Left is how long the build in Building still takes, about, see
	// github.Left. Nil with none being built, and when GitHub does not
	// say. It is worked out again on every look, every checkBuilding.
	Left *github.Left `json:"left"`
	// Failed is the newest commit of the channel followed when its build
	// ended without one, so the page says that build failed rather than
	// that the build there is up to date. Empty when there is none, and
	// while a commit is being built.
	Failed string `json:"failed"`
	// Phase is "", checking, current, gone, downloading, building, ready,
	// failed or unstarted, the channel's newest build went in before and
	// did not say it started, see trial.go.
	Phase string `json:"phase"`
	// Mode is how a newer build comes: "" from GitHub, downloaded, or
	// "build", made on this Mac from the channel's newest commit, see
	// updates/build. CanBuild says whether this Mac has what a build
	// needs, so the page offers the mode only there. Here says the build
	// running was made on this Mac. Step is the step a build is at:
	// fetch, make or stage.
	Mode       string `json:"mode"`
	CanBuild   bool   `json:"canBuild"`
	Here       bool   `json:"here"`
	Step       string `json:"step"`
	Next       string `json:"next"`
	NextName   string `json:"nextName"`
	NextCommit string `json:"nextCommit"`
	// Checked is when the last check ended, whatever it found, so the
	// interface can say a check really happened.
	Checked time.Time `json:"checked"`
	Written int64     `json:"written"`
	Total   int64     `json:"total"`
	// Problem is what went wrong in a person's words, with what to do.
	// Detail is what the system said, as it said it, for a report.
	Problem string `json:"problem"`
	Detail  string `json:"detail"`
	// NotIn is why the last build that was to go in did not, as the step
	// that puts it in place said, see takeStep. It stays until Check or a
	// pick. Empty when it went in.
	NotIn string `json:"notIn"`
}

// settle keeps the state saying one thing. A channel followed that has
// left the list is gone, whatever the last check said and whatever a
// download went on to do: the list read for the page set Gone and left the
// phase as it was, so the page called the pull request closed in the list
// and Not checked yet under it, and a build that was ready went in on the
// way out while the page said its pull request was closed. Every change to
// the state ends here, so the two can never disagree.
func (s *UpdateState) settle() {
	if s.Gone == "" {
		return
	}
	s.Phase = "gone"
	s.Next, s.NextName, s.NextCommit, s.Written, s.Total = "", "", "", 0, 0
}

// UpdateChannel is a channel as the interface lists it.
type UpdateChannel struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	// Conflict is true for a pull request that no longer merges into
	// main. Its build can still be installed, see updates.Build.
	Conflict bool `json:"conflict"`
	// NoBuild is true, from GitHub, for a channel with no build published
	// yet: its entry was looked for and is not there, see
	// updates.List.NoBuild.
	NoBuild bool `json:"noBuild"`
}

// updating finds, fetches and installs a newer build, through Wails'
// updater and each channel's entry. See docs/UPDATES.md.
type updating struct {
	// u is the updater that looks. Every build is downloaded by an updater
	// of its own, see download, and the one whose build is ready is held.
	u   *updater.Updater
	src *updates.Source
	// cfg is how every updater here is set up, and fresh makes one for a
	// download. Restart quits the app through the updater that holds the
	// build, so in the app it is the app's.
	cfg   updater.Config
	fresh func() *updater.Updater
	// own is the channel this build came from, empty for a build made on
	// the Mac. It never changes.
	own string
	// version is the build running, runningVersion() when it is empty. A
	// test names one of its own.
	version string

	mu    sync.Mutex
	state UpdateState
	// held is the build that is ready, an updater that downloaded it or a
	// build made here, nil when none is. It is replaced only once a newer
	// build has fully arrived and passed its checks, so quitting always
	// has the newest build that is whole.
	held staged
	// builder makes a build on this Mac, in the mode build, nil where
	// there is none. builtFailed is the commit whose build here last
	// failed, which is not built again by itself, only by Check or a
	// pick, so a broken commit does not take the processor every minute,
	// and why it failed, for a look to say it again, see notBuilt.
	builder     localBuilder
	builtFailed struct{ commit, why string }
	// passedHere is set once GitHub had a build of this build's own
	// channel that may take the place of the one made here, see
	// newerThanHere.
	passedHere bool
	// github reads what is happening on GitHub with the token from
	// Settings, one for both ways of updating. Nil reads nothing.
	github askGitHub
	// coming is what GitHub said last of the build of the followed
	// channel's newest commit, see askComing. asks counts the asks
	// started, so only the newest that answers counts, and refusedSaid
	// is set once a refused token was written to the log.
	coming comingFact
	// usual is how long a build usually took when a time left was first
	// said of commit. It stays as it is while that commit is built, also
	// over an ask GitHub did not answer: another channel's build published
	// meanwhile would move what is said to be done back.
	usual struct {
		commit string
		took   time.Duration
	}
	asks        int
	refusedSaid bool
	// states is what GitHub said last of each pull request the page
	// lists, and of the one followed, see askStates. A pull request it
	// does not hold is said as the list says it. askingStates is set
	// while an ask runs, so asks never overlap, and statesAgain when an
	// ask was wanted while one ran, so it starts once that one ends: the
	// builds read meanwhile may list pull requests it did not ask about.
	states       map[string]github.State
	askingStates bool
	statesAgain  bool
	// ours is the pull requests GitHub's API said are this repository's
	// own, see github.Pull, which a build here goes on trusting while the
	// API cannot be asked.
	ours map[string]bool
	// list is the builds last read, from their entries, and pulls the
	// open pull requests last read. From GitHub the page lists those with
	// a build, and built here all of them, so a pull request whose build
	// GitHub never published can be built here.
	list                updates.List
	listRead, pullsRead bool
	pulls               []github.Pull
	// loadPulls and savePulls keep the open pull requests GitHub's API
	// named last, in updates.json, so a start whose first ask fails
	// still lists them, see keepPulls. Nil keeps them nowhere. kept is
	// what was kept last, so an answer that changed nothing writes
	// nothing.
	loadPulls func() []github.Pull
	savePulls func([]github.Pull) error
	kept      []github.Pull
	// loadMode and saveMode keep the mode, in updates.json beside the
	// channel. Nil keeps it nowhere.
	loadMode func() string
	saveMode func(string) error
	// checking is set while a check runs. again is set when a check was
	// asked for while one ran, so the one running looks once more when it
	// is done. Picking a channel during a download must not be lost. Both
	// are only ever read and written together, see check.
	checking bool
	again    bool
	// byHand is set by a pick or by Check, so the check it starts takes
	// even a build that did not start before. A check the app makes by
	// itself does not, see trial.go.
	byHand bool
	// behind is set while a check runs when the entry named an older
	// build of this build's channel than one already taken, see
	// updates.Source.Behind, so the check keeps a build that is ready.
	behind bool
	// behindSaid is the build entryBehind last wrote to the log, so an
	// entry that stays behind is said once, not on every look.
	behindSaid string
	// changed tells whoever waits on the state of every change to it, of
	// a check asked for while one runs, and of a check that has ended, see
	// wake. Only the tests wait on it.
	changed wake.Wake
	// ended is told when a check has decided it is done, before it has
	// returned. Nil but in the tests, which hold a check there.
	ended    func()
	lastSent time.Time
	// listed is when the channels were last read for the settings.
	listed time.Time

	// picking keeps two picks from writing updates.json at once.
	picking sync.Mutex
	// round counts picks. A check belongs to the pick it started under, and
	// once another channel is picked, whatever it goes on to find is thrown
	// away rather than shown: a download of the channel before, finishing
	// after the pick, would otherwise have the last word. stop cancels the
	// check in hand, so the new channel's check starts at once. The
	// download it waited for goes on into the cache, see updates/fetch.go,
	// and going back to that channel finds it there or on its way.
	round int
	stop  context.CancelFunc
	emit  func(UpdateState)
	// made counts the changes to the state, and sent is the change whose
	// state the screen was told last, under sending, see send.
	made    uint64
	sending sync.Mutex
	sent    uint64
	// idle says whether no work runs, and when none does it takes no new
	// work until reopen is called, see queue.closeIfIdle.
	idle func() (reopen func(), ok bool)
	// load and save keep the picked channel, in updates.json beside the
	// settings. Not in the settings themselves: the settings screen saves
	// what it read, and would put back a channel picked since.
	load func() string
	save func(string) error
	// install starts the step that puts a ready build in place once the
	// app has quit, see install.go, and on Relaunch also opens it. quit
	// quits the app, after Relaunch started the step. relaunching is set
	// once Relaunch has begun.
	install     func(target, from, version string, open bool) error
	quit        func()
	relaunching bool
	// readied is told once a newer build is ready for Relaunch. Nil in a
	// test.
	readied func()
	// failed is the build that last did not start, which is not taken by
	// itself again, and started says this build started, once. Both are
	// about the app's folder, see trial.go.
	failed      func() string
	started     func()
	startedOnce sync.Once
	// stepSaid is how the last step ended, once, see takeEnded in
	// trial.go. Nil reads nothing.
	stepSaid func() (stepEnd, bool)
	// app is the .app the build is put in place of, runningApp when it
	// is empty. A test names one of its own.
	app func() string
	// leaving is set once quitting has started putting the build held in
	// place. From then on, as after Relaunch, nothing removes that build,
	// whatever arrives after it: the step that puts it in place reads it
	// once the app is gone.
	leaving bool
	// now is the clock how long a build still takes is worked out by,
	// time.Now unless a test hands in its own.
	now func() time.Time
	// looking is set once the loop that looks now and then has started,
	// see loop. after is the wait between two looks, which ends when the
	// channel it gives says so, nextCheck from now unless a test hands
	// the looks in itself.
	looking bool
	after   func(UpdateState) <-chan time.Time
	// life ends with shutDown, and every check runs under it. halted is
	// set then, under c.mu, so no check and no loop starts after it, and
	// running counts the checks and the loop that are still going, which
	// shutDown waits for.
	life    context.Context
	end     context.CancelFunc
	halted  bool
	running sync.WaitGroup
}

type updatesFile struct {
	Follow string `json:"follow"`
	// Mode is how a newer build comes, see UpdateState.Mode.
	Mode string `json:"mode,omitempty"`
	// Pulls are the open pull requests GitHub's API named last, see
	// updating.loadPulls.
	Pulls []github.Pull `json:"pulls,omitempty"`
}

// staged is a build that is ready, where it was put to go in: an updater
// that unpacked a download, or a build made here.
type staged interface{ DownloadedPath() string }

// localBuilder is what makes a build on this Mac, *build.Builder in the
// app.
type localBuilder interface {
	Newest(ctx context.Context, channel string) (string, error)
	Build(ctx context.Context, channel, commit string) (build.Built, error)
}

// askGitHub is what reads what is happening on GitHub, *github.Client in
// the app: the open pull requests, a channel's newest commit, and what
// became of its build.
type askGitHub interface {
	Open(ctx context.Context) ([]github.Pull, error)
	Head(ctx context.Context, channel string) (string, error)
	Coming(ctx context.Context, commit string) (github.Build, error)
	State(ctx context.Context, number int) (github.State, error)
}

// comingFact is what GitHub said of the build of a channel's newest
// commit. ok is false when it said nothing: no key, or no answer.
type comingFact struct {
	channel, commit string
	build           github.Build
	ok              bool
	ask             int
}

// githubAPI is GitHub's REST API, which says which pull requests are open.
const githubAPI = "https://api.github.com"

func newUpdating(u *updater.Updater, quit func(), st *store, idle func() (func(), bool), emit func(UpdateState)) *updating {
	c := &updating{
		own:  buildChannel,
		idle: idle,
		emit: emit,
		// Every build is downloaded by an updater of its own, and Relaunch
		// quits the app through the one that holds it.
		fresh: func() *updater.Updater { return updater.New(quitHost{quit: quit}) },
		load: func() string {
			var f updatesFile
			st.load("updates.json", &f)
			return f.Follow
		},
		// The channel and the mode are one file, each written with the
		// other as it is, under picking.
		save: func(ch string) error {
			var f updatesFile
			st.load("updates.json", &f)
			f.Follow = ch
			return st.save("updates.json", f)
		},
		loadMode: func() string {
			var f updatesFile
			st.load("updates.json", &f)
			return f.Mode
		},
		saveMode: func(mode string) error {
			var f updatesFile
			st.load("updates.json", &f)
			f.Mode = mode
			return st.save("updates.json", f)
		},
		loadPulls: func() []github.Pull {
			var f updatesFile
			st.load("updates.json", &f)
			return f.Pulls
		},
		savePulls: func(pulls []github.Pull) error {
			var f updatesFile
			st.load("updates.json", &f)
			f.Pulls = pulls
			return st.save("updates.json", f)
		},
		install:  startInstall,
		quit:     quit,
		failed:   func() string { return failedBuild(appFolder()) },
		stepSaid: func() (stepEnd, bool) { return takeEnded(afero.NewOsFs(), appFolder()) },
		started: func() {
			if err := endTrial(appFolder(), runningApp(), runningVersion()); err != nil {
				theLog.line(zerolog.ErrorLevel, "updates").Err(err).Msg("the build before could not be let go of")
			}
		},
	}
	exe, _ := os.Executable()
	// Each channel's build is read from its own entry, of the channels
	// GitHub's API says are open, so the channel list the workflow wrote
	// is not read, see docs/decisions/2026-12-18-the-app-asks-github.md.
	src := &updates.Source{Entries: updates.EntriesURL, Client: &http.Client{}, Channels: c.entryChannels}
	// The builds already downloaded, so going back to a channel has its
	// build at once. In the user's caches, which is where macOS expects a
	// file that can always be fetched again.
	if dir, err := os.UserCacheDir(); err == nil {
		src.Cache = filepath.Join(dir, "The Ether Times", "builds")
	}
	// When the newest build taken of each channel was made, so an older
	// one is never taken in its place, see updates.Order. A file of its
	// own beside updates.json, which a pick writes whole.
	src.Order = &updates.Order{
		Load: func() map[string]time.Time {
			var made map[string]time.Time
			st.load("update-order.json", &made)
			return made
		},
		Save: func(made map[string]time.Time) error { return st.save("update-order.json", made) },
	}
	c.setUp(u, updateKeyText, src, exe, runtime.GOOS)
	c.github = &github.Client{
		API:  githubAPI + "/repos/" + github.RepoOf(updates.Repository),
		Repo: github.RepoOf(updates.Repository),
		HTTP: &http.Client{Timeout: 30 * time.Second},
		Key: func() string {
			key, _ := st.keys.Get(keys.GitHub)
			return key
		},
		Now: time.Now,
	}
	c.setUpBuilds(exe)
	return c
}

// quitHost is what an updater of one download is attached to. The app
// shows updates through its own events, so the updater's go nowhere, and
// its window is never asked for. Restart quits the app through it.
type quitHost struct{ quit func() }

func (quitHost) Emit(string, ...any) bool                              { return false }
func (quitHost) OnEvent(string, func(any)) func()                      { return func() {} }
func (quitHost) OpenWindow(updater.WindowOptions) updater.WindowHandle { return nil }
func (h quitHost) Quit() {
	if h.quit != nil {
		h.quit()
	}
}

// setUp decides whether this build can update itself at all, and if it
// can, hands Wails' updater the source and the key.
//
// A build made on the Mac starts out following nothing, whatever
// updates.json says. It is a build somebody made on purpose, not one that
// came from a channel, so the channel an earlier build followed is not
// carried over to it: Tim made one and found it following the pull request
// an earlier build had picked. updates.json stays as it is, for the builds
// from a channel that read it.
func (c *updating) setUp(u *updater.Updater, keyText string, src *updates.Source, exe, goos string) {
	c.life, c.end = context.WithCancel(context.Background())
	if c.version == "" {
		c.version = runningVersion()
	}
	c.state = UpdateState{
		Version: c.version,
		Commit:  buildCommit,
		Channel: c.own,
		Here:    buildHere == "1",
	}
	if c.own != "" {
		c.state.Picked = c.load()
	}
	if c.loadMode != nil && c.loadMode() == "build" {
		c.state.Mode = "build"
	}
	// The open pull requests GitHub named last, listed until it answers
	// again. The file is the app's own, but it is held to what a pull
	// request can be all the same.
	if c.loadPulls != nil {
		c.kept = github.Clean(c.loadPulls())
		c.pulls = c.kept
		for _, p := range c.kept {
			if p.Ours {
				if c.ours == nil {
					c.ours = map[string]bool{}
				}
				c.ours[p.Channel()] = true
			}
		}
	}
	if c.now == nil {
		c.now = time.Now
	}
	if c.after == nil {
		c.after = func(s UpdateState) <-chan time.Time { return time.After(nextCheck(s)) }
	}
	key, err := updates.PublicKey(keyText)
	switch {
	case err != nil:
		c.state.Off = "The update key built into this app is not a key."
	case key == nil:
		c.state.Off = "This build has no update key yet, so it cannot tell a build of ours from anybody else's."
	case goos != "darwin":
		c.state.Off = "Only the Mac app updates itself, for now."
	case !strings.Contains(filepath.ToSlash(exe), ".app/"):
		c.state.Off = "Only the app updates itself. This is the program on its own, not The Ether Times.app."
	case setAside(appFolder(), bundleOf(exe)):
		// Nothing can go in its place, since the step that puts a build
		// in empties that folder first, see handOver in trial.go.
		c.state.Off = "An update set this copy of The Ether Times aside, so it cannot update itself. Quit it and open the one in Applications. If none is there, download the app again."
	}
	if c.state.Off != "" {
		return
	}
	src.Own = c.own
	src.Key = key
	src.Picked = c.picked
	src.Seen = c.seen
	src.Progress = c.progress
	src.Behind = c.entryBehind
	// The running app, whose files a build put together from its parts
	// takes when they are the same, so an update downloads only what
	// changed. See docs/UPDATES.md.
	if i := strings.Index(filepath.ToSlash(exe), ".app/"); i >= 0 {
		src.App = os.DirFS(exe[:i+len(".app")])
	}
	src.Pieced = pieced
	src.Here = c.here
	c.cfg = updater.Config{
		CurrentVersion: c.state.Version,
		Providers:      []updater.Provider{src},
		PublicKey:      key,
		Window:         updater.WindowNone,
	}
	if c.fresh == nil {
		c.fresh = func() *updater.Updater { return updater.New(quitHost{}) }
	}
	err = u.Init(c.cfg)
	if err != nil {
		c.state.Off = "The updater did not start: " + err.Error()
		return
	}
	c.u, c.src = u, src
}

// start looks at once, and then now and then, for a build from a channel.
// At once, because the moment the app is opened is when a newer build is
// wanted: it used to wait five seconds first, and a person who opened the
// app to try a change sat on the Updates page waiting for it to start.
// The first answer reaches the interface when it asks, since nothing is
// on screen yet to hear the event. A build made on the Mac follows
// nothing when it starts, so there is nothing to look for, and it starts
// looking once a channel is picked, see Follow.
//
// The looks go on while a build is ready, so a newer commit replaces the
// build waiting for a relaunch, see checkOnce.
func (c *updating) start() {
	if c.u == nil || c.own == "" {
		return
	}
	c.loop()
}

// loop starts looking at once and then now and then, the first time it is
// called. It says whether it started, so a pick that starts it does not
// look a second time.
func (c *updating) loop() bool {
	c.mu.Lock()
	started := c.looking || c.halted
	c.looking = true
	if !started {
		c.running.Add(1)
	}
	c.mu.Unlock()
	if started {
		return false
	}
	// No recover: every look runs behind one, so one that ends on a fault
	// is followed by the next.
	go func() {
		defer c.running.Done()
		for {
			behind("updates", aLook, c.check)
			select {
			case <-c.life.Done():
				return
			case <-c.after(c.State()):
			}
		}
	}()
	return true
}

func (c *updating) State() UpdateState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stateLocked()
}

// stateLocked is a copy of the state, with c.mu held.
func (c *updating) stateLocked() UpdateState {
	s := c.state
	s.Channels = append([]UpdateChannel(nil), c.state.Channels...)
	return s
}

// change changes the state and tells the screen.
func (c *updating) change(f func(*UpdateState)) {
	c.send(c.apply(f))
}

// apply makes a change to the state, and returns a copy of the state it
// left and the number of the change.
func (c *updating) apply(f func(*UpdateState)) (UpdateState, uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f(&c.state)
	c.state.settle()
	c.lastSent = time.Now()
	c.changed.WakeLocked()
	c.made++
	return c.stateLocked(), c.made
}

// send tells the screen a state that change n left, unless the screen was
// told a later one. Two changes leave c.mu in one order and may reach
// send in the other, and the screen then showed the older state for good:
// the download of the channel before, after a pick. The later state holds
// every change the older one did, so nothing is lost by leaving it out.
func (c *updating) send(s UpdateState, n uint64) {
	if c.emit == nil {
		return
	}
	c.sending.Lock()
	defer c.sending.Unlock()
	if n <= c.sent {
		theLog.line(zerolog.DebugLevel, "updates").Uint64("change", n).Uint64("sent", c.sent).
			Msg("a state older than the one on screen was not sent")
		return
	}
	c.sent = n
	c.emit(s)
}

func (c *updating) picked() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state.Picked
}

// here says the build running was made on this Mac, see updates.Source.Here.
func (c *updating) here() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state.Here
}

// seen keeps the builds a look read, and lists them. A channel found to
// have no build whose entry this look could not read, or was called off
// before it read, is still said to have none, as fetchEntries keeps the
// builds it had: its words went and came back for one failed read.
func (c *updating) seen(l updates.List) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, channel := range c.list.NoBuild {
		if _, built := l.Find(channel); !built && !slices.Contains(l.NoBuild, channel) {
			l.NoBuild = append(l.NoBuild, channel)
		}
	}
	c.list, c.listRead = l, true
	c.factsLocked(&c.state)
	c.listLocked(&c.state)
	c.askStatesLocked()
	c.state.settle()
	c.changed.WakeLocked()
}

// factsLocked says in s whether a newer commit of the channel followed is
// being built, or its build failed, with c.mu held: from what GitHub said
// of it, see askComing. With no answer from GitHub, nothing is said.
// Never of the commit its build is of.
func (c *updating) factsLocked(s *UpdateState) {
	s.Building, s.Failed, s.Left = "", "", nil
	followed := updates.Followed(s.Picked, c.own)
	b, ok := c.list.Find(followed)
	switch {
	case followed == "":
	case c.coming.ok && c.coming.channel == followed:
		if ok && sameCommit(b.Commit, c.coming.commit) {
			return
		}
		switch c.coming.build.What {
		case github.Building:
			s.Building = c.coming.commit
			if !c.listRead {
				return
			}
			if c.usual.commit != c.coming.commit {
				c.usual.commit, c.usual.took = c.coming.commit, c.list.Usual()
			}
			s.Left = c.coming.build.Left(c.now(), c.usual.took)
		case github.Failed:
			s.Failed = c.coming.commit
		}
	}
}

// askComing asks GitHub for the followed channel's newest commit and
// what became of its build, beside the look of round, so it adds no time
// to the look, and says so on the page once it is known. publish.yml
// wrote that into the list on every start of a build, and on 18 December
// 2026 those runs used up the workflows' calls to GitHub's API, see
// docs/decisions/2026-12-18-the-app-asks-github.md. Only with the GitHub
// token from Settings: with none, or no answer, the page says nothing of
// it. A commit there is a build of is not asked about, so a
// look with nothing on its way is one call, mostly an answer of no
// change, which counts against no limit.
func (c *updating) askComing(ctx context.Context, round int) {
	c.mu.Lock()
	followed := updates.Followed(c.state.Picked, c.own)
	listed, _ := c.list.Find(followed)
	c.asks++
	fact := comingFact{channel: followed, ask: c.asks}
	c.mu.Unlock()
	if c.github == nil || followed == "" {
		return
	}
	commit, err := c.github.Head(ctx, followed)
	if err == nil {
		fact.commit = commit
		if !sameCommit(listed.Commit, commit) {
			fact.build, err = c.github.Coming(ctx, commit)
		}
	}
	fact.ok = err == nil
	c.mu.Lock()
	refused := github.Refused(err)
	say := refused && !c.refusedSaid
	c.refusedSaid = refused
	c.mu.Unlock()
	switch {
	case say:
		theLog.line(zerolog.WarnLevel, "updates").Err(err).
			Msg("GitHub refused the token from Settings, so the page does not say whether a newer commit is being built")
	case err != nil && !errors.Is(err, github.ErrNoKey) && ctx.Err() == nil:
		theLog.line(zerolog.DebugLevel, "updates").Str("channel", followed).Err(err).
			Msg("GitHub could not say whether a newer commit is being built, so the page says nothing of it")
	}
	c.changeIn(round, func(s *UpdateState) {
		// An ask started before another that answered already says
		// what was, not what is.
		if fact.ask < c.coming.ask {
			return
		}
		// The jobs of a build may go unread once, which takes nothing
		// away of when it began.
		if was := c.coming; fact.ok && fact.build.What == github.Building && fact.build.Begun.IsZero() &&
			was.commit == commit && was.channel == followed && was.build.What == github.Building {
			fact.build = was.build
		}
		c.coming = fact
		c.factsLocked(s)
	})
}

// pullsSeen keeps the open pull requests GitHub's API answered, and
// lists them in the mode build.
func (c *updating) pullsSeen(pulls []github.Pull) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pulls, c.pullsRead = pulls, true
	c.state.Unlisted = false
	for _, p := range pulls {
		if p.Ours {
			if c.ours == nil {
				c.ours = map[string]bool{}
			}
			c.ours[p.Channel()] = true
		}
	}
	c.listLocked(&c.state)
	c.askStatesLocked()
	c.state.settle()
	c.changed.WakeLocked()
}

// listLocked lists the channels of the mode in s, with c.mu held: main
// and the open pull requests of this repository's own branches, as
// GitHub's API says, from GitHub those with a build to download, as
// their entries say, and built here all of them, whether a build of them
// was published or not. Each says whether the channel followed is there,
// or has gone.
func (c *updating) listLocked(s *UpdateState) {
	fromGitHub := s.Mode != "build"
	named := c.pullsRead || len(c.pulls) > 0
	if fromGitHub && !c.listRead && !named || !fromGitHub && !named {
		// Nothing read or kept yet for this mode: what the page lists
		// stays.
		return
	}
	var chans []UpdateChannel
	listed := func(channel string) bool {
		return slices.ContainsFunc(chans, func(ch UpdateChannel) bool { return ch.ID == channel })
	}
	// From GitHub, a channel says it has no build yet once its entry was
	// looked for and was not there, never before: it said so of every
	// channel for a moment after Build on this Mac, which reads no entry.
	// Built here, every channel is built here.
	add := func(channel, name string) {
		// One GitHub says is merged or closed has gone, whatever else
		// still names it.
		if st, ok := c.states[channel]; ok && !st.Open || listed(channel) {
			return
		}
		b, _ := c.list.Find(channel)
		if name == "" {
			name = b.Name
		}
		ch := UpdateChannel{ID: channel, Name: name, Conflict: c.conflictLocked(channel)}
		if fromGitHub {
			ch.Version, ch.NoBuild = b.Version, slices.Contains(c.list.NoBuild, channel)
		}
		chans = append(chans, ch)
	}
	add("main", "main")
	// The open pull requests GitHub named, this run or, kept in
	// updates.json, an earlier one.
	for _, p := range c.pulls {
		if !p.Ours {
			continue
		}
		name := p.Title
		if name == "" {
			name = "Pull request " + strconv.Itoa(p.Number)
		}
		add(p.Channel(), name)
	}
	if !c.pullsRead {
		// GitHub has not said this run which pull requests are open:
		// those whose builds were read too, and the one followed.
		if fromGitHub {
			for _, b := range c.list.Channels {
				add(b.Channel, "")
			}
		}
		if followed := updates.Followed(s.Picked, c.own); updates.ValidChannel(followed) {
			add(followed, "")
		}
	}
	s.Channels = chans
	s.Follows, s.Gone, s.Ended = "", "", ""
	followed := updates.Followed(s.Picked, c.own)
	if followed == "" {
		return
	}
	if slices.ContainsFunc(chans, func(ch UpdateChannel) bool { return ch.ID == followed }) {
		s.Follows = followed
		return
	}
	s.Gone = followed
	if st, ok := c.states[followed]; ok {
		s.Ended = st.Ended()
	}
}

// conflictLocked says whether the pull request of channel no longer
// merges into main, with c.mu held, as GitHub said last, see askStates.
// With no token GitHub is not asked, and nothing is said.
func (c *updating) conflictLocked(channel string) bool {
	return c.states[channel].Conflict
}

// maxStates is the most pull requests a look asks GitHub about. The page
// lists the open ones, a handful.
const maxStates = 30

// askStatesLocked starts asking GitHub what became of each pull request
// the page lists, and of the one followed, with c.mu held, once the
// channels are read, so it knows which. One ask at a time: one wanted
// while another runs starts once that one ends, see statesAgain. The ask
// started when the open pull requests are read names only the one
// followed, since the builds are not read yet, and the pull requests the
// builds add were left until the next look, a minute later, or never in
// a test that looks only when it asks, issue 339. It runs beside the look
// and adds no time to it.
func (c *updating) askStatesLocked() {
	if c.github == nil || c.life == nil || c.halted {
		return
	}
	if c.askingStates {
		c.statesAgain = true
		return
	}
	var asked []string
	add := func(channel string) {
		if strings.HasPrefix(channel, "pr-") && !slices.Contains(asked, channel) && len(asked) < maxStates {
			asked = append(asked, channel)
		}
	}
	add(updates.Followed(c.state.Picked, c.own))
	if c.state.Mode == "build" {
		for _, p := range c.pulls {
			if p.Ours {
				add(p.Channel())
			}
		}
	} else {
		for _, b := range c.list.Channels {
			add(b.Channel)
		}
	}
	if len(asked) == 0 {
		return
	}
	c.askingStates = true
	c.running.Add(1)
	go func() {
		defer c.running.Done()
		behind("updates", "asking GitHub what became of the pull requests", func() {
			ctx, cancel := context.WithTimeout(c.life, time.Minute)
			defer cancel()
			c.askStates(ctx, asked)
		}, func(any) {
			// Ended, or no later look would ask again.
			c.mu.Lock()
			defer c.mu.Unlock()
			c.endAskLocked()
		})
	}()
}

// askStates asks GitHub what became of each pull request in asked, and
// lists them by that: whether each conflicts with main, and whether the
// one followed was merged or closed. Each is one call, mostly an answer
// of no change, which counts against no limit until the pull request,
// its checks or main change. publish.yml wrote that into the list once a
// build ended, and the app asks GitHub itself so the list can go, see
// docs/decisions/2026-12-18-the-app-asks-github.md. Only with the GitHub
// token from Settings. A pull request GitHub does not answer for keeps
// what it said last, and one it never answered for is said nothing of. So
// does whether one conflicts, while GitHub works it out again after a
// push: on every merge into main every pull request lost its mark for a
// look.
func (c *updating) askStates(ctx context.Context, asked []string) {
	answers := map[string]github.State{}
	for _, channel := range asked {
		n, err := strconv.Atoi(strings.TrimPrefix(channel, "pr-"))
		if err != nil {
			continue
		}
		st, err := c.github.State(ctx, n)
		if err != nil {
			if !errors.Is(err, github.ErrNoKey) && ctx.Err() == nil {
				theLog.line(zerolog.DebugLevel, "updates").Str("channel", channel).Err(err).
					Msg("GitHub could not say what became of the pull request, so what it said last stands")
			}
			continue
		}
		answers[channel] = st
	}
	c.mu.Lock()
	next := map[string]github.State{}
	for _, channel := range asked {
		st, ok := answers[channel]
		before, had := c.states[channel]
		switch {
		case !ok && had:
			next[channel] = before
		case !ok:
		case st.Unknown && had && before.Open:
			st.Conflict, st.Unknown = before.Conflict, false
			next[channel] = st
		case st.Unknown:
		default:
			next[channel] = st
		}
	}
	same := maps.Equal(c.states, next)
	if same {
		c.endAskLocked()
	}
	c.mu.Unlock()
	if same {
		return
	}
	c.change(func(s *UpdateState) {
		c.states = next
		c.listLocked(s)
		c.endAskLocked()
	})
}

// endAskLocked ends the ask that runs, with c.mu held, and starts the one
// wanted while it ran, if one was.
func (c *updating) endAskLocked() {
	c.askingStates = false
	if c.statesAgain {
		c.statesAgain = false
		c.askStatesLocked()
	}
}

// entryBehind says in the log that the entry of this build's channel
// named a build made before one this app took, so a report shows why a
// check found nothing newer while the entry named another build, and
// marks the check in hand so a build that is ready stays.
func (c *updating) entryBehind(listed updates.Build, newest time.Time) {
	c.mu.Lock()
	c.behind = true
	said := c.behindSaid == listed.Version
	c.behindSaid = listed.Version
	c.mu.Unlock()
	if said {
		return
	}
	theLog.line(zerolog.InfoLevel, "updates").Str("channel", listed.Channel).Str("listed", listed.Version).
		Time("made", listed.Made).Time("taken", newest).Str("running", c.cfg.CurrentVersion).
		Msg("the entry names a build made before one this app took, so it is not installed and nothing newer is offered")
}

// pieced says in the log how a build was put together from its parts, so
// a report shows what an update downloaded, or why it downloaded the
// build whole.
func pieced(p updates.Pieced) {
	switch {
	case p.Err != nil && p.Packed > 0:
		theLog.line(zerolog.WarnLevel, "updates").Err(p.Err).Int64("bytes", p.Packed).
			Msg("the build could not be put together from its parts, so it was downloaded packed")
		return
	case p.Err != nil && p.Kept+p.Patched+p.Fetched > 0:
		theLog.line(zerolog.WarnLevel, "updates").Err(p.Err).Int("kept", p.Kept).Int("patched", p.Patched).Int("fetched", p.Fetched).
			Int64("bytes", p.Bytes).Msg("the packed build could not be downloaded, so it was put together from its pieces")
		return
	case p.Err != nil:
		theLog.line(zerolog.WarnLevel, "updates").Err(p.Err).Msg("the build could not be downloaded")
		return
	case p.Packed > 0:
		theLog.line(zerolog.InfoLevel, "updates").Int64("bytes", p.Packed).
			Msg("the build was downloaded packed, which weighed less than the pieces the app lacked")
		return
	}
	if p.PatchErr != nil {
		theLog.line(zerolog.WarnLevel, "updates").Err(p.PatchErr).
			Msg("a patch could not make its file, so that file was downloaded as its piece")
	}
	theLog.line(zerolog.InfoLevel, "updates").Int("kept", p.Kept).Int("patched", p.Patched).Int("fetched", p.Fetched).
		Int64("bytes", p.Bytes).Msg("the build was put together from the app's own files, the patches and the pieces fetched")
}

// progress is told about every quarter of a megabyte, and passes it on a
// few times a second, which is as often as a fill can be seen to move.
func (c *updating) progress(written, total int64) {
	c.mu.Lock()
	// A download that was let go of goes on reporting for a moment until
	// it hears, and what it says is no longer anything on screen.
	if c.state.Phase != "downloading" {
		c.mu.Unlock()
		return
	}
	c.state.Written, c.state.Total = written, total
	c.changed.WakeLocked()
	due := time.Since(c.lastSent) > 200*time.Millisecond || written == total
	c.mu.Unlock()
	if due {
		c.change(func(*UpdateState) {})
	}
}

// refreshList reads the channels, so the settings can offer the
// channels to a build that has not looked yet. At most once a minute.
func (c *updating) refreshList() {
	if c.u == nil {
		return
	}
	c.mu.Lock()
	due := time.Since(c.listed) > time.Minute
	if due {
		c.listed = time.Now()
	}
	c.mu.Unlock()
	if !due {
		return
	}
	if err := c.readChannels(context.Background()); err != nil {
		return
	}
	c.change(func(*UpdateState) {})
}

// readChannels reads what the page lists in the mode: the open pull
// requests, see readPulls, and from GitHub the entries of their builds.
func (c *updating) readChannels(ctx context.Context) error {
	_, err := c.readPulls(ctx)
	if c.mode() == "build" && c.builder != nil {
		return err
	}
	_, err = c.src.Fetch(ctx)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "updates").Err(err).Msg("the channels could not be read")
	}
	return err
}

// readPulls asks GitHub's API for the open pull requests, and lists them.
// Whether one conflicts with main, and whether one that has gone was
// merged or closed, GitHub says too, see askStates.
func (c *updating) readPulls(ctx context.Context) ([]github.Pull, error) {
	pulls, err := c.openPulls(ctx)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "updates").Err(err).Msg("the open pull requests could not be read")
		c.pullsUnread(ctx)
		return nil, err
	}
	c.pullsSeen(pulls)
	c.keepPulls(pulls)
	return pulls, nil
}

// pullsUnread says on the page that GitHub did not answer which pull
// requests are open, and lists those it named last, see
// UpdateState.Unlisted. Built here no entry is read, so nothing else
// lists them. Not when the look was called off, which asked nothing of
// GitHub's.
func (c *updating) pullsUnread(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	c.change(func(s *UpdateState) {
		s.Unlisted = true
		c.listLocked(s)
	})
}

// keepPulls keeps the open pull requests GitHub named in updates.json,
// when they are not what was kept already, under picking, which keeps
// two writes of the file from crossing. A file that cannot be written
// costs only the list after a restart whose first ask fails, so it is
// said in the log and nothing more.
func (c *updating) keepPulls(pulls []github.Pull) {
	if c.savePulls == nil {
		return
	}
	pulls = github.Clean(pulls)
	c.picking.Lock()
	defer c.picking.Unlock()
	if slices.Equal(pulls, c.kept) {
		return
	}
	if err := c.savePulls(pulls); err != nil {
		theLog.line(zerolog.WarnLevel, "updates").Err(err).Msg("the open pull requests could not be kept")
		return
	}
	c.kept = pulls
}

// entryChannels are the channels whose builds a look reads from their
// entries, see updates.Source.Channels: main and the open pull requests
// GitHub's API says are of this repository's own branches, and whether
// GitHub has said yet, so the cache keeps every build until it has.
func (c *updating) entryChannels() ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	chans := []string{"main"}
	for _, p := range c.pulls {
		if p.Ours {
			chans = append(chans, p.Channel())
		}
	}
	return chans, c.pullsRead
}

func (c *updating) openPulls(ctx context.Context) ([]github.Pull, error) {
	if c.github == nil {
		return nil, errors.New("this build does not read the open pull requests")
	}
	return c.github.Open(ctx)
}

// Follow picks a channel and looks at once. The wait for a download of the
// channel before is stopped and what it found forgotten, and the state
// shown is the new channel's from this moment: a click shows at once. The
// download itself goes on, so going back has it. Following nothing is not
// a choice: a build made on the Mac starts out following nothing, and once
// a channel is picked another channel is what follows it. The first pick
// on such a build follows the channel fully, the way a build from a
// channel does: it looks at once, and then every minute.
func (c *updating) Follow(channel string) error {
	if !updates.ValidChannel(channel) {
		return fmt.Errorf("%q is not a channel", channel)
	}
	if c.u == nil {
		return errors.New(c.state.Off)
	}
	c.picking.Lock()
	if err := c.save(channel); err != nil {
		c.picking.Unlock()
		return err
	}
	c.mu.Lock()
	c.round++
	c.byHand = true
	if c.stop != nil {
		c.stop()
	}
	c.mu.Unlock()
	c.change(func(s *UpdateState) {
		s.Picked = channel
		s.Phase, s.Problem, s.Detail, s.NotIn = "checking", "", "", ""
		s.Next, s.NextName, s.NextCommit, s.Written, s.Total = "", "", "", 0, 0
		s.Follows, s.Gone, s.Ended = "", "", ""
		// What is being built of the channel before is not of this one.
		c.factsLocked(s)
		for _, ch := range s.Channels {
			if ch.ID == updates.Followed(channel, c.own) {
				s.Follows = ch.ID
			}
		}
	})
	c.picking.Unlock()
	theLog.line(zerolog.InfoLevel, "updates").Str("channel", channel).Msg("channel picked, its newest build is looked for")
	if !c.loop() {
		go behind("updates", aLook, c.check)
	}
	return nil
}

// changeIn is change for a check, which only counts while no other channel
// has been picked since it began.
func (c *updating) changeIn(round int, f func(*UpdateState)) {
	c.mu.Lock()
	if c.round != round {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	c.change(func(s *UpdateState) {
		// Asked again under the lock, since a pick may have landed between.
		if c.round == round {
			f(s)
		}
	})
}

// checkNow is Check on the Updates page and in the app menu: it reads the
// channels at once, so a channel made a moment ago is on the list
// whatever else is going on, and then looks for the followed channel's
// build. The list used to be read only by the check, which waited for a
// check already running, and by the page at most once a minute.
func (c *updating) checkNow() {
	if c.u == nil {
		return
	}
	c.mu.Lock()
	c.listed = time.Now()
	c.byHand = true
	// Without telling the page, which put it away at the click.
	c.state.NotIn = ""
	c.mu.Unlock()
	// A fault in the list ends the list, and the look goes on.
	behind("updates", "reading the channels", func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := c.readChannels(ctx); err == nil {
			c.change(func(*UpdateState) {})
		}
	})
	c.check()
}

// check looks for the followed channel's build, and downloads it when it
// is not the one running. One at a time: a check asked for while one runs
// is done when that one ends. A build following nothing has nothing to
// look for.
//
// Whether a check runs, and whether it looks once more, are both decided
// under c.mu, so a check asked for is never lost. They were a lock tried
// on one side and a flag read on the other, and a check that had read
// there was nothing more still held the lock for a moment: a pick that
// landed then only left word nobody read, and stayed in Checking until
// the next look, ten minutes later, when it looked that seldom.
func (c *updating) check() {
	if c.u == nil || updates.Followed(c.picked(), c.own) == "" {
		return
	}
	c.mu.Lock()
	if c.halted {
		c.mu.Unlock()
		return
	}
	if c.checking {
		c.again = true
		c.changed.WakeLocked()
		c.mu.Unlock()
		return
	}
	c.checking = true
	c.running.Add(1)
	c.mu.Unlock()
	defer c.running.Done()
	for {
		c.checkOnce()
		c.mu.Lock()
		again := c.again && !c.halted
		c.again = false
		c.checking = again
		c.changed.WakeLocked()
		c.mu.Unlock()
		if !again {
			if c.ended != nil {
				c.ended()
			}
			return
		}
	}
}

// takeStep takes up how the last step ended: whole into the app's log, and
// why its build is not in onto the page. At every look, not only the
// first, since an app opened again while the step was at work is open
// before the step gives up, see running.go.
func (c *updating) takeStep() {
	if c.stepSaid == nil {
		return
	}
	end, ok := c.stepSaid()
	if !ok {
		return
	}
	if end.Why == "" {
		theLog.line(zerolog.InfoLevel, "updates").Str("build", end.Build).Msg("an update went in")
	} else {
		theLog.line(zerolog.WarnLevel, "updates").Str("build", end.Build).Str("why", end.Why).Msg("putting an update in went wrong")
	}
	c.change(func(s *UpdateState) { s.NotIn = end.NotIn })
}

// aLook is what the app's log calls a look for a newer build.
const aLook = "the look for a newer build"

// checkOnce is one look. A fault in it, in what the app makes of an answer
// from GitHub above all, ends that look and not the app. The page says so
// in place of Checking, and the next look starts over.
func (c *updating) checkOnce() {
	ctx, cancel := context.WithTimeout(c.life, 30*time.Minute)
	c.mu.Lock()
	round := c.round
	hand := c.byHand
	c.byHand = false
	c.stop = cancel
	c.mu.Unlock()
	defer func() {
		cancel()
		c.mu.Lock()
		if c.round == round {
			c.stop = nil
		}
		c.mu.Unlock()
	}()
	mine := func(f func(*UpdateState)) { c.changeIn(round, f) }
	behind("updates", aLook, func() { c.look(ctx, round, hand, mine) }, func(fault any) {
		mine(func(s *UpdateState) {
			if s.Phase != "ready" {
				s.Phase = "failed"
			}
			s.Problem, s.Detail, s.Step = "The look for a newer build stopped unexpectedly.", fmt.Sprint(fault), ""
			s.Checked = time.Now()
		})
	})
}

// look looks for the followed channel's build in the round it began in,
// and takes it. hand says a person asked for the look, and mine changes
// the state while the round is still the one.
func (c *updating) look(ctx context.Context, round int, hand bool, mine func(func(*UpdateState))) {
	c.takeStep()

	// A look is shown as Checking when it was asked for, by Check or a
	// pick, and the first time, when there is nothing else to show. A
	// look the app takes by itself leaves the page as it stands until it
	// finds something: once a minute, Checking made the dot on Updates
	// pulse all day for looks that found nothing new.
	var was string
	c.mu.Lock()
	c.behind = false
	c.mu.Unlock()
	mine(func(s *UpdateState) {
		was = s.Phase
		if s.Phase != "ready" && (hand || s.Phase == "") {
			s.Phase = "checking"
			s.Problem, s.Detail = "", ""
		}
	})
	// Its own time, not the look's: a look that finds its build at once
	// ends before GitHub has answered, and what GitHub says still counts
	// until another channel is picked. shutDown waits for it. Not for a
	// build made here, whose page says nothing of GitHub's builds.
	if c.mode() != "build" {
		c.running.Add(1)
		go func() {
			defer c.running.Done()
			behind("updates", "asking GitHub about the newest commit", func() {
				ctx, cancel := context.WithTimeout(c.life, time.Minute)
				defer cancel()
				c.askComing(ctx, round)
			})
		}()
	}
	if c.mode() == "build" {
		c.checkBuild(ctx, round, hand, mine)
		return
	}
	// A pull request GitHub says has ended is gone, though its entry may
	// still be there: nothing of it downloads.
	c.mu.Lock()
	st, said := c.states[updates.Followed(c.state.Picked, c.own)]
	c.mu.Unlock()
	// The open pull requests are read beside the look, which reads the
	// entries of those read last time. The first look of all waits for
	// them, so the page lists every channel from the start.
	c.mu.Lock()
	first := !c.pullsRead
	c.mu.Unlock()
	pulled := make(chan struct{})
	go func() {
		defer close(pulled)
		// A fault counts as an answer that could not be read, and the look
		// goes on: main's next build may be the one that mends it.
		behind("updates", "reading the open pull requests", func() {
			if pulls, err := c.openPulls(ctx); err == nil {
				c.pullsSeen(pulls)
				c.keepPulls(pulls)
			} else if ctx.Err() == nil {
				theLog.line(zerolog.DebugLevel, "updates").Err(err).Msg("the open pull requests could not be read, so the page lists the channels read last")
				c.pullsUnread(ctx)
			}
		}, func(any) { c.pullsUnread(ctx) })
	}()
	if first {
		<-pulled
	}
	var rel *updater.Release
	var err error
	if !said || st.Open {
		rel, err = c.u.Check(ctx)
	}
	<-pulled
	if err != nil {
		if ctx.Err() == context.Canceled {
			return
		}
		theLog.line(zerolog.WarnLevel, "updates").Str("channel", updates.Followed(c.picked(), c.own)).Err(err).Msg("the check failed")
		mine(func(s *UpdateState) {
			if s.Phase != "ready" {
				s.Phase = "failed"
			}
			s.Problem, s.Detail = updateProblem(err, false), plainUpdateError(err)
			s.Checked = time.Now()
		})
		return
	}
	if rel != nil && !c.newerThanHere(ctx, rel) {
		rel = nil
	}
	c.mu.Lock()
	old := c.behind
	c.behind = false
	c.mu.Unlock()
	if rel == nil && old && was == "ready" {
		// The list has not caught up with the build that is ready, which
		// is newer than what it names, so that build stays ready.
		mine(func(s *UpdateState) { s.Checked = time.Now() })
		return
	}
	if rel == nil {
		// Said once, not on every look that finds the same.
		if hand || was != "current" {
			theLog.line(zerolog.InfoLevel, "updates").Str("channel", updates.Followed(c.picked(), c.own)).
				Str("build", c.cfg.CurrentVersion).Msg("the build running is the channel's newest")
		}
		c.drop(round)
		mine(func(s *UpdateState) {
			s.Phase, s.Next, s.NextName, s.NextCommit, s.Written, s.Total = "current", "", "", "", 0, 0
			s.Problem, s.Detail = "", ""
			s.Checked = time.Now()
		})
		return
	}
	c.mu.Lock()
	mineNow := c.round == round
	have := mineNow && c.state.Phase == "ready" && c.state.Next == rel.Version
	// A build of this channel is ready and a newer one has come. The one
	// that is ready stays ready, on the page and on the way out, until the
	// newer one is whole: Tim's rule is that the app always holds the
	// newest build of its channel, and never none while one is on its way.
	swap := mineNow && c.state.Phase == "ready"
	c.mu.Unlock()
	if have {
		mine(func(s *UpdateState) { s.Checked = time.Now() })
		return
	}
	commit, _ := rel.Metadata["commit"].(string)
	// A build that went in and did not start is not taken again by
	// itself. A pick or Check takes it, since the person may know why it
	// did not start is gone, and the next build of the channel is taken
	// as usual.
	if !hand && c.failed != nil && c.failed() == rel.Version {
		theLog.line(zerolog.InfoLevel, "updates").Str("channel", rel.Channel).Str("build", rel.Version).
			Msg("the channel's newest build did not start before, so it is not taken by itself again")
		c.drop(round)
		mine(func(s *UpdateState) {
			s.Phase, s.Next, s.NextName, s.NextCommit, s.Written, s.Total = "unstarted", rel.Version, rel.Name, commit, 0, 0
			s.Checked = time.Now()
		})
		return
	}
	theLog.line(zerolog.InfoLevel, "updates").Str("channel", rel.Channel).Str("build", rel.Version).
		Msg("the channel's newest build is fetched, from the builds kept if it is there")
	mine(func(s *UpdateState) {
		if !swap {
			s.Phase, s.Next, s.NextName, s.NextCommit = "downloading", rel.Version, rel.Name, commit
			s.Written, s.Total = 0, rel.Artifact.Size
			s.Problem, s.Detail = "", ""
		}
		s.Checked = time.Now()
	})
	w, err := c.download(ctx, rel)
	if err != nil {
		// Let go of because another channel was picked: nothing went
		// wrong, the download goes on into the cache, and the next check
		// is already on its way.
		if ctx.Err() == context.Canceled {
			return
		}
		theLog.line(zerolog.WarnLevel, "updates").Str("channel", rel.Channel).Str("build", rel.Version).Err(err).Msg("the download failed")
		// The newer build did not come whole, and the one that is ready
		// still is. The next look tries again.
		if swap {
			return
		}
		c.drop(round)
		mine(func(s *UpdateState) {
			s.Phase = "failed"
			s.Problem, s.Detail = updateProblem(err, true), plainUpdateError(err)
		})
		return
	}
	// The new build is whole and checked: it is the one held from now on,
	// and the one it replaces is removed, in one step with the state, so
	// the page and the way out never name two different builds. Unless
	// that one is already being put in place by Relaunch or on the way
	// out: then it stays where it is until it has gone in.
	var gone staged
	c.change(func(s *UpdateState) {
		if c.round != round {
			gone = w
			return
		}
		gone, c.held = c.held, w
		if c.relaunching || c.leaving {
			gone = nil
		}
		s.Phase, s.Next, s.NextName, s.NextCommit = "ready", rel.Version, rel.Name, commit
		s.Written, s.Total = rel.Artifact.Size, rel.Artifact.Size
	})
	unstage(gone)
	if gone != staged(w) {
		theLog.line(zerolog.InfoLevel, "updates").Str("channel", rel.Channel).Str("build", rel.Version).Str("file", w.DownloadedPath()).
			Msg("the build is ready for Relaunch")
		c.sayReady()
	}
}

// sayReady tells that a newer build is ready for Relaunch.
func (c *updating) sayReady() {
	if c.readied != nil {
		c.readied()
	}
}

// download fetches, checks and unpacks a build with an updater of its own,
// the way every build is fetched. Wails' updater throws away the build it
// holds before it downloads another, so a build that is ready would be
// gone for as long as a newer one downloads, and for good if that one
// failed. With an updater per build, the one that is ready is not touched
// until its replacement has passed every check the first one did.
func (c *updating) download(ctx context.Context, rel *updater.Release) (*updater.Updater, error) {
	w := c.fresh()
	cfg := c.cfg
	r := *rel
	cfg.Providers = []updater.Provider{offer{src: c.src, rel: &r}}
	if err := w.Init(cfg); err != nil {
		return nil, err
	}
	if _, err := w.Check(ctx); err != nil {
		return nil, err
	}
	if err := w.DownloadAndInstall(ctx); err != nil {
		return nil, err
	}
	return w, nil
}

// offer is what an updater of one build reads from: the build the check
// found, its claim already checked, downloaded through the entries'
// source, cache and all.
type offer struct {
	src *updates.Source
	rel *updater.Release
}

func (o offer) Name() string { return o.src.Name() }

func (o offer) Check(context.Context, updater.CheckRequest) (*updater.Release, error) {
	return o.rel, nil
}

func (o offer) Download(ctx context.Context, r *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	return o.src.Download(ctx, r, dst, onProgress)
}

// drop lets go of the build held, when a check of this round finds there
// is nothing of its channel to install: it is current, gone, or failed.
func (c *updating) drop(round int) {
	c.mu.Lock()
	var gone staged
	if c.round == round {
		gone, c.held = c.held, nil
	}
	if c.relaunching || c.leaving {
		gone = nil
	}
	c.mu.Unlock()
	unstage(gone)
}

// unstage removes what an updater unpacked, or a build made here was
// staged in, and nobody will install: the folder beside the app it says
// it is in, named the way Wails or the builder name theirs, and nothing
// else.
func unstage(w staged) {
	if w == nil {
		return
	}
	p := w.DownloadedPath()
	if p == "" {
		return
	}
	dir := filepath.Dir(p)
	if !stagedFolder(filepath.Base(dir)) {
		return
	}
	_ = os.RemoveAll(dir)
}

// stagedFolder says whether a folder's name is one a build that is ready
// is put in: Wails' for a download, the builder's for a build made here.
func stagedFolder(name string) bool {
	return strings.HasPrefix(name, "wails-update-") || strings.HasPrefix(name, build.StagePrefix)
}

// Restart quits into the build that is ready. Never while work runs: the
// helper that swaps the app waits for this one to end, and a Collect or a
// research would be stopped half way. And no work starts once it has found
// none running, so none is stopped by the quit either. The Updates page
// keeps Relaunch from being pressed while work runs, and this is what
// holds when it is pressed all the same.
func (c *updating) Restart() error {
	if c.u == nil {
		return errors.New(c.state.Off)
	}
	c.mu.Lock()
	ready := c.state.Phase == "ready" && c.held != nil
	c.mu.Unlock()
	if !ready {
		return errors.New("no update is ready")
	}
	reopen := func() {}
	if c.idle != nil {
		var ok bool
		if reopen, ok = c.idle(); !ok {
			theLog.line(zerolog.InfoLevel, "updates").Msg("Relaunch waits, work is still running")
			return errors.New("work is still running. Relaunch when it is done")
		}
	}
	// The build held now is the one Relaunch puts in place, and nothing
	// replaces it from here on.
	c.mu.Lock()
	held := c.held
	next := c.state.Next
	ready = c.state.Phase == "ready" && held != nil
	c.relaunching = ready
	c.mu.Unlock()
	if !ready {
		reopen()
		return errors.New("no update is ready")
	}
	// Our own step puts it in place, not Wails' helper, so a build that
	// does not start is undone, see trial.go.
	target, staged := c.appPath(), held.DownloadedPath()
	err := errors.New("this app cannot put a build in place of itself")
	if target != "" && staged != "" && c.install != nil {
		err = c.install(target, staged, next, true)
	}
	if err != nil {
		c.mu.Lock()
		c.relaunching = false
		c.mu.Unlock()
		reopen()
		return err
	}
	theLog.line(zerolog.InfoLevel, "updates").Str("build", next).Str("app", target).Msg("Relaunch puts the build in place once the app has quit")
	if c.quit != nil {
		c.quit()
	}
	return nil
}

// appPath is the .app a build is put in place of.
func (c *updating) appPath() string {
	if c.app != nil {
		return c.app()
	}
	return runningApp()
}

// saidStarted is this build saying it started, the first time the
// interface asks where updates stand: the window is up, the page runs and
// the Go side answers, which is all a build on trial has to show, see
// trial.go.
func (c *updating) saidStarted() {
	if c == nil || c.started == nil {
		return
	}
	c.startedOnce.Do(c.started)
}

// relaunchingNow says whether Relaunch is putting a new build in place, so
// the app quits into it without asking first.
func (c *updating) relaunchingNow() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.relaunching
}

// quitting is the updater on the app's way out. The looks end first,
// and with them a build in hand on this Mac: make and every program it
// started are killed, see engine/tool's Group. Then a build that is ready
// goes in place. A build left running went on writing in the source
// folder after the app had quit, and the next start built over it there.
func (c *updating) quitting() {
	if c == nil {
		return
	}
	c.shutDown()
	c.installOnQuit()
}

// shutDown stops looking: the loop ends at its next wait, the check in
// hand is let go of the way a pick lets go of one, a build in hand here
// is killed, and no check starts after. It returns once they have all
// ended. The download a check waited for goes on into the cache, see
// updates/fetch.go.
//
// The app's looks end with the app, see quitting. The tests also end an
// updating they let go of with it: a loop left looking every twenty
// milliseconds after its test went on reading whichever later test's
// server was given the same port.
func (c *updating) shutDown() {
	c.mu.Lock()
	c.halted = true
	c.mu.Unlock()
	if c.end != nil {
		c.end()
	}
	c.running.Wait()
}

// installOnQuit puts a build that is ready in place once the app has
// quit, the way Chrome does, so the next start is the new build and
// nothing opens by itself in between. Nothing is done when no build is
// ready, or when Relaunch is already putting it in place.
func (c *updating) installOnQuit() {
	if c == nil || c.u == nil || c.install == nil {
		return
	}
	c.mu.Lock()
	ready := c.state.Phase == "ready" && !c.relaunching && c.held != nil
	staged, next := "", c.state.Next
	if ready {
		staged = c.held.DownloadedPath()
		c.leaving = true
	}
	c.mu.Unlock()
	if !ready {
		return
	}
	target := c.appPath()
	if staged == "" || target == "" {
		return
	}
	if err := c.install(target, staged, next, false); err != nil {
		theLog.line(zerolog.ErrorLevel, "updates").Err(err).Msg("the build could not be put in place on the way out")
		return
	}
	theLog.line(zerolog.InfoLevel, "updates").Str("build", staged).Str("app", target).Msg("the build goes in place of the app once it has quit")
}

// plainUpdateError takes the updater's prefixes off an error, which say
// where in the updater it happened and nothing a person can act on. What
// is left is what the system said, shown apart from the words a person
// reads, for a report, see updateProblem.
func plainUpdateError(err error) string {
	msg := err.Error()
	for _, p := range []string{"updater: all providers failed: ", "updater: ", "channels: "} {
		msg = strings.ReplaceAll(msg, p, "")
	}
	msg = strings.TrimSuffix(msg, ".")
	if msg == "" {
		return ""
	}
	return strings.ToUpper(msg[:1]) + msg[1:] + "."
}

// updateProblem says in a person's words what kept a check or a download
// from getting through, and what to do. Tim saw the Go error itself on
// the Updates page, an address and a port and a socket, wrapped over three
// lines. What the system said is still shown, apart, see
// plainUpdateError.
//
// It reads the error's words as well as its kind: the updater joins the
// errors of its providers into one text, which keeps their words and
// loses what they were.
func updateProblem(err error, downloading bool) string {
	msg := strings.ToLower(err.Error())
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(msg, w) {
				return true
			}
		}
		return false
	}
	var netErr net.Error
	switch {
	case has("answered 404"):
		if downloading {
			return "The new build was not found. Try again in a few minutes."
		}
		return "The list of builds was not found. Try again in a few minutes."
	case has("answered 429", "answered 5"):
		return "GitHub is busy. Try again in a few minutes."
	case has("answered "):
		return "GitHub turned the request down. Try again later."
	// A certificate that does not hold is the network's, before the
	// build's signature: Go says "x509: certificate signed by unknown
	// authority" when a hotel's Wi-Fi, a captive portal or a company's
	// proxy stands between the Mac and GitHub, and signed is a word the
	// signature's errors use too.
	case has("x509:", "certificate", "tls:"):
		if downloading {
			return "The download broke off. Check your internet connection."
		}
		return "Could not reach GitHub. Check your internet connection."
	case has("signed with", "not signed", "signature", "claim", "checksum", "digest mismatch", "did not arrive as its entry says"):
		return "The new build could not be verified, so it was not used."
	case has("no space left", "disk full", "disk quota"):
		return "The new build could not be saved. Check that the disk has room."
	// Wails unpacks a build beside the app, so an app run from a disk
	// image, from where macOS moved it to keep it apart, or from a folder
	// the account may not write to cannot update itself.
	case has("staging dir"):
		return "The Ether Times cannot update itself where it is. Move it to the Applications folder and open it from there."
	case has("written to the cache", "kept in the cache"):
		return "The new build could not be saved."
	case errors.As(err, &netErr), errors.Is(err, context.DeadlineExceeded), has(
		"dial tcp", "read tcp", "write tcp", "no such host", "connection refused", "connection reset",
		"network is unreachable", "can't assign requested address", "i/o timeout", "tls handshake",
		"deadline exceeded", "could not be fetched", "could not be downloaded", "download stopped"):
		if downloading {
			return "The download broke off. Check your internet connection."
		}
		return "Could not reach GitHub. Check your internet connection."
	case !downloading && has("not readable", "too large", "could not be read", "has no"):
		return "The list of builds could not be read. Try again later."
	}
	if downloading {
		return "The new build could not be downloaded."
	}
	return "Could not look for a newer build."
}
