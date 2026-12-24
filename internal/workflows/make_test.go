package workflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// make interface fails without npm and says what is missing. It ended
// well there and printed nothing, so make test looked green on a machine
// where no type check, no test and no lint of the interface had run.
//
// On the real disk: make reads the repository's own Makefile.
func TestTheInterfaceIsNotPassedWithoutNpm(t *testing.T) {
	t.Parallel()
	cmd := exec.CommandContext(t.Context(), "make", "--no-print-directory", "interface", "NPM=no-such-npm")
	cmd.Dir = filepath.Join("..", "..")
	// make lint runs this test, and hands its own flags on to a make in it.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "MAKEFLAGS=") || strings.HasPrefix(v, "MFLAGS=")
	})
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.HasPrefix(string(out), "missing  npm") {
		t.Errorf("make interface with no npm ended with %v and said %q, want it to fail and say npm is missing", err, out)
	}
}

// A copy of the code that was built before, as Build on this Mac keeps
// one, builds the interface again when a commit changes any file it is
// made from, the lock file alone too. That one was left out, so a security
// fix in a package another package brings changed nothing in the app, and
// the app said it was the new commit.
//
// On the real disk: make goes by the times of the files.
func TestTheInterfaceIsBuiltAgainForItsLockFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	makefile, err := os.ReadFile(filepath.Join("..", "..", "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	const packages, built = "frontend/node_modules/.package-lock.json", "cmd/ethertimes-app/dist/app/index.html"
	fetched := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	put := func(name string, content []byte, at time.Time) {
		t.Helper()
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, content, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, at, at); err != nil {
			t.Fatal(err)
		}
	}
	put("Makefile", makefile, fetched)
	sources := []string{"frontend/src/App.svelte", "frontend/index.html", "frontend/package.json", "frontend/package-lock.json",
		"frontend/.npmrc", "frontend/vite.config.ts", "frontend/svelte.config.js", "frontend/tsconfig.json"}
	for _, name := range sources {
		put(name, nil, fetched)
	}
	put(packages, nil, fetched.Add(time.Minute))
	put(built, nil, fetched.Add(2*time.Minute))
	// What make would run for the target, without running it.
	wouldRun := func(target string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "make", "--no-print-directory", "-n", target)
		cmd.Dir = dir
		cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
			return strings.HasPrefix(v, "MAKEFLAGS=") || strings.HasPrefix(v, "MFLAGS=")
		})
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("make -n %s: %v\n%s", target, err, out)
		}
		return string(out)
	}
	const builds, installs = "Building the interface", "Installing the interface packages"
	if out := wouldRun(built); strings.Contains(out, builds) {
		t.Fatalf("with nothing changed make builds the interface again:\n%s", out)
	}
	for _, name := range sources {
		put(name, nil, fetched.Add(time.Hour))
		if out := wouldRun(built); !strings.Contains(out, builds) {
			t.Errorf("a commit that changes %s leaves the interface as it was, make says:\n%s", name, out)
		}
		installed := strings.Contains(wouldRun(packages), installs)
		if want := name == "frontend/package-lock.json" || name == "frontend/.npmrc"; installed != want {
			t.Errorf("a commit that changes %s installs the packages: %v, want %v", name, installed, want)
		}
		put(name, nil, fetched)
	}
}
