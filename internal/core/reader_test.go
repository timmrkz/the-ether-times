package core

import (
	"slices"
	"testing"
)

// zoo is made-up news: whole sentences for the teacher, and headlines it is never asked about.
func zoo() []Text {
	var out []Text
	who := []string{"Otters", "Badgers", "Herons", "Weasels", "Lynxes", "Beavers"}
	what := []string{"the bridge", "the harbour", "the old mill", "the orchard", "the lighthouse", "the quarry"}
	did := []string{"painted", "bought", "closed", "repaired", "sold", "opened"}
	for i, a := range who {
		for j, b := range what {
			out = append(out, Text{
				a + " " + did[(i+j)%len(did)] + " " + b[len("the "):],
				"The " + a + " " + did[(i+j)%len(did)] + " " + b + " on Monday.",
				"They " + did[(i+2*j)%len(did)] + " " + b + " in the spring.",
			})
		}
	}
	return out
}

func TestReaderSaysWhoDoesWhatInAHeadline(t *testing.T) {
	r := Learn(t.Context(), zoo())
	got, sure := r.read([]string{"Herons", "sold", "orchard"}, true)
	if want := []label{whoHead, act, whatHead}; !slices.Equal(got, want) {
		t.Errorf("read %v, want %v", got, want)
	}
	for k, x := range sure {
		if x <= .5 || x > 1.001 {
			t.Errorf("word %d is sure %.2f, want more than half", k, x)
		}
	}
}

func TestReaderLearnsTheSameEveryTime(t *testing.T) {
	line := []string{"Herons", "sold", "orchard"}
	_, first := Learn(t.Context(), zoo()).read(line, true)
	_, again := Learn(t.Context(), zoo()).read(line, true)
	if !slices.Equal(first, again) {
		t.Errorf("sure %v, then %v", first, again)
	}
}
