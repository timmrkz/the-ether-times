package build

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/afero"

	"ethertimes/updates/github"
)

const (
	repo   = "https://github.com/timmrkz/the-ether-times"
	commit = "3f2a9c1e5b7d9f0a1c2e4b6d8f0a2c4e6b8d0f1a"
	dir    = "/caches/source"
	beside = "/Applications"
)

// fakeRun answers each program from what the test says, and plays what a
// real run leaves behind in the files: the copy git checks out and the
// bundle make builds.
type fakeRun struct {
	fs afero.Fs
	mu sync.Mutex
	// ran is every program started, its folder, name and arguments.
	ran []string
	// fail names a program whose run fails, with what it says.
	fail, said string
	// moved is the commit the ref is at when it is fetched.
	moved string
	// killed makes the next fetch end the way a fetch killed halfway
	// does: its lock is left in the copy and it says why it ended.
	killed bool
}

func (f *fakeRun) Run(_ context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ran = append(f.ran, strings.TrimSpace(dir+" "+name+" "+strings.Join(args, " ")))
	// What git is asked to do comes after the settings it is given.
	for len(args) > 1 && args[0] == "-c" {
		args = args[2:]
	}
	if name == f.fail || (len(args) > 0 && name+" "+args[0] == f.fail) {
		return []byte(f.said), errors.New("exit status 2")
	}
	got := commit
	if f.moved != "" {
		got = f.moved
	}
	switch {
	case name == "git" && args[0] == "ls-remote":
		return []byte(got + "\t" + args[2] + "\n"), nil
	case name == "git" && args[0] == "init":
		return nil, f.fs.MkdirAll(filepath.Join(dir, ".git"), 0o700)
	case name == "git" && args[0] == "fetch":
		// Git takes each lock by making its file, and stops on one that
		// is there, whoever left it.
		for _, lock := range []string{"shallow.lock", "index.lock", "refs/heads/main.lock"} {
			if ok, _ := afero.Exists(f.fs, filepath.Join(dir, ".git", lock)); ok {
				return []byte("fatal: Unable to create '" + filepath.Join(dir, ".git", lock) + "': File exists.\n\n" +
					"Another git process seems to be running in this repository, or the lock file may be stale\n"), errors.New("exit status 128")
			}
		}
		if ok, _ := afero.Exists(f.fs, filepath.Join(dir, ".git", "objects", "cut-short")); ok {
			return []byte("error: object file .git/objects/cut-short is empty\nfatal: loose object is corrupt\n"), errors.New("exit status 128")
		}
		if f.killed {
			f.killed = false
			return nil, errors.Join(afero.WriteFile(f.fs, filepath.Join(dir, ".git", "shallow.lock"), nil, 0o600), errors.New("signal: killed"))
		}
	case name == "git" && args[0] == "checkout":
		return nil, afero.WriteFile(f.fs, filepath.Join(dir, "engine", "doc.go"), []byte("// Version: 0.4.0\npackage engine\n\nconst Version = \"0.4.0\"\n"), 0o600)
	case name == "git" && args[0] == "rev-parse":
		return []byte(got + "\n"), nil
	case name == "make":
		return []byte("built\n"), f.fs.MkdirAll(filepath.Join(dir, "bin", "The Ether Times.app", "Contents"), 0o700)
	}
	return nil, nil
}

func builder(t *testing.T) (*Builder, *fakeRun, *[]string) {
	t.Helper()
	fs := afero.NewMemMapFs()
	run := &fakeRun{fs: fs}
	var steps []string
	b := &Builder{Repo: repo, Dir: dir, Beside: beside, Run: run, Fs: fs, Env: []string{"PATH=/opt/homebrew/bin:/usr/bin"},
		Step: func(s string) { steps = append(steps, s) }}
	if err := fs.MkdirAll(beside, 0o755); err != nil {
		t.Fatal(err)
	}
	return b, run, &steps
}

func TestEachChannelIsBuiltFromItsOwnRef(t *testing.T) {
	for channel, want := range map[string]string{
		"main":   "refs/heads/main",
		"pr-171": "refs/pull/171/head",
	} {
		got, err := Ref(channel)
		if err != nil || got != want {
			t.Errorf("Ref(%q) = %q, %v, want %q", channel, got, err, want)
		}
	}
	for _, bad := range []string{"", "pr-0", "pr-1/../../x", "refs/heads/main", "feature"} {
		if _, err := Ref(bad); err == nil {
			t.Errorf("Ref(%q) took a channel that is none", bad)
		}
	}
}

