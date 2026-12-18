package build

// The open pull requests, read from GitHub's REST API, so Build on this
// Mac lists and trusts them without the channel list that publish.yml
// writes. On 18 December 2026 the workflows used up their hourly calls,
// no build of pull request 209 was published, and Tim could not pick it
// to build here, though its code was on GitHub. See
// docs/decisions/2026-12-17-a-build-made-on-the-mac.md, Later.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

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

// Pulls reads the open pull requests of a repository.
//
// With a key it asks on every call, with the answer before as
// If-None-Match, and GitHub counts an answer of no change against no
// limit when the request carries the key. Without one GitHub allows 60
// calls an hour, and the app looks every minute, so an answer is used
// again for anonymousEvery.
type Pulls struct {
	// API is the repository in GitHub's API,
	// https://api.github.com/repos/ and its owner and name.
	API string
	// Repo is the repository's owner and name, which the branch of a
	// pull request of its own is in.
	Repo   string
	Client *http.Client
	// Key is the GitHub token from Settings, "" when there is none.
	Key func() string
	Now func() time.Time

	mu   sync.Mutex
	read bool
	last []Pull
	etag string
	// key is the key the answer was read with, since GitHub gives another
	// ETag for another key.
	key string
	at  time.Time
}

// anonymousEvery is how long an answer read with no key is used again:
// 30 calls an hour, half of what GitHub allows one address.
const anonymousEvery = 2 * time.Minute

// maxAnswer is the most of an answer read: a page of 100 pull requests is
// about 1 MB.
const maxAnswer = 8 << 20

// Open is the open pull requests, the newest first. A key GitHub refuses,
// one that has expired, is left out and the pull requests are asked for
// with none, so the build here goes on while the key in Settings is
// renewed.
func (p *Pulls) Open(ctx context.Context) ([]Pull, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := ""
	if p.Key != nil {
		key = strings.TrimSpace(p.Key())
	}
	pulls, err := p.open(ctx, key)
	if errors.Is(err, errRefused) && key != "" {
		return p.open(ctx, "")
	}
	return pulls, err
}

// errRefused is GitHub's answer to a key it does not take.
var errRefused = errors.New("GitHub refused the key")

func (p *Pulls) open(ctx context.Context, key string) ([]Pull, error) {
	now := p.Now()
	if key == "" && p.read && p.key == "" && now.Sub(p.at) < anonymousEvery {
		return slices.Clone(p.last), nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.API+"/pulls?state=open&per_page=100", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if p.read && p.key == key && p.etag != "" {
		req.Header.Set("If-None-Match", p.etag)
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub could not be asked for the open pull requests: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified && p.read && p.key == key:
		p.at = now
		return slices.Clone(p.last), nil
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, fmt.Errorf("%w: GitHub answered %s to the open pull requests", errRefused, resp.Status)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GitHub answered %s to the open pull requests", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return nil, fmt.Errorf("GitHub's list of open pull requests did not arrive whole: %w", err)
	}
	if len(data) > maxAnswer {
		return nil, errors.New("GitHub's list of open pull requests is larger than any it sends")
	}
	pulls, err := ParsePulls(data, p.Repo)
	if err != nil {
		return nil, err
	}
	p.read, p.last, p.etag, p.key, p.at = true, pulls, resp.Header.Get("ETag"), key, now
	return slices.Clone(pulls), nil
}

// RepoOf is the owner and name of a repository from its address,
// updates.Repository in the app.
func RepoOf(address string) string { return strings.TrimPrefix(address, "https://github.com/") }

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
		if !updates.ValidChannel(p.Channel()) || !fullCommit.MatchString(p.Head) {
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
