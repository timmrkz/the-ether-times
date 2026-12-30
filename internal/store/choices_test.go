package store

import (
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

// The links between stories are asked of every brief there is, so each brief's are
// read once, and one chosen since is among them. No other choice is, and every one
// stays in the file, however old its brief is.
func TestLinksAreReadOnceAndNothingIsLost(t *testing.T) {
	st, files, c := open(t)
	b, err := st.NewBrief(c.now(), c.now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	links := func(want ...string) {
		t.Helper()
		got, err := st.Links(b.ID)
		if err != nil {
			t.Fatal(err)
		}
		var of []string
		for _, c := range got {
			of = append(of, c.About)
		}
		if !slices.Equal(of, want) {
			t.Errorf("the links are of %q, want %q", of, want)
		}
	}
	links()
	add := func(chosen ...Choice) {
		t.Helper()
		if err := st.AddChoices(b.ID, chosen); err != nil {
			t.Fatal(err)
		}
	}
	add(Choice{Kind: ChoiceEvent, About: "a"}, Choice{Kind: ChoiceGoesOn, About: "s"})
	links("s")
	add(Choice{Kind: ChoiceGoesOn, About: "later"})
	links("s", "later")
	c.at = c.at.Add(1000 * 24 * time.Hour)
	if _, err := st.Forget(c.now()); err != nil {
		t.Fatal(err)
	}
	if all, err := st.Choices(b.ID); err != nil || len(all) != 3 {
		t.Errorf("years later %+v are kept, %v, want all three", all, err)
	}
	path, err := st.choicesPath(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := files.Remove(path); err != nil {
		t.Fatal(err)
	}
	links("s", "later")
}
