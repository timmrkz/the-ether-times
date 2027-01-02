package rules

import (
	"math/rand/v2"
	"testing"

	"ethertimes/internal/lab/graph"
)

// Counting says yes where yes was counted.
func TestCountingSaysWhatItCounted(t *testing.T) {
	t.Parallel()
	c := NewCounting()
	tied, loose := graph.Belongs{Tie: .9}, graph.Belongs{Tie: .05}
	for range 10 {
		c.Correct(tied, true)
		c.Correct(loose, false)
	}
	if c.Holds(tied) < .5 || c.Holds(loose) > .5 {
		t.Errorf("tied %.2f, loose %.2f", c.Holds(tied), c.Holds(loose))
	}
}

// Each learner learns a rule of two shares together: a node belongs where it
// is tied both ways, and not where it is tied one way alone.
func TestEveryLearnerLearnsTwoSharesTogether(t *testing.T) {
	t.Parallel()
	for name, l := range map[string]graph.Rule{"Tsetlin": NewTsetlin(1), "network": NewNetwork(1)} {
		r := rand.New(rand.NewPCG(3, 4))
		draw := func() (graph.Belongs, bool) {
			f := graph.Belongs{Tie: r.Float32(), Back: r.Float32(), Members: r.Float32()}
			return f, f.Tie > .5 && f.Back > .5
		}
		for range 20000 {
			f, yes := draw()
			l.Correct(f, yes)
		}
		right := 0
		for range 1000 {
			f, yes := draw()
			if (l.Holds(f) >= .5) == yes {
				right++
			}
		}
		if right < 900 {
			t.Errorf("%s is right %d times of 1000", name, right)
		}
	}
}
