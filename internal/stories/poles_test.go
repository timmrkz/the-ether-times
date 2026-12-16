package stories

import (
	"math"
	"testing"
)

// The centre of two points is their mean, of unit length again, and a
// point nearer the centre of yes leans toward it by the difference of
// its cosines with the two centres.
func TestAPointLeansByTheDifferenceOfItsCosinesWithTheTwoCentres(t *testing.T) {
	t.Parallel()
	c := centre([][]float32{{1, 0}, {0, 1}})
	if math.Abs(float64(c[0])-0.7071) > 1e-3 || math.Abs(float64(c[1])-0.7071) > 1e-3 {
		t.Errorf("centre %v, want both 0.7071", c)
	}
	x := examples{task: "Instruct: Sort\nQuery:", yes: []string{"y"}, no: []string{"n1", "n2"}}
	if got := x.texts(); len(got) != 3 || got[0] != "Instruct: Sort\nQuery:y" || got[2] != "Instruct: Sort\nQuery:n2" {
		t.Errorf("texts %q, want yes first, each with the task", got)
	}
	if x.poles([][]float32{{0, 1}}) != nil {
		t.Error("poles of too few points, want none")
	}
	p := x.poles([][]float32{{0, 1}, {1, 0}, {1, 0}})
	if got := p.lean([]float32{0.6, 0.8}); math.Abs(float64(got)-0.2) > 1e-6 {
		t.Errorf("lean %v, want 0.2", got)
	}
}
