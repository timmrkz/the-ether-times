package stories

import (
	"slices"

	"ethertimes/internal/store"
)

// A story of a dashboard's numbers alone, findings, is scored by how
// strongly they stand out, Item.Stands, which the reader that found
// them worked out from their history, and is never asked of the
// language model, as Tim chose on 16 December 2026: a number's history
// says more of it than the model's read of a chart, in microseconds
// rather than a second a story. See
// docs/decisions/2026-12-16-numbers-scored-by-their-history.md.

// standsFor are the least Stands of each score a story of findings
// gets, the highest first: a move seen once in a hundred days or a new
// leader is one of the day's stories, a move seen once in twenty days
// that breaks out of its month or a newcomer to a top ten is worth a
// line, and one seen every few days a filler. No number alone is the
// story of the day.
var standsFor = []struct {
	stands float64
	score  int
}{{2, 4}, {1.2, 3}, {0.5, 2}}

// numberSection is the section of a finding of an older build, which
// names none.
const numberSection = "defi"

// numbersOnly says every item of s is a finding.
func numbersOnly(s store.Story, items map[string]store.Item) bool {
	return len(s.Items) > 0 && !slices.ContainsFunc(s.Items, func(id string) bool { return items[id].Kind != "finding" })
}

// numbersScore is the section and score of a story of findings alone:
// the score of the finding that stands out most, and the newest one's
// section.
func numbersScore(s store.Story, items map[string]store.Item) (string, int) {
	most := 0.0
	var newest store.Item
	for _, id := range s.Items {
		it := items[id]
		most = max(most, it.Stands)
		if newest.ID == "" || it.At.After(newest.At) {
			newest = it
		}
	}
	section := numberSection
	if SectionName(newest.Section) != "" {
		section = newest.Section
	}
	for _, f := range standsFor {
		if most >= f.stands {
			return section, f.score
		}
	}
	return section, 1
}

// byNumbers scores each story of todo that holds findings alone by
// them, writes it as the judge's would be written, and gives back the
// stories left for the judge.
func (e *Editor) byNumbers(id string, todo []store.Story, items map[string]store.Item, brief string, r *Result) ([]store.Story, error) {
	type scored struct {
		section string
		score   int
		fp      string
	}
	found := map[string]scored{}
	rest := todo[:0:0]
	for _, s := range todo {
		if !numbersOnly(s, items) {
			rest = append(rest, s)
			continue
		}
		section, score := numbersScore(s, items)
		found[s.ID] = scored{section, score, Judged(s, brief)}
	}
	if len(found) == 0 {
		return rest, nil
	}
	return rest, e.Store.UpdateOpen(id, func(b *store.Brief) error {
		for k := range b.Stories {
			st := &b.Stories[k]
			f, ok := found[st.ID]
			// A story that changed meanwhile is scored by the next run.
			if !ok || Judged(*st, brief) != f.fp {
				continue
			}
			st.Section, st.Score, st.Elsewhere, st.Judged, st.Aside = f.section, f.score, false, f.fp, false
			r.Numbered++
		}
		return nil
	})
}
