package spaces

import (
	"math/rand/v2"
	"slices"
)

// The sizes of what the gym covers, from the easiest: one word, three words
// side by side, a whole sentence.
const (
	OneWord = iota
	ThreeWords
	Sentence
	exercises
)

// ExerciseName is what each exercise is called on the page.
var ExerciseName = [exercises]string{"a word", "three words", "a sentence"}

// Sizes says how many words the learner knows as bits, and how many it
// guesses among.
type Sizes struct {
	Known, Guessed int
}

// Gap is one question of the gym: a text with a part covered, and the word at
// At to be guessed.
type Gap struct {
	Text   []int32
	At     int
	Lo, Hi int
	// Truth is the word at At, among the words guessed.
	Truth int32
	Size  int
	// beside says the word at At is covered too, as a place beside the gap
	// is, when it is looked at as if it were the gap.
	beside bool
}

// covered says whether the word at i cannot be seen.
func (g Gap) covered(i int) bool { return i >= g.Lo && i <= g.Hi || g.beside && i == g.At }

// Gym hands out gaps from texts, each covering a word that is among the words
// guessed.
type Gym struct {
	c      *Corpus
	texts  [][]int32
	spots  [][2]int32
	guess  []int32 // the index among the words guessed of each word id, -1 for none
	target []int32 // the word id of each word guessed
	sizes  Sizes
}

// NewGym hands out gaps of texts.
func NewGym(c *Corpus, texts [][]int32, sizes Sizes) *Gym {
	g := &Gym{c: c, texts: texts, sizes: sizes, guess: make([]int32, len(c.Word))}
	for i := range g.guess {
		g.guess[i] = -1
	}
	for id := int32(1); int(id) < len(c.Word) && len(g.target) < sizes.Guessed; id++ {
		if !c.mark(id) {
			g.guess[id] = int32(len(g.target))
			g.target = append(g.target, id)
		}
	}
	for t, text := range texts {
		for i, id := range text {
			if g.guess[id] >= 0 {
				g.spots = append(g.spots, [2]int32{int32(t), int32(i)})
			}
		}
	}
	return g
}

// Gap is a gap of the size asked, drawn by r.
func (g *Gym) Gap(r *rand.Rand, size int) Gap {
	sp := g.spots[r.IntN(len(g.spots))]
	text, at := g.texts[sp[0]], int(sp[1])
	gap := Gap{Text: text, At: at, Lo: at, Hi: at, Truth: g.guess[text[at]], Size: size}
	switch size {
	case ThreeWords:
		gap.Lo = max(0, at-r.IntN(3))
		gap.Hi = min(len(text)-1, gap.Lo+2)
	case Sentence:
		for gap.Lo > 0 && !ends(g.c.Word[text[gap.Lo-1]]) {
			gap.Lo--
		}
		for gap.Hi < len(text)-1 && !ends(g.c.Word[text[gap.Hi]]) {
			gap.Hi++
		}
	}
	return gap
}

// Gaps are n gaps of each size, the same for every learner that is handed
// the same seed.
func (g *Gym) Gaps(seed uint64, n int) [exercises][]Gap {
	r := rand.New(rand.NewPCG(seed, 97))
	var out [exercises][]Gap
	if len(g.spots) == 0 {
		return out
	}
	for size := range exercises {
		for range n {
			out[size] = append(out[size], g.Gap(r, size))
		}
	}
	return out
}

// The views: which bits a space looks at.
const (
	Information = iota
	Behavior
	Causation
	views
)

// ViewName is what each space is called.
var ViewName = [views]string{"information", "behavior", "causation"}

// The bits of information are the words near the gap whatever their order,
// within reach. Those of behavior are the words at each place before and
// after it, as far as far.
const (
	reach = 12
	far   = 3
)

// Bits is what a learner is shown of a gap, the bits of each view that are
// on, each a number of its own.
type Bits [views][]uint32

// Seen is what a learner is shown of a gap: its bits, and the bits of each of
// the places beside it as if that place were the gap, covered too, two before
// and two after, none where the text ends. What the other spaces expect at a
// place beside the gap is read from those.
type Seen struct {
	Bits
	Beside [places - 1]Bits
}

// seen is all a learner is shown of gap.
func (s Sizes) seen(gap Gap) Seen {
	out := Seen{Bits: s.words(gap)}
	for place, d := range besides {
		if at := gap.At + d; at >= 0 && at < len(gap.Text) {
			g := gap
			g.At, g.beside = at, true
			out.Beside[place] = s.words(g)
		}
	}
	return out
}

// besides are the places beside the gap, in the order of their numbers.
var besides = [places - 1]int{-2, -1, 1, 2}

// The numbers of the bits, a range for each view: a word of information, a
// word at a place of behavior, with two more for a covered place and the
// edge of the text, and a bubble at a place of causation.
func (s Sizes) behavior() uint32 { return uint32(s.Known) }
func (s Sizes) causation() uint32 {
	return s.behavior() + uint32(2*far)*uint32(s.Known+2)
}

// places are the places of causation: the two words before and after the
// gap, and the gap itself, whose bubbles are those that light up there.
const places = 5

// bubbleRoom is the room in the numbers for the bubbles of one level.
const bubbleRoom = 1 << 14

// words are the bits of information and behavior of gap.
func (s Sizes) words(gap Gap) Bits {
	var b Bits
	for i := max(0, gap.At-reach); i <= min(len(gap.Text)-1, gap.At+reach); i++ {
		if id := gap.Text[i]; !gap.covered(i) && id > 0 && int(id) < s.Known {
			b[Information] = append(b[Information], uint32(id))
		}
	}
	slices.Sort(b[Information])
	b[Information] = slices.Compact(b[Information])
	slot := uint32(0)
	for d := -far; d <= far; d++ {
		if d == 0 {
			continue
		}
		i := gap.At + d
		var w uint32
		switch {
		case i < 0 || i >= len(gap.Text):
			w = uint32(s.Known + 1)
		case gap.covered(i):
			w = uint32(s.Known)
		default:
			if id := gap.Text[i]; id > 0 && int(id) < s.Known {
				w = uint32(id)
			}
		}
		if w > 0 {
			b[Behavior] = append(b[Behavior], s.behavior()+slot*uint32(s.Known+2)+w)
		}
		slot++
	}
	return b
}
