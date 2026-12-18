package github

// The open pull requests, so the Updates page lists them, and Build on
// this Mac trusts them, without the channel list that publish.yml
// writes. On 18 December 2026 the workflows used up their hourly calls,
// no build of pull request 209 was published, and Tim could not pick it
// to build here, though its code was on GitHub. See
// docs/decisions/2026-12-17-a-build-made-on-the-mac.md, Later.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ethertimes/updates"
)

// Pull is a pull request that is open, as GitHub's API says.
type Pull struct {
	Number int
	// Title is the pull request's title, empty when it is not one that
	// can be shown.
	Title string
	// Head is the commit its branch is at. It is not built from, git
	// names the commit the build fetches, but a pull request GitHub names
	// no full commit for is no answer of GitHub's and is left out.
	Head string
	// Ours is true when its branch is in this repository. A pull request
	// from a fork has a ref on GitHub all the same, which git alone cannot
	// tell apart, so this is the one check of trust a build here has.
	Ours bool
}

// Channel is the pull request's channel, pr- and its number.
func (p Pull) Channel() string { return "pr-" + strconv.Itoa(p.Number) }

// Find is the open pull request of a channel, if there is one.
func Find(pulls []Pull, channel string) (Pull, bool) {
	at := slices.IndexFunc(pulls, func(p Pull) bool { return p.Channel() == channel })
	if at < 0 {
		return Pull{}, false
	}
	return pulls[at], true
}

// Open is the open pull requests, the newest first. A key GitHub refuses
// is left out and they are asked for with none.
func (c *Client) Open(ctx context.Context) ([]Pull, error) {
	data, err := c.get(ctx, "pulls?state=open&per_page=100", "the open pull requests", true)
	if err != nil {
		return nil, err
	}
	return ParsePulls(data, c.Repo)
}

type apiPull struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Head   struct {
		SHA  string `json:"sha"`
		Repo *struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
}

// ParsePulls reads GitHub's answer of the open pull requests, which is
// untrusted like every answer. A pull request with no number a channel
// can have or no full commit is left out, and a title that cannot be
// shown is left empty. repo is the owner and name of the repository whose
// own branches are Ours.
func ParsePulls(data []byte, repo string) ([]Pull, error) {
	var raw []apiPull
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("GitHub's list of open pull requests is not one: %w", err)
	}
	var out []Pull
	for _, r := range raw {
		p := Pull{Number: r.Number, Title: r.Title, Head: r.Head.SHA}
		if !updates.ValidChannel(p.Channel()) || !FullCommit.MatchString(p.Head) {
			continue
		}
		if _, dup := Find(out, p.Channel()); dup {
			continue
		}
		if p.Title == "" || len(p.Title) > 200 || strings.ContainsAny(p.Title, "\x00\n\r") {
			p.Title = ""
		}
		p.Ours = repo != "" && r.Head.Repo != nil && strings.EqualFold(r.Head.Repo.FullName, repo)
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Pull) int { return b.Number - a.Number })
	return out, nil
}
