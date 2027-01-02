// Package quality says how good the briefs that went out are, as the user
// asked on 25 December 2026: "How many facts do we get right and wrong? How
// diverse are the stories that we tell? What are the ratios between quote
// data and bookmark stories? What are the areas that our briefs cover?"
// Everything is counted from the briefs the app keeps, when the page is
// opened, and nothing is kept for it. See
// docs/decisions/2026-12-26-how-good-the-briefs-are-is-counted-from-them.md.
//
// It counts and does not judge: what is a good number is the user's to say.
package quality

import (
	"cmp"
	"slices"
	"strings"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Brief is a brief as it is counted.
type Brief struct {
	ID string `json:"id"`
	// out says it went out. One that did not is on no page, but what was in
	// it on its day was told, whether a mail service sent it or not, as the
	// user said on 19 December 2026, see store.Store's RanPlaces.
	out bool
	// At is its day, the end of its window, in ms since 1970.
	At int64 `json:"at"`
	// Stories are the stories in it, in its order.
	Stories []Story `json:"stories"`
}

// Story is a story of a brief that went out.
type Story struct {
	ID       string `json:"id"`
	Headline string `json:"headline"`
	// Kind is where it came from, see stories.KindOf.
	Kind string `json:"kind"`
	// Area is the section of the brief it belongs in, by its name, "" for
	// a story of the user's own, which the judge put in none.
	Area string `json:"area"`
	// From is who its headline links to, as the brief credits it, "" for
	// a story with no link.
	From string `json:"from"`
	// Named says its headline names somebody or one of the themes, so it
	// can be held against the others, see toldBefore.
	Named bool `json:"named"`
	// Told is who the story tells of that a brief before it, or a story
	// over it in its own, told of already, or the theme it shares with a
	// story over it, nil for none.
	Told *Told `json:"told"`
	// Edit is what the user made of the model's drafts, nil for a story
	// of their own and one that was never drafted.
	Edit *Edit `json:"edit"`
	// Checked is how many sentences of its drafts the fact check read,
	// Mended how many of them it put right or took out, and Red how many
	// sentences went out with something red on them all the same.
	Checked int `json:"checked"`
	Mended  int `json:"mended"`
	Red     int `json:"red"`

	// names is who and what its headline is about, first the word it opens
	// with when that may be a name too, see research.Names, and themes what
	// it is about beside them, see themesOf.
	names  []string
	first  string
	themes []string
	// main is the item its headline links to, as far as it says whom to
	// credit. From is made from it when the page is, since a source can be
	// called something else by then.
	main store.Item
}

// Told is a name or a theme a story tells of that was told of before, and
// the day of the brief that did, in ms since 1970.
type Told struct {
	Name string `json:"name"`
	At   int64  `json:"at"`
}

// Edit is how the words of a story that went out differ from the model's.
type Edit struct {
	// Words is how many words the blurb has, and Changed how many of them
	// are not in the draft closest to it, typed or dragged in from another
	// draft alike, as the user asked on 25 December 2026: "this is the
	// same as me writing words".
	Words   int `json:"words"`
	Changed int `json:"changed"`
	// Headline says the headline is one of the drafts', and Blurb that the
	// blurb is, word for word: a comma or a capital is no word changed.
	Headline bool `json:"headline"`
	Blurb    bool `json:"blurb"`
}

// Of is b as it is counted. marks says a source is the user's bookmarks on X. It keeps little of b, so it
// can be held in memory for every brief, see store.PerBrief.
func Of(b *store.Brief, marks func(source int64) bool) Brief {
	var in []store.Story
	for _, s := range b.Stories {
		if slices.Contains(b.Order, s.ID) {
			in = append(in, s)
		}
	}
	items := make(map[string]store.Item, len(b.Items))
	for _, it := range b.Items {
		items[it.ID] = it
	}
	slices.SortFunc(in, func(x, y store.Story) int {
		return cmp.Compare(slices.Index(b.Order, x.ID), slices.Index(b.Order, y.ID))
	})
	out := Brief{ID: b.ID, out: b.Out(), At: b.Day().UnixMilli(), Stories: make([]Story, len(in))}
	for i := range in {
		out.Stories[i] = storyOf(b, &in[i], items, marks)
	}
	return out
}

func storyOf(b *store.Brief, s *store.Story, items map[string]store.Item, marks func(source int64) bool) Story {
	sent, drafted := s.Wording()
	out := Story{ID: s.ID, Headline: sent.Headline, Area: stories.SectionName(s.Section)}
	var its []*store.Item
	var text strings.Builder
	finding, told := false, s.Told()
	for _, id := range s.Items {
		it, ok := items[id]
		if !ok {
			continue
		}
		its = append(its, &it)
		if slices.Contains(told, id) {
			text.WriteString(it.Title + "\n" + it.Flat() + "\n")
			finding = finding || it.Kind == "finding"
		}
	}
	if main, ok := items[thebrief.Main(b, s, items)]; ok {
		out.main = store.Item{Source: main.Source, Author: main.Author, URL: main.URL, Kind: main.Kind}
	} else if links := thebrief.Links(b, s, items, nil); len(links) > 0 {
		out.From = links[0].Name
	}
	out.Kind = stories.KindOf(s, its, marks)
	out.names, out.first = research.Names(sent.Headline, text.String()+sent.Blurb, finding)
	out.themes = themesOf(sent.Headline)
	out.Named = len(out.names) > 0 || len(out.themes) > 0
	for _, d := range s.Drafts {
		// A draft carried under the user's own card was counted where it
		// was written.
		if d.Checked > 0 && !d.Kept {
			out.Checked += d.Checked
			out.Mended += lines(d.Mended)
		}
	}
	if out.Checked > 0 {
		out.Red = red(sent)
	}
	if drafted && !s.Own() && len(s.Drafts) > 0 {
		out.Edit = edited(sent, s.Drafts)
	}
	return out
}
