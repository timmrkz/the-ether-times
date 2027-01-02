package lens

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/grammar"
)

// A story told a true detail first and its news late or never, in ten of fifteen stories other agents read.
func TestAStoryOpensWithWhatItsHeadlineSaysHappened(t *testing.T) {
	t.Parallel()
	for from, want := range map[string]string{
		"Zenbank pauses withdrawals after odd moves|Zenbank serves 40 banks in the north.|Zenbank hired 12 guards on Monday.": "Zenbank pauses withdrawals after odd moves.",
		"Vaultco hacked on Gateway|Vaultco serves 40 banks in the north.":                                                     "Vaultco was hacked on Gateway.",
		"Vaultco to close 12 banks|Vaultco serves 40 farmers in the north.":                                                   "Vaultco will close 12 banks.",
		"r402 supports trains|The makers of r402 hired 12 guards on Monday.":                                                  "r402 supports trains.",
	} {
		lines := strings.Split(from, "|")
		k := market()
		for i := range 12 {
			k.pour(fmt.Sprintf("how%d", i), day, "Goats", fmt.Sprintf("Farmer%d was hacked on Monday.", i), fmt.Sprintf("Farmer%d supports goats.", i))
		}
		k.pour("one", day, lines...)
		w := See(&k.space, till(day.Add(time.Hour)))
		if got := tells(w, w.Grind(lines[:1]), Weights{behavior: &Behavior{}}, k); len(got) == 0 || got[0].Line != want {
			t.Errorf("of %q it told %q, want %q first", lines[0], linesOf(got), want)
		}
	}
}

// The grammar hung a whole sentence on its first thing, so what happened in it was never told.
func TestAWholeSentenceHangsOnItsAct(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"Spot Wheat farm-run trusts booked $7.4 million in fresh losses over its 12 weeks until March 3.":     "booked",
		"Seven firms that acquired 9.27% of Gateway in June 2025 face an expected $7 million in unpaid rent.": "face",
		"Cash stored in farms nearly halved in 2024, from $12 in March to $25 by late October.":               "halved",
		"9 thefts in two weeks, and five farms lost much of their $2.7M.":                                     "lost",
		`This "$40 GOAT Seller" sold 7,310 $GOAT ($292K) at a usual price of $40 last year.`:                  "sold",
		"A $GOAT farmer who once bought 2.4M $GOAT at a usual price of $3.15 is still up nearly $6M (+18%).":  "$",
	} {
		words := mended(grammar.Hang(line))
		if at := slices.IndexFunc(words, func(w grammar.Hung) bool { return w.On < 0 }); at < 0 || words[at].Text != want {
			t.Errorf("%q hangs on %v, want %q", line, words, want)
		}
	}
	words := mended(grammar.Hang("Gateway raised the shop’s end-2025 sales goal from $12 to $19."))
	if at := slices.IndexFunc(words, func(w grammar.Hung) bool { return w.As == "obj" }); at < 0 || words[at].Text != "goal" {
		t.Errorf("what was raised is not the goal: %v", words)
	}
}

// What stands before a colon says what a line is about, and what stands behind it was not read as a sentence.
func TestASentenceBehindAColonIsReadByItself(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"Road to new keys, day 8: Zenbank swapped a million coins.": "Zenbank swapped a million coins.",
		"Zenbank: the old coins must leave the market.":             "Zenbank: the old coins must leave the market.",
		"Zenbank lost three things: coins fell to the floor.":       "Zenbank lost three things: coins fell to the floor.",
	} {
		if got := pastColon(line); got != want {
			t.Errorf("of %q it reads %q, want %q", line, got, want)
		}
	}
}

// "Scraps" in "Gateway scraps lunches" was read as a thing, so the news of a story was no act at all.
func TestAnActTakenForAThingIsReadAsOne(t *testing.T) {
	t.Parallel()
	f := &Forms{of: map[string]float64{"scraps": 9, "plans": 9}, things: map[string]float64{"plans": 2}}
	for line, want := range map[string]string{
		"Gateway scraps lunches amid UK France fishing row":       "scraps",
		"Farmial plans to slowly wind down its bakery by Nov. 3.": "plans",
	} {
		words := f.acted(mended(grammar.Hang(line)))
		if at := slices.IndexFunc(words, func(w grammar.Hung) bool { return w.On < 0 }); at < 0 || words[at].Text != want {
			t.Errorf("%q hangs on %v, want %q", line, words, want)
		}
	}
	if words := f.acted(mended(grammar.Hang("Zenbank sold its plans to Gateway."))); words != nil {
		t.Errorf("a line with an act of its own was hung on another: %v", words)
	}
}

// Who a line is about was taken from the wrong word, so "9 thefts lost much of it" was told of five farms.
func TestWhoItIsAboutIsTheOneThatDidIt(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"9 thefts in two weeks, and five farms lost much of their $2.7M.":            "farms",
		"The distance between goats and sheep has shrunk to about $40 million.":      "distance",
		"On March 3, 2025, Vaultco's stall in Porto was robbed of its goats.":        "stall",
		"Spare Silver worth less than $5 million went to other vaults within a day.": "Silver",
	} {
		var who []string
		for _, w := range mended(grammar.Hang(line)) {
			if strings.HasPrefix(w.As, "nsubj") {
				who = append(who, w.Text)
			}
		}
		if !slices.Equal(who, []string{want}) {
			t.Errorf("%q is about %q, want %q", line, who, want)
		}
	}
}

func linesOf(told []Said) []string {
	var out []string
	for _, s := range told {
		out = append(out, s.Line)
	}
	return out
}
