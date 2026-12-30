package grammar

import (
	"math"
	"slices"
	"strings"
	"unicode"
)

// Thing is something a sentence speaks of, as a phrase of its own words without
// "the" and "a". It is what a link between two facts can hang on.
type Thing struct {
	// Words are the words of the phrase, "Ethereum node operators", and Head the
	// one the others belong to.
	Words []Word
	Head  int
	// Part is what it is in the sentence: Doer, Object, or the small word it
	// hangs by, "on" in "a vote on the fee". Empty where it has none.
	Part string
	// Act is what it hangs on, what is done or the thing it belongs to, and
	// without a word for what the whole sentence is about.
	Act Act
	// When says that it is a time, "Dec. 15, 2026", and nothing done or doing.
	When bool
	// Unsure says that the parser nearly read its part otherwise.
	Unsure bool
}

// Act is what a sentence says is done, "passed", or how something is, "open" in "the
// vote is open", so a vote that is open and one that has passed are two. Not says
// that the sentence denies it, and Time when it is, as far as its verb says.
type Act struct {
	Word string
	Not  bool
	Time Time
	// Under is the act this one is what is said, wanted or planned of: "qualify"
	// stands under "confirmed" in "the office confirmed that the notes qualify".
	Under string
}

// Time is when an act is by the form of its verb. A headline that says "Congress
// passes" tells it as now.
type Time string

// The times of an act: done, now, still to come, and what only may or could be.
// Empty is a thing's, which has none.
const (
	Done   Time = "done"
	Now    Time = "now"
	Coming Time = "coming"
	Maybe  Time = "maybe"
)

// Word is one word of a thing and where it stands, From and To the bytes of the
// text. Name is how likely it is part of a name, from 0 to 1, by the sentence
// alone: a word like Ink or Base is as often none, so whoever knows more of it, the
// names met before for one, weighs that beside it.
type Word struct {
	Text     string
	From, To int
	Name     float64
}

// Doer and Object are the parts of a thing that does what the sentence tells and of
// one it is done to, whichever stands first.
const (
	Doer   = "doer"
	Object = "object"
)

// From and To are where the thing stands in the text.
func (t Thing) From() int { return t.Words[0].From }

// To is the byte behind it.
func (t Thing) To() int { return t.Words[len(t.Words)-1].To }

// Things are the things a sentence names, in their order: who, what and to whom.
// Words like "it" and "they" are none, and neither is a number, but for a year. It needs no
// capital letters. A text of more than MostWords words is read in pieces.
func Things(sentence string) []Thing { return weights().Things(sentence) }

// Things are the things of a sentence by the weights of m.
func (m *Model) Things(sentence string) []Thing {
	var out []Thing
	for w := range slices.Chunk(words(sentence), MostWords) {
		out = append(out, m.things(w)...)
	}
	return out
}

func (m *Model) things(w []word) []Thing {
	k, plain := &taker{}, plainWords(w)
	t := m.read(plain, k)
	named := k.named
	parts := t.places()
	unsure := make([]bool, len(w))
	for _, c := range k.close(near, turns) {
		for i, p := range m.read(plain, &taker{turned: c}).places() {
			unsure[i] = unsure[i] || p != parts[i]
		}
	}
	var out []Thing
	for i, p := range parts {
		if !p.is {
			continue
		}
		x := Thing{Part: p.part, Unsure: unsure[i]}
		span := t.span(i)
		if when(t.words[i]) {
			span = t.date(span)
			if p.on > i && p.on <= span[len(span)-1] {
				// "on Dec. 15": both hang on what was done that day.
				x.Part, p.on = t.place(p.on)
			}
		}
		for _, j := range span {
			if j == i {
				x.Head = len(x.Words)
			}
			x.When = x.When || when(w[j].text)
			x.Words = append(x.Words, Word{Text: w[j].text, From: w[j].from, To: w[j].to, Name: nameChance(named[j])})
		}
		if p.on >= 0 {
			x.Act = t.told(p.on)
		}
		out = append(out, x)
	}
	return out
}

// date is the words of a time with the numbers behind it, "Dec. 15, 2026".
func (t *tree) date(span []int) []int {
	for i := span[len(span)-1] + 1; i < len(t.words); i++ {
		mark := is(t.words[i], ".", ",") && i+1 < len(t.words) && t.tags[i+1] == "NUM"
		if t.tags[i] != "NUM" && !mark {
			break
		}
		span = append(span, i)
	}
	return span
}

