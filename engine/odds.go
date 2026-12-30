package engine

import (
	"math"
	"regexp"
	"slices"
	"strings"
)

// ---------------------------------------------------------------------------
// How sure the model is
//
// A verdict of one word says nothing of how close it was, and the word
// the model writes is only the likelier one. The server knows how likely
// each word was, so a question that names its choices gets that: whoever
// asked draws the line where a wrong one costs least, and pays one word a
// verdict in place of a sentence of reasons.
// ---------------------------------------------------------------------------

// oddsRead is how many of the likeliest tokens the server gives at each
// place of the answer, the most its API takes.
const oddsRead = 20

// token is a piece of the answer and those that could have stood there,
// with the natural logarithm of how likely each was.
type token struct {
	Token string `json:"token"`
	Top   []struct {
		Token   string  `json:"token"`
		Logprob float64 `json:"logprob"`
	} `json:"top_logprobs"`
}

// odds is, for each value of the answer written that is one of choices,
// how likely each of them was there, in the order of choices and adding up
// to 1. A choice may take several tokens, and is told from the others by
// its first. Only a whole value is one: a "no" among other words is text.
// None at all when the server left one's odds out.
func odds(written []token, choices []string) [][]float64 {
	var text strings.Builder
	starts := make([]int, len(written))
	for i, w := range written {
		starts[i] = text.Len()
		text.WriteString(w.Token)
	}
	var out [][]float64
	for _, m := range value.FindAllStringSubmatchIndex(text.String(), -1) {
		for m[2] < 0 {
			m = m[2:]
		}
		if !slices.Contains(choices, text.String()[m[2]:m[3]]) {
			continue
		}
		// The last token that starts at or before the word has its start.
		i, found := slices.BinarySearch(starts, m[2])
		for found && i+1 < len(starts) && starts[i+1] == m[2] {
			i++
		}
		if !found {
			i--
		}
		of, sum := make([]float64, len(choices)), 0.0
		for _, t := range written[i].Top {
			if c := begins(bare(t.Token), choices); c >= 0 {
				p := math.Exp(min(t.Logprob, 0))
				of[c] += p
				sum += p
			}
		}
		// The word alone is no odds, and full certainty least of all. NaN
		// too: what the server sends is only numbers it says are logarithms.
		if !(sum > 0) {
			return nil
		}
		for i := range of {
			of[i] /= sum
		}
		out = append(out, of)
	}
	return out
}

// value is a string of one word that is a value of a JSON answer: what
// follows it is not the colon a key has. Or it is a whole number, the value
// of a key, like the judge's score. Or the one word is the whole answer, see
// oneOf.
var value = regexp.MustCompile(`(?:"([a-z]+)"|:\s*([0-9]+))\s*[,}\]]|(?:^|>\s*)([A-Za-z]+)$`)

// oneOf is the grammar of an answer that is one of choices and nothing else. An
// object around the word took 20 tokens, most of them white space, and this
// takes 5. The thought a model opens first and the server closes at once, see
// reasoning_budget_tokens in askAt, stays as it is in an object's answer. A form
// with thinking switched off took 2 tokens and gave 13 of 148 pairs of posts
// another answer, no worse by those read, but not shown to be as good, see
// docs/decisions/2026-12-29-one-memory-that-learns.md.
func oneOf(choices []string) string {
	return `root ::= ("<|channel>thought" "\n"? "<channel|>" | "\n"* "</think>" "\n"*)? ("` + strings.Join(choices, `" | "`) + `")`
}

// bare is a token without the marks of the JSON around it.
func bare(token string) string { return strings.Trim(token, "\"[]{},: \t\n") }

// begins is the place of the one choice that begins with piece, -1 when
// none or several do.
func begins(piece string, choices []string) int {
	at := -1
	for i, c := range choices {
		if piece == "" || !strings.HasPrefix(c, piece) {
			continue
		}
		if at >= 0 {
			return -1
		}
		at = i
	}
	return at
}
