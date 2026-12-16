package stories

import (
	"math"
	"slices"
)

// A check of meaning asks the embedding model which of two kinds a text
// is: about crypto or not, see aside.go, news of the day or news that
// can wait, see waits.go. Each holds a text's point against the centres
// of two sets of examples, asked with the same task, and the lean of
// the point is how much nearer the one centre it lies than the other.

// examples are the two sets a check of meaning holds a text against,
// and the task they and the text are asked with. yes is the kind the
// check looks for.
type examples struct {
	task    string
	yes, no []string
}

// texts is the examples as they are asked about, those of yes first,
// the order poles reads them in.
func (x examples) texts() []string {
	var out []string
	for _, e := range slices.Concat(x.yes, x.no) {
		out = append(out, Meant(x.task, e))
	}
	return out
}

// poles is the centres of the examples' points, given in the order of
// texts, nil when there are not as many points as examples.
func (x examples) poles(points [][]float32) *poles {
	n := len(x.yes)
	if len(points) != n+len(x.no) {
		return nil
	}
	return &poles{yes: centre(points[:n]), no: centre(points[n:])}
}

// poles are the centres of a check's two sets of examples.
type poles struct {
	yes, no []float32
}

// lean is how much nearer the centre of yes than that of no point lies,
// in cosine: above zero toward yes.
func (p *poles) lean(point []float32) float32 {
	return Dot(point, p.yes) - Dot(point, p.no)
}

// centre is the mean of points, of unit length again.
func centre(points [][]float32) []float32 {
	if len(points) == 0 {
		return nil
	}
	out := make([]float32, len(points[0]))
	for _, p := range points {
		for i := range min(len(p), len(out)) {
			out[i] += p[i]
		}
	}
	var sum float64
	for _, v := range out {
		sum += float64(v) * float64(v)
	}
	if sum == 0 {
		return out
	}
	norm := float32(1 / math.Sqrt(sum))
	for i := range out {
		out[i] *= norm
	}
	return out
}
