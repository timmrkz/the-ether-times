package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"ethertimes/internal/wake"
	"ethertimes/updates"
	"ethertimes/updates/github"
)

const inApp = "/Applications/The Ether Times.app/Contents/MacOS/ethertimes-app"

// An updater with nothing to show it to and nothing to quit.
type quietHost struct{}

func (quietHost) Emit(string, ...any) bool                              { return false }
func (quietHost) OnEvent(string, func(any)) func()                      { return func() {} }
func (quietHost) OpenWindow(updater.WindowOptions) updater.WindowHandle { return nil }
func (quietHost) Quit()                                                 {}

// The builds and their entries on a server of their own, and the open
// pull requests GitHub's API names, one for each pull request published.
// slow holds each download until it is let go.
type channelServer struct {
	srv *httptest.Server
	key ed25519.PrivateKey
	mu  sync.Mutex
	// entries are each channel's own entry, by channel.
	entries map[string][]byte
	// open are the pull requests published, by number, the order they
	// were published in.
	open []github.Pull
	zips map[string][]byte
	slow chan struct{}
	// slowOnly holds back only the builds whose path has this in it.
	slowOnly string
	// asked is told the path of each build held back, as it is asked for,
	// when it is set.
	asked chan string
	// hits counts the reads of main's entry.
	hits atomic.Int32
	// fetched counts the downloads of each build and the reads of each
	// entry, by its path.
	fetched map[string]int
	// made is when a build was made, by its version, signed with it as
	// its order. A build not in it has no order, as before orders.
	made map[string]time.Time
	// holdEntries, when set, keeps every entry from answering until it is
	// closed.
	holdEntries chan struct{}
	// status is what every entry answers with instead of itself, when set.
	status int
	// client is what the app reaches the server with, when it is not the
	// server's own, which trusts its certificate.
	client *http.Client
	// openErr is what GitHub's API answers to the open pull requests
	// instead of them, when set.
	openErr error
	// kept is the open pull requests in updates.json, which every
	// updating made from this server shares, as runs of one app share
	// its folder.
	kept []github.Pull
}

func newChannelServer(t *testing.T) *channelServer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cs := &channelServer{key: key, zips: map[string][]byte{}, fetched: map[string]int{}}
	cs.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cs.mu.Lock()
		channel, isEntry := strings.CutPrefix(r.URL.Path, "/channel-")
		channel = strings.TrimSuffix(channel, ".json")
		entry, listed := cs.entries[channel]
		if isEntry {
			cs.fetched[r.URL.Path]++
		}
		data, ok, status := cs.zips[r.URL.Path], false, cs.status
		_, ok = cs.zips[r.URL.Path]
		if ok {
			cs.fetched[r.URL.Path]++
		}
		slow, asked, held := cs.slow, cs.asked, cs.holdEntries
		if cs.slowOnly != "" && !strings.Contains(r.URL.Path, cs.slowOnly) {
			slow = nil
		}
		cs.mu.Unlock()
		switch {
		case isEntry:
			if channel == "main" {
				cs.hits.Add(1)
			}
			if held != nil {
				select {
				case <-held:
				case <-r.Context().Done():
				}
			}
			switch {
			case status != 0:
				http.Error(w, http.StatusText(status), status)
			case !listed:
				http.NotFound(w, r)
			default:
				_, _ = w.Write(entry)
			}
		case ok:
			if slow != nil {
				if asked != nil {
					asked <- r.URL.Path
				}
				<-slow
			}
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(cs.srv.Close)
	return cs
}

// publish puts up a build of each channel, in place of those there were,
// and the pull requests among them are the ones open.
func (cs *channelServer) publish(t *testing.T, builds ...[3]string) {
	t.Helper()
	entries := map[string][]byte{}
	var open []github.Pull
	for _, b := range builds {
		channel, version, says := b[0], b[1], b[2]
		data := zipOf(t, says)
		digest, size, _ := updates.Digest(bytes.NewReader(data))
		path := "/" + channel + "-" + version + ".zip"
		cs.mu.Lock()
		cs.zips[path] = data
		cs.mu.Unlock()
		entry := updates.Build{
			Channel: channel, Name: "#" + channel, Version: version, Commit: "abc1234",
			URL: cs.srv.URL + path, Size: size, SHA256: hex.EncodeToString(digest),
			Signature: updates.Sign(cs.key, digest), Published: testNow,
		}
		entry.Claim = updates.SignClaim(cs.key, entry)
		if at, ok := cs.made[version]; ok {
			entry.Made = at
			entry.Order = updates.SignOrder(cs.key, entry)
		}
		entries[channel], _ = json.Marshal(entry)
		if n, ok := strings.CutPrefix(channel, "pr-"); ok {
			number, _ := strconv.Atoi(n)
			open = append(open, github.Pull{Number: number, Title: "#" + channel, Head: "abc1234" + strings.Repeat("0", 33), Ours: true})
		}
	}
	cs.mu.Lock()
	cs.entries, cs.open = entries, open
	cs.mu.Unlock()
}

// Open is the pull requests published, as GitHub's API names them.
func (cs *channelServer) Open(context.Context) ([]github.Pull, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if cs.openErr != nil {
		return nil, cs.openErr
	}
	return slices.Clone(cs.open), nil
}

func zipOf(t *testing.T, says string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create("The Ether Times.app/Contents/MacOS/ethertimes-app")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write([]byte(says))
	_ = w.Close()
	return buf.Bytes()
}

// sum is the SHA-256 of a build, by its path, the name it is kept under.
func (cs *channelServer) sum(path string) string {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	digest, _, _ := updates.Digest(bytes.NewReader(cs.zips[path]))
	return hex.EncodeToString(digest)
}

func (cs *channelServer) publicKey() string {
	return base64.StdEncoding.EncodeToString(cs.key.Public().(ed25519.PublicKey))
}

// inApplications is the app a test's build is put in place of.
func inApplications() string { return "/Applications/The Ether Times.app" }

// An updating as the app makes it, reading from the server above, and
// what it has sent so far. The states are sent from the updating's own
// goroutines, so they are read through sent, under the same lock. It is a
// build made on the Mac, with nothing in updates.json.
func newTestUpdating(t *testing.T, cs *channelServer, busy bool) (*updating, func(until func([]UpdateState) bool) []UpdateState) {
	t.Helper()
	return testUpdating(t, cs, busy, "", "")
}

// testUpdating is newTestUpdating for a build from the channel own, or
// made on the Mac when own is empty, with stored in updates.json, picked
// by a run before.
func testUpdating(t *testing.T, cs *channelServer, busy bool, own, stored string) (*updating, func(until func([]UpdateState) bool) []UpdateState) {
	t.Helper()
	return testUpdatingVersion(t, cs, busy, own, stored, "")
}

// testUpdatingAs is testUpdating with no work running, for the build
// version of the channel own.
func testUpdatingAs(t *testing.T, cs *channelServer, own, stored, version string) (*updating, func(until func([]UpdateState) bool) []UpdateState) {
	t.Helper()
	return testUpdatingVersion(t, cs, false, own, stored, version)
}

func testUpdatingVersion(t *testing.T, cs *channelServer, busy bool, own, stored, version string) (*updating, func(until func([]UpdateState) bool) []UpdateState) {
	t.Helper()
	var mu sync.Mutex
	var sent []UpdateState
	var told wake.Wake
	c := updatingFor(t, cs, busy, own, stored, version, func(s UpdateState) {
		mu.Lock()
		sent = append(sent, s)
		told.WakeLocked()
		mu.Unlock()
	})
	// What the interface was told, at once with nil, or once until holds
	// for it. A change wakes whoever waits on the state before it tells
	// the interface, so waitFor can see a state the interface has yet to
	// hear of.
	return c, func(until func([]UpdateState) bool) []UpdateState {
		for {
			mu.Lock()
			if until == nil || until(sent) {
				defer mu.Unlock()
				return append([]UpdateState(nil), sent...)
			}
			ch := told.WaitLocked()
			mu.Unlock()
			<-ch
		}
	}
}

// updatingFor is an updating as the app makes it, reading from the
// server above, for the build version of the channel own, or made on the
// Mac when own is empty, with stored in updates.json, telling emit
// whatever it tells the interface. busy says work runs, which Relaunch
// waits for.
func updatingFor(t *testing.T, cs *channelServer, busy bool, own, stored, version string, emit func(UpdateState)) *updating {
	t.Helper()
	var mu sync.Mutex
	picked := stored
	c := &updating{
		own:     own,
		version: version,
		idle:    func() (func(), bool) { return func() {}, !busy },
		emit:    emit,
		load: func() string {
			mu.Lock()
			defer mu.Unlock()
			return picked
		},
		save: func(ch string) error {
			mu.Lock()
			defer mu.Unlock()
			picked = ch
			return nil
		},
		loadPulls: func() []github.Pull {
			cs.mu.Lock()
			defer cs.mu.Unlock()
			return slices.Clone(cs.kept)
		},
		savePulls: func(pulls []github.Pull) error {
			cs.mu.Lock()
			defer cs.mu.Unlock()
			cs.kept = slices.Clone(pulls)
			return nil
		},
	}
	client := cs.srv.Client()
	if cs.client != nil {
		client = cs.client
	}
	c.github = &fakeGitHub{pulls: cs}
	src := &updates.Source{Entries: cs.srv.URL + "/", Client: client, Channels: c.entryChannels}
	c.setUp(updater.New(quietHost{}), cs.publicKey(), src, inApp, "darwin")
	if c.state.Off != "" {
		t.Fatalf("off: %s", c.state.Off)
	}
	// Nothing it started goes on into the next test.
	t.Cleanup(c.shutDown)
	return c
}

