package grammar

import (
	_ "embed"
	"math"
	"slices"
	"strings"
	"sync"
)

// Kinds is how likely what fills a place is each kind of thing. "How much XRP" and "what
// amount of XRP" both ask for an amount, and "who" and "which company" for a name. The
// four sum to 1.
type Kinds struct {
	Amount float64
	Day    float64
	Name   float64
	Thing  float64 // none of the others, "a safe build mode"
}

// Same is how likely two places take the same kind of thing, the empty one of a
// question and one of a fact, or those of two questions.
func (k Kinds) Same(o Kinds) float64 {
	return k.Amount*o.Amount + k.Day*o.Day + k.Name*o.Name + k.Thing*o.Thing
}

// most is the likeliest kind in a word, with a mark where it is hardly in doubt.
func (k Kinds) most() string {
	name, best := "", 0.0
	for _, x := range []struct {
		name string
		p    float64
	}{{"amount", k.Amount}, {"day", k.Day}, {"name", k.Name}, {"thing", k.Thing}} {
		if x.p > best {
			name, best = x.name, x.p
		}
	}
	if best > 0.8 {
		name += "!"
	}
	return name
}

// The kinds as the weights count them.
const (
	amountKind = iota
	dayKind
	nameKind
	thingKind
	kindCount
)

// kindsFile is what each cue of a question says of the kind it asks for, learned from
// questions with their answers by the command teach.
//
//go:embed kinds.bin
var kindsFile []byte

var kindWeights = sync.OnceValue(func() *Scorer {
	r := &reader{b: kindsFile}
	s := r.scorer()
	if r.err != nil || s.Classes != kindCount {
		panic("grammar: the kinds in the program can't be read")
	}
	return s
})

// kindSays is the kind a question asks for by its own words, "who", "when", "how many",
// "what year", "what amount of", and none where what and which leave it open.
func (t *tree) kindSays(r reading) int {
	thing := at(t.words, r.heads[0])
	switch {
	case r.Kind == "when" || when(thing) || is(thing, "date", "time"):
		return dayKind
	case is(r.Kind, "how much", "how") || is(thing, measures...):
		return amountKind
	case is(r.Kind, "who", "whom", "whose") || is(thing, "name", "title") || is(at(t.words, r.heads[2]), "called", "named", "titled"):
		return nameKind
	}
	return none
}

// measures are the words that only say that something is counted or measured, so "what
// amount of XRP" is "how much XRP". English has few.
var measures = []string{"amount", "number", "sum", "share", "percentage", "percent", "proportion", "portion", "fraction", "quantity", "size"}

// degree says that the "how" at q asks how much of something there is, "how big", "how
// often", and not in which way.
func (t *tree) degree(q int) bool {
	return q >= 0 && q+1 < len(t.words) && is(t.tags[q+1], "ADJ", "ADV") && !is(t.words[q+1], "exactly", "else", "come", "well")
}

// kindOf is what the question of the tree asks for.
func (t *tree) kindOf(r reading, q int) Kinds {
	score := make([]float32, kindCount)
	if k := t.kindSays(r); k >= 0 {
		score[k] = 100
	} else {
		kindWeights().score(t.kindCues(r, q), score)
	}
	c := likely(score)
	return Kinds{Amount: c[amountKind], Day: c[dayKind], Name: c[nameKind], Thing: c[thingKind]}
}

// likely turns scores into chances that sum to 1.
func likely(score []float32) []float64 {
	out, all := make([]float64, len(score)), 0.0
	top := float64(slices.Max(score))
	for i, s := range score {
		out[i] = math.Exp(float64(s) - top)
		all += out[i]
	}
	for i := range out {
		out[i] /= all
	}
	return out
}

// kindCues are what is known of what a question asks for: its question word, the word
// for the thing, "amount", "company", the verb and the small word before. A word that
// was never met still has its end and its question word.
func (t *tree) kindCues(r reading, q int) []uint64 {
	ask, thing, verb, before := r.Kind, "", "", ""
	if i := r.heads[0]; i >= 0 {
		thing = strings.ToLower(t.words[i])
	}
	if i := r.heads[2]; i >= 0 {
		verb = stem(t.words[i])
		if t.tags[i] == "AUX" {
			verb = isAct
		}
	}
	if q > 0 {
		before = strings.ToLower(t.words[q-1])
	}
	next, over := strings.ToLower(at(t.words, q+1)), ""
	if i := r.heads[0]; i >= 0 {
		over = t.labels[i]
	}
	return []uint64{
		h1(1, ask), h2(2, ask, thing), h1(3, stem(thing)), h2(4, ask, end(thing, 3)), h2(5, ask, verb),
		h2(6, ask, next), h2(7, ask, before), h3(8, ask, thing, verb), h2(9, ask, over), h1(10, thing), h2(11, before, thing),
	}
}
