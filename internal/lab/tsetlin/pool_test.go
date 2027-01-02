package tsetlin

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// both gives each bit of x two features, one for on and one for off, since a
// sparse clause holds no negation.
func both(x Bits, n int) []uint32 {
	var on []uint32
	for i := range n {
		if x.Has(i) {
			on = append(on, uint32(2*i))
		} else {
			on = append(on, uint32(2*i+1))
		}
	}
	return on
}

func poolOf(answers, features int, r *rand.Rand) *Coalesced {
	return &Coalesced{T: 1500, Pools: []*Pool{NewPool(PoolSettings{Clauses: 100, Answers: answers, Features: features, S: 3.9, States: 100, Drop: 1, MostLiterals: 24, Active: 24}, r)}}
}

func best(m *Coalesced, on []uint32, answers int) int {
	scores := make([]float32, answers)
	m.Scores([][]uint32{on}, scores)
	return slices.Index(scores, slices.Max(scores))
}

// The coalesced machine in its sparse form learns noisy XOR too, as two answers
// that share their clauses.
func TestThePoolLearnsNoisyXOR(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(5, 1))
	train, answers := noisyXOR(r, 5000, true)
	test, truths := noisyXOR(r, 5000, false)
	m := poolOf(2, 24, r)
	for range 10 {
		for _, i := range r.Perm(len(train)) {
			a := 0
			if answers[i] {
				a = 1
			}
			m.Learn([][]uint32{both(train[i], 12)}, a, 1-a)
		}
	}
	ok := 0
	for i, x := range test {
		if (best(m, both(x, 12), 2) == 1) == truths[i] {
			ok++
		}
	}
	if share := float64(ok) / float64(len(test)); share < 0.9 {
		t.Errorf("noisy XOR was answered right %.1f %% of the time", 100*share)
	}
}

// Among many features that say nothing, a rare one alone says which of many
// answers is right. It is hard for a Tsetlin Machine with this little practice:
// the paper's machine for several answers, NewClasses, found 235 to 337 of 1000
// over three settings, and the pool 169 to 251 over two orders of chance. By
// lot it is 25. So the pool has to find four times that, and with the answers
// mixed up less: a machine that learned nothing gives answers the same vote, a
// tie goes to one answer, and by lot one answer stands for up to one telling
// feature in ten.
func TestThePoolFindsWhatARareFeatureSays(t *testing.T) {
	t.Parallel()
	const answers, telling, noise = 40, 80, 400
	task := func(seed uint64) (*rand.Rand, func() ([]uint32, int)) {
		r := rand.New(rand.NewPCG(seed, 3))
		means := make([]int, telling)
		for i := range means {
			means[i] = r.IntN(answers)
		}
		return r, func() ([]uint32, int) {
			w := r.IntN(telling)
			on := []uint32{uint32(w)}
			for range 8 {
				on = append(on, uint32(telling+r.IntN(noise)))
			}
			slices.Sort(on)
			return slices.Compact(on), means[w]
		}
	}
	for _, mixed := range []bool{false, true} {
		r, ask := task(3)
		m := &Coalesced{T: 300, Pools: []*Pool{NewPool(PoolSettings{Clauses: 400, Answers: answers, Features: telling + noise, S: 10, States: 50, Drop: 1, MostLiterals: 1, Active: 32}, r)}}
		for range 60000 {
			on, truth := ask()
			if mixed {
				truth = r.IntN(answers)
			}
			m.Learn([][]uint32{on}, truth, Other(r, answers, truth))
		}
		found := 0
		for range 1000 {
			on, truth := ask()
			if best(m, on, answers) == truth {
				found++
			}
		}
		if !mixed && found < 100 || mixed && found >= 100 {
			t.Errorf("with the answers mixed up %v the pool found %d of 1000", mixed, found)
		}
	}
}

// A literal taken up is held no further than its automaton says, and a clause
// holds no more literals than it may, taught by the margin or by the loss.
func TestAPoolKeepsItsLimits(t *testing.T) {
	t.Parallel()
	for _, byLoss := range []bool{false, true} {
		keepsItsLimits(t, byLoss)
	}
}

