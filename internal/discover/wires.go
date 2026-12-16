package discover

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/page"
	"ethertimes/internal/store"
)

// MaxWirePages is how many pages of wires' items one run reads at most,
// the newest first, and wireLinks how many links of one page are kept,
// those that lead off the wire's site, as a feed keeps of an article.
const (
	MaxWirePages = 16
	wireLinks    = 20
	// wireReaders is how many pages are read at a time.
	wireReaders = 4
)

// wirePageKey is the key of Data.Looked for the page of a wire's item,
// read once, so a page with no link out is not read again.
func wirePageKey(link string) string { return "page " + link }

// wirePages reads the pages of the wires' items in briefs that came with
// no link, at most MaxWirePages, the newest first, each once, through
// Client, and keeps the links that lead off the wire's site on the item,
// in its brief, for Candidates to count. A wire's feed carries the
// article without its links, as the user's report of 16 December 2026
// showed for all of their six, so its page is where the trail is. It
// gives the briefs with the links in them and how many pages it read.
func (f *Finder) wirePages(ctx context.Context, briefs []store.Brief, have []store.Source, looked, probed map[string]time.Time, now time.Time) ([]store.Brief, int) {
	wire := map[int64]bool{}
	for _, s := range have {
		if s.State == store.Wire {
			wire[s.ID] = true
		}
	}
	type at struct{ brief, item int }
	var todo []at
	for bi, b := range briefs {
		if b.Window.To.Before(now.Add(-Accepted)) {
			continue
		}
		for ii, it := range b.Items {
			if !wire[it.Source] || len(it.Links) > 0 || it.URL == "" {
				continue
			}
			if when, ok := looked[wirePageKey(it.URL)]; ok && now.Sub(when) < Accepted {
				continue
			}
			todo = append(todo, at{bi, ii})
		}
	}
	slices.SortStableFunc(todo, func(a, b at) int {
		return briefs[b.brief].Items[b.item].At.Compare(briefs[a.brief].Items[a.item].At)
	})
	todo = todo[:min(len(todo), MaxWirePages)]
	if len(todo) == 0 {
		return briefs, 0
	}
	reader := page.Reader{Client: f.Client}
	got := make([][]string, len(todo))
	read := make([]bool, len(todo))
	work := make(chan int)
	var wg sync.WaitGroup
	for range min(wireReaders, len(todo)) {
		wg.Go(func() {
			for i := range work {
				it := briefs[todo[i].brief].Items[todo[i].item]
				pctx, cancel := context.WithTimeout(ctx, probeTime)
				l, err := reader.Follow(pctx, it.URL, "")
				cancel()
				if ctx.Err() != nil {
					continue
				}
				// A page that could not be read counts as read: it is
				// asked again a month later, as a site is.
				read[i] = true
				if err == nil {
					got[i] = linksOff(it.URL, l.Links)
				}
			}
		})
	}
	for i := range todo {
		if ctx.Err() != nil {
			break
		}
		work <- i
	}
	close(work)
	wg.Wait()
	n := 0
	links := map[string]map[string][]string{}
	for i, t := range todo {
		if !read[i] {
			continue
		}
		n++
		it := &briefs[t.brief].Items[t.item]
		probed[wirePageKey(it.URL)] = now
		if len(got[i]) == 0 {
			continue
		}
		it.Links = got[i]
		id := briefs[t.brief].ID
		if links[id] == nil {
			links[id] = map[string][]string{}
		}
		links[id][it.ID] = got[i]
	}
	for id, byItem := range links {
		// What was read stays read even when the brief cannot be
		// written: the next run finds the item with no links and reads
		// its page a month later, which loses nothing but its links.
		_ = f.Store.UpdateBrief(id, func(b *store.Brief) error {
			for i := range b.Items {
				if l, ok := byItem[b.Items[i].ID]; ok && len(b.Items[i].Links) == 0 {
					b.Items[i].Links = l
				}
			}
			return nil
		})
	}
	return briefs, n
}

// linksOff is links of the page at link that lead off its site, once
// each, at most wireLinks, but a button that shares the page: a link
// whose query carries the page's own site, like a post on X, Telegram or
// WhatsApp written with the page's address. The user's report of 16
// December 2026 had six of them on every wire page, and no other link
// on most.
func linksOff(link string, links []string) []string {
	u, err := url.Parse(link)
	if err != nil {
		return nil
	}
	own := sources.Site(u.Hostname())
	var out []string
	for _, l := range links {
		if len(out) == wireLinks {
			break
		}
		v, err := url.Parse(l)
		if err != nil || v.Scheme != "https" || sources.Site(v.Hostname()) == own || shares(v, own) || slices.Contains(out, l) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// shares says whether u is a button that shares a page of site: its
// query names the site, as a share link carries the page it shares.
func shares(u *url.URL, site string) bool {
	q, err := url.QueryUnescape(u.RawQuery)
	return err == nil && strings.Contains(strings.ToLower(q), strings.ToLower(site))
}