// waitFor waits until ok holds for the state, and gives it. It looks
// again at every change to the state, the moment it is made, see changed,
// never on a clock. what names the state for whoever reads the test. A
// state that never comes is ended by go test's -timeout, which shows
// where it waited.
func waitFor(t *testing.T, c *updating, what string, ok func(UpdateState) bool) UpdateState {
	t.Helper()
	for {
		// Taken before the look, so a change between the look and the
		// wait still ends the wait.
		c.mu.Lock()
		changed := c.changed.WaitLocked()
		c.mu.Unlock()
		if s := c.State(); ok(s) {
			return s
		}
		<-changed
	}
}

// waitDone is waitFor that also waits for the check that got there to
// end. A check says what it found before it has finished: the build a
// newer one replaced is removed after the state says the newer one is
// ready, and a check asked for until then only leaves word for the one
// running and returns at once.
func waitDone(t *testing.T, c *updating, what string, ok func(UpdateState) bool) UpdateState {
	t.Helper()
	return waitFor(t, c, what, func(s UpdateState) bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.checking && ok(s)
	})
}

// cleanStaged removes what was unpacked once nothing can unpack more.
//
// On the real disk: an update is unpacked on the disk, where it is run from.
func cleanStaged(t *testing.T, c *updating) {
	t.Cleanup(func() {
		c.shutDown()
		if p := c.staged(); p != "" {
			_ = os.RemoveAll(filepath.Dir(p))
		}
	})
}

// What stops a build from updating itself says so, in words.
func TestUpdatesSayWhyTheyAreOff(t *testing.T) {
	cs := newChannelServer(t)
	for _, c := range []struct{ key, exe, goos, says string }{
		{"", inApp, "darwin", "no update key"},
		{"nonsense", inApp, "darwin", "not a key"},
		{cs.publicKey(), inApp, "linux", "Only the Mac app"},
		{cs.publicKey(), "/Users/tim/ethertimes/bin/ethertimes-app", "darwin", "not The Ether Times.app"},
		{cs.publicKey(), filepath.Join(appFolder(), beforeDir, "The Ether Times.app", "Contents", "MacOS", "ethertimes-app"), "darwin", "set this copy"},
	} {
		u := &updating{load: func() string { return "" }}
		u.setUp(updater.New(quietHost{}), c.key, &updates.Source{Entries: cs.srv.URL + "/"}, c.exe, c.goos)
		if !strings.Contains(u.state.Off, c.says) || u.u != nil {
			t.Errorf("%s on %s with %q: off says %q", c.exe, c.goos, c.key, u.state.Off)
		}
		if err := u.Follow("main"); err == nil {
			t.Error("a build that is off followed a channel")
		}
		u.check()
	}
}

// Picking a pull request downloads its build and says when it is ready,
// with the fill on the way.
//
// On the real disk: an update is a program that is downloaded, unpacked and run.
func TestPickingAChannelFetchesItsBuild(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	c, sent := newTestUpdating(t, cs, false)
	cleanStaged(t, c)
	if err := c.Follow("pr-20"); err != nil {
		t.Fatal(err)
	}
	s := waitFor(t, c, "ready", func(s UpdateState) bool { return s.Phase == "ready" })
	if s.Next != "0.3.0-pr20.9" || s.NextCommit != "abc1234" || s.Follows != "pr-20" || s.Picked != "pr-20" || len(s.Channels) != 2 {
		t.Errorf("ready as %+v", s)
	}
	if s.Written != s.Total || s.Total == 0 {
		t.Errorf("the fill ended at %d of %d", s.Written, s.Total)
	}
	// The interface hears of ready just after the state is.
	told := sent(func(all []UpdateState) bool {
		return slices.ContainsFunc(all, func(st UpdateState) bool { return st.Phase == "ready" })
	})
	var phases []string
	for _, st := range told {
		if st.Phase != "" && (len(phases) == 0 || phases[len(phases)-1] != st.Phase) {
			phases = append(phases, st.Phase)
		}
	}
	if strings.Join(phases, " ") != "checking downloading ready" {
		t.Errorf("went through %v", phases)
	}
	if got, _ := os.ReadFile(filepath.Join(c.staged(), "Contents/MacOS/ethertimes-app")); string(got) != "twenty" {
		t.Errorf("staged %q", got)
	}
}

// A pull request that was merged leaves the list, and a build that followed
// it downloads nothing: not main, not anything, until another channel is
// picked. Tim followed pull request 25, it was merged, and the app went on
// to download main by itself. It says it was merged, as GitHub has it,
// and not closed.
func TestAMergedPullRequestDownloadsNothing(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"})
	c, _ := newTestUpdating(t, cs, false)
	c.github = &fakeGitHub{pulls: cs, states: map[int]github.State{18: {Merged: true}}}
	cleanStaged(t, c)
	_ = c.Follow("pr-18")
	s := waitFor(t, c, "gone", func(s UpdateState) bool { return s.Phase == "gone" && s.Ended != "" })
	if s.Gone != "pr-18" || s.Ended != "merged" || s.Follows != "" || s.Next != "" || c.staged() != "" {
		t.Errorf("%+v, staged %q", s, c.staged())
	}
	// Picking main is how it goes on.
	_ = c.Follow("main")
	s = waitFor(t, c, "ready with main", func(s UpdateState) bool { return s.Phase == "ready" })
	if s.Follows != "main" || s.Gone != "" || s.Ended != "" || s.Next != "0.3.0-main.5" {
		t.Errorf("%+v", s)
	}
}

// fakeGitHub says what GitHub says of a channel's newest commit and its
// build, or that it cannot be asked, as with no token when it was told
// nothing. pulls answers the open pull requests.
type fakeGitHub struct {
	mu     sync.Mutex
	newest string
	build  github.Build
	err    error
	pulls  interface {
		Open(context.Context) ([]github.Pull, error)
	}
	// coming counts the asks about a build.
	coming int
	// states is what it says of pull requests by number, nothing of one
	// it does not hold, as with no token, and failing those it cannot be
	// asked about.
	states  map[int]github.State
	failing map[int]bool
	// asking is told the number of each pull request asked about, and
	// hold, once it is set, keeps each such ask from answering until it
	// is closed, when they are set.
	asking chan int
	hold   chan struct{}
	// fault is told the name of each ask, when it is set, to panic in the
	// one a test is about, the way the app would on an answer it does not
	// expect.
	fault func(ask string)
}

// faults lets the ask named fault where the test wants it to.
func (f *fakeGitHub) faults(ask string) {
	if f.fault != nil {
		f.fault(ask)
	}
}

func (f *fakeGitHub) says(newest string, what github.Coming, err error) {
	f.saysBuild(newest, github.Build{What: what}, err)
}

// saysBuild is says with when each part of the build began.
func (f *fakeGitHub) saysBuild(newest string, b github.Build, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.newest, f.build, f.err = newest, b, err
}

func (f *fakeGitHub) Open(ctx context.Context) ([]github.Pull, error) {
	f.faults("the open pull requests")
	if f.pulls == nil {
		return nil, nil
	}
	return f.pulls.Open(ctx)
}

func (f *fakeGitHub) Head(context.Context, string) (string, error) {
	f.faults("the newest commit")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.newest == "" && f.err == nil {
		return "", github.ErrNoKey
	}
	return f.newest, f.err
}

