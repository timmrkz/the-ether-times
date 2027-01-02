// Package space is the one kind of space the memory of the Laboratory is made
// of. Information, behavior and causation are three of it, the same code, and
// only what is poured into each differs. A space is two structures that work
// together. The graph is nodes and the connections between them, each with a
// label, how many places apart the two stood, and a strength. The bubbles sit
// over the graph: the bubble around a node holds the nodes that can stand in
// its place, those that stood in the same slot beside the same neighbours. A
// bubble is a node too, so bubbles overlap, a node is in many, and a space
// poured with bubbles holds bubbles of bubbles.
//
// Each space has a learner of its own, its Rule. Pouring asks it whether each
// connection grows and whether each node joins a bubble, and so reshapes both
// structures. Asking and being told the truth corrects it. The space holds
// what was poured, the rule only how to shape it, and it never sees a text.
package space

import "slices"

// Node is a node of a space.
type Node int32

// Label is how many places after the node a connection leaves from the node
// it leads to stood, negative for before.
type Label int16

// top is how many of the strongest connections of each label a node keeps in
// order, to find the nodes that stood in the same slot without reading all of
// them. It only bounds the cost.
const top = 8

// node is what a space keeps of one node.
type node struct {
	by    map[Label]map[Node]float32
	sums  map[Label]float32
	best  map[Label][]Node
	to    map[Node]float32
	total float32
}

// pair is a node and a bubble it is in.
type pair struct{ n, b Node }

// member is a node in a bubble, with how sure the rule was that it belongs.
type member struct {
	n    Node
	sure float32
}

// Space is one space.
type Space struct {
	nodes   []node
	around  []Node
	center  []Node
	members map[Node][]member
	of      [][]Node
	// sureOf is how sure the rule was of each node in each bubble, to look it
	// up at once.
	sureOf map[pair]float32
	// Rule is the learner of this space's rules.
	Rule Rule
	// Reach is how many places either side a line's nodes are connected.
	Reach int
	// Levels is how many levels of a line are poured: 1 for the line alone,
	// 2 for the bubbles of its nodes as well, and so on.
	Levels int
	// Most is how many nodes a bubble holds at most, 0 for no end. It only
	// bounds the cost: a node the rule is surer of takes the place of the one
	// it is least sure of.
	Most int
}

// New is an empty space shaped by rule.
func New(rule Rule, reach, most int) *Space {
	return &Space{members: map[Node][]member{}, sureOf: map[pair]float32{}, Rule: rule, Reach: reach, Most: most, Levels: 1}
}

// Add adds a node and gives its number.
func (s *Space) Add() Node {
	n := Node(len(s.nodes))
	s.nodes = append(s.nodes, node{by: map[Label]map[Node]float32{}, sums: map[Label]float32{}, best: map[Label][]Node{}, to: map[Node]float32{}})
	s.around = append(s.around, -1)
	s.center = append(s.center, -1)
	s.of = append(s.of, nil)
	return n
}

// Nodes is how many nodes the space holds, bubbles among them.
func (s *Space) Nodes() int { return len(s.nodes) }

// Connect makes the connection from a to b of label stronger by by.
func (s *Space) Connect(a, b Node, label Label, by float32) {
	n := &s.nodes[a]
	m := n.by[label]
	if m == nil {
		m = map[Node]float32{}
		n.by[label] = m
	}
	m[b] += by
	n.sums[label] += by
	n.to[b] += by
	n.total += by
	// The strongest stay in order: b moves up past those weaker than it now.
	best := n.best[label]
	i := slices.Index(best, b)
	switch {
	case i >= 0:
	case len(best) < top:
		best = append(best, b)
		i = len(best) - 1
	case m[best[len(best)-1]] < m[b]:
		i = len(best) - 1
		best[i] = b
	}
	for ; i > 0 && (m[best[i-1]] < m[best[i]] || m[best[i-1]] == m[best[i]] && best[i-1] > best[i]); i-- {
		best[i-1], best[i] = best[i], best[i-1]
	}
	n.best[label] = best
}

// Strength is how strong the connection from a to b of label is.
func (s *Space) Strength(a, b Node, label Label) float32 { return s.nodes[a].by[label][b] }

// Share is the connection from a to b of label as a share of all of that label
// that leave a.
func (s *Space) Share(a, b Node, label Label) float32 {
	if sum := s.nodes[a].sums[label]; sum > 0 {
		return s.nodes[a].by[label][b] / sum
	}
	return 0
}

// Tie is how strong all connections from a to b are together, as a share of
// all that leave a.
func (s *Space) Tie(a, b Node) float32 {
	if n := &s.nodes[a]; n.total > 0 {
		return n.to[b] / n.total
	}
	return 0
}

// Each calls f for every connection leaving n of label, with its share of all
// of that label.
func (s *Space) Each(n Node, label Label, f func(to Node, share float32)) {
	sum := s.nodes[n].sums[label]
	if sum == 0 {
		return
	}
	for to, w := range s.nodes[n].by[label] {
		f(to, w/sum)
	}
}

