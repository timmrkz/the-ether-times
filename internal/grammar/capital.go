package grammar

import (
	"math"
	"strings"
	"unicode"
)

// hint is what the capitals of a text say of one word.
type hint int

// A capital inside a sentence speaks for a name, and none where the text gives them
// speaks against one. Silent is a word that opens a sentence, and every word of a text
// all in small letters or with most words in capitals, as a headline is.
const (
	silent hint = iota
	capital
	uncapped
)

// capitals is what the capitals say of each word. text is only words, so a sentence
// opens behind a full stop, a question mark or a colon.
func capitals(w []word) []hint {
	out := make([]hint, len(w))
	up, all := 0, 0
	for _, x := range w {
		if i := strings.IndexFunc(x.text, unicode.IsLetter); i >= 0 {
			all++
			if unicode.IsUpper([]rune(x.text[i:])[0]) {
				up++
			}
		}
	}
	if up == 0 || up*10 > all*6 {
		return out
	}
	opens := true
	for i, x := range w {
		if !strings.ContainsFunc(x.text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			opens = opens && i > 0 || strings.ContainsAny(x.text, ".!?:")
			continue
		}
		switch {
		case !strings.ContainsFunc(x.text, unicode.IsLetter):
		case strings.ContainsFunc(x.text, unicode.IsUpper):
			if !opens {
				out[i] = capital
			}
		default:
			out[i] = uncapped
		}
		opens = false
	}
	return out
}

// Uncapped is where each word of text begins that is written small though the text gives
// others a capital, which speaks against it being a name known from elsewhere. None in a
// text all in small letters.
func Uncapped(text string) map[int]bool {
	out := map[int]bool{}
	w := words(text)
	for i, says := range capitals(w) {
		if says == uncapped {
			out[w[i].from] = true
		}
	}
	return out
}

// nameChance is how likely the word is part of a name, by how far the parser has it
// over the other kinds for one and by what its capital says, together and with no
// rule that lets one of them win. The numbers are fitted on 358 marked sentences, as
// written and in small letters, where of the words given 0.7 to 0.8 this way 83 of
// 100 are names. The day or month of a date is none.
func nameChance(text string, over float32, says hint) float64 {
	if when(text) {
		return 0
	}
	odds := 0.811 + 0.134*float64(min(over, 3))
	switch says {
	case capital:
		odds += 1.043
	case uncapped:
		odds -= 1.857
	}
	return chance(odds)
}

func chance(odds float64) float64 { return 1 / (1 + math.Exp(-odds)) }

// With is how likely the word is part of a name once something outside the sentence is
// weighed in, by how much that adds to the odds: above 0 for a word that was a name
// before, below 0 for one whose place in the number space speaks against it.
func (w Word) With(odds float64) float64 {
	if w.Name <= 0 || w.Name >= 1 {
		return w.Name
	}
	return chance(math.Log(w.Name/(1-w.Name)) + odds)
}