func (f *fakeGitHub) State(_ context.Context, number int) (github.State, error) {
	f.faults("what became of a pull request")
	f.mu.Lock()
	asking, hold := f.asking, f.hold
	f.mu.Unlock()
	if asking != nil {
		asking <- number
	}
	if hold != nil {
		<-hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing[number] {
		return github.State{}, errors.New("GitHub answered 502 Bad Gateway")
	}
	st, ok := f.states[number]
	if !ok {
		return github.State{}, github.ErrNoKey
	}
	return st, nil
}

func (f *fakeGitHub) Coming(context.Context, string) (github.Build, error) {
	f.faults("the build of a commit")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.coming++
	return f.build, f.err
}

// With the GitHub token, the app asks GitHub itself whether the followed
// channel's newest commit is being built, or its build failed, so the
// page says so from the moment GitHub starts the build, whatever the list
// says. publish.yml wrote it into the list at every start of a build,
// and on 18 December 2026 those runs used up the workflows' calls. The
// build there still downloads: it is the newest there is. With no token
// nothing is said.
func TestGitHubSaysWhetherANewerCommitIsBeingBuilt(t *testing.T) {
	const newer = "def5678abcdef0123456789abcdef0123456789a"
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	c, _ := newTestUpdating(t, cs, false)
	cleanStaged(t, c)
	c.after = never
	gh := &fakeGitHub{pulls: cs}
	gh.says(newer, github.Building, nil)
	c.github = gh
	_ = c.Follow("pr-20")
	s := waitFor(t, c, "being built", func(s UpdateState) bool { return s.Phase == "ready" && s.Building == newer })
	if s.Failed != "" || s.Next != "0.3.0-pr20.9" {
		t.Errorf("%+v", s)
	}
	gh.says(newer, github.Failed, nil)
	c.check()
	waitFor(t, c, "failed", func(s UpdateState) bool { return s.Failed == newer && s.Building == "" })
	// The newest commit is the build's own: nothing more to say, and its
	// build is not asked about.
	gh.says("abc1234"+newer[7:], github.Building, nil)
	gh.mu.Lock()
	asked := gh.coming
	gh.mu.Unlock()
	c.check()
	waitFor(t, c, "said nothing", func(s UpdateState) bool { return s.Failed == "" && s.Building == "" })
	gh.mu.Lock()
	if gh.coming != asked {
		t.Errorf("the build of the commit the list has was asked about %d times", gh.coming-asked)
	}
	gh.mu.Unlock()
	// GitHub cannot be asked: nothing is said.
	gh.says(newer, github.Building, nil)
	c.check()
	waitFor(t, c, "being built again", func(s UpdateState) bool { return s.Building == newer })
	gh.says("", github.Nothing, github.ErrNoKey)
	c.check()
	waitFor(t, c, "nothing", func(s UpdateState) bool { return s.Building == "" && s.Failed == "" })
}

// A fault in what the app makes of one answer of GitHub's ends that ask and
// not the app, issue 630. The look goes on: main's build still comes, since
// it may be the one that mends the fault. The next look asks again, so
// nothing the fault left unsaid stays unsaid.
func TestAFaultInAnAnswerOfGitHubsEndsThatAskAlone(t *testing.T) {
	const newer = "def5678abcdef0123456789abcdef0123456789a"
	for _, ask := range []string{"the open pull requests", "the newest commit", "the build of a commit", "what became of a pull request"} {
		t.Run(ask, func(t *testing.T) {
			cs := newChannelServer(t)
			cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
			c, _ := newTestUpdating(t, cs, false)
			cleanStaged(t, c)
			c.after = never
			var broken atomic.Bool
			broken.Store(true)
			hit := make(chan struct{}, 1)
			gh := &fakeGitHub{pulls: cs, states: map[int]github.State{20: {Open: true, Conflict: true}}}
			gh.fault = func(now string) {
				if now != ask || !broken.Load() {
					return
				}
				select {
				case hit <- struct{}{}:
				default:
				}
				panic("a fault in what GitHub answered")
			}
			gh.says(newer, github.Building, nil)
			c.github = gh
			c.pullsSeen([]github.Pull{{Number: 20, Title: "twenty", Ours: true}})
			_ = c.Follow("main")
			s := waitDone(t, c, "main's build, whatever faulted", func(s UpdateState) bool { return s.Phase == "ready" })
			if s.Next != "0.3.0-main.4" {
				t.Errorf("%+v", s)
			}
			<-hit
			// The page says that the list is the one read last.
			if s.Unlisted != (ask == "the open pull requests") {
				t.Errorf("the page says the pull requests could not be read: %v", s.Unlisted)
			}
			broken.Store(false)
			c.checkNow()
			waitFor(t, c, "all GitHub says once nothing faults", func(s UpdateState) bool {
				return s.Phase == "ready" && s.Building == newer && !s.Unlisted &&
					slices.ContainsFunc(s.Channels, func(ch UpdateChannel) bool { return ch.ID == "pr-20" && ch.Conflict })
			})
		})
	}
}

// How long a build on its way still takes is said from the builds
// published last, and worked out again on every look. Another channel's
// build published meanwhile changes nothing of what is said of the commit
// being built, only of the next one.
func TestTheTimeABuildStillTakesIsSaid(t *testing.T) {
	const newer, newest = "def5678abcdef0123456789abcdef0123456789a", "fed8765abcdef0123456789abcdef0123456789a"
	cs := newChannelServer(t)
	builds := [][3]string{{"main", "0.3.0-main.4", "main"}, {"pr-20", "0.3.0-pr20.9", "twenty"}}
	// Both took nine and a half minutes until they were signed, so ten.
	cs.made = map[string]time.Time{
		"0.3.0-main.4": testNow.Add(-570 * time.Second),
		"0.3.0-pr20.9": testNow.Add(-570 * time.Second),
	}
	cs.publish(t, builds...)
	c, _ := newTestUpdating(t, cs, false)
	cleanStaged(t, c)
	c.after = never
	gh := &fakeGitHub{pulls: cs}
	c.github = gh
	var on atomic.Int64
	c.now = func() time.Time { return testNow.Add(time.Duration(on.Load())) }
	onMac := func(commit string) {
		gh.saysBuild(commit, github.Build{What: github.Building, Begun: testNow.Add(-time.Minute), OnMac: testNow}, nil)
	}
	left := func(what string, seconds int) {
		t.Helper()
		waitFor(t, c, what, func(s UpdateState) bool { return s.Building != "" && s.Left != nil && s.Left.Seconds == seconds })
	}
	onMac(newer)
	_ = c.Follow("pr-20")
	left("ten minutes but the wait for a Mac", 558)
	waitDone(t, c, "ready", func(s UpdateState) bool { return s.Phase == "ready" })

	// main's next build took twenty minutes, so the usual is fifteen.
	cs.made["0.3.0-main.5"] = testNow.Add(-1170 * time.Second)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, builds[1])
	on.Store(int64(3 * time.Minute))
	c.check()
	left("three minutes less", 378)
	// The look before has read main's new build, and this one still goes
	// by what a build usually took when this one began.
	on.Store(int64(4 * time.Minute))
	c.check()
	left("a minute less", 318)
	// GitHub answers nothing once, and then not when the build began.
	gh.says("", github.Nothing, errors.New("GitHub answered 503"))
	c.check()
	waitFor(t, c, "nothing while GitHub is not answering", func(s UpdateState) bool { return s.Building == "" })
	on.Store(int64(5 * time.Minute))
	onMac(newer)
	c.check()
	left("still by the ten minutes it began with", 258)
	gh.says(newer, github.Building, nil)
	on.Store(int64(5*time.Minute + 30*time.Second))
	c.check()
	left("by when it was said to begin before", 228)

	on.Store(0)
	onMac(newest)
	c.check()
	left("fifteen minutes but the wait for a Mac", 837)

	// Another channel picked shows nothing of this one's build from the
	// pick on, which the rule of Check drew until GitHub answered.
	var mu sync.Mutex
	var picked []UpdateState
	// The look before may still be telling what GitHub said, see send.
	c.sending.Lock()
	was := c.emit
	c.emit = func(s UpdateState) {
		mu.Lock()
		if s.Picked == "main" && s.Phase == "checking" {
			picked = append(picked, s)
		}
		mu.Unlock()
		was(s)
	}
	c.sending.Unlock()
	gh.says("", github.Nothing, github.ErrNoKey)
	_ = c.Follow("main")
	waitDone(t, c, "main is ready", func(s UpdateState) bool { return s.Phase == "ready" })
	mu.Lock()
	if len(picked) == 0 {
		t.Error("the pick was not shown")
	}
	for _, s := range picked {
		if s.Building != "" || s.Left != nil {
			t.Errorf("main picked, %s is said to be built with %+v left", s.Building, s.Left)
		}
	}
	mu.Unlock()
	gh.says(newest, github.Building, nil)
	_ = c.Follow("pr-20")
	waitDone(t, c, "pr-20 is ready again", func(s UpdateState) bool { return s.Phase == "ready" && s.Building == newest })

	gh.says(newest, github.Failed, nil)
	c.check()
	waitFor(t, c, "nothing left of a build that failed", func(s UpdateState) bool { return s.Failed == newest && s.Left == nil })
}

// What GitHub said of one channel says nothing of another: once main is
// picked, nothing is said of main until GitHub answers for it. An answer from an ask started before the newest
// that answered is not taken either.
func TestGitHubsAnswerIsOfItsChannel(t *testing.T) {
	const newer = "def5678abcdef0123456789abcdef0123456789a"
	c := &updating{}
	c.list = updates.List{Channels: []updates.Build{
		{Channel: "main", Commit: "abc1234"},
		{Channel: "pr-20", Commit: "abc1234"},
	}}
	c.coming = comingFact{channel: "pr-20", commit: newer, build: github.Build{What: github.Building}, ok: true, ask: 2}
	s := UpdateState{Picked: "pr-20"}
	c.factsLocked(&s)
	if s.Building != newer {
		t.Errorf("pr-20: %+v", s)
	}
	s = UpdateState{Picked: "main"}
	c.factsLocked(&s)
	if s.Building != "" {
		t.Errorf("main said %q, which GitHub said of pr-20", s.Building)
	}
}

// A pull request that no longer merges into main is listed and says so,
// and its build still downloads: it is the branch as it is.
func TestAPullRequestInConflictIsListedAndSaysSo(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	c, _ := newTestUpdating(t, cs, false)
	c.github = &fakeGitHub{pulls: cs, states: map[int]github.State{20: {Open: true, Conflict: true}}}
	cleanStaged(t, c)
	c.after = never
	_ = c.Follow("pr-20")
	s := waitDone(t, c, "ready and in conflict", func(s UpdateState) bool {
		return s.Phase == "ready" && slices.ContainsFunc(s.Channels, func(ch UpdateChannel) bool { return ch.Conflict })
	})
	if s.Next != "0.3.0-pr20.9" {
		t.Errorf("the build of a pull request in conflict did not download: %+v", s)
	}
	said := map[string]bool{}
	for _, ch := range s.Channels {
		said[ch.ID] = ch.Conflict
	}
	if !said["pr-20"] || said["main"] {
		t.Errorf("the channels say %v, want pr-20 in conflict and main not", said)
	}
}

// With the GitHub token, the app asks GitHub itself which pull requests
// conflict with main and what became of the one followed, so the page
// says it at once, though its entry is still there.
func TestGitHubSaysWhichPullRequestsConflictOrEnded(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"},
		[3]string{"pr-18", "0.3.0-pr18.2", "eighteen"}, [3]string{"pr-17", "0.3.0-pr17.1", "seventeen"})
	c, _ := newTestUpdating(t, cs, false)
	cleanStaged(t, c)
	c.after = never
	gh := &fakeGitHub{pulls: cs, states: map[int]github.State{20: {Open: true, Conflict: true}, 18: {Merged: true}}}
	c.github = gh
	_ = c.Follow("pr-18")
	s := waitFor(t, c, "merged and in conflict", func(s UpdateState) bool {
		return s.Gone == "pr-18" && s.Ended == "merged" &&
			slices.ContainsFunc(s.Channels, func(ch UpdateChannel) bool { return ch.Conflict })
	})
	// 18's entry is still there, and the look after GitHub said it was
	// merged downloads nothing of it.
	c.check()
	waitDone(t, c, "looked again", func(UpdateState) bool { return true })
	if c.staged() != "" {
		t.Errorf("the build of a merged pull request was downloaded: %s", c.staged())
	}
	said := map[string]bool{}
	for _, ch := range s.Channels {
		said[ch.ID] = ch.Conflict
	}
	if _, listed := said["pr-18"]; listed || !said["pr-20"] || said["pr-17"] || said["main"] {
		t.Errorf("the channels say %v, want pr-20 in conflict, pr-18 gone, the rest listed and not", said)
	}
}

