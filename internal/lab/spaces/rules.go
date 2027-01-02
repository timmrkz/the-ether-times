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
	// reads is the views each pool reads.
	reads [][views]bool
	// space is what it shaped so far.
	space *Space
	// stamp and now say which bits are on at the place mark reads.
	stamp []uint32
	now   uint32
	r     *rand.Rand
	src   *rand.PCG
}

// Level is the bubbles one level of learning drew. Bubble b is the words that
// the clause it was drawn from counted for most, Strength how much it counted
// for each of them, and Of says which bubbles each word is in, by its id.
type Level struct {
	clauses  [][]uint32
	Bubbles  [][]int32
	Strength [][]float32
	Of       map[int32][]int32
	base     uint32
}

// The settings of the pools. The papers choose them for each task, and so do
// these: the rest as the tests of internal/lab/tsetlin have them. Clauses are
// those of all pools together at the start, shared out evenly, so one pool for
// all three spaces, or two with a space taken out, start as big as three. The
// machine starts tiny and grows by the law a network grows by, in internal/lab
// spaces' grower, up to mostClauses. It learns by the loss of the loss-guided
// machine, whose settings are tsetlin.Learned, so it has no margin.
var Setting = tsetlin.PoolSettings{Clauses: 96, S: 10, States: 50, Drop: 1, MostLiterals: 4, Active: 32, Uniform: true}

// mostClauses is as many as the machine grows to, all pools together.
const mostClauses = 12000

const (
	// members is how many words a bubble holds at most, and in how many
	// bubbles a word is at most.
	members = 16
	within  = 8
)

// NewRules is the machine with a pool for each set of views.
func NewRules(sizes Sizes, words []int32, pools [][views]bool, seed uint64) *Rules {
	src := rand.NewPCG(seed, 5)
	l := &Rules{sizes: sizes, words: words, reads: pools, space: &Space{}, r: rand.New(src), src: src}
	l.machine = &tsetlin.Coalesced{}
	for range pools {
		set := Setting
		set.Clauses = Setting.Clauses / len(pools)
		set.Answers, set.Features = sizes.Guessed, int(sizes.causation())+levelsMost*places*bubbleRoom
		l.machine.Pools = append(l.machine.Pools, tsetlin.NewPool(set, l.r))
	}
	l.stamp = make([]uint32, int(sizes.causation())+levelsMost*places*bubbleRoom)
	return l
}

// Renew lets the clauses of every pool that did not fire once since the last
// time start again, so they are used for something else, and says how many.
func (l *Rules) Renew() int {
	n := 0
	for _, p := range l.machine.Pools {
		n += p.Renew()
	}
	return n
}

// Grow adds half as many clauses again to every pool, up to mostClauses.
func (l *Rules) Grow() {
	for _, p := range l.machine.Pools {
		room := mostClauses/len(l.machine.Pools) - p.Clauses()
		p.Grow(min(room, max(Setting.Clauses/len(l.machine.Pools), p.Clauses()/2)))
	}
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
func (l *Rules) Expect(s Seen, scores []float32) {
	b := l.mark(s)
	l.machine.Scores(l.inputs(b), scores)
}

// Correct teaches the machine the truth, held against the words it is held
// against, by the loss of the loss-guided machine, and gives that loss.
func (l *Rules) Correct(s Seen, truth int32, against []int32) float64 {
	b := l.mark(s)
	others := make([]int, len(against))
	for i, w := range against {
		others[i] = int(w)
	}
	return l.machine.LearnLoss(l.inputs(b), int(truth), others, tsetlin.Learned)
}

// mark is the bits of s with those of causation: the bubbles that the other
// spaces expect at the gap and at each place beside it. A bubble is expected
// where the rule it was drawn from holds, so it says what kind of thing the
// rules hold belongs there, and the machine then says which word. Level by
// level, the bubbles of one level are read at a place with those of the
// levels before that were expected at that same place. Of a place beside the
// gap nothing more is known, so a rule that asks for its places beside does
// not hold there.
func (l *Rules) mark(s Seen) Bits {
	b := s.Bits
	b[Causation] = nil
	if len(l.space.Levels) == 0 {
		return b
	}
	at := func(place int) Bits {
		if place == places-1 {
			return s.Bits
		}
		return s.Beside[place]
	}
	var here [places][]uint32
	for _, lv := range l.space.Levels {
		for place := range places {
			on := at(place)
			l.now++
			if l.now == 0 {
				clear(l.stamp)
				l.now = 1
			}
			for _, bits := range on[:Causation] {
				for _, f := range bits {
					l.stamp[f] = l.now
				}
			}
			// The bubbles of the levels before, expected at this place,
			// as a rule drawn at the gap reads them.
			for _, f := range here[place] {
				l.stamp[f] = l.now
			}
			if place == places-1 {
				for _, f := range b[Causation] {
					l.stamp[f] = l.now
				}
			}
			for bb, held := range lv.clauses {
				if l.holds(held) {
					f := lv.base + uint32(place)*bubbleRoom + uint32(bb)
					b[Causation] = append(b[Causation], f)
					here[place] = append(here[place], lv.base+uint32(places-1)*bubbleRoom+uint32(bb))
				}
			}
		}
	}
	slices.Sort(b[Causation])
	return b
}

// holds says whether every feature of a rule is on, by the stamps of mark.
func (l *Rules) holds(features []uint32) bool {
	for _, f := range features {
		if int(f) >= len(l.stamp) || l.stamp[f] != l.now {
			return false
		}
	}
	return true
}

// Draw ends a level: the bubbles of the clauses that hold a literal are kept in
// the space, and from now on they are bits of causation. A word is kept in the
// bubbles that count for it most.
func (l *Rules) Draw() *Level {
	lv := &Level{Of: map[int32][]int32{}, base: l.sizes.causation() + uint32(len(l.space.Levels))*places*bubbleRoom}
	type seat struct {
		bubble int32
		weight float32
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
			strength := make([]float32, len(lv.Bubbles[b]))
			for i, w := range lv.Bubbles[b] {
				seats[w] = append(seats[w], seat{b, ws[w]})
				strength[i] = ws[w]
			}
			lv.Strength = append(lv.Strength, strength)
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
	l.space.Levels = append(l.space.Levels, lv)
	return lv
}

// top is the words of the n largest weights over nothing.
func top(w []float32, n int) []int32 {
	var out []int32
	for i, x := range w {
		if x > 0 {
			out = append(out, int32(i))
		}
	}
	slices.SortFunc(out, func(a, b int32) int { return cmp.Or(cmp.Compare(w[b], w[a]), cmp.Compare(a, b)) })
	return out[:min(n, len(out))]
}
