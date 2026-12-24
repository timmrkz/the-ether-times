package workflows

import (
	"fmt"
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

// CI's cache of llama-server is keyed on that recipe, and on nothing that
// a comment changes.
func TestTheCacheOfLlamaServerIsKeyedOnItsRecipe(t *testing.T) {
	t.Parallel()
	steps := localAction(t)(llamaAction)
	kept := 0
	for _, s := range steps {
		if s.With["path"] != ".build/llama" {
			continue
		}
		kept++
		// The step that only looks and the one that keeps it ask for the
		// same thing, or a build would never find what was kept for it.
		if key := s.With["key"]; key != "${{ steps.key.outputs.key }}" {
			t.Errorf("llama-server is kept under %q, want the key made of the recipe of %s", key, llamaScript)
		}
	}
	if kept != 2 {
		t.Fatalf("%d steps of %s name .build/llama, want one that looks and one that keeps it", kept, llamaAction)
	}
	made := slices.IndexFunc(steps, func(s cacheStep) bool { return strings.Contains(s.Run, "sh "+llamaScript+" --recipe") })
	if made < 0 || !strings.Contains(steps[made].Run, "key=llama-$OS-$ARCH-$recipe") {
		t.Errorf("no step of %s makes the key of the recipe %s prints", llamaAction, llamaScript)
	}
}

// llamaAction brings the llama-server the app ships, or looks for it.
const llamaAction = "./.github/actions/llama"

// The Mac build of a pull request that compiled llama-server ended 4 s
// before its limit on 23 December 2026, and one cut off keeps nothing, so
// the next compiles it again. So llama-server is built and kept in a job
// of its own, which no newer push stops, and the app waits for it. It
// takes a Mac only when the cache has none, or every push would take one
// more.
//
// On the real disk: what is read is the repository's own workflows.
func TestLlamaServerIsKeptBeforeTheAppIsBuilt(t *testing.T) {
	t.Parallel()
	type step struct {
		cacheStep `yaml:",inline"`
		ID        string `yaml:"id"`
	}
	var wf struct {
		Env  map[string]string `yaml:"env"`
		Jobs map[string]struct {
			Needs       any               `yaml:"needs"`
			If          string            `yaml:"if"`
			Outputs     map[string]string `yaml:"outputs"`
			Concurrency struct {
				Group  string `yaml:"group"`
				Cancel any    `yaml:"cancel-in-progress"`
			} `yaml:"concurrency"`
			Steps []step `yaml:"steps"`
		} `yaml:"jobs"`
	}
	readYAML(t, filepath.Join("..", "..", ".github", "workflows", "builds.yml"), &wf)
	which, llama, still, build := wf.Jobs["which"], wf.Jobs["llama"], wf.Jobs["still"], wf.Jobs["build"]

	if len(which.Steps) < 2 || which.Steps[1].Uses != llamaAction {
		t.Fatal("the job which does not look for llama-server right after the checkout")
	}
	look := which.Steps[1]
	if look.With["look"] != true || look.With["os"] != "macOS" {
		t.Errorf("the job which takes llama-server with %v, want it only to look for the Mac's", look.With)
	}
	if want := "${{ steps." + look.ID + ".outputs.there }}"; which.Outputs["llama"] != want {
		t.Errorf("the job which says %q of llama-server, want %q", which.Outputs["llama"], want)
	}

	if want := "needs.which.outputs.build == 'true' && needs.which.outputs.llama != 'true'"; llama.If != want {
		t.Errorf("the job llama runs if %q, want %q", llama.If, want)
	}
	if llama.Concurrency.Cancel != false || !strings.Contains(llama.Concurrency.Group, "github.ref") {
		t.Errorf("the job llama is in the group %q with cancel-in-progress %v, so a newer push of its branch does not wait for what it keeps", llama.Concurrency.Group, llama.Concurrency.Cancel)
	}
	if len(llama.Steps) != 2 || llama.Steps[1].Uses != llamaAction {
		t.Fatalf("the job llama does more than check out and build llama-server, so more can cut it off, in %d steps", len(llama.Steps))
	}

	// An older push that waited for llama-server would stop the build of a
	// newer one, so it asks again whether it is still to be built.
	if needs := fmt.Sprint(still.Needs); needs != "[which llama]" || still.If != "" {
		t.Errorf("the job still runs after %s if %q, want it only once llama built llama-server", needs, still.If)
	}
	plan := func(steps []step) string {
		for _, s := range steps {
			if strings.HasPrefix(s.Run, "ethertimes-release build-plan ") {
				return fmt.Sprint(s.ID, ": ", s.Run, " with ", s.Env)
			}
		}
		return ""
	}
	if asked := plan(which.Steps); asked == "" || plan(still.Steps) != asked {
		t.Errorf("the job still asks %q, want what which asks, %q", plan(still.Steps), asked)
	}
	if which.Outputs["build"] == "" || still.Outputs["build"] != which.Outputs["build"] {
		t.Errorf("the job still says %q, want what which says, %q", still.Outputs["build"], which.Outputs["build"])
	}

	if needs := fmt.Sprint(build.Needs); needs != "[which llama still]" {
		t.Errorf("the app is built after %s, want it after which, llama and still", needs)
	}
	if want := "!cancelled() && needs.which.outputs.build == 'true' && (needs.which.outputs.llama == 'true' || needs.still.outputs.build == 'true')"; build.If != want {
		t.Errorf("the app is built if %q, want %q", build.If, want)
	}

	// All three name the processor the one way, or the build would look
	// for another llama-server than the one kept.
	arch := "${{ env.BUILD_ARCH }}"
	prepare := slices.IndexFunc(build.Steps, func(s step) bool { return s.Uses == "./.github/actions/prepare" })
	if prepare < 0 {
		t.Fatal("the job build does not prepare")
	}
	for job, got := range map[string]any{"which": look.With["arch"], "llama": llama.Steps[1].With["arch"], "build": build.Steps[prepare].With["arch"]} {
		if got != arch || wf.Env["BUILD_ARCH"] == "" {
			t.Errorf("the job %s takes llama-server for %v, want %s, set for the whole workflow", job, got, arch)
		}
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
