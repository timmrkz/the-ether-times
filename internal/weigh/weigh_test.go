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

// Far from where it began, Usual comes to rest where the cases and the hold pull on it
// alike: for 9 right of 10, from -8 and held by 0.1, at 1.9471, worked out without this code.
func TestUsualComesToRestBetweenItsStartAndTheCases(t *testing.T) {
	cases := []Case{{Hints: []float64{0}}}
	for range 9 {
		cases = append(cases, Case{Hints: []float64{0}, Right: true})
	}
	held := Start{Weights: Weights{Of: []float64{0}, Usual: -8}, Spread: []float64{0.5}, Pull: 0.1, HoldUsual: true}
	if got := held.Learn(cases).Usual; math.Abs(got-1.9471) > 1e-3 {
		t.Errorf("held Usual came to rest at %.4f, want 1.9471", got)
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

// The good cases a Mac shows are few among the bad, like the pages that pay off
// among those research could open. Learned from 15 good cases in 2015, a case just
// like the good ones was said to come out right once in ten million, issue 794:
// each step of the learning went past the answer, and the next one farther.
func TestRareGoodCasesTeachWhatMakesThemGood(t *testing.T) {
	for name, c := range map[string]struct {
		bad, good  int
		like, lone []float64
		// over is the least chance of a case like the good ones, and under the
		// most of one like the bad.
		over, under float64
	}{
		"few of many":             {bad: 2000, good: 15, like: []float64{0, 1}, lone: []float64{1, 0}, over: 0.4, under: 0.01},
		"what it began with errs": {bad: 2000, good: 15, like: []float64{-3, 1}, lone: []float64{3, 0}, over: 0.4, under: 0.01},
		"the bad ones are rare":   {bad: 15, good: 2000, like: []float64{0, 1}, lone: []float64{1, 0}, over: 0.99, under: 0.7},
	} {
		var cases []Case
		for range c.bad {
			cases = append(cases, Case{Hints: c.lone})
		}
		for range c.good {
			cases = append(cases, Case{Hints: c.like, Right: true})
		}
		for _, hold := range []bool{false, true} {
			from := began()
			from.HoldUsual = hold
			got := from.Learn(cases)
			if good, bad := got.Chance(c.like), got.Chance(c.lone); !(good > c.over && bad < c.under) {
				t.Errorf("%s, Usual held %v: one like the good cases comes out right with a chance of %.7f, want over %v, one like the bad with %.7f, want under %v", name, hold, good, c.over, bad, c.under)
			}
		}
	}
}
