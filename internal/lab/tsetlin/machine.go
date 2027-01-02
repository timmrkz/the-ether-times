package tsetlin

import "math/rand/v2"

// Settings are the paper's: how many clauses, the margin T, the specificity s
// and how many states each automaton has on a side.
type Settings struct {
	Clauses  int
	T        int
	S        float64
	States   int
	Features int
}

// Machine learns one yes or no. The even clauses vote for yes, the odd ones
// against.
type Machine struct {
	set     Settings
	clauses []*clause
	r       *rand.Rand
}

// New is a machine whose automata all start on the edge.
func New(set Settings, r *rand.Rand) *Machine {
	m := &Machine{set: set, r: r}
	for range set.Clauses {
		m.clauses = append(m.clauses, newClause(set.Features, set.States))
	}
	return m
}

// Vote is how many clauses for yes fire on x, less how many against.
func (m *Machine) Vote(x Bits) int { return m.vote(x, false, nil) }

func (m *Machine) vote(x Bits, learning bool, fired []bool) int {
	v := 0
	for j, c := range m.clauses {
		f := c.fires(x, learning)
		if fired != nil {
			fired[j] = f
		}
		if f {
			if j%2 == 0 {
				v++
			} else {
				v--
			}
		}
	}
	return v
}

// Learn teaches the machine that the answer for x is yes.
func (m *Machine) Learn(x Bits, yes bool) {
	fired := make([]bool, len(m.clauses))
	t := m.set.T
	v := min(t, max(-t, m.vote(x, true, fired)))
	// The closer the vote is to the margin on the right side, the less
	// feedback there is.
	chance := float64(t-v) / float64(2*t)
	if !yes {
		chance = float64(t+v) / float64(2*t)
	}
	for j, c := range m.clauses {
		if m.r.Float64() >= chance {
			continue
		}
		if (j%2 == 0) == yes {
			c.reward(x, fired[j], m.set.S, m.set.States, m.r)
		} else {
			c.punish(x, fired[j], m.set.States)
		}
	}
}

// Empty is how many clauses hold no literal, and how many literals all of them
// hold together.
func (m *Machine) Empty() (clauses, literals int) {
	for _, c := range m.clauses {
		if c.holding == 0 {
			clauses++
		}
		literals += c.holding
	}
	return clauses, literals
}

// Classes is the paper's machine for several answers: a Machine for each, and
// the answer is the one whose machine votes most. Learning an answer teaches
// its machine yes and one other, drawn at random, no.
type Classes struct {
	machines []*Machine
	r        *rand.Rand
}

// NewClasses is a machine for each of n answers.
func NewClasses(n int, set Settings, r *rand.Rand) *Classes {
	c := &Classes{r: r}
	for range n {
		c.machines = append(c.machines, New(set, r))
	}
	return c
}

// Learn teaches that the answer for x is truth.
func (c *Classes) Learn(x Bits, truth int) {
	c.machines[truth].Learn(x, true)
	other := c.r.IntN(len(c.machines) - 1)
	if other >= truth {
		other++
	}
	c.machines[other].Learn(x, false)
}

// Votes are the votes of every answer's machine.
func (c *Classes) Votes(x Bits) []int {
	out := make([]int, len(c.machines))
	for i, m := range c.machines {
		out[i] = m.Vote(x)
	}
	return out
}
