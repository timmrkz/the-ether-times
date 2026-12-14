package stories

import (
	"context"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A story Tim added himself is no editor's to judge or draft: a run
// leaves it as he left it, and only his Draft drafts it, from his note
// and the pages it links to, with no other story's items.
func TestAStoryOfYourOwnIsDraftedOnlyFromItsNote(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	note := "donnoh on why stakers move to 0x02 https://x.example/post"
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories = append(b.Stories, store.Story{ID: "own-1", Items: []string{}, State: store.StateBrief, Note: note})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var asked []string
	m := &model{
		judge: func(user string) string {
			if strings.Contains(user, "0x02") {
				t.Error("the judge was asked about a story of Tim's own")
			}
			return judgement("protocol", 4, false)
		},
		picks: func(_ string, stories []string) []string { return []string{"Picked"} },
		drafts: func(a Ask) string {
			asked = append(asked, a.User)
			return draftsOf(4, "Stakes compound", aBlurb)
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if m.asked["judge"] != 1 || len(asked) != 1 || strings.Contains(asked[0], "0x02") {
		t.Fatalf("a run judged %d stories and drafted %d, want the collected one alone", m.asked["judge"], len(asked))
	}
	b, _ := st.Brief(id)
	var s store.Story
	for _, x := range b.Stories {
		if x.ID == "own-1" {
			s = x
		}
	}
	if s.Judged != "" || len(s.Drafts) != 0 || s.State != store.StateBrief {
		t.Fatalf("Tim's own story after a run %+v, want it as he left it", s)
	}

	if _, _, _, err := e.Redraft(context.Background(), id, "own-1", "  "); err != ErrNothingYet {
		t.Errorf("Draft with an empty note: %v, want %v", err, ErrNothingYet)
	}
	e.Pages = func(_ context.Context, link string) (store.Linked, error) {
		return store.Linked{URL: link, Title: "The post", Text: "Compounding pays."}, nil
	}
	if _, _, _, err := e.Redraft(context.Background(), id, "own-1", note); err != nil {
		t.Fatal(err)
	}
	got := asked[len(asked)-1]
	for _, want := range []string{"Tim asks for new drafts: " + note, "1. https://x.example/post: The post. Compounding pays."} {
		if !strings.Contains(got, want) {
			t.Errorf("the ask has no %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Picked") {
		t.Errorf("the ask reads another story's items:\n%s", got)
	}
}

// A story of Tim's own is no verdict on what the app found: the votes
// are not counted as having missed it, and the judge does not read it
// as one of his decisions, with the story itself as his reason.
func TestAStoryOfYourOwnIsNoVerdict(t *testing.T) {
	t.Parallel()
	b := store.Brief{Link: "https://paragraph.com/p", Order: []string{"a", "own-1"},
		Stories: []store.Story{{ID: "a", Default: store.DefaultPicked, State: store.StateAccept, Headline: "A"},
			{ID: "own-1", State: store.StateAccept, Note: "A post I pasted whole"}},
		Simulations: []store.Simulation{{Lens: "Security", Picks: []store.Pick{{Story: "a"}}}}}
	a := Agree([]store.Brief{b})
	if a.Had != 1 || a.Kept != 1 || a.Lenses[0].Had != 1 {
		t.Errorf("agreement %+v, want the votes to have every pick that was theirs", a)
	}
	if got := Decisions([]store.Brief{b}); strings.Contains(got, "pasted") || !strings.Contains(got, "accepted: A") {
		t.Errorf("decisions %q, want the collected story alone", got)
	}
}
