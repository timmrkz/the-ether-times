package grammar

import (
	_ "embed"
	"sync"
)

// degreesFile is what a word and its endings say of whether it compares, learned from a
// treebank that marks it by the command teach.
//
//go:embed degrees.bin
var degreesFile []byte

// compared is the class of a word that compares, the other one that of any other.
const (
	compared = 1
	degrees  = 2
)

var degreeWeights = sync.OnceValue(func() *Scorer {
	r := &reader{b: degreesFile}
	s := r.scorer()
	if r.err != nil || s.Classes != degrees {
		panic("grammar: the degrees in the program can't be read")
	}
	return s
})

// compares says that the word at i holds a thing against others, "most", "newer", "the
// largest", and says nothing of which it is. Only an adjective or an adverb does.
func (t *tree) compares(i int) bool {
	if !is(t.tags[i], "ADJ", "ADV") {
		return false
	}
	var score [degrees]float32
	degreeWeights().score(degreeHints(t.words[i]), score[:])
	return score[compared] > score[0]
}

// degreeHints are the hints of whether word compares: itself and how it ends. The words
// around it say nothing of that, and left out, the endings learn more.
func degreeHints(word string) []uint64 {
	w := same(word)
	return []uint64{1, h1(2, w), h1(3, end(w, 3)), h1(4, end(w, 2)), h1(21, end(w, 4))}
}
