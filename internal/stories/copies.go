package stories

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"ethertimes/internal/store"
)

// A draft that tells a story in the words of one the story has already
// is a copy, never a new card. Asked for new drafts, the model gave
// back three cards of four word for word, and reworded others
// sentence by sentence, report of 14 December 2026, 14:10.

// copyShare is how much of a blurb may run in the words of another
// before it is a copy, in percent of its runs of three words. Drafts of
// Tim's briefs of 10 to 14 December 2026 told in their own words
// shared under a fifth of them, and half of the pairs that shared over
// 60 % were the same sentences with a word or two changed.
const copyShare = 60

// How alike two drafts read is measured one way, here, for every use:
// alike, the share of the runs of three words of the shorter text that
// the other has too, over words as words splits them. A copy of a draft
// before, copied, and an echo of another of the round, echoed, are two
// bars of it, and sharedRun names the words two texts share by the same
// words. Grouping compares items by the words they have, not by how they
// run, see similarity, since two sources tell one news in words of
// their own.

// Words is s split into its words for comparing, in lower case and
// without marks, the one way the drafts are compared by.
func Words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// alike is how much of the shorter of two texts runs in the words of
// the other, in percent: the runs of three words both have.
func alike(a, b string) int {
	ra, rb := runsOf(a), runsOf(b)
	if len(rb) < len(ra) {
		ra, rb = rb, ra
	}
	if len(ra) == 0 {
		return 0
	}
	both := 0
	for r := range ra {
		if rb[r] {
			both++
		}
	}
	return 100 * both / len(ra)
}

// runsOf is the runs of three words of s, in lower case, without its
// marks.
func runsOf(s string) map[string]bool {
	w := Words(s)
	runs := map[string]bool{}
	for i := 0; i+3 <= len(w); i++ {
		runs[strings.Join(w[i:i+3], " ")] = true
	}
	return runs
}

// likest is how alike d is to the draft of has nearest its words, in
// percent, 0 with none.
func likest(d store.Draft, has []store.Draft) int {
	most := 0
	for _, h := range has {
		most = max(most, alike(d.Blurb, h.Blurb))
	}
	return most
}

// copied says whether d tells its story in the words of a draft of has.
func copied(d store.Draft, has []store.Draft) bool {
	return likest(d, has) >= copyShare
}

// leastAlike is the copies that may stand in the places a round could
// fill with nothing else, at most n: none in the words of a draft the
// round wrote itself, and the least alike to the drafts of before
// first, so a story shows as many cards as Settings asks, as Tim chose
// on 12 December 2026. Copies of one another come after every other,
// and never the same blurb twice.
func leastAlike(copies, round, before []store.Draft, n int) []store.Draft {
	var out []store.Draft
	for _, d := range copies {
		if !copied(d, round) && !slices.ContainsFunc(out, func(o store.Draft) bool { return o.Blurb == d.Blurb }) {
			out = append(out, d)
		}
	}
	slices.SortStableFunc(out, func(a, b store.Draft) int { return likest(a, before) - likest(b, before) })
	var apart, alikeToo []store.Draft
	for _, d := range out {
		if copied(d, apart) {
			alikeToo = append(alikeToo, d)
		} else {
			apart = append(apart, d)
		}
	}
	out = append(apart, alikeToo...)
	return out[:min(len(out), n)]
}

// repeated is what an ask again adds to its question when drafts were
// left out as copies of the story's drafts.
const repeated = "\n\nDrafts that repeated the sentences of earlier ones were left out. Write each new draft in sentences of its own, from what the items and Tim's note say, never an earlier draft reworded."

// A draft of a round that shares its phrases with another draft of the
// same round echoes it, and is no take of its own either: of four drafts
// to choose from, Tim found the same phrases in all four, report of 14
// December 2026. In his briefs of 10 to 14 December, two drafts of one
// round shared 11 % of their runs of three words at the median, and a
// pair at echoShare or more stood in 58 of 125 rounds, each pair
// telling one sentence twice with a clause added.

