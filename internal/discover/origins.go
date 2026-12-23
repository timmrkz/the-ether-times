package discover

import (
	"cmp"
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
// the story started, for a wider search the makers of such news, see likeAsk,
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
	// pages it takes, one for a story, its earliest, and one for a gap,
	// the closest to its question.
	why  string
	many int
	// opening is the question that writes what a story's search asks
	// with, when the run has a model, see stories.OpeningAsk.
	opening *stories.Ask
}

// search is a as Searches keeps it.
func (a asking) search() store.Search {
	s := store.Search{Key: a.story, Words: a.words, Way: a.way, From: a.made}
	if a.way == store.SearchHome {
		s.Maker = a.made
	}
	// A wider search asked again, or one of a story whose own search has
	// its opening, is asked in that.
	if a.way == store.SearchLike && a.opening == nil {
		s.Opening = a.words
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
// search Exa answered is written to the store as asked at once, see
// answered, and so is one whose answer could not be read, since Exa was
// paid for it. One that failed before it was answered is kept in
// res.searches with why, and asked again by the next run. It stops at
// the first search the month or a missing key refuses, and counts what
// it searched and spent in res. paced holds the searches to the day's
// share of the month too, as a collection's reads are, for the batch
// after one, see store.Data.Share.
func (f *Finder) origins(ctx context.Context, m *stories.Model, ask []asking, have []store.Source, leave []string, probed map[string]time.Time, paced bool, res *Result, told func(Progress)) Found {
	var out Found
	if f.Keys == nil || f.Budgets == nil || len(ask) == 0 {
		return out
	}
	k := kinds{f.Kinds}
	followed, known := k.followed(have), k.known(have)
	enough := k.enough()
	// search asks Exa with words in a's window, and says whether the run
	// goes on: a missing key or a month spent stops it.
	// paid says Exa answered and was paid, whether its answer could be
	// read or not.
	search := func(a asking, words string) (got []sources.Origin, paid bool, err error, goes bool) {
		got, cost, err := f.Kinds.Origins(ctx, f.Keys, f.Budgets, paced, words, a.from, a.to, leave)
		res.Spent += cost
		switch {
		case errors.Is(err, collect.ErrNoOrigins):
			res.Unasked = store.NoSearchKey
		case errors.Is(err, collect.ErrDaySpent):
			res.Unasked = store.SearchToday
		case errors.Is(err, store.ErrOverBudget):
			res.Unasked = store.SearchSpent
		}
		return got, err == nil || cost > 0, err, res.Unasked == "" && ctx.Err() == nil
	}
	// point takes the pages of got a's search keeps, and what each points
	// at.
	point := func(a asking, got []sources.Origin, why string) {
		// A search for sites like others spends none of its places on a
		// source the app has. One for where a story started does: it
		// started there.
		if a.many > 1 {
			got = slices.DeleteFunc(slices.Clone(got), func(o sources.Origin) bool {
				kind, address, _ := k.candidate(o.Link)
				return followed[siteOf(o.Link)] || (kind != "" && known[keyOf(kind, address)])
			})
		}
		for _, page := range pages(got, a.many, func(o sources.Origin) string { return siteOf(o.Link) }) {
			// Exa was paid for the page, so what it points at is asked
			// at once, at the weight the pickiest kind needs.
			start, ok := k.start(page.Link, why, ByExa, page.At, enough)
			switch {
			case !ok:
			case start.source != nil:
				start.source.Weight = f.Kinds[start.source.Source.Kind].Suggest
				start.source.Source.Search = a.story
				start.source.noted = []string{originKey(a.story)}
				out.Sources = append(out.Sources, *start.source)
			case followed[start.site.Site]:
			default:
				if slices.ContainsFunc(out.Sites, func(s Site) bool { return s.Site == start.site.Site }) {
					continue
				}
				start.site.search = a.story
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
		// With the model gone nothing more is asked: what Exa found
		// would go unread, and the next run asks it with the model.
		if *m == nil {
			break
		}
		opening := f.opening(ctx, m, a, res)
		words := opening.Lines
		if ctx.Err() != nil || *m == nil {
			break
		}
		if words == "" {
			// No page would answer it, an opinion or a guess: noted as
			// asked, unpaid, so it is not asked again. It failed at
			// nothing, so Searches keeps no row of it.
			probed[originKey(a.story)] = f.Store.Now()
			continue
		}
		got, paid, err, goes := search(a, words)
		kept := a.search()
		if a.way == store.SearchGap {
			// The answer to a question is on the page closest to it, not on
			// the earliest of a year.
			slices.SortStableFunc(got, func(a, b sources.Origin) int { return cmp.Compare(a.Rank, b.Rank) })
			kept.Links, kept.Data = gapLinks(got), opening.Kind == stories.Dashboard
		}
		kept.Pages = len(got)
		if words != a.words {
			kept.Opening = words
		}
		if opening.Maker != "" {
			kept.Maker = opening.Maker
		}
		if err != nil {
			kept.Pages, kept.Failed = 0, err.Error()
		}
		if paid {
			f.answered(originKey(a.story), kept, probed, res)
		}
		if !goes {
			break
		}
		if err != nil {
			// Searches says why it failed. One that failed before Exa
			// answered is asked again by the next run.
			res.fail(ByExa, err)
			if !paid {
				res.searches = append(res.searches, kept)
			}
			continue
		}
		res.Searched++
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
		point(a, got, why)
	}
	if told != nil && res.Searched > 0 {
		told(Progress{Step: StepExa, Done: len(ask), Total: len(ask)})
	}
	return out
}

// answered notes a search Exa answered, s by its key in Data.Looked, as
// asked, and writes it to the store at once, with what it gave for
// Searches. A run cut short, by a stop or by the app quitting, so never
// pays for it again, issue 219: it was written only as the run ended. A
// note the run takes back as it ends, see Find, is taken out again then.
func (f *Finder) answered(key string, s store.Search, probed map[string]time.Time, res *Result) {
	at := f.Store.Now()
	probed[key] = at
	res.searches = append(res.searches, s)
	res.written = append(res.written, key)
	err := f.Store.Update(func(d *store.Data) error {
		if d.Looked == nil {
			d.Looked = map[string]time.Time{}
		}
		d.Looked[key] = at
		d.Asked(s, at)
		return nil
	})
	if err != nil {
		res.Errors = append(res.Errors, err)
	}
}
