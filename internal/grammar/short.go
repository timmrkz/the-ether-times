package grammar

import (
	"slices"
	"strings"
	"unicode"
)

// Short gives a question as the short ones it holds: two questions joined by an
// "and" come apart, where each says by itself what it is about, and one of more
// than most words loses the words that say little, like "specific". Nothing else is
// ever cut, so a question that is long for another reason comes back long, and one
// that is short already as it is.
func Short(question string, most int) []string { return weights().short(question, most) }

func (m *Model) short(question string, most int) []string {
	w := words(question)
	if len(w) == 0 || len(w) > MostWords || w[len(w)-1].text != "?" {
		return []string{question}
	}
	halves, alone := m.halves(w)
	if !alone {
		halves = [][]word{w}
	}
	out := make([]string, 0, len(halves))
	for _, half := range halves {
		out = append(out, write(trim(half, most)))
	}
	if len(out) == 1 && out[0] == write(w) {
		return []string{question}
	}
	return out
}

// leastWords is the fewest words a question has that stands alone, its mark
// counted.
const leastWords = 5

// halves cuts a question where an "and" or an "or" joins another to it, and says
// whether each can be asked alone.
func (m *Model) halves(w []word) (halves [][]word, alone bool) {
	t := m.read(plainWords(w), &taker{})
	for i := 1; i+2 < len(w); i++ {
		if !is(w[i].text, "and", "or") {
			continue
		}
		next := w[i+1].text
		if i == 1 && wh(w[0].text) != "" && wh(next) != "" && opener(w[i+2].text) {
			// "How and why did": how did, why did
			return [][]word{slices.Concat(w[:1], w[i+2:]), begins(w[i+1:])}, true
		}
		asks := wh(next) != "" || opener(next) && slices.Contains([]string{"DET", "NOUN", "PROPN", "PRON", "ADJ", "NUM"}, t.tags[i+2])
		if !asks || i+1 < leastWords-1 || len(w)-i-1 < leastWords-1 || !acts(t.tags[:i]) || !acts(t.tags[i+1:]) {
			continue
		}
		first := w[:i]
		if w[i-1].text == "," {
			first = w[:i-1]
		}
		return [][]word{append(slices.Clone(first), word{text: "?"}), begins(w[i+1:])}, !t.leans(i)
	}
	return [][]word{w}, true
}

// begins is the words with a capital on the first.
func begins(w []word) []word {
	w = slices.Clone(w)
	w[0].text = strings.ToUpper(w[0].text[:1]) + w[0].text[1:]
	return w
}

func acts(tags []string) bool { return slices.Contains(tags, "VERB") || slices.Contains(tags, "AUX") }

// leans says the question after the "and" at i cannot be asked without the one
// before: it points back, "and will it launch", or it names nothing where the one
// before does, and a search for it would find anything.
func (t *tree) leans(i int) bool {
	named := func(from, to int) bool {
		for j := from; j < to; j++ {
			if t.named(j) {
				return true
			}
		}
		return false
	}
	back := slices.ContainsFunc(t.words[i+1:], func(w string) bool {
		return is(w, "it", "its", "they", "them", "their", "this", "that", "these", "those", "he", "she", "him", "his", "her", "there", "one", "ones", "such", "same")
	})
	return back || named(1, i) && !named(i+2, len(t.words))
}

// named says the word at i is a name or a number, or within quotes.
func (t *tree) named(i int) bool {
	w := t.words[i]
	return t.tags[i] == "PROPN" || t.tags[i] == "NUM" || w == `"` || w == "'" ||
		strings.ContainsFunc(w, func(r rune) bool { return unicode.IsUpper(r) || unicode.IsDigit(r) || unicode.IsSymbol(r) })
}

// trim leaves the words that say little out of a question of more than most.
func trim(w []word, most int) []word {
	for count(w) > most {
		i := little(w)
		if i < 0 {
			return w
		}
		w = slices.Concat(w[:i], w[i+1:])
	}
	return w
}

// little is where the first word stands that the question asks the same without,
// or -1: "the exact amount", but not "how exact is it", nor "the exact-match rule".
func little(w []word) int {
	for i := 1; i+1 < len(w); i++ {
		next, before := w[i+1], w[i-1].text
		if !next.spaced || before == "," || opener(next.text) || is(next.text, "to", "of", "and", "or", "than") {
			continue
		}
		if is(w[i].text, "specifically", "exactly", "precisely", "currently", "actually", "primarily") ||
			is(w[i].text, "specific", "exact", "precise") && !is(before, "a", "an", "how", "more", "most", "less", "least", "as", "so", "too", "very", "be", "is", "are", "was", "were") {
			return i
		}
	}
	return -1
}

// count is how many words a question has as they are written, a word with its
// comma being one.
func count(w []word) int {
	n := 0
	for _, x := range w {
		if x.spaced {
			n++
		}
	}
	return n
}

// write puts words together again, with the spaces they had.
func write(w []word) string {
	var b strings.Builder
	for i, x := range w {
		if x.spaced && i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(x.text)
	}
	return b.String()
}
