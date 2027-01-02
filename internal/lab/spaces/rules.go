package spaces

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"ethertimes/internal/lab/tsetlin"
)

// Rules is the Tsetlin Machine of the memory: the coalesced machine in its
// sparse form, internal/lab/tsetlin, with a pool of clauses for each space, the
// same code each time. A pool reads only the bits of its space, and all pools
// vote together for the word at the gap, as one machine. Which bits a clause
// holds and what it counts for each word are learned only the papers' way.
//
// The words a clause counts for most are its bubble, kept in the space. Once a
// level has learned, its bubbles become bits of the next, those of causation:
// the bubbles of the words beside the gap, and those of the words the machine
// expects at the gap itself, first what kind of thing, then which one.
type Rules struct {
	sizes Sizes
	// words is the word of each word guessed.
	words   []int32
	machine *tsetlin.Coalesced
	// wrong and lessons count the mistakes since the last look.
	wrong, lessons int
	// reads is the views each pool reads.
	reads [][views]bool
	// levels are the bubbles of the levels learned so far, the space.
	levels []*Level
	r      *rand.Rand
}

// Level is the bubbles one level of learning drew. Bubble b is the words that
// the clause it was drawn from counted for most, and Of says which bubbles each
// word is in, by its id.
type Level struct {
	clauses [][]uint32
	Bubbles [][]int32
	Of      map[int32][]int32
	base    uint32
}

// The settings of the pools. The papers choose them for each task, and so do
// these: the rest as the tests of internal/lab/tsetlin have them. Clauses are
// those of all pools together at the start, shared out evenly, so one pool for
// all three spaces, or two with a space taken out, start as big as three. The
// machine starts tiny and grows by the law a network grows by, in internal/lab
// spaces' grower, up to mostClauses. Its margin T grows with it, a third of its
// clauses, as the coalesced machine has it for text: 2,000 for 6,000.
var Setting = tsetlin.PoolSettings{Clauses: 96, S: 10, States: 50, Drop: 1, MostLiterals: 4, Active: 32}

// mostClauses is as many as the machine grows to, all pools together.
const mostClauses = 12000

const (
	// members is how many words a bubble holds at most, and in how many
	// bubbles a word is at most.
	members = 16
	within  = 8
	// kinds is how many words expected at the gap light up their bubbles.
	kinds = 3
)

// NewRules is the machine with a pool for each set of views.
func NewRules(sizes Sizes, words []int32, pools [][views]bool, seed uint64) *Rules {
	l := &Rules{sizes: sizes, words: words, reads: pools, r: rand.New(rand.NewPCG(seed, 5))}
	l.machine = &tsetlin.Coalesced{}
	for range pools {
		set := Setting
		set.Clauses = Setting.Clauses / len(pools)
		set.Answers, set.Features = sizes.Guessed, int(sizes.causation())+levelsMost*places*bubbleRoom
		l.machine.Pools = append(l.machine.Pools, tsetlin.NewPool(set, l.r))
	}
	l.margin()
	return l
}

// clauses is how many the machine has, all pools together.
func (l *Rules) clauses() int {
	n := 0
	for _, p := range l.machine.Pools {
		n += p.Clauses()
	}
	return n
}

func (l *Rules) margin() { l.machine.T = max(1, l.clauses()/3) }

// Grow adds half as many clauses again to every pool, up to mostClauses.
func (l *Rules) Grow() {
	for _, p := range l.machine.Pools {
		room := mostClauses/len(l.machine.Pools) - p.Clauses()
		p.Grow(min(room, max(Setting.Clauses/len(l.machine.Pools), p.Clauses()/2)))
	}
	l.margin()
}

// Mistakes is the share of lessons since the last look in which the machine
// held the word it was corrected against as likely as the truth, before it
// learned. It is how a machine of rules knows whether its mistakes still fall.
func (l *Rules) Mistakes() float64 {
	share := float64(l.wrong) / float64(max(1, l.lessons))
	l.wrong, l.lessons = 0, 0
	return share
}

// Size is how many clauses hold a literal, of all it grew to.
func (l *Rules) Size() int {
	n := 0
	for _, p := range l.machine.Pools {
		for j := range p.Clauses() {
			if len(p.Held(j)) > 0 {
				n++
			}
		}
	}
	return n
}

// inputs are the bits each pool reads.
func (l *Rules) inputs(b Bits) [][]uint32 {
	out := make([][]uint32, len(l.reads))
	for i, reads := range l.reads {
		for v, bits := range b {
			if reads[v] {
				out[i] = append(out[i], bits...)
			}
		}
	}
	return out
}