// The ask about the pull requests that starts once the open ones are
// read names only the one followed, since the builds are not read yet.
// When the builds are read while it still runs, the pull requests they
// add are asked about once it ends. They were left until the next look,
// and nightly on a Mac, where the first ask was slow, the page never said
// which conflicts, issue 339.
func TestPullRequestsListedDuringAnAskAreAskedAboutAfterIt(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"},
		[3]string{"pr-18", "0.3.0-pr18.2", "eighteen"})
	c, _ := newTestUpdating(t, cs, false)
	cleanStaged(t, c)
	c.after = never
	gh := &fakeGitHub{pulls: cs, states: map[int]github.State{20: {Open: true, Conflict: true}, 18: {Open: true}},
		asking: make(chan int, 8), hold: make(chan struct{})}
	c.github = gh
	_ = c.Follow("pr-18")
	if n := <-gh.asking; n != 18 {
		t.Fatalf("the first ask is about %d, want the one followed", n)
	}
	// The builds are read while the first ask is held.
	waitFor(t, c, "the builds read", func(s UpdateState) bool {
		return slices.ContainsFunc(s.Channels, func(ch UpdateChannel) bool { return ch.ID == "pr-20" && ch.Version != "" })
	})
	close(gh.hold)
	waitFor(t, c, "20 in conflict", func(s UpdateState) bool {
		return slices.ContainsFunc(s.Channels, func(ch UpdateChannel) bool { return ch.ID == "pr-20" && ch.Conflict })
	})
}

// What GitHub said last of a pull request stands while it cannot be
// asked, and whether one conflicts stands while GitHub works it out again
// after a push, which it does on every merge into main. One GitHub never
// answered for the list says.
func TestWhatGitHubSaidOfAPullRequestStands(t *testing.T) {
	gh := &fakeGitHub{}
	c := &updating{github: gh}
	c.states = map[string]github.State{"pr-20": {Open: true, Conflict: true}}
	ask := func(states map[int]github.State, failing map[int]bool) map[string]github.State {
		gh.mu.Lock()
		gh.states, gh.failing = states, failing
		gh.mu.Unlock()
		c.askingStates = true
		c.askStates(context.Background(), []string{"pr-20", "pr-21"})
		if c.askingStates {
			t.Error("the ask did not end")
		}
		return c.states
	}
	got := ask(map[int]github.State{20: {Open: true, Unknown: true}, 21: {Open: true, Unknown: true}}, nil)
	if st, ok := got["pr-20"]; !ok || !st.Conflict || st.Unknown {
		t.Errorf("20 while GitHub works it out: %+v, %v", st, ok)
	}
	if _, ok := got["pr-21"]; ok {
		t.Error("21, never answered, is not the list's to say")
	}
	got = ask(nil, map[int]bool{20: true, 21: true})
	if st := got["pr-20"]; !st.Conflict {
		t.Errorf("20 when GitHub fails: %+v", st)
	}
	got = ask(map[int]github.State{20: {Open: true}}, nil)
	if st := got["pr-20"]; st.Conflict {
		t.Errorf("20 once it merges again: %+v", st)
	}
}

// never is a wait between two looks that does not end, so a test looks
// only when it asks to.
func never(UpdateState) <-chan time.Time { return nil }

// lookNow is a wait that is already over.
func lookNow() <-chan time.Time {
	over := make(chan time.Time, 1)
	over <- time.Time{}
	return over
}

// While a commit is being built the app looks every twenty seconds, so the
// build is downloaded soon after it lands, and every minute when nothing
// is on its way, so it hears of a push while that push is still being
// built.
func TestItLooksOftenWhileACommitIsBeingBuilt(t *testing.T) {
	if got := nextCheck(UpdateState{Building: "def5678abcde"}); got != 20*time.Second {
		t.Errorf("while building, looks every %v", got)
	}
	if got := nextCheck(UpdateState{}); got != time.Minute {
		t.Errorf("otherwise, looks every %v", got)
	}
}

// The running build is the channel's build, so there is nothing to fetch.
func TestTheRunningBuildIsCurrent(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", runningVersion(), "main"})
	c, _ := newTestUpdating(t, cs, false)
	c.mu.Lock()
	c.state.Picked = "main"
	c.mu.Unlock()
	c.check()
	if s := c.State(); s.Phase != "current" || s.Next != "" || s.Checked.IsZero() {
		t.Errorf("%+v", s)
	}
	if err := c.Restart(); err == nil {
		t.Error("restarted with nothing ready")
	}
}

// GitHub may serve an older copy of an entry for a while after a new one
// went up. Tim took main's newest build and relaunched, and the list of
// that day still named the build before: the check failed, and Updates
// said it did not get through. An entry behind a build taken of this
// build's channel is no failure. The
// build ready stays ready, and once relaunched the running build is the
// newest. The older build is still never taken.
func TestAnEntryBehindTheBuildTakenIsNoFailure(t *testing.T) {
	cs := newChannelServer(t)
	at := time.Date(2026, 12, 15, 22, 26, 50, 0, time.UTC)
	cs.made = map[string]time.Time{"0.3.0-main.5": at, "0.3.0-main.4": at.Add(-7 * time.Minute)}
	order := &updates.Order{}
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "five"})
	c, _ := testUpdating(t, cs, false, "main", "main")
	c.src.Order = order
	cleanStaged(t, c)
	c.after = never
	c.check()
	if s := c.State(); s.Phase != "ready" || s.Next != "0.3.0-main.5" {
		t.Fatalf("main.5 is not ready: %+v", s)
	}

	cs.publish(t, [3]string{"main", "0.3.0-main.4", "four"})
	c.check()
	if s := c.State(); s.Phase != "ready" || s.Next != "0.3.0-main.5" || s.Problem != "" || s.Detail != "" {
		t.Errorf("with the list behind the build ready: %+v", s)
	}

	// After Relaunch: the build running is main.5, the list still names
	// main.4.
	after, _ := testUpdatingAs(t, cs, "main", "main", "0.3.0-main.5")
	after.src.Order = order
	after.after = never
	after.check()
	if s := after.State(); s.Phase != "current" || s.Problem != "" || s.Detail != "" || s.Next != "" {
		t.Errorf("after relaunching, with the list behind: %+v", s)
	}
	if n := cs.fetches("/main-0.3.0-main.4.zip"); n != 0 {
		t.Errorf("the older build was downloaded %d times", n)
	}
}

// The app looks by itself every minute. A look that finds nothing new
// leaves the page as it stands: shown as Checking, the dot on Updates
// pulsed every minute all day. A look asked for by Check still shows
// Checking, so the click is answered.
func TestALookByItselfThatFindsNothingShowsNothing(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", runningVersion(), "main"})
	c, sent := newTestUpdating(t, cs, false)
	c.mu.Lock()
	c.state.Picked = "main"
	c.mu.Unlock()
	c.check()
	if s := c.State(); s.Phase != "current" {
		t.Fatalf("the first look ended %+v", s)
	}
	before := len(sent(nil))

	c.check()
	for _, s := range sent(nil)[before:] {
		if s.Phase != "current" {
			t.Errorf("a look by itself showed %q", s.Phase)
		}
	}
	if s := c.State(); s.Phase != "current" || s.Checked.IsZero() {
		t.Errorf("after a look by itself %+v", s)
	}

	before = len(sent(nil))
	c.checkNow()
	shown := false
	for _, s := range sent(nil)[before:] {
		shown = shown || s.Phase == "checking"
	}
	if !shown {
		t.Error("Check did not show Checking")
	}
	if s := c.State(); s.Phase != "current" {
		t.Errorf("after Check %+v", s)
	}
}

// An entry that is no build is a problem said in words, and the app
// carries on as it was.
func TestAFailedCheckSaysWhy(t *testing.T) {
	cs := newChannelServer(t)
	cs.entries = map[string][]byte{"main": []byte("<html>Sign in to the Wi-Fi</html>")}
	c, _ := newTestUpdating(t, cs, false)
	c.mu.Lock()
	c.state.Picked = "main"
	c.mu.Unlock()
	c.check()
	s := c.State()
	if s.Phase != "failed" || s.Problem != "The list of builds could not be read. Try again later." || s.Checked.IsZero() {
		t.Errorf("%+v", s)
	}
	if !strings.HasPrefix(s.Detail, "The entry of main is not readable") || strings.Contains(s.Detail, "updater:") {
		t.Errorf("what the system said reads %q", s.Detail)
	}
}

// Tim checked with Wi-Fi off and the page showed the Go error, an address
// and a port, as the reason. A list that cannot be reached says so in
// words, and what the system said is kept apart. A server
// that has closed is what a Mac without a network answers with.
func TestACheckWithNoNetworkSaysSoInWords(t *testing.T) {
	cs := newChannelServer(t)
	c, _ := newTestUpdating(t, cs, false)
	cs.srv.Close()
	c.mu.Lock()
	c.state.Picked = "main"
	c.mu.Unlock()
	c.check()
	s := c.State()
	if s.Phase != "failed" || s.Problem != "Could not reach GitHub. Check your internet connection." {
		t.Errorf("%+v", s)
	}
	if !strings.HasPrefix(s.Detail, "The list of builds could not be fetched") || strings.Contains(s.Problem, "tcp") {
		t.Errorf("the problem reads %q, what the system said %q", s.Problem, s.Detail)
	}
}

