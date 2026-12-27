package updates

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func testKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// An app in a zip, the way the workflow packs one.
func appZip(t *testing.T, says string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	// With Unix modes, the way ditto writes them. A folder with no mode
	// of its own unpacks as one nobody but root can enter.
	for _, dir := range []string{"The Ether Times.app/", "The Ether Times.app/Contents/", "The Ether Times.app/Contents/MacOS/"} {
		h := &zip.FileHeader{Name: dir}
		h.SetMode(os.ModeDir | 0o755)
		if _, err := w.CreateHeader(h); err != nil {
			t.Fatal(err)
		}
	}
	h := &zip.FileHeader{Name: "The Ether Times.app/Contents/MacOS/ethertimes-app", Method: zip.Deflate}
	h.SetMode(0o755)
	f, err := w.CreateHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write([]byte(says))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func build(t *testing.T, key ed25519.PrivateKey, channel, version, url string, data []byte) Build {
	t.Helper()
	digest, size, err := Digest(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	b := Build{
		Channel: channel, Name: channel, Version: version, Commit: "abc1234",
		URL: url, Size: size, SHA256: hex.EncodeToString(digest),
		Signature: Sign(key, digest), Published: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC),
	}
	b.Claim = SignClaim(key, b)
	return b
}

// listJSON is the builds a test release holds, each served as its
// channel's entry, see entryIn.
func listJSON(t *testing.T, builds ...Build) []byte {
	t.Helper()
	data, err := json.Marshal(List{Channels: builds})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// channelsIn names every channel of the builds listJSON wrote that list
// gives now, as every channel there is, the way the app names main and
// the open pull requests.
func channelsIn(list func() []byte) func() ([]string, bool) {
	return func() ([]string, bool) {
		var l List
		_ = json.Unmarshal(list(), &l)
		var names []string
		for _, b := range l.Channels {
			names = append(names, b.Channel)
		}
		return names, true
	}
}

// entryIn is the entry at path, /dev/channel-<channel>.json, of the
// builds listJSON wrote, and false when it holds none of that channel.
func entryIn(list []byte, path string) ([]byte, bool) {
	channel, ok := strings.CutPrefix(path, "/dev/channel-")
	if !ok {
		return nil, false
	}
	channel, ok = strings.CutSuffix(channel, ".json")
	var l List
	if !ok || json.Unmarshal(list, &l) != nil {
		return nil, false
	}
	b, ok := l.Find(channel)
	if !ok {
		return nil, false
	}
	data, err := json.Marshal(b)
	return data, err == nil
}

// A pull request that was merged goes from the list, and a build that
// followed it follows nothing until another channel is picked. It never
// falls back to main by itself.
func TestFollowNeverFallsBackToMain(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	zipped := appZip(t, "x")
	list := List{Channels: []Build{
		build(t, key, "main", "1", "https://example.com/main.zip", zipped),
		build(t, key, "pr-20", "2", "https://example.com/pr-20.zip", zipped),
	}}
	for _, c := range []struct{ picked, own, want string }{
		{"pr-20", "", "pr-20"},
		{"pr-18", "", ""},
		{"pr-18", "main", ""},
		{"", "pr-20", "pr-20"},
		{"", "pr-18", ""},
		{"", "", ""},
		{"main", "pr-20", "main"},
	} {
		b, ok := list.Follow(c.picked, c.own)
		if ok != (c.want != "") || b.Channel != c.want {
			t.Errorf("picked %q, own %q: followed %q, want %q", c.picked, c.own, b.Channel, c.want)
		}
	}
	if got := Followed("", "pr-18"); got != "pr-18" {
		t.Errorf("followed %q", got)
	}
}

func TestSignAndVerify(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	b := build(t, key, "main", "1", "https://example.com/main.zip", appZip(t, "x"))
	if err := Verify(key.Public().(ed25519.PublicKey), b); err != nil {
		t.Error(err)
	}
	other := testKey(t)
	if err := Verify(other.Public().(ed25519.PublicKey), b); err == nil {
		t.Error("a build verified against somebody else's key")
	}
}

func TestKeysRoundTrip(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	seed := key.Seed()
	priv, err := PrivateKey(" " + b64(seed) + "\n")
	if err != nil || !priv.Equal(key) {
		t.Fatalf("private key: %v", err)
	}
	pub, err := PublicKey(b64(key.Public().(ed25519.PublicKey)) + "\n")
	if err != nil || !pub.Equal(key.Public()) {
		t.Fatalf("public key: %v", err)
	}
	if pub, err := PublicKey("\n"); pub != nil || err != nil {
		t.Error("an empty file is a key")
	}
	if _, err := PublicKey("not a key"); err == nil {
		t.Error("text that is not a key was read as one")
	}
}

// An updater with nothing to show it to.
type quietHost struct {
	mu     sync.Mutex
	events []string
}

func (h *quietHost) Emit(name string, _ ...any) bool {
	h.mu.Lock()
	h.events = append(h.events, name)
	h.mu.Unlock()
	return false
}
func (h *quietHost) OnEvent(string, func(any)) func()                      { return func() {} }
func (h *quietHost) OpenWindow(updater.WindowOptions) updater.WindowHandle { return nil }
func (h *quietHost) Quit()                                                 {}

type served struct {
	list  []byte
	zip   []byte
	extra int
	// half, when there is one, holds the build back half way until it is
	// closed, so a test can look at a download while it is on its way.
	half chan struct{}
	// zips counts the times the build was asked for.
	zips atomic.Int32
}

func serve(t *testing.T, s *served) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/dev/app.zip":
			s.zips.Add(1)
			rest := s.zip
			if s.half != nil {
				_, _ = w.Write(rest[:len(rest)/2])
				w.(http.Flusher).Flush()
				<-s.half
				rest = rest[len(rest)/2:]
			}
			_, _ = w.Write(rest)
			if s.extra > 0 {
				_, _ = w.Write(make([]byte, s.extra))
			}
		default:
			if entry, ok := entryIn(s.list, r.URL.Path); ok {
				_, _ = w.Write(entry)
				return
			}
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newUpdater(t *testing.T, src *Source, current string, key ed25519.PrivateKey) *updater.Updater {
	t.Helper()
	u := updater.New(&quietHost{})
	err := u.Init(updater.Config{
		CurrentVersion: current,
		Providers:      []updater.Provider{src},
		PublicKey:      key.Public().(ed25519.PublicKey),
		Window:         updater.WindowNone,
	})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// The whole way, as the app goes it: read the list, pick the channel,
// download, check the signature, unpack the app.
//
// On the real disk: an update is a program that is downloaded, kept and run.
func TestAnUpdateArrivesUnpacked(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	s := &served{zip: appZip(t, "pull request 20")}
	srv := serve(t, s)
	s.list = listJSON(t,
		build(t, key, "main", "0.3.0-main.4", srv.URL+"/dev/main.zip", appZip(t, "main")),
		build(t, key, "pr-20", "0.3.0-pr20.9", srv.URL+"/dev/app.zip", s.zip),
	)
	var seen List
	var progressed int64
	src := &Source{
		Entries: srv.URL + "/dev/", Client: srv.Client(), Own: "main",
		Channels: channelsIn(func() []byte { return s.list }),
		Picked:   func() string { return "pr-20" },
		Seen:     func(l List) { seen = l },
		Progress: func(w, _ int64) { progressed = w },
	}
	u := newUpdater(t, src, "0.3.0-main.4", key)
	rel, err := u.Check(context.Background())
	if err != nil || rel == nil {
		t.Fatalf("check: %v, %v", rel, err)
	}
	if rel.Version != "0.3.0-pr20.9" || len(seen.Channels) != 2 {
		t.Errorf("offered %s from a list of %d", rel.Version, len(seen.Channels))
	}
	if err := u.DownloadAndInstall(context.Background()); err != nil {
		t.Fatal(err)
	}
	if progressed != int64(len(s.zip)) {
		t.Errorf("progress stopped at %d of %d", progressed, len(s.zip))
	}
	staged := u.DownloadedPath()
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(staged)) })
	if filepath.Base(staged) != "The Ether Times.app" {
		t.Fatalf("staged %s", staged)
	}
	program := filepath.Join(staged, "Contents", "MacOS", "ethertimes-app")
	got, err := os.ReadFile(program)
	if err != nil || string(got) != "pull request 20" {
		t.Errorf("the app in it says %q, %v", got, err)
	}
	// A program that lost its mode on the way would not start.
	if info, err := os.Stat(program); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the program unpacked as %v, %v", info.Mode(), err)
	}
}

