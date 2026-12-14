package main

// What a commit's Ready to update to says while its build is being
// published, and what happens when GitHub never finds a Mac for the
// publish. The channel list reads the mark, see ended in channels.go, and
// the Updates page says what the list says.
//
// plan marks the commit Being published once publish-plan says it will
// be, and publish marks it again when it starts, so a publish run again
// is read as coming, not as the failure of the try before it (issue 42).
// The publish ends it as published or, when a step fails, as not
// published. A publish GitHub cancels before any step ran marks nothing
// itself, so publish-ended does it for the job list, which runs however
// the publish ended. publish-again, in publish-again.yml, runs a publish
// that never found a machine once more.

import (
	"flag"
	"fmt"
	"io"
	"strconv"
)

// publishJob is the name of the job of publish.yml that signs and uploads.
const publishJob = "publish"

// beingPublished is the mark of a commit whose publish is in hand.
const beingPublished = "Being published"

// publishing marks a commit Being published.
func publishing(gh gitHub, commit, run string) error {
	return gh.setReady(commit, "pending", beingPublished, run)
}

// noMachine says whether the publish of a run was cancelled before any of
// its steps started: GitHub found no Mac for it, or it waited for its
// environment until unstick cancelled it. Then trying it again can work.
func noMachine(jobs []runJob) bool {
	for _, j := range jobs {
		if j.name == publishJob {
			return j.conclusion == "cancelled" && j.steps == 0
		}
	}
	return false
}

// tryAgain says whether publish-again runs a publish again: only the
// first attempt, so a run is tried twice at most.
func tryAgain(jobs []runJob, attempt int) bool {
	return attempt <= 1 && noMachine(jobs)
}

// publishEnded marks a commit whose publish was cancelled. A publish that
// failed marked its commit itself, with why, and one that ended well is
// published. One cancelled before it started, on the first attempt,
// stays Being published, since publish-again tries it once more as soon
// as this run ends.
func publishEnded(gh gitHub, commit string, run int64, runURL string, log io.Writer) error {
	jobs, attempt, err := gh.runJobs(run)
	if err != nil {
		return err
	}
	var publish runJob
	for _, j := range jobs {
		if j.name == publishJob {
			publish = j
		}
	}
	switch {
	case publish.conclusion != "cancelled":
		fmt.Fprintf(log, "the publish ended as %q, so the commit says so already\n", publish.conclusion)
		return nil
	case tryAgain(jobs, attempt):
		fmt.Fprintln(log, "the publish found no machine, and is tried once more when this run ends")
		return gh.setReady(commit, "pending", "No Mac came for its publishing, so it is tried again", runURL)
	default:
		fmt.Fprintln(log, "the publish was cancelled, so the commit is marked not published")
		return gh.setReady(commit, "failure", "Not published: its publishing was cancelled, see the run", runURL)
	}
}

// publishAgain runs a publish that found no machine once more, with the
// list after it.
func publishAgain(gh gitHub, run int64, log io.Writer) error {
	jobs, attempt, err := gh.runJobs(run)
	if err != nil {
		return err
	}
	if !tryAgain(jobs, attempt) {
		fmt.Fprintf(log, "run %d, attempt %d, is not tried again: its publish started, or this was its second try\n", run, attempt)
		return nil
	}
	fmt.Fprintf(log, "::warning::The publish of run %d found no machine, so it is run again.\n", run)
	return gh.rerunFailed(run)
}

// publishingCommand is ethertimes-release publishing, publish-ended and
// publish-again.
func publishingCommand(name string, args []string, gh gitHub, log io.Writer) error {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	commit := fs.String("commit", "", "the whole commit that was built")
	run := fs.String("run", "", "the address of the run of publish.yml")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *run == "" || (name != "publish-again" && *commit == "") {
		return fmt.Errorf("%s needs -run, and -commit but for publish-again", name)
	}
	if name == "publishing" {
		return publishing(gh, *commit, *run)
	}
	id, err := runID(*run)
	if err != nil {
		return err
	}
	if name == "publish-ended" {
		return publishEnded(gh, *commit, id, *run, log)
	}
	return publishAgain(gh, id, log)
}

// runID is the number an address of a run ends in.
func runID(runURL string) (int64, error) {
	i := len(runURL)
	for i > 0 && runURL[i-1] >= '0' && runURL[i-1] <= '9' {
		i--
	}
	id, err := strconv.ParseInt(runURL[i:], 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("-run %q is no address of a run, which ends in its number", runURL)
	}
	return id, nil
}
