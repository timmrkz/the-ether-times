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
	// Causation is poured with the texts too, each word swapped for its kind
	// in information, so it is the same space one level up: it holds which
	// kinds stand beside which, and its bubbles are kinds of kinds. Asking it
	// says what kind of thing is missing. Asks is the learner of its rules,
	// as Rule is of information's.
	Causation *graph.Graph
	Rule      graph.Rule
	Asks      graph.Rule
	// Acts is the learner of behavior's rules: which two steps go together
	// and gather into one.
	Acts  graph.Rule
	reach int
	ways  []graph.Way
}

// memoryReach is how many places either side of a word it is connected to.
const memoryReach = 2

// bubbleMost is how many nodes a bubble holds at most, so that asking costs
// what a place holds and not what the space holds.
const bubbleMost = 32

// NewMemory is a space of as many nodes as the corpus has words, shaped by
// rule, causation shaped by asks and behavior by acts.
func NewMemory(words int, rule, asks, acts graph.Rule) *Memory {
	m := &Memory{Space: graph.New(), Behavior: graph.Behavior(), Causation: graph.New(), Rule: rule, Asks: asks, Acts: acts, reach: memoryReach}
	m.Space.Most, m.Causation.Most = bubbleMost, bubbleMost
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

// Pour takes a text into information, and its kinds into causation.
func (m *Memory) Pour(text []int32) {
	line := nodes(text)
	m.Space.Pour(line, m.reach, m.Rule)
	m.Causation.Pour(graph.Kinds(m.Space, m.Causation, line), m.reach, m.Asks)
}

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
	graph.Reward(m.Behavior, m.ways, truth, m.Acts)
	seen := func(i int) bool { return !gap.covered(i) }
	line, wrong := nodes(gap.Text), graph.Node(g.target[guess])
	m.Space.Taught(line, seen, gap.At, m.reach, truth, wrong, m.Rule)
	kinds := graph.Kinds(m.Space, m.Causation, append(line, truth, wrong))
	n := len(line)
	m.Causation.Taught(kinds[:n], seen, gap.At, m.reach, kinds[n], kinds[n+1], m.Asks)
}