// What a failed check says, from the error the updater really hands back
// for what the server did, so words reworded where an error is made fail
// here and not on Tim's Mac. A certificate the Mac does not trust is what
// a hotel's Wi-Fi or a company's proxy shows it, and is the network's.
func TestAFailedCheckSaysInWordsWhatTheServerDid(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*channelServer)
		says string
	}{
		{"busy", func(cs *channelServer) { cs.status = http.StatusServiceUnavailable }, "GitHub is busy. Try again in a few minutes."},
		{"too many", func(cs *channelServer) { cs.status = http.StatusTooManyRequests }, "GitHub is busy. Try again in a few minutes."},
		{"refused", func(cs *channelServer) { cs.status = http.StatusForbidden }, "GitHub turned the request down. Try again later."},
		{"not a build", func(cs *channelServer) { cs.entries["main"] = []byte("<html>Sign in to the Wi-Fi</html>") }, "The list of builds could not be read. Try again later."},
		{"untrusted", func(cs *channelServer) { cs.client = &http.Client{Transport: &http.Transport{}} }, "Could not reach GitHub. Check your internet connection."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			cs := newChannelServer(t)
			cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"})
			c.set(cs)
			u, _ := newTestUpdating(t, cs, false)
			u.mu.Lock()
			u.state.Picked = "main"
			u.mu.Unlock()
			u.check()
			if s := u.State(); s.Phase != "failed" || s.Problem != c.says || s.Detail == "" {
				t.Errorf("says %q, not %q, with %q apart", s.Problem, c.says, s.Detail)
			}
		})
	}
}

// What a failed download says, from the error the updater really hands
// back for the build the server sent.
//
// On the real disk: a build is downloaded into the cache and unpacked.
func TestAFailedDownloadSaysInWordsWhatTheServerDid(t *testing.T) {
	path := "/main-0.3.0-main.4.zip"
	for _, c := range []struct {
		name string
		set  func(*channelServer)
		says string
	}{
		{"not found", func(cs *channelServer) { delete(cs.zips, path) }, "The new build was not found. Try again in a few minutes."},
		{"changed on the way", func(cs *channelServer) {
			b := bytes.Clone(cs.zips[path])
			b[len(b)/2] ^= 0xff
			cs.zips[path] = b
		}, "The new build could not be verified, so it was not used."},
		{"cut short", func(cs *channelServer) { cs.zips[path] = cs.zips[path][:10] }, "The download broke off. Check your internet connection."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			cs := newChannelServer(t)
			cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"})
			cs.mu.Lock()
			c.set(cs)
			cs.mu.Unlock()
			u, _ := newTestUpdating(t, cs, false)
			cleanStaged(t, u)
			u.mu.Lock()
			u.state.Picked = "main"
			u.mu.Unlock()
			u.check()
			if s := u.State(); s.Phase != "failed" || s.Problem != c.says || s.Detail == "" {
				t.Errorf("says %q, not %q, with %q apart", s.Problem, c.says, s.Detail)
			}
		})
	}
}

// What a check or a download says in words, for the errors no test server
// can make: what Tim's Mac said, a disk that is full, a build removed from
// the cache while it came. What the server can do is said in the two tests
// above, from the errors the updater really makes.
func TestUpdateProblemInWords(t *testing.T) {
	offline := "Could not reach GitHub. Check your internet connection."
	for _, c := range []struct {
		err         string
		downloading bool
		says        string
	}{
		// What Tim's Mac said with Wi-Fi off, on 2026-10-20.
		{`updater: all providers failed: channels: the channel list could not be fetched: Get "https://github.com/timmrkz/the-ether-times/releases/download/dev/channels.json": read tcp 192.168.178.31:54974->20.250.119.67:443: read: can't assign requested address`, false, offline},
		{`updater: all providers failed: channels: the channel list could not be fetched: Get "https://github.com/x": dial tcp: lookup github.com: no such host`, false, offline},
		{`updater: all providers failed: channels: the channel list could not be fetched: Get "https://github.com/x": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`, false, offline},
		{`the build could not be downloaded: Get "https://github.com/x": tls: failed to verify certificate: x509: certificate signed by unknown authority`, true, "The download broke off. Check your internet connection."},
		{"the build of main is not signed with this key", true, "The new build could not be verified, so it was not used."},
		{"the download stopped: read tcp 10.0.0.2:5000->1.2.3.4:443: connection reset by peer", true, "The download broke off. Check your internet connection."},
		// Wails' updater, when the disk is full.
		{"updater: fsync: write /Users/tim/Library/Caches/ethertimes/updates/main.zip: no space left on device", true, "The new build could not be saved. Check that the disk has room."},
		{"the build could not be written to the cache: no space left on device", true, "The new build could not be saved. Check that the disk has room."},
		{"the build could not be kept in the cache: rename: permission denied", true, "The new build could not be saved."},
		// Wails' updater, when the app runs where it may not write.
		{"updater: staging dir: mkdir /Volumes/The Ether Times/wails-update-123: read-only file system", true, "The Ether Times cannot update itself where it is. Move it to the Applications folder and open it from there."},
		// The channel was removed while its build came, the disk is fine.
		{"the build went from the cache as it arrived", true, "The new build could not be downloaded."},
		{"the build has no address", true, "The new build could not be downloaded."},
		{"something nobody foresaw", false, "Could not look for a newer build."},
		{"something nobody foresaw", true, "The new build could not be downloaded."},
	} {
		if got := updateProblem(errors.New(c.err), c.downloading); got != c.says {
			t.Errorf("%s\nsays %q\nnot  %q", c.err, got, c.says)
		}
	}
}

// Restart waits for work in hand: the swap happens once the app has quit,
// and quitting now would stop a Collect or a research half way.
func TestRestartWaitsForWork(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"})
	c, _ := newTestUpdating(t, cs, true)
	cleanStaged(t, c)
	_ = c.Follow("main")
	waitFor(t, c, "ready", func(s UpdateState) bool { return s.Phase == "ready" })
	if err := c.Restart(); err == nil || !strings.Contains(err.Error(), "still running") {
		t.Errorf("restarted while work ran: %v", err)
	}
}

// A channel picked while a download runs takes over at once: the download
// of the channel before is stopped, the state shown is the new channel's
// from the moment of the pick, and nothing the old download says after it
// reaches the screen. Tim picked pull request 23 while main downloaded,
// and watched main's download to the end before anything changed. Here
// main's download never finishes at all, so the new pick only gets to
// ready if the old one really was let go of.
func TestAPickStopsTheDownloadBefore(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	cs.mu.Lock()
	cs.slow, cs.slowOnly = make(chan struct{}), "/main-"
	cs.mu.Unlock()
	t.Cleanup(func() { close(cs.slow) })
	c, sent := newTestUpdating(t, cs, false)
	cleanStaged(t, c)
	_ = c.Follow("main")
	waitFor(t, c, "downloading main", func(s UpdateState) bool {
		return s.Phase == "downloading" && s.Next == "0.3.0-main.5"
	})

	before := len(sent(nil))
	_ = c.Follow("pr-20")
	// At once, before any check has answered: the state the pick itself
	// sends. The state read after Follow returns is no proof of that,
	// since the check Follow starts may already have found pr-20 and be
	// downloading it, which is how this failed on CI's Mac. And main's
	// download may say once more that it runs just before the pick.
	pick := slices.IndexFunc(sent(nil)[before:], func(s UpdateState) bool { return s.Picked == "pr-20" })
	if pick < 0 {
		t.Fatal("the pick sent no state")
	}
	if s := sent(nil)[before+pick]; s.Phase != "checking" || s.Next != "" || s.Follows != "pr-20" {
		t.Errorf("right after the pick: %+v", s)
	}
	s := waitFor(t, c, "ready with pr-20", func(s UpdateState) bool {
		return s.Phase == "ready" && s.Next == "0.3.0-pr20.9"
	})
	if s.Follows != "pr-20" || s.Problem != "" {
		t.Errorf("%+v", s)
	}
	for _, st := range sent(nil)[before+pick:] {
		if st.Next == "0.3.0-main.5" || st.Phase == "failed" {
			t.Errorf("after the pick the screen was told %+v", st)
		}
	}
}

// A state left by a change before a pick, and sent after the pick's, is
// not sent: the screen keeps the pick. A progress of the download of the
// channel before left the lock before the pick, and reached the screen
// after it, so the page said Downloading main once pr-20 was picked.
func TestAStateOlderThanTheOneSentIsNotSent(t *testing.T) {
	var sent []UpdateState
	c := &updating{emit: func(s UpdateState) { sent = append(sent, s) }}
	downloading, before := c.apply(func(s *UpdateState) {
		s.Picked, s.Phase, s.Next = "main", "downloading", "0.3.0-main.5"
	})
	picked, after := c.apply(func(s *UpdateState) {
		s.Picked, s.Phase, s.Next = "pr-20", "checking", ""
	})
	c.send(picked, after)
	c.send(downloading, before)
	if len(sent) != 1 || sent[0].Picked != "pr-20" || sent[0].Phase != "checking" {
		t.Errorf("the screen was told %+v", sent)
	}
	// A change after it is sent, as ever.
	c.change(func(s *UpdateState) { s.Phase = "ready" })
	if len(sent) != 2 || sent[1].Picked != "pr-20" || sent[1].Phase != "ready" {
		t.Errorf("the screen was told %+v", sent)
	}
}

// Everything the interface and the timer can do, at once.
func TestUpdatesFromEverywhereAtOnce(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	c, _ := newTestUpdating(t, cs, false)
	cleanStaged(t, c)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for j := range 10 {
				switch (i + j) % 4 {
				case 0:
					_ = c.Follow([]string{"main", "pr-20"}[j%2])
				case 1:
					c.check()
				case 2:
					_ = c.State()
				case 3:
					_ = c.Restart()
				}
			}
		})
	}
	wg.Wait()
	_ = c.Follow("pr-20")
	waitFor(t, c, "ready with pr-20", func(s UpdateState) bool { return s.Phase == "ready" && s.Next == "0.3.0-pr20.9" })
}

