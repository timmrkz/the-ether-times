package stories

import (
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

// alike is how much of the shorter of two blurbs runs in the words of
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
	w := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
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