func TestTheNewestCommitIsAskedOfGitHubsGitServer(t *testing.T) {
	b, run, _ := builder(t)
	got, err := b.Newest(t.Context(), "pr-171")
	if err != nil || got != commit {
		t.Fatalf("Newest = %q, %v, want %s", got, err, commit)
	}
	if want := "git ls-remote " + repo + " refs/pull/171/head"; !slices.Contains(run.ran, want) {
		t.Errorf("ran %q, want %q", run.ran, want)
	}
}

func TestAnAnswerThatNamesNoCommitIsNoCommit(t *testing.T) {
	for _, said := range []string{"", "nonsense\n", "abc\trefs/pull/171/head\n", commit + "\trefs/pull/17/head\n"} {
		b, run, _ := builder(t)
		run.fail = ""
		b.Run = runFunc(func(string, ...string) ([]byte, error) { return []byte(said), nil })
		if got, err := b.Newest(t.Context(), "pr-171"); err == nil {
			t.Errorf("an answer %q gave commit %q", said, got)
		}
	}
}

type runFunc func(name string, args ...string) ([]byte, error)

func (f runFunc) Run(_ context.Context, _ string, _ []string, name string, args ...string) ([]byte, error) {
	return f(name, args...)
}

func TestABuildFetchesMakesAndStagesBesideTheApp(t *testing.T) {
	b, run, steps := builder(t)
	got, err := b.Build(t.Context(), "pr-171", commit)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "0.4.0-pr171.3f2a9c1" || got.Commit != commit {
		t.Errorf("built %+v, want version 0.4.0-pr171.3f2a9c1 of %s", got, commit)
	}
	if filepath.Dir(filepath.Dir(got.App)) != beside || !strings.HasPrefix(filepath.Base(filepath.Dir(got.App)), StagePrefix) ||
		filepath.Base(got.App) != "The Ether Times.app" {
		t.Errorf("staged at %q, want %s/%s*/The Ether Times.app", got.App, beside, StagePrefix)
	}
	if ok, _ := afero.DirExists(b.Fs, got.App); !ok {
		t.Errorf("nothing is at %s", got.App)
	}
	if got.DownloadedPath() != got.App {
		t.Errorf("DownloadedPath = %q, want %q", got.DownloadedPath(), got.App)
	}
	want := []string{
		dir + " git init --quiet",
		dir + " git -c gc.autoDetach=false -c maintenance.autoDetach=false fetch --quiet --no-tags --depth=1 " + repo + " refs/pull/171/head",
		dir + " git checkout --quiet --force --detach FETCH_HEAD",
		dir + " git clean -ffd --quiet",
		dir + " git rev-parse HEAD",
		dir + " make app BUILD_VERSION=0.4.0-pr171.3f2a9c1 BUILD_CHANNEL=pr-171 BUILD_COMMIT=" + commit + " BUILD_HERE=1",
	}
	if !slices.Equal(run.ran, want) {
		t.Errorf("ran\n%s\nwant\n%s", strings.Join(run.ran, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Equal(*steps, []string{StepFetch, StepMake, StepStage}) {
		t.Errorf("steps %q", *steps)
	}
}

func TestTheSecondBuildReusesTheCopy(t *testing.T) {
	b, run, _ := builder(t)
	for range 2 {
		if _, err := b.Build(t.Context(), "main", commit); err != nil {
			t.Fatal(err)
		}
	}
	inits := 0
	for _, r := range run.ran {
		if strings.HasSuffix(r, "git init --quiet") {
			inits++
		}
	}
	if inits != 1 {
		t.Errorf("the copy was made %d times, want once", inits)
	}
}

// On Tim's Mac on 19 December 2026 a build was called off mid-fetch by
// a pick of another channel. Its git was killed and left shallow.lock in
// the copy, and every build after stopped on it, Retry too.
func TestALockAKilledGitLeftDoesNotStopTheNextBuild(t *testing.T) {
	b, run, _ := builder(t)
	if _, err := b.Build(t.Context(), "main", commit); err != nil {
		t.Fatal(err)
	}
	// The pick of another channel calls the build off, and its git is
	// killed.
	run.killed = true
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := b.Build(ctx, "main", commit); err == nil {
		t.Fatal("a fetch that was killed made a build")
	}
	if ok, _ := afero.Exists(b.Fs, filepath.Join(dir, ".git", "shallow.lock")); !ok {
		t.Fatal("the killed fetch left no lock, so this test proves nothing")
	}
	if _, err := b.Build(t.Context(), "pr-171", commit); err != nil {
		t.Fatalf("the build after a killed fetch: %v", err)
	}
}

// Every lock git leaves is cleared, wherever in the copy's .git it is,
// and nothing else there is touched.
func TestOnlyGitsLocksAreCleared(t *testing.T) {
	b, _, _ := builder(t)
	if _, err := b.Build(t.Context(), "main", commit); err != nil {
		t.Fatal(err)
	}
	locks := []string{"index.lock", "shallow.lock", "refs/heads/main.lock", "objects/info/commit-graph.lock"}
	kept := []string{"config", "shallow", "refs/heads/main", "objects/pack/pack-1.pack"}
	for _, name := range append(slices.Clone(locks), kept...) {
		if err := afero.WriteFile(b.Fs, filepath.Join(dir, ".git", name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A folder named like a lock is no lock git takes, and a lock in the
	// checked out code is the code's own, a package-lock.json's kin.
	if err := b.Fs.MkdirAll(filepath.Join(dir, ".git", "odd.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := afero.WriteFile(b.Fs, filepath.Join(dir, "frontend", "bun.lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Build(t.Context(), "main", commit); err != nil {
		t.Fatalf("the build with locks left in the copy: %v", err)
	}
	for _, name := range locks {
		if ok, _ := afero.Exists(b.Fs, filepath.Join(dir, ".git", name)); ok {
			t.Errorf(".git/%s is still there", name)
		}
	}
	for _, name := range append(kept, "odd.lock") {
		if ok, _ := afero.Exists(b.Fs, filepath.Join(dir, ".git", name)); !ok {
			t.Errorf(".git/%s was removed", name)
		}
	}
	if ok, _ := afero.Exists(b.Fs, filepath.Join(dir, "frontend", "bun.lock")); !ok {
		t.Error("the lock of the code's own packages was removed")
	}
}

// A copy git cannot fetch into, here an object a power cut left empty,
// is made again, and the build goes on from it.
func TestACopyGitFailsInIsMadeAgain(t *testing.T) {
	b, run, _ := builder(t)
	if _, err := b.Build(t.Context(), "main", commit); err != nil {
		t.Fatal(err)
	}
	if err := afero.WriteFile(b.Fs, filepath.Join(dir, ".git", "objects", "cut-short"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	run.ran = nil
	if _, err := b.Build(t.Context(), "main", commit); err != nil {
		t.Fatalf("the build in a copy git fails in: %v", err)
	}
	if !slices.Contains(run.ran, dir+" git init --quiet") {
		t.Errorf("ran\n%s\nwith no new copy", strings.Join(run.ran, "\n"))
	}
	if ok, _ := afero.Exists(b.Fs, filepath.Join(dir, "engine", "doc.go")); !ok {
		t.Error("what was checked out went with the copy's .git")
	}
}

// realGit runs git itself for a builder, and stands in for make.
type realGit struct {
	make func()
	// lost makes the next fetch end as one without a connection does.
	lost bool
}

func (r *realGit) Run(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	if filepath.Base(name) == "make" {
		r.make()
		return nil, nil
	}
	if r.lost && slices.Contains(args, "fetch") {
		r.lost = false
		return []byte("fatal: Could not resolve host: github.com\n"), errors.New("exit status 128")
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Env = dir, env
	return cmd.CombinedOutput()
}

// gitEnv is the environment of a git that reads nobody's settings.
func gitEnv() []string {
	return append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
}

// inGit runs one git command in dir, which has to work.
func inGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := (&realGit{}).Run(t.Context(), dir, gitEnv(), "git", args...); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
}

// put writes text to each of the files under root.
//
// On the real disk: git reads and writes them.
func put(t *testing.T, root, text string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
}

const engineDoc = "const Version = \"0.4.0\"\n"

// One lost connection is enough for the copy's .git to be made again.
// Git then knew nothing of what an earlier commit had left there, so files
// the new commit does not have stayed for good and Go compiled them. Every
// build after stopped on them, or was not of the commit it said.
//
// On the real disk: git itself is what this is about, which files it
// leaves and which it removes.
func TestALostConnectionLeavesNoFileOfAnOlderCommit(t *testing.T) {
	t.Parallel()
	from, root := t.TempDir(), t.TempDir()
	// main, and a pull request that adds a file, a package and a folder
	// where main has a file.
	inGit(t, from, "init", "--quiet", "--initial-branch=main")
	put(t, from, engineDoc, "engine/doc.go", "main.go", "tags")
	put(t, from, "/bin/\n/.build/\n", ".gitignore")
	inGit(t, from, "add", ".")
	inGit(t, from, "commit", "--quiet", "--message=main")
	inGit(t, from, "checkout", "--quiet", "-b", "pull")
	inGit(t, from, "rm", "--quiet", "tags")
	put(t, from, "", "show.go", "added/added.go", "tags/tags.go")
	inGit(t, from, "add", ".")
	inGit(t, from, "commit", "--quiet", "--message=pull")
	inGit(t, from, "update-ref", "refs/pull/1/head", "HEAD")

	// What make built once and does not build again, llama-server's own
	// clone among it.
	kept := ".build/llama/work/llama.cpp/.git/config"
	source := filepath.Join(root, "source")
	run := &realGit{}
	first := true
	run.make = func() {
		put(t, source, "", "bin/The Ether Times.app/app")
		if first {
			put(t, source, "", kept)
		}
		first = false
	}
	b := &Builder{Repo: from, Dir: source, Beside: root, Env: gitEnv(), Run: run, Fs: afero.NewOsFs()}
	if _, err := b.Build(t.Context(), "pr-1", commit); err != nil {
		t.Fatal(err)
	}
	run.lost = true
	if _, err := b.Build(t.Context(), "main", commit); err != nil {
		t.Fatalf("the build after a lost connection: %v", err)
	}
	if run.lost {
		t.Fatal("no connection was lost, so this test proves nothing")
	}
	for name, want := range map[string]bool{
		"main.go": true, "engine/doc.go": true, "tags": true, kept: true,
		"show.go": false, "added": false, "tags/tags.go": false,
	} {
		if there, _ := afero.Exists(b.Fs, filepath.Join(source, name)); there != want {
			t.Errorf("%s is in the copy: %v, want %v", name, there, want)
		}
	}
}

// A home folder can be kept in git, for its settings. When the copy's own
// .git was broken, git went on in that one above it, and checked the
// app's code out over the person's own.
//
// On the real disk: git itself looks for the repository it works in.
func TestABrokenCopyNeverTouchesARepositoryAboveIt(t *testing.T) {
	t.Parallel()
	from, home := t.TempDir(), t.TempDir()
	inGit(t, from, "init", "--quiet", "--initial-branch=main")
	put(t, from, engineDoc, "engine/doc.go")
	inGit(t, from, "add", ".")
	inGit(t, from, "commit", "--quiet", "--message=main")
	inGit(t, home, "init", "--quiet", "--initial-branch=main")
	put(t, home, "mine", "settings")
	inGit(t, home, "add", ".")
	inGit(t, home, "commit", "--quiet", "--message=mine")

	source := filepath.Join(home, "caches", "source")
	run := &realGit{make: func() { put(t, source, "", "bin/The Ether Times.app/app") }}
	b := &Builder{Repo: from, Dir: source, Beside: t.TempDir(), Env: gitEnv(), Run: run, Fs: afero.NewOsFs()}
	if _, err := b.Build(t.Context(), "main", commit); err != nil {
		t.Fatal(err)
	}
	if err := b.Fs.Remove(filepath.Join(source, ".git", "HEAD")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Build(t.Context(), "main", commit); err != nil {
		t.Fatalf("the build in a copy whose .git is broken: %v", err)
	}
	if mine, err := afero.ReadFile(b.Fs, filepath.Join(home, "settings")); err != nil || string(mine) != "mine" {
		t.Errorf("the person's own file above the copy is %q, %v", mine, err)
	}
	if ok, _ := afero.Exists(b.Fs, filepath.Join(home, "engine")); ok {
		t.Error("the app's code was checked out over the repository above the copy")
	}
}

// A build that was called off leaves the copy as it is: a fetch that
// failed because it was stopped says nothing about the copy.
func TestACalledOffBuildKeepsTheCopy(t *testing.T) {
	b, run, _ := builder(t)
	if _, err := b.Build(t.Context(), "main", commit); err != nil {
		t.Fatal(err)
	}
	if err := afero.WriteFile(b.Fs, filepath.Join(dir, ".git", "objects", "cut-short"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	run.ran = nil
	if _, err := b.Build(ctx, "main", commit); err == nil {
		t.Fatal("a build that failed and was called off made a build")
	}
	if slices.Contains(run.ran, dir+" git init --quiet") {
		t.Error("a build that was called off made the copy again")
	}
}

// The ref moved between the look and the fetch: the build is of the
// commit fetched, and says so.
func TestABuildSaysTheCommitItWasMadeFrom(t *testing.T) {
	b, run, _ := builder(t)
	run.moved = "9999999e5b7d9f0a1c2e4b6d8f0a2c4e6b8d0f1a"
	got, err := b.Build(t.Context(), "main", commit)
	if err != nil {
		t.Fatal(err)
	}
	if got.Commit != run.moved || got.Version != "0.4.0-main.9999999" {
		t.Errorf("built %+v, want the commit fetched", got)
	}
}

func TestABuildThatFailsSaysWhatTheProgramSaid(t *testing.T) {
	for program, said := range map[string]string{
		"git fetch": "fatal: unable to access 'https://github.com/': Could not resolve host: github.com\n",
		"make":      "src/lib/today.ts(214,7): error TS2322: Type 'string' is not assignable to type 'number'.\nmake: *** [interface] Error 2\n",
	} {
		b, run, _ := builder(t)
		run.fail, run.said = program, said
		_, err := b.Build(t.Context(), "pr-171", commit)
		if err == nil {
			t.Fatalf("%s failed and the build did not", program)
		}
		first := strings.SplitN(said, "\n", 2)[0]
		if !strings.Contains(err.Error(), first) {
			t.Errorf("%s: the error %q does not say %q", program, err, first)
		}
		if dirs, _ := afero.ReadDir(b.Fs, beside); len(dirs) != 0 {
			t.Errorf("%s: a failed build left %d folders beside the app", program, len(dirs))
		}
	}
}

func TestABuildIsOfACommitOnly(t *testing.T) {
	b, run, _ := builder(t)
	for _, bad := range []string{"", "3f2a9c1", "--upload-pack=x", strings.Repeat("g", 40)} {
		if _, err := b.Build(t.Context(), "main", bad); err == nil {
			t.Errorf("Build took %q as a commit", bad)
		}
	}
	if _, err := b.Build(t.Context(), "pr-1/../x", commit); err == nil {
		t.Error("Build took a channel that is none")
	}
	if len(run.ran) != 0 {
		t.Errorf("ran %q for nothing that is a build", run.ran)
	}
}

func TestLastIsTheLineThatSaysWhy(t *testing.T) {
	for out, want := range map[string]string{
		"":                             "",
		"one\ntwo\n":                   "two",
		"why\nmake: *** [app] Error 2": "why",
		"why\nmake[1]: Leaving\n\n":    "why",
		strings.Repeat("x", 400):       strings.Repeat("x", 300),
	} {
		if got := Last([]byte(out)); got != want {
			t.Errorf("Last(%q) = %q, want %q", out, got, want)
		}
	}
}

func TestToolsNamesTheFirstProgramMissing(t *testing.T) {
	b, _, _ := builder(t)
	for _, name := range []string{"git", "make", "go", "node"} {
		if err := afero.WriteFile(b.Fs, "/opt/homebrew/bin/"+name, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	err := b.Tools()
	if !errors.Is(err, ErrNoTools) || !strings.HasSuffix(err.Error(), ": npm") {
		t.Fatalf("Tools = %v, want npm missing", err)
	}
	if err := afero.WriteFile(b.Fs, "/usr/bin/npm", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := b.Tools(); err == nil {
		t.Error("a file that is no program was taken for npm")
	}
	if err := b.Fs.Chmod("/usr/bin/npm", 0o755); err != nil {
		t.Fatal(err)
	}
	// make builds llama-server with Homebrew's Python, and would start
	// Homebrew for it, so without it the build is not offered.
	if err := b.Tools(); !errors.Is(err, ErrNoTools) || !strings.Contains(err.Error(), "python3") {
		t.Fatalf("Tools = %v, want Homebrew's python3 missing", err)
	}
	if err := afero.WriteFile(b.Fs, "/opt/homebrew/bin/python3", nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := b.Tools(); err != nil {
		t.Errorf("Tools = %v with every program there", err)
	}
}

// What git ls-remote says is GitHub's answer, read by code made for it:
// whatever it holds, the commit read is a full commit of the ref asked
// for, or none, and nothing panics.
func FuzzRemoteCommit(f *testing.F) {
	f.Add([]byte("0123456789abcdef0123456789abcdef01234567\trefs/pull/7/head\n"), "refs/pull/7/head")
	f.Add([]byte("0123456789abcdef0123456789abcdef01234567\trefs/heads/main\r\n\n"), "refs/heads/main")
	f.Add([]byte("zz\trefs/heads/main\n\t\n"), "refs/heads/main")
	f.Fuzz(func(t *testing.T, out []byte, ref string) {
		commit, err := remoteCommit(out, ref)
		if err != nil {
			if commit != "" {
				t.Errorf("an answer that was refused gave %q", commit)
			}
			return
		}
		if !github.FullCommit.MatchString(commit) {
			t.Errorf("read %q, which is no full commit", commit)
		}
	})
}
