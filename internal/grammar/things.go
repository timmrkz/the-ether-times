package grammar

import (
	"slices"
	"strings"
	"unicode"
)

// Thing is something a sentence speaks of, as a phrase of its own words without
// "the" and "a" and without how many. It is what a link between two facts can hang on.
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
	// Aside says that the act only tells which thing is meant, in a clause that hangs on
	// it: "who lost funds" of "Kraken paid users who lost funds".
	Aside bool
	// Asked is how a question asks for the act itself, the "what" of "What happened to
	// Aave?" and "What did Aave do?", whose Word is then empty.
	Asked string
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
// text. Name is how likely it is part of a name, from 0 to 1, by the sentence and its
// capitals alone: a word like Ink or Base is as often none, so whoever knows more of
// it, the names met before for one, weighs that in by With.
type Word struct {
	Text     string
	From, To int
	Name     float64
	// Compares says that the word holds a thing against others, "most", "newer".
	Compares bool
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
	named, says := k.named, capitals(plainWords(w))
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
		x := Thing{Part: p.part, Unsure: unsure[i], When: when(t.words[i])}
		span := t.span(i)
		if at, ok := t.timeWith(i); ok {
			x.When, span = true, at.words()
		}
		for len(span) > 1 && t.labels[span[0]] == "nummod" {
			span = span[1:] // of "10,000 ETH" the ETH, the same with every number
		}
		if x.When {
			if p.on > i && p.on <= span[len(span)-1] {
				// "on Dec. 15": both hang on what was done that day.
				x.Part, p.on = t.place(p.on)
			}
		}
		for _, j := range span {
			if j == i {
				x.Head = len(x.Words)
			}
			x.Words = append(x.Words, Word{Text: w[j].text, From: w[j].from, To: w[j].to, Name: nameChance(w[j].text, named[j], says[j])})
		}
		if p.on >= 0 {
			x.Act = t.told(p.on)
		}
		out = append(out, x)
	}
	return out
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
	at := i // where the small words around it hang, for "the funds are safe" at "safe"
	if t.labels[i] == "cop" {
		at = t.heads[i]
	}
	a := Act{Word: t.act(i), Time: t.time(verb, at), Not: t.denied(at)}
	h := t.heads[at]
	switch {
	case h < 0:
	case t.holds(h, at):
		// "Blocked the chain from resuming": it didn't, when it was blocked. It names no act
		// above it, as the blocking is the news and not who tells it.
		up := t.told(h)
		a.Time = up.Time
		if t.labels[at] == "xcomp" {
			a.Under = t.act(h)
		}
		// Not so where the blocking isn't: "refused to bar it from selling", "asked the court
		// to bar it", "no law that bars it".
		none := strings.HasPrefix(t.labels[h], "acl") && (t.denied(t.heads[h]) || is(t.words[t.heads[h]], "none", "nothing", "nobody"))
		if up.Not || none || up.Time == Coming && is(t.labels[h], "xcomp", "ccomp") {
			a.Time = Maybe
		}
		a.Not = a.Time != Maybe // "must stop selling" says it sells, so far
		return a
	case a.Not && t.marked(at, "without", "against"):
		// The parser hangs it on the noun before as readily, "pays the fee without selling".
		for range t.words {
			if t.tags[h] == "VERB" || t.heads[h] < 0 {
				break
			}
			h = t.heads[h]
		}
		if t.told(h).Not {
			a.Not, a.Time = false, Maybe // "cannot pay without selling" leaves the selling open
		}
		if t.marked(at, "without") {
			return a
		}
		h = t.heads[at]
	}
	if h < 0 || !is(t.labels[at], "ccomp", "xcomp") && (t.labels[at] != "acl" || t.kid(at, "mark") < 0) {
		return a
	}
	a.Under = t.act(h)
	// What the act above makes of this one: it denies it, or leaves it open. An act with no
	// doer of its own, "selling" in "began selling", goes by the verbs of going.
	under := telling
	if t.labels[at] == "xcomp" {
		under = going
	}
	switch over := stem(t.words[h]); {
	case t.tags[h] != "VERB" && t.denied(h):
		a.Not = true // "no sign that funds were lost"
	case slices.Contains(denying, over):
		if t.denied(h) {
			a.Time = Maybe // "did not deny that it lost the funds"
		} else {
			a.Not = !a.Not
		}
		if a.Time == Coming && t.labels[at] == "xcomp" {
			a.Time = t.time(h, h) // "failed to pay" is not paid, by then
		}
	case t.denied(h), !t.has(at, "to") && (t.tags[h] != "VERB" || !verbs().among(t.words[h:], under)):
		a.Time = Maybe // "did not say that it lost the funds", "ruled out that it approved", "considers buying"
	}
	return a
}

// denying are the verbs that say what hangs under them is not so, or was not done, by
// their stems. A verb missing here turns nothing into a claim: what hangs under a verb
// that doesn't tell it as so, by the dictionary, is Maybe.
var denying = []string{"den", "refut", "disput", "reject", "rebut", "fail", "refus", "declin"}