// The build running is the channel's build, so there is nothing to do.
func TestTheSameBuildIsNoUpdate(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	s := &served{zip: appZip(t, "main")}
	srv := serve(t, s)
	s.list = listJSON(t, build(t, key, "main", "0.3.0-main.4", srv.URL+"/dev/app.zip", s.zip))
	src := &Source{Entries: srv.URL + "/dev/", Client: srv.Client(), Own: "main"}
	rel, err := newUpdater(t, src, "0.3.0-main.4", key).Check(context.Background())
	if err != nil || rel != nil {
		t.Errorf("offered %v, %v", rel, err)
	}
}

// Sideways is allowed: a build that is older by its number is still
// installed when it is the channel's.
func TestAnOlderNumberIsStillOffered(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	s := &served{zip: appZip(t, "pr 5")}
	srv := serve(t, s)
	s.list = listJSON(t, build(t, key, "pr-5", "0.3.0-pr5.1", srv.URL+"/dev/app.zip", s.zip))
	src := &Source{Entries: srv.URL + "/dev/", Client: srv.Client(), Picked: func() string { return "pr-5" }}
	rel, err := newUpdater(t, src, "0.3.0-pr20.9", key).Check(context.Background())
	if err != nil || rel == nil || rel.Version != "0.3.0-pr5.1" {
		t.Errorf("offered %v, %v", rel, err)
	}
}

