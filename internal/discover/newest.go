package discover

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// StepRead is the step after the searches and the sites: it reads each
// source found once before it is suggested.
const StepRead Step = "read"

// Pushed is how recent the pages a like search asks for are, so what it
// finds is still being written.
const Pushed = 30 * 24 * time.Hour

// Read is how far back a source found is read before it is suggested.
const Read = 90 * 24 * time.Hour

// ahead is how far past the moment it is read an item may be dated and
// still count. A day leaves room for a time zone written wrong. A post
// dated months ahead, like a page of notes the site dated for later,
// says nothing of when the site last published, and would make one
// that publishes no news look alive.
const ahead = 24 * time.Hour

// readers is the table whose readers read what a run found, see
// Finder.Reading.
func (f *Finder) readers() collect.Kinds {
	if f.Reading != nil {
		return f.Reading
	}
	return collect.Readers(f.Client)
}

// newest reads src once, through its kind's reader, from Read back, and
// gives its newest item, the titles of its items, those of the last
// Accepted, to tell a copy of a source the app reads, see copied, and
// why it is not worth suggesting, "" when it is: Quiet for one that gave
// no item dated no later than ahead from now, and NotEnglish for one that
// writes in another language, see english.go. It is worth it unread when
// it cannot be read here, a kind without its key, which the
// person adding it then gives, or a kind that costs money to read, an
// account on X, which is suggested unread, held to its budget, see room.
// A src that moved takes the address it is at now, see
// sources.Result.Address: a story links to a renamed repository by its
// old name, and the app may have it by its new one.
func (f *Finder) newest(ctx context.Context, src *store.Source) (*store.Newest, []string, []store.Item, string) {
	k := f.readers()[src.Kind]
	if k.Reader == nil || k.Paid != "" {
		return nil, nil, nil, ""
	}
	now := f.Store.Now()
	req := sources.Request{Source: *src, Since: now.Add(-Read)}
	if k.Key != "" {
		if f.Keys == nil {
			return nil, nil, nil, ""
		}
		key, err := f.Keys.Get(k.Key)
		if err != nil {
			return nil, nil, nil, ""
		}
		req.Key = key
	}
	ctx, reading := trace.Start(ctx, "read a source", trace.Word("kind", string(src.Kind)))
	rctx, cancel := context.WithTimeout(ctx, probeTime)
	defer cancel()
	res, err := read(rctx, k.Reader, req)
	reading.Know(trace.Int("found", len(res.Items)))
	reading.End(err)
	if err != nil {
		return nil, nil, nil, Quiet
	}
	if res.Address != "" {
		src.Address = res.Address
	}
	items := slices.DeleteFunc(slices.Clone(res.Items), func(it store.Item) bool { return it.At.After(now.Add(ahead)) })
	if len(items) == 0 {
		return nil, nil, nil, Quiet
	}
	slices.SortStableFunc(items, func(a, b store.Item) int { return b.At.Compare(a.At) })
	if inOther(items) {
		return nil, nil, nil, NotEnglish
	}
	var titles []string
	var recent []store.Item
	for _, it := range items {
		if t := strings.TrimSpace(it.Title); t != "" {
			titles = append(titles, t)
		}
		if it.At.After(now.Add(-Accepted)) {
			recent = append(recent, it)
		}
	}
	last := items[0]
	// A post dated a few hours ahead is newest as of now, as Collect
	// dates it, see collect's fresh.
	if last.At.After(now) {
		last.At = now
	}
	// Only its title, never a post's text, which is a person's words
	// kept as long as the source.
	return &store.Newest{Title: last.Title, At: last.At, URL: last.URL}, titles, recent, ""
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
// which no run reads again, and what an older version noted of a source
// asked for its related, which nothing asks any more. One of the user's
// and a site asked stay, since their turn comes again by the briefs sent
// since, see waited, and so does a wider search, which goes with its row,
// see find. A question research searched for stays for the weeks Searches
// counts it in.
func forget(looked map[string]time.Time, now time.Time) {
	for k, at := range looked {
		switch {
		case strings.HasPrefix(k, originKey("like ")) || strings.HasPrefix(k, originKey("yours ")) || strings.HasPrefix(k, originKey("built ")) || strings.HasPrefix(k, originKey("home ")):
		case strings.HasPrefix(k, originKey("gap ")):
			if now.Sub(at) >= (store.OpenDays+1)*24*time.Hour {
				delete(looked, k)
			}
		case (strings.HasPrefix(k, "origin ") || strings.HasPrefix(k, "page ") || strings.HasPrefix(k, "trail ")) && now.Sub(at) > Accepted,
			strings.HasPrefix(k, "related "),
			strings.HasPrefix(k, homeKey("")) && now.Sub(at) > HomeAgain:
			delete(looked, k)
		}
	}
}

// readPosts are the pages the sources the app reads gave in the last
// Accepted, by stories.PageKey: each item of the briefs that is a page
// of its own source's site, see siteOf. A page another site's post
// links to, or an Exa search found, is no page of the source that
// carried it, so a first-hand site Exa found is never taken for a copy.
func readPosts(briefs []store.Brief, have []store.Source) map[string]bool {
	sites := make(map[int64]string, len(have))
	for _, s := range have {
		sites[s.ID] = siteOf(s.Address)
	}
	out := map[string]bool{}
	for _, b := range briefs {
		for _, it := range b.Items {
			site := sites[it.Source]
			if site == "" || siteOf(it.URL) != site {
				continue
			}
			if k := stories.PageKey(it.URL); k != "" {
				out[k] = true
			}
		}
	}
	return out
}

// copied says a source found is a copy of one the app reads: most of
// its posts of the last Accepted lead to pages a source the app reads
// gave already, seen, like a feed of the Ethereum Foundation's blog at
// another address, issue 313. Comparing addresses missed it. A source
// that carries a few of them among its own posts is no copy.
func copied(recent []store.Item, seen map[string]bool) bool {
	n := 0
	for _, it := range recent {
		if k := stories.PageKey(it.URL); k != "" && seen[k] {
			n++
		}
	}
	return n > 0 && 2*n > len(recent)
}
