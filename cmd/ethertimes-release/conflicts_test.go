package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// fakeCheckout stands in for git in a checkout of main: which commits
// conflict with it, and which git cannot try.
type fakeCheckout struct {
	base      string
	conflicts map[string][]string // commit to its files in conflict
	broken    map[string]bool     // commits git cannot try
}

func (f *fakeCheckout) main() (string, error)     { return f.base, nil }
func (f *fakeCheckout) fetch(commit string) error { return nil }
func (f *fakeCheckout) merge(commit string) ([]string, error) {
	if f.broken[commit] {
		return nil, errors.New("exit 128: fatal: bad object")
	}
	return f.conflicts[commit], nil
}

// told are the comments a pull request was given, in order.
func told(gh *fakeGitHub, number int) []string {
	var out []string
	for _, d := range gh.did {
		if body, ok := strings.CutPrefix(d, "comment #"+strconv.Itoa(number)+"\n"); ok {
			out = append(out, body)
		}
	}
	return out
}

// withMains are the states a commit's Builds with main was set to, in
// order, and the builds of it CI was asked for, as "dispatch".
func withMains(gh *fakeGitHub, commit string) []string {
	var out []string
	for _, d := range gh.did {
		if rest, ok := strings.CutPrefix(d, "with main "+commit+" "); ok {
			out = append(out, rest[:strings.Index(rest, ":")])
		}
		if strings.HasPrefix(d, "dispatch ") && strings.Contains(d, " head "+commit+" ") {
			out = append(out, "dispatch")
		}
	}
	return out
}

const (
	mainA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	mainB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	pr1   = "1111111111111111111111111111111111111111"
	pr2   = "2222222222222222222222222222222222222222"
	pr3   = "3333333333333333333333333333333333333333"
)

// After a push to main, every pull request into main that no longer
// merges is told, with the files that conflict, and the one that merges
// and the one into another branch are not.
func TestAPushToMainTellsEachPullRequestThatConflicts(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{
		{number: 44, branch: "drafts", head: pr1, base: "main"},
		{number: 46, branch: "flat", head: pr2, base: "main"},
		{number: 50, branch: "stacked", head: pr3, base: "drafts"},
	}}
	g := &fakeCheckout{base: mainA, conflicts: map[string][]string{pr1: {"Makefile", "engine/run.go"}, pr3: {"Makefile"}}}
	var log strings.Builder
	if err := tellConflicts(gh, g, "", "", &log); err != nil {
		t.Fatal(err)
	}
	if len(told(gh, 46)) != 0 || len(told(gh, 50)) != 0 {
		t.Errorf("told a pull request that merges, or one into another branch: %v", gh.did)
	}
	got := told(gh, 44)
	if len(got) != 1 {
		t.Fatalf("#44 was told %d times, want once", len(got))
	}
	want := "This pull request at 1111111 no longer merges into main at aaaaaaa. These files conflict:\n\n" +
		"- `Makefile`\n- `engine/run.go`\n\n<!-- conflicts " + pr1 + " " + mainA + " -->"
	if got[0] != want {
		t.Errorf("#44 was told\n%s\nwant\n%s", got[0], want)
	}
	if !strings.Contains(log.String(), "#46 at 2222222 merges") {
		t.Errorf("the log does not say #46 merges:\n%s", log.String())
	}
}

// One comment lost on its way to the session is not the last it hears:
// the same two commits tell a pull request once, a new commit of main or
// of the pull request tells it again.
func TestAConflictIsToldAgainWhenMainMoves(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{{number: 44, branch: "drafts", head: pr1, base: "main"}}}
	g := &fakeCheckout{base: mainA, conflicts: map[string][]string{pr1: {"Makefile"}, pr3: {"Makefile"}}}
	tell := func(branch, pushed string) {
		t.Helper()
		if err := tellConflicts(gh, g, branch, pushed, &strings.Builder{}); err != nil {
			t.Fatal(err)
		}
	}
	tell("", "")
	tell("", "")
	if n := len(told(gh, 44)); n != 1 {
		t.Fatalf("the same two commits told #44 %d times, want once", n)
	}
	g.base = mainB
	tell("", "")
	got := told(gh, 44)
	if len(got) != 2 {
		t.Fatalf("a new commit of main told #44 %d times in all, want twice", len(got))
	}
	if !strings.Contains(got[1], "<!-- conflicts "+pr1+" "+mainB+" -->") {
		t.Errorf("the second comment does not mark the new main: %s", got[1])
	}
	tell("drafts", pr3)
	if n := len(told(gh, 44)); n != 3 {
		t.Fatalf("a new commit of #44 told it %d times in all, want three", n)
	}
}

