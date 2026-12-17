package workflows

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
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
// by the Security check against OSV's list of malicious releases, on the
// pull request that moves it. A Dependabot bump of cmake in
// requirements.txt got no Security run at all, see #13, so a malicious
// cmake release would have built the llama-server every Mac runs.
//
// On the real disk: what is read is the repository's own Dependabot
// configuration and Security workflow.
func TestSecurityReadsEveryPackageDependabotMoves(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	read := func(name ...string) []byte {
		b, err := os.ReadFile(filepath.Join(append([]string{root}, name...)...))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var bot struct {
		Updates []struct {
			Ecosystem string `yaml:"package-ecosystem"`
			Directory string `yaml:"directory"`
		} `yaml:"updates"`
	}
	if err := yaml.Unmarshal(read(".github", "dependabot.yml"), &bot); err != nil {
		t.Fatal(err)
	}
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
	if err := yaml.Unmarshal(read(".github", "workflows", "security.yml"), &security); err != nil {
		t.Fatal(err)
	}
	scan := ""
	for _, job := range security.Jobs {
		for _, s := range job.Steps {
			if s.Name == "osv-scanner" {
				scan = s.Run
			}
		}
	}
	if scan == "" {
		t.Fatal("security.yml has no step named osv-scanner")
	}
	checked := 0
	for _, u := range bot.Updates {
		if slices.Contains(notScanned, u.Ecosystem) {
			continue
		}
		name, ok := lockfiles[u.Ecosystem]
		if !ok {
			t.Errorf("Dependabot moves %s packages, and nothing says which file osv-scanner reads for them", u.Ecosystem)
			continue
		}
		file := strings.TrimPrefix(path.Join(u.Directory, name), "/")
		if !slices.Contains(security.On.PullRequest.Paths, file) {
			t.Errorf("a pull request that changes %s starts no Security check, add it to the paths of security.yml", file)
		}
		if !strings.Contains(scan, "--lockfile "+file) {
			t.Errorf("osv-scanner in security.yml does not read %s, add --lockfile %s", file, file)
		}
		checked++
	}
	if checked < 3 {
		t.Errorf("checked %d of Dependabot's package updates, want the Go modules, the interface's packages and the Python packages", checked)
	}
}
