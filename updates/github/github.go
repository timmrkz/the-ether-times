// Package github reads what is happening on GitHub from its REST API,
// which pull requests are open, what became of each, and whether a
// channel's newest commit is being built, with the GitHub token from
// Settings, whose calls are the user's and not the workflows'. The app
// owns one Client, for both ways of updating. Before, publish.yml read
// what is happening on every start and end of a build and wrote it into
// the channel list, and on 18 December 2026 that used up the workflows'
// calls. It runs only at a build's end now. See docs/decisions/2026-12-18-the-app-asks-github.md.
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
// address 60 calls an hour and the app looks every minute, so an answer
// is used again for anonymousEvery. A key GitHub refuses, one that has
// expired, is left out, so the list goes on while the key in Settings is
// renewed. It may be asked from several goroutines at once, and holds its
// lock only while it reads or keeps an answer, never while GitHub answers,
// so one slow answer does not hold up another.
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

// errRefused is GitHub's answer to a key it does not take.
var errRefused = errors.New("GitHub refused the key")

// FullCommit is a commit as GitHub names it, whole.
var FullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// RepoOf is the owner and name of a repository from its address,
// updates.Repository in the app.
func RepoOf(address string) string { return strings.TrimPrefix(address, "https://github.com/") }

// get is what GitHub answers at path, under API, with the key or, when
// GitHub refuses it, with none. what names the answer in an error.
func (c *Client) get(ctx context.Context, path, what string) ([]byte, error) {
	key := ""
	if c.Key != nil {
		key = strings.TrimSpace(c.Key())
	}
	data, err := c.ask(ctx, path, what, key)
	if errors.Is(err, errRefused) && key != "" {
		return c.ask(ctx, path, what, "")
	}
	return data, err
}

func (c *Client) ask(ctx context.Context, path, what, key string) ([]byte, error) {
	now := c.Now()
	c.mu.Lock()
	before, read := c.seen[path]
	c.mu.Unlock()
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
		c.keep(path, before)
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
	c.keep(path, answer{data: data, etag: resp.Header.Get("ETag"), key: key, at: now})
	return data, nil
}

// keep keeps an answer, and drops the ones read longest ago beyond
// maxSeen.
func (c *Client) keep(path string, a answer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seen == nil {
		c.seen = map[string]answer{}
	}
	c.seen[path] = a
	for len(c.seen) > maxSeen {
		oldest := ""
		for p, kept := range c.seen {
			if oldest == "" || kept.at.Before(c.seen[oldest].at) {
				oldest = p
			}
		}
		delete(c.seen, oldest)
	}
}

// maxSeen is the most answers kept. Each commit pushed is another address
// of its build, so an app left open for days would keep them all.
const maxSeen = 64
