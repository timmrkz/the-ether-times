package workflows

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The tool the jobs that hold a key run, and the action that brings it,
// see docs/decisions/2026-11-24-the-release-tool-built-once.md.
const (
	releaseTool       = "cmd/ethertimes-release"
	releaseToolAction = "./.github/actions/release-tool"
)

// The tool works out the key of what it is built from itself, from its
// imports, so nothing in a workflow may list what that is: a list goes
// stale the day the tool imports one more package. builds.yml calls
// release-tool.yml on main when its job which found no signed build that
// fits, and the action names no folder but the one it builds the tool
// from, see
// docs/decisions/2026-11-25-the-release-tool-keys-itself.md.
//
// On the real disk: what is read is the repository's own workflow and action.
func TestNoWorkflowListsWhatTheReleaseToolIsBuiltFrom(t *testing.T) {
	t.Parallel()
	var wf struct {
		On map[string]any `yaml:"on"`
	}
	readYAML(t, filepath.Join("..", "..", ".github", "workflows", "release-tool.yml"), &wf)
	for event := range wf.On {
		if event != "workflow_call" && event != "workflow_dispatch" {
			t.Errorf("release-tool.yml starts on %s. Only builds.yml calls it, when no signed build fits, since only the tool knows what it is built from", event)
		}
	}
	var builds struct {
		Jobs map[string]struct {
			If   string `yaml:"if"`
			Uses string `yaml:"uses"`
		} `yaml:"jobs"`
	}
	readYAML(t, filepath.Join("..", "..", ".github", "workflows", "builds.yml"), &builds)
	called := 0
	for name, job := range builds.Jobs {
		if job.Uses != "./.github/workflows/release-tool.yml" {
			continue
		}
		called++
		if !strings.Contains(job.If, "github.ref == 'refs/heads/main'") || !strings.Contains(job.If, "needs.which.outputs.tool == 'true'") {
			t.Errorf("builds.yml: the job %s builds and signs the release tool when %q. Only on main, and only when which found no signed build that fits", name, job.If)
		}
	}
	if called != 1 {
		t.Errorf("builds.yml calls release-tool.yml from %d jobs, want 1", called)
	}
	built, downloaded := "", ""
	for _, s := range localAction(t)(releaseToolAction) {
		if regexp.MustCompile(`HEAD:|git\s+(rev-parse|ls-tree|ls-files)`).MatchString(s.Run) {
			t.Errorf("%s works something out of the checkout's files itself: %q. The tool says what it is built from", releaseToolAction, s.Run)
		}
		if regexp.MustCompile(`\bgo\s+(run|build)\b`).MatchString(s.Run) && !strings.Contains(s.Run, "ethertimes-release self ") {
			t.Errorf("%s builds the tool with no key: %q. Build it with ethertimes-release self", releaseToolAction, s.Run)
		}
		// A download that failed its check stays where it was put. go
		// build will not write over a file that is no program, so a
		// build into the download's folder lets any file uploaded in
		// its place fail every job that uses the tool.
		if strings.Contains(s.Run, "ethertimes-release self ") {
			built = path.Dir(fmt.Sprint(s.Env["TOOL"]))
		}
		if dir, ok := s.Env["DIR"]; ok {
			downloaded = fmt.Sprint(dir)
		}
	}
	if built == "" || downloaded == "" || built == downloaded {
		t.Errorf("%s builds the tool into %q and downloads it into %q: they need folders of their own", releaseToolAction, built, downloaded)
	}
}

// What builds the tool from the checkout.
var buildsTheTool = regexp.MustCompile(`go\s+(run|build)\b[^\n]*` + regexp.QuoteMeta(releaseTool))

