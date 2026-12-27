package stories

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A drafting tried out reads the story as of its day, with the research it is
// handed, and leaves the brief as it was. It reads neither what the story was
// sent with nor a brief of a later day.
func TestATrialReadsAPastStoryAsOfItsDay(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	day := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	research := &store.Research{Core: "The date is set.", Facts: []store.Fact{
		{ID: 1, Quote: "One wallet sold half.", Page: "https://www.a.example/1", Kind: "news"},
		{ID: 2, Quote: "Another wallet bought.", Page: "https://b.example/2", Kind: "news"},
		{ID: 3, Quote: "The first wallet is from 2021.", Page: "https://www.a.example/1", Kind: "news"}}}
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	var last Ask
	m := &model{
		judge: func(string) string { return judgement("protocol", 4) },
		drafts: func(a Ask) string {
			last = a
			return draftsOf(4, "Fork date set", aBlurb)
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := runTaking(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		s := &b.Stories[0]
		s.Research, s.Mine, s.HandEdit = research, true, &store.Draft{Headline: "My own words", Blurb: "The blurb as the user wrote it."}
		b.Step, b.Order = store.StepSent, []string{s.ID}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	later, err := st.NewBrief(now.Add(48*time.Hour), now.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(later.ID, func(b *store.Brief) error {
		b.Stories = []store.Story{{ID: "after", Headline: "The day after", Mine: true, HandEdit: &store.Draft{Headline: "The day after", Blurb: "The fork was called off."}}}
		b.Step, b.Order = store.StepSent, []string{"after"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	was, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	asked := func(facts []store.Fact) Ask {
		t.Helper()
		s := was.Stories[0]
		r := *s.Research
		r.Facts = facts
		s.Research = &r
		if drafts, err := e.Trial(context.Background(), id, s, day); err != nil || len(drafts) != 4 {
			t.Fatalf("%d drafts, %v, want 4", len(drafts), err)
		}
		return last
	}
	all, one := asked(research.Facts), asked(research.Facts[:1])
	for _, a := range []Ask{all, one} {
		if !strings.Contains(a.User, "Today is 9 December 2026") {
			t.Errorf("the drafting is not of the story's day:\n%s", a.User)
		}
		for _, not := range []string{"as the user wrote it", "called off", "Fork date set 1"} {
			if strings.Contains(a.User, not) {
				t.Errorf("the drafting read %q:\n%s", not, a.User)
			}
		}
	}
	const other = "Another wallet bought."
	if !strings.Contains(all.User, other) || strings.Contains(one.User, other) || !strings.Contains(one.User, "One wallet sold half.") {
		t.Errorf("the drafting did not read the facts it was handed:\n%s", one.User)
	}
	if is, err := st.Brief(id); err != nil || !reflect.DeepEqual(is, was) {
		t.Errorf("the trial changed the brief, %v", err)
	}
}