// Expect adds the vote of the machine for each word.
func (l *Rules) Expect(b Bits, scores []float32) {
	l.mark(&b)
	l.machine.Scores(l.inputs(b), scores)
}

// Correct teaches the machine the truth, held against one of the words it
// is held against, as the papers' machine for several answers draws one. It
// has no loss to give.
func (l *Rules) Correct(b Bits, truth int32, against []int32) float64 {
	l.mark(&b)
	if l.machine.Learn(l.inputs(b), int(truth), int(against[l.r.IntN(len(against))])) {
		l.wrong++
	}
	l.lessons++
	return 0
}

// mark adds to b the bits of causation: the bubbles of the words beside the
// gap and of those expected at it.
func (l *Rules) mark(b *Bits) {
	b[Causation] = nil
	if len(l.levels) == 0 {
		return
	}
	for _, lv := range l.levels {
		for slot := range 2 * far {
			d := slot - far
			if d >= 0 {
				d++
			}
			if d < -2 || d > 2 {
				continue
			}
			place := d + 2
			if d > 0 {
				place--
			}
			l.light(b, lv, place, l.wordAt(*b, slot))
		}
	}
	for _, w := range l.first(*b) {
		for _, lv := range l.levels {
			l.light(b, lv, places-1, l.words[w])
		}
	}
	slices.Sort(b[Causation])
	b[Causation] = slices.Compact(b[Causation])
}

// light adds the bubbles of the word w at a place.
func (l *Rules) light(b *Bits, lv *Level, place int, w int32) {
	for _, bb := range lv.Of[w] {
		b[Causation] = append(b[Causation], lv.base+uint32(place)*bubbleRoom+uint32(bb))
	}
}

// first are the words the machine expects most at the gap from what it sees
// without causation, so their bubbles say what kind of thing belongs there.
func (l *Rules) first(b Bits) []int32 {
	scores := make([]float32, l.sizes.Guessed)
	b[Causation] = nil
	l.machine.Scores(l.inputs(b), scores)
	out := make([]int32, 0, kinds+1)
	for w := range scores {
		i := len(out)
		for i > 0 && scores[w] > scores[out[i-1]] {
			i--
		}
		if i < kinds {
			out = slices.Insert(out, i, int32(w))
			out = out[:min(len(out), kinds)]
		}
	}
	return out
}

// wordAt is the word at the slot of behavior b holds, 0 for none.
func (l *Rules) wordAt(b Bits, slot int) int32 {
	k := uint32(l.sizes.Known + 2)
	for _, f := range b[Behavior] {
		if (f-l.sizes.behavior())/k == uint32(slot) {
			if w := (f - l.sizes.behavior()) % k; int(w) < l.sizes.Known {
				return int32(w)
			}
		}
	}
	return 0
}

// Draw ends a level: the bubbles of the clauses that hold a literal are kept in
// the space, and from now on they are bits of causation. A word is kept in the
// bubbles that count for it most.
func (l *Rules) Draw() *Level {
	lv := &Level{Of: map[int32][]int32{}, base: l.sizes.causation() + uint32(len(l.levels))*places*bubbleRoom}
	type seat struct {
		bubble int32
		weight int32
	}
	seats := map[int32][]seat{}
	for _, p := range l.machine.Pools {
		for j := range p.Clauses() {
			held := p.Held(j)
			if len(held) == 0 || len(lv.clauses) >= bubbleRoom {
				continue
			}
			ws := p.Weights(j)
			b := int32(len(lv.clauses))
			lv.clauses = append(lv.clauses, held)
			lv.Bubbles = append(lv.Bubbles, top(ws, members))
			for _, w := range lv.Bubbles[b] {
				seats[w] = append(seats[w], seat{b, ws[w]})
			}
		}
	}
	for w, in := range seats {
		slices.SortFunc(in, func(a, b seat) int {
			return cmp.Or(cmp.Compare(b.weight, a.weight), cmp.Compare(a.bubble, b.bubble))
		})
		for _, s := range in[:min(within, len(in))] {
			lv.Of[l.words[w]] = append(lv.Of[l.words[w]], s.bubble)
		}
	}
	l.levels = append(l.levels, lv)
	return lv
}

// top is the words of the n largest weights over nothing.
func top(w []int32, n int) []int32 {
	var out []int32
	for i, x := range w {
		if x > 0 {
			out = append(out, int32(i))
		}
	}
	slices.SortFunc(out, func(a, b int32) int { return cmp.Or(cmp.Compare(w[b], w[a]), cmp.Compare(a, b)) })
	return out[:min(n, len(out))]
}