// Two pull requests that each passed CI alone broke main together when
// both merged: one changed how a function is called, the other added a
// call the old way, and nothing built them merged once main moved. So
// after a push to main, each pull request into main that merges waits,
// pending, from before it is tried, and CI's build is started on its
// branch with the commits it is to merge. One that conflicts fails its
// check, and one into another branch is left alone.
func TestAPushToMainBuildsEachPullRequestMergedWithIt(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{
		{number: 44, branch: "drafts", head: pr1, base: "main"},
		{number: 46, branch: "flat", head: pr2, base: "main"},
		{number: 50, branch: "stacked", head: pr3, base: "drafts"},
	}}
	g := &fakeCheckout{base: mainA, conflicts: map[string][]string{pr1: {"Makefile"}, pr3: {"Makefile"}}}
	if err := tellConflicts(gh, g, "", "", &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if got := withMains(gh, pr2); !slices.Equal(got, []string{"pending", "dispatch"}) {
		t.Errorf("#46, which merges, got %q, want pending and then its build", got)
	}
	if !slices.Contains(gh.did, "dispatch ci.yml on flat head "+pr2+" main "+mainA) {
		t.Errorf("#46's build was not started on its branch with both commits: %v", gh.did)
	}
	if got := withMains(gh, pr1); !slices.Equal(got, []string{"pending", "failure"}) {
		t.Errorf("#44, which conflicts, got %q, want pending and then failure", got)
	}
	if got := withMains(gh, pr3); len(got) != 0 {
		t.Errorf("#50, into another branch, got %q, want nothing", got)
	}
}

// A push to a branch builds that pull request alone with main, at the
// commit pushed, so a commit is never left without the check main's
// rules wait for.
func TestAPushToABranchBuildsItWithMainAtTheCommitPushed(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{
		{number: 44, branch: "drafts", head: pr1, base: "main"},
		{number: 46, branch: "flat", head: pr2, base: "main"},
	}}
	g := &fakeCheckout{base: mainB}
	if err := tellConflicts(gh, g, "drafts", pr3, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"with main " + pr3 + " pending: Trying it merged with main at bbbbbbb", "dispatch ci.yml on drafts head " + pr3 + " main " + mainB}
	if !slices.Equal(gh.did, want) {
		t.Errorf("a push to drafts did\n%q\nwant\n%q", gh.did, want)
	}
}

// A branch is pushed before its pull request is opened, so a push to a
// branch with no pull request yet is built with main too, and the status
// is on its commit when the pull request opens. One that conflicts fails
// its check, with no pull request to comment on.
func TestAPushBeforeThePullRequestOpensIsBuiltWithMain(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{{number: 44, branch: "drafts", head: pr1, base: "main"}}}
	g := &fakeCheckout{base: mainA, conflicts: map[string][]string{pr3: {"Makefile"}}}
	if err := tellConflicts(gh, g, "fresh", pr2, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if err := tellConflicts(gh, g, "clashing", pr3, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"with main " + pr2 + " pending: Trying it merged with main at aaaaaaa",
		"dispatch ci.yml on fresh head " + pr2 + " main " + mainA,
		"with main " + pr3 + " pending: Trying it merged with main at aaaaaaa",
		"with main " + pr3 + " failure: Conflicts with main at aaaaaaa",
	}
	if !slices.Equal(gh.did, want) {
		t.Errorf("pushes to branches with no pull request did\n%q\nwant\n%q", gh.did, want)
	}
}

// A pull request whose build cannot be started, like a branch older than
// the check whose ci.yml cannot be started by hand, is not left pending
// with nothing to end it: its check says what to do, and the others are
// still built.
func TestAPullRequestWhoseBuildCannotStartSaysWhatToDo(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{
		{number: 44, branch: "drafts", head: pr1, base: "main"},
		{number: 46, branch: "flat", head: pr2, base: "main"},
	}, undispatchable: map[string]bool{"drafts": true}}
	var log strings.Builder
	if err := tellConflicts(gh, &fakeCheckout{base: mainA}, "", "", &log); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(gh.did, "with main "+pr1+" error: Could not start CI on its branch: merge main into it") {
		t.Errorf("#44, whose build could not start, was not told to merge main: %v", gh.did)
	}
	if !strings.Contains(log.String(), "::warning::#44: could not start CI on drafts") {
		t.Errorf("no warning for #44:\n%s", log.String())
	}
	if got := withMains(gh, pr2); !slices.Equal(got, []string{"pending", "dispatch"}) {
		t.Errorf("#46 got %q after #44 could not start, want pending and its build", got)
	}
}