func TestFollowRefusesWhatIsNotAChannel(t *testing.T) {
	cs := newChannelServer(t)
	c, _ := newTestUpdating(t, cs, false)
	for _, bad := range []string{"", "../x", "pr-", "pr-0", "Main", "pr-18 "} {
		if err := c.Follow(bad); err == nil {
			t.Errorf("followed %q", bad)
		}
	}
}

func TestPlainUpdateError(t *testing.T) {
	got := plainUpdateError(errors.New("updater: all providers failed: channels: the channel list answered 404 Not Found"))
	if got != "The channel list answered 404 Not Found." {
		t.Errorf("%q", got)
	}
}

// Opening the settings lists the channels, even for a build made by make
// that has never looked, and downloads nothing.
func TestTheSettingsListTheChannelsWithoutDownloading(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	c, _ := newTestUpdating(t, cs, false)
	c.refreshList()
	c.refreshList()
	s := c.State()
	// A build made by make follows nothing until a channel is picked.
	if len(s.Channels) != 2 || s.Phase != "" || s.Follows != "" || s.Gone != "" {
		t.Errorf("%+v", s)
	}
	if n := cs.hits.Load(); n != 1 {
		t.Errorf("read the list %d times", n)
	}
}

// fetches is how often a build was downloaded, or an entry read.
func (cs *channelServer) fetches(path string) int {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.fetched[path]
}

// A build downloaded once is kept: picking another channel and coming back
// has it at once, with nothing downloaded again. Tim went from a channel
// whose build was ready to another and back, nothing pushed in between,
// and downloaded it a second time.
//
// On the real disk: an update is a program that is downloaded, kept and run.
func TestABuildDownloadedIsKeptAcrossPicks(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	c, _ := newTestUpdating(t, cs, false)
	c.src.Cache = t.TempDir()
	cleanStaged(t, c)
	ready := func(version string) {
		t.Helper()
		waitFor(t, c, "ready with "+version, func(s UpdateState) bool { return s.Phase == "ready" && s.Next == version })
	}
	_ = c.Follow("pr-20")
	ready("0.3.0-pr20.9")
	_ = c.Follow("main")
	ready("0.3.0-main.5")
	_ = c.Follow("pr-20")
	ready("0.3.0-pr20.9")
	_ = c.Follow("main")
	ready("0.3.0-main.5")
	if n := cs.fetches("/pr-20-0.3.0-pr20.9.zip"); n != 1 {
		t.Errorf("pull request 20 downloaded %d times", n)
	}
	if n := cs.fetches("/main-0.3.0-main.5.zip"); n != 1 {
		t.Errorf("main downloaded %d times", n)
	}
	if got, _ := os.ReadFile(filepath.Join(c.staged(), "Contents/MacOS/ethertimes-app")); string(got) != "main" {
		t.Errorf("staged %q", got)
	}
}

// A download let go of because another channel was picked goes on, and
// coming back to its channel has it without downloading it again. Tim
// looked at another channel while one downloaded, came back, and it
// downloaded from the start.
//
// On the real disk: an update is a program that is downloaded, kept and run.
func TestADownloadLetGoOfIsThereOnComingBack(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	release := make(chan struct{})
	cs.mu.Lock()
	cs.slow, cs.slowOnly, cs.asked = release, "/main-", make(chan string, 4)
	cs.mu.Unlock()
	let := sync.OnceFunc(func() { close(release) })
	t.Cleanup(let)
	c, _ := newTestUpdating(t, cs, false)
	c.src.Cache = t.TempDir()
	cleanStaged(t, c)
	_ = c.Follow("main")
	// Main's download is on its way into the cache once the server is
	// asked for it, where it is held.
	<-cs.asked
	arrived := c.src.Arrived(cs.sum("/main-0.3.0-main.5.zip"))
	// Arrived is closed already for a build that is not on its way, so a
	// wrong path would make the wait below prove nothing.
	select {
	case <-arrived:
		t.Fatal("main's download is not on its way into the cache")
	default:
	}
	waitFor(t, c, "downloading main", func(s UpdateState) bool {
		return s.Phase == "downloading" && s.Next == "0.3.0-main.5"
	})
	_ = c.Follow("pr-20")
	waitFor(t, c, "ready with pr-20", func(s UpdateState) bool {
		return s.Phase == "ready" && s.Next == "0.3.0-pr20.9"
	})
	// Main's download was waiting on the server all along, and arrives.
	let()
	<-arrived
	if kept, _ := filepath.Glob(filepath.Join(c.src.Cache, "*.zip")); len(kept) != 2 {
		t.Fatalf("main's download was not kept, the cache holds %v", kept)
	}
	_ = c.Follow("main")
	waitFor(t, c, "ready with main", func(s UpdateState) bool {
		return s.Phase == "ready" && s.Next == "0.3.0-main.5"
	})
	if n := cs.fetches("/main-0.3.0-main.5.zip"); n != 1 {
		t.Errorf("main downloaded %d times", n)
	}
	if got, _ := os.ReadFile(filepath.Join(c.staged(), "Contents/MacOS/ethertimes-app")); string(got) != "main" {
		t.Errorf("staged %q", got)
	}
}

// A channel picked as the check before ends is looked for. A check asked
// for while another ran only left word for that one to look again, and
// the one running could already have read that there was nothing more,
// so the pick waited in Checking until the next look, ten minutes later.
// The test holds the first check where it has decided it is done, picks
// another channel there, and only then lets it return.
//
// On the real disk: an update is a program that is downloaded, kept and run.
func TestAPickAsACheckEndsIsLookedFor(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	c, _ := newTestUpdating(t, cs, false)
	c.src.Cache = t.TempDir()
	cleanStaged(t, c)
	// Nothing looks again by itself while the test runs.
	c.after = never
	decided, goOn := make(chan struct{}), make(chan struct{})
	var once sync.Once
	c.ended = func() {
		once.Do(func() {
			close(decided)
			<-goOn
		})
	}
	let := sync.OnceFunc(func() { close(goOn) })
	t.Cleanup(let)
	_ = c.Follow("main")
	<-decided
	if s := c.State(); s.Phase != "ready" || s.Next != "0.3.0-main.5" {
		t.Fatalf("the first check ended with %+v", s)
	}
	_ = c.Follow("pr-20")
	// The pick has been heard: it ran a check of its own, or it left word
	// for the one held.
	waitFor(t, c, "the pick heard", func(s UpdateState) bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.again || s.Phase == "ready"
	})
	let()
	// Every check ends, whatever it found, so the wait ends either way,
	// and a pick that was lost fails here with the state it left. Only
	// checking is asked: a lost pick leaves again set for ever.
	s := waitFor(t, c, "every check ended", func(UpdateState) bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.checking
	})
	if s.Phase != "ready" || s.Next != "0.3.0-pr20.9" {
		t.Errorf("once every check ended: %+v", s)
	}
}

// Check reads the entries at once, even while a download is waited for,
// so a channel made a moment ago is on the list. It waited for the
// check already running.
//
// On the real disk: an update is a program that is downloaded, kept and run.
func TestCheckReadsTheEntriesAtOnce(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"})
	release := make(chan struct{})
	cs.mu.Lock()
	cs.slow, cs.slowOnly = release, "/main-"
	cs.mu.Unlock()
	let := sync.OnceFunc(func() { close(release) })
	t.Cleanup(let)
	c, _ := newTestUpdating(t, cs, false)
	c.src.Cache = t.TempDir()
	cleanStaged(t, c)
	c.after = never
	_ = c.Follow("main")
	waitFor(t, c, "downloading main", func(s UpdateState) bool { return s.Phase == "downloading" })
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, [3]string{"pr-21", "0.3.0-pr21.1", "twenty-one"})
	c.checkNow()
	var ids []string
	for _, ch := range c.State().Channels {
		ids = append(ids, ch.ID)
	}
	if strings.Join(ids, " ") != "main pr-21" {
		t.Errorf("the list after Check: %v", ids)
	}
	// The download arrives, and the check ends with it, so nothing goes on
	// into the next test.
	let()
	waitDone(t, c, "ready", func(s UpdateState) bool { return s.Phase == "ready" && s.Next == "0.3.0-main.5" })
}

