package rules

import (
	"math"
	"math/rand/v2"

	"ethertimes/internal/lab/space"
	"ethertimes/internal/lab/tsetlin"
)

// features is how many yes-or-no features the Tsetlin Machine reads: for each
// share and each step but the first, whether the share reaches the step, and
// whether it does not, since the sparse machine takes up only features that
// are on.
const features = shared * (levels - 1) * 2

// shared is how many shares the graph says.
const shared = 8

// The shares the space says are as many as the learners read.
var _ [shared]float32 = space.Shown{}.Shares()

// bits are the features on for what the space says.
func bits(f space.Shown, into []uint32) []uint32 {
	into = into[:0]
	for i, v := range f.Shares() {
		for k := 1; k < levels; k++ {
			at := uint32((i*(levels-1) + k - 1) * 2)
			if level(v) >= k {
				into = append(into, at)
			} else {
				into = append(into, at+1)
			}
		}
	}
	return into
}

// Tsetlin is the loss-guided coalesced Tsetlin Machine, with two answers, no
// and yes, set as it learns noisy XOR.
type Tsetlin struct {
	m   *tsetlin.Coalesced
	src *rand.PCG
	on  []uint32
	z   [2]float32
}

// NewTsetlin is a Tsetlin Machine that has learned nothing, drawn by seed.
func NewTsetlin(seed uint64) *Tsetlin {
	src := rand.NewPCG(seed, 11)
	r := rand.New(src)
	set := tsetlin.PoolSettings{Clauses: 100, Answers: 2, Features: features, S: 3.9, States: 100, Drop: 1, MostLiterals: features, Active: features, Uniform: true}
	return &Tsetlin{m: &tsetlin.Coalesced{Pools: []*tsetlin.Pool{tsetlin.NewPool(set, r)}}, src: src}
}

// Holds is the chance of yes the votes give, their softmax scaled by half the
// clauses as the loss has it.
func (t *Tsetlin) Holds(f space.Shown) float64 {
	t.on = bits(f, t.on)
	t.z = [2]float32{}
	t.m.Scores([][]uint32{t.on}, t.z[:])
	half := float64(t.m.Pools[0].Clauses()) / 2
	return 1 / (1 + math.Exp(-float64(t.z[1]-t.z[0])/half))
}

// Correct teaches the answer by the loss.
func (t *Tsetlin) Correct(f space.Shown, yes bool) {
	t.on = bits(f, t.on)
	a := 0
	if yes {
		a = 1
	}
	t.m.LearnLoss([][]uint32{t.on}, a, []int{1 - a}, tsetlin.Learned)
}

// hidden is how many units the network has between what the space says and
// its answer.
const hidden = 8

// Network is a small network of one hidden layer, taught by the gradient of
// its log loss.
type Network struct {
	in  [hidden][shared + 1]float64 // the last is the bias
	out [hidden + 1]float64
	h   [hidden]float64
}

// NewNetwork is a network drawn by seed.
func NewNetwork(seed uint64) *Network {
	r := rand.New(rand.NewPCG(seed, 13))
	n := &Network{}
	for j := range n.in {
		for i := range n.in[j] {
			n.in[j][i] = r.NormFloat64() * 0.5
		}
		n.out[j] = r.NormFloat64() * 0.5
	}
	return n
}

func (n *Network) forward(f space.Shown) float64 {
	x := f.Shares()
	v := n.out[hidden]
	for j := range n.in {
		s := n.in[j][len(x)]
		for i, xi := range x {
			s += n.in[j][i] * float64(xi)
		}
		n.h[j] = math.Tanh(s)
		v += n.out[j] * n.h[j]
	}
	return 1 / (1 + math.Exp(-v))
}

// Holds is the network's chance of yes.
func (n *Network) Holds(f space.Shown) float64 { return n.forward(f) }

// rate is how far one answer moves the network.
const rate = 0.05

// Correct moves the network one step down the gradient of its log loss.
func (n *Network) Correct(f space.Shown, yes bool) {
	p := n.forward(f)
	y := 0.0
	if yes {
		y = 1
	}
	g := p - y
	x := f.Shares()
	for j := range n.in {
		gh := g * n.out[j] * (1 - n.h[j]*n.h[j])
		n.out[j] -= rate * g * n.h[j]
		for i, xi := range x {
			n.in[j][i] -= rate * gh * float64(xi)
		}
		n.in[j][len(x)] -= rate * gh
	}
	n.out[hidden] -= rate * g
}
