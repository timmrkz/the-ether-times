package tool

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/standin"
)

// A bundled app carries its own llama-server. Finding Homebrew's on the
// search path instead undoes the whole point of it: that one is another
// version, so what a customer runs is not what was tested.
//
// On the real disk: a tool is a program that is found on the disk and run.
func TestAToolBesideTheProgramWinsOverTheSearchPath(t *testing.T) {
	t.Parallel()
	// The shape of a real bundle, so the macOS branch is read on whatever
	// machine this runs on rather than only on a Mac.
	root := t.TempDir()
	macos := filepath.Join(root, "ethertimes.app", "Contents", "MacOS")
	resources := filepath.Join(root, "ethertimes.app", "Contents", "Resources")
	for _, dir := range []string{macos, resources} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put := func(dir, name string, mode os.FileMode) string {
		path := filepath.Join(dir, name)
		if err := standin.Write(path, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}

	t.Run("beside the program", func(t *testing.T) {
		want := put(macos, "llama-server", 0o755)
		if got := inFolder("darwin", macos, "llama-server"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("nothing there is nothing, not a guess", func(t *testing.T) {
		if got := inFolder("darwin", macos, "another"); got != "" {
			t.Errorf("invented %q", got)
		}
	})

	// A bundle puts what is not a program in Contents/Resources, so both
	// are looked at. This only holds inside a bundle, where the program is
	// in MacOS, which is what makes the pair meaningful.
	t.Run("Contents/Resources counts too", func(t *testing.T) {
		want := put(resources, "another", 0o755)
		if got := inFolder("darwin", macos, "another"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("Resources is not looked at outside a bundle", func(t *testing.T) {
		plain := t.TempDir()
		beside := filepath.Join(filepath.Dir(plain), "Resources")
		_ = os.MkdirAll(beside, 0o755)
		put(beside, "llama-server", 0o755)
		if got := inFolder("darwin", plain, "llama-server"); got != "" {
			t.Errorf("reached out of the folder for %q", got)
		}
	})

	// A file of the right name that cannot be run is worse than none,
	// because it hides the one on the search path that works.
	t.Run("a file that cannot be run is not a tool", func(t *testing.T) {
		dir := t.TempDir()
		put(dir, "llama-server", 0o644)
		if got := inFolder("darwin", dir, "llama-server"); got != "" {
			t.Errorf("took a file it cannot run: %q", got)
		}
	})

	t.Run("a folder of that name is not a tool", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "llama-server"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := inFolder("darwin", dir, "llama-server"); got != "" {
			t.Errorf("took a folder: %q", got)
		}
	})

	// Windows names it with the extension and has no executable bit.
	t.Run("windows adds the extension", func(t *testing.T) {
		dir := t.TempDir()
		want := put(dir, "llama-server.exe", 0o644)
		if got := inFolder("windows", dir, "llama-server"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		if got := inFolder("linux", dir, "llama-server"); got != "" {
			t.Errorf("linux took a .exe: %q", got)
		}
	})

	t.Run("no folder at all is not a failure", func(t *testing.T) {
		if got := inFolder("darwin", "", "llama-server"); got != "" {
			t.Errorf("got %q", got)
		}
	})
}

// env is an environment of a test's own, handed to a Finder in place of
// the process's, so the test runs beside the others.
func env(pairs ...string) func(string) string {
	return func(name string) string {
		for i := 0; i+1 < len(pairs); i += 2 {
			if pairs[i] == name {
				return pairs[i+1]
			}
		}
		return ""
	}
}

// The order: what was named, then what is beside the program, and nothing
// else.
func TestTheEnvironmentAlwaysWins(t *testing.T) {
	t.Parallel()
	t.Run("a named tool is taken as it stands", func(t *testing.T) {
		t.Parallel()
		f := &Finder{named: env("ETHERTIMES_LLAMA_SERVER", "/somewhere/else/llama-server")}
		if got := f.Path("ETHERTIMES_LLAMA_SERVER", "llama-server"); got != "/somewhere/else/llama-server" {
			t.Errorf("got %q", got)
		}
	})

	// Nothing named and nothing beside the program, so there is no
	// server, whatever the search path holds. It used to be left to the
	// search path, which ran whichever llama-server was first on it.
	t.Run("otherwise nothing, never the search path", func(t *testing.T) {
		t.Parallel()
		f := &Finder{named: env()}
		if got := f.Path("ETHERTIMES_LLAMA_SERVER", "llama-server"); got != "" {
			t.Errorf("got %q from somewhere other than beside the program", got)
		}
		if _, err := f.Find("ETHERTIMES_LLAMA_SERVER", "llama-server"); err == nil {
			t.Error("no server, and no reason given")
		}
	})
}

// The app as it ships takes no program and no model from the
// environment, see named: the tests and the command line do.
func TestTheShippedAppTakesNothingFromTheEnvironment(t *testing.T) {
	t.Parallel()
	given := env("ETHERTIMES_LLAMA_SERVER", "/somewhere/else/llama-server")
	if got := namedWhen(true, given, "ETHERTIMES_LLAMA_SERVER"); got != "" {
		t.Errorf("the shipped app took %q from the environment", got)
	}
	if got := namedWhen(false, given, "ETHERTIMES_LLAMA_SERVER"); got != "/somewhere/else/llama-server" {
		t.Errorf("the tests and the command line got %q", got)
	}
	if shipped {
		t.Error("the tests are built as the shipped app")
	}
}

// A tool beside the program is run only once it is checked to be the file
// the program was built with: the SHA-256 make builds in, see sums. One
// with no sum built in, or one that does not match, is not run, and one
// changed after it was checked is checked again.
//
// On the real disk: a tool is a program that is found on the disk and run.
func TestAToolBesideTheProgramIsCheckedBeforeItRuns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	server := filepath.Join(dir, "llama-server")
	if err := standin.Write(server, []byte("#!/bin/sh\necho the real one\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("#!/bin/sh\necho the real one\n"))

	none := &Finder{dir: dir, named: env()}
	if _, err := none.Find("ETHERTIMES_LLAMA_SERVER", "llama-server"); err == nil {
		t.Error("ran a tool no sum was built in for")
	}

	f := &Finder{sums: "another=00,llama-server=" + hex.EncodeToString(sum[:]), dir: dir, named: env()}
	got, err := f.Find("ETHERTIMES_LLAMA_SERVER", "llama-server")
	if err != nil || got != server {
		t.Fatalf("the right file was refused: %q, %v", got, err)
	}

	// The same name, other bytes, a moment later: what somebody who put
	// their own file there would leave.
	later := time.Now().Add(2 * time.Second) //nolint:forbidigo // the disk gives a file its time by the real clock
	if err := standin.Write(server, []byte("#!/bin/sh\necho somebody else\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(server, later, later)
	if _, err := f.Find("ETHERTIMES_LLAMA_SERVER", "llama-server"); err == nil {
		t.Error("ran a tool that changed after it was checked")
	} else if !strings.Contains(err.Error(), "not the one this program was built with") {
		t.Errorf("refused for another reason: %v", err)
	}

	// Named in the environment, it is somebody's own choice and is taken.
	f.named = env("ETHERTIMES_LLAMA_SERVER", server)
	if got, err := f.Find("ETHERTIMES_LLAMA_SERVER", "llama-server"); err != nil || got != server {
		t.Errorf("a tool named in the environment was refused: %q, %v", got, err)
	}
}

// The SHA-256 of the tool beside the program is the sum it was checked
// against, and the file is not read for it again: the
// sum is what a report says of the tool. Any other file, one the
// environment named, is read.
//
// On the real disk: a tool is a program that is found on the disk.
func TestTheSumOfACheckedToolIsNotReadAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	server := filepath.Join(dir, "llama-server")
	body := []byte("#!/bin/sh\necho the real one\n")
	if err := standin.Write(server, body, 0o755); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	want := hex.EncodeToString(sum[:])
	f := &Finder{sums: "llama-server=" + want, dir: dir, named: env()}
	if got, err := f.SHA256(server, "llama-server"); err != nil || got != want {
		t.Fatalf("the checked tool's sum is %q, %v, want %q", got, err, want)
	}
	// Other bytes of the same size and time: a file read again would say
	// so, the sum it was checked against does not.
	info, err := os.Stat(server)
	if err != nil {
		t.Fatal(err)
	}
	if err := standin.Write(server, []byte("#!/bin/sh\necho the late one\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(server, info.ModTime(), info.ModTime())
	if got, _ := f.SHA256(server, "llama-server"); got != want {
		t.Errorf("the checked tool was read again, its sum is %q", got)
	}

	named := filepath.Join(t.TempDir(), "llama-server")
	own := []byte("#!/bin/sh\necho somebody's own\n")
	if err := standin.Write(named, own, 0o755); err != nil {
		t.Fatal(err)
	}
	ownSum := sha256.Sum256(own)
	if got, err := f.SHA256(named, "llama-server"); err != nil || got != hex.EncodeToString(ownSum[:]) {
		t.Errorf("a tool named elsewhere has the sum %q, %v, want its own %x", got, err, ownSum)
	}
}

// What the settings say about each tool: the version it says it is,
// as each of them says it.
func TestAToolSaysItsVersion(t *testing.T) {
	t.Parallel()
	for out, want := range map[string]string{
		"0.00.001 I srv init\nversion: 0.4.1-dev (build 11105, commit 348f853)\nbuilt with": "b11105",
		"version: 0.4.1": "0.4.1",
		"nothing at all": "",
	} {
		if got := parseVersion(out); got != want {
			t.Errorf("%q read as %q, want %q", out, got, want)
		}
	}
}

// The settings read a tool again whenever they look, and say whether it is
// the file the program was built with: a tool changed since it was last
// run is caught by the look, not only by the next run.
//
// On the real disk: a tool is a program that is found on the disk and run.
func TestInspectingAToolReadsItAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	server := filepath.Join(dir, "llama-server")
	body := []byte("#!/bin/sh\necho 'version: 0.4.1 (build 11105, commit 348f853)'\n")
	if err := standin.Write(server, body, 0o755); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	f := &Finder{sums: "llama-server=" + hex.EncodeToString(sum[:]), dir: dir, named: env()}

	s := f.Inspect(t.Context(), "ETHERTIMES_LLAMA_SERVER", "llama-server")
	if !s.Checked || s.Err != nil || s.SHA256 != hex.EncodeToString(sum[:]) || s.Version != "b11105" {
		t.Fatalf("the right file read as %+v", s)
	}
	// Changed in place with the same size and time, which a stamp alone
	// would not see. The look reads it again.
	info, _ := os.Stat(server)
	other := []byte("#!/bin/sh\necho 'version: 0.4.1 (build 66666, commit 348f853)'\n")
	if err := standin.Write(server, other, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(server, info.ModTime(), info.ModTime())
	s = f.Inspect(t.Context(), "ETHERTIMES_LLAMA_SERVER", "llama-server")
	if s.Checked || s.Err == nil || s.Version != "" {
		t.Errorf("a changed file read as %+v", s)
	}
}
