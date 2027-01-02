package memory

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// What memory tells of a story comes from its web alone, each line with how much of it one sentence has, and a story of
// the same brief is told from the same web.
//
// On the real disk, since the real news it is told from, of Wikinews, is a file of the package core.
func TestTheWebAloneTellsAStory(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../core/testdata/wikinews.txt")
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t)
	brief := ""
	for i, article := range strings.Split(string(raw), "\n\n# ")[1:] {
		about, text, _ := strings.Cut(article, "\n")
		id := "a" + strconv.Itoa(i)
		if strings.HasPrefix(about, "US Coast Guard") {
			id = "one"
		}
		if b := w.posts(id, strings.TrimSpace(text)); id == "one" {
			brief = b
		}
	}
	x := &Anew{}
	told, err := x.Tell(t.Context(), w.Store, brief, "one")
	if err != nil || !slices.ContainsFunc(told, func(l Lit) bool { return strings.Contains(strings.ToLower(l.Line), "rescue") }) {
		t.Fatalf("it told %+v, %v", told, err)
	}
	if l := told[0]; l.Says == 0 || l.Near == 0 || l.Near > l.Says || len(l.From) != 1 {
		t.Errorf("%q has %d of %d words in one sentence, of %v", l.Line, l.Near, l.Says, l.From)
	}
	web := x.web
	if _, err := x.Tell(t.Context(), w.Store, brief, "one"); err != nil || x.web != web {
		t.Errorf("a second story of the brief has a web of its own, %v", err)
	}
	if _, err := x.Tell(t.Context(), w.Store, brief, "gone"); err == nil {
		t.Error("a story that is gone was told")
	}
}

func TestALineIsHeldAgainstTheSentenceThatHasMostOfIt(t *testing.T) {
	t.Parallel()
	x := &Anew{in: map[string][]int{}}
	x.keep("far", "Emergency personnel were notified and CPR was performed on the student, without success.")
	x.keep("near", "On February 28, 18 countries signed an additional protocol to the UN Convention on the Rights of the Child.")
	got := x.held("18 countries signed an additional protocol on the student.")
	if got.Near != 5 || got.Says != 6 || got.From[0] != "near" {
		t.Errorf("%d of %d words in a sentence of %v, want 5 of 6 of near", got.Near, got.Says, got.From)
	}
}