// told is the act or the thing at i, with its time and whether it is denied.
func (t *tree) told(i int) Act {
	verb := i
	if c := t.kid(i, "cop"); c >= 0 {
		verb = c
	}
	if t.tags[verb] != "VERB" && t.tags[verb] != "AUX" {
		return Act{Word: t.words[i]}
	}
	a := Act{Word: t.act(i), Time: Now}
	switch {
	case is(t.words[verb], "was", "were", "had", "did", "been") || t.tags[verb] == "VERB" && (participle(t.words[verb]) || past(t.words[verb])):
		a.Time = Done
	case is(t.words[verb], "am", "is", "are", "be"):
	case t.tags[verb] == "VERB" && t.kid(i, "mark") >= 0 && is(t.words[t.kid(i, "mark")], "to"):
		a.Time = Coming // "plans to launch"
	}
	being := false
	for _, c := range t.kids[i] {
		switch w := t.words[c]; {
		case is(w, "not", "n't", "never", "no"):
			a.Not = true
		case t.labels[c] != "aux" && t.labels[c] != "aux:pass" && t.labels[c] != "cop":
		case is(w, "will", "shall", "'ll", "wo"):
			a.Time = Coming
		case is(w, "would", "could", "may", "might", "can", "should", "must", "ca"):
			a.Time = Maybe
		case is(w, "is", "are", "am", "'s", "'re") && a.Time == Done:
			being = true // "is planned": that is so now
		case is(w, "has", "have", "had", "did", "was", "were") && a.Time == Now:
			a.Time = Done
		}
	}
	if being && a.Time == Done {
		a.Time = Now
	}
	if h := t.heads[i]; h >= 0 && is(t.labels[i], "ccomp", "xcomp") {
		a.Under = t.act(h)
	}
	return a
}

// past says a verb has its past in a form of its own, without -ed.
func past(w string) bool {
	return is(w, "said", "told", "took", "gave", "went", "came", "saw", "rose", "fell", "grew", "began", "became", "got", "found", "left", "wrote", "spoke", "chose", "drew", "ran", "brought", "thought", "broke", "stole", "froze", "drove", "swore", "stood", "withdrew", "sank", "hit")
}

// nameChance is how often a word so far over the other kinds is a name, counted on
// 50,296 words of the web the parser never learned from, half of them in small
// letters: where names and the next kind are level it is one in 57 to 67 of 100.
func nameChance(over float32) float64 { return 1 / (1 + math.Exp(-(0.17*float64(over) + 0.4))) }

// place is what the word at one place is in its sentence: whether a thing hangs
// on it, as what, and on which word.
type place struct {
	is   bool
	part string
	on   int
}

// places reads what each word is off the tree.
func (t *tree) places() []place {
	out := make([]place, len(t.words))
	for i := range t.words {
		out[i] = place{on: none}
		if t.head(i) {
			out[i].is = true
			out[i].part, out[i].on = t.place(i)
		}
	}
	return out
}

// head says that a thing hangs on the word at i, and that it is not only a word
// before another, the "node" of "node operators".
func (t *tree) head(i int) bool {
	switch t.tags[i] {
	case "NOUN", "PROPN", "X":
	case "NUM":
		// A year stands by itself, the one behind a month is part of its date.
		return when(t.words[i]) && (i == 0 || t.tags[i-1] == "ADP")
	default:
		return false
	}
	if !strings.ContainsFunc(t.words[i], unicode.IsLetter) {
		return false
	}
	return t.heads[i] < 0 || !is(t.labels[i], "compound", "flat", "fixed", "goeswith", "amod", "nummod") || !slices.Contains(t.span(t.heads[i]), i)
}

// place is what the thing at i is and the word it hangs on.
func (t *tree) place(i int) (part string, on int) {
	for range t.words {
		h := t.heads[i]
		if h < 0 {
			if c := t.kid(i, "cop"); c >= 0 {
				return Object, c // "Base is a rollup": the rollup
			}
			return "", none
		}
		switch t.labels[i] {
		case "nsubj", "csubj":
			if c := t.kid(h, "cop"); c >= 0 && t.head(h) {
				return Doer, c
			}
			return Doer, h // of "the vote is open" the open
		case "nsubj:pass", "obj", "iobj":
			return Object, h
		case "obl:agent":
			return Doer, h
		case "nmod:poss":
			return "of", h
		case "conj", "appos":
			i = h // what the first of a list is, the others are
			continue
		}
		by := t.preposition(i)
		if by == "by" && t.labels[i] == "obl" && participle(t.words[h]) && !t.day(i) {
			return Doer, h
		}
		return by, h
	}
	return "", none
}

// span is the words of the thing at i, one after the other: what stands before it
// and belongs to it, and the end of a name.
func (t *tree) span(i int) []int {
	from, to := i, i
	var take func(int)
	take = func(j int) {
		from, to = min(from, j), max(to, j)
		for _, c := range t.kids[j] {
			switch t.labels[c] {
			case "compound", "flat", "fixed", "goeswith", "nummod", "amod":
				if t.labels[c] == "amod" && c > j || wh(t.words[c]) != "" {
					continue
				}
				take(c)
			}
		}
	}
	take(i)
	out := make([]int, 0, to-from+1)
	for j := from; j <= to; j++ {
		out = append(out, j)
	}
	return out
}
