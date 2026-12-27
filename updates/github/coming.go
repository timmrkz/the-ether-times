package github

// Whether the newest commit of a channel is being built, so the Updates
// page says so the moment GitHub starts the build, by the rules
// publish.yml's list went by, in becameOf: what GitHub says of the run of
// builds.yml for the commit, whether it left a build, and what its
// publish said on the commit. publish.yml ran at every start of a build
// only to write that into the list. See
// docs/decisions/2026-12-18-the-app-asks-github.md.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ethertimes/updates"
)

// Coming is what became of a commit's build.
type Coming int

const (
	// Nothing is no build on its way: none has started, or the commit
	// needed none, since it changed nothing the app is built from.
	Nothing Coming = iota
	// Building is a build that is being made or published.
	Building
	// Failed is a build that ended without one: it failed, was cancelled,
	// or its publish said why it was not published.
	Failed
)

// BuildsWorkflow is the workflow that builds the app, and ReadyContext
// the status publish.yml sets on a commit it published, or did not.
const (
	BuildsWorkflow = "builds.yml"
	ReadyContext   = "Ready to update to"
)

// ErrNoKey is a question asked only with a key, with none in Settings or
// one GitHub refuses. Without a key GitHub allows an address 60 calls an
// hour, and the open pull requests take half of that.
var ErrNoKey = errors.New("GitHub is asked about builds only with the GitHub token from Settings")

// Refused says whether err is GitHub refusing the key, one that expired
// or was taken back, and not only no key.
func Refused(err error) bool { return errors.Is(err, errRefused) }

// getKeyed is get, only with a key.
func (c *Client) getKeyed(ctx context.Context, path, what string) ([]byte, error) {
	key := ""
	if c.Key != nil {
		key = strings.TrimSpace(c.Key())
	}
	if key == "" {
		return nil, ErrNoKey
	}
	data, err := c.ask(ctx, path, what, key)
	if errors.Is(err, errRefused) {
		return nil, fmt.Errorf("%w: %w", ErrNoKey, err)
	}
	return data, err
}

// Head is the commit a channel is at now: main's branch, or the branch
// of a pull request. One call, an answer of no change that counts against
// no limit while nothing was pushed.
func (c *Client) Head(ctx context.Context, channel string) (string, error) {
	if !updates.ValidChannel(channel) {
		return "", fmt.Errorf("%q is not a channel", channel)
	}
	if channel == "main" {
		data, err := c.getKeyed(ctx, "git/ref/heads/main", "main's newest commit")
		if err != nil {
			return "", err
		}
		return ParseRef(data)
	}
	n, _ := strconv.Atoi(strings.TrimPrefix(channel, "pr-"))
	data, err := c.getKeyed(ctx, "pulls/"+strconv.Itoa(n), "pull request "+strconv.Itoa(n))
	if err != nil {
		return "", err
	}
	return ParseHead(data, n)
}

