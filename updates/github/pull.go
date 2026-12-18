package github

// One pull request as it stands, for the one the app follows: whether it
// is still open, was merged or closed, and whether it still merges into
// main. The channel list said this before, written by publish.yml.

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
	// GitHub works that out after a push and says unknown until then,
	// which is no conflict.
	Conflict bool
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

// State asks what became of a pull request. Only with a key: without
// one GitHub's 60 calls an hour go to the open pull requests.
func (c *Client) State(ctx context.Context, number int) (State, error) {
	n := strconv.Itoa(number)
	data, err := c.get(ctx, "pulls/"+n, "pull request "+n, false)
	if err != nil {
		return State{}, err
	}
	return ParseState(data, number)
}

type apiState struct {
	Number    int     `json:"number"`
	State     string  `json:"state"`
	MergedAt  *string `json:"merged_at"`
	Mergeable string  `json:"mergeable_state"`
}

// ParseState reads GitHub's answer of one pull request, which is
// untrusted like every answer. One that is not the pull request asked
// for, or in a state GitHub does not give, is an error.
func ParseState(data []byte, number int) (State, error) {
	var raw apiState
	if err := json.Unmarshal(data, &raw); err != nil {
		return State{}, fmt.Errorf("GitHub's answer of pull request %d is not one: %w", number, err)
	}
	if raw.Number != number {
		return State{}, fmt.Errorf("GitHub answered pull request %d for %d", raw.Number, number)
	}
	switch raw.State {
	case "open":
		// dirty is GitHub's word for a pull request with a merge conflict.
		return State{Open: true, Conflict: raw.Mergeable == "dirty"}, nil
	case "closed":
		return State{Merged: raw.MergedAt != nil && *raw.MergedAt != ""}, nil
	}
	return State{}, fmt.Errorf("GitHub says pull request %d is %q, which no pull request is", number, raw.State)
}
