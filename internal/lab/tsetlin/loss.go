package tsetlin

import "math"

// Loss-guided learning is the coalesced machine taught by an explicit loss,
// as Shende, Helin, Granmo and Zadorozhny have it (arXiv 2611.26114), in
// place of the margin-based rule of Learn. The votes for the answers are
// scaled by half the clauses, z = v/(C/2), and the loss is the cross entropy
// of their softmax. A clause's part in the loss is what the loss would be with
// its output turned over, ΔL = L − L₋ₖ, and with the chance 1 − e^(−λ|ΔL|) it
// gets Type Ia where it fired and helped, Type Ib where it did not fire and
// would have hurt, and Type II where it fired and hurt. The weights of the
// clauses that fired follow the loss down, w ← w − η ∂L/∂z, with C/2 taken
// into η, as the paper does.
//
// The paper counts every answer in the loss. Here the loss counts the truth
// and the answers it is held against, as the network beside it does, since a
// thousand answers for each of thousands of clauses would take a thousand
// times as long. Type II of the sparse machine takes in the active literals of
// an answer, which the paper's dense machine does not need, so here they are
// those of the answer the clause pushed wrongly the most.

// Guide is how loss-guided learning is set: λ and η. The paper sets them for
// each task, and here Lambda is λ for each half clause: a clause's part in the
// loss is one over half the clauses, so a machine that grows would learn ever
// more slowly by a λ of its own. With 100 clauses, λ 100 learns noisy XOR, 99 %,
// and the paper's λ 1 for text does not, 61 %, so Lambda is 2.
type Guide struct{ Lambda, Eta float64 }

// Learned is λ as the test of noisy XOR chose it, as the paper chose its own
// in first trials, and η as the paper has it for text, AG News. An η of 0.1
// made the memory's ranks swing by 0.03 from one window to the next.
var Learned = Guide{Lambda: 2, Eta: 0.01}

// LearnLoss teaches that the answer for the inputs, one for each pool, is
// truth and none of against, by the loss. It gives that loss before it learned.
func (m *Coalesced) LearnLoss(inputs [][]uint32, truth int, against []int, g Guide) float64 {
	for i, p := range m.Pools {
		p.See(inputs[i], true)
	}
	answers := append([]int{truth}, against...)
	clauses := 0
	for _, p := range m.Pools {
		clauses += p.Clauses()
	}
	scale := 2 / float64(max(1, clauses))
	lambda := g.Lambda / scale
	z := make([]float64, len(answers))
	for _, p := range m.Pools {
		for _, j := range p.firing {
			for i, a := range answers {
				z[i] += float64(p.weight[j][a])
			}
		}
	}
	for i := range z {
		z[i] *= scale
	}
	loss := crossEntropy(z)
	// grad is ∂L/∂z: the softmax, less one for the truth.
	grad := softmaxOf(z)
	grad[0]--
	turned := make([]float64, len(z))
	for _, p := range m.Pools {
		noticed := false
		for j := range p.clauses {
			fired := p.fired[j]
			side := 1.0
			if fired {
				side = -1
			}
			for i, a := range answers {
				turned[i] = z[i] + side*float64(p.weight[j][a])*scale
			}
			part := loss - crossEntropy(turned)
			if p.r.Float64() >= 1-math.Exp(-lambda*math.Abs(part)) {
				continue
			}
			switch {
			case fired && part < 0:
				p.recognise(j, true)
				if !noticed {
					p.notice(truth)
					noticed = true
				}
			case !fired && part > 0:
				p.recognise(j, false)
			case fired && part > 0:
				p.reject(j, answers[worst(grad, p.weight[j], answers)])
			}
		}
		for _, j := range p.firing {
			for i, a := range answers {
				p.weight[j][a] -= float32(g.Eta * grad[i])
			}
		}
	}
	return loss
}

// worst is the answer, by its place in answers, that the clause of weights w
// pushed most the wrong way, by the gradient of the loss.
func worst(grad []float64, w []float32, answers []int) int {
	out, most := 0, math.Inf(-1)
	for i, a := range answers {
		if push := grad[i] * float64(w[a]); push > most {
			out, most = i, push
		}
	}
	return out
}

// crossEntropy is the loss of the first of z, the truth, under their softmax.
func crossEntropy(z []float64) float64 {
	top := math.Inf(-1)
	for _, v := range z {
		top = max(top, v)
	}
	sum := 0.0
	for _, v := range z {
		sum += math.Exp(v - top)
	}
	return math.Log(sum) + top - z[0]
}

func softmaxOf(z []float64) []float64 {
	top := math.Inf(-1)
	for _, v := range z {
		top = max(top, v)
	}
	out := make([]float64, len(z))
	sum := 0.0
	for i, v := range z {
		out[i] = math.Exp(v - top)
		sum += out[i]
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}
