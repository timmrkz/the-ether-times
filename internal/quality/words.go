package quality

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// edited is what the user made of drafts, sent being the words that went
// out. A card they polished and left as it was is held by what it read
// before, store.Draft's From: the words of a polish are the model's.
func edited(sent store.Draft, drafts []store.Draft) *Edit {
	if sent.From != (store.Words{}) {
		sent.Headline, sent.Blurb = sent.From.Headline, sent.From.Blurb
	}
	words, headline := wordsOf(sent.Blurb), wordsOf(sent.Headline)
	out := &Edit{Words: len(words)}
	closest := -1
	for _, d := range drafts {
		draft := wordsOf(d.Blurb)
		out.Headline = out.Headline || slices.Equal(wordsOf(d.Headline), headline)
		out.Blurb = out.Blurb || slices.Equal(draft, words)
		same := inOrder(words, draft)
		// The closest is the one with the fewest words put in and taken
		// out on the way to the blurb.
		if off := len(words) + len(draft) - 2*same; closest < 0 || off < closest {
			closest, out.Changed = off, len(words)-same
		}
	}
	return out
}

// word is what counts as a word: letters, digits and what stands in a
// number or a sign, $ETH, 3.4 %, EIP-8141.
var word = regexp.MustCompile(`[\pL\pN_$%.,'’-]+`)

// wordsOf is the words of text as they are compared, in small letters and
// without the marks at their ends.
func wordsOf(text string) []string {
	var out []string
	for _, w := range word.FindAllString(strings.ToLower(text), -1) {
		if w = strings.Trim(w, ".,'’-"); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// inOrder is how many words of a are in b too, in the same order: the
// length of their longest common subsequence.
func inOrder(a, b []string) int {
	row := make([]int, len(b)+1)
	for _, x := range a {
		corner := 0
		for j, y := range b {
			above := row[j+1]
			if x == y {
				row[j+1] = corner + 1
			} else {
				row[j+1] = max(above, row[j])
			}
			corner = above
		}
	}
	return row[len(b)]
}

// lines is how many lines text has, 0 for "".
func lines(text string) int {
	if text == "" {
		return 0
	}
	return strings.Count(text, "\n") + 1
}

// red is how many sentences of d have something red on them, a number no
// source states or the sentence whole, see store.Draft's Unstated.
func red(d store.Draft) int {
	marks := strings.Split(d.Unstated, "\n")
	n := 0
	for _, s := range append(stories.Sentences(d.Blurb), d.Headline) {
		if slices.ContainsFunc(marks, func(m string) bool { return m != "" && standsIn(s, m) }) {
			n++
		}
	}
	return n
}

// standsIn says mark, a number or a sentence, stands in text alone, as the
// card marks it: 4 % is not in 14 % or 2.4 %. The rule is unstatedAt's in
// frontend/src/lib/unstated.ts.
func standsIn(text, mark string) bool {
	for at := 0; ; {
		i := strings.Index(text[at:], mark)
		if i < 0 {
			return false
		}
		start, end := at+i, at+i+len(mark)
		if !goesOn([]rune(text[:start]), true) && !goesOn([]rune(text[end:]), false) {
			return true
		}
		at = end
	}
}

// goesOn says text, what stands before a mark or after it, has the mark go
// on: a letter or a digit beside it, or a point or a comma with a digit
// behind.
func goesOn(text []rune, before bool) bool {
	if before {
		slices.Reverse(text)
	}
	if len(text) == 0 {
		return false
	}
	if unicode.IsLetter(text[0]) || unicode.IsNumber(text[0]) {
		return true
	}
	return (text[0] == '.' || text[0] == ',') && len(text) > 1 && '0' <= text[1] && text[1] <= '9'
}
