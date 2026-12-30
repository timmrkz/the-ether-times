// Package reader finds the words of a sentence that answer a question, with a very
// small model that reads and never writes, minilm-uncased-squad2 of deepset, 33 million
// weights. llama-server runs it and gives a state for every piece of the text. What
// stands here is the rest: a text cut the way the model was taught, wordpiece.go, the
// file its maker publishes as one llama-server reads, gguf.go, and the last step, from
// states to words, Mark.
//
// It knows which words fit a question far better than whether they answer it: of 159
// questions it had the right words first for 147, and of 105 answers it was sure of 83
// were right. So who asks it may put a fact forward by it, and never close a question.
package reader

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"math"
	"unicode/utf8"
)

// wide is how many numbers a state has, and longest how many pieces the model is handed
// at once. It was made for 512, and its makers ran it with 384.
const (
	wide    = 384
	longest = 384
)

// mostPieces is the most pieces an answer has.
const mostPieces = 25

// headBytes is the last layer of the model, which llama-server leaves out: a weight for
// each number of a state, for how well a piece starts an answer and then for how well it
// ends one. What is added to each, the last two numbers, is the same for every piece, so it
// changes nothing. Off the same file as the model, see Source.
//
//go:embed head.f32
var headBytes []byte

// taughtBytes is the same layer once more people's answers taught it, see Teach.
//
//go:embed taught.f32
var taughtBytes []byte

// head is a last layer read.
type head struct {
	from, to [wide]float64
}

// taught says which words answer. How sure they are is maker's to say, since the answers
// that taught it say where an answer stands and never that there is none.
var maker, taught = headOf(headBytes), headOf(taughtBytes)

func headOf(raw []byte) (h head) {
	at := func(i int) float64 {
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:])))
	}
	for i := range wide {
		h.from[i], h.to[i] = at(i), at(wide+i)
	}
	return h
}

// Ask is a question beside a sentence, as the model is handed it.
type Ask struct {
	// Pieces are the numbers of its pieces, the question's and then the sentence's.
	Pieces []int
	// of are the sentence's own, which begin at start in Pieces.
	of    []piece
	start int
	size  int // of the sentence, in bytes
}

// NewAsk is question beside sentence. A sentence too long is read as far as it fits.
func NewAsk(question, sentence string) Ask {
	q, s := cut(question), cut(sentence)
	q = q[:min(len(q), longest/2)]
	s = s[:min(len(s), longest-len(q)-3)]
	a := Ask{Pieces: make([]int, 0, len(q)+len(s)+3), of: s, start: len(q) + 2, size: len(sentence)}
	a.Pieces = append(a.Pieces, first)
	for _, p := range q {
		a.Pieces = append(a.Pieces, p.id)
	}
	a.Pieces = append(a.Pieces, between)
	for _, p := range s {
		a.Pieces = append(a.Pieces, p.id)
	}
	a.Pieces = append(a.Pieces, between)
	return a
}

// Mark is the words of a sentence that fit a question best.
type Mark struct {
	// From and To are its bytes in the sentence, both 0 for one that has no words.
	From, To int
	// Sure is how likely they answer it, from 0 to 1, by this model alone. Of the best
	// words it is right far more often than Sure says of any single answer, so it is there
	// to hold one sentence against another, see the package.
	Sure float64
}

// Mark reads the answer off states, one for each of the ask's pieces, which come from
// another program. Any that aren't what was asked for are refused.
func (a Ask) Mark(states [][]float64) (Mark, error) {
	if err := a.fits(states); err != nil || len(a.of) == 0 {
		return Mark{}, err
	}
	said := states[a.start : a.start+len(a.of)]
	from, to := taught.best(said)
	lead := dot(&maker.from, said[from]) + dot(&maker.to, said[to])
	// The first piece stands for "no answer here".
	lead -= dot(&maker.from, states[0]) + dot(&maker.to, states[0])
	return Mark{From: a.of[from].from, To: a.of[to].to, Sure: chance(lead)}, nil
}

// fits says whether states are one for each piece of a, each of numbers the last step can
// work with.
func (a Ask) fits(states [][]float64) error {
	if len(states) != len(a.Pieces) {
		return errStates
	}
	if len(a.of) == 0 {
		return nil // Nothing of them is looked at.
	}
	for _, s := range states {
		if len(s) != wide || bad(dot(&maker.from, s)) || bad(dot(&maker.to, s)) {
			return errStates
		}
	}
	return nil
}

// best is the pieces of states an answer most likely begins and ends with.
func (h *head) best(states [][]float64) (from, to int) {
	begins, ends := make([]float64, len(states)), make([]float64, len(states))
	for i, s := range states {
		begins[i], ends[i] = dot(&h.from, s), dot(&h.to, s)
	}
	speaks := math.Inf(-1)
	for i := range begins {
		for j := i; j < min(len(ends), i+mostPieces); j++ {
			if s := begins[i] + ends[j]; s > speaks {
				from, to, speaks = i, j, s
			}
		}
	}
	return from, to
}

func dot(w *[wide]float64, s []float64) float64 {
	sum := 0.0
	for i, x := range s {
		sum += w[i] * x
	}
	return sum
}

var errStates = errors.New("the reading model gave no state for each piece it was handed")

func bad(x float64) bool { return math.IsNaN(x) || math.IsInf(x, 0) }

// chance is how likely the words are the answer where they stand ahead of "no answer" by
// lead, learned on 97 practice questions with sentences that answer them and that don't.
func chance(lead float64) float64 {
	const weight, add = 0.3173852, -3.3325671
	return 1 / (1 + math.Exp(-(weight*lead + add)))
}

// Words are the words of sentence m marks, empty where it marks none or bytes that aren't
// whole letters of it.
func (m Mark) Words(sentence string) string {
	if m.From < 0 || m.To > len(sentence) || m.From >= m.To {
		return ""
	}
	if w := sentence[m.From:m.To]; utf8.ValidString(w) || !utf8.ValidString(sentence) {
		return w
	}
	return ""
}
