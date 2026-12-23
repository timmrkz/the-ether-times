package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A scheduled run fails on main where nobody is looking: no pull request
// waits on it and no session hears of it. So the run tells of itself, in
// one issue for each workflow, which a session finds among the open
// issues the way it finds any failing test on main. The first failure
// opens the issue, and each one after it, while the issue is open, adds a
// line to it as a comment, so the issue reads as the history of the
// nights that failed. Nothing closes it but the fix, because a run that
// passes the next night says nothing about why one failed.
//
// A job no runner took is no failure of ours: GitHub had no arm64 Mac
// for it on 4 of 16 nights in December 2026, and called it cancelled.
// When that is all that went wrong, the first try of the run says so in
// its log, and again.yml runs it once more when the run ends, see again
// below. A
// second try that finds no runner either is told, and so is one beside a
// job that failed, with the commit the workflow last passed on, since
// nothing has tested that job after it.

// failedLabels are the labels the issue opens with: a failing test is
// critical, see Priority and size in docs/WORKFLOW.md, and one pull
// request is the size a fix usually is.
var failedLabels = []string{"tests", "priority/critical", "size/medium"}

// failedTitle is the issue's title for a workflow, which is how the next
// failure finds it again.
func failedTitle(workflow string) string { return workflow + " failed on main" }

// failedLine is the line a failure adds: when, the run, the commit, the
// jobs that failed, each with its link, those that ran out of time, and
// the jobs no runner took on the run's second try either, with the commit
// the workflow last passed on, since.
func failedLine(when time.Time, runURL, commit string, jobs []job, since string) string {
	var failed, late, unrun []string
	for _, j := range jobs {
		link := fmt.Sprintf("[`%s`](%s)", j.name, j.url)
		switch {
		case j.unrun:
			unrun = append(unrun, link)
		case j.late:
			late = append(late, link)
		default:
			failed = append(failed, link)
		}
	}
	var said []string
	if len(failed) > 0 {
		said = append(said, "failed "+strings.Join(failed, ", "))
	}
	if len(late) > 0 {
		said = append(said, "was cut off, out of time or its runner lost, in "+strings.Join(late, ", "))
	}
	if len(unrun) > 0 {
		last := "and it never passed on main yet"
		if since != "" {
			last = "so it has not passed on main since commit " + shortCommit(since)
		}
		said = append(said, "no runner took "+strings.Join(unrun, ", ")+", "+last)
	}
	if len(said) == 0 {
		said = append(said, "no job says it failed, so read the run")
	}
	return fmt.Sprintf("- %s, [run](%s), commit %s: %s", when.UTC().Format("2006-01-02"), runURL, shortCommit(commit), strings.Join(said, ", and "))
}

// failedBody is the issue a first failure opens, laid out the way
// .github/ISSUE_TEMPLATE/issue.md says.
func failedBody(workflow, line string) string {
	return workflow + " failed on main, in a run nobody was waiting on. The workflow opened this issue itself, and adds a comment with the run each time it fails again while the issue is open.\n\n" +
		"## Seen\n\n" + line + "\n\n" +
		"## Cause\n\n" +
		"Not known yet. The log of a failed job comes first: its last lines name the test that failed and what it printed.\n\n" +
		"Opened by `ethertimes-release failed`, see cmd/ethertimes-release/failed.go. Close it with the fix, the workflow never does.\n"
}

// runNumber is the number a run's address ends in.
func runNumber(runURL string) (int64, error) {
	run, err := strconv.ParseInt(path.Base(runURL), 10, 64)
	if err != nil || run <= 0 {
		return 0, fmt.Errorf("-run %q is no address of a run, which ends in its number", runURL)
	}
	return run, nil
}

// unrunOf are the jobs of jobs no runner took.
func unrunOf(jobs []job) []job {
	var unrun []job
	for _, j := range jobs {
		if j.unrun {
			unrun = append(unrun, j)
		}
	}
	return unrun
}

// failed tells of a run of workflow that failed, on its try attempt: it
// opens the issue for the workflow, or adds the run to the one that is
// open. The first try of a run on the schedule whose only trouble was
// jobs no runner took is left to again, which runs only those. A run
// started by hand is told at once.
func failed(gh gitHub, workflow, runURL, commit string, scheduled bool, attempt int, now time.Time, log io.Writer) error {
	run, err := runNumber(runURL)
	if err != nil {
		return err
	}
	jobs, err := gh.failedJobs(run)
	if err != nil {
		return err
	}
	since := ""
	if unrun := unrunOf(jobs); len(unrun) > 0 {
		if scheduled && attempt <= 1 && len(unrun) == len(jobs) {
			fmt.Fprintf(log, "::notice::No runner took %s, so again.yml runs the run's failed jobs once more when it ends.\n", names(unrun))
			return nil
		}
		if since, err = gh.lastGreen(run); err != nil {
			return err
		}
	}
	line := failedLine(now, runURL, commit, jobs, since)
	title := failedTitle(workflow)
	number, err := gh.openIssue(title)
	if err != nil {
		return err
	}
	if number != 0 {
		if err := gh.comment(number, "Failed again:\n\n"+line); err != nil {
			return err
		}
		fmt.Fprintf(log, "::error::%s failed again, told in issue #%d.\n", workflow, number)
		return nil
	}
	if number, err = gh.newIssue(title, failedBody(workflow, line), failedLabels); err != nil {
		return err
	}
	fmt.Fprintf(log, "::error::%s failed, told in issue #%d.\n", workflow, number)
	return nil
}

