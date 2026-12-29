package learning

import (
	"fmt"
	"testing"

	"ethertimes/internal/store"
)

// drafted has the story of each place in the brief day hold a draft of the model's,
// written with a layer where learned says so, of which the user changed the words
// changes says.
func (m *mac) drafted(t *testing.T, day string, learned func(i int) bool, changes func(i int) bool) {
	t.Helper()
	m.sends(t, day)
	if err := m.Store.UpdateBrief(day, func(b *store.Brief) error {
		for i := range b.Stories {
			s := &b.Stories[i]
			d := store.Draft{Headline: s.HandEdit.Headline, Blurb: s.HandEdit.Blurb}
			if learned(i) {
				d.Learned = "write-1.gguf"
			}
			if changes(i) {
				d.Blurb = "Words nobody sent."
			}
			s.Drafts, s.EditOf = []store.Draft{d}, new(int)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// What the user changes says how many stories are written with a layer: half until
// there are enough, more once they change less in those, none where they do not.
// Briefs from before the first layer say nothing.
func TestWhatTheUserChangesDecidesWhatIsWrittenWithALayer(t *testing.T) {
	t.Parallel()
	even := func(i int) bool { return i%2 == 0 }
	for name, c := range map[string]struct {
		briefs  int
		changes func(i int) bool
		want    uint32
	}{
		"too few to say":          {5, func(i int) bool { return i%2 == 1 }, 2},
		"less changed with it":    {6, func(i int) bool { return i%2 == 1 }, 3},
		"more changed with it":    {6, even, 0},
		"as much changed with it": {6, func(int) bool { return true }, 0},
	} {
		m := newMac(t)
		var of []string
		for d := range c.briefs {
			day := fmt.Sprintf("2026-12-%02d", 20-d)
			m.drafted(t, day, even, c.changes)
			of = append(of, day)
		}
		m.drafted(t, "2026-12-01", func(int) bool { return false }, func(int) bool { return false })
		got := m.trial(append(of, "2026-12-01"))
		if got.With != 2*c.briefs || got.Without != 2*c.briefs || got.quarters() != c.want {
			t.Errorf("%s: %+v, %d of 4 stories, want %d", name, got, got.quarters(), c.want)
		}
	}
}

// A story stays on its side, about as many as the trial says are written with the
// layer, and none before there is one.
func TestAStoryStaysOnItsSide(t *testing.T) {
	t.Parallel()
	m := newMac(t, "2026-12-21", "2026-12-22")
	if m.Writes() != nil {
		t.Error("stories are written with a layer before there is one")
	}
	m.prepares(t)
	m.trains(t, 4, helped())
	m.settles(t)
	writes, again, with := m.Writes(), m.Writes(), 0
	for i := range 400 {
		id := fmt.Sprintf("s%d", i)
		if writes(id) != again(id) {
			t.Fatalf("%s changes sides", id)
		}
		if writes(id) {
			with++
		}
	}
	if with < 160 || with > 240 {
		t.Errorf("%d of 400 stories are written with the layer", with)
	}
}
