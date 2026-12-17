package workflows

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// lockfiles are the files osv-scanner reads for each package ecosystem
// Dependabot moves, by the name the file has in the ecosystem's
// directory. The actions and the CI image's Docker base are not
// packages osv-scanner reads: zizmor checks the actions, and both are
// pinned by digest.
var lockfiles = map[string]string{
	"gomod": "go.mod",
	"npm":   "package-lock.json",
	"pip":   "requirements.txt",
}

var notScanned = []string{"github-actions", "docker"}

// Every package we take from someone else and ship or build with is read
// by the Security check against OSV's database, on the pull request that
// moves it. A Dependabot bump of cmake in requirements.txt got no
// Security run at all, see #13, so a cmake release known to be flawed or
// malicious could have been merged and then built the llama-server every
// Mac runs.
//
// On the real disk: what is read is the repository's own Dependabot
// configuration and Security workflow.
func TestSecurityReadsEveryPackageDependabotMoves(t *testing.T) {
	t.Parallel()
	var security struct {
		On struct {
			PullRequest struct {
				Paths []string `yaml:"paths"`
			} `yaml:"pull_request"`
		} `yaml:"on"`
		Jobs map[string]struct {
			Steps []struct {
				Name string `yaml:"name"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	readYAML(t, filepath.Join("..", "..", ".github", "workflows", "security.yml"), &security)
	// What the osv-scanner steps run, without their comment lines.
	var scans []string
	for _, job := range security.Jobs {
		for _, s := range job.Steps {
			if !strings.HasPrefix(s.Name, "osv-scanner") {
				continue
			}
			for line := range strings.Lines(s.Run) {
				if !strings.HasPrefix(strings.TrimSpace(line), "#") {
					scans = append(scans, line)
				}
			}
		}
	}
	if len(scans) == 0 {
		t.Fatal("security.yml has no step named osv-scanner")
	}
	reads := func(file string) bool {
		return slices.ContainsFunc(scans, func(line string) bool {
			return slices.Contains(strings.Fields(line), file) && strings.Contains(line, "--lockfile "+file)
		})
	}
	checked := map[string]bool{}
	for _, u := range readDependabot(t).Updates {
		if slices.Contains(notScanned, u.Ecosystem) {
			continue
		}
		name, ok := lockfiles[u.Ecosystem]
		if !ok {
			t.Errorf("Dependabot moves %s packages, and nothing says which file osv-scanner reads for them", u.Ecosystem)
			continue
		}
		for _, dir := range append([]string{u.Directory}, u.Directories...) {
			if dir == "" {
				continue
			}
			file := strings.TrimPrefix(path.Join(dir, name), "/")
			if !slices.Contains(security.On.PullRequest.Paths, file) {
				t.Errorf("a pull request that changes %s starts no Security check, add it to the paths of security.yml", file)
			}
			if !reads(file) {
				t.Errorf("no osv-scanner step in security.yml reads %s, add --lockfile %s", file, file)
			}
			checked[u.Ecosystem] = true
		}
	}
	for _, want := range []string{"gomod", "npm", "pip"} {
		if !checked[want] {
			t.Errorf("checked no %s packages, want the Go modules, the interface's packages and the Python packages", want)
		}
	}
}
