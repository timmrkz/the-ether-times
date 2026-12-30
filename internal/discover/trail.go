package discover

import (
	"context"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/page"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The trail behind a wire's items. A wire's feed carries its articles
// without their links, as all six of the user's did on 16 December 2026,
// and a page a wire links to mostly retold the news too, and links on to
// where it heard it. The user followed one wire story by hand that day,
// from mempoolbrief.com to cryptonews.net, bsc.news and bloomingbit.io,
// to the Senate's own page of the hearing. A run follows the trail the
// same way, from the wire item's own page: the model reads each page,
// says whether it is where the news started, a page that retold it or
// other news, and names the links the page cites as where its news came
// from, as a person picks the link a sentence gives as its source. Only
// those are followed, never an advertisement, a related story or a
// share button. Only Ethereum's news is followed, as Tim asked on 19
// December 2026, when a run suggested the accounts on X behind news of
// Solana and Bitcoin: a trail starts only from a story the judge held
// to be about Ethereum, see trailStarts, and a page whose news the model
// says is of another chain ends its branch, see stories.TrailJudged.
const (
	// MaxTrailPages is how many pages one run reads on the trails, so a
	// run stays short, as the user asked on 16 December 2026: Find
	// sources pressed again follows the trails left. trailPages is how
	// many one wire item's trail reads before it counts as followed.
	MaxTrailPages = 8
	trailPages    = 8
	// trailSteps is how many links from the wire item's page a trail
	// goes.
	trailSteps = 4
)

// TrailPage is a page a trail read: its link, how many links from the
// wire item's page it is, how many of its links the model was given,
// the ones it named as where the page's news came from, its verdict on
// the page and whether the page's news is of another chain, or why the
// page could not be read or judged.
type TrailPage struct {
	Link      string
	Step      int
	Offered   int
	Cited     []string
	Verdict   stories.Verdict
	Elsewhere bool
	Failed    string
}

// trailKey is the key of Data.Looked for a wire item whose trail was
// followed to its end, so it is not followed again within the month, and
// pageKey the key of a page read on a trail, read once a month.
func trailKey(link string) string { return "trail " + link }
func pageKey(link string) string  { return "page " + link }

// trailStart is a wire item whose trail is followed, the news it told,
// as the model is asked it, and the wire's name.
type trailStart struct {
	item     store.Item
	headline string
	wire     string
}

// trails follows the trail of the wires' items in briefs, the items of
// stories the user kept first and then the newest, to the pages where
// their news started, and gives what those point at, as Exa's searches
// do. It reads at most most pages, MaxTrailPages on a press. The wire's own page, and a
// page of a site that retells news, leave, is never where news started,
// only a page to follow on from. A link of a site a kind knows, like an
// account, is where the news started without reading it, and a site
// the app reads already ends the branch. An item whose trail a stop or
// the run's pages cut short is followed again by the next run.
func (f *Finder) trails(ctx context.Context, m *stories.Model, briefs []store.Brief, have []store.Source, leave []string, looked, probed map[string]time.Time, now time.Time, most int, res *Result, told func(Progress)) Found {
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
			told(Progress{Step: StepTrail, Done: read, Total: most})
		}
	}
	for _, s := range todo {
		if ctx.Err() != nil || *m == nil || read >= most {
			break
		}
		// A hop is a link to read, how far from the wire's page, and the
		// site of the page that cited it, said with what it suggests.
		type hop struct {
			link string
			step int
			from string
		}
		next := []hop{{s.item.URL, 0, s.wire}}
		// suggest takes the page at link to ask as a source, with why,
		// once a run. A site not asked, cut by a stop, takes back the
		// trail it was found on, so the next run finds it again.
		suggest := func(link, why string, noted ...string) {
			start, ok := k.start(link, why, ByWires, s.item.At, enough)
			switch {
			case !ok:
			case start.source != nil:
				start.source.noted = noted
				out.Sources = append(out.Sources, *start.source)
			case !slices.ContainsFunc(out.Sites, func(o Site) bool { return o.Site == start.site.Site }):
				start.site.noted = noted
				out.Sites = append(out.Sites, *start.site)
			}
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
			if h.step > 0 {
				if _, _, mine := k.candidate(h.link); mine {
					// An account is where the news started by itself:
					// what it is, its kind reads when it is asked. A
					// page of a site a kind knows that names no source,
					// like any on GitHub, ends the branch unread.
					suggest(h.link, startedWhy(s.wire, h.from), trailKey(s.item.URL))
					continue
				}
				if followed[sources.SiteOf(h.link)] {
					continue
				}
			}
			if read >= most || ctx.Err() != nil || *m == nil {
				cut = true
				break
			}
			at, reading := trace.Start(ctx, "read a page")
			pctx, cancel := context.WithTimeout(at, probeTime)
			l, all, err := reader.Cites(pctx, h.link)
			cancel()
			reading.End(err)
			if ctx.Err() != nil {
				cut = true
				break
			}
			read++
			res.TrailPages++
			pages = append(pages, h.link)
			tell()
			res.Trail = append(res.Trail, TrailPage{Link: h.link, Step: h.step})
			was := &res.Trail[len(res.Trail)-1]
			if err != nil {
				was.Failed = err.Error()
				continue
			}
			cites := citable(h.link, all)
			was.Offered = len(cites)
			said := make([]string, len(cites))
			for i, c := range cites {
				said[i] = c.Said
			}
			j, err := stories.JudgeTrail(ctx, *m, s.headline, stories.Page{Link: h.link, Title: l.Title, Text: l.Text}, said)
			if ctx.Err() != nil {
				cut = true
				break
			}
			if err != nil {
				was.Failed = err.Error()
				if f.gone(m, err, res) {
					cut = true
					break
				}
				continue
			}
			was.Verdict, was.Elsewhere = j.Verdict, j.Elsewhere
			for _, c := range j.Cites {
				was.Cited = append(was.Cited, cites[c].Link)
			}
			_, retold := sources.Retold(h.link, leave)
			switch {
			case j.Elsewhere:
				// News of another chain ends the branch, the wire's own
				// page too: nothing it cites is followed or suggested.
				continue
			case h.step == 0:
				// The wire's own page told the news, whatever the model
				// made of it: its links are followed.
			case j.Verdict == stories.Unrelated:
				// Other news ends the branch.
				continue
			case retold:
				// A site the user leaves out is never suggested, only
				// followed on.
			case j.Verdict == stories.Origin:
				suggest(h.link, startedWhy(s.wire, h.from), trailKey(s.item.URL), pageKey(h.link))
				continue
			default:
				// A page that retold the news is a wire of its own, as
				// the user asked on 16 December 2026: suggested, and its
				// links followed further.
				suggest(h.link, retoldWhy(s.wire, h.from), trailKey(s.item.URL), pageKey(h.link))
			}
			if h.step < trailSteps {
				// The wire's own page is said by the wire's name.
				from := s.wire
				if h.step > 0 {
					from = sources.SiteOf(h.link)
				}
				for _, c := range j.Cites {
					next = append(next, hop{cites[c].Link, h.step + 1, from})
				}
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

// startedWhy is why a page a trail found is suggested when the news
// started there: the wire whose story it was and the site that cited it.
func startedWhy(wire, from string) string {
	if from == wire {
		return "Where a story your wire " + wire + " told started"
	}
	return "Where a story your wire " + wire + " told started, cited by " + from
}

// retoldWhy is why a page a trail found is suggested when it retold the
// news: the wire whose story it was and the site that cited it.
func retoldWhy(wire, from string) string {
	if from == wire {
		return "Cited by your wire " + wire + ", telling the same story"
	}
	return "Cited by " + from + ", telling a story your wire " + wire + " told"
}

// trailStarts is the wire items of briefs whose trail was not followed
// within the month: first those of the stories the user kept, as kept
// gives them, with the story's headline, then the rest, the newest
// first, with their own title. Only the items of a story about
// Ethereum: one the judge held to be news of another chain, see
// store.Story.Elsewhere, or set aside as not about crypto is never
// followed, nor among the rest one the judge has not read.
func trailStarts(briefs []store.Brief, have []store.Source, looked map[string]time.Time, now time.Time) []trailStart {
	wire := map[int64]string{}
	for _, s := range have {
		if s.State == store.Wire {
			name := s.Name
			if name == "" {
				name = sources.SiteOf(s.Address)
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
		if !ok || it.URL == "" || taken[it.URL] {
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
		if !ethereums(*ks.story) {
			continue
		}
		for _, id := range ks.story.Told() {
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
		judged := map[string]bool{}
		for _, st := range b.Stories {
			if st.Judged != "" && ethereums(st) {
				for _, id := range st.Told() {
					judged[id] = true
				}
			}
		}
		for _, it := range b.Items {
			if judged[it.ID] {
				rest = append(rest, it)
			}
		}
	}
	slices.SortStableFunc(rest, func(a, b store.Item) int { return b.At.Compare(a.At) })
	for _, it := range rest {
		take(it, "")
	}
	return out
}

// ethereums says st may be news of Ethereum: the judge did not hold it
// to be of another chain, and grouping did not set it aside.
func ethereums(st store.Story) bool { return !st.Elsewhere && !st.Aside }

// citable is the links of the page at link the model is asked to pick
// from, at most stories.TrailCites, in the page's order: those that lead
// off its site, on https, once each, but a button that shares the page,
// whose query carries the page's own site, as six on every wire page of
// the user's report of 16 December 2026 did, a site's home page, which a
// page links to as its own navigation does, and a picture.
func citable(link string, all []page.Cite) []page.Cite {
	u, err := url.Parse(link)
	if err != nil {
		return nil
	}
	own := sources.Site(u.Hostname())
	var out []page.Cite
	for _, c := range all {
		if len(out) == stories.TrailCites {
			break
		}
		v, err := url.Parse(c.Link)
		if err != nil || v.Scheme != "https" || sources.Site(v.Hostname()) == own || shares(v, own) || strings.Trim(v.Path, "/") == "" {
			continue
		}
		switch strings.ToLower(path.Ext(v.Path)) {
		case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".avif", ".ico", ".css", ".js":
			continue
		}
		if slices.ContainsFunc(out, func(o page.Cite) bool { return o.Link == c.Link }) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// shares says whether u is a button that shares a page of site: its
// query names the site, as a share link carries the page it shares.
func shares(u *url.URL, site string) bool {
	q, err := url.QueryUnescape(u.RawQuery)
	return err == nil && strings.Contains(strings.ToLower(q), strings.ToLower(site))
}
