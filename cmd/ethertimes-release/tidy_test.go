package main

import (
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/updates"
)

// entryOf is a channel's entry for the build zip, as the release holds
// it.
func entryOf(t *testing.T, channel, zip string) []byte {
	t.Helper()
	return mustMarshal(t, updates.Build{Channel: channel, Name: channel, Version: "0.3.0-main.aaaaaaa", Commit: "aaaaaaaaaaaa",
		URL: updates.EntriesURL + zip, Size: 1, SHA256: strings.Repeat("a", 64), Signature: base64.StdEncoding.EncodeToString(make([]byte, 64))})
}

// Once a build is up, tidy takes away the entry of a pull request that
// is not open any more and every file of a build no entry points at, an
// hour after it was uploaded, the way publish.yml runs it after its
// publish jobs. What an entry points at stays, its zip, packed zip and
// parts, and so do the parts of a build just left, which the next build
// is patched against. It writes no channel list, and leaves the last one
// written where it is, for the builds made before the app read entries.
func TestTidyTakesAwayWhatNoEntryReaches(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{{number: 7, title: "T", head: "7", branch: "b"}}}
	old := now.Add(-2 * time.Hour)
	gh.put("channel-main.json", entryOf(t, "main", "app-main-1.zip"), old)
	gh.put("channel-pr-7.json", entryOf(t, "pr-7", "app-pr-7-1.zip"), old)
	gh.put("channel-pr-9.json", entryOf(t, "pr-9", "app-pr-9-1.zip"), old)
	for _, build := range []string{"app-main-1", "app-pr-7-1", "app-pr-9-1"} {
		gh.put(build+".zip", []byte("zip"), old)
		gh.put(build+".zip.zst", []byte("zst"), old)
		gh.put(build+".parts.json", []byte("{}"), old)
	}
	// pr-7's build before, and its next build, uploaded beside this.
	gh.put("app-pr-7-0.zip", []byte("zip"), old)
	gh.put("app-pr-7-2.zip", []byte("zip"), now.Add(-10*time.Minute))
	// What an upload that failed left, and one on its way beside this.
	gh.put("next-channel-pr-9.json", []byte("{}"), old)
	gh.put("next-channel-main.json", []byte("{}"), now.Add(-10*time.Minute))
	empty := func(id int64, name string, at time.Time) asset { return asset{id: id, name: name, created: at} }
	gh.left = []asset{empty(901, "app-main-2.zip", old), empty(902, "channel-pr-8.json", old), empty(903, "piece-x.zst", now.Add(-10*time.Minute))}
	gh.put("channels.json", []byte("{}"), old)
	gh.put("channels-a.json", []byte("{}"), old)

	if err := tidyRelease(gh, now, io.Discard); err != nil {
		t.Fatal(err)
	}

	for _, gone := range []string{"channel-pr-9.json", "app-pr-9-1.zip", "app-pr-9-1.zip.zst", "app-pr-7-0.zip", "next-channel-pr-9.json"} {
		if _, ok := gh.release[gone]; ok {
			t.Errorf("%s, which no entry reaches, two hours old, is still there", gone)
		}
	}
	for _, kept := range []string{
		"channel-main.json", "app-main-1.zip", "app-main-1.zip.zst", "app-main-1.parts.json",
		"channel-pr-7.json", "app-pr-7-1.zip", "app-pr-7-1.zip.zst", "app-pr-7-1.parts.json",
		"app-pr-9-1.parts.json", "app-pr-7-2.zip", "next-channel-main.json", "channels.json", "channels-a.json",
	} {
		if _, ok := gh.release[kept]; !ok {
			t.Errorf("%s was taken away", kept)
		}
	}
	for _, name := range []string{"app-main-2.zip", "channel-pr-8.json"} {
		if !slices.Contains(gh.did, "remove "+name) {
			t.Errorf("the empty %s, two hours old, was left: %q", name, gh.did)
		}
	}
	if slices.Contains(gh.did, "remove piece-x.zst") {
		t.Error("the empty piece-x.zst, which may still be on its way up, was taken away")
	}
	for _, did := range gh.did {
		if strings.HasPrefix(did, "upload ") {
			t.Errorf("tidy uploaded something: %s", did)
		}
	}
}

