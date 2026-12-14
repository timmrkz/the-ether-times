package discover

import (
	"slices"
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
	// All is how many searches there are, Added how many found a source
	// the user added, and Paused how many are paused.
	All, Added, Paused int
	Excluded           []Excluded
}

// Row is one search as Searches shows it: Next says the next run asks
// it, Asked when it was last asked, zero before the first time, and
// Found and Added what it found, see store.SearchYields.
type Row struct {
	store.Search
	Next         bool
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
// since the store keeps none, see store.Search. It asks nothing.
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
	judged := f.model() != nil
	_, ask := f.plan(briefs, in, now, judged, judged && in.compared.IsZero())
	said := map[string]store.Search{}
	for _, k := range stories {
		if k.first.ID != "" {
			said[k.story.ID] = store.Search{Words: wordsOf(k.story, k.first), From: headlineOf(k.story, k.first)}
		}
	}
	var out Listed
	f.Store.Read(func(d *store.Data) {
		yields := d.SearchYields()
		row := func(s store.Search, next bool) Row {
			if s.Way == store.SearchStory && s.Words == "" {
				s.Words, s.From = said[s.Key].Words, said[s.Key].From
			}
			if b, ok := f.builtIn(s.Key); ok {
				s.Words, s.From = b.Words, b.From
			}
			// What Exa was asked, the model's opening when it wrote one.
			if s.Opening != "" {
				s.Words = s.Opening
			}
			y := yields[s.Key]
			return Row{Search: s, Next: next, Asked: d.Looked[store.LookedKey(s.Key)], Found: y.Found, Added: y.Added}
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
			if !s.Removed && !taken[s.Key] {
				rest = append(rest, row(*s, false))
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

// gone says whether the wider search of key, "like " and a source's kind
// and address, looks for sites like a source the app no longer has, or
// has removed, so its search and when it was asked can go.
func gone(sources []*store.Source, key string) bool {
	return !slices.ContainsFunc(sources, func(s *store.Source) bool {
		return s.State != store.Removed && "like "+keyOf(s.Kind, s.Address) == key
	})
}
