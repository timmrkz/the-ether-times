package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// night is when a nightly ran, for the line it adds.
var night = time.Date(2026, 11, 22, 2, 37, 0, 0, time.UTC)

// The first night a workflow fails opens its issue, with the run, the
// commit and the jobs that failed. Each night after it adds a line to
// that issue while it is open, and a run that failed with no job to
// blame still says where to look.
func TestAFailedNightOpensItsIssueAndTheNextAddsToIt(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{jobs: map[int64][]job{
		101: {{name: "unit", url: "https://j/1"}, {name: "outside", url: "https://j/2"}},
	}}
	var log strings.Builder
	if err := failed(gh, "Nightly on a Mac", "https://github.com/o/r/actions/runs/101", "0123456789abcdef", true, night, &log); err != nil {
		t.Fatal(err)
	}
	if err := failed(gh, "Nightly on a Mac", "https://github.com/o/r/actions/runs/102", "fedcba9876543210", true, night.AddDate(0, 0, 1), &log); err != nil {
		t.Fatal(err)
	}
	if len(gh.did) != 2 {
		t.Fatalf("GitHub was asked %d things, want an issue and a comment:\n%s", len(gh.did), strings.Join(gh.did, "\n"))
	}
	opened, again := gh.did[0], gh.did[1]
	for _, want := range []string{
		`open #1 "Nightly on a Mac failed on main" [tests priority/critical size/medium foundation]`,
		"## Seen\n\n- 2026-11-22, [run](https://github.com/o/r/actions/runs/101), commit 0123456: failed [`unit`](https://j/1), [`outside`](https://j/2)\n",
		"## Cause\n\nNot known yet.",
	} {
		if !strings.Contains(opened, want) {
			t.Errorf("the issue opened as\n%s\nwhich does not hold\n%s", opened, want)
		}
	}
	if want := "comment #1\nFailed again:\n\n- 2026-11-23, [run](https://github.com/o/r/actions/runs/102), commit fedcba9: no job says it failed, so read the run"; again != want {
		t.Errorf("the second night said\n%s\nwant\n%s", again, want)
	}
	if want := "::error::Nightly on a Mac failed, told in issue #1.\n::error::Nightly on a Mac failed again, told in issue #1.\n"; log.String() != want {
		t.Errorf("the log said\n%s\nwant\n%s", log.String(), want)
	}
}

