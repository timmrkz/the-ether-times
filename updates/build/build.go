// Package build makes a build of the app on the Mac it runs on, from a
// channel's newest commit, for the mode of Updates that builds rather than
// downloads. It knows git, make and a folder, and nothing of the app, the
// page or Wails' updater: the app asks it for the newest commit of a
// channel and for a build of it, and puts that build in place the way it
// puts a downloaded one. See docs/UPDATES.md, Built on this Mac, and
// docs/decisions/2026-12-17-a-build-made-on-the-mac.md.
//
// The copy of the code it builds from is a folder of its own that can
// always be fetched again, in the user's caches, so a report or a backup
// of the app's folder never carries it. Every build fetches one commit
// into it, shallow, and checks it out over what was there, so what make
// built before, the interface's packages, llama-server and Go's cache,
// is built again only where it changed.
//
// A build here never passes through the update key. It is trusted because
// this Mac made it, from a commit git fetched over HTTPS from the
// repository. Which pull requests are open and this repository's own,
// GitHub's API says, see github.Pull, and the app asks before it builds one.
package build

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/spf13/afero"

	"ethertimes/internal/appbuild"
	"ethertimes/updates"
	"ethertimes/updates/github"
)

// Runner starts a program in a folder with the environment given, and
// returns what it wrote to its output and its errors together. The app
// starts real programs, a test answers from a table.
type Runner interface {
	Run(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error)
}

// Steps a build goes through, in order, which Builder.Step is told as each
// starts, so the page says what is happening.
const (
	StepFetch = "fetch"
	StepMake  = "make"
	StepStage = "stage"
)

// StagePrefix starts the name of every folder a build is staged in, beside
// the app. The step that puts a build in place takes only a folder named
// so, or one Wails' updater unpacked.
const StagePrefix = "ethertimes-build-"

// Builder builds the app from a channel's newest commit.
type Builder struct {
	// Repo is the repository's address, updates.Repository in the app.
	Repo string
	// Dir is the copy of the code, made on the first build.
	Dir string
	// Beside is the folder a build is staged in, the one the app is in,
	// so it goes in by a rename.
	Beside string
	// Env is the environment git and make run with, the app's own with
	// the folders Homebrew and Go put their programs in, which an app
	// opened from Finder does not have.
	Env []string
	Run Runner
	Fs  afero.Fs
	// Step is told each step as it starts. Nil tells nobody.
	Step func(step string)

	// One build at a time in the copy: a build that was stopped can take
	// a moment to end, and the next must not fetch under it.
	mu sync.Mutex
}

// Built is a build made here, staged beside the app.
type Built struct {
	// App is the staged bundle, in a folder of its own named StagePrefix
	// and more.
	App     string
	Version string
	Commit  string
}

// DownloadedPath is where the build is staged, the way Wails' updater
// names the build it holds, so the app holds either the same way.
func (b Built) DownloadedPath() string { return b.App }

// Ref is the git ref a channel's newest commit is at: main's branch, or
// the head GitHub keeps for every pull request. A pull request from a fork
// has one too, so the app builds a pull request only once GitHub's API
// says its branch is in this repository, see github.Pull.
func Ref(channel string) (string, error) {
	if !updates.ValidChannel(channel) {
		return "", fmt.Errorf("%q is not a channel", channel)
	}
	if channel == "main" {
		return "refs/heads/main", nil
	}
	return "refs/pull/" + strings.TrimPrefix(channel, "pr-") + "/head", nil
}

// Newest asks the repository for the commit a channel's ref is at. One
// small answer from GitHub's git server, which answers while Actions and
// its API do not.
func (b *Builder) Newest(ctx context.Context, channel string) (string, error) {
	ref, err := Ref(channel)
	if err != nil {
		return "", err
	}
	out, err := b.Run.Run(ctx, "", b.Env, b.program("git"), "ls-remote", b.Repo, ref)
	if err != nil {
		return "", fmt.Errorf("git could not ask GitHub for the newest commit: %w: %s", err, Last(out))
	}
	return remoteCommit(out, ref)
}

// remoteCommit reads the commit of ref from what git ls-remote said, which
// GitHub's answer is: a line of a commit, a tab and a ref, for each ref.
func remoteCommit(out []byte, ref string) (string, error) {
	for line := range strings.SplitSeq(string(out), "\n") {
		commit, name, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if ok && name == ref && github.FullCommit.MatchString(commit) {
			return commit, nil
		}
	}
	return "", fmt.Errorf("GitHub has no %s", ref)
}

