package core

import (
	"cmp"
	"context"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// Memory is where the words of a language stand to one another, learned by one exercise alone: a word is hidden, memory
// says what it expects there from the words around it, and is told what stood there.
//
// It expects by two things. Every word has a place in one space, and the words around a gap each point somewhere from
// where they stand, so the words near where they point together are expected. And words that stood side by side are tied,
// so the two beside the gap bring to mind what stood there before. Being told moves the word that was hidden nearer to
// where they pointed, a few others away, and each word around it so that it points better. So words found in the same
// surroundings move together: what can stand in for each other is near each other. It is told of no kind of word, no
// number and no month, and no rule here knows one.
//
// A hidden word is hidden with the ties it left where it stands. And most times memory has to do without any tie, since
// it would never learn what kind of word belongs there where it can remember which one did.
type Memory struct {
	words []string
	index map[string]int
	// heard is how often each word was met, and all how often any was.
	heard []float32
	all   float32
	// at is where each word stands, and ready how readily it comes whatever is around the gap.
	at    []place
	ready []float32
	// turns is how a word so many steps from a gap points, which differs before and behind it.
	turns [2*near + 2]place
	// beside is how often a word stood right before another, and holds how much such a tie counts, the word before the gap
	// and the one behind it each for themselves, by how often that word was met.
	beside map[[2]int32]float32
	holds  [2][scales]float32
}

// wide is how many numbers a place in the space has.
const wide = 64

type place [wide]float32

func (p *place) toward(q *place, by float32) {
	for k, x := range q {
		p[k] += by * x
	}
}

func (p *place) along(q *place) float32 {
	sum := float32(0)
	for k, x := range q {
		sum += p[k] * x
	}
	return sum
}

const (
	// near is how many words on either side of a gap point each in their own way. Those farther off, up to far, point one
	// way together, and to begin with they say farther as much as a near one.
	near    = 5
	far     = 12
	farther = .2
	// others is how many words a hidden one is told from each time. They are drawn by how often they are met, flattened by
	// even, so that rare ones are among them too.
	others = 12
	even   = .75
	// stride is how far a word moves for being told at the beginning. It falls to a fiftieth.
	stride = .05
	// usual is how large a share of all words one may be and still be hidden every time it stands somewhere.
	usual = 1e-3
	// untied is how often memory has to do without its ties.
	untied = .8
	// calm is how often a tie has to be met to count for more than chance.
	calm = 5
	// scales is how many steps of ten, hundred or thousand times met the ties are told apart by, each twice the last.
	scales = 20
)

// Practise goes over all texts as often as rounds says, each time with the words hidden one after another. With no rounds
// it has its ties, and the words stand where they began.
func Practise(ctx context.Context, texts []Text, rounds int) *Memory {
	m := &Memory{index: map[string]int{}, beside: map[[2]int32]float32{}}
	var lines [][]int32
	for _, t := range texts {
		for _, said := range t {
			if line := m.hear(grammar.Words(said)); len(line) > 1 {
				lines = append(lines, line)
			}
		}
	}
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // where words begin and which are hidden, and no secret
	m.at, m.ready = make([]place, len(m.words)), make([]float32, len(m.words))
	for i := range m.at {
		for k := range m.at[i] {
			m.at[i][k] = (r.Float32() - .5) / wide * 2
		}
	}
	for i := range m.turns {
		for k := range m.turns[i] {
			m.turns[i][k] = 1
			if i == 0 || i == len(m.turns)-1 {
				m.turns[i][k] = farther
			}
		}
	}
	for side := range m.holds {
		for k := range m.holds[side] {
			m.holds[side][k] = .5
		}
	}
	m.practise(ctx, lines, rounds, r)
	return m
}

// hear takes in the words of a line, and which stand side by side.
func (m *Memory) hear(words []string) []int32 {
	line := make([]int32, len(words))
	for i, w := range words {
		w = strings.ToLower(w)
		at, ok := m.index[w]
		if !ok {
			at = len(m.words)
			m.index[w] = at
			m.words, m.heard = append(m.words, w), append(m.heard, 0)
		}
		m.heard[at]++
		m.all++
		line[i] = int32(at)
		if i > 0 {
			m.beside[[2]int32{line[i-1], line[i]}]++
		}
	}
	return line
}

func (m *Memory) practise(ctx context.Context, lines [][]int32, rounds int, r *rand.Rand) {
	if len(lines) == 0 {
		return
	}
	hide, lot := make([]float32, len(m.words)), m.lot()
	for i, n := range m.heard {
		hide[i] = float32(math.Min(1, math.Sqrt(usual*float64(m.all/n))))
	}
	lines = slices.Clone(lines)
	g := &gap{}
	for done, total := 0, rounds*len(lines); done < total; done++ {
		i := done % len(lines)
		if i == 0 {
			if ctx.Err() != nil {
				return
			}
			r.Shuffle(len(lines), func(i, j int) { lines[i], lines[j] = lines[j], lines[i] })
		}
		step := stride * max(.02, 1-float32(done)/float32(total))
		for hidden, w := range lines[i] {
			if r.Float32() < hide[w] {
				m.fill(g, lines[i], hidden, step, lot, r)
			}
		}
	}
}

// lot is words to draw from, each as many times as it should be drawn.
func (m *Memory) lot() []int32 {
	out := make([]int32, 1<<20)
	all := 0.0
	for _, n := range m.heard {
		all += math.Pow(float64(n), even)
	}
	w, sum := -1, 0.0
	for i := range out {
		for w < 0 || sum < (float64(i)+.5)/float64(len(out))*all && w+1 < len(m.heard) {
			w++
			sum += math.Pow(float64(m.heard[w]), even)
		}
		out[i] = int32(w)
	}
	return out
}

// gap is a hidden word being worked out: where the words around it point together, and how each should have pointed.
type gap struct {
	points, should place
}

// around calls do with each word around hidden, and the way it points from there.
func (m *Memory) around(line []int32, hidden int, do func(w int32, turn *place)) {
	for i := max(0, hidden-far); i < min(len(line), hidden+far+1); i++ {
		if off := i - hidden; off != 0 && line[i] != unmet {
			turn := max(-near-1, min(near+1, off)) + near + 1
			if off > 0 {
				turn--
			}
			do(line[i], &m.turns[turn])
		}
	}
}

// unmet stands for a word memory never met, or for none, which says nothing.
const unmet = -1

func (m *Memory) look(g *gap, line []int32, hidden int) {
	clear(g.points[:])
	m.around(line, hidden, func(w int32, turn *place) {
		for k, x := range &m.at[w] {
			g.points[k] += x * turn[k]
		}
	})
}

// fill hides a word, has memory tell it from a few others, and moves what led there by how wrong that was.
func (m *Memory) fill(g *gap, line []int32, hidden int, step float32, lot []int32, r *rand.Rand) {
	m.look(g, line, hidden)
	clear(g.should[:])
	tied := r.Float32() >= untied
	for n := range others + 1 {
		w, right := line[hidden], float32(1)
		if n > 0 {
			if w, right = lot[r.IntN(len(lot))], 0; w == line[hidden] {
				continue
			}
		}
		sum := m.ready[w] + m.at[w].along(&g.points)
		var ties [2]tie
		if tied {
			ties = m.ties(line, hidden, w, right)
			sum += m.held(ties)
		}
		wrong := step * (right - 1/(1+float32(math.Exp(-float64(sum)))))
		m.ready[w] += wrong
		for side, t := range ties {
			m.holds[side][t.scale] += wrong * t.sign / 10
		}
		g.should.toward(&m.at[w], wrong)
		m.at[w].toward(&g.points, wrong)
	}
	m.around(line, hidden, func(w int32, turn *place) {
		at := &m.at[w]
		for k, x := range &g.should {
			at[k], turn[k] = at[k]+x*turn[k], turn[k]+x*at[k]
		}
	})
}

// tie is how much likelier than by chance a word stands beside another, by how often it did, and on which scale that
// other was met.
type tie struct {
	sign  float32
	scale int
}

// ties is how the two words beside hidden are tied to w. Less is how often w stood here itself, which is hidden with it.
func (m *Memory) ties(line []int32, hidden int, w int32, less float32) (out [2]tie) {
	for side, i := range [2]int{hidden - 1, hidden + 1} {
		if i < 0 || i >= len(line) || line[i] == unmet {
			continue
		}
		pair := [2]int32{line[i], w}
		if side == 1 {
			pair = [2]int32{w, line[i]}
		}
		if met := m.heard[line[i]] - less; met >= 1 {
			chance := m.heard[w] / m.all
			often := (m.beside[pair] - less + calm*chance) / (met + calm)
			out[side] = tie{float32(math.Log(float64(often / chance))), min(scales-1, int(math.Log2(float64(met))))}
		}
	}
	return out
}

func (m *Memory) held(ties [2]tie) float32 {
	return m.holds[0][ties[0].scale]*ties[0].sign + m.holds[1][ties[1].scale]*ties[1].sign
}

// Expect is the n words memory expects where words[hidden] stands, from the others alone, the surest first.
func (m *Memory) Expect(words []string, hidden, n int) []Guess {
	line := make([]int32, len(words))
	for i, w := range words {
		line[i] = unmet
		if at, ok := m.index[strings.ToLower(w)]; ok && i != hidden {
			line[i] = int32(at)
		}
	}
	g := &gap{}
	m.look(g, line, hidden)
	sure := make([]float64, len(m.words))
	most, all := math.Inf(-1), 0.0
	for w := range sure {
		// A word was told from others drawn by how often they are met, so that is added here.
		sure[w] = even*math.Log(float64(m.heard[w])) + float64(m.ready[w]+m.at[w].along(&g.points)+m.held(m.ties(line, hidden, int32(w), 0)))
		most = max(most, sure[w])
	}
	for w := range sure {
		sure[w] = math.Exp(sure[w] - most)
		all += sure[w]
	}
	out := make([]Guess, len(sure))
	for w := range sure {
		out[w] = Guess{m.words[w], float32(sure[w] / all)}
	}
	return surestOf(out, n)
}

// Alike is the n words that stand nearest to word, which are those that could best stand in for it.
func (m *Memory) Alike(word string, n int) []Guess {
	w, ok := m.index[strings.ToLower(word)]
	if !ok {
		return nil
	}
	length := func(p *place) float32 { return float32(math.Sqrt(float64(p.along(p)) + 1e-12)) }
	out := make([]Guess, 0, len(m.words))
	for u := range m.words {
		if u != w {
			out = append(out, Guess{m.words[u], m.at[w].along(&m.at[u]) / length(&m.at[w]) / length(&m.at[u])})
		}
	}
	return surestOf(out, n)
}

func surestOf(all []Guess, n int) []Guess {
	slices.SortStableFunc(all, func(a, b Guess) int { return cmp.Compare(b.Sure, a.Sure) })
	return all[:min(n, len(all))]
}
