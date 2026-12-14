package main

// After a push to main, conflicts.yml builds every open pull request
// merged with the new main, go build and go vet on Linux, one job each,
// and unbuilt tells each one whose merge does not build so, in a comment
// like the one for a conflict. A pull request's CI ran against main as
// it was at its last push. Two that meet in no line of text pass alone
// and break main together, the way #70 and #71 did on 14 December 2026
// (issue 78), and nothing ran again before the merge.
//
// The jobs that build hold a token that only reads, since they build a
// pull request's code. This command, which comments, builds nothing: it
// reads which of those jobs failed.

import (
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// mergedJob reads the number of a pull request back from the name of the
// job that built it merged with main, as conflicts.yml names it.
var mergedJob = regexp.MustCompile(`^merged with main \(#([0-9]+)\)$`)

// mainPulls are the open pull requests into main, for conflicts.yml to
// build each one merged with main, as a list GitHub reads with fromJSON.
func mainPulls(gh gitHub) (plan, error) {
	var p plan
	pulls, err := gh.pulls()
	if err != nil {
		return p, err
	}
	numbers := []string{}
	for _, pr := range pulls {
		if pr.base == "main" {
			numbers = append(numbers, strconv.Itoa(pr.number))
		}
	}
	p.set("pulls", "["+strings.Join(numbers, ",")+"]")
	return p, nil
}

// tellUnbuilt comments on each pull request whose merge with main did not
// build in run, unless it was told about this pair of commits already. One
// that no longer merges in the text is left to tellConflicts, which names
// its files.
func tellUnbuilt(gh gitHub, g checkout, run int64, runURL string, log io.Writer) error {
	failed, err := gh.failedJobs(run)
	if err != nil {
		return err
	}
	pulls, err := gh.pulls()
	if err != nil {
		return err
	}
	base, err := g.main()
	if err != nil {
		return err
	}
	heads := map[int]string{}
	for _, p := range pulls {
		heads[p.number] = p.head
	}
	for _, j := range failed {
		m := mergedJob.FindStringSubmatch(j.name)
		if m == nil {
			continue
		}
		number, _ := strconv.Atoi(m[1])
		head, open := heads[number]
		if !open {
			fmt.Fprintf(log, "#%d is not open any more\n", number)
			continue
		}
		if err := g.fetch(head); err != nil {
			fmt.Fprintf(log, "::warning::#%d: could not fetch it: %v\n", number, err)
			continue
		}
		if files, err := g.merge(head); err != nil || len(files) > 0 {
			fmt.Fprintf(log, "#%d at %s does not merge in its text, which conflicts says\n", number, shortCommit(head))
			continue
		}
		said, err := gh.comments(number)
		if err != nil {
			fmt.Fprintf(log, "::warning::#%d: could not read its comments: %v\n", number, err)
			continue
		}
		if strings.Contains(said, unbuiltMark(head, base)) {
			fmt.Fprintf(log, "#%d at %s does not build merged with main, told already\n", number, shortCommit(head))
			continue
		}
		fmt.Fprintf(log, "#%d at %s does not build merged with main, telling it\n", number, shortCommit(head))
		url := j.url
		if url == "" {
			url = runURL
		}
		if err := gh.comment(number, unbuiltComment(head, base, url)); err != nil {
			fmt.Fprintf(log, "::warning::#%d: could not comment: %v\n", number, err)
		}
	}
	return nil
}

// unbuiltMark is the hidden mark a comment carries, both commits, the way
// conflictMark does.
func unbuiltMark(head, base string) string {
	return "<!-- unbuilt " + head + " " + base + " -->"
}

// unbuiltComment says what is so and asks nothing, like conflictComment.
func unbuiltComment(head, base, job string) string {
	return fmt.Sprintf("This pull request at %s merges into main at %s in its text, but the job that builds the merge, go build and go vet, failed. It may be the two changes together, the pull request alone, or the job itself: see [the job](%s).\n\n%s",
		shortCommit(head), shortCommit(base), job, unbuiltMark(head, base))
}

// mergedCommand is ethertimes-release main-pulls and unbuilt.
func mergedCommand(name string, args []string, gh gitHub, log io.Writer) error {
	if name == "main-pulls" {
		p, err := mainPulls(gh)
		if err != nil {
			return err
		}
		return p.write(log, os.Getenv("GITHUB_OUTPUT"))
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	run := fs.String("run", "", "the address of the run of conflicts.yml whose jobs built the merges")
	if err := fs.Parse(args); err != nil {
		return err
	}
	id, err := runID(*run)
	if err != nil {
		return err
	}
	return tellUnbuilt(gh, gitCheckout{}, id, *run, log)
}
