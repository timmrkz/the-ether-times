package tsetlin

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// noisyXOR is the paper's first task: twelve bits at random, the answer the
// XOR of the first two, and in training 40 % of the answers turned round.
func noisyXOR(r *rand.Rand, n int, noisy bool) ([]Bits, []bool) {
	var xs []Bits
	var ys []bool
	for range n {
		x := NewBits(12)
		for i := range 12 {
			if r.IntN(2) == 1 {
				x.Set(i)
			}
		}
		y := x.Has(0) != x.Has(1)
		if noisy && r.Float64() < 0.4 {
			y = !y
		}
		xs, ys = append(xs, x), append(ys, y)
	}
	return xs, ys
}

// The machine learns noisy XOR as the paper and getlin at c1e9af4 do: trained
// on answers of which 40 % are wrong, it answers clean ones nearly always
// right. No single bit says anything of XOR, so only clauses that hold two
// literals together can learn it. getlin found 93.7 % over ten runs of 200
// passes, and this runs three of 25, with the paper's settings.
func TestTheMachineLearnsNoisyXOR(t *testing.T) {
	t.Parallel()
	var right []float64
	for seed := range uint64(3) {
		r := rand.New(rand.NewPCG(seed, 1))
		train, answers := noisyXOR(r, 5000, true)
		test, truths := noisyXOR(r, 5000, false)
		m := New(Settings{Clauses: 20, T: 15, S: 3.9, States: 100, Features: 12}, r)
		for range 25 {
			for _, i := range r.Perm(len(train)) {
				m.Learn(train[i], answers[i])
			}
		}
		ok := 0
		for i, x := range test {
			if (m.Vote(x) > 0) == truths[i] {
				ok++
			}
		}
		right = append(right, float64(ok)/float64(len(test)))
	}
	if mean := (right[0] + right[1] + right[2]) / 3; mean < 0.9 {
		t.Errorf("noisy XOR was answered right %.1f %% of the time, %v", 100*mean, right)
	}
}

// With the answers at random nothing is learned, so the test above is the
// lesson's doing and not the setup's.
func TestNoisyXORWithoutItsAnswersTeachesNothing(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(9, 1))
	train, _ := noisyXOR(r, 5000, false)
	test, truths := noisyXOR(r, 5000, false)
	m := New(Settings{Clauses: 20, T: 15, S: 3.9, States: 100, Features: 12}, r)
	for range 10 {
		for _, x := range train {
			m.Learn(x, r.IntN(2) == 1)
		}
	}
	ok := 0
	for i, x := range test {
		if (m.Vote(x) > 0) == truths[i] {
			ok++
		}
	}
	if share := float64(ok) / float64(len(test)); share > 0.56 || share < 0.44 {
		t.Errorf("random answers taught %.1f %%", 100*share)
	}
}

// The packed form of a clause always says what its automata say, whatever
// feedback it got.
func TestAClauseIsPackedAsItsAutomataSay(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(2, 2))
	const features, states = 70, 3
	c := newClause(features, states)
	for range 5000 {
		x := NewBits(features)
		for i := range features {
			if r.IntN(2) == 1 {
				x.Set(i)
			}
		}
		if r.IntN(2) == 0 {
			c.reward(x, c.fires(x, true), 3, states, r)
		} else {
			c.punish(x, c.fires(x, true), states)
		}
		n := 0
		for i := range features {
			if c.has.Has(i) != c.plain[i].holds(states) || c.hasNot.Has(i) != c.negated[i].holds(states) {
				t.Fatalf("the literal %d is packed otherwise than its automata hold it", i)
			}
			if c.plain[i] < 1 || int(c.plain[i]) > 2*states || c.negated[i] < 1 || int(c.negated[i]) > 2*states {
				t.Fatalf("an automaton of %d left its states: %d, %d", i, c.plain[i], c.negated[i])
			}
			if c.plain[i].holds(states) {
				n++
			}
			if c.negated[i].holds(states) {
				n++
			}
		}
		if n != c.holding {
			t.Fatalf("the clause holds %d literals and says %d", n, c.holding)
		}
	}
}

// The multi-class machine tells three answers apart when each is a pair of
// bits, one of them shared with another answer.
func TestClassesTellAnswersApart(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(4, 4))
	pairs := [][2]int{{0, 1}, {1, 2}, {2, 3}}
	ask := func() (Bits, int) {
		a := r.IntN(len(pairs))
		x := NewBits(10)
		for i := 4; i < 10; i++ {
			if r.IntN(2) == 1 {
				x.Set(i)
			}
		}
		x.Set(pairs[a][0])
		x.Set(pairs[a][1])
		return x, a
	}
	c := NewClasses(len(pairs), Settings{Clauses: 10, T: 10, S: 3, States: 50, Features: 10}, r)
	for range 6000 {
		x, a := ask()
		c.Learn(x, a)
	}
	ok := 0
	for range 1000 {
		x, a := ask()
		v := c.Votes(x)
		if slices.Index(v, slices.Max(v)) == a {
			ok++
		}
	}
	if ok < 950 {
		t.Errorf("%d of 1000 answers were told apart", ok)
	}
}
