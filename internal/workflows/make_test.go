package workflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
