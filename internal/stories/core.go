package stories

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ethertimes/internal/store"
)

// The core of a round of drafts is the few facts the story stands on,
// which every draft of the round carries, each in words of its own. The
// model names them in its answer, after its aim and before the drafts,
// see draftSchema, and Go holds it to them, see coreRule and carries.
// Told that every draft carries "facts of its own", the drafts of 18 and
// 19 December 2026 spread a story's key facts over the round: Aztec's
// record of 32,820 was in draft 11 alone and Tim edited draft 9, GALA's
// 23 % fall in drafts 0, 2 and 3 and he edited draft 1, so he copied the
// facts over by hand. 12 of the 44 sentences he added in 48 edits told a
// fact some draft or the sources already had. See the spec of 20
// December 2026, which he chose. Past the core a draft tells only facts
// about it: made to hold one no other draft has, a round took them from
// other news its research had read.

// coreFacts and coreMost are how many core facts a round names at most,
// and how long one may be in letters: Aztec's "Daily transactions hit a
// record 32,820 on 18 December, up 47 % in a week" is 76. coreAmounts is how many of the
// core's amounts each draft has to carry, the first: a blurb of 50
// words holds two to four numbers in Tim's own, not every one the core
// could name.
const (
	coreFacts   = 3
	coreMost    = 120
	coreAmounts = 3
)

// coreFormat is what the format says of the core. What Tim added most
// to the drafts he edited was what a number compares with, its record,
// its peers or its share, so the core asks for it.
const coreFormat = "Every draft carries the core, the one to three facts the story stands on, each in a few words with its numbers as the sources state them: what happened, and what a number compares with, its record, peers, share or what it was before. " +
	"An answer the sources give to Tim's note is in the core. Beyond it, a draft tells only facts about the core, where there are enough one no other draft has. "

// An amount is a number a text states that counts as a fact: one with a
// unit, a per cent, a dollar sign or a word of size, or one of 32 or
// more that is not a year. A day of the month, a count of a few and a
// year say too little to hold a draft to. The interface reads them the
// same in lib/amounts.ts, held to it by testdata/amounts.json.
type amount struct {
	value   float64
	percent bool
}

// amountPattern is a number as the sources and drafts write them: with
// commas or not, a point, a sign of money before it and a unit after, with
// a space, one that does not break or nothing between, or a hyphen after a
// sign of money: $3.5T, $250-million.
var amountPattern = regexp.MustCompile(`(?i)(\$\s?)?(\d{1,3}(?:,\d{3})+|\d+)(\.\d+)?(?:[\s\x{a0}\x{202f}-]?(%|percent\b|per cent\b|k\b|thousand\b|m\b|mn\b|mln\b|million\b|b\b|bn\b|bln\b|billion\b|t\b|tn\b|trn\b|trillion\b))?`)

// cutAddress is the first half of an address cut short, 0xa507…86b1, whose
// second counts nothing.
var cutAddress = regexp.MustCompile(`0x[0-9a-f]+…$`)

// sizes are what a word of size makes a number.
var sizes = map[string]float64{"k": 1e3, "thousand": 1e3, "m": 1e6, "mn": 1e6, "mln": 1e6, "million": 1e6, "b": 1e9, "bn": 1e9, "bln": 1e9, "billion": 1e9, "t": 1e12, "tn": 1e12, "trn": 1e12, "trillion": 1e12}

// amounts is the amounts text states, in order. A number that names
// something, the 8483 of EIP-8483, the 6 of v6 or the 2 of L2, is none.
func amounts(text string) []amount {
	var out []amount
	for _, f := range amountsIn(text) {
		out = append(out, f.amount)
	}
	return out
}

// written is an amount and the words text writes it in, its sign of
// money, its digits and its unit, which a card marks, see unstatedRule.
type written struct {
	amount
	text string
}

