package store

import "testing"

// A mark is red on a card only where it stands as itself, since a right number
// in red makes the user look up what was right all along.
func TestAMarkStandsOnlyAsItself(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text, mark string
		want       bool
	}{
		{"It took $5 billion.", "$5", false},
		{"It took $5 billion, then $5.", "$5", true},
		{"It took $5$ billion.", "$5", true},
		{"It took $5bn.", "$5", false},
		{"It took $5 by mistake.", "$5", true},
		{"Up 14 %.", "4 %", false},
		{"Up 2.4 %.", "4 %", false},
		{"Up 4 %.", "4", false},
		{"Up 4 % today.", "4 %", true},
		{"It hit 40,000.5.", "40,000", false},
		{"It ended at 40,000.", "40,000", true},
		{"SEAL lost $7.88 million. It grew.", "SEAL lost $7.88 million.", true},
		{"SEAL leads", "SEAL leads", true},
		{"SEAL leads", "", false},
	} {
		if got := MarkStands(c.text, c.mark); got != c.want {
			t.Errorf("%q in %q is %v, want %v", c.mark, c.text, got, c.want)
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
