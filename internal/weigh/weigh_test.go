package weigh

import (
	"math"
	"testing"
)

func began() Start {
	return Start{Weights: Weights{Of: []float64{2, 0}, Usual: -1}, Spread: []float64{0.5, 0.5}, Pull: 10}
}

// told is n cases the second hint alone decides, which the start knows nothing
// of.
func told(n int) (cases []Case) {
	for i := range n {
		right := i%2 == 0
		c := Case{Hints: []float64{0.5, 0}, Right: right}
		if right {
			c.Hints[1] = 1
		}
		cases = append(cases, c)
	}
	return cases
}

func TestAHintThatDecidesIsWorthMoreTheMoreCasesShowIt(t *testing.T) {
	few, many := began().Learn(told(6)), began().Learn(told(200))
	if !(few.Of[1] > 0 && many.Of[1] > 2*few.Of[1]) {
		t.Errorf("the hint that decides is worth %.2f after 6 cases and %.2f after 200, from 0", few.Of[1], many.Of[1])
	}
	if yes, no := many.Chance([]float64{0.5, 1}), many.Chance([]float64{0.5, 0}); yes < 0.85 || no > 0.15 {
		t.Errorf("with the hint %.2f, without it %.2f", yes, no)
	}
}

func TestACaseThatCountsForFiveTeachesLikeFive(t *testing.T) {
	five := told(2)
	five = append(five, five[0], five[0], five[0], five[0])
	one := told(2)
	one[0].Counts = 5
	a, b := began().Learn(five), began().Learn(one)
	if math.Abs(a.Of[1]-b.Of[1]) > 1e-9 || math.Abs(a.Usual-b.Usual) > 1e-9 {
		t.Errorf("five cases taught %v, one that counts for five %v", a, b)
	}
}

func TestUsualStaysNearItsStartWhereItIsHeld(t *testing.T) {
	// All but one came out right, though the hints say nothing.
	cases := []Case{{Hints: []float64{0, 0}}}
	for range 9 {
		cases = append(cases, Case{Hints: []float64{0, 0}, Right: true})
	}
	held, free := began(), began()
	held.HoldUsual = true
	if h, f := held.Learn(cases).Usual, free.Learn(cases).Usual; !(h > -1 && h < f) {
		t.Errorf("held Usual went to %.2f and free to %.2f, from -1", h, f)
	}
}

func TestCasesThatTeachNothingLeaveTheStart(t *testing.T) {
	for name, cases := range map[string][]Case{
		"none":         nil,
		"all right":    {{Hints: []float64{1, 1}, Right: true}},
		"other hints":  {{Hints: []float64{1}, Right: true}, {Hints: []float64{1}}},
		"not a number": {{Hints: []float64{math.NaN(), 1}, Right: true}, {Hints: []float64{0, 1}}},
		"without end":  {{Hints: []float64{math.Inf(1), 1}, Right: true}, {Hints: []float64{0, 1}}},
	} {
		got := began().Learn(cases)
		if got.Of[0] != 2 || got.Of[1] != 0 || got.Usual != -1 {
			t.Errorf("%s: the weights went to %v", name, got)
		}
	}
}
