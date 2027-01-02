// Package weigh learns what each of a few hints is worth from cases whose
// outcome is known: which page pays off, which two posts tell one event. It is
// a logistic regression held to the weights it started with, a few numbers and
// no model that runs, so learning takes no memory of the Mac and no wait.
//
// It knows nothing of what the hints are. Who gives them says so, and a
// Trial says when what was learned is used in place of what it began with.
package weigh

import (
	"math"
	"slices"
)

// Case is one that was decided: what was known of it before, each hint a
// number, and how it came out. Counts is how many cases it stands for, since
// what the user says teaches more than what the language model says, and 0
// counts as 1.
type Case struct {
	Hints  []float64
	Right  bool
	Counts float64
}

func (c Case) counts() float64 {
	if c.Counts == 0 {
		return 1
	}
	return c.Counts
}

// Weights is what each hint is worth, and Usual how likely a case is whose
// hints say nothing, on the logistic scale.
type Weights struct {
	Of    []float64 `json:"of"`
	Usual float64   `json:"usual"`
}

// Sum is how much speaks for a case with these hints, Usual left out: the more,
// the likelier. A hint without a weight counts for nothing.
func (w Weights) Sum(hints []float64) float64 {
	sum := 0.0
	for i := range min(len(w.Of), len(hints)) {
		sum += w.Of[i] * hints[i]
	}
	return sum
}

// Chance is how likely a case with these hints comes out right, from 0 to 1.
func (w Weights) Chance(hints []float64) float64 { return Logistic(w.Sum(hints) + w.Usual) }

// Logistic turns a sum that speaks for something into its chance.
func Logistic(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// Start is what learning begins with and is held to. Spread is how far each
// hint lies apart from case to case, so Pull, in cases, holds each weight alike:
// a few cases move them little and many as far as they show. HoldUsual holds
// Usual the same way, for hints whose start was fitted with it. Without it
// Usual goes where the cases put it.
type Start struct {
	Weights   Weights
	Spread    []float64
	Pull      float64
	HoldUsual bool
}

// steps is how many of Newton's steps are taken at most, and halvings how often one
// that makes it worse is cut in half before it is the last. Far from the answer a step
// goes past it, and the next one farther: 15 good cases in 2015 came out upside down,
// issue 794. A step that gains less than least of what is missed is the last, since the
// weights have stopped moving by then.
const (
	steps    = 50
	halvings = 20
	least    = 1e-13
)

// Learn is the weights the cases teach. Without a case that came out right and
// one that did not, or with hints no number can hold, they are the ones it
// starts with.
func (s Start) Learn(cases []Case) Weights {
	n := len(s.Weights.Of)
	right, all, mean := 0.0, 0.0, 0.0
	for _, c := range cases {
		if len(c.Hints) != n {
			return s.Weights
		}
		all += c.counts()
		mean += c.counts() * s.Weights.Sum(c.Hints)
		if c.Right {
			right += c.counts()
		}
	}
	if right == 0 || right == all {
		return s.Weights
	}
	w := Weights{Of: append([]float64(nil), s.Weights.Of...), Usual: s.Weights.Usual}
	if !s.HoldUsual {
		// It orders nothing, and says how likely a case is.
		w.Usual = math.Log(right/(all-right)) - mean/all
	}
	slope, curve := make([]float64, n+1), make([][]float64, n+1)
	for i := range curve {
		curve[i] = make([]float64, n+1)
	}
	x := make([]float64, n+1)
	x[n] = 1
	miss := s.miss(w, cases)
	for range steps {
		for i := range curve {
			slope[i] = 0
			clear(curve[i])
		}
		for i := range n {
			hold := s.Pull * s.Spread[i] * s.Spread[i]
			slope[i], curve[i][i] = hold*(w.Of[i]-s.Weights.Of[i]), hold
		}
		curve[n][n] = 1e-6
		if s.HoldUsual {
			slope[n], curve[n][n] = s.Pull*(w.Usual-s.Weights.Usual)/4, s.Pull/4
		}
		for _, c := range cases {
			copy(x, c.Hints)
			chance := w.Chance(c.Hints)
			off := chance
			if c.Right {
				off--
			}
			for i := range x {
				slope[i] += c.counts() * off * x[i]
				for j := range x {
					curve[i][j] += c.counts() * chance * (1 - chance) * x[i] * x[j]
				}
			}
		}
		if !solve(curve, slope) {
			return s.Weights
		}
		next, missed, better := s.step(w, slope, miss, cases)
		gained := miss - missed
		w, miss = next, missed
		if !better || gained <= least*miss {
			break
		}
	}
	return w
}

// step is w less the step down, or as much of it as misses less than miss, and what
// that misses. It is false where no part of it does: then w is as good as it gets.
func (s Start) step(w Weights, down []float64, miss float64, cases []Case) (Weights, float64, bool) {
	part := 1.0
	for range halvings {
		next := Weights{Of: slices.Clone(w.Of), Usual: w.Usual - part*down[len(w.Of)]}
		for i := range next.Of {
			next.Of[i] -= part * down[i]
		}
		if missed := s.miss(next, cases); missed < miss {
			return next, missed, true
		}
		part /= 2
	}
	return w, miss, false
}

// miss is what learning makes small: how far w is from how the cases came out, and
// from where it started.
func (s Start) miss(w Weights, cases []Case) float64 {
	sum := 0.0
	for i, of := range w.Of {
		off := s.Spread[i] * (of - s.Weights.Of[i])
		sum += s.Pull * off * off / 2
	}
	if s.HoldUsual {
		off := w.Usual - s.Weights.Usual
		sum += s.Pull * off * off / 8
	}
	for _, c := range cases {
		against := w.Sum(c.Hints) + w.Usual
		if c.Right {
			against = -against
		}
		// The logarithm of 1+e^against, which a large one would overflow.
		sum += c.counts() * (max(against, 0) + math.Log1p(math.Exp(-math.Abs(against))))
	}
	return sum
}

// solve puts x of a*x = b into b by elimination, and says false where there is
// none a number can hold. a is used up.
func solve(a [][]float64, b []float64) bool {
	for i := range a {
		if !(a[i][i] > 1e-12) {
			return false
		}
		for j := i + 1; j < len(a); j++ {
			f := a[j][i] / a[i][i]
			for k := i; k < len(a); k++ {
				a[j][k] -= f * a[i][k]
			}
			b[j] -= f * b[i]
		}
	}
	for i := len(a) - 1; i >= 0; i-- {
		for k := i + 1; k < len(a); k++ {
			b[i] -= a[i][k] * b[k]
		}
		b[i] /= a[i][i]
		if math.IsNaN(b[i]) || math.IsInf(b[i], 0) {
			return false
		}
	}
	return true
}
