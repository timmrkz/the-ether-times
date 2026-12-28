package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"time"
)

// cache is one entry of the repository's Actions cache.
type cache struct {
	id      int64
	key     string
	size    int64
	created time.Time
}

// keptCaches is how many of the newest caches of a kind stay. A job
// restores the newest alone. The two before it are for the job that looked
// which is the newest just before this took the old ones away.
const keptCaches = 3

// replaced is the key of a cache the next one of its kind takes the place
// of: its kind, and then the commit or the night that saved it. Every
// other key names what the cache holds, the sum of go.sum or a version,
// and that cache is good until what it names changes. Such a key can end
// in 40 letters of a longer sum, or in a number, llama-server's, so the
// commit is a whole part of the key and the number is a night's.
var replaced = regexp.MustCompile(`^(.+-)(?:[0-9a-f]{40}|nightly-[0-9]+)$`)

// tidyCaches takes away the caches main saved that newer ones took the
// place of, all but the newest few of each kind, for ci.yml after every
// push to main.
//
// GitHub keeps 10 GB for a repository and takes away what was read
// longest ago once there is more. Every push to main saves about 1 GB,
// and nothing took the old ones away, so on 28 December 2026 they held
// 10.4 of 11.5 GB. A cache saved and read once a night was then the one
// read longest ago: the Mac's fuzzing lost what it had found within the
// day and began each night from nothing, #546.
//
// One that is gone by now, taken away by GitHub or by a run beside this,
// is as good as taken away here. Any other failure is said at the end,
// once the rest was tried, and fails the job: caches that pile up again
// are otherwise seen only by the night that lost its own.
func tidyCaches(gh gitHub, log io.Writer) error {
	all, err := gh.caches("refs/heads/main")
	if err != nil {
		return err
	}
	slices.SortStableFunc(all, func(a, b cache) int { return cmp.Compare(b.created.UnixNano(), a.created.UnixNano()) })
	seen := map[string]int{}
	var kept, gone int64
	var failed []error
	for _, c := range all {
		if m := replaced.FindStringSubmatch(c.key); m != nil {
			seen[m[1]]++
			if seen[m[1]] > keptCaches {
				if err := gh.removeCache(c); err != nil && !errors.Is(err, errNotFound) {
					failed = append(failed, fmt.Errorf("taking away the cache %s: %w", c.key, err))
					kept += c.size
					continue
				}
				fmt.Fprintf(log, "took away %s, %s\n", c.key, megabytes(c.size))
				gone += c.size
				continue
			}
		}
		kept += c.size
	}
	fmt.Fprintf(log, "main's caches: %s, after %s of old ones went\n", megabytes(kept), megabytes(gone))
	return errors.Join(failed...)
}

func megabytes(n int64) string { return fmt.Sprintf("%d MB", (n+500_000)/1_000_000) }
