package discover

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// MaxOrigins is how many stories one run asks where they started, the
// newest first, so a run costs at most 12 searches, about 8 cents.
const MaxOrigins = 12

// A search for where a story started looks from three days before its
// first item to a day after, since news is mostly posted about within
// days of when it started.
const (
	originBefore = 3 * 24 * time.Hour
	originAfter  = 24 * time.Hour
)

// asking is a story a run asks where it started: its brief, the words it
// asks with and the window it looks in.
type asking struct {
	story, brief string
	// words are what it is asked about, headline what Sources names it.
	words, headline string
	from, to        time.Time
	// out is a story of a brief that went out, not one still on Today.
	out bool
	// like is the title of the source a wider search asks for sites
	// like, see likeAsk, and many how many of its pages it takes, one
	// for a story, its earliest.
	like string
	many int
}

// originKey is how Data.Looked names a story asked where it started. A
// story is asked once, ever.
func originKey(story string) string { return "origin " + story }

// toAsk is the stories of the briefs of the last Accepted that were
// never asked where they started, the newest brief first, at most
// MaxOrigins: of a brief that went out the stories it ran, in its order,
// and of one that did not, like Today's, every story in the brief or in
// Undecided, the brief's first. A story rejected or left out is not
// asked. So every collection brings stories to ask, not only a brief
// sent, as the user asked on 12 December 2026.
func toAsk(briefs []store.Brief, looked map[string]time.Time, now time.Time) []asking {
	var out []asking
	for i := len(briefs) - 1; i >= 0 && len(out) < MaxOrigins; i-- {
		b := briefs[i]
		if b.Window.To.Before(now.Add(-Accepted)) {
			continue
		}
		sent := b.Out()
		order := slices.Clone(b.Order)
		if !sent {
			for _, st := range b.Stories {
				if !slices.Contains(order, st.ID) && review.Group(st) == review.GroupUndecided {
					order = append(order, st.ID)
				}
			}
		}
		items := make(map[string]store.Item, len(b.Items))
		for _, it := range b.Items {
			items[it.ID] = it
		}
		stories := make(map[string]*store.Story, len(b.Stories))
		for j := range b.Stories {
			stories[b.Stories[j].ID] = &b.Stories[j]
		}
		for _, id := range order {
			if len(out) == MaxOrigins {
				break
			}
			st := stories[id]
			if st == nil || (!sent && review.Group(*st) == review.GroupLeftOut) {
				continue
			}
			if _, ok := looked[originKey(st.ID)]; ok {
				continue
			}
			var first store.Item
			for _, iid := range st.Items {
				if it, ok := items[iid]; ok && (first.ID == "" || it.At.Before(first.At)) {
					first = it
				}
			}
			words := wordsOf(st, first)
			if first.ID == "" || words == "" {
				continue
			}
			out = append(out, asking{story: st.ID, brief: b.ID, words: words, headline: headlineOf(st, first),
				from: first.At.Add(-originBefore), to: first.At.Add(originAfter), out: sent})
		}
	}
	return out
}

// wordsOf is what a story is asked about: the wording of it that went
// out, headline and blurb, since the headline alone is a couple of
// words, or its headline, or its first item's title.
func wordsOf(st *store.Story, first store.Item) string {
	if d, ok := st.Chosen(); ok && d.Headline != "" {
		return strings.TrimSpace(d.Headline + ". " + d.Blurb)
	}
	if st.Headline != "" {
		return st.Headline
	}
	return first.Title
}

// headlineOf is a story as Sources names it: the headline that went out,
// or its own, or its first item's title.
func headlineOf(st *store.Story, first store.Item) string {
	if d, ok := st.Chosen(); ok && d.Headline != "" {
		return d.Headline
	}
	if st.Headline != "" {
		return st.Headline
	}
	return first.Title
}

// startedAt is why a source found where a story started is suggested:
// the story by its headline, and the brief it was in, or the day's
// stories for one that did not go out.
func startedAt(brief, headline string, out bool) string {
	if !out {
		return "“" + headline + "” started here, in the stories of " + dayOf(brief)
	}
	return "“" + headline + "” started here, in the brief of " + dayOf(brief)
}

// origins asks where each story of ask started, through the kinds that
// can tell, and gives what the earliest page of each points at: a source
// a kind knows from its link, or a site to ask, each pointed at enough
// to suggest. A story is noted in probed as asked once it was answered.
// It stops at the first search the month or a missing key refuses, and
// counts what it searched and spent in res.
func (f *Finder) origins(ctx context.Context, ask []asking, have []store.Source, probed map[string]time.Time, res *Result, told func(Progress)) Found {
	var out Found
	if f.Keys == nil || f.Budgets == nil || len(ask) == 0 {
		return out
	}
	k := kinds{f.Kinds}
	followed := k.followed(have)
	enough := 0
	for _, kd := range f.Kinds {
		enough = max(enough, kd.Suggest)
	}
	for i, a := range ask {
		if ctx.Err() != nil {
			break
		}
		if told != nil {
			told(Progress{Step: StepExa, Done: i, Total: len(ask)})
		}
		got, cost, err := f.Kinds.Origins(ctx, f.Keys, f.Budgets, a.words, a.from, a.to)
		res.Spent += cost
		switch {
		case errors.Is(err, collect.ErrNoOrigins):
			res.Unasked = store.NoSearchKey
		case errors.Is(err, store.ErrOverBudget):
			res.Unasked = store.SearchSpent
		}
		if res.Unasked != "" || ctx.Err() != nil {
			break
		}
		if err != nil {
			// A search that failed is asked again by the next run.
			res.fail(ByExa, err)
			continue
		}
		res.Searched++
		probed[originKey(a.story)] = f.Store.Now()
		if len(got) == 0 {
			continue
		}
		why := startedAt(a.brief, a.headline, a.out)
		if a.like != "" {
			why = likeWhy(a.like)
		}
		for _, page := range pages(got, a.many, func(o sources.Origin) string { return siteOf(o.Link) }) {
			kind, address, mine := k.candidate(page.Link)
			switch {
			case kind != "":
				if need := f.Kinds[kind].Suggest; need > 0 && f.Kinds[kind].Paid == "" {
					out.Sources = append(out.Sources, Candidate{Source: store.Source{Kind: kind, Address: address, Why: why, By: ByExa}, Weight: need, noted: []string{originKey(a.story)}})
				}
			case !mine:
				site := siteOf(page.Link)
				if site == "" || followed[site] || slices.ContainsFunc(out.Sites, func(s Site) bool { return s.Site == site }) {
					continue
				}
				out.Sites = append(out.Sites, Site{Site: site, Link: page.Link, Weight: enough, Stories: 1, By: ByExa, Why: why, at: page.At, noted: []string{originKey(a.story)}})
			}
		}
	}
	if told != nil && res.Searched > 0 {
		told(Progress{Step: StepExa, Done: len(ask), Total: len(ask)})
	}
	return out
}
