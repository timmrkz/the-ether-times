// Package github reads what is happening on GitHub from its REST API:
// which pull requests are open, what became of one, and whether a
// commit's build is on its way. The app asks it on every look of the
// Updates page, with the GitHub token from Settings, whose calls are the
// user's and not the workflows'. Before, publish.yml read all of it on
// every start and end of a build and wrote it into the channel list, and
// on 18 December 2026 that used up the workflows' calls. See
// docs/decisions/2026-12-18-the-app-asks-github.md.
//
// Every answer is untrusted, read by a parser made for it and fuzzed.
// Nothing here says what may be installed: that is still only a build
// signed with the update key.
package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Client asks one repository's part of GitHub's API.
//
// With a key it asks on every call, naming the answer it has with
// If-None-Match, and GitHub counts an answer of no change against no
// limit when the request carries the key. Without one GitHub allows an
// address 60 calls an hour and the app looks every minute, so only the
// open pull requests are asked for, and an answer is used again for
// anonymousEvery. A key GitHub refuses, one that has expired, is left
// out there, so the list goes on while the key in Settings is renewed.
type Client struct {
	// API is the repository in GitHub's API,
	// https://api.github.com/repos/ and its owner and name.
	API string
	// Repo is the repository's owner and name, which the branch of a
	// pull request of its own is in.
	Repo string
	HTTP *http.Client
	// Key is the GitHub token from Settings, "" when there is none.
	Key func() string
	Now func() time.Time

	mu   sync.Mutex
	seen map[string]answer
}

// answer is what an address answered last, and with which key, since
// GitHub gives another ETag for another key.
type answer struct {
	data      []byte
	etag, key string
	at        time.Time
}

// anonymousEvery is how long an answer read with no key is used again:
// 30 calls an hour, half of what GitHub allows one address.
const anonymousEvery = 2 * time.Minute

// maxAnswer is the most of an answer read: a page of 100 pull requests is
// about 1 MB.
const maxAnswer = 8 << 20

// ErrNoKey is the answer to what is only asked with a key, when there is
// none or GitHub refused it.
var ErrNoKey = errors.New("no GitHub token in Settings")

// errRefused is GitHub's answer to a key it does not take.
var errRefused = errors.New("GitHub refused the key")

// FullCommit is a commit as GitHub names it, whole.
var FullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// RepoOf is the owner and name of a repository from its address,
// updates.Repository in the app.
func RepoOf(address string) string { return strings.TrimPrefix(address, "https://github.com/") }

// get is what GitHub answers at path, under API. With anonymous a key
// that is missing or refused asks with none, without it that is ErrNoKey.
// what names the answer in an error.
func (c *Client) get(ctx context.Context, path, what string, anonymous bool) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := ""
	if c.Key != nil {
		key = strings.TrimSpace(c.Key())
	}
	if key == "" && !anonymous {
		return nil, ErrNoKey
	}
	data, err := c.ask(ctx, path, what, key)
	if errors.Is(err, errRefused) && key != "" {
		if !anonymous {
			return nil, fmt.Errorf("%w: %w", ErrNoKey, err)
		}
		return c.ask(ctx, path, what, "")
	}
	return data, err
}

func (c *Client) ask(ctx context.Context, path, what, key string) ([]byte, error) {
	now := c.Now()
	before, read := c.seen[path]
	if key == "" && read && before.key == "" && now.Sub(before.at) < anonymousEvery {
		return before.data, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.API+"/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if read && before.key == key && before.etag != "" {
		req.Header.Set("If-None-Match", before.etag)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub could not be asked for %s: %w", what, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified && read && before.key == key:
		before.at = now
		c.seen[path] = before
		return before.data, nil
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, fmt.Errorf("%w: GitHub answered %s to %s", errRefused, resp.Status, what)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GitHub answered %s to %s", resp.Status, what)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return nil, fmt.Errorf("GitHub's answer to %s did not arrive whole: %w", what, err)
	}
	if len(data) > maxAnswer {
		return nil, fmt.Errorf("GitHub's answer to %s is larger than any it sends", what)
	}
	if c.seen == nil {
		c.seen = map[string]answer{}
	}
	c.seen[path] = answer{data: data, etag: resp.Header.Get("ETag"), key: key, at: now}
	c.forget()
	return data, nil
}

// maxSeen is the most answers kept. Each commit pushed is another address
// of its build, so an app left open for days would keep them all.
const maxSeen = 64

// forget drops the answers read longest ago beyond maxSeen.
func (c *Client) forget() {
	for len(c.seen) > maxSeen {
		oldest := ""
		for path, a := range c.seen {
			if oldest == "" || a.at.Before(c.seen[oldest].at) {
				oldest = path
			}
		}
		delete(c.seen, oldest)
	}
}
