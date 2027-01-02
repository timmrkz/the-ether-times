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

// node is what a space keeps of one node: its connections by label, how
// strong all of them to each other node are together, and how strong all that
// leave it are.
type node struct {
	by    map[Label]map[Node]float32
	sums  map[Label]float32
	to    map[Node]float32
	total float32
}

// member is a node in a bubble, with how sure the rule was that it belongs.
type member struct {
	n    Node
	sure float32
}

// Graph is one space.
type Graph struct {
	nodes []node
	// around is the bubble around each node, -1 for none yet, and of the
	// bubbles each node is in. A bubble's members are in members.
	around  []Node
	members map[Node][]member
	of      [][]Node
	// center is the node a bubble is around, -1 for a node that is no bubble.
	center []Node
	// Most is how many nodes a bubble holds at most, 0 for no end. A node
	// the rule is surer of takes the place of the one it is least sure of.
	Most int
}

// New is an empty space.
func New() *Graph { return &Graph{members: map[Node][]member{}} }

// Add adds a node and gives its number.
func (g *Graph) Add() Node {
	n := Node(len(g.nodes))
	g.nodes = append(g.nodes, node{by: map[Label]map[Node]float32{}, sums: map[Label]float32{}, to: map[Node]float32{}})
	g.around = append(g.around, -1)
	g.of = append(g.of, nil)
	g.center = append(g.center, -1)
	return n
}

// Nodes is how many nodes the space holds, bubbles among them.
func (g *Graph) Nodes() int { return len(g.nodes) }

// Connect makes the connection from a to b of label stronger by by.
func (g *Graph) Connect(a, b Node, label Label, by float32) {
	n := &g.nodes[a]
	m := n.by[label]
	if m == nil {
		m = map[Node]float32{}
		n.by[label] = m
	}
	m[b] += by
	n.sums[label] += by
	n.to[b] += by
	n.total += by
}

// Strength is how strong the connection from a to b of label is.
func (g *Graph) Strength(a, b Node, label Label) float32 { return g.nodes[a].by[label][b] }

// Tie is how strong all connections from a to b are together, as a share of all
// that leave a, from 0 to 1.
func (g *Graph) Tie(a, b Node) float32 {
	n := &g.nodes[a]
	if n.total == 0 {
		return 0
	}
	return n.to[b] / n.total
}

// Connection is one connection, as Out gives it.
type Connection struct {
	To       Node
	Label    Label
	Strength float32
}

// Out is every connection leaving n, the strongest first.
func (g *Graph) Out(n Node) []Connection {
	var out []Connection
	for l, m := range g.nodes[n].by {
		for to, s := range m {
			out = append(out, Connection{to, l, s})
		}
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
	g.Join(n, b, 1)
	return b
}

// Center is the node the bubble b is around, and whether b is a bubble.
func (g *Graph) Center(b Node) (Node, bool) { return g.center[b], g.center[b] >= 0 }

// Join puts n into the bubble b, sure as the rule was that it belongs. Where
// the bubble is full, n takes the place of the member the rule was least sure
// of, if it is surer.
func (g *Graph) Join(n, b Node, sure float32) {
	ms := g.members[b]
	if i := slices.IndexFunc(ms, func(m member) bool { return m.n == n }); i >= 0 {
		ms[i].sure = sure
		return
	}
	if g.Most > 0 && len(ms) >= g.Most {
		least := -1
		for i, m := range ms {
			if m.n != g.center[b] && (least < 0 || m.sure < ms[least].sure) {
				least = i
			}
		}
		if least < 0 || ms[least].sure >= sure {
			return
		}
		g.Leave(ms[least].n, b)
		ms = g.members[b]
	}
	g.members[b] = append(ms, member{n, sure})
	g.of[n] = append(g.of[n], b)
}

// Leave takes n out of the bubble b. The node a bubble is around stays in it.
func (g *Graph) Leave(n, b Node) {
	if g.center[b] == n {
		return
	}
	g.members[b] = slices.DeleteFunc(g.members[b], func(m member) bool { return m.n == n })
	g.of[n] = slices.DeleteFunc(g.of[n], func(m Node) bool { return m == b })
}

// In says whether n is in the bubble b.
func (g *Graph) In(n, b Node) bool { return slices.Contains(g.of[n], b) }

// Members are the nodes in the bubble b.
func (g *Graph) Members(b Node) []Node {
	out := make([]Node, len(g.members[b]))
	for i, m := range g.members[b] {
		out[i] = m.n
	}
	return out
}

// Of are the bubbles n is in, not to be changed.
func (g *Graph) Of(n Node) []Node { return g.of[n] }
