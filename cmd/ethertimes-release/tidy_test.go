package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/updates"
)

// Once a build is up, tidy takes away the entry of a pull request that
// is not open any more and every file of a build no entry points at, an
// hour after it was uploaded, the way publish.yml runs it after its
// publish jobs. It writes no channel list, and leaves the last one
// written where it is, for the builds made before the app read entries.
//
// On the real disk: the release tool reads the zips and the entries it signs as files.
func TestTidyTakesAwayWhatNoEntryReaches(t *testing.T) {
	release(t)
	entry := func(channel, name string) []byte {
		data, err := os.ReadFile(signed(t, channel, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	gh := &fakeGitHub{open: []pull{{number: 7, title: "T", head: "7", branch: "b"}}}
	old := now.Add(-2 * time.Hour)
	gh.put("channel-main.json", entry("main", "main"), old)
	gh.put("channel-pr-7.json", entry("pr-7", "#7 T"), old)
	gh.put("channel-pr-9.json", entry("pr-9", "#9 Closed"), old)
	gh.put("main.zip", []byte("zip"), old)
	gh.put("pr-7.zip", []byte("zip"), old)
	gh.put("app-pr-9-old.zip", []byte("zip"), old)
	gh.put("app-pr-7-new.zip", []byte("zip"), now.Add(-10*time.Minute))
	gh.put("channels.json", []byte("{}"), old)
	gh.put("channels-a.json", []byte("{}"), old)

	if err := tidyRelease(gh, now, io.Discard); err != nil {
		t.Fatal(err)
	}

	if _, ok := gh.release["channel-pr-9.json"]; ok {
		t.Error("the entry of pr-9, which is not open, is still there")
	}
	// A zip no entry points at goes after an hour, not before.
	if _, ok := gh.release["app-pr-9-old.zip"]; ok {
		t.Error("a zip nobody can reach, two hours old, is still there")
	}
	for _, kept := range []string{"channel-main.json", "channel-pr-7.json", "app-pr-7-new.zip", "main.zip", "pr-7.zip", "channels.json", "channels-a.json"} {
		if _, ok := gh.release[kept]; !ok {
			t.Errorf("%s was taken away", kept)
		}
	}
	for _, did := range gh.did {
		if strings.HasPrefix(did, "upload ") {
			t.Errorf("tidy uploaded something: %s", did)
		}
	}
}

// When the open pull requests cannot be read, every entry stays: a
// failure to read them would otherwise take every pull request away.
//
// On the real disk: the release tool reads the zips and the entries it signs as files.
func TestTidyKeepsEveryEntryWhenThePullRequestsCannotBeRead(t *testing.T) {
	release(t)
	data, err := os.ReadFile(signed(t, "pr-7", "#7 T"))
	if err != nil {
		t.Fatal(err)
	}
	gh := &pullsDown{fakeGitHub: &fakeGitHub{}}
	gh.put("channel-pr-7.json", data, now)
	if err := tidyRelease(gh, now, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, ok := gh.release["channel-pr-7.json"]; !ok {
		t.Error("pr-7's entry was taken away because the open pull requests could not be read")
	}
}

// An entry that does not read as its channel's build keeps no file: no
// app is offered it, so its zip goes like any other no entry points at.
// One of the wrong channel, or that is no build at all, is left out.
func TestAnEntryThatDoesNotReadKeepsNothing(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{{number: 7}}}
	old := now.Add(-2 * time.Hour)
	gh.put("channel-main.json", []byte("{"), old)
	gh.put("channel-pr-7.json", mustMarshal(t, updates.Build{Channel: "pr-8", URL: updates.EntriesURL + "app-pr-7-1.zip"}), old)
	gh.put("app-main-1.zip", []byte("zip"), old)
	gh.put("app-pr-7-1.zip", []byte("zip"), old)
	var log strings.Builder
	if err := tidyRelease(gh, now, &log); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"app-main-1.zip", "app-pr-7-1.zip"} {
		if _, ok := gh.release[gone]; ok {
			t.Errorf("%s is still there, though no entry that reads points at it", gone)
		}
	}
	if !strings.Contains(log.String(), "left out channel-main.json") || !strings.Contains(log.String(), "left out channel-pr-7.json") {
		t.Errorf("the log does not say which entries were left out:\n%s", log.String())
	}
}

// Only a file named channel-<channel>.json, of a channel an app can
// follow, is an entry.
func TestTheChannelOfAnEntry(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"channel-main.json": "main",
		"channel-pr-7.json": "pr-7",
		"channels.json":     "",
		"channels-a.json":   "",
		"channel-pr-7.zip":  "",
		"channel-../x.json": "",
		"app-main-1.zip":    "",
		"channel-.json":     "",
	} {
		if got := entryChannel(name); got != want {
			t.Errorf("%s is the entry of %q, want %q", name, got, want)
		}
	}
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