// A build signed with any other key is refused before it is unpacked.
func TestABuildSignedByAnybodyElseIsRefused(t *testing.T) {
	t.Parallel()
	ours, theirs := testKey(t), testKey(t)
	s := &served{zip: appZip(t, "not ours")}
	srv := serve(t, s)
	s.list = listJSON(t, build(t, theirs, "main", "9.9.9", srv.URL+"/dev/app.zip", s.zip))
	src := &Source{Entries: srv.URL + "/dev/", Client: srv.Client(), Own: "main"}
	u := newUpdater(t, src, "0.3.0-main.4", ours)
	if rel, err := u.Check(context.Background()); err != nil || rel == nil {
		t.Fatalf("check: %v, %v", rel, err)
	}
	if err := u.DownloadAndInstall(context.Background()); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Errorf("installed a build signed by somebody else: %v", err)
	}
	if u.DownloadedPath() != "" {
		t.Error("something was staged")
	}
}

// A zip swapped on the server after it was signed fails its checksum.
func TestASwappedZipIsRefused(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	s := &served{}
	srv := serve(t, s)
	signed := appZip(t, "signed")
	s.list = listJSON(t, build(t, key, "main", "9.9.9", srv.URL+"/dev/app.zip", signed))
	s.zip = appZip(t, "swapped")
	src := &Source{Entries: srv.URL + "/dev/", Client: srv.Client(), Own: "main"}
	u := newUpdater(t, src, "0.3.0-main.4", key)
	if _, err := u.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := u.DownloadAndInstall(context.Background()); err == nil {
		t.Error("a swapped zip was installed")
	}
}

// A server that sends more than the list promised is cut off.
func TestADownloadLargerThanPromisedStops(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	s := &served{zip: appZip(t, "x"), extra: 1 << 20}
	srv := serve(t, s)
	s.list = listJSON(t, build(t, key, "main", "9.9.9", srv.URL+"/dev/app.zip", s.zip))
	src := &Source{Entries: srv.URL + "/dev/", Client: srv.Client(), Own: "main"}
	u := newUpdater(t, src, "0.3.0-main.4", key)
	if _, err := u.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := u.DownloadAndInstall(context.Background()); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("got %v", err)
	}
}