// The app holds the newest build of the channel it follows. A build that
// is ready and not yet installed is replaced by a newer one once the newer
// one has fully arrived and passed its checks, and the one it replaces is
// removed. Until then, quitting installs the one that is ready: a newer
// build that fails, or is still on its way, never leaves the app with
// nothing to install. The second download used to throw the ready build
// away before it began.
//
// On the real disk: an update is a program that is unpacked on the disk and put in place.
func TestANewerBuildReplacesTheOneReady(t *testing.T) {
	t.Parallel()
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "five"})
	c, _ := newTestUpdating(t, cs, false)
	c.app = inApplications
	cleanStaged(t, c)
	var mu sync.Mutex
	var from string
	c.install = func(_, staged, _ string, _ bool) error {
		mu.Lock()
		from = staged
		mu.Unlock()
		return nil
	}
	// What quitting now would put in place, and what that build says.
	quit := func() (string, string) {
		t.Helper()
		mu.Lock()
		from = ""
		mu.Unlock()
		c.installOnQuit()
		// The app did not really quit, so it goes on as before.
		c.mu.Lock()
		c.leaving = false
		c.mu.Unlock()
		mu.Lock()
		defer mu.Unlock()
		if from == "" {
			return "", ""
		}
		got, _ := os.ReadFile(filepath.Join(from, "Contents/MacOS/ethertimes-app"))
		return from, string(got)
	}
	// Nothing looks again by itself while the test runs, and every check
	// below is the test's own: each waits for the one before to end.
	c.after = never
	readied := make(chan struct{}, 8)
	c.readied = func() { readied <- struct{}{} }
	_ = c.Follow("main")
	waitDone(t, c, "ready", func(s UpdateState) bool { return s.Phase == "ready" && s.Next == "0.3.0-main.5" })
	// The app wakes what the new build waits for as it opens, see soundparts.go.
	<-readied
	first, says := quit()
	if says != "five" {
		t.Fatalf("ready with main.5, quitting installs %q saying %q", first, says)
	}

	// A newer build that does not arrive whole leaves the one that is
	// ready as it was.
	cs.publish(t, [3]string{"main", "0.3.0-main.6", "six"})
	cs.mu.Lock()
	broken := append([]byte(nil), cs.zips["/main-0.3.0-main.6.zip"]...)
	broken[len(broken)/2] ^= 0xff
	cs.zips["/main-0.3.0-main.6.zip"] = broken
	cs.mu.Unlock()
	c.check()
	if s := c.State(); s.Phase != "ready" || s.Next != "0.3.0-main.5" {
		t.Errorf("after a newer build failed: %+v", s)
	}
	if at, says := quit(); at != first || says != "five" {
		t.Errorf("after a newer build failed, quitting installs %q saying %q", at, says)
	}

	// While the next one is on its way, the page still says the one that
	// is ready, and quitting installs it.
	release := make(chan struct{})
	let := sync.OnceFunc(func() { close(release) })
	t.Cleanup(let)
	cs.mu.Lock()
	cs.slow, cs.slowOnly, cs.asked = release, "/main-0.3.0-main.7", make(chan string, 4)
	cs.mu.Unlock()
	cs.publish(t, [3]string{"main", "0.3.0-main.7", "seven"})
	go c.check()
	<-cs.asked
	if s := c.State(); s.Phase != "ready" || s.Next != "0.3.0-main.5" {
		t.Errorf("while main.7 downloads: %+v", s)
	}
	if at, says := quit(); at != first || says != "five" {
		t.Errorf("while main.7 downloads, quitting installs %q saying %q", at, says)
	}

	// Once it is here, it is the one, and the one before is gone. It is
	// removed after the state says main.7 is ready, so the check is waited
	// for to the end.
	let()
	waitDone(t, c, "ready with main.7", func(s UpdateState) bool { return s.Phase == "ready" && s.Next == "0.3.0-main.7" })
	if at, says := quit(); at == "" || says != "seven" {
		t.Errorf("with main.7 ready, quitting installs %q saying %q", at, says)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Errorf("the build main.7 replaced is still there: %v", err)
	}
}

// The regular looks go on while a build is ready, and the newer build
// they find takes its place without anybody clicking anything.
func TestARegularLookReplacesTheBuildReady(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "five"})
	c, _ := newTestUpdating(t, cs, false)
	cleanStaged(t, c)
	// The test says when the wait between two looks is over.
	looks := make(chan time.Time)
	c.after = func(UpdateState) <-chan time.Time { return looks }
	_ = c.Follow("main")
	waitFor(t, c, "ready with main.5", func(s UpdateState) bool { return s.Phase == "ready" && s.Next == "0.3.0-main.5" })
	cs.publish(t, [3]string{"main", "0.3.0-main.6", "six"})
	looks <- time.Time{}
	waitFor(t, c, "ready with main.6", func(s UpdateState) bool { return s.Phase == "ready" && s.Next == "0.3.0-main.6" })
}

// A newer build that arrives while quitting is putting the build ready in
// place does not remove it: the step that puts it in place reads it once
// the app is gone.
//
// On the real disk: an update is a program that is unpacked on the disk and put in place.
func TestABuildBeingPutInPlaceStays(t *testing.T) {
	t.Parallel()
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "five"})
	c, _ := newTestUpdating(t, cs, false)
	c.app = inApplications
	cleanStaged(t, c)
	c.install = func(string, string, string, bool) error { return nil }
	_ = c.Follow("main")
	waitFor(t, c, "ready", func(s UpdateState) bool { return s.Phase == "ready" })
	first := c.staged()
	c.installOnQuit()
	cs.publish(t, [3]string{"main", "0.3.0-main.6", "six"})
	c.check()
	waitFor(t, c, "ready with main.6", func(s UpdateState) bool { return s.Phase == "ready" && s.Next == "0.3.0-main.6" })
	if _, err := os.Stat(first); err != nil {
		t.Errorf("the build going in place was removed: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(first)) })
}

// A pull request followed that has left the list is closed, and the state
// says so in one place: the phase is gone whenever gone is set. Reading
// the list for the page used to set gone and leave the phase as it was,
// so after a restart a build made on the Mac showed the pull request
// closed in the list and Not checked yet under it.
func TestAChannelGoneIsSaidInOnePlace(t *testing.T) {
	t.Parallel()
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	// Pull request 138 picked in a run before, as updates.json gives it
	// back to a build from a channel after a restart. Nothing has started
	// it looking, so the only read is the page asking for the channels.
	c, _ := testUpdating(t, cs, false, "main", "pr-138")
	cleanStaged(t, c)
	c.refreshList()
	if s := c.State(); s.Gone != "pr-138" || s.Phase != "gone" {
		t.Errorf("after a restart the list says %q is gone and the phase is %q", s.Gone, s.Phase)
	}

	// A build that is ready, of a pull request that is then closed, is
	// not installed on the way out while the page says it is closed.
	c.app = inApplications
	var started int
	c.install = func(string, string, string, bool) error { started++; return nil }
	_ = c.Follow("pr-20")
	waitFor(t, c, "ready", func(s UpdateState) bool { return s.Phase == "ready" })
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"})
	c.mu.Lock()
	c.listed = time.Time{}
	c.mu.Unlock()
	c.refreshList()
	s := c.State()
	if s.Gone != "pr-20" || s.Phase != "gone" || s.Next != "" {
		t.Errorf("closed while ready: %+v", s)
	}
	c.installOnQuit()
	if started != 0 {
		t.Error("a closed pull request's build went in on the way out")
	}
}

// A build made on the Mac that follows nothing, asked to look from the app
// menu, reads the list and still follows nothing. It said it was the
// newest build of main.
func TestFollowingNothingIsNeverUpToDate(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"})
	c, _ := newTestUpdating(t, cs, false)
	c.checkNow()
	if s := c.State(); s.Phase != "" || s.Follows != "" || s.Gone != "" || len(s.Channels) != 1 {
		t.Errorf("%+v", s)
	}
}

// A build made on the Mac starts out following nothing, whatever an
// earlier build picked: Tim made one with make install and found it
// following pull request 143, picked by a build before it, and offering
// a Check that would never look by itself. It does not look when it
// starts, and Check from the app menu has nothing to look for. Picking a
// channel follows it fully: it looks at once, the newest build downloads,
// and it goes on looking after that.
func TestABuildMadeOnTheMacStartsOutFollowingNothing(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, [3]string{"pr-143", "0.3.0-pr143.2", "pr"})
	c, _ := testUpdating(t, cs, false, "", "pr-143")
	cleanStaged(t, c)
	// Each look ends by asking for the wait before the next one. The
	// first three waits are over at once. The fourth closes looked and
	// never ends, so the loop waits until shutDown.
	var looks atomic.Int32
	looked := make(chan struct{})
	c.after = func(UpdateState) <-chan time.Time {
		switch n := looks.Add(1); {
		case n < 4:
			return lookNow()
		case n == 4:
			close(looked)
		}
		return nil
	}
	c.start()
	c.check()
	c.mu.Lock()
	looking := c.looking
	c.mu.Unlock()
	if looking {
		t.Error("it started looking now and then")
	}
	if s := c.State(); s.Picked != "" || s.Follows != "" || s.Phase != "" || cs.hits.Load() != 0 {
		t.Errorf("started as %+v, the list read %d times", s, cs.hits.Load())
	}
	// The page lists the channels, and still nothing is followed.
	c.refreshList()
	if s := c.State(); s.Picked != "" || s.Follows != "" || s.Gone != "" || s.Phase != "" || len(s.Channels) != 2 {
		t.Errorf("with the list read: %+v", s)
	}

	read := cs.hits.Load()
	if err := c.Follow("main"); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	looking = c.looking
	c.mu.Unlock()
	if !looking {
		t.Fatal("the pick did not start looking now and then")
	}
	s := waitFor(t, c, "ready with main", func(s UpdateState) bool { return s.Phase == "ready" && s.Next == "0.3.0-main.5" })
	if s.Picked != "main" || s.Follows != "main" {
		t.Errorf("ready as %+v", s)
	}
	// Each look reads the list, the one the pick asked for and three more.
	<-looked
	if n := cs.hits.Load() - read; n < 4 {
		t.Errorf("after the pick it looked %d times, and stopped", n)
	}
}

// A build from a channel goes on following what was picked in a run
// before, and looks for it as it starts.
func TestABuildFromAChannelFollowsWhatWasPicked(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	c, _ := testUpdating(t, cs, false, "main", "pr-20")
	cleanStaged(t, c)
	if s := c.State(); s.Picked != "pr-20" || s.Channel != "main" {
		t.Errorf("started as %+v", s)
	}
	c.start()
	s := waitFor(t, c, "ready with pr-20", func(s UpdateState) bool { return s.Phase == "ready" })
	if s.Next != "0.3.0-pr20.9" || s.Follows != "pr-20" {
		t.Errorf("%+v", s)
	}
}