// amountsIn is amounts with the words each is written in.
func amountsIn(text string) []written {
	var out []written
	for _, m := range amountPattern.FindAllStringSubmatchIndex(text, -1) {
		start := m[0]
		if m[2] >= 0 {
			start = m[4]
		}
		if start > 0 && names(text[:start]) {
			continue
		}
		digits := strings.ReplaceAll(text[m[4]:m[5]], ",", "")
		if m[6] >= 0 {
			digits += text[m[6]:m[7]]
		}
		v, err := strconv.ParseFloat(digits, 64)
		if err != nil {
			continue
		}
		unit, end := "", m[1]
		if m[8] >= 0 {
			unit = strings.ToLower(text[m[8]:m[9]])
			// The 21-million of a link's "1-21-million-loss" is 1.21 million.
			if m[2] < 0 && text[m[8]-1] == '-' {
				unit, end = "", m[8]-1
			}
		}
		a := amount{value: v}
		switch {
		case unit == "%" || unit == "percent" || unit == "per cent":
			a.percent = true
		case unit != "":
			a.value *= sizes[unit]
		case m[2] >= 0:
		case v < 32 || (v >= 1900 && v <= 2100 && m[6] < 0 && !strings.Contains(text[m[4]:m[5]], ",")):
			continue
		}
		out = append(out, written{a, text[m[0]:end]})
	}
	return out
}

// names says what stands right before a number makes it part of a name
// or a time: a letter, a hash, a point, a colon or a digit, a hyphen
// after a letter, or the first half of an address. The 45 of 14:45 is no
// amount.
func names(before string) bool {
	if strings.HasSuffix(before, "…") && cutAddress.MatchString(before[max(0, len(before)-12):]) {
		return true
	}
	c := before[len(before)-1]
	if c == '-' && len(before) > 1 {
		c = before[len(before)-2]
		return 'a' <= c|0x20 && c|0x20 <= 'z'
	}
	return 'a' <= c|0x20 && c|0x20 <= 'z' || c == '#' || c == '.' || c == '_' || c == ':' || ('0' <= c && c <= '9')
}

// same says a and b are one amount as two texts may write it: 32,820 and
// 32k, $1.63 million and 1.6 million, 125 % and 125 percent. A number
// said in thousands, see num.InK, or rounded is within 3 % of itself.
func same(a, b float64) bool {
	if a == b {
		return true
	}
	big := math.Max(math.Abs(a), math.Abs(b))
	return big > 0 && math.Abs(a-b)/big <= 0.03
}

// restated says now states no more than was does: the same words, with the
// same numbers or was's said shorter, 137k for 136,705. Of 22 December 2026
// the fact check put that one right, and Tim rounds his numbers himself. A
// number further off than every other comparison here allows is another one,
// see same: £40 billion for £35 billion.
func restated(was, now string) bool {
	to, from := amounts(was), amounts(now)
	return wordsBeside(was) == wordsBeside(now) && slices.EqualFunc(to, from, func(short, long amount) bool {
		return short.percent == long.percent && same(short.value, long.value) && shorterSaid(short.value, long.value)
	})
}

// wordsBeside is the letters of text without its amounts. A point in a
// number that is none stays, so 1.5 is not 15.
func wordsBeside(text string) string {
	return lettersOf(pointIn.ReplaceAllString(amountPattern.ReplaceAllStringFunc(text, func(n string) string {
		if len(amounts(n)) == 0 {
			return n
		}
		return " "
	}), "${1}point${2}"))
}

// pointIn is a point between the digits of a number.
var pointIn = regexp.MustCompile(`(\d)\.(\d)`)

// shorterSaid says short is long with fewer of its digits, rounded or cut
// off, or long itself.
func shorterSaid(short, long float64) bool {
	if short == long {
		return true
	}
	digits := func(x float64) (string, string) {
		m, e, _ := strings.Cut(strconv.FormatFloat(math.Abs(x), 'e', -1, 64), "e")
		return strings.Replace(m, ".", "", 1), e
	}
	of, power := digits(short)
	whole, wholePower := digits(long)
	if len(of) >= len(whole) {
		return false
	}
	return power == wholePower && strings.HasPrefix(whole, of) ||
		strconv.FormatFloat(math.Abs(long), 'e', len(of)-1, 64) == strconv.FormatFloat(math.Abs(short), 'e', len(of)-1, 64)
}

// holds says one of pool is x, a per cent only where x is one.
func holds(pool []amount, x amount) bool {
	for _, p := range pool {
		if p.percent == x.percent && same(p.value, x.value) {
			return true
		}
	}
	return false
}