// After a push to a branch only that branch's pull request is tried, at
// the commit pushed, which GitHub may not show as its head yet.
func TestAPushToABranchTriesItsPullRequestAtTheCommitPushed(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{
		{number: 44, branch: "drafts", head: pr1, base: "main"},
		{number: 46, branch: "flat", head: pr2, base: "main"},
	}}
	g := &fakeCheckout{base: mainA, conflicts: map[string][]string{pr2: {"go.mod"}, pr3: {"Makefile"}}}
	if err := tellConflicts(gh, g, "drafts", pr3, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if len(told(gh, 46)) != 0 {
		t.Errorf("a push to drafts told #46, whose branch was not pushed")
	}
	if got := told(gh, 44); len(got) != 1 || !strings.Contains(got[0], "at 3333333 ") {
		t.Errorf("#44 was not told at the commit pushed: %q", got)
	}
}

// A pull request git cannot try is a warning, and the rest are still
// tried.
func TestAPullRequestGitCannotTryLeavesTheOthers(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{open: []pull{
		{number: 44, branch: "drafts", head: pr1, base: "main"},
		{number: 46, branch: "flat", head: pr2, base: "main"},
	}}
	g := &fakeCheckout{base: mainA, broken: map[string]bool{pr1: true}, conflicts: map[string][]string{pr2: {"Makefile"}}}
	var log strings.Builder
	if err := tellConflicts(gh, g, "", "", &log); err != nil {
		t.Fatal(err)
	}
	if len(told(gh, 44)) != 0 {
		t.Errorf("#44, which git could not try, was told it conflicts")
	}
	if !strings.Contains(log.String(), "::warning::#44: git merge-tree could not merge it") {
		t.Errorf("no warning for #44:\n%s", log.String())
	}
	if n := len(told(gh, 46)); n != 1 {
		t.Errorf("#46 was told %d times after #44 failed, want once", n)
	}
	if got := withMains(gh, pr1); !slices.Equal(got, []string{"pending", "error"}) {
		t.Errorf("#44, which git could not try, got %q, want pending and then error, never left as it was", got)
	}
}

func TestMergeTreeFiles(t *testing.T) {
	t.Parallel()
	tree := "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	for _, c := range []struct {
		name  string
		out   string
		code  int
		files []string
		fails bool
	}{
		{"merges", tree + "\n", 0, nil, false},
		{"conflicts", tree + "\nMakefile\nengine/run.go\n", 1, []string{"Makefile", "engine/run.go"}, false},
		{"sha-256", strings.Repeat("c", 64) + "\nMakefile\n", 1, []string{"Makefile"}, false},
		{"no tree", "fatal: refusing to merge unrelated histories\n", 1, nil, true},
		{"no file", tree + "\n", 1, nil, true},
		{"git failed", "fatal: bad object\n", 128, nil, true},
	} {
		files, err := mergeTreeFiles(c.out, c.code)
		if (err != nil) != c.fails || !slices.Equal(files, c.files) {
			t.Errorf("%s: got %q, %v, want %q, fails %v", c.name, files, err, c.files, c.fails)
		}
	}
}

// The real git merges a branch that merges and names the file of one that
// does not, the way the workflow runs it, in a checkout of main.
//
// On the real disk: git merge-tree is the program under test, and it
// reads a repository on the disk.
func TestGitMergeTreeNamesTheFilesInConflict(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("Makefile", "walks:\n\tnode walks.mjs\n")
	write("README.md", "The Ether Times\n")
	git("add", ".")
	git("commit", "-q", "-m", "first")
	git("checkout", "-q", "-b", "clean")
	write("README.md", "The Ether Times, on a Mac\n")
	git("commit", "-q", "-am", "readme")
	clean := git("rev-parse", "HEAD")
	git("checkout", "-q", "-b", "conflicting", "main")
	write("Makefile", "walks:\n\tnode walks.mjs clips.mjs\n")
	git("commit", "-q", "-am", "clips")
	conflicting := git("rev-parse", "HEAD")
	git("checkout", "-q", "main")
	write("Makefile", "walks:\n\tnode walks.mjs updates.mjs\n")
	git("commit", "-q", "-am", "updates")

	g := gitCheckout{dir: dir}
	if files, err := g.merge(clean); err != nil || len(files) != 0 {
		t.Errorf("a branch that merges: %q, %v", files, err)
	}
	if files, err := g.merge(conflicting); err != nil || !slices.Equal(files, []string{"Makefile"}) {
		t.Errorf("a branch that conflicts: %q, %v, want Makefile", files, err)
	}
	if _, err := g.merge(strings.Repeat("0", 40)); err == nil {
		t.Error("a commit that is not there merged")
	}
}

