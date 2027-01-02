package spaces

import (
	"maps"
	"math"
	"math/rand/v2"
	"slices"
)

// Learner is what shapes a space. It knows no text, only bits, and does two
// things: Expect, a score for every word guessed, and Correct, which takes the
// truth and the words it is held against, changes what it knows, and says how
// far off it was.
type Learner interface {
	Expect(s Seen, scores []float32)
	Correct(s Seen, truth int32, against []int32) float64
	// Size is how big it grew: rules, or the units of a network.
	Size() int
	// keep is all it learned, and take learns it again from that.
	keep() ([]byte, error)
	take([]byte) error
}

// softmax turns z over the words of a correction into how likely each is,
// in place, and gives the loss of the first, the truth.
func softmax(z []float64) float64 {
	top := z[0]
	for _, v := range z {
		top = max(top, v)
	}
	sum := 0.0
	for i, v := range z {
		z[i] = math.Exp(v - top)
		sum += z[i]
	}
	for i := range z {
		z[i] /= sum
	}
	return -math.Log(max(z[0], 1e-12))
}

// window is how many corrections go by between two looks at how a learner does.
const window = 8192

// Grower is a learner whose size is set from outside it, by the law of grower.
type Grower interface{ Grow() }

// grower is the law a learner grows by. It starts tiny and learns while its
// ranks on the kept gaps keep falling. A learner gains less in one window than
// luck moves its ranks, so whether it still gains is not asked of a window:
// the time since it last grew is cut in two halves, and it stands still once
// the second half fell less than the first by more than luck would give once
// in 100 tries, the bar the judge uses. A slow and steady fall is no reason to
// grow, and a fall that came to an end is. Where it stands still, it grows by
// half. After a growth it learns at least as many windows as it took to stand
// still before, its own pace, since what it grew holds nothing yet. When it
// then stands no lower, by that same bar, than where it stood before the
// growth, or has not fallen at all since, growing was of no use and it stops. The gaps are the same each time,
// so each is held against itself.
type grower struct {
	// since are the ranks after each window since it last grew.
	since   [][]float64
	still   []float64
	stopped bool
	// pace is how many windows it took to stand still the last time.
	pace int
}

// tick takes the ranks after a window, and says whether to grow.
func (g *grower) tick(now []float64) bool {
	g.since = append(g.since, now)
	n := len(g.since)
	// The two halves are as long as each other, k windows each.
	k := (n - 1) / 2
	switch {
	case g.stopped:
		return false
	case g.still != nil && n >= g.pace && !fell(g.since[0], now):
		// In as long as it took before, it did not fall at all.
		g.stopped = true
		return false
	case k < 1 || !slowed(g.since[n-1-2*k], g.since[n-1-k], now):
		return false
	case g.still != nil && n < g.pace:
		return false
	case g.still != nil && !fell(g.still, now):
		g.stopped = true
		return false
	}
	g.still, g.pace, g.since = now, n, nil
	return true
}

// slowed says whether the ranks fell less from mid to now than from first to
// mid, by more than luck gives once in 100 tries, by a paired test over the
// gaps.
func slowed(first, mid, now []float64) bool {
	d := make([]float64, len(now))
	for i := range now {
		d[i] = (first[i] - mid[i]) - (mid[i] - now[i])
	}
	return significant(d)
}

// fell says whether the ranks fell from before to now by more than luck
// gives once in 100 tries, by a paired test over the gaps.
func fell(before, now []float64) bool {
	d := make([]float64, len(now))
	for i := range now {
		d[i] = before[i] - now[i]
	}
	return significant(d)
}

// significant says whether d is above nothing on the whole by more than luck
// gives once in 100 tries.
func significant(d []float64) bool {
	n := float64(len(d))
	sum, squares := 0.0, 0.0
	for _, v := range d {
		sum += v
		squares += v * v
	}
	m := sum / n
	spread := math.Sqrt(max(0, squares/n-m*m) / n)
	// A rank is a share of a thousand words, so what is under a billionth
	// is the rounding of the sums and nothing that moved.
	return m > 1e-9 && (spread == 0 || m/spread > 2.326)
}

// Counting is the floor to beat: it counts which bits stood with which word,
// and guesses by those counts as if each bit told its own story, the way a
// naive Bayes does. It never grows, it only counts.
type Counting struct {
	guessed int
	// of holds, for each bit, the words it stood with and how often.
	of    map[uint32]map[int32]int32
	words []float64
	total float64
	// tell is the bits it counts: information and behavior.
	tell [views]bool
}

// NewCounting counts with the views asked.
func NewCounting(sizes Sizes, tell [views]bool) *Counting {
	return &Counting{guessed: sizes.Guessed, of: map[uint32]map[int32]int32{}, words: make([]float64, sizes.Guessed), tell: tell}
}

// Size is the bits it counted for.
func (c *Counting) Size() int { return len(c.of) }

// Correct counts the bits of b with the truth.
func (c *Counting) Correct(s Seen, truth int32, _ []int32) float64 {
	b := s.Bits
	c.words[truth]++
	c.total++
	for v, bits := range b {
		if !c.tell[v] {
			continue
		}
		for _, f := range bits {
			m := c.of[f]
			if m == nil {
				m = map[int32]int32{}
				c.of[f] = m
			}
			m[truth]++
		}
	}
	return 0
}

