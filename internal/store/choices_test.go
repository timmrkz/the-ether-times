package store

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/spf13/afero"
)

func TestChoicesAreKeptBesideTheirBrief(t *testing.T) {
	st, files, clock := open(t)
	b, err := st.NewBrief(clock.now(), clock.now())
	if err != nil {
		t.Fatal(err)
	}
	id := b.ID
	if got, err := st.Choices(id); err != nil || len(got) != 0 {
		t.Fatalf("a brief of which nothing was chosen gave %v, %v", got, err)
	}
	first := Choice{Kind: ChoiceEvent, About: "a", Of: []string{"b"}, Hints: [][]float64{{0.7}}, Best: 1, Sure: 0.9, By: ChosenByModel}
	second := Choice{Kind: ChoiceEvent, About: "a", Of: []string{"c"}, By: ChosenByModel}
	for _, c := range []Choice{first, second} {
		if err := st.AddChoices(id, []Choice{c}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.Choices(id)
	if err != nil || len(got) != 2 || got[0].Of[0] != "b" || got[0].Best != 1 || got[1].Of[0] != "c" || got[1].Best != 0 {
		t.Fatalf("kept %+v, %v", got, err)
	}
	path, err := st.choicesPath(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := afero.WriteFile(files, path, []byte("[{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := st.Choices(id); err != nil || got != nil {
		t.Errorf("a damaged file gave %v, %v, not nothing", got, err)
	}
	if err := st.AddChoices(id, []Choice{second}); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Choices(id); len(got) != 1 {
		t.Errorf("after a damaged file %d choices are kept, not the one", len(got))
	}
	if err := st.AddChoices(filepath.Join("..", "out"), []Choice{first}); err == nil {
		t.Error("choices went outside the briefs")
	}
}

// Once a brief is older than the newest the app learns from, a Collect takes its
// choices away but for the links between stories and what the user pressed on. The
// briefs still learned from keep every one.
func TestAnOldBriefKeepsItsLinksAndWhatWasPressedOn(t *testing.T) {
	st, _, c := open(t)
	var ids []string
	for range LessonBriefs + 1 {
		b, err := st.NewBrief(c.now(), c.now().Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
		if err := st.AddChoices(b.ID, []Choice{{Kind: ChoiceEvent, About: "a", Of: []string{"b"}, Best: 1}, {Kind: ChoiceGoesOn, About: "s", Best: 1}, {Kind: ChoiceAnswers, About: "q", Of: []string{"1"}},
			{Kind: ChoiceEvent, About: "a", Of: []string{"pressed"}}, {Kind: ChoiceAsks, About: "q", Of: []string{"a tool"}, Said: []string{"pressed"}}}); err != nil {
			t.Fatal(err)
		}
		c.at = c.at.Add(24 * time.Hour)
	}
	for _, kind := range []string{ChoiceEvent, ChoiceAnswers} {
		after, err := json.Marshal(Press{Kind: kind, About: map[string]string{ChoiceEvent: "a", ChoiceAnswers: "q"}[kind], Of: "pressed", Grade: GradeRight})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.Decisions().Append(Decision{Act: ActGuide, After: after}); err != nil {
			t.Fatal(err)
		}
	}
	kept := []string{ChoiceGoesOn, ChoiceEvent, ChoiceAsks}
	kinds := func(id string) (out []string) {
		chosen, err := st.Choices(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range chosen {
			out = append(out, c.Kind)
		}
		return out
	}
	forget := func() {
		t.Helper()
		if _, err := st.Forget(c.now().Add(-1000 * 24 * time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	forget()
	if got := kinds(ids[0]); !slices.Equal(got, kept) {
		t.Errorf("the brief nothing learns from any more keeps %q, want %q", got, kept)
	}
	if got := kinds(ids[1]); len(got) != 5 {
		t.Errorf("the oldest brief the app learns from keeps %q, want all five", got)
	}
	// What is chosen for it later, a queued story's, goes with the next Collect.
	if err := st.AddChoices(ids[0], []Choice{{Kind: ChoiceKnown, About: "s"}}); err != nil {
		t.Fatal(err)
	}
	forget()
	if got := kinds(ids[0]); !slices.Equal(got, kept) {
		t.Errorf("after a choice made late it keeps %q, want %q", got, kept)
	}
}
