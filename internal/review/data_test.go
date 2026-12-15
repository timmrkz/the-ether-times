package review

import (
	"testing"

	"ethertimes/internal/store"
)

// A story told from a dashboard's numbers, its items the findings of a
// walk, says so on its row, so its mark is blue, and every other story
// does not.
func TestAStoryToldFromNumbersSaysSoOnItsRow(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"))
	err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items[1].Kind, b.Items[1].Place = "finding", "projects/layer2/arbitrum"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, row := range today(t, r, brief).InBrief {
		got[row.ID] = row.Data
	}
	if got["a"] || !got["b"] {
		t.Errorf("data on the rows %v, want only b", got)
	}
}

// A story whose item had its words taken out, and its headline with
// them, says so on its row rather than standing blank, and a story whose
// item still has its words keeps its headline. See store.Forget.
func TestAStoryWhoseWordsWereTakenOutSaysSo(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"))
	err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items[1] = store.Item{ID: b.Items[1].ID, Source: b.Items[1].Source, At: b.Items[1].At, Kind: b.Items[1].Kind}
		for i := range b.Stories {
			b.Stories[i].Headline = ""
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, row := range today(t, r, brief).InBrief {
		got[row.ID] = row.Headline
	}
	if got["b"] != Forgotten || got["a"] == Forgotten {
		t.Errorf("headlines %q, want only b's words said removed", got)
	}
}