// A channel followed with no entry yet, while its first build is still
// being made, offers nothing and is no error. One whose entry cannot be
// read is an error to show, not a crash.
func TestAFollowedChannelWithNoEntry(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	srv := serve(t, &served{})
	src := &Source{Entries: srv.URL + "/dev/", Client: srv.Client(), Own: "main"}
	if rel, err := newUpdater(t, src, "1", key).Check(context.Background()); err != nil || rel != nil {
		t.Errorf("a channel with no build yet offered %v, %v, want nothing and no error", rel, err)
	}
	broken := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	t.Cleanup(broken.Close)
	src = &Source{Entries: broken.URL + "/dev/", Client: broken.Client(), Own: "main"}
	if _, err := newUpdater(t, src, "1", key).Check(context.Background()); err == nil {
		t.Error("an entry GitHub would not give read as no error")
	}
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func TestCommitURLOnlyNamesACommit(t *testing.T) {
	t.Parallel()
	if got := CommitURL("a1b2c3d4e5f6"); got != "https://github.com/timmrkz/the-ether-times/commit/a1b2c3d4e5f6" {
		t.Errorf("got %q", got)
	}
	for _, c := range []string{"", "abc", "../../evil", "A1B2C3D", "a1b2c3d?x=1", "a1b2c3d/../x"} {
		if got := CommitURL(c); got != "" {
			t.Errorf("%q gave %q", c, got)
		}
	}
}

func TestChangesURLOnlyNamesTwoBuiltCommits(t *testing.T) {
	t.Parallel()
	main, pr := VersionOf("0.4.0", "main", "a1b2c3d4e5f6"), VersionOf("0.4.0", "pr-582", "d853301aa")
	if got := ChangesURL(main, pr); got != "https://github.com/timmrkz/the-ether-times/compare/a1b2c3d...d853301" {
		t.Errorf("got %q", got)
	}
	for _, v := range []string{"", pr, "0.4.0-local", "0.4.0-main.a1b2c3", "0.4.0-main.a1b2c3d/../x", "0.4.0-main.a1b2c3d?x=1", "x\n" + main, main + "\n"} {
		if got := ChangesURL(v, pr); got != "" {
			t.Errorf("from %q gave %q", v, got)
		}
		if got := ChangesURL(pr, v); got != "" {
			t.Errorf("to %q gave %q", v, got)
		}
	}
}

// The claim says which build an entry is: its channel, version, commit,
// size and checksum, all at once. Change any of them and it no longer
// holds, and an entry without one is not taken by an app that checks.
func TestAClaimSaysWhichBuild(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	public := key.Public().(ed25519.PublicKey)
	b := build(t, key, "pr-5", "0.3.0-pr5.1", "https://example.com/pr-5.zip", appZip(t, "x"))
	if err := VerifyClaim(public, b); err != nil {
		t.Fatalf("the claim made for it does not hold: %v", err)
	}
	for name, change := range map[string]func(*Build){
		"another channel": func(b *Build) { b.Channel = "main" },
		"another version": func(b *Build) { b.Version = "9.9.9" },
		"another commit":  func(b *Build) { b.Commit = "fedcba9" },
		"another size":    func(b *Build) { b.Size++ },
		"another zip":     func(b *Build) { b.SHA256 = strings.Repeat("0", 64) },
		"no claim":        func(b *Build) { b.Claim = "" },
	} {
		c := b
		change(&c)
		if err := VerifyClaim(public, c); err == nil {
			t.Errorf("%s: the claim still held", name)
		}
	}
	// What the claim leaves out is only shown, never installed by.
	c := b
	c.Name, c.URL, c.Published = "a new title", "https://example.com/elsewhere.zip", time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	if err := VerifyClaim(public, c); err != nil {
		t.Errorf("a new title or address broke the claim: %v", err)
	}
	if err := VerifyClaim(testKey(t).Public().(ed25519.PublicKey), b); err == nil {
		t.Error("a claim held against somebody else's key")
	}
}

// A build signed for one channel, offered as another: a pull request's
// build put in main's place, with a newer number. Its zip is ours, so the
// signature over the zip alone lets it through. The claim does not.
func TestABuildOfferedAsAnotherIsRefused(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	s := &served{zip: appZip(t, "pull request 5")}
	srv := serve(t, s)
	b := build(t, key, "pr-5", "0.3.0-pr5.1", srv.URL+"/dev/app.zip", s.zip)
	b.Channel, b.Name, b.Version = "main", "main", "0.3.0-main.99"
	s.list = listJSON(t, b)

	// An app from before claims takes it, which is the hole.
	before := &Source{Entries: srv.URL + "/dev/", Client: srv.Client(), Own: "main"}
	if rel, err := newUpdater(t, before, "0.3.0-main.4", key).Check(context.Background()); err != nil || rel == nil {
		t.Fatalf("without the claim checked it was not even offered, so this proves nothing: %v, %v", rel, err)
	}

	src := &Source{Entries: srv.URL + "/dev/", Client: srv.Client(), Own: "main",
		Key: key.Public().(ed25519.PublicKey)}
	u := newUpdater(t, src, "0.3.0-main.4", key)
	rel, err := u.Check(context.Background())
	if err == nil || rel != nil {
		t.Fatalf("a pull request's build was offered as main: %v, %v", rel, err)
	}
	if !strings.Contains(err.Error(), "not signed as what its entry says") {
		t.Errorf("refused for another reason: %v", err)
	}
	if s.zips.Load() != 0 {
		t.Error("the build was downloaded before it was refused")
	}
}

// How long a build usually takes is the median of the builds there are,
// with the time until the release has it, and none whose times cannot be
// those of one build counts: one published again an hour later, one from
// before the time its run began was written.
func TestHowLongABuildUsuallyTakes(t *testing.T) {
	t.Parallel()
	signed := time.Date(2026, 12, 27, 20, 52, 27, 0, time.UTC)
	took := func(minutes ...int) List {
		var l List
		for _, m := range minutes {
			l.Channels = append(l.Channels, Build{Made: signed.Add(-time.Duration(m) * time.Minute), Published: signed})
		}
		return l
	}
	for _, c := range []struct {
		name string
		list List
		want time.Duration
	}{
		{"none", List{}, 0},
		{"one", took(5), 330 * time.Second},
		{"the middle of three", took(12, 5, 6), 390 * time.Second},
		{"between the middle two of four", took(4, 5, 7, 20), 390 * time.Second},
		{"one published again an hour later", took(60, 5), 330 * time.Second},
		{"times the wrong way round", took(-5), 0},
		{"no time its run began", List{Channels: []Build{{Published: signed}}}, 0},
	} {
		if got := c.list.Usual(); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