// time is when the act of the verb is, whose small words hang at the word at.
func (t *tree) time(verb, at int) Time {
	// The first small word before the verb says when: "will have been sold" is to come,
	// "is planned" is so now, and "are to be sold" is to come again.
	helped := false
	for _, c := range t.kids[at] {
		switch w := t.words[c]; {
		case t.labels[c] == "mark" && is(w, "whether", "if"):
			return Maybe
		case t.labels[c] == "mark" && is(w, "to"):
			return Coming // "plans to launch"
		case !is(t.labels[c], "aux", "aux:pass", "cop"):
		case is(w, "will", "shall", "'ll", "wo"):
			return Coming
		case is(w, "would", "could", "may", "might", "can", "should", "must", "ca"):
			return Maybe
		case is(w, "has", "have", "had", "'ve", "did", "was", "were"):
			return Done
		default:
			helped = true
		}
	}
	if t.past[verb] && !helped {
		return Done
	}
	return Now
}

// marked says that the act at i is led in by one of these words, "without selling" or
// "without being asked". The parser hangs "without staking" on another verb at times, so an
// act of another form has none.
func (t *tree) marked(i int, by ...string) bool {
	return (strings.HasSuffix(t.words[i], "ing") || t.has(i, "being")) &&
		slices.ContainsFunc(t.kids[i], func(c int) bool { return t.labels[c] == "mark" && is(t.words[c], by...) })
}

// holds says that the verb at h keeps the act at i from being done, "barred it from
// selling" or "stopped selling". "Kept selling" goes on.
func (t *tree) holds(h, i int) bool {
	from := t.marked(i, "from")
	bare := t.labels[i] == "xcomp" && strings.HasSuffix(t.words[i], "ing") && t.kid(i, "mark") < 0 && t.kid(h, "aux:pass") < 0
	if t.tags[h] != "VERB" || !from && !bare || !verbs().among(t.words[h:], holding) {
		return false
	}
	return from || !verbs().among(t.words[h:], going)
}

// denied says that the sentence denies the act at i, by a word at it, "did not pass" or
// "without paying", or at who does it or what it is done to: "no funds were lost", "nobody passed".
func (t *tree) denied(i int) bool {
	// "Did not pause the pool, freeze loans or sell" denies all three. With "and" it may
	// be the first alone.
	if h := t.heads[i]; h >= 0 && t.labels[i] == "conj" && t.kid(i, "nsubj", "nsubj:pass", "aux", "aux:pass") < 0 && t.denied(h) &&
		slices.ContainsFunc(slices.Concat(t.kids[h], t.kids[i]), func(c int) bool { return c >= i && t.labels[c] == "conj" && t.has(c, "or", "nor") }) {
		return true
	}
	if t.marked(i, "without", "against") {
		return true
	}
	for _, c := range t.kids[i] {
		switch {
		case is(t.words[c], "not", "n't", "never"):
			return true
		case !is(t.labels[c], "nsubj", "nsubj:pass", "csubj", "obj", "iobj", "advmod", "det"):
		case is(t.words[c], "no", "nobody", "none", "nothing", "neither", "nowhere"),
			slices.ContainsFunc(t.kids[c], func(k int) bool { return is(t.words[k], "no", "neither") && t.labels[k] != "conj" }):
			return true
		}
	}
	return false
}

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
	if x, ok := t.timeWith(i); ok {
		return i == x.head
	}
	switch t.tags[i] {
	case "NOUN", "PROPN", "X":
	case "NUM":
		// A year stands by itself, the one behind a month is part of its date, and one
		// before a thing is how many: "in 2026", not "2048 validators".
		return i > 0 && when(t.words[i]) && t.tags[i-1] == "ADP" && t.labels[i] != "nummod"
	default:
		return false
	}
	if !strings.ContainsFunc(t.words[i], unicode.IsLetter) {
		return false
	}
	return t.heads[i] < 0 || !t.joined(i) && !is(t.labels[i], "compound", "flat", "fixed", "goeswith", "amod", "nummod") || !slices.Contains(t.span(t.heads[i]), i)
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
		if t.heads[h] >= 0 && is(t.tags[h], "NUM", "SYM") {
			// "bought 10,000 ETH", "froze $12 million in USDC": what is counted hangs
			// where its amount does.
			amount, on := t.place(h)
			if by == "" {
				by = amount
			}
			return by, on
		}
		if by == "by" && t.labels[i] == "obl" && t.participle(h) && !t.day(i) {
			return Doer, h
		}
		return by, h
	}
	return "", none
}

// joined says that the word at i and the one it hangs on are one, "quantum-resistant".
// Behind an act that is told stands who did it, "calls that were AI-generated".
func (t *tree) joined(i int) bool {
	h := t.heads[i]
	return h == i+2 && t.words[i+1] == "-" && !t.deed(h)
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
			default:
				if t.joined(c) {
					take(c)
				}
			}
		}
	}
	take(i)
	// What stands in brackets is said beside a thing and no word of it.
	for j := i - 1; j >= from; j-- {
		if is(t.words[j], "(", ")") {
			from = j + 1
		}
	}
	for j := i + 1; j <= to; j++ {
		if is(t.words[j], "(", ")") {
			to = j - 1
		}
	}
	out := make([]int, 0, to-from+1)
	for j := from; j <= to; j++ {
		out = append(out, j)
	}
	return out
}
