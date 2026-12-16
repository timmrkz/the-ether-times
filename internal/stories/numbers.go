package stories

import (
	"slices"

	"ethertimes/internal/store"
)

// A data story, a story told from a dashboard's numbers alone, its
// items all findings, is scored by how strongly they stand out,
// Item.Stands, which the reader that found them worked out from their
// history, and is never asked of the language model, as Tim chose on 16
// December 2026: a number's history says more of it than the model's
// read of a chart, in microseconds rather than a second a story. See
// docs/decisions/2026-12-16-numbers-scored-by-their-history.md.

// standsFor are the least Stands of each score a data story gets, the
// highest first: a move seen once in a hundred weeks, a doubling seen
// once in ten, or a new leader is one of the day's stories, a newcomer
// to a top ten or a move seen once in twenty weeks that breaks out of
// its month is worth a line, and a large move a series often makes a
// filler. No number alone is the story of the day.
var standsFor = []struct {
	stands float64
	score  int
}{{2, 4}, {1.2, 3}, {0.5, 2}}

// numberSection is the section of a data story whose findings an older
// build wrote, which name none.
const numberSection = "defi"

// dataStory says every item of s is a finding.
func dataStory(s store.Story, items map[string]store.Item) bool {
	return len(s.Items) > 0 && !slices.ContainsFunc(s.Items, func(id string) bool { return items[id].Kind != "finding" })
}

// dataScore is the section and score of a data story: the score of the
// finding that stands out most, and the newest one's section.
func dataScore(s store.Story, items map[string]store.Item) (string, int) {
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

// byNumbers scores each data story of todo, writes it as the judge's
// score would be written, and gives back the stories left for the judge.
func (e *Editor) byNumbers(id string, todo []store.Story, items map[string]store.Item, brief string, r *Result) ([]store.Story, error) {
	type scored struct {
		section string
		score   int
		fp      string
	}
	found := map[string]scored{}
	rest := todo[:0:0]
	for _, s := range todo {
		if !dataStory(s, items) {
			rest = append(rest, s)
			continue
		}
		section, score := dataScore(s, items)
		found[s.ID] = scored{section, score, Judged(s, brief)}
	}
	if len(found) == 0 {
		return rest, nil
	}
	return rest, e.Store.UpdateOpen(id, func(b *store.Brief) error {
		for k := range b.Stories {
			st := &b.Stories[k]
			f, ok := found[st.ID]
			// A story Tim split or merged since it was read is scored
			// by the next run, as the judge leaves it.
			if !ok || Judged(*st, brief) != f.fp {
				continue
			}
			st.Section, st.Score, st.Elsewhere, st.Judged = f.section, f.score, false, f.fp
			r.Numbered++
		}
		return nil
	})
}
