package memory

import (
	"math/rand/v2"

	"ethertimes/internal/lab/space"
)

// The sizes of what the gym covers, from the easiest: one word, three words
// side by side, a whole sentence.
const (
	OneWord = iota
	ThreeWords
	Sentence
	sizes
)

// SizeName is what each size is called on the page.
var SizeName = [sizes]string{"a word", "three words", "a sentence"}

// Gap is one question: a text with a part covered, and the word at At, among
// those covered, to be guessed.
type Gap struct {
	Text   []int32
	At     int
	Lo, Hi int
	// Truth is the word at At, as an index among the words guessed.
	Truth int32
	Size  int
}

// seen says whether the word at i can be seen.
func (g Gap) seen(i int) bool { return i < g.Lo || i > g.Hi }

// Gym covers parts of texts and asks. It knows which words are guessed, the
// commonest that are no mark.
type Gym struct {
	c      *Corpus
	guess  []int32 // the index among the words guessed of each word id, -1 for none
	target []int32 // the word id of each word guessed
}

// NewGym guesses among the guessed commonest words of c.
func NewGym(c *Corpus, guessed int) *Gym {
	g := &Gym{c: c, guess: make([]int32, len(c.Word))}
	for i := range g.guess {
		g.guess[i] = -1
	}
	for id := int32(1); int(id) < len(c.Word) && len(g.target) < guessed; id++ {
		if !c.mark(id) {
			g.guess[id] = int32(len(g.target))
			g.target = append(g.target, id)
		}
	}
	return g
}

// Gap is a gap of size in text, drawn by r, and whether the text has a word
// guessed to cover.
func (g *Gym) Gap(text []int32, size int, r *rand.Rand) (Gap, bool) {
	var at []int
	for i, id := range text {
		if g.guess[id] >= 0 {
			at = append(at, i)
		}
	}
	if len(at) == 0 {
		return Gap{}, false
	}
	i := at[r.IntN(len(at))]
	gap := Gap{Text: text, At: i, Lo: i, Hi: i, Truth: g.guess[text[i]], Size: size}
	switch size {
	case ThreeWords:
		gap.Lo = max(0, i-r.IntN(3))
		gap.Hi = min(len(text)-1, gap.Lo+2)
	case Sentence:
		for gap.Lo > 0 && !ends(g.c.Word[text[gap.Lo-1]]) {
			gap.Lo--
		}
		for gap.Hi < len(text)-1 && !ends(g.c.Word[text[gap.Hi]]) {
			gap.Hi++
		}
	}
	return gap, true
}

// Gaps are n gaps of each size of texts, the same for every memory.
func (g *Gym) Gaps(texts [][]int32, n int, seed uint64) [sizes][]Gap {
	r := rand.New(rand.NewPCG(seed, 97))
	var out [sizes][]Gap
	for size := range sizes {
		for tries := 0; len(out[size]) < n && tries < 20*n && len(texts) > 0; tries++ {
			if gap, ok := g.Gap(texts[r.IntN(len(texts))], size, r); ok {
				out[size] = append(out[size], gap)
			}
		}
	}
	return out
}

// Ask asks the memory m what stands at gap, and says how many words guessed
// it put over the truth, ties counted half, and the word it guessed.
func (g *Gym) Ask(m *Memory, gap Gap, r *rand.Rand, scores []float32) (above int, guessed int32) {
	clear(scores)
	m.Ask(gap.Text, gap.seen, gap.At, r, g.guess, scores)
	return rank(scores, gap.Truth)
}

// rank is how many words scores put over the truth, ties counted half, and the
// word with the best score.
func rank(scores []float32, truth int32) (above int, best int32) {
	over, tie := 0, 0
	for i, v := range scores {
		if v > scores[best] {
			best = int32(i)
		}
		switch {
		case v > scores[truth]:
			over++
		case v == scores[truth] && i != int(truth):
			tie++
		}
	}
	return over + tie/2, best
}

// Owed says, of the gap m was last asked and found, which of what light went
// through it would not have found without: the ties of words alone, the
// bubbles of information or causation. scores are those the asking gave.
func (g *Gym) Owed(m *Memory, gap Gap, scores []float32) (owed [through]bool) {
	for left := range through {
		above, _ := rank(m.Without(left, g.guess, scores), gap.Truth)
		owed[left] = above >= found
	}
	return owed
}

// Tell tells m the truth of the gap it was last asked, and what it guessed.
func (g *Gym) Tell(m *Memory, gap Gap, guessed int32) {
	m.Told(space.Node(g.target[gap.Truth]), space.Node(g.target[guessed]))
}

// found is how many words a memory may put over the truth and still have found
// it.
const found = 10

// Harder is how the gym makes its parts bigger: it covers parts up to Size,
// and moves to the next size once the share found of the biggest stopped
// rising over two windows running, each as many gaps as Window.
type Harder struct {
	Size           int
	Window         int
	right, asked   int
	last           float64
	stalls, rounds int
}

// Draw is the size of the next gap: any of those up to the biggest so far.
func (h *Harder) Draw(r *rand.Rand) int { return r.IntN(h.Size + 1) }

// Count counts a gap of size asked, and whether it was found.
func (h *Harder) Count(size int, ok bool) {
	if size != h.Size || h.Size == sizes-1 {
		return
	}
	h.asked++
	if ok {
		h.right++
	}
	if h.asked < h.Window {
		return
	}
	now := float64(h.right) / float64(h.asked)
	// Rising means by more than luck moves a share of a window, twice its
	// standard error.
	if h.rounds > 0 && now <= h.last+2*sqrt64(now*(1-now)/float64(h.asked)) {
		h.stalls++
	} else {
		h.stalls = 0
	}
	h.last, h.right, h.asked = now, 0, 0
	h.rounds++
	if h.stalls >= 2 {
		h.Size++
		h.stalls, h.rounds = 0, 0
	}
}

func sqrt64(v float64) float64 { return float64(sqrt(float32(v))) }
