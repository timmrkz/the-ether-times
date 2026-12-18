package github

// What became of a pull request, for the Updates page: whether it is
// still open, was merged or closed, and whether it still merges into
// main. publish.yml wrote this into the channel list, reading it again
// for every pull request on every run. See
// docs/decisions/2026-12-18-the-app-asks-github.md.

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

// State is what became of a pull request.
type State struct {
	// Open is true while the pull request is open.
	Open bool
	// Merged is true for one that was merged, Open false then.
	Merged bool
	// Conflict is true for an open one that no longer merges into main.
	Conflict bool
	// Unknown is true for an open one whose conflict GitHub has not
	// worked out yet. It does after every push to the branch or to main,
	// and says unknown for a few seconds, so Conflict says nothing then.
	Unknown bool
}

// Ended is what became of a pull request that is not open: merged or
// closed, empty while it is open.
func (s State) Ended() string {
	switch {
	case s.Open:
		return ""
	case s.Merged:
		return "merged"
	}
	return "closed"
}

// State asks what became of a pull request. Only with a key, one call,
// an answer of no change that counts against no limit while nothing
// happened to it.
func (c *Client) State(ctx context.Context, number int) (State, error) {
	n := strconv.Itoa(number)
	data, err := c.getKeyed(ctx, "pulls/"+n, "pull request "+n)
	if err != nil {
		return State{}, err
	}
	return ParseState(data, number)
}

// ParseState reads GitHub's answer of one pull request, which is
// untrusted like every answer. One that is not the pull request asked
// for, or in a state GitHub does not give, is an error.
func ParseState(data []byte, number int) (State, error) {
	var raw struct {
		Number    int     `json:"number"`
		State     string  `json:"state"`
		MergedAt  *string `json:"merged_at"`
		Mergeable string  `json:"mergeable_state"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return State{}, fmt.Errorf("GitHub's answer of pull request %d is not one: %w", number, err)
	}
	if raw.Number != number {
		return State{}, fmt.Errorf("GitHub answered pull request %d for %d", raw.Number, number)
	}
	switch raw.State {
	case "open":
		// dirty is GitHub's word for a pull request with a merge conflict.
		unknown := raw.Mergeable == "unknown" || raw.Mergeable == ""
		return State{Open: true, Conflict: raw.Mergeable == "dirty", Unknown: unknown}, nil
	case "closed":
		return State{Merged: raw.MergedAt != nil && *raw.MergedAt != ""}, nil
	}
	return State{}, fmt.Errorf("GitHub says pull request %d is %q, which no pull request is", number, raw.State)
}