// Build fetches the commit a channel's ref is at into the copy, builds the
// app from it with make, and stages the bundle beside the app. commit is
// the one Newest found: should the ref have moved on since, the build is
// of the commit fetched, and Built says which.
func (b *Builder) Build(ctx context.Context, channel, commit string) (Built, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ref, err := Ref(channel)
	if err != nil {
		return Built{}, err
	}
	if !github.FullCommit.MatchString(commit) {
		return Built{}, fmt.Errorf("%q is not a commit", commit)
	}
	b.step(StepFetch)
	got, err := b.fetch(ctx, ref)
	if err != nil {
		return Built{}, err
	}
	doc, err := afero.ReadFile(b.Fs, filepath.Join(b.Dir, "engine", "doc.go"))
	if err != nil {
		return Built{}, fmt.Errorf("the commit has no engine/doc.go: %w", err)
	}
	engine, err := appbuild.EngineVersion(doc)
	if err != nil {
		return Built{}, err
	}
	version := updates.VersionOf(engine, channel, got)

	b.step(StepMake)
	// The same version, channel and commit builds.yml stamps, so GitHub's
	// build of this commit, when it comes, is the one running and is not
	// downloaded. BUILD_HERE says the build was made here. make's own
	// install step stays on, since it is also what builds llama-server
	// in the copy the first time: with INSTALL=0 the first build stopped
	// on llama-server missing, found by Tim on 17 December 2026. It
	// starts Homebrew only for Go, Node or Python missing, which Tools
	// checks first, so here it never does.
	out, err := b.Run.Run(ctx, b.Dir, b.Env, b.program("make"), "app",
		"BUILD_VERSION="+version, "BUILD_CHANNEL="+channel, "BUILD_COMMIT="+got, "BUILD_HERE=1")
	if err != nil {
		return Built{}, fmt.Errorf("make stopped: %w: %s", err, Last(out))
	}

	b.step(StepStage)
	app, err := b.stage(ctx)
	if err != nil {
		return Built{}, err
	}
	return Built{App: app, Version: version, Commit: got}, nil
}

// fetch brings the ref's commit into the copy and checks it out over what
// was there, and says which commit that is. The copy is made on the first
// build: an empty repository, since one commit at a time is all a build
// needs. When git fails in a copy made before, and the build was not
// called off, the copy's .git is made again and the commit fetched once
// more. Whatever git left there that stops it, a lock clearLocks did not
// know of or a file a power cut cut short, then never stops every build
// after, as a lock did on Tim's Mac on 19 December 2026. What make built
// stays, so it costs one shallow fetch.
func (b *Builder) fetch(ctx context.Context, ref string) (string, error) {
	gitDir := filepath.Join(b.Dir, ".git")
	made, _ := afero.DirExists(b.Fs, gitDir)
	got, err := b.fetchInto(ctx, ref, made)
	if err == nil || !made || ctx.Err() != nil {
		return got, err
	}
	if rmErr := b.Fs.RemoveAll(gitDir); rmErr != nil {
		return "", err
	}
	return b.fetchInto(ctx, ref, false)
}

// fetchInto is one try of fetch, in the copy made before when made says
// so, or in one it makes.
func (b *Builder) fetchInto(ctx context.Context, ref string, made bool) (string, error) {
	// Git works in the copy's own .git and nowhere else. When that one is
	// broken, git looks for one in the folders above, and a home folder
	// kept in git would be checked out over and cleaned in its place.
	env := append(slices.Clone(b.Env), "GIT_CEILING_DIRECTORIES="+filepath.Dir(b.Dir))
	git := func(args ...string) ([]byte, error) {
		return b.Run.Run(ctx, b.Dir, env, b.program("git"), args...)
	}
	if made {
		if err := b.clearLocks(); err != nil {
			return "", err
		}
	} else {
		if err := b.Fs.MkdirAll(b.Dir, 0o700); err != nil {
			return "", fmt.Errorf("the copy of the code could not be made: %w", err)
		}
		if out, err := git("init", "--quiet"); err != nil {
			return "", fmt.Errorf("the copy of the code could not be made: %w: %s", err, Last(out))
		}
	}
	// A fetch now and then tidies the copy with git gc, which by itself
	// goes on in the background, out of the build's process group and
	// past the end of the fetch, holding its locks. In the foreground it
	// ends with the fetch, or is stopped with the build.
	if out, err := git("-c", "gc.autoDetach=false", "-c", "maintenance.autoDetach=false",
		"fetch", "--quiet", "--no-tags", "--depth=1", b.Repo, ref); err != nil {
		return "", fmt.Errorf("git could not fetch the commit: %w: %s", err, Last(out))
	}
	if out, err := git("checkout", "--quiet", "--force", "--detach", "FETCH_HEAD"); err != nil {
		return "", fmt.Errorf("git could not check out the commit: %w: %s", err, Last(out))
	}
	// Checking out removes only files git knows of, and a .git made again
	// knows of none. A file of an earlier commit that this one does not
	// have then stayed for good, and Go compiled it: after one lost
	// connection every build stopped, or was not of the commit it said.
	// So every file that is not the commit's goes, on every build, which
	// mends a copy that holds such files already too. What make built
	// stays, since .gitignore names it: -x is what would take it, and the
	// second f is for a folder with a .git of its own.
	if out, err := git("clean", "-ffd", "--quiet"); err != nil {
		return "", fmt.Errorf("git could not clear the files of an earlier commit: %w: %s", err, Last(out))
	}
	out, err := git("rev-parse", "HEAD")
	got := string(bytes.TrimSpace(out))
	if err != nil || !github.FullCommit.MatchString(got) {
		return "", fmt.Errorf("git did not say which commit it checked out: %v: %s", err, Last(out))
	}
	return got, nil
}

