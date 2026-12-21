package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/updates"
)

// packer packs the builds of every test: an encoder at zstd's best level
// takes tens of megabytes to set up.
var packer = updates.NewPacker()

// packed packs an app the way publish.yml does and returns the folder.
// The zip the build left is beside it, see built.
//
// On the real disk: the workflow hands the release tool the build as a file, and it leaves files for the steps after it.
func packed(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "build.zip")
	if err := os.WriteFile(in, zipped(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "packed")
	if err := pack(in, out, packer, bases{}, io.Discard); err != nil {
		t.Fatal(err)
	}
	return out
}

// built is the zip the build left, which pack read to write packed.
func built(packed string) string { return filepath.Join(filepath.Dir(packed), "build.zip") }

// partsIn reads what pack wrote of a folder's parts.
//
// On the real disk: pack leaves the parts as a file.
func partsIn(t *testing.T, dir string) updates.Parts {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, partsFile))
	if err != nil {
		t.Fatal(err)
	}
	var p updates.Parts
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func pieceOf(t *testing.T, p updates.Parts, name string) string {
	t.Helper()
	for _, part := range p.Parts {
		if part.Name == name {
			return updates.PieceName(part.SHA256)
		}
	}
	t.Fatalf("no part of %s", name)
	return ""
}

const (
	appFile    = "The Ether Times.app/Contents/MacOS/ethertimes-app"
	ffmpegFile = "The Ether Times.app/Contents/MacOS/ffmpeg"
)

