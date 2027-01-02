package spaces

import (
	"ethertimes/internal/lab/graph"
)

// Memory is the information space, the behavior space, the causation space
// and the learner of their rules, as the gym asks them. Every word is a node of information, and
// the texts poured in shape it. The gym asks information alone what stands at
// a covered place, and information asks behavior which ways the light takes,
// and causation, where a way asks it, what kind of thing is missing. The
// truth, told after, rewards the ways that led to it, tells causation what
// kind it was, and corrects the rule.
type Memory struct {
	Space    *graph.Graph
	Behavior *graph.Graph
	// Causation holds, of each bubble of information, which bubbles the
	// thing missing beside it was in, by how far it stood.
	Causation *graph.Graph
	Rule      graph.Rule
	reach     int
	ways      []graph.Way
}

// memoryReach is how many places either side of a word it is connected to.
const memoryReach = 2

// bubbleMost is how many nodes a bubble holds at most, so that asking costs
// what a place holds and not what the space holds.
const bubbleMost = 32

// NewMemory is a space of as many nodes as the corpus has words, shaped by
// rule.
func NewMemory(words int, rule graph.Rule) *Memory {
	m := &Memory{Space: graph.New(), Behavior: graph.Behavior(), Causation: graph.New(), Rule: rule, reach: memoryReach}
	m.Space.Most = bubbleMost
	for range words {
		m.Space.Add()
	}
	return m
}

func nodes(text []int32) []graph.Node {
	out := make([]graph.Node, len(text))
	for i, w := range text {
		out[i] = graph.Node(w)
	}
	return out
}

// Pour takes a text into the space.
func (m *Memory) Pour(text []int32) { m.Space.Pour(nodes(text), m.reach, m.Rule) }

// Expect adds to scores how bright each word guessed stands at the gap.
func (m *Memory) Expect(g *Gym, gap Gap, scores []float32) {
	seen := func(i int) bool { return !gap.covered(i) }
	m.ways = graph.Walk(m.Space, m.Behavior, m.Causation, nodes(gap.Text), seen, gap.At, m.reach)
	for n, v := range graph.Answer(m.ways) {
		if i := g.guess[n]; i >= 0 {
			scores[i] += v
		}
	}
}

// Correct tells the memory the truth at the gap it was last asked, after it
// guessed guess, the index of a word guessed.
func (m *Memory) Correct(g *Gym, gap Gap, guess int) {
	truth := graph.Node(g.target[gap.Truth])
	graph.Reward(m.Behavior, m.ways, truth)
	seen := func(i int) bool { return !gap.covered(i) }
	graph.Asked(m.Space, m.Causation, nodes(gap.Text), seen, gap.At, m.reach, truth)
	m.Space.Taught(nodes(gap.Text), seen, gap.At, m.reach, truth, graph.Node(g.target[guess]), m.Rule)
}
