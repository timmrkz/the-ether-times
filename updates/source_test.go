package updates

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// release serves files by name, each answering with what is set for it
// now and 404 when nothing is, the way the release called dev does while
// the workflow replaces one of them. It counts the asks for each.
type release struct {
	mu    sync.Mutex
	files map[string][]byte
	asked map[string]int
}

func serveRelease(t *testing.T) (*release, *httptest.Server) {
	t.Helper()
	r := &release{files: map[string][]byte{}, asked: map[string]int{}}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		data, ok := r.files[req.URL.Path]
		r.asked[req.URL.Path]++
		r.mu.Unlock()
		if !ok {
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return r, srv
}

func (r *release) set(name string, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if data == nil {
		delete(r.files, name)
		return
	}
	r.files[name] = data
}

func (r *release) asks(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asked[name]
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// With the channels named by the app, each build is read from its own
// entry and the channel list is never asked. A channel with no entry yet
// is left out, one whose entry cannot be read is left out of this look,
// and the followed channel's has to be read, since what is installed is
// decided by it.
func TestTheBuildsAreReadFromTheirEntries(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	r, srv := serveRelease(t)
	for _, b := range []Build{
		build(t, key, "main", "0.3.0-main.1", "https://example.com/main.zip", appZip(t, "main")),
		build(t, key, "pr-20", "0.3.0-pr20.1", "https://example.com/20.zip", appZip(t, "20")),
	} {
		r.set("/channel-"+b.Channel+".json", mustJSON(t, b))
	}
	r.set("/channel-pr-22.json", []byte("{not json"))
	all := true
	var seen, noBuild []string
	src := &Source{
		Entries:  srv.URL + "/",
		Client:   srv.Client(),
		Key:      key.Public().(ed25519.PublicKey),
		Channels: func() ([]string, bool) { return []string{"main", "pr-20", "pr-21", "pr-22"}, all },
		Picked:   func() string { return "pr-20" },
		Seen: func(l List) {
			seen = nil
			for _, b := range l.Channels {
				seen = append(seen, b.Channel)
			}
			noBuild = l.NoBuild
		},
	}
	rel, err := src.Check(context.Background(), updater.CheckRequest{CurrentVersion: "0.3.0-pr19.1"})
	if err != nil {
		t.Fatal(err)
	}
	if rel == nil || rel.Version != "0.3.0-pr20.1" {
		t.Fatalf("offered %+v, not the followed channel's entry", rel)
	}
	if !slices.Equal(seen, []string{"main", "pr-20"}) {
		t.Errorf("listed %v, want main and pr-20: pr-21 has no build, pr-22's entry is no build", seen)
	}
	if !slices.Equal(noBuild, []string{"pr-21"}) {
		t.Errorf("no build is said of %v, want pr-21 alone: what pr-22 has is not known", noBuild)
	}

	// A followed channel with no build yet offers nothing.
	src.Picked = func() string { return "pr-21" }
	if rel, err := src.Check(context.Background(), updater.CheckRequest{CurrentVersion: "0.3.0-pr19.1"}); err != nil || rel != nil {
		t.Errorf("a channel with no build offered %+v, %v", rel, err)
	}
	// One whose entry cannot be read fails the look.
	src.Picked = func() string { return "pr-22" }
	if _, err := src.Check(context.Background(), updater.CheckRequest{CurrentVersion: "0.3.0-pr19.1"}); err == nil {
		t.Error("a followed channel whose entry is no build was taken as none")
	}
	// The followed channel is read though the app did not name it.
	src.Picked = func() string { return "pr-30" }
	src.Channels = func() ([]string, bool) { return []string{"main"}, all }
	_, _ = src.Check(context.Background(), updater.CheckRequest{CurrentVersion: "0.3.0-pr19.1"})
	if r.asks("/channel-pr-30.json") != 1 {
		t.Error("the followed channel's entry was not read")
	}
}

// The cache keeps only the builds of the channels there are, and only
// once every entry was read: a look that missed one does not know whether
// a kept build is still wanted.
//
// On the real disk: the cache is a folder among the user's caches, which
// the source reads and writes with os, see cache.go.
func TestTheCacheIsPrunedOnlyWhenEveryEntryWasRead(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	r, srv := serveRelease(t)
	main := build(t, key, "main", "0.3.0-main.1", "https://example.com/main.zip", appZip(t, "main"))
	r.set("/channel-main.json", mustJSON(t, main))
	r.set("/channel-pr-22.json", []byte("{not json"))
	cache := t.TempDir()
	gone := strings.Repeat("a", 64) + ".zip"
	if err := os.WriteFile(filepath.Join(cache, gone), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	chans := []string{"main", "pr-22"}
	src := &Source{
		Entries: srv.URL + "/", Client: srv.Client(), Cache: cache,
		Channels: func() ([]string, bool) { return chans, true },
	}
	if _, err := src.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cache, gone)); err != nil {
		t.Errorf("a look that could not read pr-22's entry pruned the cache: %v", err)
	}
	chans = []string{"main"}
	if _, err := src.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cache, gone)); !os.IsNotExist(err) {
		t.Errorf("the build of a channel that has gone was kept: %v", err)
	}
}

