package tsetlin

import (
	"math"
	"math/rand/v2"
	"slices"
)

// Pool is the clauses of the coalesced Tsetlin Machine of arXiv 2108.07594, in
// the sparse form of arXiv 2405.02375, for inputs of many features of which few
// are on, and many answers. All answers share the clauses, and each clause has
// a weight for each answer: its sign says whether the clause votes for the
// answer or against it, its size how much. A clause keeps an automaton only for
// the literals it took up, a literal being a feature that is on, never its
// negation, as in the sparse machine.
//
// Literals are taken up the sparse machine's way. Type Ia feedback puts the
// features that were on and that the clause lacks into the answer's active
// literals, a short list of features seen with that answer. Type II feedback
// moves those of them that are off into the clause, so it no longer fires
// where it should not. A literal whose automaton falls under Drop is let go.
type Pool struct {
	set     PoolSettings
	clauses []sparse
	// weight[j][a] is what clause j counts for answer a.
	weight [][]float32
	// active[a] are the active literals of answer a.
	active [][]uint32
	fired  []bool
	// heard says of each clause whether it fired while learning since the
	// last Renew.
	heard []bool
	// firing are the clauses that fired, and sum is room to add their votes.
	firing []int32
	sum    []float32
	seen   []uint32
	stamp  []uint32
	now    uint32
	r      *rand.Rand
}

// PoolSettings are those of the papers: the clauses, the margin T, the
// specificity s and the states on a side, and of the sparse machine the state
// under which a literal is let go, the most literals a clause holds and the
// room of each answer's active literals.
type PoolSettings struct {
	Clauses, Answers, Features int
	T                          int
	S                          float64
	States                     int
	Drop, MostLiterals, Active int
	// Uniform starts the weights anywhere from -1 to 1, as the machine taught
	// by a loss starts them, and not at -1 or 1.
	Uniform bool
}

// sparse is a clause of the sparse machine: the features it took up and the
// state of each one's automaton.
type sparse struct {
	features []uint32
	states   []automaton
}

// NewPool is a pool whose clauses hold nothing, and whose weights start at one,
// for or against each answer at random, as the coalesced machine's code
// starts them.
func NewPool(set PoolSettings, r *rand.Rand) *Pool {
	p := &Pool{set: set, sum: make([]float32, set.Answers), stamp: make([]uint32, set.Features), r: r}
	p.active = make([][]uint32, set.Answers)
	p.Grow(set.Clauses)
	return p
}

// Grow adds n clauses that hold nothing, with their weights started as the
// first ones were. What the others learned stays as it is.
func (p *Pool) Grow(n int) {
	for range n {
		w := make([]float32, p.set.Answers)
		p.start(w)
		p.weight = append(p.weight, w)
		p.clauses = append(p.clauses, sparse{})
		p.fired = append(p.fired, false)
		p.heard = append(p.heard, false)
	}
	p.set.Clauses = len(p.clauses)
}

// start gives the weights of a new clause: one, for or against each answer at
// random, or anywhere from -1 to 1 with Uniform.
func (p *Pool) start(w []float32) {
	for a := range w {
		if p.set.Uniform {
			w[a] = float32(2*p.r.Float64() - 1)
		} else {
			w[a] = float32(1 - 2*p.r.IntN(2))
		}
	}
}

// Renew lets every clause that holds a literal and did not fire once while
// learning since the last Renew start again: it holds nothing, and its weights
// start as a new clause's do, so it is used again for something else. It says
// how many started again.
func (p *Pool) Renew() int {
	n := 0
	for j := range p.clauses {
		if !p.heard[j] && len(p.clauses[j].features) > 0 {
			p.clauses[j] = sparse{}
			p.start(p.weight[j])
			n++
		}
		p.heard[j] = false
	}
	return n
}

// See takes the features that are on and tells which clauses fire on them.
// While learning an empty clause fires, and while guessing it does not.
func (p *Pool) See(on []uint32, learning bool) {
	// The clauses take up features in the order they come, so they come shuffled.
	p.now++
	if p.now == 0 {
		clear(p.stamp)
		p.now = 1
	}
	p.seen = on
	for _, f := range on {
		p.stamp[f] = p.now
	}
	p.firing = p.firing[:0]
	for j := range p.clauses {
		p.fired[j] = p.fires(&p.clauses[j], learning)
		if p.fired[j] {
			p.firing = append(p.firing, int32(j))
			if learning {
				p.heard[j] = true
			}
		}
	}
}