// A job that holds a key runs the tool the action brings, main's own
// signed build or one built with no cache, and never builds it any other
// way, where a cache could come back in.
//
// On the real disk: what is read is the repository's own workflows.
func TestAJobThatHoldsAKeyRunsTheSignedReleaseTool(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, f := range files {
		var wf struct {
			Permissions any                 `yaml:"permissions"`
			Jobs        map[string]cacheJob `yaml:"jobs"`
		}
		readYAML(t, f, &wf)
		for name, job := range wf.Jobs {
			if job.Uses != "" || !holdsAKey(job, wf.Permissions) {
				continue
			}
			brought := false
			for _, s := range job.Steps {
				brought = brought || s.Uses == releaseToolAction
				if buildsTheTool.MatchString(s.Run) {
					t.Errorf("%s: the job %s holds a key and builds ethertimes-release itself: run the one %s brings", filepath.Base(f), name, releaseToolAction)
				}
				if regexp.MustCompile(`(?m)^\s*ethertimes-release\s`).MatchString(s.Run) {
					ran++
					if !brought {
						t.Errorf("%s: the job %s runs ethertimes-release before %s brings it", filepath.Base(f), name, releaseToolAction)
					}
				}
			}
		}
	}
	if ran == 0 {
		t.Error("no job that holds a key runs ethertimes-release, so this test checks nothing")
	}
}

