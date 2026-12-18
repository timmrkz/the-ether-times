package main

// conflicts tries each open pull request against main as it is now, and
// does two things with what it finds.
//
// A pull request that no longer merges is told so in a comment that
// names the files in conflict, once for each commit of it and each
// commit of main it fails to merge into. GitHub sends no event when a
// pull request starts to conflict, and runs no CI on one, so without the
// comment nothing wakes the session that owns it. A comment can get lost
// on its way to the session, so the next push to main that still leaves
// the pull request in conflict tells it again.
//
// A pull request that merges in its text may still not build merged:
// one changed how a function is called, another added a call the old
// way, and each passed CI alone, against the main of its own last push.
// So every pull request tried gets the status Builds with main, which
// main's rules require before it merges. It is set to pending at once,
// so a merge waits from the moment main moves, and CI's build is started
// on the pull request's branch, merged with this main, and sets it to
// what it found, see the job with-main in ci.yml. Issue 78.
//
// After a push to main every open pull request into main is tried, and
// after a push to another branch or the opening of its pull request, the
// pull request of that branch, at the commit pushed. git merge-tree
// merges in memory, without a checkout of either side, and no code of
// the pull request runs here. A pull request from a fork is left alone,
// since pulls lists none.
//
// It was a loop in shell in conflicts.yml, the last decision about
// building and updating that was not here. See When main moves in
// docs/WORKFLOW.md.

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
)

// checkout is what telling needs of git, in a checkout of main, so a test
// can stand in for it.
type checkout interface {
	// main is the commit of main checked out.
	main() (string, error)
	// fetch brings a commit of the pull request into the checkout.
	fetch(commit string) error
	// merge merges commit into main in memory and names the files in
	// conflict, none when it merges.
	merge(commit string) ([]string, error)
}

// conflictsCommand is ethertimes-release conflicts.
func conflictsCommand(args []string, gh gitHub, log io.Writer) error {
	fs := flag.NewFlagSet("conflicts", flag.ContinueOnError)
	branch := fs.String("branch", "", "the branch pushed, empty after a push to main")
	pushed := fs.String("pushed", "", "the commit pushed to it, which the pull request may not show as its head yet")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if (*branch == "") != (*pushed == "") {
		return errors.New("conflicts needs -branch and -pushed together, or neither after a push to main")
	}
	return tellConflicts(gh, gitCheckout{}, *branch, *pushed, log)
}

// tellConflicts tries each pull request that the push concerns, comments
// on each one that no longer merges and was not told about this pair of
// commits yet, and starts CI's build of each one that merges, merged with
// main. A pull request it cannot try is a warning in the log and an error
// in its Builds with main, and the others are still tried.
func tellConflicts(gh gitHub, g checkout, branch, pushed string, log io.Writer) error {
	pulls, err := gh.pulls()
	if err != nil {
		return err
	}
	base, err := g.main()
	if err != nil {
		return err
	}
	// What is tried: after a push to main every open pull request into
	// main, after a push to a branch its pull request at the commit
	// pushed, or the commit alone when it has none yet, so the status is
	// there when it opens. A branch is pushed before its pull request is
	// opened, and GitHub runs nothing for an opening that conflicts.
	var tries []pull
	found := false
	for _, p := range pulls {
		if branch != "" {
			if p.branch != branch {
				continue
			}
			found = true
			p.head = pushed
		}
		if p.base == "main" {
			tries = append(tries, p)
		}
	}
	if branch != "" && !found {
		tries = append(tries, pull{branch: branch, head: pushed, base: "main"})
	}
	for _, p := range tries {
		head := p.head
		// First, so a success of an older main says nothing from now on.
		withMain(gh, p.number, head, "pending", "Trying it merged with main at "+shortCommit(base), log)
		if err := g.fetch(head); err != nil {
			fmt.Fprintf(log, "::warning::#%d: could not fetch it: %v\n", p.number, err)
			withMain(gh, p.number, head, "error", "Could not fetch it, run Conflicts again", log)
			continue
		}
		files, err := g.merge(head)
		if err != nil {
			fmt.Fprintf(log, "::warning::#%d: git merge-tree could not merge it: %v\n", p.number, err)
			withMain(gh, p.number, head, "error", "git could not merge it, run Conflicts again", log)
			continue
		}
		if len(files) == 0 {
			fmt.Fprintf(log, "#%d at %s merges, building it with main\n", p.number, shortCommit(head))
			err := gh.dispatch(ciWorkflow, p.branch, map[string]string{"head": head, "main": base})
			if err != nil {
				fmt.Fprintf(log, "::warning::#%d: could not start CI on %s: %v\n", p.number, p.branch, err)
				withMain(gh, p.number, head, "error", "Could not start CI on its branch: merge main into it", log)
			}
			continue
		}
		withMain(gh, p.number, head, "failure", "Conflicts with main at "+shortCommit(base), log)
		if p.number == 0 {
			fmt.Fprintf(log, "%s at %s conflicts, with no pull request to tell\n", p.branch, shortCommit(head))
			continue
		}
		said, err := gh.comments(p.number)
		if err != nil {
			fmt.Fprintf(log, "::warning::#%d: could not read its comments: %v\n", p.number, err)
			continue
		}
		if strings.Contains(said, conflictMark(head, base)) {
			fmt.Fprintf(log, "#%d at %s conflicts, told already\n", p.number, shortCommit(head))
			continue
		}
		fmt.Fprintf(log, "#%d at %s conflicts, telling it\n", p.number, shortCommit(head))
		if err := gh.comment(p.number, conflictComment(head, base, files)); err != nil {
			fmt.Fprintf(log, "::warning::#%d: could not comment: %v\n", p.number, err)
		}
	}
	return nil
}

