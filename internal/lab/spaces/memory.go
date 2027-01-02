package spaces

import (
	"ethertimes/internal/lab/graph"
)

// Memory is the information space and the learner of its rule, as the gym
// asks it. Every word is a node, and the texts poured in shape the space. The
// gym asks it what stands at a covered place and tells it the truth after,
// and that corrects the rule.
type Memory struct {
	Space *graph.Graph
	Rule  graph.Rule
	reach int
	lamps [graph.Steps]*graph.Lamp
}

// bubbleMost is how many nodes a bubble holds at most, so that asking costs
// what a place holds and not what the space holds.
const bubbleMost = 32

// NewMemory is a space of as many nodes as the corpus has words, shaped by
// rule.
func NewMemory(words int, rule graph.Rule) *Memory {
	m := &Memory{Space: graph.New(), Rule: rule, reach: 2}
	m.Space.Most = bubbleMost
	for range words {
		m.Space.Add()
	}
	for i := range m.lamps {
		m.lamps[i] = graph.NewLamp(m.Space)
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

// Expect adds to scores how bright each word guessed stands at the gap, the
// light of each step as a share of all it gave.
func (m *Memory) Expect(g *Gym, gap Gap, scores []float32) {
	line := nodes(gap.Text)
	seen := func(i int) bool { return !gap.covered(i) }
	for _, l := range m.lamps {
		l.Dark()
	}
	m.Space.Shine(line, seen, gap.At, m.reach, m.lamps)
	for _, l := range m.lamps {
		sum := float32(0)
		for _, n := range l.Lit() {
			sum += l.On[n]
		}
		if sum == 0 {
			continue
		}
		for _, n := range l.Lit() {
			if i := g.guess[n]; i >= 0 {
				scores[i] += l.On[n] / sum
			}
		}
	}
}

// Correct tells the memory the truth at the gap after it guessed guess, the
// index of a word guessed.
func (m *Memory) Correct(g *Gym, gap Gap, guess int) {
	line := nodes(gap.Text)
	seen := func(i int) bool { return !gap.covered(i) }
	m.Space.Taught(line, seen, gap.At, m.reach, graph.Node(g.target[gap.Truth]), graph.Node(g.target[guess]), m.Rule)
}
