package main

import (
	"io"
	"slices"
	"strings"
	"testing"
)

// A publish run's jobs: plan, the publish as it ended, and the list.
func publishRun(publish runJob) []runJob {
	return []runJob{{name: "plan", conclusion: "success", steps: 4}, publish, {name: "list", steps: 2}}
}

// noMac is a publish GitHub cancelled before any step ran, as on
// 14 December for PR 86's newest commit.
var noMac = runJob{name: publishJob, conclusion: "cancelled"}

// plan and publish mark the commit Being published, so the list reads a
// publish in hand as coming, also when a try before it failed (issue 42).
func TestAPublishInHandIsMarkedBeingPublished(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{readies: map[string]string{"c": "failure"}, runs: map[string][2]string{"c": {"completed", "success"}}}
	if err := publishingCommand("publishing", []string{"-commit", "c", "-run", "https://github.com/o/r/actions/runs/7"}, gh, io.Discard); err != nil {
		t.Fatal(err)
	}
	if want := []string{"mark c pending: Being published https://github.com/o/r/actions/runs/7"}; !slices.Equal(gh.did, want) {
		t.Errorf("did %v, want %v", gh.did, want)
	}
	if gone, why := ended(gh, "c", now); gone {
		t.Errorf("a commit being published again was said to have ended: %s", why)
	}
}

// The list marks a commit whose publish was cancelled, unless
// publish-again is about to try it, and leaves alone one whose publish
// ended in any other way, which marked it itself.
func TestTheListMarksACancelledPublish(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		publish runJob
		attempt int
		want    []string
	}{
		{"a publish that found no Mac", noMac, 1, []string{"mark c pending: No Mac came for its publishing, so it is tried again https://run/7"}},
		{"a publish that found no Mac the second time", noMac, 2, []string{"mark c failure: Not published: its publishing was cancelled, see the run https://run/7"}},
		{"a publish cancelled halfway", runJob{name: publishJob, conclusion: "cancelled", steps: 3}, 1, []string{"mark c failure: Not published: its publishing was cancelled, see the run https://run/7"}},
		{"a publish that failed, and said why itself", runJob{name: publishJob, conclusion: "failure", steps: 5}, 1, nil},
		{"a publish that ended well", runJob{name: publishJob, conclusion: "success", steps: 9}, 1, nil},
		{"a run that published nothing", runJob{name: publishJob, conclusion: "skipped"}, 1, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			gh := &fakeGitHub{runJobsOf: map[int64][]runJob{7: publishRun(c.publish)}, attempts: map[int64]int{7: c.attempt}}
			if err := publishingCommand("publish-ended", []string{"-commit", "c", "-run", "https://run/7"}, gh, io.Discard); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(gh.did, c.want) {
				t.Errorf("did %v, want %v", gh.did, c.want)
			}
		})
	}
}

// A publish that found no machine is run again once, and only that.
func TestAPublishThatFoundNoMachineIsRunAgainOnce(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		publish runJob
		attempt int
		again   bool
	}{
		{"no Mac came", noMac, 1, true},
		{"no Mac came the second time either", noMac, 2, false},
		{"the publish failed in a step", runJob{name: publishJob, conclusion: "failure", steps: 4}, 1, false},
		{"the publish ended well", runJob{name: publishJob, conclusion: "success", steps: 9}, 1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			gh := &fakeGitHub{runJobsOf: map[int64][]runJob{7: publishRun(c.publish)}, attempts: map[int64]int{7: c.attempt}}
			if err := publishingCommand("publish-again", []string{"-run", "https://github.com/o/r/actions/runs/7"}, gh, io.Discard); err != nil {
				t.Fatal(err)
			}
			if got := slices.Equal(gh.did, []string{"rerun 7"}); got != c.again || (!c.again && len(gh.did) > 0) {
				t.Errorf("did %v, want run again %v", gh.did, c.again)
			}
		})
	}
}

// Each command says what it needs rather than marking a commit it cannot
// name, or a run it cannot find.
func TestThePublishingCommandsNeedTheirFlags(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"publishing", "-run", "https://run/7"},
		{"publish-ended", "-commit", "c"},
		{"publish-again", "-run", "https://run/"},
		{"publish-ended", "-commit", "c", "-run", "https://run/x"},
	} {
		gh := &fakeGitHub{}
		if err := publishingCommand(args[0], args[1:], gh, io.Discard); err == nil || len(gh.did) > 0 {
			t.Errorf("%s ran with %v, and did %v", args[0], strings.Join(args[1:], " "), gh.did)
		}
	}
}
