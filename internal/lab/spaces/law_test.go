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
		{at(0.5), false},
		{at(0.4), false},
		// It stands still after three windows, and grows.
		{noisy(0.399, 0.05), true},
		{at(0.3), false},
		// Standing still again before its pace is no reason yet.
		{noisy(0.299, 0.05), false},
		{noisy(0.3, 0.05), true},
		{noisy(0.3, 0.06), false},
		{noisy(0.3, 0.05), false},
		// Three windows on it stands where it stood, so it stops.
		{noisy(0.3, 0.06), false},
		{at(0.2), false},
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
