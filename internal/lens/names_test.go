package lens

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/bubbles"
)

// What a name is, is read where a page says it in commas, and nowhere else.
func TestWhatANameIsIsReadInCommas(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"Vaultco, a bank for robots, paid the crew on Monday.":                "a bank for robots",
		"The crew thanked Vaultco, the largest bank of Lisbon.":               "the largest bank of Lisbon",
		"Vaultco, the firm said, paid the crew on Monday.":                    "",
		"Vaultco, a bank, and Zenbank paid the crew on Monday.":               "",
		"On Monday the crew left Vaultco, a 64% drop within hours, and wept.": "",
		"Vaultco, the other of the two, paid the crew on Monday.":             "",
	} {
		if got := names([]string{text}, []bubbles.Telling{{}})["vaultco"].what; got != want {
			t.Errorf("of %q Vaultco is %q, want %q", text, got, want)
		}
	}
}

// Two pages that call it two things leave it unsaid, and the more pages are right.
func TestANameIsWhatMostPagesCallIt(t *testing.T) {
	t.Parallel()
	bank, club := called{"a large bank", bubbles.Telling{Of: "one"}}, called{"a club", bubbles.Telling{Of: "two"}}
	if got, ok := agreed([]called{bank, club}); ok {
		t.Errorf("it is %q, and another page says otherwise", got.what)
	}
	if got, ok := agreed([]called{bank, club, {"a bank", bubbles.Telling{Of: "three"}}}); !ok || got.what != "a bank" {
		t.Errorf("it is %q", got.what)
	}
}

// A reader is told who somebody is the first time, from whatever page knows it, and only then.
func TestALineSaysWhoSomebodyIsOnce(t *testing.T) {
	t.Parallel()
	k := market()
	k.pour("one", day, "Money", "Vaultco hired the Gateway team.", "Vaultco opened offices in Lisbon.")
	k.pour("long ago", day, "Robots", "Vaultco, a bank for robots, painted its doors.")
	w := See(&k.space, till(day.Add(time.Hour)))
	told := tells(w, w.Grind([]string{"Vaultco hired the Gateway team", "Vaultco opened offices in Lisbon."}), Weights{behavior: &Behavior{}}, k)
	if len(told) == 0 || !strings.HasPrefix(told[0].Line, "Vaultco, a bank for robots, ") || told[0].From[len(told[0].From)-1].Of != "long ago" {
		t.Fatalf("it told %+v", told)
	}
	for _, s := range told[1:] {
		if strings.Contains(s.Line, "a bank for robots") {
			t.Errorf("it said so again in %q", s.Line)
		}
	}
}
