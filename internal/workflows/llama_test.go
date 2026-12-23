package workflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ethertimes/internal/standin"
)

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
}
