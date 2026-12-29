package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// The weekly look at what the app ships but we did not write, llama.cpp,
// the speech library, Node and the checkers CI runs,
// keeps one issue open while any of them is behind its newest release,
// and closes it once all are current. scripts/upstream.sh --behind
// compares them, and this says what its answer means for the issue.

// behindTitle is the issue's title, which is how the next week finds it.
const behindTitle = "Newer releases of the tools the app ships"

// behindLabels are the labels the issue opens with: a fix in what the app
// runs or ships is soon, and a pin raised is one place.
var behindLabels = []string{"shipping", "priority/important", "size/small", "foundation"}

func behindBody(table string, now time.Time) string {
	return "These are behind their newest release upstream, as of " + now.UTC().Format("2006-01-02") +
		". Each carries fixes for what the app runs or ships, so raise each pin where it is set, to a release at least a week old, and run make before merging.\n\n" +
		strings.TrimSpace(table) + "\n\n" +
		"Written by .github/workflows/security.yml through `ethertimes-release behind`, and closed by it once everything is current.\n"
}

// behind keeps the issue as upstream.sh found things: status 0 is
// everything current, which closes an open issue, and status 1 is
// something behind, listed in table, which opens the issue or writes it
// again. Any other status is upstream.sh failing, which says nothing about
// what is behind, so it leaves the issue as it is and fails.
func behind(gh gitHub, status int, table string, now time.Time, log io.Writer) error {
	if status != 0 && status != 1 {
		return fmt.Errorf("scripts/upstream.sh ended with %d, so what is behind is not known", status)
	}
	if status == 1 && strings.TrimSpace(table) == "" {
		return errors.New("scripts/upstream.sh says something is behind and names nothing")
	}
	body := ""
	if status == 1 {
		body = behindBody(table, now)
	}
	return keepIssue(gh, behindTitle, body, behindLabels, "Everything the app ships is at its newest release.", log)
}

// keepIssue keeps the one open issue with title as things stand now: opened
// or written again with body while there is one, and closed once there is
// none, with well, which says that all is well again.
func keepIssue(gh gitHub, title, body string, labels []string, well string, log io.Writer) error {
	number, err := gh.openIssue(title)
	if err != nil {
		return err
	}
	switch {
	case body == "" && number == 0:
		fmt.Fprintln(log, well)
		return nil
	case body == "":
		fmt.Fprintf(log, "%s Issue #%d is closed.\n", well, number)
		return gh.closeIssue(number, well)
	case number != 0:
		fmt.Fprintf(log, "Issue #%d says how it stands now: %s\n", number, title)
		return gh.editIssue(number, body)
	}
	if number, err = gh.newIssue(title, body, labels); err != nil {
		return err
	}
	fmt.Fprintf(log, "Opened issue #%d: %s\n", number, title)
	return nil
}

func behindCommand(args []string, gh gitHub, now time.Time, log io.Writer) error {
	fs := flag.NewFlagSet("behind", flag.ContinueOnError)
	status := fs.Int("status", -1, "how scripts/upstream.sh --behind ended")
	tableFile := fs.String("table", "", "the file it wrote what is behind to")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *tableFile == "" {
		return errors.New("behind needs -status and -table")
	}
	table, err := os.ReadFile(*tableFile)
	if err != nil {
		return err
	}
	return behind(gh, *status, string(table), now, log)
}