// smooth is how much a word is thought to stand with a bit it never stood
// with.
const smooth = 0.1

// Expect scores each word by how likely its counts make the bits of b.
func (c *Counting) Expect(s Seen, scores []float32) {
	b := s.Bits
	n := 0
	for v, bits := range b {
		if !c.tell[v] {
			continue
		}
		for _, f := range bits {
			n++
			if m := c.of[f]; m != nil {
				for w, k := range m {
					scores[w] += float32(math.Log((float64(k) + smooth) / smooth))
				}
			}
		}
	}
	for w, k := range c.words {
		scores[w] += float32(math.Log((k+1)/(c.total+float64(c.guessed))) - float64(n)*math.Log(k+smooth*float64(len(c.of))+1))
	}
}

// Network is the other rival: a small neural network with one hidden layer,
// its bits summed into the layer and the layer read out into each word. It
// starts with a few units and grows by the same law as the rules.
type Network struct {
	in    map[uint32][]float32
	bias  []float32
	out   [][]float32
	units int
	// common is how common each word is, as the rules have it too.
	common []float32
	r      *rand.Rand
	src    *rand.PCG
	tell   [views]bool
	h, dh  []float32
}

// The network's first size, its largest, and how fast it learns.
const (
	firstUnits = 8
	mostUnits  = 1024
	netRate    = 0.05
)

// NewNetwork is a network that reads the views asked.
func NewNetwork(sizes Sizes, tell [views]bool, seed uint64) *Network {
	src := rand.NewPCG(seed, 3)
	n := &Network{in: map[uint32][]float32{}, r: rand.New(src), src: src, tell: tell}
	n.out, n.common = make([][]float32, sizes.Guessed), make([]float32, sizes.Guessed)
	n.widen(firstUnits)
	return n
}

// Size is its units.
func (n *Network) Size() int { return n.units }

// widen adds units. A new unit reads out nothing yet, so it changes no
// answer until it has learned something.
func (n *Network) widen(add int) {
	n.units += add
	n.bias = append(n.bias, make([]float32, add)...)
	for w := range n.out {
		n.out[w] = append(n.out[w], make([]float32, add)...)
	}
	// In the order of their numbers, so the same chance gives the same
	// network every time.
	for _, f := range slices.Sorted(maps.Keys(n.in)) {
		n.in[f] = append(n.in[f], n.fresh(add)...)
	}
	n.h, n.dh = make([]float32, n.units), make([]float32, n.units)
}

func (n *Network) fresh(k int) []float32 {
	v := make([]float32, k)
	for i := range v {
		v[i] = float32(n.r.NormFloat64() * 0.1)
	}
	return v
}

// hidden fills h from the bits of b, and gives the rows it read.
func (n *Network) hidden(b Bits, learning bool) [][]float32 {
	var rows [][]float32
	for v, bits := range b {
		if !n.tell[v] {
			continue
		}
		for _, f := range bits {
			row := n.in[f]
			if row == nil {
				if !learning {
					continue
				}
				row = n.fresh(n.units)
				n.in[f] = row
			}
			rows = append(rows, row)
		}
	}
	scale := float32(1 / math.Sqrt(float64(max(1, len(rows)))))
	copy(n.h, n.bias)
	for _, row := range rows {
		for u, x := range row {
			n.h[u] += x * scale
		}
	}
	for u, x := range n.h {
		n.h[u] = max(0, x)
	}
	return rows
}

// Expect reads the hidden layer out into every word.
func (n *Network) Expect(s Seen, scores []float32) {
	b := s.Bits
	n.hidden(b, false)
	for w, row := range n.out {
		s := float32(0)
		for u, x := range n.h {
			s += row[u] * x
		}
		scores[w] += s + n.common[w]
	}
}

// Correct takes one step down the loss over the truth and the words against
// it.
func (n *Network) Correct(s Seen, truth int32, against []int32) float64 {
	b := s.Bits
	rows := n.hidden(b, true)
	ws := append([]int32{truth}, against...)
	z := make([]float64, len(ws))
	for i, w := range ws {
		s := float32(0)
		for u, x := range n.h {
			s += n.out[w][u] * x
		}
		z[i] = float64(s + n.common[w])
	}
	loss := softmax(z)
	clear(n.dh)
	for i, w := range ws {
		g := float32(z[i])
		if i == 0 {
			g--
		}
		n.common[w] -= netRate * g
		row := n.out[w]
		for u, x := range n.h {
			n.dh[u] += g * row[u]
			row[u] -= netRate * g * x
		}
	}
	scale := float32(1 / math.Sqrt(float64(max(1, len(rows)))))
	for u, x := range n.h {
		if x <= 0 {
			n.dh[u] = 0
		}
		n.bias[u] -= netRate * n.dh[u]
	}
	for _, row := range rows {
		for u := range row {
			row[u] -= netRate * n.dh[u] * scale
		}
	}
	return loss
}

// Grow makes the network larger by half.
func (n *Network) Grow() {
	if n.units < mostUnits {
		n.widen(min(mostUnits-n.units, max(firstUnits, n.units/2)))
	}
}
