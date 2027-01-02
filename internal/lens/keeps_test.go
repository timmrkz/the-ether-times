package lens

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// toldOf is the lines about Vaultco told of page one, which says all of text and whose story is its first line on Vaultco, where a shop hires a crew elsewhere.
func toldOf(text ...string) []string {
	k := market()
	for i := range 12 {
		k.pour(fmt.Sprintf("how%d", i), day, "Money", fmt.Sprintf("Shop%d hired the crew%d.", i, i))
	}
	k.pour("one", day, append([]string{"Money"}, text...)...)
	w := See(&k.space, till(day.Add(time.Hour)))
	own := text[slices.IndexFunc(text, func(l string) bool { return strings.Contains(l, "Vaultco") })]
	var out []string
	for _, s := range tells(w, w.Grind([]string{own}), Weights{behavior: &Behavior{}}, k) {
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
	if got := toldOf("Vaultco hired the relief.", "Vaultco hired 12 drivers in Porto."); !slices.Equal(got, []string{"Vaultco hired 12 drivers in Porto."}) {
		t.Errorf("it told %q", got)
	}
	if got := toldOf("Vaultco hired the relief."); len(got) == 0 {
		t.Error("it told nothing of a story that says no more")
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

// Of 900 bright sentences memory told 267. Many it left out had a colon, a quote or a second sentence beside what they
// say, or an act that is mostly a thing, like "trade".
func TestASentenceIsReadForWhatItsOwnPartSays(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"Vaultco hired 40 drivers, so the trains run again.":  "Vaultco hired 40 drivers.",
		"Vaultco hired 40 drivers: all of them from Gateway.": "Vaultco hired 40 drivers.",
		"Vaultco hired 40 drivers, Zenbank said.":             "Zenbank said Vaultco hired 40 drivers.",
	} {
		for i := range 12 {
			line += fmt.Sprintf("|Farmer%d said that the goats won.", i)
		}
		// A story with few whole sentences takes the others too, so it has enough of them.
		text := strings.Split(line, "|")
		for i := range leastSound {
			text = append(text, fmt.Sprintf("The farmers near Porto sold %d goats of Vaultco at noon.", i+2))
		}
		got := toldOf(text...)
		if len(got) == 0 || got[0] != want {
			t.Errorf("of %q it told %q, want %q first", text[0], got, want)
		}
	}
}

// What belongs to an act is told with it, "away" of "put its wallet away", and no line ends in whose it is.
func TestALineKeepsTheLittleWordsItNeeds(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"Vaultco put its coins away.":                   "Vaultco put its coins away.",
		"Vaultco used trains, whose doors are new.":     "Vaultco used trains.",
		"Vaultco shows $40 million going in on Monday.": "Vaultco shows $40 million going in on Monday.",
	} {
		for i := range 12 {
			line += fmt.Sprintf("|Farmer%d put the goats away.", i)
		}
		got := toldOf(strings.Split(line, "|")...)
		if len(got) == 0 || got[0] != want {
			t.Errorf("of %q it told %q, want %q", strings.Split(line, "|")[0], got, want)
		}
	}
}

// A line that stops early or lost a small word read as broken to another agent, a third of all lines it read.
func TestALineWithAHoleIsNotTold(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"Vaultco sold 40 trains to Gateway.":                                      "Vaultco sold 40 trains to Gateway.",
		"Vaultco posted losses of 40 coins between January and May.":              "",
		"Vaultco said the interest the vault earned fell.":                        "",
		"Vaultco holds a lead though not a majority in trains.":                   "",
		"Gateway reported that Vaultco had become the first bank to sell trains.": "",
	} {
		for i := range 12 {
			line += fmt.Sprintf("|Farmer%d sold 30 goats to the zoo.", i)
		}
		for _, got := range toldOf(strings.Split(line, "|")...) {
			if got != want && (strings.Contains(got, "between January.") || strings.Contains(got, "vault earned.") || strings.Contains(got, "though a majority") || strings.Contains(got, "the bank.")) {
				t.Errorf("of %q it told %q", strings.Split(line, "|")[0], got)
			}
		}
		if want != "" && !slices.Contains(toldOf(strings.Split(line, "|")...), want) {
			t.Errorf("it didn't tell %q", want)
		}
	}
}

// What makers write of their own news says "we" somewhere, and all of it was left out.
func TestALineOfTheMakersOwnIsToldWithoutTheWe(t *testing.T) {
	t.Parallel()
	lines := []string{"Vaultco opened 12 banks, and we hired a guard."}
	for i := range 14 {
		lines = append(lines, fmt.Sprintf("Farmer%d opened 12 zoos.", i), fmt.Sprintf("Farmer%d hired a guard.", i))
	}
	got := toldOf(lines...)
	if !slices.Contains(got, "Vaultco opened 12 banks.") {
		t.Errorf("it told %q, and not what Vaultco opened", got)
	}
	for _, line := range got {
		if ours(strings.Fields(strings.ToLower(line))) {
			t.Errorf("it told %q, and memory is no we", line)
		}
	}
}

// "The report is live" and another firm's "report showed 6 %" became one line, for a year both had.
func TestAYearInCommonMakesNoTwoThingsOne(t *testing.T) {
	t.Parallel()
	got := toldOf("The Vaultco 2026 report is live.", "The 2026 report of Gateway showed 6% in losses.", "Money locked in Vaultco halved from $30 in January to $15.")
	if !slices.Contains(got, "The Vaultco 2026 report is live.") && !slices.Contains(got, "The Vaultco report is live.") {
		t.Errorf("it told %q, and not that the report is live", got)
	}
}
