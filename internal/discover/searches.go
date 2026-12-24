package discover

import (
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Listed is the Searches page, ported from Speaker Trail's
// Searches screen: every search, in the order the next run takes them,
// then the others by when they were last asked, the newest first, then
// the paused ones, with the counts over the list and the sites left out.
type Listed struct {
	Rows []Row
	// All is how many searches for sources there are, Added how many found
	// one the user added, and Paused how many are paused. A question left
	// open is counted by store.Data.OpenByWeek instead.
	All, Added, Paused int
	Excluded           []Excluded
}

// Row is one search as Searches shows it: Next says the next run asks
// it, Again that a later run does, so it can be paused, Asked when it was
// last asked, zero before the first time, and Found and Added what it
// found, see store.SearchYields.
type Row struct {
	store.Search
	Next, Again  bool
	Asked        time.Time
	Found, Added int
}

// Excluded is one site left out, with how many stories the last run had
// a post that linked to it, see trace.
type Excluded struct {
	Site string
	Left int
}

// Searches is the Searches page, see Listed. The next run's searches are
// worked out by the plan a run uses, so the tab cannot say another
// order. A story's search shows the story's words, read from its brief,
// since the store keeps none, see store.Search, and one whose story is
// gone, with no words of its own, is not listed, nor is a question left
// open that store.Data.OpenCounted does not count: Find sources asked it for
// sources, before 24 December 2026. It asks nothing.
func (f *Finder) Searches() (Listed, error) {
	now := f.Store.Now()
	briefs, err := f.briefs(now)
	if err != nil {
		return Listed{}, err
	}
	sent, err := f.Store.Sent()
	if err != nil {
		return Listed{}, err
	}
	stories := kept(briefs, now)
	in := f.read(sent)
	_, ask := f.plan(briefs, in, now, MaxOrigins)
	wanted, score := gapsSaid(stories), worths(in.have, yieldOf(stories))
	// A story asked about in Brief or Queued and rejected since still
	// names its search, and one kept says it in the words it was kept in.
	said := saidOf(slices.Concat(stories, besides(briefs, storiesOf(in.searches), stories)))
	var out Listed
	f.Store.Read(func(d *store.Data) {
		yields := d.SearchYields()
		row := func(s store.Search, next bool) Row {
			s.Data = s.Data && wanted[s.Key].Data
			if (s.Way == store.SearchStory || s.Way == store.SearchGap || s.Way == store.SearchLike) && s.Words == "" {
				s.Words, s.From = said[s.Key].Words, said[s.Key].From
			}
			if b, ok := f.builtIn(s.Key); ok {
				s.Words, s.From = b.Words, b.From
			}
			// What Exa was asked, the model's opening when it wrote one, but
			// a question research left open is shown as research asked it.
			if s.Opening != "" && (s.Way != store.SearchGap || s.Words == "") {
				s.Words = s.Opening
			}
			y := yields[s.Key]
			at := d.Looked[store.LookedKey(s.Key)]
			return Row{Search: s, Next: next, Again: askedAgain(s, at, score), Asked: at, Found: y.Found, Added: y.Added}
		}
		taken := map[string]bool{}
		for _, a := range ask {
			s := a.search()
			if had := d.Search(s.Key); had != nil {
				s.Added, s.Pages, s.Failed = had.Added, had.Pages, had.Failed
			}
			taken[s.Key] = true
			out.Rows = append(out.Rows, row(s, true))
		}
		var rest []Row
		for _, s := range d.Searches {
			if _, counted := d.OpenCounted(s); s.Way == store.SearchGap && !counted {
				continue
			}
			if !s.Removed && !taken[s.Key] {
				if r := row(*s, false); r.Words != "" || r.From != "" {
					rest = append(rest, r)
				}
			}
			taken[s.Key] = true
		}
		// A built-in search the runs have not asked yet, nor the user
		// paused or removed, waits for the room of a run.
		for _, b := range f.BuiltIn {
			if !taken[b.Key] {
				rest = append(rest, row(b, false))
			}
		}
		slices.SortStableFunc(rest, func(a, b Row) int {
			if a.Paused != b.Paused {
				if a.Paused {
					return 1
				}
				return -1
			}
			return b.Asked.Compare(a.Asked)
		})
		out.Rows = append(out.Rows, rest...)
		for _, r := range out.Rows {
			if r.Way == store.SearchGap {
				continue
			}
			out.All++
			if r.Added > 0 {
				out.Added++
			}
			if r.Paused {
				out.Paused++
			}
		}
		var left map[string]int
		if d.Found != nil {
			left = d.Found.Left
		}
		for _, site := range d.Excluded.Leave(sources.Retellers) {
			out.Excluded = append(out.Excluded, Excluded{Site: site, Left: left[site]})
		}
	})
	return out, nil
}

// askedAgain says whether a later run asks s, last asked at asked, by the
// rules of plan: one never asked, one of the user's or built in, every few
// briefs, and one that still brings stories, see strongAsk. Every other
// search is asked once, and a question left open by its story's own
// research alone.
func askedAgain(s store.Search, asked time.Time, score map[string]worth) bool {
	switch s.Way {
	case store.SearchGap:
		return false
	case store.SearchYours, store.SearchBuilt:
		return true
	case store.SearchLike:
		return asked.IsZero() || s.Opening != "" && score[s.Key].stories > 0
	default:
		return asked.IsZero()
	}
}

// storiesOf is the IDs of the stories searches were made from, read from
// their keys, see store.Search.
func storiesOf(searches []store.Search) map[string]bool {
	out := map[string]bool{}
	for _, s := range searches {
		switch s.Way {
		case store.SearchStory:
			out[s.Key] = true
		case store.SearchLike:
			out[strings.TrimPrefix(s.Key, store.LikeKey(""))] = true
		case store.SearchGap:
			story, _, _ := strings.Cut(strings.TrimPrefix(s.Key, "gap "), " ")
			out[story] = true
		}
	}
	return out
}

// saidOf is the words and the headline of every story of ks, by the key
// of each search made from it. The headline is the story's own, "" for
// one that never got one: its first post's words, which may be no more
// than a link, say less than what Exa was asked.
func saidOf(ks []keptStory) map[string]store.Search {
	out := gapsSaid(ks)
	for _, k := range ks {
		if k.first.ID != "" {
			said := store.Search{Words: wordsOf(k.story, k.first), From: headlineOf(k.story, store.Item{})}
			out[k.story.ID], out[store.LikeKey(k.story.ID)] = said, said
		}
	}
	return out
}