// coreRule is how a round's core is held to the sources the drafting
// reads, from, and, for a data story, to its findings: it says what the
// core misses, "" when it misses nothing. Every amount
// of the core is one the sources state, and a data story's core holds
// the change its findings state, a per cent, where they state one, and
// a number of a finding it compares with, its value, what it was before
// or its record, so no draft tells the move without what it moved from.
// A record or a milestone states no per cent, so its core needs none.
// An answer with no core misses nothing: a stand-in model writes none.
func coreRule(from string, findings []string) func(core []string) string {
	pool := amounts(from)
	var changes, values []amount
	for _, f := range findings {
		for _, a := range amounts(f) {
			if a.percent {
				changes = append(changes, a)
			} else {
				values = append(values, a)
			}
		}
	}
	return func(core []string) string {
		if len(core) == 0 {
			return ""
		}
		var unstated []amount
		var all []amount
		for _, c := range core {
			for _, a := range amounts(c) {
				if !holds(pool, a) && !holds(unstated, a) {
					unstated = append(unstated, a)
				}
				all = append(all, a)
			}
		}
		var miss []string
		if len(unstated) > 0 {
			var told []string
			for _, a := range unstated {
				told = append(told, said(a))
			}
			miss = append(miss, "the sources state none of "+strings.Join(told, ", "))
		}
		changed, compared := len(changes) == 0, len(values) == 0
		for _, a := range all {
			changed = changed || (a.percent && holds(changes, a))
			compared = compared || (!a.percent && holds(values, a))
		}
		switch {
		case !changed && !compared:
			miss = append(miss, "a data story's core holds the change its finding states, a per cent, and the number it compares with, its value, what it was before or its record, as the finding states them")
		case !changed:
			miss = append(miss, "a data story's core holds the change its finding states, a per cent, as the finding states it")
		case !compared:
			miss = append(miss, "a data story's core holds the number its change compares with, its value, what it was before or its record, as the finding states it")
		}
		if len(miss) == 0 {
			return ""
		}
		return "\n\nThe core you named misses: " + strings.Join(miss, ", and ") + ". Name a core the sources state, and write every draft to carry it."
	}
}

// said is an amount as the core missing it is told.
func said(a amount) string {
	s := strconv.FormatFloat(a.value, 'f', -1, 64)
	if a.percent {
		s += " %"
	}
	return s
}

// coreAmountsOf is the amounts every draft of a round with core carries,
// the first coreAmounts of them.
func coreAmountsOf(core []string) []amount {
	var out []amount
	for _, c := range core {
		for _, a := range amounts(c) {
			if len(out) < coreAmounts && !holds(out, a) {
				out = append(out, a)
			}
		}
	}
	return out
}

// Stated says every amount text names is one the sources, from, state.
func Stated(text, from string) bool { return unstatedRule(from)(store.Draft{Blurb: text}) == "" }

// countWords are the words that say a number in letters. One is none of
// them, since "the one to upgrade" counts nothing, nor are third and zero
// alone, a third party and zero-knowledge.
var countWords = regexp.MustCompile(`(?i)\b(?:two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|(?:thir|four|fif|six|seven|eigh|nine)teen|(?:twen|thir|for|fif|six|seven|eigh|nine)ty|(?:dozen|hundred|thousand|million|billion|trillion)s?|half|halved|halves|twice|doubled?|doubles|tripled?|triples|quadrupled?|one (?:third|quarter|fifth)|(?:third|quarter|fifth)s? of|(?:two|three|four|five|ten|hundred|thousand)fold)\b`)

