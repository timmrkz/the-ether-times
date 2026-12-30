package store

import (
	"testing"
	"time"

	"github.com/spf13/afero"
)

// A copy holds the briefs up to the one asked for, open again, and what is done on it
// reaches neither the app's data nor the other way round.
func TestACopyIsWorkedOnBesideTheData(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	s, err := Open(afero.NewMemMapFs(), "/app", func() time.Time { return day })
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i := range 3 {
		b, err := s.NewBrief(day.AddDate(0, 0, i), day.AddDate(0, 0, i-1))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
		if err := s.UpdateBrief(b.ID, func(b *Brief) error {
			b.Stories = []Story{{ID: "s", Headline: "It is live"}}
			b.Step, b.Link = StepSent, "https://brief.example/"
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.AddPages(b.ID, "s", []ResearchPage{{Link: "https://a.example/"}}); err != nil {
			t.Fatal(err)
		}
	}
	c, err := s.Beside(ids[1])
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.Briefs(); err != nil || len(got) != 2 {
		t.Errorf("the copy holds the briefs %v, %v, want the first two", got, err)
	}
	open, err := c.Brief(ids[1])
	if err != nil || open.Out() || open.Stories[0].Headline != "It is live" {
		t.Errorf("the brief in the copy is %+v, %v, want it open", open, err)
	}
	if len(c.PagesOf("s")) != 1 {
		t.Error("the copy lacks the pages research read")
	}
	if err := c.DropPages("s"); err != nil || len(c.PagesOf("s")) != 0 {
		t.Errorf("the pages stayed in the copy, %v", err)
	}
	if err := c.UpdateBrief(ids[1], func(b *Brief) error { b.Stories = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	kept, err := s.Brief(ids[1])
	if err != nil || !kept.Out() || len(kept.Stories) != 1 || len(s.PagesOf("s")) != 1 {
		t.Errorf("work on the copy changed the data: %+v, %v", kept, err)
	}
}