// The publish workflow deletes an entry before the new one takes its name,
// so a look in that moment finds none. The build the look before read stays,
// on the page and to install, and the cache is left as it is. One whose
// entry cannot be read stays the same way.
//
// On the real disk: the cache is a folder among the user's caches, which
// the source reads and writes with os, see cache.go.
func TestAnEntryBeingReplacedKeepsItsBuild(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	r, srv := serveRelease(t)
	pr := build(t, key, "pr-20", "0.3.0-pr20.1", "https://example.com/20.zip", appZip(t, "20"))
	main := build(t, key, "main", "0.3.0-main.1", "https://example.com/main.zip", appZip(t, "main"))
	r.set("/channel-pr-20.json", mustJSON(t, pr))
	r.set("/channel-main.json", mustJSON(t, main))
	cache := t.TempDir()
	kept := filepath.Join(cache, pr.SHA256+".zip")
	if err := os.WriteFile(kept, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := &Source{
		Entries: srv.URL + "/", Client: srv.Client(), Cache: cache,
		Key:      key.Public().(ed25519.PublicKey),
		Channels: func() ([]string, bool) { return []string{"main", "pr-20"}, true },
		Picked:   func() string { return "pr-20" },
	}
	if _, err := src.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.set("/channel-pr-20.json", nil)
	r.set("/channel-main.json", []byte("{not json"))
	if err := os.Remove(kept); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(cache, strings.Repeat("c", 64)+".zip")
	if err := os.WriteFile(gone, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	rel, err := src.Check(context.Background(), updater.CheckRequest{CurrentVersion: "0.3.0-pr19.1"})
	if err != nil || rel == nil || rel.Version != pr.Version {
		t.Fatalf("while its entry is replaced, offered %+v, %v, not the build read before", rel, err)
	}
	list, _ := src.Fetch(context.Background())
	if _, ok := list.Find("main"); !ok {
		t.Error("main, whose entry could not be read, left the list")
	}
	if _, err := os.Stat(gone); err != nil {
		t.Errorf("a look that kept a build pruned the cache: %v", err)
	}
}

// An entry is a build of its own channel, no larger than a list, or it is
// no build.
func TestAnEntryIsABuildOfItsChannel(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	b := build(t, key, "pr-20", "0.3.0-pr20.1", "https://example.com/20.zip", appZip(t, "20"))
	data := mustJSON(t, b)
	if _, err := ParseEntry(data, "pr-20"); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseEntry(data, "pr-21"); err == nil {
		t.Error("the entry of pr-20 was taken as pr-21's")
	}
	if _, err := ParseEntry(append(data, make([]byte, MaxRead)...), "pr-20"); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("an entry larger than MaxRead was read: %v", err)
	}
}

// FuzzParseEntry holds the one reader of what the update feed says to
// its promise: whatever it takes is a build of the channel asked for,
// whose stored zip has sizes it can have, and which Wails' updater can
// be handed.
func FuzzParseEntry(f *testing.F) {
	sig := b64(make([]byte, 64))
	f.Add([]byte(`{"channel":"main","name":"main","version":"0.3.0-main.1","commit":"abc1234","url":"https://example.com/a.zip","size":10,"sha256":"`+strings.Repeat("a", 64)+`","signature":"`+sig+`"}`), "main")
	f.Add([]byte(`{"channel":"pr-3"}`), "pr-3")
	f.Add([]byte(`{}`), "main")
	f.Add([]byte(`{"channel":"main","name":"main","version":"0.3.0-main.1","commit":"abc1234","url":"https://example.com/a.zip","stored":{"size":12,"sha256":"`+strings.Repeat("b", 64)+`","signature":"`+sig+`","claim":"`+sig+`","packedSize":4},"size":10,"sha256":"`+strings.Repeat("a", 64)+`","signature":"`+sig+`"}`), "main")
	f.Add([]byte(`{"channel":"main","name":"main","version":"0.3.0-main.1","commit":"abc1234","url":"https://example.com/a.zip","stored":{"size":12,"sha256":"`+strings.Repeat("b", 64)+`","signature":"!!","claim":"","packedSize":4},"size":10,"sha256":"`+strings.Repeat("a", 64)+`","signature":"`+sig+`"}`), "main")
	f.Add([]byte(`{"channel":"pr-3","name":"#3","version":"0.3.0-pr3.abc1234","commit":"abc1234","url":"https://example.com/a.zip","size":10,"sha256":"`+strings.Repeat("a", 64)+`","signature":"`+sig+`","made":"2026-12-19T12:00:00Z","order":"`+sig+`"}`), "pr-3")
	f.Fuzz(func(t *testing.T, data []byte, channel string) {
		b, err := ParseEntry(data, channel)
		if err != nil {
			return
		}
		if b.Channel != channel {
			t.Fatalf("took the entry of %q as %q's", b.Channel, channel)
		}
		if st := b.Stored; st != nil && (st.PackedSize <= 0 || st.PackedSize > packedBound(st.Size) || st.Size <= 0 || st.Size > MaxBuild) {
			t.Fatalf("kept a stored zip of %d bytes, %d packed", st.Size, st.PackedSize)
		}
		if _, err := Release(b); err != nil {
			t.Fatal(err)
		}
	})
}

// The zip a channel's entry names is handed over whole, and only when it
// is that zip and the entry is signed as that build: the release tool
// judges main's build with a pull request's check before publishing,
// and judging another zip would prove nothing.
func TestThePublishedZipIsTheOneItsEntryNames(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	r, srv := serveRelease(t)
	zip := appZip(t, "main")
	b := build(t, key, "main", "0.3.0-main.1", srv.URL+"/app-main.zip", zip)
	r.set("/channel-main.json", mustJSON(t, b))
	r.set("/app-main.zip", zip)
	src := &Source{Entries: srv.URL + "/", Client: srv.Client(), Key: key.Public().(ed25519.PublicKey)}

	var got strings.Builder
	if _, err := src.PublishedZip(context.Background(), "main", &got); err != nil {
		t.Fatal(err)
	}
	if got.String() != string(zip) {
		t.Error("the zip handed over is not the one published")
	}

	// The same size, one byte other, so only the SHA-256 tells them apart.
	tampered := slices.Clone(zip)
	tampered[len(tampered)/2] ^= 1
	r.set("/app-main.zip", tampered)
	if _, err := src.PublishedZip(context.Background(), "main", io.Discard); err == nil {
		t.Error("a zip that is not the one the entry names was taken")
	}

	other := testKey(t)
	r.set("/app-main.zip", zip)
	r.set("/channel-main.json", mustJSON(t, build(t, other, "main", "0.3.0-main.1", srv.URL+"/app-main.zip", zip)))
	if _, err := src.PublishedZip(context.Background(), "main", io.Discard); err == nil {
		t.Error("an entry signed with another key was taken")
	}

	if _, err := src.PublishedZip(context.Background(), "../main", io.Discard); err == nil {
		t.Error("a name that is no channel was read")
	}
}

// A fault while one entry is read leaves out that build alone. Each entry
// is read on a goroutine of its own, so it closed the whole app.
func TestAFaultInAnEntryLeavesOutItsBuildAlone(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	r, srv := serveRelease(t)
	main := build(t, key, "main", "0.3.0-main.1", "https://example.com/main.zip", appZip(t, "main"))
	r.set("/channel-main.json", mustJSON(t, main))
	entries := srv.Client().Transport
	src := &Source{
		Entries: srv.URL + "/",
		Client: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if strings.Contains(r.URL.Path, "pr-20") {
				panic("a parser met an answer it did not expect")
			}
			return entries.RoundTrip(r)
		})},
		Key:      key.Public().(ed25519.PublicKey),
		Channels: func() ([]string, bool) { return []string{"main", "pr-20"}, true },
		Picked:   func() string { return "main" },
	}
	list, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := list.Find("main"); !ok || len(list.Channels) != 1 {
		t.Errorf("the list holds %+v, want main alone", list.Channels)
	}
}
