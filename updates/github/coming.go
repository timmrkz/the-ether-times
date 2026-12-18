package github

// Whether a commit's build is on its way to the Updates page, by the
// rules publish.yml's list went by before, in becameOf: what GitHub says
// of the run of builds.yml for the commit, whether it left a build, and
// what its publish said on the commit.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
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

// Coming asks what became of the build of a commit, by its newest run of
// builds.yml for a push or a pull request of a branch of this repository.
// Only with a key. Up to three calls, each an answer of no change that
// counts against no limit once the build has ended.
func (c *Client) Coming(ctx context.Context, commit string) (Coming, error) {
	if !FullCommit.MatchString(commit) {
		return Nothing, fmt.Errorf("%q is not a commit", commit)
	}
	q := url.Values{"head_sha": {commit}, "per_page": {"10"}}
	data, err := c.get(ctx, "actions/workflows/"+BuildsWorkflow+"/runs?"+q.Encode(), "the builds of "+commit, false)
	if err != nil {
		return Nothing, err
	}
	run, err := ParseRuns(data, c.Repo, commit)
	switch {
	case err != nil:
		return Nothing, err
	case run.ID == 0:
		return Nothing, nil
	case run.Status != "completed":
		return Building, nil
	case run.Conclusion != "success":
		return Failed, nil
	}
	data, err = c.get(ctx, fmt.Sprintf("actions/runs/%d/artifacts?per_page=100", run.ID), "what the build of "+commit+" left", false)
	if err != nil {
		return Nothing, err
	}
	built, err := ParseArtifacts(data)
	if err != nil {
		return Nothing, err
	}
	if !built {
		return Nothing, nil
	}
	data, err = c.get(ctx, "commits/"+commit+"/status", "the statuses of "+commit, false)
	if err != nil {
		return Nothing, err
	}
	ready, err := ParseReady(data)
	if err != nil {
		return Nothing, err
	}
	if ready == "failure" {
		return Failed, nil
	}
	return Building, nil
}

// Run is a run of builds.yml.
type Run struct {
	ID                 int64
	Status, Conclusion string
}

type apiRuns struct {
	Runs []struct {
		ID         int64   `json:"id"`
		Event      string  `json:"event"`
		Status     string  `json:"status"`
		Conclusion *string `json:"conclusion"`
		HeadSHA    string  `json:"head_sha"`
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
func ParseRuns(data []byte, repo, commit string) (Run, error) {
	var raw apiRuns
	if err := json.Unmarshal(data, &raw); err != nil {
		return Run{}, fmt.Errorf("GitHub's list of builds is not one: %w", err)
	}
	for _, r := range raw.Runs {
		ours := (r.Event == "push" || r.Event == "pull_request") && r.HeadRepo != nil && r.HeadRepo.FullName == repo
		if !ours || r.ID <= 0 || r.HeadSHA != commit {
			continue
		}
		run := Run{ID: r.ID, Status: r.Status}
		if r.Conclusion != nil {
			run.Conclusion = *r.Conclusion
		}
		return run, nil
	}
	return Run{}, nil
}

type apiArtifacts struct {
	Artifacts []struct {
		Name    string `json:"name"`
		Expired bool   `json:"expired"`
	} `json:"artifacts"`
}

// ParseArtifacts says whether a run of builds.yml left a build: an
// artifact called build that has not expired. One that needed no build
// leaves none.
func ParseArtifacts(data []byte) (bool, error) {
	var raw apiArtifacts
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

type apiStatus struct {
	Statuses []struct {
		Context string `json:"context"`
		State   string `json:"state"`
	} `json:"statuses"`
}

// ParseReady is the state of a commit's Ready to update to, empty when
// it has none.
func ParseReady(data []byte) (string, error) {
	var raw apiStatus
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