// The first build publishes every piece, the next one only the piece of
// the file that changed, and each goes up before the zip, the packed zip,
// the parts and the entry that name it.
//
// On the real disk: the release tool reads the packed build from files.
func TestAPublishUploadsOnlyThePiecesTheReleaseLacks(t *testing.T) {
	t.Parallel()
	ffmpeg := []byte(strings.Repeat("libavcodec ", 1000))
	first := packed(t, map[string][]byte{appFile: []byte("build 1"), ffmpegFile: ffmpeg})
	second := packed(t, map[string][]byte{appFile: []byte("build 2"), ffmpegFile: ffmpeg})
	entry := filepath.Join(t.TempDir(), "entry.json")
	if err := os.WriteFile(entry, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	gh := &fakeGitHub{}

	if err := publish(gh, built(first), "app-main-1.zip", first, entry, "main", "c1", false); err != nil {
		t.Fatal(err)
	}
	p1 := partsIn(t, first)
	pieces := []string{pieceOf(t, p1, appFile), pieceOf(t, p1, ffmpegFile)}
	slices.Sort(pieces)
	var up []string
	for _, d := range gh.did {
		up = append(up, strings.TrimPrefix(d, "upload "))
	}
	slices.Sort(up[:2])
	want := append(pieces, "app-main-1.zip", "app-main-1.zip.zst", "app-main-1.parts.json", "channel-main.json")
	if !slices.Equal(up, want) {
		t.Errorf("the first build uploaded\n  %s\nwant\n  %s", strings.Join(up, "\n  "), strings.Join(want, "\n  "))
	}

	gh.did = nil
	if err := publish(gh, built(second), "app-main-2.zip", second, entry, "main", "c2", false); err != nil {
		t.Fatal(err)
	}
	p2 := partsIn(t, second)
	want = []string{"upload " + pieceOf(t, p2, appFile), "upload app-main-2.zip", "upload app-main-2.zip.zst", "upload app-main-2.parts.json", "upload channel-main.json"}
	if !slices.Equal(gh.did, want) {
		t.Errorf("the second build uploaded\n  %s\nwant\n  %s", strings.Join(gh.did, "\n  "), strings.Join(want, "\n  "))
	}
	if string(gh.data["app-main-2.parts.json"]) == "" {
		t.Error("the parts went up empty")
	}
}

// A piece and a patch the release holds, packed by an older zstd package,
// are other sizes than this build's own packing of the same files. The
// parts that go up name the sizes in the release, or the app would refuse
// the pieces and download the whole build. A patch the piece in the release
// is no larger than is left out.
//
// On the real disk: the release tool reads the packed build from files.
func TestPublishedPartsNameTheSizesTheReleaseHolds(t *testing.T) {
	t.Parallel()
	app, ffmpeg := []byte(strings.Repeat("the app ", 1000)), []byte(strings.Repeat("libavcodec ", 1000))
	dir := packed(t, map[string][]byte{appFile: app, ffmpegFile: ffmpeg})
	p := partsIn(t, dir)
	at := func(p updates.Parts, name string) *updates.Part {
		i := slices.IndexFunc(p.Parts, func(part updates.Part) bool { return part.Name == name })
		if i < 0 {
			t.Fatalf("no part of %s", name)
		}
		return &p.Parts[i]
	}
	kept, dropped := strings.Repeat("a", 64), strings.Repeat("b", 64)
	at(p, appFile).Patches = []updates.Patch{{From: kept, Size: 33}, {From: dropped, Size: 34}}
	if err := writeJSON(filepath.Join(dir, partsFile), p); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(t.TempDir(), "entry.json")
	if err := os.WriteFile(entry, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	gh := &fakeGitHub{}
	appSum := at(p, appFile).SHA256
	gh.put(updates.PieceName(appSum), make([]byte, 500), now)
	gh.put(updates.PatchName(kept, appSum), make([]byte, 40), now)
	gh.put(updates.PatchName(dropped, appSum), make([]byte, 500), now)

	if err := publish(gh, built(dir), "app-main-1.zip", dir, entry, "main", "c1", false); err != nil {
		t.Fatal(err)
	}
	var up updates.Parts
	if err := json.Unmarshal(gh.data["app-main-1.parts.json"], &up); err != nil {
		t.Fatal(err)
	}
	if got := at(up, appFile); got.Packed != 500 || !slices.Equal(got.Patches, []updates.Patch{{From: kept, Size: 40}}) {
		t.Errorf("the app's piece is %d bytes with patches %v, want 500 and the one patch of 40", got.Packed, got.Patches)
	}
	if got, own := at(up, ffmpegFile).Packed, at(p, ffmpegFile).Packed; got != own || int64(len(gh.data[pieceOf(t, up, ffmpegFile)])) != own {
		t.Errorf("a piece the release lacked is said to be %d bytes, want the %d it went up with", got, own)
	}
}

// What no entry reaches goes after an hour: the zip and packed zip of a
// build no entry points at, the parts of one that is no base any more,
// every piece no kept parts name and every patch no entry's build names.
// The newest builds that have no entry any more are bases, so their parts
// and pieces stay for the next build to be patched against. A piece
// still named, or uploaded within the hour, stays.
//
// On the real disk: the release tool reads the packed build from files.
func TestPiecesNoBuildNamesGo(t *testing.T) {
	t.Parallel()
	ffmpeg := []byte(strings.Repeat("libavcodec ", 1000))
	listed := packed(t, map[string][]byte{appFile: []byte("listed"), ffmpegFile: ffmpeg})
	left := packed(t, map[string][]byte{appFile: []byte("left"), ffmpegFile: ffmpeg})
	p, g := partsIn(t, listed), partsIn(t, left)
	app := slices.IndexFunc(p.Parts, func(part updates.Part) bool { return part.Name == appFile })
	from := g.Parts[slices.IndexFunc(g.Parts, func(part updates.Part) bool { return part.Name == appFile })].SHA256
	p.Parts[app].Patches = []updates.Patch{{From: from, Size: 5}}
	partsData, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	leftData, _ := os.ReadFile(filepath.Join(left, partsFile))
	gh := &fakeGitHub{}
	old := now.Add(-2 * time.Hour)
	gh.put("app-main-1.zip", []byte("zip"), old)
	gh.put("app-main-1.parts.json", partsData, old)
	gh.put("app-main-1.zip.zst", []byte("zst"), old)
	gh.put("app-pr-9-1.zip", []byte("zip"), old)
	gh.put("app-pr-9-1.zip.zst", []byte("zst"), old)
	gh.put("app-pr-9-1.parts.json", leftData, old)
	// Three more that have no entry any more, the oldest of them one too many.
	for i, n := range []string{"8", "7", "6"} {
		gh.put("app-pr-"+n+"-1.parts.json", []byte("{}"), old.Add(-time.Duration(i+1)*time.Hour))
	}
	gh.put(pieceOf(t, p, appFile), []byte("piece"), old)
	gh.put(pieceOf(t, p, ffmpegFile), []byte("piece"), old)
	gh.put(pieceOf(t, g, appFile), []byte("piece"), old)
	named := updates.PatchName(from, p.Parts[app].SHA256)
	gh.put(named, []byte("patch"), old)
	unnamed := updates.PatchName(strings.Repeat("e", 64), p.Parts[app].SHA256)
	gh.put(unnamed, []byte("patch"), old)
	stray := updates.PieceName(strings.Repeat("d", 64))
	gh.put(stray, []byte("piece"), old)
	fresh := updates.PieceName(strings.Repeat("f", 64))
	gh.put(fresh, []byte("piece"), now.Add(-10*time.Minute))
	builds := []updates.Build{{Channel: "main", URL: "https://example.com/dev/app-main-1.zip"}}

	if err := removeUnreachable(gh, builds, now, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"app-pr-9-1.zip", "app-pr-9-1.zip.zst", "app-pr-6-1.parts.json", stray, unnamed} {
		if _, ok := gh.release[name]; ok {
			t.Errorf("%s, which no entry or base reaches, is still there", name)
		}
	}
	for _, name := range []string{"app-main-1.zip", "app-main-1.zip.zst", "app-main-1.parts.json", pieceOf(t, p, appFile), pieceOf(t, p, ffmpegFile),
		"app-pr-9-1.parts.json", "app-pr-8-1.parts.json", "app-pr-7-1.parts.json", pieceOf(t, g, appFile), named, fresh} {
		if _, ok := gh.release[name]; !ok {
			t.Errorf("%s was taken away", name)
		}
	}
}

// Parts that cannot be read keep every piece: nothing then says which a
// build still needs.
func TestUnreadablePartsKeepEveryPiece(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{}
	old := now.Add(-2 * time.Hour)
	gh.put("app-main-1.zip", []byte("zip"), old)
	gh.put("app-main-1.parts.json", []byte("{"), old)
	piece := updates.PieceName(strings.Repeat("a", 64))
	gh.put(piece, []byte("piece"), old)
	builds := []updates.Build{{Channel: "main", URL: "https://example.com/dev/app-main-1.zip"}}
	if err := removeUnreachable(gh, builds, now, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, ok := gh.release[piece]; !ok {
		t.Error("a piece went while the parts could not be read")
	}
}

// A packed build is signed twice: as the zip the build left, which an app
// from before parts downloads, and as the stored zip, which an app that
// knows parts puts together or unpacks. Both pass the app's own check.
//
// On the real disk: the release tool reads the packed build and writes the entry as files.
func TestABuildIsSignedAsTheZipAndAsTheStoredZip(t *testing.T) {
	private := release(t)
	public := private.Public().(ed25519.PublicKey)
	dir := packed(t, theApp("main"))
	out := filepath.Join(t.TempDir(), "entry.json")
	err := sign([]string{"-zip", built(dir), "-parts", filepath.Join(dir, partsFile),
		"-channel", "main", "-name", "main", "-version", "0.1.0-main.abc1234", "-commit", "abc1234def56",
		"-url", "https://example.com/dev/app-main-1.zip", "-out", out})
	if err != nil {
		t.Fatal(err)
	}
	b := readBuild(t, out)
	sumOf := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := sha256.Sum256(data)
		return hex.EncodeToString(s[:])
	}
	if b.SHA256 != sumOf(built(dir)) {
		t.Error("the entry's own checksum is not of the zip the build left, which the apps from before download")
	}
	whole, err := os.ReadFile(filepath.Join(dir, packedWhole))
	if err != nil {
		t.Fatal(err)
	}
	if b.Stored == nil || b.Stored.SHA256 != sumOf(filepath.Join(dir, storedZip)) || b.Stored.PackedSize != int64(len(whole)) {
		t.Fatalf("the entry says the stored zip is %+v", b.Stored)
	}
	if err := b.Check(); err != nil {
		t.Errorf("the app refuses the entry: %v", err)
	}
	st, _ := b.AsStored()
	if err := errors.Join(updates.Verify(public, st), updates.VerifyClaim(public, st)); err != nil {
		t.Errorf("the stored zip is not signed as the build: %v", err)
	}

	// Parts of another build are no parts of this one.
	other := packed(t, theApp("pr-7"))
	err = signBuild(built(dir), "main", "main", "0.1.0-main.abc1234", "abc1234def56",
		"https://example.com/dev/app-main-1.zip", filepath.Join(other, partsFile), out, time.Time{})
	if err == nil {
		t.Error("a build was signed with the parts of another")
	}

	// A packed zip of another build is no packed zip of this one.
	theirs, err := os.ReadFile(filepath.Join(other, packedWhole))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, packedWhole), theirs, 0o644); err != nil {
		t.Fatal(err)
	}
	err = signBuild(built(dir), "main", "main", "0.1.0-main.abc1234", "abc1234def56",
		"https://example.com/dev/app-main-1.zip", filepath.Join(dir, partsFile), out, time.Time{})
	if err == nil {
		t.Error("a build was signed with the packed zip of another")
	}
}