// These say what a number stands in where it counts nothing: the day of a
// month before or after its name, a time, a date in digits, a version of
// two points, an address or a name that starts with 0x or in digits.
var (
	dayAfter   = regexp.MustCompile(`(?i)^(?:st|nd|rd|th)?[\s-]+(?:of\s+)?` + monthName + `\b`)
	dayBefore  = regexp.MustCompile(`(?i)\b` + monthName + `\b\.?\s+$`)
	clockAfter = regexp.MustCompile(`(?i)^(?::\d|\s?[ap]\.?m\b|\s?(?:utc|gmt|cet|cest|est|et)\b)`)
	dateAfter  = regexp.MustCompile(`^(?:/\d|\.\d)`)
	dateBefore = regexp.MustCompile(`(?:\b\d{4}-(?:\d\d-)?|\d/)$`)
	nameAfter  = regexp.MustCompile(`^(?:x[0-9A-Za-z]|[A-Za-z]{4,})`)
	unitAfter  = regexp.MustCompile(`(?i)^(?:gwei|[kmgt]bps|times|fold)`)
	// placed is what a number after it is the name of, not how many.
	placed = regexp.MustCompile(`(?i)\b(?:layer|phase|stage|type|level|tier|version|release|part|step|chapter|section|article|block|slot|epoch|eip|erc|rip|no|number|q)\.?\s$`)
	// yearBefore is what stands before a year, and thingsAfter what stands
	// after a number that is no year and no version: a unit, or things.
	yearBefore  = regexp.MustCompile(`(?i)\b(?:in|since|by|of|from|until|till|through|during|before|after|late|early|mid|q[1-4]|` + monthName + `\b),?[\s-]$`)
	thingsAfter = regexp.MustCompile(`^\s?(?:[A-Z]{2,}\b|[KMGT]i?B\b|gwei\b|x\b|per\b|[a-z]+ [a-z]+s\b|[a-z]{2,}s\b)`)
	verbAfter   = regexp.MustCompile(`^\s?(?:is|was|has|does|as|its|this)\b`)
	nameBefore  = regexp.MustCompile(`\b[A-Z]\w+\s$`)
)

// Counts says text states a number of something, a small one too, 1.8 times
// or two servers, which amounts leaves out. A year, a day, a version and a
// number in a name, 0xProject or Layer 2, say how much of nothing. In doubt
// it counts, since a right answer refused is lost.
func Counts(text string) bool {
	for _, m := range amountPattern.FindAllStringSubmatchIndex(text, -1) {
		if m[8] >= 0 || m[2] >= 0 {
			return true
		}
		start, end, point := m[4], m[5], m[6] >= 0
		if point {
			end = m[7]
		}
		if counts(text[:start], text[start:end], text[end:], point) {
			return true
		}
	}
	return countWords.MatchString(text)
}

// counts says the number n, with a point in it or not, says how much of
// something between before and after, see Counts.
func counts(before, n, after string, point bool) bool {
	if before != "" && names(before) || placed.MatchString(before) || dateBefore.MatchString(before) ||
		dateAfter.MatchString(after) || clockAfter.MatchString(after) || nameAfter.MatchString(after) && !unitAfter.MatchString(after) {
		return false
	}
	things := thingsAfter.MatchString(after) && !verbAfter.MatchString(after)
	if point {
		return things || !nameBefore.MatchString(before)
	}
	v, err := strconv.Atoi(n)
	switch {
	case err != nil:
		return true
	case v <= 31 && (dayAfter.MatchString(after) || dayBefore.MatchString(before)):
		return false
	case v >= 1900 && v <= 2100:
		return things && !yearBefore.MatchString(before)
	}
	return true
}

// unstatedRule is how a round marks the numbers of a draft no source
// of from states, see store.Draft's Unstated: each as the draft writes
// it, one a line, "" for none. A draft with a made-up number is kept
// and the number marked on its card, never left out, since what is
// next to it is often what Tim keeps, as he asked on 20 December 2026.
// What is held to from is what the core is, see coreRule.
func unstatedRule(from string) func(d store.Draft) string {
	pool := amounts(from)
	return func(d store.Draft) string {
		var out []string
		for _, text := range []string{d.Headline, d.Blurb} {
			for _, w := range amountsIn(text) {
				if !holds(pool, w.amount) && !slices.Contains(out, w.text) {
					out = append(out, w.text)
				}
			}
		}
		return strings.Join(out, "\n")
	}
}

// Told says of a fact whether its words state an amount drafts tell, so
// research keeps the fact behind a number a draft told, and a redraft
// can still back it, issue 369.
func Told(drafts string) func(fact string) bool {
	told := amounts(drafts)
	return func(fact string) bool {
		return slices.ContainsFunc(amounts(fact), func(a amount) bool { return holds(told, a) })
	}
}

