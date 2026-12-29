package stories

import (
	"slices"

	"ethertimes/internal/store"
)

// A story grouped wrongly was wrong all day: Plan moves a story whole, so it only
// ever grew. On 29 December 2026 one of 19 posts on three events took in four more
// at the next Collect, by when the ties that had made it held no longer. So a story
// that is the app's alone is grouped again whenever a new post comes in, from the post it is
// told by, and the app puts its own mistake right. See
// docs/decisions/2026-12-15-stories-grouped-by-ties.md.

// Moved is an item grouping took out of the story From and put into To.
type Moved struct {
	Item string `json:"item"`
	From string `json:"from"`
	To   string `json:"to"`
}

// appsAlone says s holds what grouping gave it and nothing was made of it yet: it
// is not in the brief, the user neither merged nor split it, chose a post for its
// headline, noted nor wrote anything, no work of Research or Write began on it,
// and the judge parted nothing from it. One rejected or queued by its headline is
// still the app's grouping, and keeps what the act was on, see heldBy. What only
// the log says of a story is store.WorkedOn.
func appsAlone(s store.Story) bool {
	return len(s.Items) > 1 && !s.Own() && !s.Aside && !s.Done && s.State != store.StateBrief && s.State != store.StateAccept && s.State != store.StateRemoved &&
		len(s.Merged) == 0 && len(s.Came) == 0 && len(s.Apart) == 0 && len(s.Parted) == 0 &&
		s.Main == "" && s.Note == "" && s.HandEdit == nil && len(s.Edits) == 0 &&
		s.Began == 0 && s.Landed == 0 && len(s.Drafts) == 0 && s.Research == nil
}

// heldBy is the items of s it is never without: the one that gave its headline,
// which is what an act on its row was about, and the posts the user bookmarked.
func heldBy(s store.Story, items map[string]store.Item) []string {
	told := s.Told()
	head := max(0, slices.IndexFunc(told, func(id string) bool { return Headline(items[id]) == s.Headline }))
	out := []string{told[head]}
	for _, id := range s.Items {
		if id != out[0] && picked(items[id]) {
			out = append(out, id)
		}
	}
	return out
}

// opened is the stories of b that are grouped again, each by what it keeps, see
// appsAlone and heldBy, but for those the user worked on, by the log. Past news
// stays as it is, see Plan, and so does a story
// with an item nothing measured the meaning of: no tie there is no sign of two
// events.
func opened(b *store.Brief, points map[string][]float32, worked map[string]bool) map[string][]string {
	out := map[string][]string{}
	if len(points) == 0 {
		return out
	}
	old, items := b.Aged(), Items(b)
	for _, s := range b.Stories {
		if !appsAlone(s) || worked[s.ID] || old[s.ID] || slices.ContainsFunc(s.Items, func(id string) bool { return points[id] == nil }) {
			continue
		}
		out[s.ID] = heldBy(s, items)
	}
	return out
}

// stillOpen is the stories of open that are the app's alone in b too, each by what
// it keeps there. One that became so since the pairs were settled was not asked
// about, so it waits for the next Collect.
func stillOpen(b *store.Brief, points map[string][]float32, open map[string][]string) map[string][]string {
	out := opened(b, points, nil)
	for id := range out {
		if open[id] == nil {
			delete(out, id)
		}
	}
	return out
}

// planAgain is Plan over b with the stories of open grouped again from what they
// keep. An item that comes back to its own story never left it, and one whose story
// goes into another goes with it, see Join.
func planAgain(b *store.Brief, named map[string]bool, meant func(i, j int) float32, open map[string][]string) Grouping {
	v := *b
	v.Stories = slices.Clone(b.Stories)
	from, into := map[string]string{}, map[string]string{}
	for i, s := range v.Stories {
		into[s.ID] = s.ID
		if keeps, is := open[s.ID]; is {
			v.Stories[i].Items = keeps
			for _, id := range s.Items {
				from[id] = s.ID
			}
		}
	}
	g := Plan(&v, named, meant)
	for _, j := range g.Joins {
		into[j.Story] = j.Into
	}
	g.Joinings = slices.DeleteFunc(g.Joinings, func(j Joining) bool {
		was, had := from[j.Item]
		if had && into[was] != j.Story {
			g.Moved = append(g.Moved, Moved{Item: j.Item, From: was, To: j.Story})
		}
		return had && into[was] == j.Story
	})
	return g
}

// takeOut takes the items of moved out of their stories in b. A story whose
// headline one of them gave is told by what it keeps.
func takeOut(b *store.Brief, moved []Moved) {
	if len(moved) == 0 {
		return
	}
	items := Items(b)
	for i := range b.Stories {
		s := &b.Stories[i]
		gone := func(id string) bool {
			return slices.ContainsFunc(moved, func(m Moved) bool { return m.Item == id && m.From == s.ID })
		}
		if !slices.ContainsFunc(s.Items, gone) {
			continue
		}
		head := slices.ContainsFunc(s.Items, func(id string) bool { return gone(id) && Headline(items[id]) == s.Headline })
		s.Items = slices.DeleteFunc(slices.Clone(s.Items), gone)
		s.Beside = slices.DeleteFunc(slices.Clone(s.Beside), gone)
		if head {
			s.Headline = Head(*s, items)
		}
	}
}