// A build signed with the time its run was made carries that time as its
// order, signed over the stored zip the app installs, so the app can
// refuse a build of its channel made before one it took. A time that is
// not one is refused before anything is written.
//
// On the real disk: the release tool reads the packed build and writes the entry as files.
func TestABuildIsSignedWithWhenItWasMade(t *testing.T) {
	private := release(t)
	public := private.Public().(ed25519.PublicKey)
	dir := packed(t, theApp("main"))
	out := filepath.Join(t.TempDir(), "entry.json")
	args := func(made string) []string {
		return []string{"-zip", built(dir), "-parts", filepath.Join(dir, partsFile),
			"-channel", "main", "-name", "main", "-version", "0.1.0-main.abc1234", "-commit", "abc1234def56",
			"-url", "https://example.com/dev/app-main-1.zip", "-made", made, "-out", out}
	}
	if err := sign(args("2026-11-28T13:04:05Z")); err != nil {
		t.Fatal(err)
	}
	b := readBuild(t, out)
	if want := time.Date(2026, 11, 28, 13, 4, 5, 0, time.UTC); !b.Made.Equal(want) {
		t.Errorf("the entry says it was made %v, not %v", b.Made, want)
	}
	if err := updates.VerifyOrder(public, b); err != nil {
		t.Errorf("the app refuses the order: %v", err)
	}
	if err := sign(args("yesterday")); err == nil {
		t.Error("a build was signed with a made time that is no time")
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
