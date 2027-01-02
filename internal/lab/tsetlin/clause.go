package tsetlin

import "math/rand/v2"

// clause is a conjunction of literals. plain[i] decides whether it holds the
// feature i, negated[i] whether it holds its negation. has and hasNot are the
// same decisions packed, so a clause is tried on an input a word at a time.
type clause struct {
	plain, negated []automaton
	has, hasNot    Bits
	holding        int
}

func newClause(features, states int) *clause {
	c := &clause{plain: make([]automaton, features), negated: make([]automaton, features), has: NewBits(features), hasNot: NewBits(features)}
	// Every automaton starts on the edge, leaving its literal out, as getlin
	// and the paper's code start them.
	for i := range c.plain {
		c.plain[i], c.negated[i] = automaton(states), automaton(states)
	}
	return c
}

// fires says whether every literal the clause holds is true of x. An empty
// clause fires while learning and never while guessing.
func (c *clause) fires(x Bits, learning bool) bool {
	if c.holding == 0 {
		return learning
	}
	for w := range x {
		if c.has[w]&^x[w] != 0 || c.hasNot[w]&x[w] != 0 {
			return false
		}
	}
	return true
}

// turn keeps the packed form up to date after the automaton of a literal
// crossed over.
func (c *clause) turn(set Bits, i int, held bool) {
	if held {
		set[i/64] |= 1 << (i % 64)
		c.holding++
	} else {
		set[i/64] &^= 1 << (i % 64)
		c.holding--
	}
}

// reward is Type I feedback, for a clause that should have fired. If it fired,
// each literal that is true moves towards being held with chance (s-1)/s, and
// each that is false away with chance 1/s. If it did not, every literal moves
// away with chance 1/s, so what the clause does not need is forgotten.
func (c *clause) reward(x Bits, fired bool, s float64, states int, r *rand.Rand) {
	low := 1 / s
	for i := range c.plain {
		on := x.Has(i)
		if fired && on {
			if r.Float64() < 1-low && c.plain[i].up(states) {
				c.turn(c.has, i, true)
			}
		} else if r.Float64() < low && c.plain[i].down(states) {
			c.turn(c.has, i, false)
		}
		if fired && !on {
			if r.Float64() < 1-low && c.negated[i].up(states) {
				c.turn(c.hasNot, i, true)
			}
		} else if r.Float64() < low && c.negated[i].down(states) {
			c.turn(c.hasNot, i, false)
		}
	}
}

// punish is Type II feedback, for a clause that fired and should not have:
// each literal that is false here and left out moves towards being held, so
// the clause comes to hold one that rules this input out.
func (c *clause) punish(x Bits, fired bool, states int) {
	if !fired {
		return
	}
	for i := range c.plain {
		if x.Has(i) {
			if !c.negated[i].holds(states) && c.negated[i].up(states) {
				c.turn(c.hasNot, i, true)
			}
		} else if !c.plain[i].holds(states) && c.plain[i].up(states) {
			c.turn(c.has, i, true)
		}
	}
}