// clearLocks removes every lock a git that ended halfway left in the
// copy. Git takes a lock by making a file named for what it changes with
// .lock after, index.lock or shallow.lock, and stops on one that is there,
// whoever left it. A build that is stopped kills its git, and the lock it
// held stays: every build after stopped on it, Retry too. Every git in
// the copy runs under mu, which is held here, gc included, see fetchInto,
// and one that was stopped was killed and runs not one more step of its
// own. So no git of this app holds a lock found here, but for one case: a
// git the app started before it crashed goes on by itself for the seconds
// its fetch still takes. Only files in .git are git's locks: a lock among
// the code checked out is the code's own.
func (b *Builder) clearLocks() error {
	root := filepath.Join(b.Dir, ".git")
	var stale []string
	err := afero.Walk(b.Fs, root, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() && strings.HasSuffix(info.Name(), ".lock") {
			stale = append(stale, path)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("the copy of the code could not be read: %w", err)
	}
	for _, path := range stale {
		if err := b.Fs.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("a lock git left in the copy of the code could not be removed: %w", err)
		}
	}
	return nil
}

// stage moves the bundle make built into a folder of its own beside the
// app. A rename when the two are on one volume, ditto when they are not,
// which keeps the links and modes a bundle needs.
func (b *Builder) stage(ctx context.Context) (string, error) {
	built := filepath.Join(b.Dir, "bin", appbuild.AppName)
	if ok, _ := afero.DirExists(b.Fs, built); !ok {
		return "", fmt.Errorf("make built no %s", appbuild.AppName)
	}
	dir, err := afero.TempDir(b.Fs, b.Beside, StagePrefix)
	if err != nil {
		return "", fmt.Errorf("there is no room beside the app for the build: %w", err)
	}
	app := filepath.Join(dir, appbuild.AppName)
	if err := b.Fs.Rename(built, app); err == nil {
		return app, nil
	}
	if out, err := b.Run.Run(ctx, "", b.Env, b.program("ditto"), built, app); err != nil {
		_ = b.Fs.RemoveAll(dir)
		return "", fmt.Errorf("the build could not be put beside the app: %w: %s", err, Last(out))
	}
	return app, nil
}

func (b *Builder) step(s string) {
	if b.Step != nil {
		b.Step(s)
	}
}

// Last is the last line a program wrote that says something, which is
// where make and git say what went wrong, cut to a length a page shows.
func Last(out []byte) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		// make's own last words only say that a target failed, and the
		// reason is the line before them.
		if line == "" || strings.HasPrefix(line, "make: ***") || strings.HasPrefix(line, "make[") {
			continue
		}
		if len(line) > 300 {
			line = line[:300]
		}
		return line
	}
	return ""
}

// ErrNoTools is what Tools says when a program the build needs is not on
// this Mac.
var ErrNoTools = errors.New("a program the build needs is missing")

// Tools says whether the programs a build runs are on the path of the
// builder's environment: git, make, Go and Node with npm, and Homebrew's
// Python, which building llama-server needs. They are what
// scripts/tools.sh would otherwise install with Homebrew, so with them
// there make never starts it. Xcode's command line tools are the app's
// own question, since on a Mac git and make are stubs that only offer to
// install them when they are not there.
func (b *Builder) Tools() error {
	for _, name := range []string{"git", "make", "go", "node", "npm"} {
		if b.find(name) == "" {
			return fmt.Errorf("%w: %s", ErrNoTools, name)
		}
	}
	// The same test as scripts/tools.sh: the Python macOS brings is too
	// old, so only Homebrew's counts.
	for _, python := range brewPython {
		if b.runnable(python) {
			return nil
		}
	}
	return fmt.Errorf("%w: Homebrew's python3", ErrNoTools)
}

// brewPython is where Homebrew puts python3, on Apple silicon and on
// Intel, the two places scripts/tools.sh looks.
var brewPython = []string{"/opt/homebrew/bin/python3", "/usr/local/bin/python3"}

// program is the program of that name a build starts: the one Tools found
// on the path of Env, or the name itself, which the system then looks for.
// A bare name was looked for on the app's own path, which from Finder is
// not the one Tools checked.
func (b *Builder) program(name string) string {
	if found := b.find(name); found != "" {
		return found
	}
	return name
}

// find is where a program of that name is in the folders of the path of
// Env, the way exec.LookPath looks, but in that path rather than the
// app's own. Empty when there is none.
func (b *Builder) find(name string) string {
	path := ""
	for _, kv := range b.Env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		if full := filepath.Join(dir, name); b.runnable(full) {
			return full
		}
	}
	return ""
}

// runnable says whether path is a file that may be run.
func (b *Builder) runnable(path string) bool {
	fi, err := b.Fs.Stat(path)
	return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
}
