package graph

// Belongs is what the graph says of whether the node n belongs in the bubble
// b, each a share from 0 to 1. It is all a rule of bubbles is shown.
type Belongs struct {
	// Tie is how strongly n is tied to the node b is around, and Back how
	// strongly that node is tied to n, as Graph.Tie has it.
	Tie, Back float32
	// Members is the share of b's members n is tied to either way.
	Members float32
	// Overlap is the share of the bubble around n that is in b as well.
	Overlap float32
	// In says whether n is in b already.
	In bool
}

// Shares are what the graph says, each a share from 0 to 1, In as 1 or 0.
func (f Belongs) Shares() [5]float32 {
	in := float32(0)
	if f.In {
		in = 1
	}
	return [5]float32{f.Tie, f.Back, f.Members, f.Overlap, in}
}

// Rule is a learner of one rule of a space: it is shown what the graph says,
// and says yes or no, and asking corrects it. The Tsetlin Machine, a small
// network and counting are each one.
type Rule interface {
	// Holds says how sure it is that the answer is yes, from 0 to 1.
	Holds(f Belongs) float64
	// Correct teaches it the answer of f.
	Correct(f Belongs, yes bool)
}

// Belonging is what the graph says of n and the bubble b.
func (g *Graph) Belonging(n, b Node) Belongs {
	c := g.center[b]
	f := Belongs{Tie: g.Tie(n, c), Back: g.Tie(c, n), In: g.In(n, b)}
	if m := g.members[b]; len(m) > 0 {
		tied := 0
		for _, o := range m {
			if o.n != n && (g.Tie(n, o.n) > 0 || g.Tie(o.n, n) > 0) {
				tied++
			}
		}
		f.Members = float32(tied) / float32(len(m))
	}
	if a := g.around[n]; a >= 0 && len(g.members[a]) > 0 {
		both := 0
		for _, o := range g.members[a] {
			if g.In(o.n, b) {
				both++
			}
		}
		f.Overlap = float32(both) / float32(len(g.members[a]))
	}
	return f
}

// Reshape asks rule whether n belongs in the bubble b, and puts it in or takes
// it out as the rule says.
func (g *Graph) Reshape(n, b Node, rule Rule) {
	if sure := rule.Holds(g.Belonging(n, b)); sure >= 0.5 {
		g.Join(n, b, float32(sure))
	} else {
		g.Leave(n, b)
	}
}
