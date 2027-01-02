package graph

// Belongs is what the graph says of one question of its shape, each a share
// from 0 to 1. It is all a rule is shown. The question is whether the node n
// belongs in the bubble b, or where Connection says so, whether the
// connection from n to another node of a label should grow.
type Belongs struct {
	// Connection says the question is of a connection. Its shares are then
	// Tie and Back as they are, Members the share of n's connections of the
	// label that lead to the other node, and Overlap how much the bubbles
	// around the two overlap.
	Connection bool
	// Tie is how alike the places n and the node b is around stand in are, as
	// Graph.Alike has it, and Back how common n is beside that node, the
	// smaller of the two over the larger, so that a word as common as the one
	// it stands in for tells apart from a rare one.
	Tie, Back float32
	// Members is the share of b's members n stands alike with.
	Members float32
	// Overlap is the share of the bubble around n that is in b as well.
	Overlap float32
	// In says whether n is in b already.
	In bool
}

// Shares are what the graph says, each a share from 0 to 1, In and
// Connection as 1 or 0.
func (f Belongs) Shares() [6]float32 {
	in, of := float32(0), float32(0)
	if f.In {
		in = 1
	}
	if f.Connection {
		of = 1
	}
	return [6]float32{f.Tie, f.Back, f.Members, f.Overlap, in, of}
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
	f := Belongs{Tie: g.Alike(n, c), In: g.In(n, b)}
	if x, y := g.nodes[n].total, g.nodes[c].total; max(x, y) > 0 {
		f.Back = min(x, y) / max(x, y)
	}
	if m := g.members[b]; len(m) > 0 {
		alike := 0
		for _, o := range m {
			if o.n != n && g.Alike(n, o.n) > 0 {
				alike++
			}
		}
		f.Members = float32(alike) / float32(len(m))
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

// Joining is what the graph says of the connection from a to b of label.
func (g *Graph) Joining(a, b Node, label Label) Belongs {
	f := Belongs{Connection: true, Tie: g.Tie(a, b), Back: g.Tie(b, a), In: g.Strength(a, b, label) > 0}
	if s := g.nodes[a].sums[label]; s > 0 {
		f.Members = g.Strength(a, b, label) / s
	}
	if x, y := g.around[a], g.around[b]; x >= 0 && y >= 0 && len(g.members[x]) > 0 {
		both := 0
		for _, o := range g.members[x] {
			if g.In(o.n, y) {
				both++
			}
		}
		f.Overlap = float32(both) / float32(len(g.members[x]))
	}
	return f
}

// Reshape asks rule whether n belongs in the bubble b, and puts it in where
// it says so, or takes it out where, on average over the times it was asked
// since n joined, it is no more sure of yes than of no: so dense places settle and thin ones keep
// moving, see settled.
func (g *Graph) Reshape(n, b Node, rule Rule) {
	sure, in := g.settled(n, b, float32(rule.Holds(g.Belonging(n, b))))
	switch {
	case !in && sure >= 0.5:
		g.Join(n, b, sure)
	case in && sure <= 0.5:
		// No more sure that it belongs than that it does not.
		g.Leave(n, b)
	}
}
