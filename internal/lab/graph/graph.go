// Package graph is one space of the small memory of the Laboratory, the same
// code for each of the three: information, behavior and causation. A space is
// nodes, connections between them that carry a strength, and bubbles. A bubble
// is a node too, the surroundings of one node, and it holds the nodes that
// belong there, so bubbles overlap, and a bubble can hold bubbles. Pouring
// strengthens connections, and the bubbles of what was poured are reshaped:
// whether a node belongs in a bubble is a rule, which a learner decides from
// what the graph says of the two, and asking teaches that learner. The graph
// holds what was poured in, the learners only how to use it. It knows no text.
package graph

import (
	"cmp"
	"slices"
)

// Node is a node of a space, a number of its own.
type Node int32

// Label says what kind of connection leads from one node to another. What the
// labels are is the caller's: for the words of a text how many places apart
// they stood.
type Label int16

// edge is a connection leaving a node.
type edge struct {
	to    Node
	label Label
}

// Graph is one space.
type Graph struct {
	out []map[edge]float32
	// total is how strong all connections leaving each node are together.
	total []float32
	// around is the bubble around each node, -1 for none yet, and of the
	// bubbles each node is in. A bubble's members are in members.
	around  []Node
	members map[Node][]Node
	of      [][]Node
	// center is the node a bubble is around, -1 for a node that is no bubble.
	center []Node
}

// New is an empty space.
func New() *Graph { return &Graph{members: map[Node][]Node{}} }

// Add adds a node and gives its number.
func (g *Graph) Add() Node {
	n := Node(len(g.out))
	g.out = append(g.out, map[edge]float32{})
	g.total = append(g.total, 0)
	g.around = append(g.around, -1)
	g.of = append(g.of, nil)
	g.center = append(g.center, -1)
	return n
}

// Nodes is how many nodes the space holds, bubbles among them.
func (g *Graph) Nodes() int { return len(g.out) }

// Connect makes the connection from a to b of label stronger by by.
func (g *Graph) Connect(a, b Node, label Label, by float32) {
	g.out[a][edge{b, label}] += by
	g.total[a] += by
}

// Strength is how strong the connection from a to b of label is.
func (g *Graph) Strength(a, b Node, label Label) float32 { return g.out[a][edge{b, label}] }

// Tie is how strong all connections from a to b are together, as a share of all
// that leave a, from 0 to 1.
func (g *Graph) Tie(a, b Node) float32 {
	if g.total[a] == 0 {
		return 0
	}
	sum := float32(0)
	for e, s := range g.out[a] {
		if e.to == b {
			sum += s
		}
	}
	return sum / g.total[a]
}

// Connection is one connection, as Out gives it.
type Connection struct {
	To       Node
	Label    Label
	Strength float32
}

// Out is every connection leaving n, the strongest first.
func (g *Graph) Out(n Node) []Connection {
	out := make([]Connection, 0, len(g.out[n]))
	for e, s := range g.out[n] {
		out = append(out, Connection{e.to, e.label, s})
	}
	slices.SortFunc(out, func(a, b Connection) int {
		return cmp.Or(cmp.Compare(b.Strength, a.Strength), cmp.Compare(a.To, b.To), cmp.Compare(a.Label, b.Label))
	})
	return out
}

// Around is the bubble around n, made the first time it is asked for. It holds
// n itself.
func (g *Graph) Around(n Node) Node {
	if b := g.around[n]; b >= 0 {
		return b
	}
	b := g.Add()
	g.around[n], g.center[b] = b, n
	g.Join(n, b)
	return b
}

// Center is the node the bubble b is around, and whether b is a bubble.
func (g *Graph) Center(b Node) (Node, bool) { return g.center[b], g.center[b] >= 0 }

// Join puts n into the bubble b.
func (g *Graph) Join(n, b Node) {
	if g.In(n, b) {
		return
	}
	g.members[b] = append(g.members[b], n)
	g.of[n] = append(g.of[n], b)
}

// Leave takes n out of the bubble b. The node a bubble is around stays in it.
func (g *Graph) Leave(n, b Node) {
	if g.center[b] == n {
		return
	}
	g.members[b] = slices.DeleteFunc(g.members[b], func(m Node) bool { return m == n })
	g.of[n] = slices.DeleteFunc(g.of[n], func(m Node) bool { return m == b })
}

// In says whether n is in the bubble b.
func (g *Graph) In(n, b Node) bool { return slices.Contains(g.of[n], b) }

// Members are the nodes in the bubble b, not to be changed.
func (g *Graph) Members(b Node) []Node { return g.members[b] }

// Of are the bubbles n is in, not to be changed.
func (g *Graph) Of(n Node) []Node { return g.of[n] }
