package graph

// Lamp holds the light on the nodes of a space while one place is asked.
type Lamp struct {
	On    []float32
	lit   []Node
	space *Graph
}

// NewLamp is a lamp for g.
func NewLamp(g *Graph) *Lamp { return &Lamp{space: g} }

// Give adds light to n.
func (l *Lamp) Give(n Node, by float32) {
	if int(n) >= len(l.On) {
		l.On = append(l.On, make([]float32, l.space.Nodes()-len(l.On))...)
	}
	if l.On[n] == 0 {
		l.lit = append(l.lit, n)
	}
	l.On[n] += by
}

// Lit are the nodes with light on them, not to be changed.
func (l *Lamp) Lit() []Node { return l.lit }

// Dark takes all light away.
func (l *Lamp) Dark() {
	for _, n := range l.lit {
		l.On[n] = 0
	}
	l.lit = l.lit[:0]
}

// Step is one way light goes on from a lit node.
type Step int

const (
	// Follow goes along the connections of the label that lead to the place
	// asked.
	Follow Step = iota
	// Into goes into the bubble around the node, to all it holds.
	Into
	Steps
)

// Shine lights what a line says of the place at: each node that can be seen
// within reach gives its light on, by the step asked, as a share of all it has.
// Follow shares it out over its connections of the label that leads to at, and
// Into over the members of the bubble around it, by how sure the rule was of
// each. Light given by each step is kept apart in the lamps, one for each.
func (g *Graph) Shine(line []Node, seen func(int) bool, at, reach int, lamps [Steps]*Lamp) {
	for i := max(0, at-reach); i <= min(len(line)-1, at+reach); i++ {
		if i == at || !seen(i) {
			continue
		}
		w := line[i]
		if m := g.nodes[w].by[Label(at-i)]; len(m) > 0 {
			sum := float32(0)
			for _, s := range m {
				sum += s
			}
			for to, s := range m {
				lamps[Follow].Give(to, s/sum)
			}
		}
		if b := g.around[w]; b >= 0 {
			sum := float32(0)
			for _, m := range g.members[b] {
				if m.n != w {
					sum += m.sure
				}
			}
			for _, m := range g.members[b] {
				if m.n != w && sum > 0 {
					lamps[Into].Give(m.n, m.sure/sum)
				}
			}
		}
	}
}

// Taught corrects rule where the light of Into went astray at the place at:
// the truth belongs in the bubbles around the nodes seen within reach, and the
// guess the bubbles gave light to in its place does not, where it was not the
// truth.
func (g *Graph) Taught(line []Node, seen func(int) bool, at, reach int, truth, guess Node, rule Rule) {
	for i := max(0, at-reach); i <= min(len(line)-1, at+reach); i++ {
		if i == at || !seen(i) {
			continue
		}
		b := g.around[line[i]]
		if b < 0 {
			continue
		}
		rule.Correct(g.Belonging(truth, b), true)
		if guess != truth && g.In(guess, b) {
			rule.Correct(g.Belonging(guess, b), false)
		}
	}
}
