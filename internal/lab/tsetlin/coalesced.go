package tsetlin

import "math/rand/v2"

// Coalesced is the coalesced machine over one or more pools, each reading an
// input of its own. The vote for an answer is what the clauses of every pool
// that fired count for it, and all of them learn from that one vote. With a
// single pool it is the machine of the paper.
type Coalesced struct {
	Pools []*Pool
	T     int
}

// Learn teaches that the answer for the inputs, one for each pool, is truth and
// not negative, the answer the multi-class machine of the papers draws to hold
// it against. The nearer the vote for an answer is to the margin on its right
// side, the less feedback its clauses get. It says whether the machine was
// wrong before it learned, the vote for negative as high as that for truth.
func (m *Coalesced) Learn(inputs [][]uint32, truth, negative int) (wrong bool) {
	for i, p := range m.Pools {
		p.See(inputs[i], true)
	}
	yes, no := m.sum(truth), m.sum(negative)
	wrong = no >= yes
	yes, no = m.clip(yes), m.clip(no)
	t := float64(m.T)
	for _, p := range m.Pools {
		p.Teach(truth, true, (t-float64(yes))/(2*t))
		p.Teach(negative, false, (t+float64(no))/(2*t))
	}
	return wrong
}

// sum is the vote for a. The margin-based rule moves weights by whole steps,
// so it is a whole number there.
func (m *Coalesced) sum(a int) int {
	v := 0.0
	for _, p := range m.Pools {
		v += p.Sum(a)
	}
	return int(v)
}

func (m *Coalesced) clip(v int) int { return min(m.T, max(-m.T, v)) }

// Scores adds the vote for every answer to scores.
func (m *Coalesced) Scores(inputs [][]uint32, scores []float32) {
	for i, p := range m.Pools {
		p.See(inputs[i], false)
		p.Scores(scores)
	}
}

// Other is an answer other than truth, each as likely as the rest.
func Other(r *rand.Rand, answers, truth int) int {
	o := r.IntN(answers - 1)
	if o >= truth {
		o++
	}
	return o
}
