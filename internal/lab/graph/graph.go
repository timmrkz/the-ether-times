// Package graph is one space of the small memory of the Laboratory, the same
// code for each of the three: information, behavior and causation. A space is
// nodes, connections between them that carry a strength, and bubbles. A bubble
// is a node too, the kind of one node: it holds the nodes that stand where
// that node stands, beside the same neighbours, which can stand in for it, so
// bubbles overlap, and a bubble can hold bubbles. Pouring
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
// leave it are. top are the strongest connections of each label, the
// strongest first, at most topMost of them.
type node struct {
	by    map[Label]map[Node]float32
	sums  map[Label]float32
	to    map[Node]float32
	total float32
	top   map[Label][]Node
}

// topMost is how many of the strongest connections of each label a node
// keeps at hand, for which nodes stand where it stands.
const topMost = 8

// member is a node in a bubble, with how sure the rule was that it belongs,
// on average over the times it was asked since the node joined.
type member struct {
	n     Node
	sure  float32
	asked float32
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
	g.nodes = append(g.nodes, node{by: map[Label]map[Node]float32{}, sums: map[Label]float32{}, to: map[Node]float32{}, top: map[Label][]Node{}})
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
	n.top[label] = g.placed(n.top[label], b, m)
}

// placed is top with b where it belongs, at most topMost, the one that
// belongs most first, the lower node first among equals. How much a node
// belongs at the end of a connection is how strong it is times the share of
// all that node's connections that this one is, so that a node that stands
// everywhere does not crowd out one that stands here above all. Since that
// share changes as the node is poured elsewhere, the order is worked out
// anew each time.
func (g *Graph) placed(top []Node, b Node, m map[Node]float32) []Node {
	belongs := func(x Node) float32 { return m[x] * m[x] / (g.nodes[x].total + m[x]) }
	if !slices.Contains(top, b) {
		top = append(top, b)
	}
	slices.SortFunc(top, func(x, y Node) int { return cmp.Or(cmp.Compare(belongs(y), belongs(x)), cmp.Compare(x, y)) })
	return top[:min(len(top), topMost)]
}

// Strongest are the connections of label from n whose other end belongs there
// most, the most first, at most a few, not to be changed.
func (g *Graph) Strongest(n Node, label Label) []Node { return g.nodes[n].top[label] }

// Alike is how alike the places a and b stand in are, from 0 to 1: the share
// of the strongest connections of each label they have in common, but for
// the story they stood in, which says what they are about, not where they
// stand.
func (g *Graph) Alike(a, b Node) float32 {
	x, y := &g.nodes[a], &g.nodes[b]
	both, all := 0, 0
	for l, top := range x.top {
		if l == Story {
			continue
		}
		other := y.top[l]
		all += max(len(top), len(other))
		for _, n := range top {
			if slices.Contains(other, n) {
				both++
			}
		}
	}
	for l, other := range y.top {
		if _, ok := x.top[l]; !ok && l != Story {
			all += len(other)
		}
	}
	if all == 0 {
		return 0
	}
	return float32(both) / float32(all)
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

// Kind is the bubble that stands for what kind of node n is, shared by the
// nodes that stand in for each other: the bubble of the commonest node in n's
// own bubble, the lower node among equals, and -1 where n has no bubble yet.
func (g *Graph) Kind(n Node) Node {
	b := g.around[n]
	if b < 0 {
		return -1
	}
	rep := n
	for _, m := range g.members[b] {
		if t, r := g.nodes[m.n].total, g.nodes[rep].total; t > r || t == r && m.n < rep {
			rep = m.n
		}
	}
	if k := g.around[rep]; k >= 0 {
		return k
	}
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
	g.members[b] = append(ms, member{n, sure, 1})
	g.of[n] = append(g.of[n], b)
}

// settled is how sure the rule is, on average, that n belongs in b, with
// sure as the rule says now, and whether n is in b at all. Each time the
// rule is asked counts as much as every other, so a member asked about often,
// where the space is dense, settles, and one asked about seldom, where it is
// thin, keeps moving.
func (g *Graph) settled(n, b Node, sure float32) (float32, bool) {
	ms := g.members[b]
	i := slices.IndexFunc(ms, func(m member) bool { return m.n == n })
	if i < 0 {
		return sure, false
	}
	ms[i].asked++
	ms[i].sure += (sure - ms[i].sure) / ms[i].asked
	return ms[i].sure, true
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
