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
	Expect(b Bits, scores []float32)
	Correct(b Bits, truth int32, against []int32) float64
	// Size is how big it grew: rules, or the units of a network.
	Size() int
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

// grower is the one law by which every learner grows: it starts tiny, and
// when a window of corrections brings its loss down by less than a fiftieth
// it grows by half. When the four windows after a growth bring its loss down
// by less than a two hundredth, growing was of no use, and it stops. Four,
// since what is new needs a while to learn anything.
type grower struct {
	sum     float64
	n       int
	last    float64
	before  float64
	after   int
	stopped bool
}

// window is how many corrections the grower weighs at once.
const window = 8192

// tick takes the loss of a correction, and says at the end of a window
// whether to grow, and that a window ended.
func (g *grower) tick(loss float64) (grow, ended bool) {
	g.sum += loss
	g.n++
	if g.n < window {
		return false, false
	}
	now := g.sum / float64(g.n)
	g.sum, g.n = 0, 0
	if g.last == 0 {
		g.last = now
		return false, true
	}
	gained := (g.last - now) / g.last
	g.last = now
	switch {
	case g.stopped:
		return false, true
	case g.after > 0:
		g.after--
		if g.after == 0 && (g.before-now)/g.before < 0.005 {
			g.stopped = true
		}
		return false, true
	case gained >= 0.02:
		return false, true
	}
	g.before, g.after = now, 4
	return true, true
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
func (c *Counting) Correct(b Bits, truth int32, _ []int32) float64 {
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
func (c *Counting) Expect(b Bits, scores []float32) {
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
	r     *rand.Rand
	grow  grower
	tell  [views]bool
	h, dh []float32
}

// The network's first size, its largest, and how fast it learns.
const (
	firstUnits = 8
	mostUnits  = 1024
	netRate    = 0.05
)

// NewNetwork is a network that reads the views asked.
func NewNetwork(sizes Sizes, tell [views]bool, seed uint64) *Network {
	n := &Network{in: map[uint32][]float32{}, r: rand.New(rand.NewPCG(seed, 3)), tell: tell}
	n.out = make([][]float32, sizes.Guessed)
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
func (n *Network) Expect(b Bits, scores []float32) {
	n.hidden(b, false)
	for w, row := range n.out {
		s := float32(0)
		for u, x := range n.h {
			s += row[u] * x
		}
		scores[w] += s
	}
}

// Correct takes one step down the loss over the truth and the words against
// it, and grows when the law says so.
func (n *Network) Correct(b Bits, truth int32, against []int32) float64 {
	rows := n.hidden(b, true)
	ws := append([]int32{truth}, against...)
	z := make([]float64, len(ws))
	for i, w := range ws {
		s := float32(0)
		for u, x := range n.h {
			s += n.out[w][u] * x
		}
		z[i] = float64(s)
	}
	loss := softmax(z)
	clear(n.dh)
	for i, w := range ws {
		g := float32(z[i])
		if i == 0 {
			g--
		}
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
	if grow, _ := n.grow.tick(loss); grow && n.units < mostUnits {
		n.widen(min(mostUnits-n.units, max(firstUnits, n.units/2)))
	}
	return loss
}
