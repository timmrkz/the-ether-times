// Package rules holds the learners of the rules of a space of the memory. Each
// is shown what the space says of a connection or of a node and a bubble, and
// answers whether the connection grows or the node belongs there, and the
// truth corrects it. Every space has one of its own. They learn nothing of the text
// poured in, only how the space should be shaped. The Tsetlin Machine, a small
// network and counting learn the same rule, so they can be held against each
// other.
package rules

import "ethertimes/internal/lab/space"

// levels is how many steps each share of the graph is cut into where a
// learner reads it as yes or no.
const levels = 8

// level is the step a share falls in, from 0 to levels-1.
func level(v float32) int { return min(levels-1, max(0, int(v*levels))) }

// Counting counts, for what the space says cut into steps, how often the answer
// was yes. It is the floor the others have to rise above.
type Counting struct {
	yes, all map[[shared]int]float64
}

// NewCounting is counting that has seen nothing.
func NewCounting() *Counting {
	return &Counting{yes: map[[shared]int]float64{}, all: map[[shared]int]float64{}}
}

func key(f space.Shown) [shared]int {
	var k [shared]int
	for i, v := range f.Shares() {
		k[i] = level(v)
	}
	return k
}

// Holds is how often the answer was yes, one yes and one no counted before
// any were seen.
func (c *Counting) Holds(f space.Shown) float64 {
	k := key(f)
	return (c.yes[k] + 1) / (c.all[k] + 2)
}

// Correct counts the answer.
func (c *Counting) Correct(f space.Shown, yes bool) {
	k := key(f)
	c.all[k]++
	if yes {
		c.yes[k]++
	}
}