// When the open pull requests cannot be read, every entry stays: a
// failure to read them would otherwise take every pull request away.
func TestTidyKeepsEveryEntryWhenThePullRequestsCannotBeRead(t *testing.T) {
	t.Parallel()
	gh := &pullsDown{fakeGitHub: &fakeGitHub{}}
	gh.put("channel-pr-7.json", entryOf(t, "pr-7", "app-pr-7-1.zip"), now)
	if err := tidyRelease(gh, now, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, ok := gh.release["channel-pr-7.json"]; !ok {
		t.Error("pr-7's entry was taken away because the open pull requests could not be read")
	}
}

// An entry that cannot be downloaded leaves tidy not knowing what it
// keeps, so tidy takes nothing away. The plan of a build leaves only
// that one out: publish deletes an entry before the next takes its name,
// so in a burst one can be missing for a moment, and the build is still
// patched against every other.
func TestAnEntryMissingForAMoment(t *testing.T) {
	t.Parallel()
	gh := &downloadFails{fakeGitHub: &fakeGitHub{open: []pull{{number: 7}}}, name: "channel-pr-7.json"}
	old := now.Add(-2 * time.Hour)
	gh.put("channel-main.json", entryOf(t, "main", "app-main-1.zip"), old)
	gh.put("channel-pr-7.json", entryOf(t, "pr-7", "app-pr-7-1.zip"), old)
	gh.put("app-main-1.parts.json", []byte("{}"), old)
	gh.put("app-pr-7-1.zip", []byte("zip"), old)
	gh.put("app-pr-7-1.parts.json", []byte("{}"), old)
	if err := tidyRelease(gh, now, io.Discard); err == nil {
		t.Error("tidy went on without pr-7's entry")
	}
	if _, ok := gh.release["app-pr-7-1.zip"]; !ok {
		t.Error("pr-7's zip was taken away while its entry could not be read")
	}
	// Three newer builds that have no entry any more, so main's build is
	// a base only by its entry.
	for i, n := range []string{"4", "5", "6"} {
		gh.put("app-pr-"+n+"-1.parts.json", []byte("{}"), now.Add(-time.Duration(i+1)*time.Minute))
	}
	var p plan
	basesFor(gh, "main")(&p)
	if got := outputs(p); !strings.HasPrefix(got["bases"], "app-main-1.parts.json,") || got["room"] == "0" {
		t.Errorf("with pr-7's entry missing, the plan says bases %q and room %q, want main's build first and patches", got["bases"], got["room"])
	}
}

type downloadFails struct {
	*fakeGitHub
	name string
}

func (d downloadFails) download(a asset) ([]byte, error) {
	if a.name == d.name {
		return nil, errNotFound
	}
	return d.fakeGitHub.download(a)
}

type pullsDown struct{ *fakeGitHub }

func (pullsDown) pulls() ([]pull, error) { return nil, errDown }

// A signed build goes up before its entry, so no app is offered a build
// it cannot download yet, and a pull request's commit is marked the
// moment its entry is up.
//
// On the real disk: the release tool reads the zip and the entry from files.
func TestAPublishedBuildIsMarkedOnceItsEntryIsUp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	zip, entry := filepath.Join(dir, "app.zip"), filepath.Join(dir, "entry.json")
	for _, f := range []string{zip, entry} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gh := &fakeGitHub{}
	if err := publish(gh, zip, "app-pr-7-v.zip", "", entry, "pr-7", "c7", false); err != nil {
		t.Fatal(err)
	}
	if err := publish(gh, zip, "app-main-v.zip", "", entry, "main", "cm", false); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"upload app-pr-7-v.zip", "upload channel-pr-7.json", "mark c7 success: On the Updates page as pr-7 ",
		// main's commits carry no mark: main is followed, not tested.
		"upload app-main-v.zip", "upload channel-main.json",
	}
	if !slices.Equal(gh.did, want) {
		t.Errorf("did\n  %s\nwant\n  %s", strings.Join(gh.did, "\n  "), strings.Join(want, "\n  "))
	}
}

// A build that is not published says why on its commit, whatever failed.
func TestABuildNotPublishedSaysWhy(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{}
	refusal := "the build could read input meant for other apps ...:\n  The Ether Times.app/Contents/MacOS/ethertimes-app: imports _CGWindowListCreateImage\n  other\n"
	for _, c := range []struct{ refusal, want string }{
		{refusal, "Not signed: The Ether Times.app/Contents/MacOS/ethertimes-app: imports _CGWindowListCreateImage"},
		{"ETHERTIMES_UPDATE_KEY is not set\n", "Not signed: ETHERTIMES_UPDATE_KEY is not set"},
		{"", "Not published: a step of its publishing failed, see the run"},
	} {
		gh.did = nil
		if err := notPublished(gh, "c", []byte(c.refusal), "https://run"); err != nil {
			t.Fatal(err)
		}
		if want := "mark c failure: " + c.want + " https://run"; len(gh.did) != 1 || gh.did[0] != want {
			t.Errorf("marked %q, want %q", gh.did, want)
		}
	}
}
