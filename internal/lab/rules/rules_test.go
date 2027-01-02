package rules

import (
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
