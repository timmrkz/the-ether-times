// Package rules holds the learners of the rules of a space of the memory. Each
// is shown what the graph says of a node and a bubble and answers whether the
// node belongs there, and asking corrects it. They learn nothing of the text
// poured in, only how the graph should be shaped. The Tsetlin Machine, a small
// network and counting learn the same rule, so they can be held against each
// other.
package rules

import "ethertimes/internal/lab/graph"

// levels is how many steps each share of the graph is cut into where a
// learner reads it as yes or no.
const levels = 8

// level is the step a share falls in, from 0 to levels-1.
func level(v float32) int { return min(levels-1, max(0, int(v*levels))) }

// shares are what the graph says, each a share from 0 to 1.
func shares(f graph.Belongs) [5]float32 {
	in := float32(0)
	if f.In {
		in = 1
	}
	return [5]float32{f.Tie, f.Back, f.Members, f.Overlap, in}
}

// Counting counts, for what the graph says cut into steps, how often the answer
// was yes. It is the floor the others have to rise above.
type Counting struct {
	yes, all map[[5]int]float64
}

// NewCounting is counting that has seen nothing.
func NewCounting() *Counting {
	return &Counting{yes: map[[5]int]float64{}, all: map[[5]int]float64{}}
}

func key(f graph.Belongs) [5]int {
	var k [5]int
	for i, v := range shares(f) {
		k[i] = level(v)
	}
	return k
}

// Holds is how often the answer was yes, one yes and one no counted before
// any were seen.
func (c *Counting) Holds(f graph.Belongs) float64 {
	k := key(f)
	return (c.yes[k] + 1) / (c.all[k] + 2)
}

// Correct counts the answer.
func (c *Counting) Correct(f graph.Belongs, yes bool) {
	k := key(f)
	c.all[k]++
	if yes {
		c.yes[k]++
	}
}