// What conflicts starts and what decides the status are in three
// places, the dispatch here, ci.yml and with-main here. If they drift, a
// pull request waits on a status nothing decides, or its build never
// starts, and no pull request can merge. The merge comes after prepare,
// which tells git the container's checkout is safe, and before the build,
// on the commit asked for.
//
// On the real disk: what is read is the repository's own workflow.
func TestCIBuildsWhatConflictsAsksFor(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", ciWorkflow))
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		RunName string `yaml:"run-name"`
		On      struct {
			Dispatch struct {
				Inputs map[string]any `yaml:"inputs"`
			} `yaml:"workflow_dispatch"`
		} `yaml:"on"`
		Jobs map[string]struct {
			Steps []struct {
				Uses string            `yaml:"uses"`
				If   string            `yaml:"if"`
				Run  string            `yaml:"run"`
				With map[string]string `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatal(err)
	}
	if _, ok := wf.On.Dispatch.Inputs["head"]; !ok {
		t.Error("ci.yml takes no input head, which conflicts dispatches")
	}
	if _, ok := wf.On.Dispatch.Inputs["main"]; !ok {
		t.Error("ci.yml takes no input main, which conflicts dispatches")
	}
	if want := "${{ inputs.main && format('Builds {0} with main {1}', inputs.head, inputs.main) || '' }}"; wf.RunName != want {
		t.Errorf("ci.yml's run-name is %q, want %q, which with-main reads", wf.RunName, want)
	}
	at := map[string]int{"checkout": -1, "prepare": -1, "merge": -1, "make": -1}
	for i, s := range wf.Jobs["build"].Steps {
		switch {
		case strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["ref"] == "${{ inputs.head }}":
			at["checkout"] = i
		case s.Uses == "./.github/actions/prepare":
			at["prepare"] = i
		case s.If == "inputs.main" && strings.Contains(s.Run, " merge ") && strings.Contains(s.Run, `"$MAIN"`):
			at["merge"] = i
		case strings.HasPrefix(s.Run, "make "):
			at["make"] = i
		}
	}
	if !(at["checkout"] >= 0 && at["checkout"] < at["prepare"] && at["prepare"] < at["merge"] && at["merge"] < at["make"]) {
		t.Errorf("ci.yml's build has its steps at %v: want the checkout of inputs.head, prepare, the merge of inputs.main and then make, in that order", at)
	}
}

// with-main reads the name ci.yml gives a build, so the name the
// workflow writes is the name with-main reads.
func TestWithMainReadsTheNameCIGivesABuild(t *testing.T) {
	t.Parallel()
	title := "Builds " + pr1 + " with main " + mainA
	gh := &fakeGitHub{main: mainA}
	if err := judgeWithMain(gh, title, pr1, "success", "https://github.com/o/r/actions/runs/9", &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"with main " + pr1 + " success: Builds merged with main at aaaaaaa"}; !slices.Equal(gh.did, want) {
		t.Errorf("did %q, want %q", gh.did, want)
	}
}

// How a build of a pull request merged with main ends sets its Builds
// with main, but only while main is still the main it was merged with. A
// build that ended just after another merge, or one run again by hand
// after main moved, would otherwise pass a pull request against an older
// main, which is how two pull requests broke main together.
func TestOnlyABuildOfMainAsItIsDecides(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name       string
		main       string // main now
		conclusion string
		want       []string
	}{
		{"passed", mainA, "success", []string{"with main " + pr1 + " success: Builds merged with main at aaaaaaa"}},
		{"failed", mainA, "failure", []string{"with main " + pr1 + " failure: Does not build merged with main at aaaaaaa"}},
		{"ran out of time", mainA, "timed_out", []string{"with main " + pr1 + " failure: Does not build merged with main at aaaaaaa"}},
		{"passed, but main moved on", mainB, "success", nil},
		{"failed, but main moved on", mainB, "failure", nil},
		{"stopped by a newer build", mainA, "cancelled", nil},
	} {
		gh := &fakeGitHub{main: c.main}
		err := judgeWithMain(gh, "Builds "+pr1+" with main "+mainA, pr1, c.conclusion, "u", &strings.Builder{})
		if err != nil || !slices.Equal(gh.did, c.want) {
			t.Errorf("%s: did %q, %v, want %q", c.name, gh.did, err, c.want)
		}
	}
}

// A run that is not a build conflicts started, or whose name names
// another commit than the one it ran on, decides nothing.
func TestARunNotStartedByConflictsDecidesNothing(t *testing.T) {
	t.Parallel()
	for _, title := range []string{
		"Make Collect faster",
		"Builds " + pr2 + " with main " + mainA,
		"Builds " + pr1 + " with main " + mainA + " and more",
		"",
	} {
		gh := &fakeGitHub{main: mainA}
		if err := judgeWithMain(gh, title, pr1, "success", "u", &strings.Builder{}); err == nil || len(gh.did) != 0 {
			t.Errorf("%q of %s did %q, %v, want an error and nothing done", title, pr1, gh.did, err)
		}
	}
}