// echoShare is how much of a blurb may run in the words of another
// draft of its round before it echoes it, in percent of its runs of
// three words, see alike.
const echoShare = 30

// headlineEcho is how much of a headline may run in the words of
// another of its round before it echoes it, in percent of its runs of
// three words: all of them, a headline said again whole or with words
// added, like "Fork date set" and "Fork date set for March". Headlines
// are a few words, so two that share one run and each go on in words of
// their own still tell it their own way.
const headlineEcho = 100

// echoed says whether d echoes a draft of round, its blurb sharing
// echoShare of its words or its headline headlineEcho, and gives the
// longest run of words they share, to name in the ask again. The drafts
// of a data story, told, echo only when they share as much from their
// first number on: before it they all say what the thing is, in the same
// words, as numbersRule asks, and one was left out for "Goliath AMM, a
// market maker that". Those that were each given
// something to tell, tied, echo only when they share as much without their last
// sentences too: there two may tell the same answer or mover, see anglesList.
func echoed(d store.Draft, round []store.Draft, told, tied bool) (bool, string) {
	for _, r := range round {
		mine, theirs := d.Blurb, r.Blurb
		same := alike(mine, theirs)
		if told {
			mine, theirs = introduced(mine), introduced(theirs)
			same = min(same, alike(mine, theirs))
		}
		if tied {
			mine, theirs = lead(mine), lead(theirs)
			same = min(same, alike(mine, theirs))
		}
		switch {
		case same >= echoShare:
			return true, sharedRun(mine, theirs)
		case alike(d.Headline, r.Headline) >= headlineEcho:
			return true, sharedRun(d.Headline, r.Headline)
		}
	}
	return false, ""
}

// lead is blurb without its last sentence, or the whole of one with a
// single one.
func lead(blurb string) string {
	all := Sentences(blurb)
	return strings.Join(all[:max(len(all)-1, min(len(all), 1))], " ")
}

// firstNumber is where a text's first number starts, a word of its own
// like $519 or 7th and never the digit in a name like Aave V3.
var firstNumber = regexp.MustCompile(`(?:^|\s)[$€]?\d`)

// introduced is blurb from its first number on, after the words that say
// what the thing is, or the whole of one with no number.
func introduced(blurb string) string {
	if at := firstNumber.FindStringIndex(blurb); at != nil {
		return blurb[at[0]:]
	}
	return blurb
}

// sharedRun is the longest run of words a and b both have, as a wrote
// them, so a reader would quote it, "" when they share no three. A word
// is compared as words has it.
func sharedRun(a, b string) string {
	key := func(w string) string { return strings.Join(Words(w), " ") }
	wa, wb := strings.Fields(a), strings.Fields(b)
	ka, kb := make([]string, len(wa)), make([]string, len(wb))
	for i, w := range wa {
		ka[i] = key(w)
	}
	for i, w := range wb {
		kb[i] = key(w)
	}
	at, most := 0, 0
	for i := range ka {
		for j := range kb {
			n := 0
			for i+n < len(ka) && j+n < len(kb) && ka[i+n] != "" && ka[i+n] == kb[j+n] {
				n++
			}
			if n > most {
				at, most = i, n
			}
		}
	}
	if most < 3 {
		return ""
	}
	return strings.Join(wa[at:at+most], " ")
}

// echoesSaid is what an ask again adds to its question when drafts were
// left out for echoing others of the round, with the phrases they
// shared, so the model knows what not to write twice.
func echoesSaid(phrases []string) string {
	var b strings.Builder
	b.WriteString("\n\nDrafts that shared phrases with another draft were left out")
	for i, p := range phrases {
		if i == 0 {
			b.WriteString(", like")
		} else {
			b.WriteString(",")
		}
		b.WriteString(" “" + cut(p, 120) + "”")
	}
	b.WriteString(". Each draft is its own take, from its angle: never a phrase of more than three words of another, but for names and a data story's first sentence.")
	return b.String()
}
