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

// wantsNumber is a question for an amount or a time, beside those of
// asksCount.
var wantsNumber = regexp.MustCompile(`(?i)^(?:when |at what time |what (?:is|was|are|were) the (?:[\w-]+ ){0,3}(?:amounts?|value|number|volume|total|share|percentage|supply|size|cost|price|fees?|rate|time|date)\b)`)

// figures are the numbers of a text as they are written, 604,095, 16:00, Q2
// or 10 billion, and the months, and aYear one of them that alone tells little: half the
// facts of a story name the year.
var (
	figures = regexp.MustCompile(`(?i)\bq[1-4]\b|\d+(?:[.,:]\d+)*(?: (?:thousand|million|billion|trillion)\b)?|\b(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\b`)
	aYear   = regexp.MustCompile(`^20\d\d$`)
)

// figuresOf is the figures of text, a month by its first three letters.
func figuresOf(text string) []string {
	out := figures.FindAllString(strings.ToLower(text), -1)
	for i, f := range out {
		if f[0] >= 'a' && f[0] != 'q' {
			out[i] = f[:3]
		}
	}
	return out
}

// states says a fact of the file states already what question asks: it is
// for an amount or a time, and one fact has every figure of the question and
// of the guess. The model raised how many transactions brought 604,095
// USDC to Bybit, guessed 17, and had it from the fact that says so, which
// took the place of a question somebody had to look up. Never one for a
// name: guessed as "accounts linked to Trump", as the fact has it, who got
// the $42 million was worth asking.
func (st *state) states(question, guess string) bool {
	if !asksCount(question) && !wantsNumber.MatchString(question) {
		return false
	}
	in, guessed := figuresOf(question), figuresOf(guess)
	if !slices.ContainsFunc(guessed, func(n string) bool { return !aYear.MatchString(n) && !slices.Contains(in, n) }) {
		return false
	}
	want := slices.Concat(in, guessed)
	return slices.ContainsFunc(st.res.Facts, func(f store.Fact) bool {
		has := figuresOf(f.Quote + "\n" + f.Words())
		return !slices.ContainsFunc(want, func(n string) bool { return !slices.Contains(has, n) })
	})
}
