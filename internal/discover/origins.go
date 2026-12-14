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
	"ethertimes/internal/stories"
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

// asking is a search a run asks Exa: its key, store.Search.Key, the
// words it asks with and the window it looks in. For a story it is where
// the story started, for a wider search sites like a source, see likeAsk,
// and for one of the user's what they typed, see yoursAsk.
type asking struct {
	story, brief string
	// words are what it is asked about, made what it was made from as
	// Searches names it, the story's headline or the source's title.
	words, made string
	way         store.SearchWay
	from, to    time.Time
	// out is a story of a brief that went out, not one still on Today.
	out bool
	// why is why what it finds is suggested, and many how many of its
	// pages it takes, one for a story, its earliest.
	why  string
	many int
	// opening is the question that writes what a story's search asks
	// with, when the run has a model, see stories.OpeningAsk.
	opening *stories.Ask
	// compare asks the story both ways, see compareAsk.
	compare bool
}

// search is a as Searches keeps it.
func (a asking) search() store.Search {
	s := store.Search{Key: a.story, Words: a.words, Way: a.way, From: a.made}
	if a.way == store.SearchHome {
		s.Maker = a.made
	}
	return s
}

// originKey is how Data.Looked names a story asked where it started. A
// story is asked once, ever.
func originKey(story string) string { return store.LookedKey(story) }

// toAsk is the kept stories, see kept, that were never asked where they
// started and whose own links do not tell it, see traced, the newest
// brief first, at most room, but those the user paused on
// Searches. So every collection brings stories to ask, not only a brief
// sent, as the user asked on 12 December 2026, and Exa is asked only
// where the links run out.
func toAsk(ks []keptStory, looked map[string]time.Time, traced, paused map[string]bool, room int) []asking {
	var out []asking
	for _, k := range ks {
		if len(out) >= room {
			break
		}
		st := k.story
		if _, ok := looked[originKey(st.ID)]; ok || traced[st.ID] || paused[st.ID] {
			continue
		}
		words := wordsOf(st, k.first)
		if k.first.ID == "" || words == "" {
			continue
		}
		headline := headlineOf(st, k.first)
		opening := stories.OpeningAsk(*st, k.items)
		out = append(out, asking{story: st.ID, brief: k.brief, words: words, made: headline, way: store.SearchStory,
			from: k.first.At.Add(-originBefore), to: k.first.At.Add(originAfter), out: k.out, why: startedAt(k.brief, headline, k.out), opening: &opening})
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

// origins asks each search of ask, through the kinds that can tell,
// with what m writes for a story when there is a model, see opening,
// outside the sites of leave, and gives what the pages it takes point
// at: a source a kind knows from its link, or a site to ask, each
// pointed at enough to suggest, and named with the search's key. A
// search is noted in probed as asked once it was answered, and kept in
// res.searches with what it gave, failed or not. It stops at the first
// search the month or a missing key refuses, and counts what it
// searched and spent in res.
func (f *Finder) origins(ctx context.Context, m *stories.Model, ask []asking, have []store.Source, leave []string, probed map[string]time.Time, res *Result, told func(Progress)) Found {
	var out Found
	if f.Keys == nil || f.Budgets == nil || len(ask) == 0 {
		return out
	}
	k := kinds{f.Kinds}
	followed := k.followed(have)
	enough := k.enough()
	// search asks Exa with words in a's window, and says whether the run
	// goes on: a missing key or a month spent stops it.
	search := func(a asking, words string) ([]sources.Origin, error, bool) {
		got, cost, err := f.Kinds.Origins(ctx, f.Keys, f.Budgets, words, a.from, a.to, leave)
		res.Spent += cost
		switch {
		case errors.Is(err, collect.ErrNoOrigins):
			res.Unasked = store.NoSearchKey
		case errors.Is(err, store.ErrOverBudget):
			res.Unasked = store.SearchSpent
		}
		return got, err, res.Unasked == "" && ctx.Err() == nil
	}
	// point takes the pages of got a's search keeps, and what each points
	// at, found by the search of the comparison named compared, if any.
	point := func(a asking, got []sources.Origin, why, compared string) {
		for _, page := range pages(got, a.many, func(o sources.Origin) string { return siteOf(o.Link) }) {
			// Exa was paid for the page, so what it points at is asked
			// at once, at the weight the pickiest kind needs.
			start, ok := k.start(page.Link, why, ByExa, page.At, enough)
			switch {
			case !ok:
			case start.source != nil:
				start.source.Weight = f.Kinds[start.source.Source.Kind].Suggest
				start.source.Source.Search = a.story
				start.source.Source.Compared = compared
				start.source.noted = []string{originKey(a.story)}
				out.Sources = append(out.Sources, *start.source)
			case followed[start.site.Site]:
			default:
				if i := slices.IndexFunc(out.Sites, func(s Site) bool { return s.Site == start.site.Site }); i >= 0 {
					out.Sites[i].compared = bothWays(out.Sites[i].compared, compared)
					continue
				}
				start.site.search = a.story
				start.site.compared = compared
				start.site.noted = []string{originKey(a.story)}
				out.Sites = append(out.Sites, *start.site)
			}
		}
	}
	for i, a := range ask {
		if ctx.Err() != nil {
			break
		}
		if told != nil {
			told(Progress{Step: StepExa, Done: i, Total: len(ask)})
		}
		// A maker's search is asked only with the model, which alone
		// tells the maker's own page from a page about it.
		if a.way == store.SearchHome && *m == nil {
			continue
		}
		words, maker := f.opening(ctx, m, a, res)
		if ctx.Err() != nil {
			break
		}
		// A story of the comparison is compared only while the model is
		// there: with it gone, both searches would be the headline's.
		compare := a.compare && *m != nil
		got, err, goes := search(a, words)
		if !goes {
			break
		}
		kept := a.search()
		kept.Pages = len(got)
		if words != a.words {
			kept.Opening = words
		}
		if maker != "" {
			kept.Maker = maker
		}
		if err != nil {
			// A search that failed is asked again by the next run, and
			// Searches says why it failed.
			res.fail(ByExa, err)
			kept.Pages, kept.Failed = 0, err.Error()
			res.searches = append(res.searches, kept)
			continue
		}
		res.searches = append(res.searches, kept)
		res.Searched++
		probed[originKey(a.story)] = f.Store.Now()
		why := a.why
		if a.way == store.SearchHome {
			got = f.home(ctx, m, a.made, got, func(link string) bool { return followed[siteOf(link)] }, res)
		}
		if *m != nil && a.way == store.SearchStory {
			// Only a page the model reads as written by whoever made the
			// news is where the story started, the earliest of them.
			var by string
			got, by = f.started(ctx, m, a.made, got, res)
			if by != "" {
				why += ", by " + by
			}
		}
		if !compare {
			point(a, got, why, "")
			continue
		}
		point(a, got, why, store.CompareModel)
		// The same story asked as before the model, with its headline,
		// the earliest page taken unread, see compareAsk.
		got, err, goes = search(a, a.words)
		if !goes {
			break
		}
		if err != nil {
			res.fail(ByExa, err)
			continue
		}
		res.Searched++
		res.compared++
		point(a, got, a.why, store.CompareHeadline)
	}
	if told != nil && res.Searched > 0 {
		told(Progress{Step: StepExa, Done: len(ask), Total: len(ask)})
	}
	return out
}
