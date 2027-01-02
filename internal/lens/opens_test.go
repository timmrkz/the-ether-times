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
		"Spot Ether exchange-traded funds recorded $3.1 million in net outflows over the 90 days through Dec. 11.": "recorded",
		"Five companies that acquired 14.45% of Vaultco in May 2026 face an estimated $3 billion in paper losses.": "face",
		"Money locked in DeFi nearly halved in 2026, from $30 in January to $15 by mid-December.":                  "halved",
		"14 attacks in four days, and three bridges lost most of the $18.6M.":                                      "lost",
		`This "$1,250 ZEN Buyer" bought 25,002 $ZEN ($31.26M) at an average price of $1,250 a month ago.`:          "bought",
		"A $ZEN whale who previously bought 1.31M $ZEN at an average price of $11.32 is now down over $9M (-61%).": "$",
	} {
		words := mended(grammar.Hang(line))
		if at := slices.IndexFunc(words, func(w grammar.Hung) bool { return w.On < 0 }); at < 0 || words[at].Text != want {
			t.Errorf("%q hangs on %v, want %q", line, words, want)
		}
	}
	words := mended(grammar.Hang("Zenbank lowered the bank’s end-2026 price target from $310 to $250."))
	if at := slices.IndexFunc(words, func(w grammar.Hung) bool { return w.As == "obj" }); at < 0 || words[at].Text != "target" {
		t.Errorf("what was lowered is not the target: %v", words)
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

// "Scraps" in "Zenbank scraps bonuses" was read as a thing, so the news of a story was no act at all.
func TestAnActTakenForAThingIsReadAsOne(t *testing.T) {
	t.Parallel()
	f := &Forms{of: map[string]float64{"scraps": 9, "plans": 9}, things: map[string]float64{"plans": 2}}
	for line, want := range map[string]string{
		"Zenbank scraps bonuses amid EU Russia sanctions designation": "scraps",
		"Zodial plans to gradually wind down its lending by Dec. 31.": "plans",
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

// Who a line is about was taken from the wrong word, so "14 attacks lost most of it" was told of three bridges.
func TestWhoItIsAboutIsTheOneThatDidIt(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"14 attacks in four days, and three bridges lost most of the $18.6M.":          "bridges",
		"The gap between stocks and gold has collapsed to roughly $300 million.":       "gap",
		"On December 18, 2026, Vaultco's contract on Ethereum was robbed of its keys.": "contract",
		"Old Bitcoin worth more than $30 billion moved to safer addresses in a week.":  "Bitcoin",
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
