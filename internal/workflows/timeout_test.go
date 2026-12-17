package workflows

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// longest is the most minutes any job may run before GitHub ends it.
// mac-nightly.yml's Mac tests take the most. A job that names no limit
// runs for GitHub's 360 minutes, and one with a limit far past its
// longest run hangs for as long: the build to update to hung on a cache
// save for over 30 minutes under its 90 on 17 December 2026 (#162).
const longest = 30

// Every job that runs on a machine of its own names how long it may run,
// at most longest minutes. A job that calls another workflow takes the
// limits of that workflow's jobs.
//
// On the real disk: what is read is the repository's own workflows.
func TestEveryJobHasALimitNearItsLongestRun(t *testing.T) {
	t.Parallel()
	for _, f := range actionFiles(t) {
		if !strings.Contains(filepath.ToSlash(f), "/workflows/") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Jobs map[string]struct {
				RunsOn  any    `yaml:"runs-on"`
				Uses    string `yaml:"uses"`
				Timeout *int   `yaml:"timeout-minutes"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(b, &doc); err != nil {
			t.Fatalf("%s: %v", filepath.Base(f), err)
		}
		for name, job := range doc.Jobs {
			switch {
			case job.Uses != "":
			case job.Timeout == nil:
				t.Errorf("%s: job %s names no timeout-minutes, so it may run for 360", filepath.Base(f), name)
			case *job.Timeout > longest:
				t.Errorf("%s: job %s may run for %d minutes, more than %d", filepath.Base(f), name, *job.Timeout, longest)
			}
		}
	}
}
