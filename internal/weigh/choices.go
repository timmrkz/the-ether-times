package weigh

import "math"

// Choice is one of several that was taken over the others: what was known of each, its hints, and
// which it was. Counts is as in Case.
type Choice struct {
	Of     [][]float64
	Taken  int
	Counts float64
}

// Chances is how likely each of a choice's options is to be the one, by w. Usual says nothing
// here, since it speaks for all alike.
func (w Weights) Chances(of [][]float64) []float64 {
	out, most := make([]float64, len(of)), math.Inf(-1)
	for i, h := range of {
		out[i] = w.Sum(h)
		most = max(most, out[i])
	}
	all := 0.0
	for i := range out {
		out[i] = math.Exp(out[i] - most)
		all += out[i]
	}
	for i := range out {
		out[i] /= all
	}
	return out
}

// LearnChoices is the weights the choices teach, held to the start as Learn holds them.
func (s Start) LearnChoices(choices []Choice) Weights {
	n := len(s.Weights.Of)
	w := Weights{Of: append([]float64(nil), s.Weights.Of...), Usual: s.Weights.Usual}
	slope, curve, mean := make([]float64, n), make([][]float64, n), make([]float64, n)
	for i := range curve {
		curve[i] = make([]float64, n)
	}
	for range steps {
		for i := range n {
			hold := s.Pull * s.Spread[i] * s.Spread[i]
			clear(curve[i])
			slope[i], curve[i][i] = hold*(w.Of[i]-s.Weights.Of[i]), hold+1e-9
		}
		for _, c := range choices {
			if c.Taken < 0 || c.Taken >= len(c.Of) {
				continue
			}
			counts := Case{Counts: c.Counts}.counts()
			clear(mean)
			chances := w.Chances(c.Of)
			for o, h := range c.Of {
				if len(h) != n {
					return s.Weights
				}
				for i, x := range h {
					mean[i] += chances[o] * x
				}
			}
			for o, h := range c.Of {
				if chances[o] < 1e-7 {
					continue
				}
				for i := range h {
					d := counts * chances[o] * (h[i] - mean[i])
					if d == 0 {
						continue
					}
					for j := range h {
						curve[i][j] += d * (h[j] - mean[j])
					}
				}
			}
			for i := range mean {
				slope[i] += counts * (mean[i] - c.Of[c.Taken][i])
			}
		}
		if !solve(curve, slope) {
			return s.Weights
		}
		// Far from the answer the curve says little, so a step that makes it worse is taken by half.
		from, was := append([]float64(nil), w.Of...), s.off(w, choices)
		better := false
		for part := 1.0; part > 1e-3 && !better; part /= 2 {
			for i := range n {
				w.Of[i] = from[i] - part*slope[i]
			}
			better = s.off(w, choices) < was
		}
		if !better {
			w.Of = from
			break
		}
	}
	return w
}

// off is how far w is from what the choices say and from where s holds it.
func (s Start) off(w Weights, choices []Choice) float64 {
	sum := 0.0
	for i, x := range w.Of {
		d := (x - s.Weights.Of[i]) * s.Spread[i]
		sum += s.Pull * d * d / 2
	}
	for _, c := range choices {
		if c.Taken >= 0 && c.Taken < len(c.Of) {
			sum -= Case{Counts: c.Counts}.counts() * math.Log(w.Chances(c.Of)[c.Taken]+1e-300)
		}
	}
	return sum
}