func (p *Pool) on(f uint32) bool { return p.stamp[f] == p.now }

func (p *Pool) fires(c *sparse, learning bool) bool {
	held := false
	for i, f := range c.features {
		if c.states[i].holds(p.set.States) {
			held = true
			if !p.on(f) {
				return false
			}
		}
	}
	return held || learning
}

// Sum is what the clauses that fired count for answer a.
func (p *Pool) Sum(a int) float64 {
	v := 0.0
	for _, j := range p.firing {
		v += float64(p.weight[j][a])
	}
	return v
}

// Scores adds what the clauses that fired count for every answer.
func (p *Pool) Scores(scores []float32) {
	sum := p.sum[:len(scores)]
	clear(sum)
	for _, j := range p.firing {
		for a, w := range p.weight[j] {
			sum[a] += w
		}
	}
	for a, v := range sum {
		scores[a] += v
	}
}

// Teach gives each clause, with the chance given, the feedback of the
// coalesced machine for answer a, which is right here or, when yes is false,
// wrong. A clause that votes for the answer where it is right, or against it
// where it is wrong, gets Type I feedback, and the other clauses Type II. A
// clause that fired moves its weight away from nothing after Type I and
// towards it after Type II, so one that keeps being wrong changes sides.
//
// The features on that a clause which fired lacks go into the answer's active
// literals after Type I feedback. Those lists are the answer's and not the
// clause's, so they are put there once for all the clauses.
func (p *Pool) Teach(a int, yes bool, chance float64) {
	noticed := false
	for j := p.skip(-1, chance); j < len(p.clauses); j = p.skip(j, chance) {
		w := &p.weight[j][a]
		votesFor := *w >= 0
		fired := p.fired[j]
		if votesFor == yes {
			p.recognise(j, fired)
			if fired && yes && !noticed {
				p.notice(a)
				noticed = true
			}
			if fired {
				if votesFor {
					*w++
				} else {
					*w--
				}
			}
		} else if fired {
			p.reject(j, a)
			if votesFor {
				*w--
			} else {
				*w++
			}
		}
	}
}

// skip is the next clause after j that gets feedback, when each gets it with
// the chance given, drawn once for the clauses it passes over rather than once
// for each, which is the same chance.
func (p *Pool) skip(j int, chance float64) int {
	switch {
	case chance >= 1:
		return j + 1
	case chance <= 0:
		return len(p.clauses)
	}
	gap := math.Floor(math.Log(1-p.r.Float64()) / math.Log(1-chance))
	return j + 1 + int(min(gap, float64(len(p.clauses))))
}

// recognise is Type I feedback. A clause that fired holds what is on here more
// surely with chance (s-1)/s, as in the paper of 2018, takes up what is
// on that it lacks, and holds what is off less surely with chance 1/s. One
// that did not fire forgets a little of all it
// holds, with chance 1/s each.
func (p *Pool) recognise(j int, fired bool) {
	c := &p.clauses[j]
	low := 1 / p.set.S
	for i, f := range c.features {
		switch {
		case fired && p.on(f):
			// A literal on the edge comes in only while the clause has
			// room, as the papers' largest number of included literals.
			held := c.states[i].holds(p.set.States)
			if p.r.Float64() < 1-low && (held || p.held(c) < p.set.MostLiterals) {
				c.states[i].up(p.set.States)
			}
		case p.r.Float64() < low:
			c.states[i].down(p.set.States)
		}
	}
	p.drop(c)
	if !fired {
		return
	}
	// In the machine of 2018 every literal has an automaton, and one that was
	// never moved waits on the edge. Type I moves the literals that are on and
	// on the edge into the clause, so here they are taken up on the edge and
	// moved, as many as the clause has room for.
	for _, f := range p.seen {
		if p.held(c) >= p.set.MostLiterals {
			break
		}
		if !slices.Contains(c.features, f) && p.r.Float64() < 1-low {
			s := automaton(p.set.States)
			s.up(p.set.States)
			p.add(c, f, s)
		}
	}
}

// held is how many literals c holds. Only those count against MostLiterals, as
// the papers' largest number of included literals.
func (p *Pool) held(c *sparse) int {
	n := 0
	for _, s := range c.states {
		if s.holds(p.set.States) {
			n++
		}
	}
	return n
}

