// Package core is the memory: every word is a node, and what happened is a bubble of its own that ties words to
// their places in it, who did it, what it was done to, how much. Who did what lives on those ties, each with how sure
// it is, and grows surer with every telling.
//
// A tie between two words alone mixes up what one did and what another did, which is why the webs before this one told
// nonsense. So a tie here always belongs to what happened.
//
// Text is poured in once, by [Web.Pour], and read by a [Reader], which learned to say who does what from a teacher, the
// grammar, and then by itself. Telling uses the web alone: no sentence is kept in it, and the grammar is not asked.
package core

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// A Word, a Thing and a Place are what Nodes names, and a Hap is one of the Haps of a Web.
type (
	Word  uint32
	Thing uint32
	Place uint32
	Hap   uint32
)

// Who and What are the places of whoever does it and of what it is done to, and Beside is that of what stands at the act
// with no small word, "up 5 %". Every other place is named by the small word that leads to it: "to", "after", "in".
const (
	Who Place = iota
	What
	Beside
)

// itself is the act, where its place among the others is counted.
const itself = Place(1 << 31)

// more is every place but who did it, where only is counted whether anything stood there.
const more = itself + 1

// Nodes is every word, thing and place once. Webs that are held against each other share them.
type Nodes struct {
	// Words are spelled as they are most often written inside a sentence, and Heard is how often each was.
	Words []string
	Heard []float32
	// Things are the words of each thing in their order: "open interest", or one word alone.
	Things [][]Word
	Places []string

	// lights is what of each thing light goes by, see Lights.
	lights [][]Word

	spelled []map[string]int
	// asAct says a word was told as what happened: where no sentence wrote it, it is no name.
	asAct map[Word]bool
	// close is how often each word was written onto the one before it, "%", and onto the one behind it, "$", and how often
	// that was seen.
	close [][3]float32
	// joined is how much oftener two words were written onto one another than with a space between, where either is ever
	// written onto another, and ends how often a word was the last of a sentence.
	joined map[[2]Word]int32
	ends   map[Word]float32
	word   map[string]Word
	thing  map[string]Thing
	place  map[string]Place
}

// Web is the memory.
type Web struct {
	*Nodes
	Haps []Happening
	Ties []Tie
	// Usual is how often what each act does to a place was told with it, of 1. A place that is usual and empty is a question.
	Usual map[Word]map[Place]float32

	reader *Reader
	// acts is how often each act was told, had how often with each place, and order how often one place was told before
	// another, by act.
	acts  map[Word]float32
	had   map[Word]map[Place]float32
	order map[Word]map[[2]Place]float32
	// alone is how often a way of telling an act, and a word that did it, was what its line was about, and how often it was
	// told at all.
	alone map[[2]Word][2]float32
	// by finds what happened by a word of it that says something.
	by map[Word][]Hap
	// leads is the ties that lead on from each.
	leads map[Hap][]int
}

// Happening is one thing that happened, and everything the memory knows to be a part of it.
type Happening struct {
	// Act is what was done, by each of the words it was told with, and At who and what was in which place. Each number is
	// how sure that is, from 0 to 1.
	Act map[Word]float32
	At  map[Place]map[Thing]float32
	// No is how sure it is that it did not happen, or not yet.
	No float32
	// N is how many tellings agree on it, and Alone how many of them were lines about it.
	N, Alone float32

	// with is the small words the act was told with, "has been", and led those before a thing, "the".
	with map[Word][]Word
	led  map[Thing][]Word
	// behind is the small word the act was told behind, or bare.
	behind Word
	// done says the act is told as done to somebody.
	done bool
}

// Tie is one happening following, causing or standing beside another, by the small word between them.
type Tie struct {
	From, To Hap
	By       Word
	Sure     float32
}

// Text is what is poured in, its lines in their order.
type Text []string

// short says a line is written as headlines are: no mark ends it, and small words are left out.
func short(line string) bool {
	line = strings.TrimSpace(line)
	return line != "" && !strings.Contains(".!?:\"”)", line[len(line)-1:])
}

// New is an empty web that reads what is poured into it with r.
func New(r *Reader) *Web {
	n := &Nodes{asAct: map[Word]bool{}, joined: map[[2]Word]int32{}, ends: map[Word]float32{}, word: map[string]Word{}, thing: map[string]Thing{}, place: map[string]Place{}}
	n.Place("who")
	n.Place("what")
	n.Place("beside")
	return (&Web{Nodes: n, reader: r}).Empty()
}