// ciWorkflow is the workflow whose build tries a pull request merged
// with main, on the pull request's branch.
const ciWorkflow = "ci.yml"

// withMainRun is the name ci.yml gives a run that conflicts started, its
// run-name, with the pull request's commit and main's. GitHub keeps no
// inputs in a run's record, so the name is how with-main knows which
// main a build was of.
var withMainRun = regexp.MustCompile(`^Builds ([0-9a-f]{40}(?:[0-9a-f]{24})?) with main ([0-9a-f]{40}(?:[0-9a-f]{24})?)$`)

// withMainCommand is ethertimes-release with-main, run from main's own
// with-main.yml when a run of CI that conflicts started has ended.
func withMainCommand(args []string, gh gitHub, log io.Writer) error {
	fs := flag.NewFlagSet("with-main", flag.ContinueOnError)
	title := fs.String("title", "", "the run's name")
	head := fs.String("head", "", "the commit the run was of")
	conclusion := fs.String("conclusion", "", "how the run ended")
	run := fs.String("run", "", "the run's address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return judgeWithMain(gh, *title, *head, *conclusion, *run, log)
}

// judgeWithMain sets a commit's Builds with main to how CI's build of it
// merged with main went, but only while main is still the commit it was
// merged with. A build of an older main, one that ended just after main
// moved or one run again by hand, says nothing: the newer main's build
// says it. A run that was stopped says nothing either, since the run that
// stopped it says it.
func judgeWithMain(gh gitHub, title, head, conclusion, run string, log io.Writer) error {
	m := withMainRun.FindStringSubmatch(title)
	if m == nil || m[1] != head {
		return fmt.Errorf("the run %q of %s is not a build conflicts started", title, shortCommit(head))
	}
	if conclusion != "success" && conclusion != "failure" && conclusion != "timed_out" {
		fmt.Fprintf(log, "the build of %s with main %s ended %s, which says nothing\n", shortCommit(head), shortCommit(m[2]), conclusion)
		return nil
	}
	now, err := gh.mainCommit()
	if err != nil {
		return err
	}
	if now != m[2] {
		fmt.Fprintf(log, "the build of %s was with main %s, and main is at %s now: its own build says\n", shortCommit(head), shortCommit(m[2]), shortCommit(now))
		return nil
	}
	state, said := "failure", "Does not build merged with main at "+shortCommit(now)
	if conclusion == "success" {
		state, said = "success", "Builds merged with main at "+shortCommit(now)
	}
	fmt.Fprintf(log, "%s: %s\n", shortCommit(head), said)
	return gh.setWithMain(head, state, said, run)
}

// withMain sets a pull request's Builds with main, and only warns when
// GitHub refuses: the status is then left as it was, and the next push
// to main or to the branch sets it again.
func withMain(gh gitHub, number int, head, state, description string, log io.Writer) {
	if err := gh.setWithMain(head, state, description, ""); err != nil {
		fmt.Fprintf(log, "::warning::#%d: could not set Builds with main to %s: %v\n", number, state, err)
	}
}

// conflictMark is the hidden mark a comment carries. It holds both
// commits, so a new commit of either tells the pull request again, and a
// run stopped halfway never tells it twice about the same two.
func conflictMark(head, base string) string {
	return "<!-- conflicts " + head + " " + base + " -->"
}

// conflictComment says what is so and asks nothing: a session reads it as
// news and checks on GitHub itself.
func conflictComment(head, base string, files []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "This pull request at %s no longer merges into main at %s. These files conflict:\n\n", shortCommit(head), shortCommit(base))
	for _, f := range files {
		fmt.Fprintf(&b, "- `%s`\n", f)
	}
	b.WriteString("\n" + conflictMark(head, base))
	return b.String()
}

func shortCommit(commit string) string { return commit[:min(len(commit), 7)] }

// objectID is a commit or a tree, in SHA-1 or SHA-256.
var objectID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// mergeTreeFiles reads what git merge-tree --write-tree --name-only
// --no-messages wrote and how it exited. 0 is a merge, 1 and a tree is a
// conflict and the files after the tree, and anything else is git unable
// to try.
func mergeTreeFiles(out string, code int) ([]string, error) {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	switch {
	case code == 0:
		return nil, nil
	case code == 1 && objectID.MatchString(lines[0]):
		var files []string
		for _, l := range lines[1:] {
			if l != "" {
				files = append(files, l)
			}
		}
		if len(files) == 0 {
			return nil, errors.New("git merge-tree says it conflicts and names no file")
		}
		return files, nil
	default:
		return nil, fmt.Errorf("exit %d: %s", code, strings.TrimSpace(out))
	}
}

// gitCheckout is checkout with the real git, in the checkout of main.
type gitCheckout struct {
	// dir is the checkout, the working directory when empty.
	dir string
}

// run runs git in the checkout and gives what it wrote, and its exit code
// when it ran and failed.
func (g gitCheckout) run(args ...string) (string, int, error) {
	var out, errOut bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Dir = g.dir
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out.String(), exit.ExitCode(), fmt.Errorf("git: %w: %s", err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), 0, err
}

func (g gitCheckout) main() (string, error) {
	out, _, err := g.run("rev-parse", "HEAD")
	return strings.TrimSpace(out), err
}

func (g gitCheckout) fetch(commit string) error {
	_, _, err := g.run("fetch", "-q", "origin", commit)
	return err
}

func (g gitCheckout) merge(commit string) ([]string, error) {
	out, code, err := g.run("merge-tree", "--write-tree", "--name-only", "--no-messages", "HEAD", commit)
	if err != nil && code == 0 {
		return nil, err
	}
	return mergeTreeFiles(out, code)
}