// names are the names of jobs, one after the other.
func names(jobs []job) string {
	n := make([]string, 0, len(jobs))
	for _, j := range jobs {
		n = append(n, j.name)
	}
	return strings.Join(n, ", ")
}

func failedCommand(args []string, gh gitHub, now time.Time, log io.Writer) error {
	fs := flag.NewFlagSet("failed", flag.ContinueOnError)
	workflow := fs.String("workflow", "", "the workflow's name, as GitHub shows it")
	run := fs.String("run", "", "the address of the run that failed")
	commit := fs.String("commit", "", "the commit it ran on")
	attempt := fs.Int("attempt", 1, "which try of the run this is, github.run_attempt")
	event := fs.String("event", "", "what started the run, github.event_name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *workflow == "" || *run == "" || *commit == "" {
		return errors.New("failed needs -workflow, -run and -commit")
	}
	return failed(gh, *workflow, *run, *commit, *event == "schedule", *attempt, now, log)
}

// again runs once more the failed jobs of a scheduled run on main whose
// only trouble was jobs no runner took, when the run has ended, see
// again.yml. Only after its first try: a second that finds no runner
// either is told, see failed, and so is a job that failed of itself. When
// GitHub does not run them again, the run is told at once, since nothing
// else will tell of it.
func again(gh gitHub, workflow, runURL, commit string, attempt int, now time.Time, log io.Writer) error {
	run, err := runNumber(runURL)
	if err != nil {
		return err
	}
	if attempt > 1 {
		fmt.Fprintf(log, "This was try %d of the run, so it is not run again.\n", attempt)
		return nil
	}
	jobs, err := gh.failedJobs(run)
	if err != nil {
		return err
	}
	unrun := unrunOf(jobs)
	if len(unrun) == 0 || len(unrun) != len(jobs) {
		fmt.Fprintln(log, "A job of the run failed of itself, or none failed, so nothing is run again.")
		return nil
	}
	if err := gh.rerunFailed(run); err != nil {
		fmt.Fprintf(log, "::error::GitHub did not run %s again: %v\n", names(unrun), err)
		return errors.Join(err, failed(gh, workflow, runURL, commit, true, attempt+1, now, log))
	}
	fmt.Fprintf(log, "::notice::No runner took %s, so the run's failed jobs run once more.\n", names(unrun))
	return nil
}

// buildAgain runs a build to update to once more when the only trouble of
// its run was a machine that went silent, see lost in github.go. GitHub's
// Intel Macs did that to six builds from 19 to 23 December 2026, and each
// stood for 25 minutes and left no log. Only after its first try, and only
// while the commit is still the newest of main or of an open pull request:
// a build run again stops the one of a newer push, since the two share
// their place in builds.yml. A build that failed of itself, or that
// somebody stopped, is left as it is.
func buildAgain(gh gitHub, branch, runURL, commit string, attempt int, log io.Writer) error {
	run, err := runNumber(runURL)
	if err != nil {
		return err
	}
	if attempt > 1 {
		fmt.Fprintf(log, "This was try %d of the build, so it is not run again.\n", attempt)
		return nil
	}
	jobs, err := gh.failedJobs(run)
	if err != nil {
		return err
	}
	if len(jobs) == 0 || slices.ContainsFunc(jobs, func(j job) bool { return !j.lost }) {
		fmt.Fprintln(log, "No machine of the build went silent, or a job failed of itself, so nothing is run again.")
		return nil
	}
	newest, err := isNewest(gh, branch, commit)
	if err != nil {
		return err
	}
	if !newest {
		fmt.Fprintf(log, "%s is not the newest commit of main or of an open pull request any more, so nothing is run again.\n", shortCommit(commit))
		return nil
	}
	if err := gh.rerunFailed(run); err != nil {
		return fmt.Errorf("GitHub did not run %s again: %w", names(jobs), err)
	}
	fmt.Fprintf(log, "::notice::The machine of %s went silent, so the build runs once more.\n", names(jobs))
	return nil
}

// isNewest says whether commit is the newest of branch, which is main or
// the branch of an open pull request of this repository.
func isNewest(gh gitHub, branch, commit string) (bool, error) {
	if branch == "main" {
		newest, err := gh.mainCommit()
		return newest == commit, err
	}
	pulls, err := gh.pulls()
	return slices.ContainsFunc(pulls, func(p pull) bool { return p.branch == branch && p.head == commit }), err
}

func againCommand(args []string, gh gitHub, now time.Time, log io.Writer) error {
	fs := flag.NewFlagSet("again", flag.ContinueOnError)
	workflow := fs.String("workflow", "", "the workflow's name, as GitHub shows it")
	run := fs.String("run", "", "the address of the run that ended")
	commit := fs.String("commit", "", "the commit it ran on")
	attempt := fs.Int("attempt", 0, "which try of the run it was")
	branch := fs.String("build-of", "", "the branch a build to update to was of, empty for a scheduled run")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *workflow == "" || *run == "" || *commit == "" || *attempt < 1 {
		return errors.New("again needs -workflow, -run, -commit and -attempt")
	}
	if *branch != "" {
		return buildAgain(gh, *branch, *run, *commit, *attempt, log)
	}
	return again(gh, *workflow, *run, *commit, *attempt, now, log)
}
