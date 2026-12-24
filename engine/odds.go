package engine

import (
	"math"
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

// odds is, for each place of the answer written where one of choices
// stands, how likely each of them was there, in the order of choices and
// adding up to 1. A choice may take several tokens, and is told from the
// others by its first.
func odds(written []token, choices []string) [][]float64 {
	var out [][]float64
	rest := ""
	for _, w := range written {
		piece := bare(w.Token)
		if piece == "" {
			continue
		}
		if rest != "" {
			// The rest of the choice before it is not another choice.
			after, ok := strings.CutPrefix(rest, piece)
			if ok {
				rest = after
				continue
			}
			rest = ""
		}
		at := begins(piece, choices)
		if at < 0 {
			continue
		}
		rest = choices[at][len(piece):]
		of, sum := make([]float64, len(choices)), 0.0
		for _, t := range w.Top {
			if i := begins(bare(t.Token), choices); i >= 0 {
				p := math.Exp(min(t.Logprob, 0))
				of[i] += p
				sum += p
			}
		}
		// NaN too: what the server sends is only numbers it says are
		// logarithms.
		if !(sum > 0) {
			of, sum = make([]float64, len(choices)), 1
			of[at] = 1
		}
		for i := range of {
			of[i] /= sum
		}
		out = append(out, of)
	}
	return out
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
