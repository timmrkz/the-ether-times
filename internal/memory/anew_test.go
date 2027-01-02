package memory

import (
	"strings"
	"testing"
)

// What memory tells of a story comes from its web alone, each line with how much of it one sentence has, and a story of
// the same brief is told from the same web.
func TestTheWebAloneTellsAStory(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	for _, who := range []string{"Herons", "Otters", "Badgers", "Plovers"} {
		for _, what := range []string{"lighthouse", "quarry", "orchard", "windmill"} {
			w.posts(who+what, "The "+who+" sold the "+what+" on Monday.\nThe "+what+" opened in spring.")
		}
	}
	brief := w.posts("one", "The Curlews bought the ferry on Friday.\nThe ferry crossed the estuary.")
	x := &Anew{}
	told, err := x.Tell(t.Context(), w.Store, brief, "one")
	if err != nil || len(told) == 0 || !strings.Contains(strings.ToLower(told[0].Line), "ferry") {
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
	x.keep("far", "The ferry crossed the estuary.")
	x.keep("near", "Curlews bought the ferry for 40 coins.")
	got := x.held("Curlews bought the ferry on Friday.")
	if got.Near != 3 || got.Says != 4 || got.From[0] != "near" {
		t.Errorf("%d of %d words in a sentence of %v, want 3 of 4 of near", got.Near, got.Says, got.From)
	}
}