// Empty is a web with nothing in it that shares the words, things and places of w.
func (w *Web) Empty() *Web {
	return &Web{
		Nodes: w.Nodes, reader: w.reader, Usual: map[Word]map[Place]float32{}, acts: map[Word]float32{},
		had: map[Word]map[Place]float32{}, order: map[Word]map[[2]Place]float32{}, alone: map[[2]Word][2]float32{}, by: map[Word][]Hap{}, leads: map[Hap][]int{},
	}
}

// At is the node of a word, made where there is none.
func (n *Nodes) At(spelled string) Word {
	key := strings.ToLower(spelled)
	u, ok := n.word[key]
	if !ok {
		u = Word(len(n.Words))
		n.word[key] = u
		n.Words, n.Heard, n.spelled = append(n.Words, spelled), append(n.Heard, 0), append(n.spelled, map[string]int{})
		n.close = append(n.close, [3]float32{})
	}
	return u
}

// Find is the node of a word, if there is one.
func (n *Nodes) Find(spelled string) (Word, bool) {
	u, ok := n.word[strings.ToLower(spelled)]
	return u, ok
}

// Place is the place a small word leads to, made where there is none.
func (n *Nodes) Place(name string) Place {
	p, ok := n.place[name]
	if !ok {
		p = Place(len(n.Places))
		n.place[name] = p
		n.Places = append(n.Places, name)
	}
	return p
}

// hear takes in that a word was written so inside a sentence.
func (n *Nodes) hear(u Word, as string) {
	n.spelled[u][as]++
	if had := n.Words[u]; as != had && n.spelled[u][as] > n.spelled[u][had] {
		n.Words[u] = as
	}
}

// aNumber is the node every number settles as. Its place lasts and its value changes, so which one it was says nothing
// by itself: 125 % and 125 wallets have nothing in common.
const aNumber = "\x00number"

// Lights is what of a thing light goes by, and what two tellings are held against each other by: its words, and for its
// numbers the one node of all numbers and a node for each with the words right beside it, "$ 3.5 million" and "erc 8551".
func (n *Nodes) Lights(t Thing) []Word { return n.lights[t] }

// bubble is the thing these words are together.
func (n *Nodes) bubble(words []Word) Thing {
	var key strings.Builder
	for _, u := range words {
		key.WriteString(strings.ToLower(n.Words[u]))
		key.WriteByte(' ')
	}
	t, ok := n.thing[key.String()]
	if !ok {
		t = Thing(len(n.Things))
		n.thing[key.String()] = t
		n.Things, n.lights = append(n.Things, words), append(n.lights, nil)
		spelled := make([]string, len(words))
		for i, u := range words {
			spelled[i] = n.Words[u]
		}
		for i, u := range words {
			if node(n.Words[u]) != "#" {
				n.lights[t] = append(n.lights[t], u)
				continue
			}
			if name := counting(spelled, i); name != "" {
				n.lights[t] = append(n.lights[t], n.At(name))
			}
			n.lights[t] = append(n.lights[t], n.At(aNumber))
		}
	}
	for _, u := range n.lights[t] {
		if strings.ContainsAny(n.Words[u], " \x00") {
			n.Heard[u]++
		}
	}
	return t
}

// counting is the name of the number at i with the words right beside it, "$ 3.5 million", "450 flights", "erc 8551", or
// nothing where it stands alone. Marks between them don't count, and a word before it only where none is behind it.
func counting(words []string, i int) string {
	next := func(step int) string {
		for k := i + step; k >= 0 && k < len(words) && k != i+3*step; k += step {
			if r, _ := utf8.DecodeRuneInString(words[k]); !unicode.IsPunct(r) || r == '%' {
				return strings.ToLower(words[k])
			}
		}
		return ""
	}
	before, behind, number := next(-1), next(1), strings.ToLower(words[i])
	sign, _ := utf8.DecodeRuneInString(before)
	switch {
	case behind != "" && before != "" && !unicode.IsLetter(sign) && !unicode.IsNumber(sign):
		return before + " " + number + " " + behind
	case behind != "":
		return number + " " + behind
	case before != "":
		return before + " " + number
	}
	return ""
}
