package lens

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// toldOf is the lines about Vaultco told of page one, which says all of text, where a shop hires a crew elsewhere.
func toldOf(text ...string) []string {
	k := market()
	for i := range 12 {
		k.pour(fmt.Sprintf("how%d", i), day, "Money", fmt.Sprintf("Shop%d hired the crew%d.", i, i))
	}
	k.pour("one", day, append([]string{"Money"}, text...)...)
	w := See(&k.space, till(day.Add(time.Hour)))
	var out []string
	for _, s := range tells(w, w.Grind(text), Weights{behavior: &Behavior{}}, k) {
		if strings.Contains(s.Line, "Vaultco") {
			out = append(out, s.Line)
		}
	}
	return out
}

// The user saw lines that had lost the very word that made their point, "access" for "physical access".
func TestALineKeepsWhatTellsWhichOneIsMeant(t *testing.T) {
	t.Parallel()
	for _, line := range []string{
		"Vaultco hired a physical guard.",
		"Vaultco hired drivers trained by Gateway.",
		"Vaultco hired nearly 40 drivers.",
	} {
		if got := toldOf(line); !slices.Contains(got, line) {
			t.Errorf("of %q it told %q", line, got)
		}
	}
}

// "The relief" says nothing to who was never told of any.
func TestAThingNobodyNamedIsNotPointedTo(t *testing.T) {
	t.Parallel()
	if got := toldOf("Vaultco hired the relief."); len(got) > 0 {
		t.Errorf("it told %q", got)
	}
	if got := toldOf("The Gateway relief came to Lisbon.", "Vaultco hired the relief."); !slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, "Vaultco hired the Gateway relief") }) {
		t.Errorf("its page names it, and it told %q", got)
	}
}

// "Requires the app be installed" tells of no app that was.
func TestWhatIsOnlyAskedForIsNotToldAsDone(t *testing.T) {
	t.Parallel()
	if got := toldOf("The flaw requires that the Vaultco app be installed."); slices.ContainsFunc(got, func(l string) bool {
		return strings.HasSuffix(l, "app be installed.") && !strings.Contains(l, "requires")
	}) {
		t.Errorf("it told %q", got)
	}
}
