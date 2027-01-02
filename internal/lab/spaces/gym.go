package spaces

import (
	"math/rand/v2"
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

// Sizes says how many of the commonest words the memory guesses among.
type Sizes struct {
	Guessed int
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
	c     *Corpus
	texts [][]int32
	spots [][2]int32
	// from is where the spots of each text start among spots, and the end
	// of the last.
	from   []int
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
		g.from = append(g.from, len(g.spots))
		for i, id := range text {
			if g.guess[id] >= 0 {
				g.spots = append(g.spots, [2]int32{int32(t), int32(i)})
			}
		}
	}
	g.from = append(g.from, len(g.spots))
	return g
}

// Gap is a gap of the size asked, drawn by r.
func (g *Gym) Gap(r *rand.Rand, size int) Gap {
	return g.gap(r, size, g.spots[r.IntN(len(g.spots))])
}

// GapIn is a gap of the size asked in the text t, drawn by r, and false where
// t holds no word guessed.
func (g *Gym) GapIn(r *rand.Rand, size, t int) (Gap, bool) {
	lo, hi := g.from[t], g.from[t+1]
	if lo == hi {
		return Gap{}, false
	}
	return g.gap(r, size, g.spots[lo+r.IntN(hi-lo)]), true
}

func (g *Gym) gap(r *rand.Rand, size int, sp [2]int32) Gap {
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