// add gives c an automaton for the feature f. A clause keeps automata for
// twice as many literals as it may hold, and once that is full the one furthest
// from being held makes room, as a literal absorbed into leaving out would.
func (p *Pool) add(c *sparse, f uint32, s automaton) {
	if len(c.features) < 2*p.set.MostLiterals {
		c.features, c.states = append(c.features, f), append(c.states, s)
		return
	}
	low := 0
	for i, x := range c.states {
		if x < c.states[low] {
			low = i
		}
	}
	if c.states[low] < s {
		c.features[low], c.states[low] = f, s
	}
}

// reject is Type II feedback for a clause that fired and should not have: each
// literal it left out that is off here moves towards being held, and the
// answer's active literals that are off here come in, up to its room.
func (p *Pool) reject(j, a int) {
	c := &p.clauses[j]
	for i, f := range c.features {
		if !p.on(f) && !c.states[i].holds(p.set.States) && p.held(c) < p.set.MostLiterals {
			c.states[i].up(p.set.States)
		}
	}
	for _, f := range p.active[a] {
		if p.held(c) >= p.set.MostLiterals {
			break
		}
		if !p.on(f) && !slices.Contains(c.features, f) {
			s := automaton(p.set.States)
			s.up(p.set.States)
			p.add(c, f, s)
		}
	}
}

// drop lets go of the literals whose automaton fell under Drop.
func (p *Pool) drop(c *sparse) {
	k := 0
	for i := range c.features {
		if int(c.states[i]) >= p.set.Drop {
			c.features[k], c.states[k] = c.features[i], c.states[i]
			k++
		}
	}
	c.features, c.states = c.features[:k], c.states[:k]
}

// notice puts the features that are on into the active literals of answer a.
// Once they are full, one at random makes room, as in the sparse machine's
// dynamic mode.
func (p *Pool) notice(a int) {
	for _, f := range p.seen {
		if slices.Contains(p.active[a], f) {
			continue
		}
		if len(p.active[a]) < p.set.Active {
			p.active[a] = append(p.active[a], f)
		} else {
			p.active[a][p.r.IntN(len(p.active[a]))] = f
		}
	}
}

// Held is the features clause j holds, and Weights what it counts for each
// answer.
func (p *Pool) Held(j int) []uint32 {
	var out []uint32
	for i, f := range p.clauses[j].features {
		if p.clauses[j].states[i].holds(p.set.States) {
			out = append(out, f)
		}
	}
	return out
}

// Weights are what clause j counts for each answer, not to be changed.
func (p *Pool) Weights(j int) []float32 {
	return p.weight[j]
}

// Clauses is how many clauses the pool has.
func (p *Pool) Clauses() int { return len(p.clauses) }

// PoolState is all a pool learned, to be kept and taken up again.
type PoolState struct {
	Set      PoolSettings
	Features [][]uint32
	States   [][]int16
	Weight   [][]float32
	Active   [][]uint32
	Heard    []bool
}

// State is what p learned.
func (p *Pool) State() PoolState {
	st := PoolState{Set: p.set, Weight: p.weight, Active: p.active, Heard: p.heard}
	for _, c := range p.clauses {
		states := make([]int16, len(c.states))
		for i, s := range c.states {
			states[i] = int16(s)
		}
		st.Features, st.States = append(st.Features, c.features), append(st.States, states)
	}
	return st
}

// Restore is the pool that learned st, drawing its chance from r.
func Restore(st PoolState, r *rand.Rand) *Pool {
	set := st.Set
	n := set.Clauses
	set.Clauses = 0
	p := NewPool(set, r)
	p.set.Clauses = n
	p.weight, p.active = st.Weight, st.Active
	p.clauses, p.fired, p.heard = make([]sparse, n), make([]bool, n), make([]bool, n)
	if len(st.Heard) == n {
		copy(p.heard, st.Heard)
	}
	for j := range p.clauses {
		states := make([]automaton, len(st.States[j]))
		for i, s := range st.States[j] {
			states[i] = automaton(s)
		}
		p.clauses[j] = sparse{features: st.Features[j], states: states}
	}
	if len(p.active) < set.Answers {
		p.active = append(p.active, make([][]uint32, set.Answers-len(p.active))...)
	}
	return p
}
