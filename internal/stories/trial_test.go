package stories

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A drafting tried out reads the story as it is handed over, on the day it was
// news, and leaves the brief as it was. The blurb that story went out with is
// not among the examples, or both draftings would copy it.
func TestATrialDraftsAStoryAndKeepsNothing(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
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
		b.Stories[0].HandEdit = &store.Draft{Headline: "My own words", Blurb: "The blurb as the user wrote it."}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	was, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	s := Handed(was.Stories[0], []Answer{{Question: "What is the fork?", Fact: store.Fact{Quote: "The fork is Ethereum's next upgrade.", Page: "https://b.example/2", Kind: "news of 8 December 2026"}}})
	drafts, err := e.Trial(context.Background(), id, s, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	if err != nil || len(drafts) != 4 {
		t.Fatalf("%d drafts, %v, want 4", len(drafts), err)
	}
	for _, want := range []string{"Today is 9 December 2026", "(news of 8 December 2026) \"The fork is Ethereum's next upgrade.\"", "Its bridge: The fork is Ethereum's next upgrade."} {
		if !strings.Contains(last.User, want) {
			t.Errorf("the drafting was not told %q:\n%s", want, last.User)
		}
	}
	if strings.Contains(last.User, "as the user wrote it") {
		t.Errorf("the drafting read the story's own blurb:\n%s", last.User)
	}
	if is, err := st.Brief(id); err != nil || !reflect.DeepEqual(is, was) {
		t.Errorf("the trial changed the brief, %v", err)
	}
}

// The answers of a card come after what the drafts tell already: beside the
// story's own bridges, and as answers where the sources answer the user's note.
func TestAnswersAreHandedOverBesideWhatTheStoryHas(t *testing.T) {
	t.Parallel()
	answer := []Answer{{Question: "What is Frax?", Fact: store.Fact{Quote: "Frax is a stablecoin project.", Page: "https://b.example/2", Kind: "news"}}}
	fact := store.Fact{ID: 7, Quote: "The chain moves to a new token in March.", Page: "https://a.example/1", Kind: "news"}
	for name, c := range map[string]struct {
		story store.Story
		tells []string
	}{
		"a bridge": {store.Story{Headline: "Token up", Research: &store.Research{Facts: []store.Fact{fact}, Bridges: []store.Bridge{{Words: "Its own.", Page: "https://a.example/1"}}}},
			[]string{"Its own.", "Frax is a stablecoin project."}},
		"an answered note": {store.Story{Headline: "Token up", Note: "Why?", Research: &store.Research{Note: "Why?", Facts: []store.Fact{fact}, Questions: []store.Question{{ID: 3, Text: "Why did it move?", Note: true, State: store.QuestionAnswered, Answer: []int{7}}}}},
			[]string{"The chain moves to a new token in March.", "Frax is a stablecoin project."}},
		"a question left open": {store.Story{Headline: "Token up", Research: &store.Research{Questions: []store.Question{{ID: 3, Text: "What is Frax?", Own: true, State: store.QuestionUnfound}}}},
			[]string{"Frax is a stablecoin project."}},
	} {
		s := Handed(c.story, answer)
		told := noted(s)
		if len(told) == 0 {
			told = s.Research.Bridges
		}
		var got []string
		for _, b := range told {
			got = append(got, b.Words)
		}
		if !reflect.DeepEqual(got, c.tells) {
			t.Errorf("%s: the drafts tell %q, want %q", name, got, c.tells)
		}
		if file := ResearchFile(s.Research); !strings.Contains(file, "Frax is a stablecoin project.") || strings.Contains(file, "Not found: What is Frax?") {
			t.Errorf("%s: the file does not have the answer:\n%s", name, file)
		}
		if len(c.story.Research.Facts) > 1 || len(c.story.Research.Bridges) > 1 || c.story.Research.Questions != nil && c.story.Research.Questions[0].ID != 3 {
			t.Errorf("%s: the story handed in was changed: %+v", name, c.story.Research)
		}
	}
}
