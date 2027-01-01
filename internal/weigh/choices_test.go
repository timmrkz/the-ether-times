package weigh

import "testing"

// The one taken each time has more of the first hint, and the second says nothing.
func TestAChoiceTeachesWhatItWasTakenFor(t *testing.T) {
	t.Parallel()
	s := Start{Weights: Weights{Of: []float64{0, 0}}, Spread: []float64{.5, .5}, Pull: 1}
	var made []Choice
	for i := range 30 {
		side := float64(i % 2)
		made = append(made, Choice{Of: [][]float64{{0, side}, {1, 1 - side}, {.2, side}}, Taken: 1})
	}
	// One that took nothing there is left out.
	made = append(made, Choice{Of: [][]float64{{5, 0}}, Taken: 4})
	w := s.LearnChoices(made)
	if w.Of[0] < 2 || w.Of[1] > .5 || w.Of[1] < -.5 {
		t.Fatalf("thirty choices for the first hint teach %v", w.Of)
	}
	chances := w.Chances([][]float64{{1, 0}, {0, 0}})
	if sum := chances[0] + chances[1]; chances[0] < .8 || sum < .999 || sum > 1.001 {
		t.Errorf("the one with the hint has %v", chances)
	}
}

func TestChoicesWithOtherHintsTeachNothing(t *testing.T) {
	t.Parallel()
	s := Start{Weights: Weights{Of: []float64{1}}, Spread: []float64{1}, Pull: 1}
	if w := s.LearnChoices([]Choice{{Of: [][]float64{{1, 2}, {3, 4}}}}); w.Of[0] != 1 {
		t.Errorf("they moved the start to %v", w.Of)
	}
}
