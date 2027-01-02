package spaces

import "testing"

// The law grows where the ranks stand still, waits after a growth as long as
// the learner took before, and stops once a growth brought nothing. A fall
// smaller than luck gives is standing still.
func TestALearnerGrowsWhereItStandsStill(t *testing.T) {
	t.Parallel()
	// at are ranks over 100 gaps, each gap's own rank a little apart from
	// the others, so the test has a spread to go by.
	at := func(level float64) []float64 {
		out := make([]float64, 100)
		for i := range out {
			out[i] = level + float64(i%10)/100
		}
		return out
	}
	// noisy moves every other gap up and the rest down, by more than level
	// moves all of them.
	noisy := func(level, by float64) []float64 {
		out := at(level)
		for i := range out {
			if i%2 == 0 {
				out[i] += by
			} else {
				out[i] -= by
			}
		}
		return out
	}
	steps := []struct {
		ranks []float64
		grow  bool
	}{
		// A steady fall is no reason to grow.
		{at(0.5), false},
		{at(0.45), false},
		{at(0.4), false},
		{at(0.35), false},
		{at(0.3), false},
		// Here the fall slowed, and it grows.
		{noisy(0.3, 0.05), true},
		// After a growth nothing is judged before its pace, six windows.
		{at(0.25), false},
		{at(0.2), false},
		{at(0.15), false},
		{at(0.1), false},
		{at(0.05), false},
		// It slowed again and stands lower than before it grew: it grows.
		{noisy(0.05, 0.05), true},
		{noisy(0.05, 0.06), false},
		{noisy(0.05, 0.05), false},
		{noisy(0.05, 0.06), false},
		{noisy(0.05, 0.05), false},
		{noisy(0.05, 0.06), false},
		// Six windows on it has not fallen at all, so it stops.
		{noisy(0.05, 0.05), false},
		{at(0.01), false},
	}
	var g grower
	for i, s := range steps {
		if got := g.tick(s.ranks); got != s.grow {
			t.Errorf("step %d: grow %v, not %v", i, got, s.grow)
		}
	}
	if !g.stopped {
		t.Errorf("a growth that brought nothing did not stop it")
	}
}
