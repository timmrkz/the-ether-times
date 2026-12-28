package stories

import (
	"context"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A drafting tried out reads the story as it is given and as of its day, and
// nothing of what the story was drafted or sent with, and leaves the brief as
// it was.
func TestATrialReadsTheStoryAsItIsGiven(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	var last Ask
	m := &model{
		judge:  func(string) string { return judgement("protocol", 4) },
		drafts: func(a Ask) string { last = a; return draftsOf(4, "Fork date set", aBlurb) },
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := runTaking(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		s := &b.Stories[0]
		s.Mine, s.HandEdit = true, &store.Draft{Headline: "My own words", Blurb: "The blurb as the user wrote it."}
		b.Items[0].Kind = "finding"
		b.Step, b.Order = store.StepSent, []string{s.ID}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	was, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	s := was.Stories[0]
	s.Research = &store.Research{Who: "The account 0xde36…e537 sent most.", Facts: []store.Fact{{ID: 1, Says: "The clients agreed on the date.", Page: "https://a.example/1", Kind: "news"}}}
	// The story is told from an item the brief does not have.
	told := store.Item{ID: "made", Kind: "finding", Author: "Weekly transactions on Ink", Title: "Weekly transactions on Ink up 106 % in a week", URL: "https://a.example/2", At: now}
	s.Items = []string{told.ID}
	drafts, err := e.Trial(context.Background(), id, s, told, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	if err != nil || len(drafts) != 4 {
		t.Fatalf("%d drafts, %v, want 4", len(drafts), err)
	}
	for _, want := range []string{"Today is 9 December 2026", s.Research.Who, told.Title} {
		if !strings.Contains(last.User, want) {
			t.Errorf("the drafting did not read %q", want)
		}
	}
	for _, not := range []string{"as the user wrote it", "Fork date set 1"} {
		if strings.Contains(last.User, not) {
			t.Errorf("the drafting read %q", not)
		}
	}
	is, err := st.Brief(id)
	if err != nil || len(is.Items) != len(was.Items) || len(is.Stories[0].Drafts) != len(was.Stories[0].Drafts) || is.Stories[0].Research != nil || is.Stories[0].HandEdit == nil {
		t.Errorf("the drafting changed the story, %v", err)
	}
}