func keepsItsLimits(t *testing.T, byLoss bool) {
	r := rand.New(rand.NewPCG(6, 6))
	m := &Coalesced{T: 1500, Pools: []*Pool{NewPool(PoolSettings{Clauses: 100, Answers: 5, Features: 50, S: 3.9, States: 100, Drop: 1, MostLiterals: 4, Active: 24, Uniform: byLoss}, r)}}
	p := m.Pools[0]
	for range 2000 {
		var on []uint32
		for f := range uint32(50) {
			if r.IntN(4) == 0 {
				on = append(on, f)
			}
		}
		truth := r.IntN(5)
		if byLoss {
			m.LearnLoss([][]uint32{on}, truth, []int{Other(r, 5, truth)}, Learned)
		} else {
			m.Learn([][]uint32{on}, truth, Other(r, 5, truth))
		}
		for j := range p.clauses {
			c := p.clauses[j]
			if p.held(&c) > p.set.MostLiterals || len(c.features) > 2*p.set.MostLiterals || len(c.features) != len(c.states) {
				t.Fatalf("clause %d holds %d literals", j, len(c.features))
			}
			for _, s := range c.states {
				if int(s) < p.set.Drop || int(s) > 2*p.set.States {
					t.Fatalf("a literal of clause %d is at state %d", j, s)
				}
			}
		}
	}
}

// A pool taken up again from what it kept answers as it did.
func TestAPoolIsTakenUpAsItWas(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(8, 8))
	m := poolOf(5, 50, r)
	for range 2000 {
		var on []uint32
		for f := range uint32(50) {
			if r.IntN(4) == 0 {
				on = append(on, f)
			}
		}
		truth := r.IntN(5)
		m.Learn([][]uint32{on}, truth, Other(r, 5, truth))
	}
	again := &Coalesced{T: m.T, Pools: []*Pool{Restore(m.Pools[0].State(), r)}}
	for range 200 {
		var on []uint32
		for f := range uint32(50) {
			if r.IntN(4) == 0 {
				on = append(on, f)
			}
		}
		a, b := make([]float32, 5), make([]float32, 5)
		m.Scores([][]uint32{on}, a)
		again.Scores([][]uint32{on}, b)
		if !slices.Equal(a, b) {
			t.Fatalf("taken up again it votes %v, not %v", b, a)
		}
	}
}

// Taught by the loss of arXiv 2611.26114 in place of the margin, the pool
// learns noisy XOR as well.
func TestTheLossTeachesNoisyXOR(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(5, 1))
	train, answers := noisyXOR(r, 5000, true)
	test, truths := noisyXOR(r, 5000, false)
	m := &Coalesced{Pools: []*Pool{NewPool(PoolSettings{Clauses: 100, Answers: 2, Features: 24, S: 3.9, States: 100, Drop: 1, MostLiterals: 24, Active: 24, Uniform: true}, r)}}
	for range 10 {
		for _, i := range r.Perm(len(train)) {
			a := 0
			if answers[i] {
				a = 1
			}
			m.LearnLoss([][]uint32{both(train[i], 12)}, a, []int{1 - a}, Learned)
		}
	}
	ok := 0
	for i, x := range test {
		if (best(m, both(x, 12), 2) == 1) == truths[i] {
			ok++
		}
	}
	if share := float64(ok) / float64(len(test)); share < 0.9 {
		t.Errorf("taught by the loss, noisy XOR was answered right %.1f %% of the time", 100*share)
	}
}

// A clause that holds a literal and never fires is used again: it holds
// nothing, and one that fired keeps what it holds.
func TestAClauseThatNeverFiresIsUsedAgain(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(9, 9))
	p := NewPool(PoolSettings{Clauses: 2, Answers: 2, Features: 4, S: 3.9, States: 100, Drop: 1, MostLiterals: 4, Active: 4}, r)
	p.clauses[0] = sparse{features: []uint32{0}, states: []automaton{150}}
	p.clauses[1] = sparse{features: []uint32{1}, states: []automaton{150}}
	p.See([]uint32{0, 2}, true)
	if n := p.Renew(); n != 1 || len(p.clauses[1].features) != 0 || len(p.clauses[0].features) != 1 {
		t.Errorf("%d started again, and the clauses hold %v and %v", n, p.clauses[0].features, p.clauses[1].features)
	}
}
