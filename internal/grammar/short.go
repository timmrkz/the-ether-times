package grammar

import (
	"slices"
	"strings"
	"unicode"
)

// Short gives a question as the short ones it holds: two questions joined by an
// "and" come apart, of two things asked for at once the first stays, and one of
// more than most words loses what it can do without. No name, number or part of the
// question is ever left out, so one that cannot be made shorter without losing
// one comes back longer than most. A question that is short already comes back as
// it is.
func Short(question string, most int) []string { return weights().short(question, most) }

func (m *Model) short(question string, most int) []string {
	w := words(question)
	if len(w) == 0 || len(w) > MostWords || w[len(w)-1].text != "?" {
		return []string{question}
	}
	var out []string
	for i, half := range m.halves(w) {
		if i > 0 && slices.ContainsFunc(half, func(x word) bool { return points(x.text) }) {
			continue // "and will it launch" says nothing alone
		}
		out = append(out, write(m.trim(half, most)))
	}
	if len(out) == 1 && out[0] == write(w) {
		return []string{question}
	}
	return out
}

func points(w string) bool {
	return is(w, "it", "its", "they", "them", "their", "this", "that", "these", "those", "he", "she", "his", "her")
}

func (m *Model) tree(w []word) *tree { return m.read(plainWords(w), &taker{}) }

// surely says the parser is in no doubt about any part of the question. Only then
// is something it hung there cut off.
func (m *Model) surely(w []word) bool {
	k := &taker{}
	p := plainWords(w)
	return len(m.sure(p, k, m.read(p, k).apart()).Unsure) == 0
}

// leastWords is the fewest words a question has that stands alone, its mark
// counted.
const leastWords = 5

// halves cuts a question where an "and" or an "or" joins another to it.
func (m *Model) halves(w []word) [][]word {
	t := m.tree(w)
	for i := 1; i+2 < len(w); i++ {
		if !is(w[i].text, "and", "or") {
			continue
		}
		next := w[i+1].text
		if wh(next) != "" && i == 1 && wh(w[0].text) != "" {
			// "How and when did": how did
			return [][]word{slices.Concat(w[:1], w[i+2:])}
		}
		asks := wh(next) != "" || opener(next) && slices.Contains([]string{"DET", "NOUN", "PROPN", "PRON", "ADJ", "NUM"}, t.tags[i+2])
		if !asks || i+1 < leastWords-1 || len(w)-i-1 < leastWords-1 || !acts(t.tags[:i]) || !acts(t.tags[i+1:]) {
			continue
		}
		first := w[:i]
		if w[i-1].text == "," {
			first = w[:i-1]
		}
		second := slices.Clone(w[i+1:])
		second[0].text = strings.ToUpper(next[:1]) + next[1:]
		return [][]word{append(slices.Clone(first), word{text: "?"}), second}
	}
	return [][]word{w}
}

func acts(tags []string) bool { return slices.Contains(tags, "VERB") || slices.Contains(tags, "AUX") }

// trim leaves out of a question the second of two things asked for and, while it
// has more than most words, what says little and then what hangs on it.
func (m *Model) trim(w []word, most int) []word {
	for {
		t := m.tree(w)
		from, to := t.joined()
		if from < 0 && count(w) > most {
			if i := slices.IndexFunc(w, func(x word) bool { return says(x.text) }); i > 0 && w[i-1].text != "," {
				from, to = i, i+1
			} else {
				from, to = t.spare()
			}
		}
		if from < 0 || len(w)-(to-from) < leastWords || !says(w[from].text) && !m.surely(w) {
			return w
		}
		w = slices.Concat(w[:from], w[to:])
	}
}

// says is a word that says little in a question.
func says(w string) bool {
	return is(w, "specific", "specifically", "exact", "exactly", "precise", "precisely", "currently", "actually", "primarily")
}

func count(w []word) int {
	n := 0
	for _, x := range w {
		if x.spaced {
			n++
		}
	}
	return n
}

// joined is the words of the second thing asked for, with its "and": "What are the
// cap and supply of X" asks for the cap. A list of names is one thing, and so is
// what stands between two.
func (t *tree) joined() (from, to int) {
	r := t.apart()
	asked := r.heads[0]
	if asked < 0 && is(r.Kind, "how", "how much", "why") {
		asked = r.heads[4]
	}
	if asked < 0 || t.named(asked) || is(t.preposition(asked), "between") {
		return none, none
	}
	for _, c := range t.kids[asked] {
		and := t.kid(c, "cc")
		// "war or assassination events" may be events of both, and of "value
		// secured" half would stay
		if t.labels[c] != "conj" || c+1 >= len(t.words) || !t.dressed(asked) && t.dressed(c) || is(t.tags[c+1], "VERB", "ADJ", "NOUN") || t.words[c+1] == "-" || c < asked || and < asked || and > c || !is(t.words[and], "and", "or") || t.tags[c] != "NOUN" {
			continue
		}
		from, to = and, c+1
		if and-1 != asked && is(t.words[c+1], "of") {
			// "the price of X or the supply of Y": each has its own
			for to < len(t.words)-1 && t.under(to, c) {
				to++
			}
		}
		if t.words[from-1] == "," {
			from--
		}
		for i := from; i < to; i++ {
			if t.named(i) {
				return none, none
			}
		}
		return from, to
	}
	return none, none
}

// dressed says something stands before the thing at i that says which.
func (t *tree) dressed(i int) bool {
	return slices.ContainsFunc(t.kids[i], func(c int) bool { return is(t.labels[c], "compound", "amod") && !says(t.words[c]) })
}

// named says the word at i is a name or a number, or within quotes.
func (t *tree) named(i int) bool {
	w := t.words[i]
	return t.tags[i] == "PROPN" || t.tags[i] == "NUM" || w == `"` || w == "'" ||
		i > 0 && strings.ContainsFunc(w, func(r rune) bool { return unicode.IsUpper(r) || unicode.IsDigit(r) || unicode.IsSymbol(r) })
}

// sides open what a question adds from the side: what the thing is held against,
// in which light it is meant, or where it was read. The question asks the same
// without it. A "to" or an "in" opens what it is about too often to be one.
var sides = []string{"compared", "relative", "versus", "regarding", "concerning", "despite", "given", "considering", "mentioned", "described", "discussed", "including", "whereas", "while", "beyond"}

// spare is the longest run of words the question adds from the side, with no part
// of the question and no name in it.
func (t *tree) spare() (from, to int) {
	heads := t.apart().heads
	from, to = none, none
	for i := range t.words {
		a, b, n := i, i, 0
		for j := range t.words {
			if t.under(j, i) {
				a, b, n = min(a, j), max(b, j), n+1
			}
		}
		side := is(t.words[a], sides...) || is(t.words[a], "in") && is(t.words[a+1], "terms") || is(t.words[a], "such") && is(t.words[a+1], "as")
		if !side || n < 3 || n != b-a+1 || b+1 >= len(t.words) || is(t.words[b+1], "of", "-") || b-a < to-from {
			continue
		}
		free := !slices.ContainsFunc(heads[:], func(h int) bool { return h >= a && h <= b })
		for j := a; j <= b; j++ {
			free = free && !t.named(j)
		}
		if free {
			from, to = a, b+1
		}
	}
	return from, to
}

// under says the word at i hangs on the one at top, over however many others.
func (t *tree) under(i, top int) bool {
	for n := 0; i >= 0 && n <= len(t.words); n++ {
		if i == top {
			return true
		}
		i = t.heads[i]
	}
	return false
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
