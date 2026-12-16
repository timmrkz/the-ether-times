package main

import (
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// Every run of publish.yml looks at every channel and publishes the
// newest finished build that is not up yet, whichever build's start or
// end ran it. So a run GitHub dropped or cancelled loses nothing the
// next run does not do: on 14 December a publish found no machine, and
// the build it was for stayed unpublished for five hours.
//
// On the real disk: the release tool reads the public key from its file in the repository.
func TestEveryRunPublishesTheBuildStillWaiting(t *testing.T) {
	release(t)
	m, p7, p8 := strings.Repeat("a", 40), strings.Repeat("7", 40), strings.Repeat("8", 40)
	made := time.Date(2026, 12, 16, 13, 40, 0, 0, time.UTC)
	gh := &fakeGitHub{
		main: m,
		open: []pull{{number: 8, title: "Eight", head: p8, branch: "c"}, {number: 7, title: "Seven", head: p7, branch: "b"}},
		done: map[string]buildRun{
			"main": {id: "10", commit: m, created: made},
			"b":    {id: "17", commit: p7, created: made},
			"c":    {id: "18", commit: p8, created: made},
		},
		zips:     map[string]int{"10": 1, "17": 1, "18": 1},
		compares: map[string]string{m + "..." + m: "identical", p7 + "..." + p7: "identical", p8 + "..." + p8: "identical"},
		files:    map[string]string{"engine/doc.go@" + m: doc, "engine/doc.go@" + p7: doc, "engine/doc.go@" + p8: doc},
	}
	// main's build is up, so pull request 7 is next, the lower number
	// first, and 8 still waits.
	gh.put("channel-main.json", []byte(`{"commit":"`+m[:12]+`"}`), now)
	got, err := publishNext(gh, false, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"run": "true", "channel": "pr-7", "name": "#7 Seven", "version": "0.3.0-pr7.7777777",
		"commit": p7[:12], "zip": "app-pr-7-0.3.0-pr7.7777777.zip", "bases": "", "room": "0",
		"from": "17", "sha": p7, "made": "2026-12-16T13:40:00Z", "more": "true"}; !equalMaps(outputs(got), want) {
		t.Errorf("planned %v, want %v", outputs(got), want)
	}
	// Once 7 is up, 8 is the last.
	gh.put("channel-pr-7.json", []byte(`{"commit":"`+p7[:12]+`"}`), now)
	got, err = publishNext(gh, false, io.Discard)
	if err != nil || outputs(got)["channel"] != "pr-8" || outputs(got)["more"] != "false" {
		t.Errorf("planned %v, %v, want pr-8 and no more", outputs(got), err)
	}
	// Once every one is up, nothing is published.
	gh.put("channel-pr-8.json", []byte(`{"commit":"`+p8[:12]+`"}`), now)
	got, err = publishNext(gh, false, io.Discard)
	if err != nil || outputs(got)["run"] != "false" || got.notice == "" {
		t.Errorf("with every build up, planned %v, %v, %q", outputs(got), err, got.notice)
	}
}

// A build whose publish failed, and said so on its commit, is left alone:
// a refusal fails the same way every time, and trying it on every run
// would cost each a minute and a red mark. Started by hand with retry, a
// run tries it again, after every other, and never counts it as one more
// to start a run for.
//
// On the real disk: the release tool reads the public key from its file in the repository.
func TestARefusedBuildIsTriedAgainOnlyWhenAsked(t *testing.T) {
	release(t)
	m, p7 := strings.Repeat("a", 40), strings.Repeat("7", 40)
	gh := &fakeGitHub{
		main:     m,
		open:     []pull{{number: 7, title: "Seven", head: p7, branch: "b"}},
		done:     map[string]buildRun{"main": {id: "10", commit: m}, "b": {id: "17", commit: p7}},
		zips:     map[string]int{"10": 1, "17": 1},
		readies:  map[string]string{m: "failure"},
		compares: map[string]string{m + "..." + m: "identical", p7 + "..." + p7: "identical"},
		files:    map[string]string{"engine/doc.go@" + m: doc, "engine/doc.go@" + p7: doc},
	}
	got, err := publishNext(gh, true, io.Discard)
	if err != nil || outputs(got)["channel"] != "pr-7" || outputs(got)["more"] != "false" {
		t.Errorf("with retry, planned %v, %v, want pr-7 first and no more to start a run for", outputs(got), err)
	}
	gh.put("channel-pr-7.json", []byte(`{"commit":"`+p7[:12]+`"}`), now)
	if got, err := publishNext(gh, false, io.Discard); err != nil || outputs(got)["run"] != "false" {
		t.Errorf("without retry, planned %v, %v, want main's refused build left alone", outputs(got), err)
	}
	if got, err := publishNext(gh, true, io.Discard); err != nil || outputs(got)["channel"] != "main" {
		t.Errorf("with retry, planned %v, %v, want main tried again", outputs(got), err)
	}
}

// Two open pull requests of one branch: the builds are the first's, and
// the second is no channel of its own, or the first's build would be
// published again on every run.
//
// On the real disk: the release tool reads the public key from its file in the repository.
func TestABranchIsTheChannelOfOnePullRequest(t *testing.T) {
	release(t)
	p := strings.Repeat("7", 40)
	gh := &fakeGitHub{
		open:     []pull{{number: 9, title: "Nine", head: p, branch: "b"}, {number: 5, title: "Five", head: p, branch: "b"}},
		done:     map[string]buildRun{"b": {id: "17", commit: p}},
		zips:     map[string]int{"17": 1},
		compares: map[string]string{p + "..." + p: "identical"},
		files:    map[string]string{"engine/doc.go@" + p: doc},
	}
	got, err := publishNext(gh, false, io.Discard)
	if err != nil || outputs(got)["channel"] != "pr-9" || outputs(got)["more"] != "false" {
		t.Errorf("planned %v, %v, want pr-9, the pull request pullOf finds, and nothing more", outputs(got), err)
	}
}

// A channel's finished build is not published when one of a newer commit
// is up already, or when its channel's history does not hold it. The one
// it does not hold is marked on its commit, so it waits behind the rest
// from then on, and the next channel's build is published in the same run.
//
// On the real disk: the release tool reads the public key from its file in the repository.
func TestOnlyANewerBuildOfTheChannelIsPublished(t *testing.T) {
	release(t)
	old, m, tag, p7 := strings.Repeat("0", 40), strings.Repeat("a", 40), strings.Repeat("9", 40), strings.Repeat("7", 40)
	gh := &fakeGitHub{
		main: m,
		open: []pull{{number: 7, title: "Seven", head: p7, branch: "b"}},
		// main's newest finished build is of an older commit than the one
		// up, and pull request 7's of a commit main has as a tag.
		done:     map[string]buildRun{"main": {id: "10", commit: old}, "b": {id: "17", commit: tag}},
		zips:     map[string]int{"10": 1, "17": 1},
		compares: map[string]string{old + "..." + m[:12]: "ahead", tag + "..." + p7: "diverged"},
		files:    map[string]string{"engine/doc.go@" + tag: doc},
	}
	gh.put("channel-main.json", []byte(`{"commit":"`+m[:12]+`"}`), now)
	got, err := publishNext(gh, false, io.Discard)
	if err != nil || outputs(got)["run"] != "false" {
		t.Errorf("planned %v, %v, want nothing published", outputs(got), err)
	}
	if !slices.ContainsFunc(gh.did, func(d string) bool { return strings.HasPrefix(d, "mark "+tag+" failure") }) {
		t.Errorf("the commit pull request 7 does not hold was not marked: %v", gh.did)
	}
}

// A run that cannot read the open pull requests, or a branch's builds,
// fails, rather than say there is nothing to publish.
//
// On the real disk: the release tool reads the public key from its file in the repository.
func TestPublishNextFailsWhenGitHubCannotBeRead(t *testing.T) {
	release(t)
	if _, err := publishNext(&fakeGitHub{down: true}, false, io.Discard); err == nil {
		t.Error("with GitHub down, publish-next said nothing failed")
	}
}