// Percents compares the per cents two texts state: same says both state one
// alike, and another that each states some and none is the other's.
func Percents(a, b string) (same, another bool) {
	only := func(text string) []amount {
		return slices.DeleteFunc(amounts(text), func(x amount) bool { return !x.percent })
	}
	in, of := only(a), only(b)
	same = slices.ContainsFunc(in, func(x amount) bool { return holds(of, x) })
	return same, !same && len(in) > 0 && len(of) > 0
}

// Reached says a draft of s written in round tells the answer research
// found, facts of its file, which neither the headline nor the other
// facts tell too: a sentence of it states an amount the fact alone brought, or two terms of it. One
// term is chance, "leaving" or "token". Of the 88 questions research
// answered on the stories of 19 to 23 December 2026 their drafts told 72
// by this rule, and the drafts of the story beside it 2 of 25. It is a
// count for Searches, see store.Data.OpenDrafted, never a check a draft
// is held to.
func Reached(s store.Story, round int, answer []store.Fact) bool {
	facts, known := []string{}, []string{s.Headline}
	if s.Research != nil {
		for _, f := range s.Research.Facts {
			if slices.ContainsFunc(answer, func(a store.Fact) bool { return a.ID == f.ID }) {
				facts = append(facts, f.Words())
			} else {
				known = append(known, f.Words())
			}
		}
	}
	tells := telling(strings.Join(known, "\n"))
	for _, d := range s.Drafts {
		if d.Round == round && !d.Kept && slices.ContainsFunc(facts, func(f string) bool { return tells(d, f) }) {
			return true
		}
	}
	return false
}

// Brought says of a fact research found on s whether the wording s runs in
// tells what the fact alone brought, by the rule of Reached: something
// neither the headline nor the story's own items state. It says false of
// every fact of a story with no wording.
func Brought(s store.Story, items []store.Item) func(fact string) bool {
	d, ok := s.Chosen()
	if !ok {
		return func(string) bool { return false }
	}
	known := []string{s.Headline}
	for _, it := range items {
		known = append(known, it.Title, it.Text)
	}
	tells := telling(strings.Join(known, "\n"))
	return func(fact string) bool { return tells(d, fact) }
}

// telling says whether d tells what fact brought beside known, the texts
// it is told against, see Reached.
func telling(known string) func(d store.Draft, fact string) bool {
	knownAmounts, knownTerms := amounts(known), termsIn(known)
	return func(d store.Draft, fact string) bool {
		var brought []amount
		for _, a := range amounts(fact) {
			if !holds(knownAmounts, a) {
				brought = append(brought, a)
			}
		}
		terms := termsIn(fact)
		maps.DeleteFunc(terms, func(t string, _ bool) bool { return knownTerms[t] })
		for _, said := range append(sentenceEnd.Split(d.Blurb, -1), d.Headline) {
			has, n := amounts(said), 0
			if slices.ContainsFunc(brought, func(a amount) bool { return holds(has, a) }) {
				return true
			}
			for t := range termsIn(said) {
				if terms[t] {
					n++
				}
			}
			if n >= 2 {
				return true
			}
		}
		return false
	}
}

// termsIn is the terms of text, see Terms, each once, a plural as its
// singular.
func termsIn(text string) map[string]bool {
	out := map[string]bool{}
	for _, t := range Terms(text) {
		out[strings.TrimSuffix(t, "s")] = true
	}
	return out
}

// carries says d tells every amount of need, in its headline or blurb.
func carries(d store.Draft, need []amount) bool {
	has := amounts(d.Headline + " " + d.Blurb)
	for _, a := range need {
		if !holds(has, a) {
			return false
		}
	}
	return true
}

// coreSaid is what an ask again adds once a round has its core: the core
// every draft carries.
func coreSaid(core []string) string {
	var b strings.Builder
	b.WriteString("\n\nThe core, which every draft carries in words of its own, and which you name again as core:")
	for _, c := range core {
		fmt.Fprintf(&b, "\n- %s", c)
	}
	return b.String()
}

// findingsOf is the text of every finding of s, its title and what it
// says, which a data story's core is held to, see coreRule.
func findingsOf(s store.Story, items map[string]store.Item) []string {
	var out []string
	for _, id := range s.Told() {
		if it, ok := items[id]; ok && it.Kind == "finding" {
			out = append(out, it.Title+". "+it.Text)
		}
	}
	return out
}