// Each workflow has an issue of its own, so a fuzzing crash and a Mac
// failure are not one thing to fix.
func TestEachWorkflowFailsInAnIssueOfItsOwn(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{issues: map[string]int{"Nightly fuzzing failed on main": 7}}
	if err := failed(gh, "Nightly on a Mac", "https://github.com/o/r/actions/runs/5", "c", true, night, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if len(gh.did) != 1 || !strings.HasPrefix(gh.did[0], `open #1 "Nightly on a Mac failed on main"`) {
		t.Errorf("GitHub was asked %q, want a new issue for the Mac", gh.did)
	}
}

// The command fails with GitHub down, so the run stays red and its log
// says why, and refuses an address that names no run.
func TestTellingAFailureFailsLoudly(t *testing.T) {
	t.Parallel()
	err := failed(&fakeGitHub{down: true}, "W", "https://github.com/o/r/actions/runs/5", "c", true, night, &strings.Builder{})
	if err == nil {
		t.Error("with GitHub down, the failure was said to be told")
	}
	if err := failedCommand([]string{"-workflow", "W", "-run", "https://github.com/o/r/actions/runs/", "-commit", "c"}, &fakeGitHub{}, night, &strings.Builder{}); err == nil {
		t.Error("an address with no run's number was taken")
	}
	if err := failedCommand([]string{"-workflow", "W"}, &fakeGitHub{}, night, &strings.Builder{}); err == nil {
		t.Error("a command with no run and no commit was taken")
	}
}

// A nightly that finds no Mac is run again, four times at most, and one
// that finds none on its last try either is told, once, with the commit the workflow
// last passed on, since nothing tested the job after. GitHub skips the
// job tell of such a run, as it did on 18, 22 and 23 December 2026, so
// again tells, and failed says nothing even where GitHub does run it.
func TestAJobNoRunnerTookAllNightIsTold(t *testing.T) {
	t.Parallel()
	const run = "https://github.com/o/r/actions/runs/5"
	gh := &fakeGitHub{green: "0123456789abcdef", jobs: map[int64][]job{
		// As on 23 December 2026, when no arm64 Mac took app.
		5: {{name: "app", url: "https://j/a", unrun: true}},
	}}
	ended := func(attempt string) string {
		t.Helper()
		var log strings.Builder
		if err := failedCommand([]string{"-workflow", "Nightly on a Mac", "-run", run, "-commit", "c", "-event", "schedule"}, gh, night, &log); err != nil {
			t.Fatal(err)
		}
		if err := againCommand([]string{"-workflow", "Nightly on a Mac", "-run", run, "-commit", "c", "-attempt", attempt}, gh, night, &log); err != nil {
			t.Fatal(err)
		}
		return log.String()
	}
	log := ended("1")
	if want := "::notice::No runner took app, which again.yml sees to when the run ends.\n::notice::No runner took app, so the run's failed jobs run again, try 2 of 5.\n"; log != want {
		t.Errorf("the first try's logs said\n%s\nwant\n%s", log, want)
	}
	for _, attempt := range []string{"2", "3", "4"} {
		ended(attempt)
	}
	if want := []string{"rerun 5", "rerun 5", "rerun 5", "rerun 5"}; !slices.Equal(gh.did, want) {
		t.Fatalf("after four tries GitHub was asked %q, want the run again each time and nothing told", gh.did)
	}
	gh.did = nil
	ended("5")
	if want := "- 2026-11-22, [run](https://github.com/o/r/actions/runs/5), commit c: no runner took [`app`](https://j/a), so it has not passed on main since commit 0123456\n"; len(gh.did) != 1 || !strings.HasPrefix(gh.did[0], `open #1 "Nightly on a Mac failed on main"`) || !strings.Contains(gh.did[0], want) {
		t.Errorf("after the last try GitHub was asked %q, want one issue that holds\n%s", gh.did, want)
	}
}

// A job no runner took beside one that failed of itself is told on the
// first try, both of them, since the run fails either way. A workflow
// that never passed on main says so.
func TestAJobNoRunnerTookIsToldBesideOneThatFailed(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{jobs: map[int64][]job{
		5: {{name: "unit", url: "https://j/u"}, {name: "app", url: "https://j/a", unrun: true}},
	}}
	if err := failed(gh, "Nightly on a Mac", "https://github.com/o/r/actions/runs/5", "c", true, night, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if want := "commit c: failed [`unit`](https://j/u), and no runner took [`app`](https://j/a), and it never passed on main yet\n"; len(gh.did) != 1 || !strings.Contains(gh.did[0], want) {
		t.Errorf("GitHub was told %q, want an issue that holds\n%s", gh.did, want)
	}
}

// A job that ran out of time is told by its name on the first try, and
// beside one no runner took nothing runs again, since it would only run
// out of time once more: on 22 December 2026 the fuzzing did, twice, and
// its issue named no job.
func TestAJobOutOfTimeIsToldByItsName(t *testing.T) {
	t.Parallel()
	jobs := []job{{name: "linux", url: "https://j/l", late: true}, {name: "macos", url: "https://j/m", unrun: true}}
	gh := &fakeGitHub{green: "0123456789abcdef", jobs: map[int64][]job{5: jobs}}
	if err := again(gh, "Nightly fuzzing", "https://github.com/o/r/actions/runs/5", "c", 1, night, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if len(gh.did) != 0 {
		t.Fatalf("GitHub was asked %q, want nothing run again", gh.did)
	}
	if err := failed(gh, "Nightly fuzzing", "https://github.com/o/r/actions/runs/5", "c", true, night, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if want := "commit c: was cut off, out of time or its runner lost, in [`linux`](https://j/l), and no runner took [`macos`](https://j/m), so it has not passed on main since commit 0123456\n"; len(gh.did) != 1 || !strings.Contains(gh.did[0], want) {
		t.Errorf("GitHub was told %q, want an issue that holds\n%s", gh.did, want)
	}
}

// again runs a run's failed jobs again only when its only trouble was
// jobs no runner took: a job that failed of itself would only fail again,
// and tell tells of it, on any try.
func TestOnlyARunNoRunnerTookIsRunAgain(t *testing.T) {
	t.Parallel()
	unrun := job{name: "app", url: "https://j/a", unrun: true}
	for _, c := range []struct {
		name    string
		jobs    []job
		attempt int
		want    []string
	}{
		{"no runner on the first try", []job{unrun}, 1, []string{"rerun 5"}},
		{"no runner on the try before the last", []job{unrun}, 4, []string{"rerun 5"}},
		{"a job failed beside it", []job{{name: "unit"}, unrun}, 1, nil},
		{"a job failed beside it on the second try", []job{{name: "unit"}, unrun}, 2, nil},
		{"a job failed alone", []job{{name: "unit"}}, 1, nil},
		{"nothing failed", nil, 1, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			gh := &fakeGitHub{jobs: map[int64][]job{5: c.jobs}}
			if err := again(gh, "Nightly on a Mac", "https://github.com/o/r/actions/runs/5", "c", c.attempt, night, &strings.Builder{}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(gh.did, c.want) {
				t.Errorf("GitHub was asked %q, want %q", gh.did, c.want)
			}
		})
	}
	if err := again(&fakeGitHub{down: true, jobs: map[int64][]job{5: {unrun}}}, "W", "https://github.com/o/r/actions/runs/5", "c", 1, night, &strings.Builder{}); err == nil {
		t.Error("with GitHub down, the run was said to run again")
	}
	if err := again(&fakeGitHub{down: true, jobs: map[int64][]job{5: {unrun}}}, "W", "https://github.com/o/r/actions/runs/5", "c", nightTries, night, &strings.Builder{}); err == nil {
		t.Error("with GitHub down, the last try was said to be told")
	}
	whole := []string{"-workflow", "W", "-run", "https://github.com/o/r/actions/runs/5", "-commit", "c", "-attempt", "1"}
	for _, left := range []int{0, 2, 4, 6} {
		args := slices.Delete(slices.Clone(whole), left, left+2)
		if err := againCommand(args, &fakeGitHub{}, night, &strings.Builder{}); err == nil {
			t.Errorf("again took %q", args)
		}
	}
	if err := againCommand([]string{"-workflow", "W", "-run", "https://github.com/o/r/actions/runs/", "-commit", "c", "-attempt", "1"}, &fakeGitHub{}, night, &strings.Builder{}); err == nil {
		t.Error("again took an address with no run's number")
	}
}

// When GitHub does not run the jobs again, nothing else would tell of the
// run, so again tells of it at once, and its own run fails too.
func TestARunGitHubDoesNotRunAgainIsTold(t *testing.T) {
	t.Parallel()
	gh := &refusingRerun{fakeGitHub{green: "0123456789abcdef", jobs: map[int64][]job{
		5: {{name: "app", url: "https://j/a", unrun: true}},
	}}}
	if err := again(gh, "Nightly on a Mac", "https://github.com/o/r/actions/runs/5", "c", 1, night, &strings.Builder{}); !errors.Is(err, errNoRerun) {
		t.Errorf("again ended with %v, want GitHub's refusal", err)
	}
	if want := "no runner took [`app`](https://j/a), so it has not passed on main since commit 0123456"; len(gh.did) != 1 || !strings.Contains(gh.did[0], want) {
		t.Errorf("GitHub was told %q, want an issue that holds\n%s", gh.did, want)
	}
}

// A run on main started by hand is its starter's to read, but nothing
// runs it again, so a job no runner took is told at once.
func TestARunByHandIsToldAtOnce(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{jobs: map[int64][]job{5: {{name: "app", url: "https://j/a", unrun: true}}}}
	if err := failed(gh, "Nightly on a Mac", "https://github.com/o/r/actions/runs/5", "c", false, night, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if len(gh.did) != 1 || !strings.Contains(gh.did[0], "no runner took [`app`](https://j/a)") {
		t.Errorf("GitHub was told %q, want the job no runner took", gh.did)
	}
}

// A build whose Mac went silent runs once more by itself, since nothing
// in the commit was at fault. A build stopped by a newer push, one that
// failed of itself and one of a commit nobody waits for any more do not:
// a build run again stops the one of the newer commit.
func TestABuildWhoseMacWentSilentIsRunAgainOnce(t *testing.T) {
	t.Parallel()
	// As on 23 December 2026: GitHub ended the job, and the step that
	// prepares the build never told how it went.
	silent := job{name: "build", url: "https://j/b", late: true, lost: true}
	stopped := job{name: "build", url: "https://j/b", late: true}
	for _, c := range []struct {
		name           string
		jobs           []job
		branch, commit string
		attempt        string
		want           []string
	}{
		{"a pull request's newest commit", []job{silent}, "topic", "p2", "1", []string{"rerun 5"}},
		{"main's newest commit", []job{silent}, "main", "m2", "1", []string{"rerun 5"}},
		{"its second try", []job{silent}, "topic", "p2", "2", nil},
		{"an older commit of the pull request", []job{silent}, "topic", "p1", "1", nil},
		{"an older commit of main", []job{silent}, "main", "m1", "1", nil},
		{"a branch with no open pull request", []job{silent}, "gone", "g1", "1", nil},
		{"a build somebody stopped", []job{stopped}, "topic", "p2", "1", nil},
		{"a job that failed beside it", []job{{name: "tool"}, silent}, "topic", "p2", "1", nil},
		{"nothing failed", nil, "topic", "p2", "1", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			gh := &fakeGitHub{main: "m2", open: []pull{{number: 7, branch: "topic", head: "p2"}}, jobs: map[int64][]job{5: c.jobs}}
			args := []string{"-workflow", "Builds to update to", "-run", "https://github.com/o/r/actions/runs/5", "-commit", c.commit, "-attempt", c.attempt, "-build-of", c.branch}
			if err := againCommand(args, gh, night, &strings.Builder{}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(gh.did, c.want) {
				t.Errorf("GitHub was asked %q, want %q", gh.did, c.want)
			}
		})
	}
	// Refused, it fails, and opens no issue: the red build is on the pull
	// request, where its session hears of it.
	gh := &refusingRerun{fakeGitHub{main: "m2", jobs: map[int64][]job{5: {silent}}}}
	if err := buildAgain(gh, "main", "https://github.com/o/r/actions/runs/5", "m2", 1, &strings.Builder{}); !errors.Is(err, errNoRerun) {
		t.Errorf("the build ended with %v, want GitHub's refusal", err)
	}
	if len(gh.did) != 0 {
		t.Errorf("GitHub was told %q, want nothing", gh.did)
	}
}

var errNoRerun = errors.New("GitHub runs nothing again")

// refusingRerun is GitHub refusing to run a run's failed jobs again.
type refusingRerun struct{ fakeGitHub }

func (*refusingRerun) rerunFailed(int64) error { return errNoRerun }
