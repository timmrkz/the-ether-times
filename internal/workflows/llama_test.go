package workflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/standin"
)

// llamaScript builds the llama-server the app ships.
const llamaScript = "scripts/build-llama.sh"

// A comment changed in build-llama.sh changes nothing it builds, so it is
// no other recipe. Six merges reached main on 23 December 2026 and none
// the app, since a pull request had changed two lines of its comments and
// every build compiled llama.cpp again. A changed line of the script is
// another recipe, or a raised pin would ship the old llama-server.
//
// On the real disk: the shell runs the script and reads it.
func TestAChangedCommentIsNoOtherLlamaServer(t *testing.T) {
	t.Parallel()
	script, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(llamaScript)))
	if err != nil {
		t.Fatal(err)
	}
	recipe := func(text string) string {
		t.Helper()
		dir := t.TempDir()
		path := filepath.Join(dir, "build-llama.sh")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), "sh", path, "--recipe")
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("--recipe: %v", err)
		}
		if left, _ := os.ReadDir(dir); len(left) != 1 {
			t.Errorf("--recipe left %d files beside the script, it builds nothing", len(left)-1)
		}
		return strings.TrimSpace(string(out))
	}
	changed := func(from, to string) string {
		t.Helper()
		if !strings.Contains(string(script), from) {
			t.Fatalf("%s has no %q, so this test proves nothing", llamaScript, from)
		}
		return strings.Replace(string(script), from, to, 1)
	}
	now := recipe(string(script))
	if now == "" {
		t.Fatal("--recipe printed nothing")
	}
	for what, text := range map[string]string{
		"a comment more":           changed("set -e\n", "# Stops at the first error.\nset -e\n"),
		"a comment more, indented": changed("\texport MACOSX", "\t# For clang.\n\texport MACOSX"),
		"a comment in other words": changed("# runs on.", "# is run on."),
		"an empty line more":       changed("set -e\n", "set -e\n\n"),
	} {
		if got := recipe(text); got != now {
			t.Errorf("%s made another recipe, so every build compiles llama.cpp again", what)
		}
	}
	for what, text := range map[string]string{
		"another version": changed("LLAMA_VERSION=b", "LLAMA_VERSION=c"),
		"another flag":    changed("-DGGML_NATIVE=OFF", "-DGGML_NATIVE=ON"),
	} {
		if got := recipe(text); got == now {
			t.Errorf("%s is the same recipe, so the old llama-server would ship", what)
		}
	}
}

// CI's cache of llama-server is keyed on that recipe, and kept the moment
// it is built. Kept at the job's end, as actions/cache does, it is lost
// with a build the next push cancels while the app is built. One
// cancelled while llama-server still compiles keeps nothing either way.
func TestLlamaServerIsKeptAsSoonAsItIsBuilt(t *testing.T) {
	t.Parallel()
	steps := localAction(t)("./.github/actions/prepare")
	built := slices.IndexFunc(steps, func(s cacheStep) bool { return strings.Contains(s.Run, "sh "+llamaScript+" .build/llama") })
	if built < 0 || built+1 >= len(steps) {
		t.Fatalf("no step of prepare builds llama-server and another follows, in %d steps", len(steps))
	}
	if after := steps[built+1]; !strings.HasPrefix(after.Uses, "actions/cache/save@") ||
		after.With["path"] != ".build/llama" || after.With["key"] != "${{ steps.llama.outputs.cache-primary-key }}" {
		t.Errorf("the step after llama-server is built is %+v, want it kept in the cache under the key it was looked for", after)
	}
	restored := slices.IndexFunc(steps, func(s cacheStep) bool { return s.With["path"] == ".build/llama" })
	if key, _ := steps[restored].With["key"].(string); !strings.HasPrefix(steps[restored].Uses, "actions/cache/restore@") ||
		!strings.Contains(key, "${{ steps.recipe.outputs.llama }}") || strings.Contains(key, "hashFiles") {
		t.Errorf("llama-server is looked for by %+v, want by the recipe of %s", steps[restored], llamaScript)
	}
}

// A llama-server that did not build is built by the next make. The script
// remembered the failure and tried no more, until somebody ran make llama.
// Nobody can in the copy Build on this Mac builds from, so one lost
// connection stopped every later build there.
//
// On the real disk: the shell runs scripts/tools.sh, as make does.
func TestALlamaServerThatDidNotBuildIsTriedAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	tools, err := os.ReadFile(filepath.Join("..", "..", "scripts", "tools.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"scripts", "path"} {
		if err := os.Mkdir(filepath.Join(dir, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{
		"scripts/tools.sh":       string(tools),
		"scripts/build-tools.sh": "shift\nexec \"$@\"\n",
		// Each build is a line in tried, and works once online is there.
		"scripts/build-llama.sh": "[ \"$1\" != --recipe ] || { echo 1; exit 0; }\necho try >>tried\n[ -e online ] || { echo 'Could not resolve host: github.com'; exit 1; }\n" +
			"mkdir -p \"$1/bin\"\ncp path/go \"$1/bin/llama-server\"\n",
		// A Mac with everything tools.sh looks for, whatever this runs on.
		"path/uname": "#!/bin/sh\necho Darwin\n",
		"path/go":    "#!/bin/sh\n", "path/npm": "#!/bin/sh\n",
		"path/brew": "#!/bin/sh\n", "path/xcode-select": "#!/bin/sh\n",
	} {
		if err := standin.Write(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// makes runs what make runs before every build, and says whether it
	// let the build go on and how often llama-server was built by then.
	makes := func() (ok bool, tried int, said string) {
		cmd := exec.CommandContext(t.Context(), "sh", "scripts/tools.sh", ".build/llama")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+filepath.Join(dir, "path")+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		lines, _ := os.ReadFile(filepath.Join(dir, "tried"))
		return err == nil, strings.Count(string(lines), "\n"), string(out)
	}
	if ok, tried, said := makes(); ok || tried != 1 {
		t.Fatalf("offline: went on %v after %d tries, want a stop after 1: %s", ok, tried, said)
	}
	if err := os.WriteFile(filepath.Join(dir, "online"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, tried, said := makes(); !ok || tried != 2 {
		t.Errorf("online again: went on %v after %d tries, want a second try that works: %s", ok, tried, said)
	}
	if ok, tried, said := makes(); !ok || tried != 2 {
		t.Errorf("once built: went on %v after %d tries, want no third: %s", ok, tried, said)
	}
	// The script in other words is the same recipe, 1 as before.
	script := filepath.Join(dir, "scripts", "build-llama.sh")
	text, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	if err := standin.Write(script, append(text, "# A comment more.\n"...), 0o700); err != nil {
		t.Fatal(err)
	}
	if ok, tried, said := makes(); !ok || tried != 2 {
		t.Errorf("after a changed comment: went on %v after %d tries, want no third: %s", ok, tried, said)
	}
}
