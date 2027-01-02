package store

import (
	"slices"
	"testing"
	"time"
)

// A person's words in an item, everything Forget takes out.
func worded(id string, at time.Time) Item {
	return Item{
		ID: id, Source: 7, At: at, Kind: "post", Place: "", URL: "https://x.com/a/status/" + id,
		Title: "A title", Text: "What they wrote", Author: "someone", Links: []string{"https://example.com"},
		Linked: []Linked{{URL: "https://example.com", Title: "A page", Text: "What the page says"}},
	}
}

// oldBrief writes a brief whose window ended at to, with items a, b and c,
// a story s1 of a in its order and s2 of b out of it, and c in no story,
// out when out says so.
func oldBrief(t *testing.T, s *Store, at, to time.Time, out bool) string {
	t.Helper()
	b, err := s.NewBrief(at, at.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBrief(b.ID, func(b *Brief) error {
		b.Window.To = to
		b.Items = []Item{worded("a", to), worded("b", to), worded("c", to), worded("d", to)}
		b.Items[2].Kind, b.Items[2].Place = "finding", "protocol-fees/aave-v3"
		b.Items[2].Series = &Series{Unit: "usd", First: to, Values: []float64{1, 2}}
		b.Stories = []Story{
			{ID: "s1", Items: []string{"a", "d"}, Beside: []string{"d"}, Headline: "A title", Note: "Tim's own note", Research: &Research{Facts: []Fact{{ID: 1, Quote: "A page's words", Page: "p"}},
				Questions: []Question{{ID: 1, Held: []Sentence{{Words: "Somebody's words", Page: "q"}, {Words: "page's words", Page: "p"}}}}}},
			{ID: "s2", Items: []string{"b"}, Headline: "A title", News: "Its words", State: StateReject, Drafts: []Draft{{Headline: "The model's words"}}, Research: &Research{Facts: []Fact{{ID: 1, Quote: "A page's words"}}}},
			{ID: OwnPrefix + "1", Headline: "Tim's own headline"},
		}
		b.Order = []string{"s1"}
		if out {
			b.Step = StepSent
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return b.ID
}

func itemOf(t *testing.T, s *Store, brief, id string) Item {
	t.Helper()
	b, err := s.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(b.Items, func(it Item) bool { return it.ID == id })
	if i < 0 {
		t.Fatalf("%s lost its item %s", brief, id)
	}
	return b.Items[i]
}

// Sixty days on, the items a brief that went out ran keep their words,
// and every other item keeps its ID and what the counts read, and
// nothing a person wrote. A story it did not run loses the headline
// grouping took from its item, and keeps its drafts. A brief younger than that is left as it was.
func TestAnOldBriefKeepsOnlyTheWordsOfWhatItRan(t *testing.T) {
	s, _, c := open(t)
	day := c.now()
	gone := oldBrief(t, s, day, day.Add(time.Hour), true)
	young := oldBrief(t, s, day.Add(50*24*time.Hour), day.Add(50*24*time.Hour), true)
	_ = oldBrief(t, s, day.Add(61*24*time.Hour), day.Add(61*24*time.Hour), false)

	n, err := s.Forget(day.Add(61 * 24 * time.Hour).Add(-60 * 24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("Forget emptied %d items, want b and c of the old brief", n)
	}
	if d := itemOf(t, s, gone, "d"); d.Forgotten() {
		t.Errorf("an item beside what the brief told lost its words: %+v", d)
	}
	if a := itemOf(t, s, gone, "a"); a.Forgotten() || a.Text != "What they wrote" {
		t.Errorf("the item of a story the brief ran lost its words: %+v", a)
	}
	want := map[string]Item{
		"b": {ID: "b", Source: 7, At: day.Add(time.Hour), Kind: "post"},
		"c": {ID: "c", Source: 7, At: day.Add(time.Hour), Kind: "finding", Place: "protocol-fees/aave-v3"},
	}
	for id, w := range want {
		got := itemOf(t, s, gone, id)
		if !got.Forgotten() || got.ID != w.ID || got.Source != w.Source || !got.At.Equal(w.At) || got.Kind != w.Kind || got.Place != w.Place || got.URL != "" || got.Series != nil {
			t.Errorf("%s is %+v, want only %+v", id, got, w)
		}
	}
	b, _ := s.Brief(gone)
	if b.Stories[0].Note != "Tim's own note" || b.Stories[0].Headline != "A title" {
		t.Errorf("Forget took the note or the headline of a story the brief ran: %+v", b.Stories[0])
	}
	if b.Stories[0].Research == nil {
		t.Error("Forget took what research found for a story the brief ran")
	} else if held := b.Stories[0].Research.Questions[0].Held; len(held) != 1 || held[0].Page != "p" {
		t.Errorf("held against its question stays %+v, want what a fact has alone", held)
	}
	if b.Stories[1].Research != nil {
		t.Errorf("a story the brief did not run kept the pages' words research found: %+v", b.Stories[1].Research)
	}
	if b.Stories[1].Headline+b.Stories[1].News != "" || len(b.Stories[1].Drafts) != 1 {
		t.Errorf("a story the brief did not run kept the words of its item, or lost its drafts: %+v", b.Stories[1])
	}
	if b.Stories[2].Headline != "Tim's own headline" {
		t.Errorf("Forget took the headline of a story of Tim's own: %+v", b.Stories[2])
	}
	if got := itemOf(t, s, young, "b"); got.Forgotten() {
		t.Errorf("a brief 50 days old lost the words of %+v", got)
	}
}

// A sentence memory brought to a question goes 60 days after its own page, not after
// the brief that asked, and one that is a fact, or whose page has no day, stays.
func TestAHeldSentenceGoesWithItsPage(t *testing.T) {
	s, _, c := open(t)
	day := c.now()
	id := oldBrief(t, s, day, day, false)
	held := func() []Sentence {
		b, err := s.Brief(id)
		if err != nil {
			t.Fatal(err)
		}
		return b.Stories[0].Research.Questions[0].Held
	}
	if err := s.UpdateBrief(id, func(b *Brief) error {
		b.Stories[0].Research.Questions[0].Held = []Sentence{{Words: "An old post", Page: "q", Day: day.AddDate(0, 0, -50)}, {Words: "A newer post", Page: "q", Day: day.AddDate(0, 0, -5)}, {Words: "page's words", Page: "p", Day: day.AddDate(0, 0, -50)}, {Words: "No day", Page: "q"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ days, left int }{{5, 4}, {11, 3}, {56, 2}} {
		if n, err := s.Forget(day.AddDate(0, 0, step.days-60)); err != nil || n != 0 {
			t.Fatal(n, err)
		}
		if got := held(); len(got) != step.left {
			t.Errorf("after %d days it holds %+v, want %d", step.days, got, step.left)
		}
	}
}

// A brief that never went out is still one the app made, so its stories stay as a
// sent one's do, and the newest, the one Today works on, is never touched while it is
// open, however old.
func TestABriefNeverSentKeepsItsStoriesAndTheOpenOneKeepsAll(t *testing.T) {
	s, _, c := open(t)
	day := c.now()
	unsent := oldBrief(t, s, day, day.Add(time.Hour), false)
	open := oldBrief(t, s, day.Add(24*time.Hour), day.Add(25*time.Hour), false)

	if _, err := s.Forget(day.Add(100 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b", "c"} {
		if got := itemOf(t, s, unsent, id); got.Forgotten() == (id == "a") {
			t.Errorf("of an old brief that never went out, with a story of a, %s is %+v", id, got)
		}
		if got := itemOf(t, s, open, id); got.Forgotten() {
			t.Errorf("the open brief lost the words of %s", id)
		}
	}
	b, err := s.Brief(unsent)
	if err != nil {
		t.Fatal(err)
	}
	if st := b.Stories[0]; st.Headline == "" || st.Research == nil {
		t.Errorf("a brief that never went out lost its story: %+v", st)
	}
}

// A brief whose words are gone is not read or written again, and a collection
// still knows its items by their IDs and counts them for their source.
func TestABriefForgottenIsLeftAloneAndItsItemsStillCount(t *testing.T) {
	s, files, c := open(t)
	day := c.now()
	_ = oldBrief(t, s, day, day.Add(time.Hour), true)
	_ = oldBrief(t, s, day.Add(70*24*time.Hour), day.Add(70*24*time.Hour), true)
	before := day.Add(10 * 24 * time.Hour)
	if _, err := s.Forget(before); err != nil {
		t.Fatal(err)
	}
	n, err := s.Forget(before)
	if err != nil {
		t.Fatal(err)
	}
	if left, _, _, _, _ := s.toForget(before); n != 0 || len(left) != 0 {
		t.Errorf("the second Forget emptied %d items, and would read %v again", n, left)
	}

	// A store opened afresh reads the brief once, and knows there is
	// nothing left in it to forget.
	fresh, err := Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	old, _, _, _, err := fresh.toForget(before)
	if err != nil {
		t.Fatal(err)
	}
	if len(old) != 0 {
		t.Errorf("a store opened afresh would read %v again", old)
	}
	seen, err := fresh.ItemIDs(day)
	if err != nil {
		t.Fatal(err)
	}
	if !seen["b"] || !seen["c"] {
		t.Errorf("a collection no longer knows the items forgotten: %v", seen)
	}
	counts, err := fresh.SourceCounts(day)
	if err != nil {
		t.Fatal(err)
	}
	if counts[7].Items != 4 {
		t.Errorf("source 7 counts %d items, want the 4 it gave", counts[7].Items)
	}
}

// What Forget costs a collection once every old brief is forgotten: a
// look at the index of each brief.
func BenchmarkForgetWithNothingLeft(b *testing.B) {
	s, _, c := open(&testing.T{})
	day := c.now()
	for i := range 100 {
		_ = oldBrief(&testing.T{}, s, day.Add(time.Duration(i)*24*time.Hour), day.Add(time.Duration(i)*24*time.Hour), true)
	}
	cut := day.Add(200 * 24 * time.Hour)
	if _, err := s.Forget(cut); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := s.Forget(cut); err != nil {
			b.Fatal(err)
		}
	}
}
