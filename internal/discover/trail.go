package discover

import (
	"context"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/page"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The trail behind a wire's items: a page a wire links to mostly retold
// the news too, and links on to where it heard it, as the user followed
// a wire's story by hand on 16 December 2026, from mempoolbrief.com to
// cryptonews.net, bsc.news and bloomingbit.io, to the Senate's own page
// of the hearing. A run follows the links the same way, page after page,
// and the model reads each page as where the news started, a page that
// retold it, whose links are followed on, or other news, where the trail
// ends.
const (
	// MaxTrailPages is how many pages one run reads on the trails, and
	// trailPages how many one wire item's trail reads, so one item does
	// not take a run's pages.
	MaxTrailPages = 24
	trailPages    = 8
	// trailSteps is how many links from the wire item a trail goes, and
	// trailFan how many links of each page that retold the news it
	// follows, the first in the page's order, where a page cites.
	trailSteps = 4
	trailFan   = 3
)

// trailKey is the key of Data.Looked for a wire item whose trail was
// followed to its end, so it is not followed again within the month.
func trailKey(link string) string { return "trail " + link }

// trailStart is a wire item whose links a trail follows, and the news it
// told, as the model is asked it.
type trailStart struct {
	item     store.Item
	headline string
	wire     string
}

// trails follows the links of the wires' items in briefs, the items of
// stories the user kept first and then the newest, to the pages where
// their news started, and gives what those point at, as Exa's searches
// do. It reads at most MaxTrailPages pages. A page of a site a kind
// knows, like a repository, is where the news started without reading
// it, and one of a site that retells news, leave, is followed on
// without asking the model. An item whose trail a stop or the run's
// pages cut short is followed again by the next run.
func (f *Finder) trails(ctx context.Context, m *stories.Model, briefs []store.Brief, have []store.Source, leave []string, looked, probed map[string]time.Time, now time.Time, res *Result, told func(Progress)) Found {
	var out Found
	todo := trailStarts(briefs, have, looked, now)
	if len(todo) == 0 || *m == nil {
		return out
	}
	k := kinds{f.Kinds}
	followed := k.followed(have)
	enough := k.enough()
	reader := page.Reader{Client: f.Client}
	seen := map[string]bool{}
	read := 0
	tell := func() {
		if told != nil {
			told(Progress{Step: StepTrail, Done: read, Total: MaxTrailPages})
		}
	}
	tell()
	for _, s := range todo {
		if ctx.Err() != nil || *m == nil || read == MaxTrailPages {
			break
		}
		type hop struct {
			link string
			step int
		}
		var next []hop
		for _, l := range cites(s.item.Links, trailFan+1) {
			next = append(next, hop{l, 1})
		}
		var pages []string
		cut := false
		for len(next) > 0 && len(pages) < trailPages {
			h := next[0]
			next = next[1:]
			if seen[h.link] {
				continue
			}
			seen[h.link] = true
			if when, ok := looked[pageKey(h.link)]; ok && now.Sub(when) < Accepted {
				continue
			}
			why := "Where a story your wire " + s.wire + " told started"
			if kind, _, _ := k.candidate(h.link); kind != "" {
				// A repository or an account is where the news started
				// by itself: what it is, its kind reads when it is asked.
				if start, ok := k.start(h.link, why, ByWires, s.item.At, enough); ok && start.source != nil {
					start.source.noted = []string{trailKey(s.item.URL)}
					out.Sources = append(out.Sources, *start.source)
				}
				continue
			}
			if followed[siteOf(h.link)] {
				continue
			}
			if read == MaxTrailPages || ctx.Err() != nil || *m == nil {
				cut = true
				break
			}
			pctx, cancel := context.WithTimeout(ctx, probeTime)
			l, err := reader.Follow(pctx, h.link, "")
			cancel()
			if ctx.Err() != nil {
				cut = true
				break
			}
			read++
			res.TrailPages++
			pages = append(pages, h.link)
			tell()
			if err != nil {
				continue
			}
			on := func() {
				if h.step < trailSteps {
					for _, c := range cites(linksOff(h.link, l.Links), trailFan) {
						next = append(next, hop{c, h.step + 1})
					}
				}
			}
			if _, retold := sources.Retold(h.link, leave); retold {
				on()
				continue
			}
			j, err := stories.JudgePage(ctx, *m, s.headline, stories.Page{Link: h.link, Title: l.Title, Text: l.Text})
			if ctx.Err() != nil {
				cut = true
				break
			}
			if err != nil {
				if f.gone(m, err, res) {
					cut = true
					break
				}
				continue
			}
			switch j.Verdict {
			case stories.Origin:
				start, ok := k.start(h.link, why, ByWires, s.item.At, enough)
				switch {
				case !ok:
				case start.source != nil:
					start.source.noted = []string{trailKey(s.item.URL), pageKey(h.link)}
					out.Sources = append(out.Sources, *start.source)
				case !slices.ContainsFunc(out.Sites, func(o Site) bool { return o.Site == start.site.Site }):
					// A site not asked, cut by a stop, takes back the
					// trail it was found on, so the next run finds it again.
					start.site.noted = []string{trailKey(s.item.URL), pageKey(h.link)}
					out.Sites = append(out.Sites, *start.site)
				}
			case stories.Retelling:
				on()
			}
		}
		if cut {
			break
		}
		// A trail followed to its end is not followed again within the
		// month, nor is a page on it read again by another item's.
		probed[trailKey(s.item.URL)] = now
		for _, p := range pages {
			probed[pageKey(p)] = now
		}
	}
	return out
}

// trailStarts is the wire items of briefs with links, whose trail was
// not followed within the month: first those of the stories the user
// kept, as kept gives them, with the story's headline, then the rest,
// the newest first, with their own title.
func trailStarts(briefs []store.Brief, have []store.Source, looked map[string]time.Time, now time.Time) []trailStart {
	wire := map[int64]string{}
	for _, s := range have {
		if s.State == store.Wire {
			name := s.Name
			if name == "" {
				name = siteOf(s.Address)
			}
			wire[s.ID] = name
		}
	}
	if len(wire) == 0 {
		return nil
	}
	var out []trailStart
	taken := map[string]bool{}
	take := func(it store.Item, headline string) {
		name, ok := wire[it.Source]
		if !ok || len(it.Links) == 0 || it.URL == "" || taken[it.URL] {
			return
		}
		if when, ok := looked[trailKey(it.URL)]; ok && now.Sub(when) < Accepted {
			return
		}
		if headline == "" {
			headline = it.Title
		}
		if headline == "" {
			return
		}
		taken[it.URL] = true
		out = append(out, trailStart{item: it, headline: headline, wire: name})
	}
	for _, ks := range kept(briefs, now) {
		for _, id := range ks.story.Items {
			if it, ok := ks.items[id]; ok {
				take(it, ks.story.Headline)
			}
		}
	}
	var rest []store.Item
	for _, b := range briefs {
		if b.Window.To.Before(now.Add(-Accepted)) {
			continue
		}
		rest = append(rest, b.Items...)
	}
	slices.SortStableFunc(rest, func(a, b store.Item) int { return b.At.Compare(a.At) })
	for _, it := range rest {
		take(it, "")
	}
	return out
}

// cites is the first n of links that may cite a piece of news: a page
// of a site, not its home page, which a page links to as its own
// navigation does, nor a picture.
func cites(links []string, n int) []string {
	var out []string
	for _, l := range links {
		if len(out) == n {
			break
		}
		u, err := url.Parse(l)
		if err != nil || strings.Trim(u.Path, "/") == "" {
			continue
		}
		switch strings.ToLower(path.Ext(u.Path)) {
		case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".avif", ".ico", ".css", ".js":
			continue
		}
		out = append(out, l)
	}
	return out
}
