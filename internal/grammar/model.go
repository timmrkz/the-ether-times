package grammar

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode"
)

// modelFile is the weights, made by the package teach. No word of the texts
// they were learned from is in it, only the weights by the hash of each hint.
//
//go:embed model.bin
var modelFile []byte

// weights are the ones in the program, read once, when they are first asked for.
var weights = sync.OnceValue(func() *Model {
	m, err := Read(modelFile)
	if err != nil {
		panic("grammar: the model in the program: " + err.Error())
	}
	return m
})

// Model is the four choosers of the parser: the kind of each word, the moves
// that hang the words on each other, what each word is to the one it hangs on, and
// whether a verb stands in its past form.
type Model struct {
	Tags, Moves, Labels, Pasts *Scorer
	// Names is what a word can be to another, in the order Labels counts them.
	Names []string
}

// Scorer says how much a set of hints speaks for each of a few classes. Its rows
// are sorted by the hash of their hint, and a row holds only the classes the hint
// speaks for or against, in whole steps of Step.
type Scorer struct {
	Classes int
	Step    float32
	keys    []uint32
	from    []uint32 // where each row starts in cells, and where the last one ends
	cells   []cell
	// slots finds a row by its hash: its place in keys counted from 1, 0 for
	// none, the next free place taken where two meet.
	slots []uint32
}

type cell struct {
	class  uint8
	weight int8
}

func fold(h uint64) uint32 { return uint32(h ^ h>>32) }

func (s *Scorer) index() {
	n := 1
	for n < 2*len(s.keys) {
		n *= 2
	}
	s.slots = make([]uint32, n)
	for i, k := range s.keys {
		at := k & uint32(n-1)
		for s.slots[at] != 0 {
			at = (at + 1) & uint32(n-1)
		}
		s.slots[at] = uint32(i + 1)
	}
}

// score writes into out how much hints speak for each class.
func (s *Scorer) score(hints []uint64, out []float32) {
	clear(out)
	mask := uint32(len(s.slots) - 1)
	for _, h := range hints {
		k := fold(h)
		at := k & mask
		for s.slots[at] != 0 && s.keys[s.slots[at]-1] != k {
			at = (at + 1) & mask
		}
		if s.slots[at] == 0 {
			continue
		}
		r := s.slots[at] - 1
		for _, c := range s.cells[s.from[r]:s.from[r+1]] {
			out[c.class] += float32(c.weight)
		}
	}
	for i := range out {
		out[i] *= s.Step
	}
}

const magic = "ETGR2"

var errShort = errors.New("it ends too early")

// Read reads a model as Write writes it.
func Read(b []byte) (*Model, error) {
	if !strings.HasPrefix(string(b[:min(len(b), len(magic))]), magic) {
		return nil, errors.New("it is no model of this kind")
	}
	r := &reader{b: b[len(magic):]}
	m := &Model{Tags: r.scorer(), Moves: r.scorer(), Labels: r.scorer(), Pasts: r.scorer()}
	m.Names = strings.Split(string(r.take(int(r.number()))), " ")
	switch {
	case r.err != nil:
		return nil, r.err
	case m.Tags.Classes != len(Tags) || m.Moves.Classes != moves || m.Labels.Classes != len(m.Names) || m.Pasts.Classes != tenses:
		return nil, fmt.Errorf("it has %d kinds of words, %d moves, %d names for %d and %d forms of a verb", m.Tags.Classes, m.Moves.Classes, len(m.Names), m.Labels.Classes, m.Pasts.Classes)
	}
	return m, nil
}

type reader struct {
	b   []byte
	err error
}

func (r *reader) take(n int) []byte {
	if n < 0 || n > len(r.b) {
		r.err, r.b = errShort, nil
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) number() uint32 {
	b := r.take(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

func (r *reader) scorer() *Scorer {
	s := &Scorer{Classes: int(r.number()), Step: float32(r.number()) / 1e6}
	n := int(r.number())
	keys, sizes := r.take(4*n), r.take(n)
	if r.err != nil {
		return s
	}
	s.keys, s.from = make([]uint32, n), make([]uint32, n+1)
	for i := range n {
		s.keys[i] = binary.LittleEndian.Uint32(keys[4*i:])
		s.from[i+1] = s.from[i] + uint32(sizes[i])
	}
	cells := r.take(2 * int(s.from[n]))
	s.cells = make([]cell, len(cells)/2)
	for i := range s.cells {
		s.cells[i] = cell{cells[2*i], int8(cells[2*i+1])}
		if int(s.cells[i].class) >= s.Classes {
			r.err = errors.New("it speaks for a class it does not have")
		}
	}
	s.index()
	return s
}

// Tags are the kinds of words there are, as Universal Dependencies has them.
var Tags = []string{"NOUN", "PROPN", "VERB", "AUX", "ADJ", "ADV", "ADP", "DET", "PRON", "NUM", "PUNCT", "PART", "CCONJ", "SCONJ", "SYM", "INTJ", "X"}

// same writes a word the way the hints have it: small, and every number alike.
func same(w string) string {
	digits := false
	for _, r := range w {
		if unicode.IsDigit(r) {
			digits = true
		} else if r != '.' && r != ',' {
			return strings.ToLower(w)
		}
	}
	if digits {
		return "0"
	}
	return w
}

// shape is how a word is written, "Xx" for Solana and "X-0" for ERC-20.
func shape(w string) string {
	var b [6]byte
	n := 0
	var last byte
	for _, r := range w {
		c := byte('-')
		switch {
		case unicode.IsUpper(r):
			c = 'X'
		case unicode.IsLower(r):
			c = 'x'
		case unicode.IsDigit(r):
			c = '0'
		}
		if c != last && n < len(b) {
			b[n], last = c, c
			n++
		}
	}
	return string(b[:n])
}

func end(w string, n int) string { return w[max(0, len(w)-n):] }

func at(s []string, i int) string {
	switch {
	case i < 0:
		return "<s>"
	case i >= len(s):
		return "</s>"
	}
	return s[i]
}

const prime = 1099511628211

// The hash of one hint: FNV-1a over its number and its words.
func hash(h uint64, s string) uint64 {
	for i := range len(s) {
		h = (h ^ uint64(s[i])) * prime
	}
	return (h ^ 0xff) * prime
}

func h1(k uint64, a string) uint64 {
	h := hash((14695981039346656037^k)*prime, a)
	if heard != nil {
		tell(h, k, a, "", "", "")
	}
	return h
}

func h2(k uint64, a, b string) uint64 {
	h := hash(hash((14695981039346656037^k)*prime, a), b)
	if heard != nil {
		tell(h, k, a, b, "", "")
	}
	return h
}

func h3(k uint64, a, b, c string) uint64 {
	h := hash(hash(hash((14695981039346656037^k)*prime, a), b), c)
	if heard != nil {
		tell(h, k, a, b, c, "")
	}
	return h
}

func h4(k uint64, a, b, c, d string) uint64 {
	h := hash(hash(hash(hash((14695981039346656037^k)*prime, a), b), c), d)
	if heard != nil {
		tell(h, k, a, b, c, d)
	}
	return h
}

// heard is told each hint and the words it is made of while Explain runs, and is nil in
// the app: the weights keep the hash alone.
var heard func(hash, kind uint64, words [4]string)

// It stands alone so the app's way through a hint stays short.
//
//go:noinline
func tell(hash, kind uint64, a, b, c, d string) { heard(hash, kind, [4]string{a, b, c, d}) }