// Best are the strongest nodes a connection of label leads to from n, the
// strongest first, not to be changed.
func (s *Space) Best(n Node, label Label) []Node { return s.nodes[n].best[label] }

// Around is the bubble around n, made the first time it is asked for. It holds
// n itself, for sure.
func (s *Space) Around(n Node) Node {
	if b := s.around[n]; b >= 0 {
		return b
	}
	b := s.Add()
	s.around[n], s.center[b] = b, n
	s.join(n, b, 1)
	return b
}

// Bubble is the bubble around n, and whether there is one yet.
func (s *Space) Bubble(n Node) (Node, bool) { return s.around[n], s.around[n] >= 0 }

// Center is the node the bubble b is around, and whether b is a bubble.
func (s *Space) Center(b Node) (Node, bool) { return s.center[b], s.center[b] >= 0 }

func (s *Space) join(n, b Node, sure float32) {
	ms := s.members[b]
	if _, ok := s.sureOf[pair{n, b}]; ok {
		i := slices.IndexFunc(ms, func(m member) bool { return m.n == n })
		ms[i].sure = sure
		s.sureOf[pair{n, b}] = sure
		s.sortOf(n, slices.Index(s.of[n], b))
		return
	}
	if s.Most > 0 && len(ms) >= s.Most {
		least := s.least(b)
		if least < 0 || ms[least].sure >= sure {
			return
		}
		s.leave(ms[least].n, b)
		ms = s.members[b]
	}
	s.members[b] = append(ms, member{n, sure})
	s.of[n] = append(s.of[n], b)
	s.sureOf[pair{n, b}] = sure
	s.sortOf(n, len(s.of[n])-1)
}

// sortOf moves the bubble at i of the bubbles n is in to its place, so they
// stand the surest first.
func (s *Space) sortOf(n Node, i int) {
	of := s.of[n]
	before := func(x, y Node) bool {
		a, b := s.sure(n, x), s.sure(n, y)
		return a > b || a == b && x < y
	}
	for ; i > 0 && before(of[i], of[i-1]); i-- {
		of[i-1], of[i] = of[i], of[i-1]
	}
	for ; i < len(of)-1 && before(of[i+1], of[i]); i++ {
		of[i+1], of[i] = of[i], of[i+1]
	}
}

// least is the index of the member of b the rule is least sure of, the node it
// is around never, -1 for none.
func (s *Space) least(b Node) int {
	least := -1
	for i, m := range s.members[b] {
		if m.n != s.center[b] && (least < 0 || m.sure < s.members[b][least].sure) {
			least = i
		}
	}
	return least
}

func (s *Space) leave(n, b Node) {
	if s.center[b] == n {
		return
	}
	if _, ok := s.sureOf[pair{n, b}]; !ok {
		return
	}
	delete(s.sureOf, pair{n, b})
	s.members[b] = slices.DeleteFunc(s.members[b], func(m member) bool { return m.n == n })
	s.of[n] = slices.DeleteFunc(s.of[n], func(m Node) bool { return m == b })
}

// In says whether n is in the bubble b.
func (s *Space) In(n, b Node) bool {
	_, ok := s.sureOf[pair{n, b}]
	return ok
}

// Members calls f for each node in the bubble b, with how sure the rule was of
// it as a share of how sure it was of all of them.
func (s *Space) Members(b Node, f func(n Node, share float32)) {
	sum := float32(0)
	for _, m := range s.members[b] {
		sum += m.sure
	}
	for _, m := range s.members[b] {
		f(m.n, m.sure/sum)
	}
}

// Size is how many nodes the bubble b holds.
func (s *Space) Size(b Node) int { return len(s.members[b]) }

// Of calls f for each bubble n is in, with how sure the rule was of it as a
// share of all of them, the bubble around n itself among them.
func (s *Space) Of(n Node, f func(b Node, share float32)) {
	sum := float32(0)
	for _, b := range s.of[n] {
		sum += s.sure(n, b)
	}
	for _, b := range s.of[n] {
		f(b, s.sure(n, b)/sum)
	}
}

// Kinds are the bubbles n is in, the surest first, at most most of them, not
// to be changed.
func (s *Space) Kinds(n Node, most int) []Node { return s.of[n][:min(most, len(s.of[n]))] }

// Sure is how sure the rule was that n belongs in b, 0 where it is not in it.
func (s *Space) Sure(n, b Node) float32 { return s.sure(n, b) }

func (s *Space) sure(n, b Node) float32 { return s.sureOf[pair{n, b}] }

// Counts are how many nodes, bubbles, connections and places in bubbles the
// space holds, for the page.
func (s *Space) Counts() (nodes, bubbles, connections, placed int) {
	for i := range s.nodes {
		if s.center[i] >= 0 {
			bubbles++
		}
		for _, m := range s.nodes[i].by {
			connections += len(m)
		}
	}
	for _, ms := range s.members {
		placed += len(ms)
	}
	return len(s.nodes) - bubbles, bubbles, connections, placed
}
