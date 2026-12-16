package discover

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// StepRead is the step after the searches and the sites: it reads each
// source found once before it is suggested.
const StepRead Step = "read"

// Pushed is how recent the pages a like search asks for are, so what it
// finds is still being written.
const Pushed = 30 * 24 * time.Hour

// Read is how far back a source found is read before it is suggested.
const Read = 90 * 24 * time.Hour

// newest reads src once, through its kind's reader, from Read back, and
// gives its newest item, and whether it is worth suggesting: it gave an
// item, or it cannot be read here, a kind without its key, which the
// person adding it then gives, or a kind that costs money to read, an
// account on X, which is suggested unread, held to its budget, see room.
func (f *Finder) newest(ctx context.Context, src store.Source) (*store.Newest, []string, bool) {
	table := f.Reading
	if table == nil {
		table = collect.Readers(f.Client)
	}
	k := table[src.Kind]
	if k.Reader == nil || k.Paid != "" {
		return nil, nil, true
	}
	req := sources.Request{Source: src, Since: f.Store.Now().Add(-Read)}
	if k.Key != "" {
		if f.Keys == nil {
			return nil, nil, true
		}
		key, err := f.Keys.Get(k.Key)
		if err != nil {
			return nil, nil, true
		}
		req.Key = key
	}
	rctx, cancel := context.WithTimeout(ctx, probeTime)
	defer cancel()
	res, err := read(rctx, k.Reader, req)
	if err != nil || len(res.Items) == 0 {
		return nil, nil, false
	}
	items := slices.Clone(res.Items)
	slices.SortStableFunc(items, func(a, b store.Item) int { return b.At.Compare(a.At) })
	var titles []string
	for _, it := range items {
		if t := strings.TrimSpace(it.Title); t != "" {
			titles = append(titles, t)
		}
	}
	last := items[0]
	// Only its title, never a post's text, which is a person's words
	// kept as long as the source.
	return &store.Newest{Title: last.Title, At: last.At, URL: last.URL}, titles, true
}

// read asks a reader behind a recover, so a reader's fault leaves its
// source out and not the run.
func read(ctx context.Context, r sources.Reader, req sources.Request) (res sources.Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = errors.New("the reader failed")
		}
	}()
	return r.Read(ctx, req)
}

// forget takes out of looked what no longer counts: a story asked where
// it started, and the page of a wire's item read, once past Accepted,
// which no run reads again, and a source asked for its related once
// Asked has passed. A
// wider search and one of the user's stay, since their turn comes again
// by the briefs sent since, see again.
func forget(looked map[string]time.Time, now time.Time) {
	for k, at := range looked {
		switch {
		case strings.HasPrefix(k, originKey("like ")) || strings.HasPrefix(k, originKey("yours ")) || strings.HasPrefix(k, originKey("built ")) || strings.HasPrefix(k, originKey("home ")):
		case (strings.HasPrefix(k, "origin ") || strings.HasPrefix(k, "page ") || strings.HasPrefix(k, "trail ")) && now.Sub(at) > Accepted,
			strings.HasPrefix(k, "related ") && now.Sub(at) >= Asked:
			delete(looked, k)
		}
	}
}