// Shutting down ends the looks: the check in hand lets go of a download
// that never comes, the loop stops, and nothing looks after. A loop left
// looking every twenty milliseconds after its test read whichever later
// test's server was given the same port, and the later test counted reads
// it never made.
//
// On the real disk: an update is a program that is downloaded, kept and run.
func TestShuttingDownEndsTheLooks(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.5", "main"})
	release := make(chan struct{})
	cs.mu.Lock()
	cs.slow, cs.slowOnly = release, "/main-"
	cs.mu.Unlock()
	t.Cleanup(func() { close(release) })
	c, _ := newTestUpdating(t, cs, false)
	c.src.Cache = t.TempDir()
	cleanStaged(t, c)
	c.after = func(UpdateState) <-chan time.Time { return lookNow() }
	var ends atomic.Int32
	c.ended = func() { ends.Add(1) }
	_ = c.Follow("main")
	waitFor(t, c, "downloading main", func(s UpdateState) bool { return s.Phase == "downloading" })
	// A shutDown that waited for the download, which never comes, would
	// be ended by go test's -timeout.
	c.shutDown()
	c.mu.Lock()
	checking := c.checking
	c.mu.Unlock()
	n := ends.Load()
	if checking || n != 1 {
		t.Errorf("after shutting down a check runs: %v, %d ended", checking, n)
	}
	// Nothing starts a check after it.
	c.check()
	_ = c.Follow("main")
	c.checkNow()
	if got := ends.Load(); got != n {
		t.Errorf("%d checks ran after shutting down", got-n)
	}
}

// staged is where the build that is ready was unpacked, or empty.
func (c *updating) staged() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.held == nil {
		return ""
	}
	return c.held.DownloadedPath()
}

// From GitHub, the page lists main and the open pull requests of this
// repository that GitHub's API names, by their titles now, each read from
// its own entry from the first look on. One with no build yet says so,
// and followed it is never up to date. A fork's is not listed and its
// entry not read, and one closed leaves at the next look.
func TestTheChannelsAreTheOpenPullRequests(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	cs.mu.Lock()
	cs.open[0].Title = "Twenty, renamed"
	cs.open = append(cs.open,
		github.Pull{Number: 21, Title: "No build yet", Head: "abc1234" + strings.Repeat("0", 33), Ours: true},
		github.Pull{Number: 22, Title: "From a fork", Head: "abc1234" + strings.Repeat("0", 33)})
	cs.mu.Unlock()
	c, _ := newTestUpdating(t, cs, false)
	cleanStaged(t, c)
	c.after = never
	_ = c.Follow("main")
	s := waitDone(t, c, "ready", func(s UpdateState) bool { return s.Phase == "ready" })
	said := map[string]UpdateChannel{}
	for _, ch := range s.Channels {
		said[ch.ID] = ch
	}
	if got := channelIDs(s); got != "main pr-20 pr-21" {
		t.Errorf("listed %s, want main, pr-20 and pr-21", got)
	}
	if ch := said["pr-20"]; ch.Name != "Twenty, renamed" || ch.NoBuild || ch.Version != "0.3.0-pr20.9" {
		t.Errorf("pr-20 is listed as %+v, not by its title now with its build", ch)
	}
	if !said["pr-21"].NoBuild || said["main"].NoBuild {
		t.Errorf("listed %+v, want pr-21 alone with no build", s.Channels)
	}
	if n := cs.fetches("/channel-pr-22.json"); n != 0 {
		t.Errorf("the entry of a fork's pull request was read %d times", n)
	}
	_ = c.Follow("pr-21")
	s = waitDone(t, c, "following pr-21", func(s UpdateState) bool { return s.Follows == "pr-21" && s.Phase == "current" })
	if s.Gone != "" || c.staged() != "" {
		t.Errorf("following a pull request with no build: %+v, staged %q", s, c.staged())
	}
	cs.mu.Lock()
	cs.open = nil
	cs.mu.Unlock()
	c.check()
	waitFor(t, c, "pr-20 gone", func(s UpdateState) bool { return channelIDs(s) == "main" && s.Gone == "pr-21" })
}

// Until GitHub has said which pull requests are open, a look reads main's
// entry alone and says it does not know every channel, so the cache keeps
// every build.
func TestTheEntriesReadAreTheOpenPullRequests(t *testing.T) {
	c := &updating{}
	if chans, all := c.entryChannels(); !slices.Equal(chans, []string{"main"}) || all {
		t.Errorf("before GitHub answered: %v, all %v", chans, all)
	}
	c.pullsSeen([]github.Pull{{Number: 20, Ours: true}, {Number: 22}})
	if chans, all := c.entryChannels(); !slices.Equal(chans, []string{"main", "pr-20"}) || !all {
		t.Errorf("once GitHub answered: %v, all %v", chans, all)
	}
}

// A channel found to have no build goes on saying so through a look that
// cannot read its entry, and stops once a look reads a build of it.
func TestNoBuildYetStaysThroughALookThatFails(t *testing.T) {
	cs := newChannelServer(t)
	main := [3]string{"main", "0.3.0-main.4", "main"}
	cs.publish(t, main)
	cs.mu.Lock()
	cs.open = []github.Pull{{Number: 21, Title: "twenty-one", Ours: true}}
	cs.mu.Unlock()
	c, _ := testUpdatingAs(t, cs, "main", "", "0.3.0-main.4")
	c.after = never
	noBuild := func() bool {
		t.Helper()
		c.check()
		s := c.State()
		if got := channelIDs(s); got != "main pr-21" {
			t.Fatalf("listed %s, want main and pr-21", got)
		}
		return s.Channels[1].NoBuild
	}
	if !noBuild() {
		t.Error("pr-21, whose entry is not there, is not said to have no build")
	}
	answer := func(status int) {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		cs.status = status
	}
	answer(http.StatusServiceUnavailable)
	if !noBuild() {
		t.Error("a look whose reads failed took away that pr-21 has no build")
	}
	answer(0)
	cs.publish(t, main, [3]string{"pr-21", "0.3.0-pr21.5", "twenty-one"})
	if noBuild() {
		t.Error("pr-21 is said to have no build once its build was read")
	}
}

// Main is listed though its entry is not there, so following it never
// reads as gone.
func TestMainWithNoBuildIsStillListed(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	c, _ := newTestUpdating(t, cs, false)
	c.after = never
	_ = c.Follow("main")
	s := waitDone(t, c, "looked", func(s UpdateState) bool { return s.Phase == "current" })
	if s.Follows != "main" || s.Gone != "" || len(s.Channels) == 0 || !s.Channels[0].NoBuild {
		t.Errorf("%+v", s)
	}
}

// GitHub's API answers 503 now and then. A look whose ask of the open
// pull requests fails lists those it named last, from updates.json after
// a restart too, says on the page that GitHub did not answer, and the
// next look that gets an answer lists the pull requests as they are. On
// 20 December 2026 GitHub answered 503 for a minute, and Tim saw main
// alone through a Check, a pick and a relaunch.
func TestAFailedAskListsThePullRequestsNamedLast(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	head := "abc1234" + strings.Repeat("0", 33)
	cs.mu.Lock()
	// Newest first, as GitHub's answer is read.
	cs.open = append([]github.Pull{{Number: 21, Title: "No build yet", Head: head, Ours: true}}, cs.open...)
	cs.mu.Unlock()

	first, _ := testUpdatingAs(t, cs, "main", "", "0.3.0-main.4")
	first.after = never
	first.check()
	waitFor(t, first, "the first run listing every pull request", func(s UpdateState) bool {
		return channelIDs(s) == "main pr-21 pr-20" && !s.Unlisted
	})
	first.shutDown()

	// The app starts again while GitHub answers 503.
	cs.mu.Lock()
	cs.openErr = errors.New("GitHub answered 503 Service Unavailable to the open pull requests")
	cs.mu.Unlock()
	c, _ := testUpdatingAs(t, cs, "main", "", "0.3.0-main.4")
	c.after = never
	c.check()
	s := waitFor(t, c, "the pull requests named last", func(s UpdateState) bool {
		return s.Unlisted && s.Phase == "current"
	})
	if got := channelIDs(s); got != "main pr-21 pr-20" {
		t.Errorf("listed %s while GitHub failed, want main, pr-21 and pr-20 as it named them last", got)
	}
	if s.Channels[1].Name != "No build yet" {
		t.Errorf("pr-21 is named %q, not by the title GitHub gave it", s.Channels[1].Name)
	}

	// GitHub answers again, and a pull request has closed meanwhile.
	cs.mu.Lock()
	cs.openErr = nil
	cs.open = cs.open[1:]
	cs.mu.Unlock()
	c.check()
	waitFor(t, c, "the pull requests as they are", func(s UpdateState) bool {
		return !s.Unlisted && channelIDs(s) == "main pr-20"
	})
	cs.mu.Lock()
	kept := slices.Clone(cs.kept)
	cs.mu.Unlock()
	if len(kept) != 1 || kept[0].Number != 20 {
		t.Errorf("kept %+v, want pr-20 alone", kept)
	}
}

// A start that has never heard from GitHub lists main and the channel
// followed, and says GitHub did not answer, rather than look like there
// is nothing else.
func TestAFailedFirstAskSaysSo(t *testing.T) {
	cs := newChannelServer(t)
	cs.publish(t, [3]string{"main", "0.3.0-main.4", "main"}, [3]string{"pr-20", "0.3.0-pr20.9", "twenty"})
	cs.mu.Lock()
	cs.openErr = errors.New("GitHub answered 503 Service Unavailable to the open pull requests")
	cs.mu.Unlock()
	c, _ := testUpdatingAs(t, cs, "main", "", "0.3.0-main.4")
	c.after = never
	c.check()
	s := waitFor(t, c, "looked", func(s UpdateState) bool { return s.Unlisted && s.Phase == "current" })
	if got := channelIDs(s); got != "main" {
		t.Errorf("listed %s, want main alone", got)
	}
}