// ParseRef reads GitHub's answer of a branch's ref, which is untrusted
// like every answer, and gives the commit it is at.
func ParseRef(data []byte) (string, error) {
	var raw struct {
		Object struct {
			SHA  string `json:"sha"`
			Type string `json:"type"`
		} `json:"object"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", fmt.Errorf("GitHub's answer of a branch is not one: %w", err)
	}
	if raw.Object.Type != "commit" || !FullCommit.MatchString(raw.Object.SHA) {
		return "", errors.New("GitHub's answer of a branch names no commit")
	}
	return raw.Object.SHA, nil
}

// ParseHead reads GitHub's answer of one pull request, which is untrusted
// like every answer, and gives the commit its branch is at. An answer
// about another pull request than the one asked is an error.
func ParseHead(data []byte, number int) (string, error) {
	var raw apiPull
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", fmt.Errorf("GitHub's answer of pull request %d is not one: %w", number, err)
	}
	if raw.Number != number {
		return "", fmt.Errorf("GitHub answered pull request %d for %d", raw.Number, number)
	}
	if !FullCommit.MatchString(raw.Head.SHA) {
		return "", fmt.Errorf("GitHub's answer of pull request %d names no commit", number)
	}
	return raw.Head.SHA, nil
}

// Coming asks what became of the build of a commit, by its newest run of
// builds.yml for a push or a pull request of a branch of this repository,
// see Became, and when each part of a build on its way began, see
// Build.Left. Only with a key. Two calls while the build runs, up to three
// once it has ended, each an answer of no change that counts against no
// limit when it was asked before.
func (c *Client) Coming(ctx context.Context, commit string) (Build, error) {
	if !FullCommit.MatchString(commit) {
		return Build{}, fmt.Errorf("%q is not a commit", commit)
	}
	q := url.Values{"head_sha": {commit}, "per_page": {"10"}}
	data, err := c.getKeyed(ctx, "actions/workflows/"+BuildsWorkflow+"/runs?"+q.Encode(), "the builds of "+commit)
	if err != nil {
		return Build{}, err
	}
	run, err := ParseRuns(data, c.Repo, commit)
	if err != nil {
		return Build{}, err
	}
	built := func() (bool, error) {
		data, err := c.getKeyed(ctx, fmt.Sprintf("actions/runs/%d/artifacts?per_page=100", run.ID), "what the build of "+commit+" left")
		if err != nil {
			return false, err
		}
		return ParseArtifacts(data)
	}
	ready := func() (string, error) {
		data, err := c.getKeyed(ctx, "commits/"+commit+"/status", "the statuses of "+commit)
		if err != nil {
			return "", err
		}
		return ParseReady(data)
	}
	what, _, err := Became(commit, run, built, ready)
	b := Build{What: what}
	switch {
	case err != nil || what != Building:
		return b, err
	case run.Status == "completed":
		b.Begun, b.Made = run.Begun, run.Changed
		return b, nil
	}
	// Jobs that cannot be read take only the time left away, never that
	// the build is on its way.
	data, err = c.getKeyed(ctx, fmt.Sprintf("actions/runs/%d/jobs?per_page=100", run.ID), "the jobs of the build of "+commit)
	if err != nil {
		return b, nil //nolint:nilerr // said above
	}
	jobs, err := ParseJobs(data)
	switch {
	case err != nil:
	case jobs.Skipped:
		return Build{}, nil
	default:
		b.Begun, b.OnMac, b.LlamaFirst = run.Begun, jobs.OnMac, jobs.Llama
	}
	return b, nil //nolint:nilerr // said above
}

// Became is what became of the build of commit, from its run, a Run with
// no status when there is none, and only as far as it needs: whether the
// run left a build, built, and the state of the commit's Ready to update
// to, ready. It is the one rule, which the app asks through Coming and
// the release tool writes into the channel list with. Each answer is a
// fact read at this moment, so nothing that is not read, a run GitHub has
// not made yet, says a build is coming. A run that built and ended well
// is coming until its publish puts it up, unless its publish refused it
// and said so on the commit. A build run again is the same run, so its
// newest attempt is what counts. why says which, for a log. An error only
// when what the run left cannot be read, which says nothing either way.
// See docs/decisions/2026-12-14-how-a-build-reaches-the-app.md.
func Became(commit string, run Run, built func() (bool, error), ready func() (string, error)) (what Coming, why string, err error) {
	switch {
	case run.Status == "":
		return Nothing, "no build of " + commit + " has started", nil
	case run.Status != "completed":
		return Building, "the build of " + commit + " is " + strings.ReplaceAll(run.Status, "_", " "), nil
	case run.Conclusion != "success":
		return Failed, "the build of " + commit + " ended as " + strings.ReplaceAll(run.Conclusion, "_", " "), nil
	}
	left, err := built()
	switch {
	case err != nil:
		return Nothing, fmt.Sprintf("what the build of %s left cannot be read, so nothing is said of it: %v", commit, err), err
	case !left:
		return Nothing, commit + " needed no build", nil
	}
	// Statuses that cannot be read say nothing against it.
	if state, err := ready(); err == nil && state == "failure" {
		return Failed, commit + " was not published, see its Ready to update to", nil
	}
	return Building, "the build of " + commit + " ended well and is being published", nil
}

// Run is a run of builds.yml.
type Run struct {
	ID                 int64
	Status, Conclusion string
	// Begun is when its newest attempt began, and Changed when GitHub
	// last changed it, which of one that is over is when it ended. Zero
	// when GitHub does not say.
	Begun, Changed time.Time
}

type apiRuns struct {
	Runs []struct {
		ID         int64   `json:"id"`
		Event      string  `json:"event"`
		Status     string  `json:"status"`
		Conclusion *string `json:"conclusion"`
		HeadSHA    string  `json:"head_sha"`
		Begun      string  `json:"run_started_at"`
		Changed    string  `json:"updated_at"`
		HeadRepo   *struct {
			FullName string `json:"full_name"`
		} `json:"head_repository"`
	} `json:"workflow_runs"`
}

// ParseRuns reads GitHub's answer of the runs of builds.yml for a commit,
// which is untrusted like every answer, and gives the newest that is a
// build of a push or of a pull request, of a branch of repo, for that
// commit, or a Run with no ID when there is none. A fork's pull request,
// or the workflow started some other way, says nothing of a channel.
// GitHub lists the newest first, and a run run again is still one run.
// GitHub does not care how an owner's name is written, so neither does
// this.
func ParseRuns(data []byte, repo, commit string) (Run, error) {
	var raw apiRuns
	if err := json.Unmarshal(data, &raw); err != nil {
		return Run{}, fmt.Errorf("GitHub's list of builds is not one: %w", err)
	}
	for _, r := range raw.Runs {
		ours := (r.Event == "push" || r.Event == "pull_request") && r.HeadRepo != nil && strings.EqualFold(r.HeadRepo.FullName, repo)
		if !ours || r.ID <= 0 || r.HeadSHA != commit {
			continue
		}
		run := Run{ID: r.ID, Status: r.Status, Begun: stamp(r.Begun), Changed: stamp(r.Changed)}
		if r.Conclusion != nil {
			run.Conclusion = *r.Conclusion
		}
		return run, nil
	}
	return Run{}, nil
}

// ParseArtifacts says whether a run of builds.yml left a build: an
// artifact called build that has not expired. One that needed no build
// leaves none.
func ParseArtifacts(data []byte) (bool, error) {
	var raw struct {
		Artifacts []struct {
			Name    string `json:"name"`
			Expired bool   `json:"expired"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return false, fmt.Errorf("GitHub's list of what a build left is not one: %w", err)
	}
	for _, a := range raw.Artifacts {
		if a.Name == "build" && !a.Expired {
			return true, nil
		}
	}
	return false, nil
}

// ParseReady is the state of a commit's Ready to update to, empty when
// it has none.
func ParseReady(data []byte) (string, error) {
	var raw struct {
		Statuses []struct {
			Context string `json:"context"`
			State   string `json:"state"`
		} `json:"statuses"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", fmt.Errorf("GitHub's statuses of a commit are not readable: %w", err)
	}
	for _, s := range raw.Statuses {
		if s.Context == ReadyContext {
			return s.State, nil
		}
	}
	return "", nil
}
