package store

import (
	_ "embed"
	"encoding/json"
	"testing"
)

// marksRead is where a mark stands in a text, by the letter each begins at. The
// card is held to the same, frontend/src/lib/unstated.test.ts.
//
//go:embed testdata/marks.json
var marksRead []byte

// A mark is red on a card only where it stands as itself, since a right number
// in red makes the user look up what was right all along.
func TestAMarkStandsOnlyAsItself(t *testing.T) {
	t.Parallel()
	var cases []struct {
		Text, Mark string
		At         []int
	}
	if err := json.Unmarshal(marksRead, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("read %d cases: %v", len(cases), err)
	}
	for _, c := range cases {
		if got := MarkStands(c.Text, c.Mark); got != (len(c.At) > 0) {
			t.Errorf("%q in %q is %v, want it at %v", c.Mark, c.Text, got, c.At)
		}
	}
}

// A number red in one draft of a round is not red in a wording that has another
// number, which only begins alike.
func TestAMarkOfOneDraftIsNotOnAnothersNumber(t *testing.T) {
	t.Parallel()
	s := Story{Drafts: []Draft{{Blurb: "It took $5$ billion.", Unstated: "$5"}}}
	if got := s.MarksOn(Draft{Blurb: "It took $5 billion."}, 0); got != "" {
		t.Errorf("marked %q on a wording that does not say it", got)
	}
}
