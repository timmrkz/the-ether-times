package research

import (
	"regexp"
	"slices"
	"strings"

	"ethertimes/internal/store"
)

// planNumber is the number a question of the plan was given, as the list it
// read numbers those before it, R2. or 3., and ofFact its words for a fact,
// which mean nothing to anybody who does not have the file.
var (
	planNumber = regexp.MustCompile(`^(?:[RQ]?\d+[.):]\s+)+`)
	ofFact     = regexp.MustCompile(`(?i),?\s+(?:\(?(?:as )?(?:mentioned|stated|named|described|given|cited|noted) )?(?:in|by|from) facts? \d+\)?`)
	aFact      = regexp.MustCompile(`(?i)\bfacts? \d+`)
)

// raised is a question of the plan as it stands alone, empty for what asks
// nothing. Of the 26 the stories of 26 December 2026 raised, three were sent
// to the web and to Tim with a number of the plan before them, two spoke of
// "fact 9", and one was no question: "The vulnerability involves a single
// transaction authorization through an internal AI application."
func raised(text string) string {
	text = strings.TrimSpace(ofFact.ReplaceAllString(planNumber.ReplaceAllString(text, ""), ""))
	if !strings.HasSuffix(text, "?") || aFact.MatchString(text) {
		return ""
	}
	return text
}

// wantsNumber is a question for an amount, beside those of howMuch.
var wantsNumber = regexp.MustCompile(`(?i)^what (?:is|was|are|were) the (?:[\w-]+ ){0,3}(?:amounts?|value|number|volume|total|share|percentage|supply|size|cost|price)\b`)

// digits is a number as it is written.
var digits = regexp.MustCompile(`\d+(?:[.,]\d+)*`)

// states says a fact of the file states already what question asks: it is
// for an amount, and one fact has every number of the guess that the
// question has not. The model raised how many transactions brought 604,095
// USDC to Bybit, guessed 17, and had it from the fact that says so, which
// took the place of a question somebody had to look up.
func (st *state) states(question, guess string) bool {
	if !asksCount(question) && !wantsNumber.MatchString(question) {
		return false
	}
	in := digits.FindAllString(question, -1)
	want := slices.DeleteFunc(digits.FindAllString(guess, -1), func(n string) bool { return slices.Contains(in, n) })
	return len(want) > 0 && slices.ContainsFunc(st.res.Facts, func(f store.Fact) bool {
		has := digits.FindAllString(f.Quote+"\n"+f.Words(), -1)
		return !slices.ContainsFunc(want, func(n string) bool { return !slices.Contains(has, n) })
	})
}
