package rules

import (
	"math/rand/v2"
	"testing"

	"ethertimes/internal/lab/space"
)

// Counting says yes where yes was counted.
func TestCountingSaysWhatItCounted(t *testing.T) {
	t.Parallel()
	c := NewCounting()
	tied, loose := space.Shown{Tie: .9}, space.Shown{Tie: .05}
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
	for name, l := range map[string]space.Rule{"Tsetlin": NewTsetlin(1), "network": NewNetwork(1)} {
		r := rand.New(rand.NewPCG(3, 4))
		draw := func() (space.Shown, bool) {
			f := space.Shown{Tie: r.Float32(), Back: r.Float32(), Share: r.Float32()}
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