// The action takes the tool it downloads only when main's own
// release-tool.yml signed it, on GitHub's own runner, and only then asks it
// whether it fits the checkout. A branch can upload any file under that
// name: a build of its own, which main never signed, or an older build of
// main's, which carries the key of older code and does not fit. Each of
// these flags is what refuses one of them, and nothing runs the download
// before the check passed.
//
// On the real disk: what is read is the repository's own action.
func TestTheReleaseToolIsCheckedAgainstMainsSignature(t *testing.T) {
	t.Parallel()
	var action struct {
		Runs struct {
			Steps []struct {
				cacheStep `yaml:",inline"`
				ID        string `yaml:"id"`
				If        string `yaml:"if"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	readYAML(t, filepath.Join("..", "..", filepath.FromSlash(strings.TrimPrefix(releaseToolAction, "./")), "action.yml"), &action)
	var fetch *cacheStep
	verify, handed := "", ""
	ran := 0
	for _, s := range action.Runs.Steps {
		if strings.Contains(s.Run, "gh attestation verify") {
			fetch = &s.cacheStep
			verify = s.ID
		}
		if strings.HasPrefix(s.Uses, "actions/download-artifact@") {
			handed = s.ID
		}
		// The tool an earlier job of the run checked, taken only when it
		// is the very file that job put on its path.
		if _, ok := s.Env["HANDED"]; ok {
			if want := "steps." + handed + ".outcome == 'success'"; handed == "" || s.If != want {
				t.Errorf("%s runs the tool handed on if %q, and should only if %q", releaseToolAction, s.If, want)
			}
			check := strings.Index(s.Run, `shasum -a 256 --check`)
			if check < 0 || check > strings.Index(s.Run, "fits") || !strings.Contains(s.Run, `"$HANDED  $TOOL"`) {
				t.Errorf("%s runs the tool handed on before it checks that it is the one an earlier job checked: %q", releaseToolAction, s.Run)
			}
			continue
		}
		if regexp.MustCompile(`\bfits\b`).MatchString(s.Run) {
			ran++
			if want := "steps." + verify + ".outcome == 'success'"; verify == "" || s.If != want {
				t.Errorf("%s runs the downloaded tool if %q, and should only if %q", releaseToolAction, s.If, want)
			}
			if fetch != nil && fmt.Sprint(s.Env["TOOL"]) != fmt.Sprint(fetch.Env["TOOL"]) {
				t.Errorf("%s runs %v, and checked %v", releaseToolAction, s.Env["TOOL"], fetch.Env["TOOL"])
			}
		}
	}
	if ran == 0 {
		t.Errorf("%s asks no downloaded tool whether it fits, so this test checks nothing", releaseToolAction)
	}
	if fetch == nil {
		t.Fatalf("%s runs no gh attestation verify", releaseToolAction)
	}
	signer := "${{ github.server_url }}/${{ github.repository }}/.github/workflows/release-tool.yml@refs/heads/main"
	if got := fmt.Sprint(fetch.Env["SIGNER"]); got != signer {
		t.Errorf("the signer the tool is checked against is %q, want main's release-tool.yml, %q", got, signer)
	}
	for _, flag := range []string{
		`--cert-identity "$SIGNER"`,
		`--source-ref refs/heads/main`,
		`--deny-self-hosted-runners`,
	} {
		if !strings.Contains(fetch.Run, flag) {
			t.Errorf("%s checks the tool's signature without %s", releaseToolAction, flag)
		}
	}
}

// The token of a job that uses the action may read attestations, or the
// check of every download fails and every job builds the tool itself,
// as slowly as with no signed build at all and with nothing but a warning
// to say so. A job that calls a workflow of ours hands it the token.
//
// On the real disk: what is read is the repository's own workflows.
func TestAJobThatUsesTheReleaseToolMayReadItsSignature(t *testing.T) {
	t.Parallel()
	type workflow struct {
		Permissions any                 `yaml:"permissions"`
		Jobs        map[string]cacheJob `yaml:"jobs"`
	}
	files, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]workflow{}
	for _, f := range files {
		var wf workflow
		readYAML(t, f, &wf)
		all["./.github/workflows/"+filepath.Base(f)] = wf
	}
	usesTheTool := func(job cacheJob) bool {
		return slices.ContainsFunc(job.Steps, func(s cacheStep) bool { return s.Uses == releaseToolAction })
	}
	mayRead := func(perms any) bool {
		p, ok := perms.(map[string]any)
		return ok && (p["attestations"] == "read" || p["attestations"] == "write")
	}
	checked := 0
	for file, wf := range all {
		for name, job := range wf.Jobs {
			uses := usesTheTool(job)
			if called, ok := all[job.Uses]; ok {
				for _, j := range called.Jobs {
					uses = uses || usesTheTool(j)
				}
			}
			if !uses {
				continue
			}
			checked++
			perms := job.Permissions
			if perms == nil {
				perms = wf.Permissions
			}
			if !mayRead(perms) {
				t.Errorf("%s: the job %s uses %s and its token may not read attestations: add attestations: read", path.Base(file), name, releaseToolAction)
			}
		}
	}
	if checked == 0 {
		t.Error("no job uses the release tool, so this test checks nothing")
	}
}

// The job that signs the tool as main runs no tool it downloaded: it only
// builds one from its own checkout. A build anybody could upload, run
// there, could make an attestation that says main.
//
// On the real disk: what is read is the repository's own workflows.
func TestTheJobThatSignsTheReleaseToolRunsNothingItDownloaded(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	signs := 0
	for _, f := range files {
		var wf struct {
			Permissions any                 `yaml:"permissions"`
			Jobs        map[string]cacheJob `yaml:"jobs"`
		}
		readYAML(t, f, &wf)
		for name, job := range wf.Jobs {
			perms := job.Permissions
			if perms == nil {
				perms = wf.Permissions
			}
			p, _ := perms.(map[string]any)
			if p["id-token"] != "write" {
				continue
			}
			for _, s := range job.Steps {
				if s.Uses != releaseToolAction {
					continue
				}
				signs++
				if fmt.Sprint(s.With["download"]) != "false" {
					t.Errorf("%s: the job %s can sign as this repository and runs the release tool it downloads: give %s download: \"false\"", filepath.Base(f), name, releaseToolAction)
				}
			}
		}
	}
	if signs == 0 {
		t.Error("no job that signs uses the release tool, so this test checks nothing")
	}
}

// release-tool.yml keeps a build in the release only through
// ethertimes-release keep, never with lines of shell.
//
// On the real disk: what is read is the repository's own workflow.
func TestTheReleaseToolIsKeptByTheTool(t *testing.T) {
	t.Parallel()
	var wf struct {
		Jobs map[string]cacheJob `yaml:"jobs"`
	}
	readYAML(t, filepath.Join("..", "..", ".github", "workflows", "release-tool.yml"), &wf)
	kept := false
	for name, job := range wf.Jobs {
		for _, s := range job.Steps {
			if regexp.MustCompile(`gh\s+release\s+(upload|create|delete-asset)`).MatchString(s.Run) {
				t.Errorf("release-tool.yml: the job %s changes the release by hand: %q. Keep the build with ethertimes-release keep", name, s.Run)
			}
			kept = kept || regexp.MustCompile(`(?m)^\s*ethertimes-release keep\s`).MatchString(s.Run)
		}
	}
	if !kept {
		t.Error("release-tool.yml keeps no build with ethertimes-release keep")
	}
}

// Every job that takes the release tool finds main's signed build of it
// for its runner, so it never builds the tool itself on every run. The
// action downloads the build named for the runner, the way runner.os and
// runner.arch name it, release-tool.yml keeps each build under a name
// with keep -as, and the name has to be of the system and processor the
// build was made for: publish.yml signs on GitHub's Intel Mac.
//
// On the real disk: what is read is the repository's own workflows and action.
func TestTheReleaseToolIsBuiltForEveryRunnerThatTakesIt(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", "..", ".github", "workflows")
	// The runner a build is for, as Go names its system and processor,
	// and as runner.os and runner.arch name it.
	runner := map[string]string{
		"linux/amd64":  "Linux-X64",
		"linux/arm64":  "Linux-ARM64",
		"darwin/amd64": "macOS-X64",
		"darwin/arm64": "macOS-ARM64",
	}
	// The runner a label of GitHub's own runners gives, see
	// https://github.com/actions/runner-images.
	label := func(runsOn string) string {
		switch {
		case strings.HasPrefix(runsOn, "macos") && (strings.HasSuffix(runsOn, "-intel") || strings.HasSuffix(runsOn, "-large")):
			return "macOS-X64"
		case strings.HasPrefix(runsOn, "macos"):
			return "macOS-ARM64"
		case strings.HasPrefix(runsOn, "ubuntu") && strings.HasSuffix(runsOn, "-arm"):
			return "Linux-ARM64"
		}
		return "Linux-X64"
	}
	temp := strings.NewReplacer("${{ runner.temp }}", "$RUNNER_TEMP", `"`, "")
	var action string
	var built string
	for _, s := range localAction(t)(releaseToolAction) {
		if a, ok := s.Env["ASSET"]; ok {
			action = fmt.Sprint(a)
		}
		if strings.Contains(s.Run, "ethertimes-release self ") {
			built = temp.Replace(fmt.Sprint(s.Env["TOOL"]))
		}
	}
	if want := "ethertimes-release-${{ runner.os }}-${{ runner.arch }}"; action != want {
		t.Errorf("%s downloads %q, want the build named for the runner, %q", releaseToolAction, action, want)
	}
	var tools struct {
		Jobs map[string]struct {
			RunsOn any         `yaml:"runs-on"`
			Steps  []cacheStep `yaml:"steps"`
		} `yaml:"jobs"`
	}
	readYAML(t, filepath.Join(dir, "release-tool.yml"), &tools)
	// What each file is a build for: the action's own build is for the
	// job's runner, and self -for builds for another.
	made := map[string]string{}
	kept := map[string]string{}
	forOther := regexp.MustCompile(`self -for (\S+) -out (\S+)`)
	keptAs := regexp.MustCompile(`-as "?(ethertimes-release-[^=]+)=([^"\s]+)`)
	for _, job := range tools.Jobs {
		for _, s := range job.Steps {
			if s.Uses == releaseToolAction {
				made[built] = label(fmt.Sprint(job.RunsOn))
			}
			for _, m := range forOther.FindAllStringSubmatch(s.Run, -1) {
				made[temp.Replace(m[2])] = runner[m[1]]
			}
			for _, m := range keptAs.FindAllStringSubmatch(s.Run, -1) {
				kept[m[1]] = temp.Replace(m[2])
			}
		}
	}
	for name, file := range kept {
		if want := "ethertimes-release-" + made[file]; made[file] == "" || name != want {
			t.Errorf("release-tool.yml keeps %s as %s, a build for %q", file, name, made[file])
		}
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	taken := 0
	for _, f := range files {
		var wf struct {
			Jobs map[string]struct {
				RunsOn any         `yaml:"runs-on"`
				Steps  []cacheStep `yaml:"steps"`
			} `yaml:"jobs"`
		}
		readYAML(t, f, &wf)
		for name, job := range wf.Jobs {
			for _, s := range job.Steps {
				if s.Uses != releaseToolAction || fmt.Sprint(s.With["download"]) == "false" {
					continue
				}
				taken++
				want := "ethertimes-release-" + label(fmt.Sprint(job.RunsOn))
				if _, ok := kept[want]; !ok {
					t.Errorf("%s: the job %s takes the release tool on %v, and release-tool.yml keeps no %s", filepath.Base(f), name, job.RunsOn, want)
				}
			}
		}
	}
	if taken == 0 || len(kept) == 0 {
		t.Errorf("%d jobs take the release tool and release-tool.yml keeps %d builds, so this test checks nothing", taken, len(kept))
	}
}

// Every Go set up off the CI image is the Go the image pins, read from
// the FROM golang: line of docker/ci/Dockerfile by a step before it,
// never go.mod's go 1.27, which let setup-go take
// any 1.27 a runner had. The release tool, which holds the update key,
// was built with 1.27.4 and its HTTP/2 flaws while the app had a newer
// Go, issue 39.
//
// On the real disk: what is read is the repository's own workflows and actions.
func TestEveryGoSetUpIsTheGoTheCIImagePins(t *testing.T) {
	t.Parallel()
	type step struct {
		cacheStep `yaml:",inline"`
		ID        string `yaml:"id"`
	}
	var files [][]step
	var names []string
	actions, err := filepath.Glob(filepath.Join("..", "..", ".github", "actions", "*", "action.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range actions {
		var a struct {
			Runs struct {
				Steps []step `yaml:"steps"`
			} `yaml:"runs"`
		}
		readYAML(t, f, &a)
		files, names = append(files, a.Runs.Steps), append(names, f)
	}
	workflows, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range workflows {
		var wf struct {
			Jobs map[string]struct {
				Steps []step `yaml:"steps"`
			} `yaml:"jobs"`
		}
		readYAML(t, f, &wf)
		for _, job := range wf.Jobs {
			files, names = append(files, job.Steps), append(names, f)
		}
	}
	setUp := 0
	for i, steps := range files {
		pinned := map[string]bool{}
		for _, s := range steps {
			if strings.Contains(s.Run, "s/^FROM golang:") && strings.Contains(s.Run, "docker/ci/Dockerfile") {
				pinned[s.ID] = true
			}
			if !strings.HasPrefix(s.Uses, "actions/setup-go@") {
				continue
			}
			setUp++
			version := fmt.Sprint(s.With["go-version"])
			m := regexp.MustCompile(`^\$\{\{ steps\.([\w-]+)\.outputs\.version \}\}$`).FindStringSubmatch(version)
			if _, file := s.With["go-version-file"]; file || m == nil || !pinned[m[1]] {
				t.Errorf("%s sets up Go %q, not the Go a step before it read from docker/ci/Dockerfile", filepath.Base(filepath.Dir(names[i]))+"/"+filepath.Base(names[i]), version)
			}
		}
	}
	if setUp < 2 {
		t.Errorf("found %d setup-go steps, want the release tool's and prepare's at least", setUp)
	}
}

// Fetching and checking the release tool costs calls to GitHub's API
// that every workflow of the repository shares, and a burst of builds on
// 19 December 2026 ran out of them. publish.yml fetches and checks it
// once a run, in plan, and the jobs after it take that very file from
// the run's artifacts, which the API is not asked for.
//
// On the real disk: what is read is the repository's own workflow.
func TestPublishChecksTheReleaseToolOnceARun(t *testing.T) {
	t.Parallel()
	type step struct {
		cacheStep       `yaml:",inline"`
		ID              string `yaml:"id"`
		If              string `yaml:"if"`
		ContinueOnError any    `yaml:"continue-on-error"`
	}
	var action struct {
		Runs struct {
			Steps []step `yaml:"steps"`
		} `yaml:"runs"`
	}
	readYAML(t, filepath.Join("..", "..", filepath.FromSlash(strings.TrimPrefix(releaseToolAction, "./")), "action.yml"), &action)
	// The action takes the artifact of this run alone, by a name nothing
	// else gives one, and once the handed tool fits, it neither fetches
	// nor builds another, which is the whole saving.
	taken, handedFits := "", ""
	for _, s := range action.Runs.Steps {
		if strings.HasPrefix(s.Uses, "actions/download-artifact@") {
			taken = fmt.Sprint(s.With["name"])
			if _, ok := s.With["run-id"]; ok {
				t.Errorf("%s takes the handed tool from another run: only this run's plan checked it", releaseToolAction)
			}
		}
		if _, ok := s.Env["HANDED"]; ok {
			handedFits = s.ID
		}
	}
	if taken == "" || taken == "ethertimes-release" {
		t.Errorf("%s takes the handed tool as %q: a name of its own, not the one release-tool.yml gives a branch's build", releaseToolAction, taken)
	}
	fetched := 0
	for _, s := range action.Runs.Steps {
		if s.ID == "download" || strings.HasPrefix(s.Uses, "actions/setup-go@") || strings.Contains(s.Run, "ethertimes-release self ") {
			fetched++
			if want := "steps." + handedFits + ".outputs.fits != 'true'"; handedFits == "" || !strings.Contains(s.If, want) {
				t.Errorf("%s fetches or builds the tool if %q, also when the handed one fits: want %q in it", releaseToolAction, s.If, want)
			}
		}
	}
	if fetched != 3 {
		t.Errorf("%s has %d steps that fetch or build the tool, want the download, setup-go and the build", releaseToolAction, fetched)
	}
	var wf struct {
		Jobs map[string]struct {
			Needs   any               `yaml:"needs"`
			Outputs map[string]string `yaml:"outputs"`
			Steps   []step            `yaml:"steps"`
		} `yaml:"jobs"`
	}
	readYAML(t, filepath.Join("..", "..", ".github", "workflows", "publish.yml"), &wf)
	plan := wf.Jobs["plan"]
	tool := ""
	saved := false
	for _, s := range plan.Steps {
		if s.Uses == releaseToolAction {
			tool = s.ID
		}
		if strings.HasPrefix(s.Uses, "actions/upload-artifact@") {
			saved = true
			if got := fmt.Sprint(s.With["name"]); got != taken {
				t.Errorf("publish.yml: plan saves the tool as %q, and %s takes %q", got, releaseToolAction, taken)
			}
			// The jobs after fetch and check it themselves when it is not
			// there, so a failed save must not stop the publish.
			if s.ContinueOnError != true {
				t.Error("publish.yml: a failed save of the tool fails plan, and nothing is published: give it continue-on-error: true")
			}
			if want := "${{ steps." + tool + ".outputs.path }}"; tool == "" || fmt.Sprint(s.With["path"]) != want {
				t.Errorf("publish.yml: plan saves %v, want the tool %s put on the path, %s", s.With["path"], releaseToolAction, want)
			}
			// Most runs publish nothing, and save nothing.
			if s.If != "steps.waiting.outputs.channels != '[]'" {
				t.Errorf("publish.yml: plan saves the tool if %q, want only when a channel waits", s.If)
			}
		}
	}
	if !saved {
		t.Fatal("publish.yml: plan hands no release tool on, so this test checks nothing")
	}
	if want := "${{ steps." + tool + ".outputs.sha256 }}"; plan.Outputs["tool"] != want {
		t.Errorf("publish.yml: plan says the tool is %q, want %q", plan.Outputs["tool"], want)
	}
	for _, name := range []string{"publish", "tidy"} {
		took := false
		for _, s := range wf.Jobs[name].Steps {
			if s.Uses == releaseToolAction {
				took = fmt.Sprint(s.With["handed"]) == "${{ needs.plan.outputs.tool }}"
			}
		}
		if !took {
			t.Errorf("publish.yml: %s fetches and checks the release tool again: give %s handed: ${{ needs.plan.outputs.tool }}", name, releaseToolAction)
		}
	}
}
