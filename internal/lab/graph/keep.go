package graph

import (
	"bytes"
	"cmp"
	"encoding/gob"
	"slices"
)

// kept is a space as a file holds it, all of it, so that what is added up
// later comes out as it would have without a stop.
type kept struct {
	By      []map[Label]map[Node]float32
	Sums    []map[Label]float32
	To      []map[Node]float32
	Total   []float32
	Around  []Node
	Center  []Node
	Members map[Node][]keptMember
	Of      [][]Node
	Most    int
}

type keptMember struct {
	N    Node
	Sure float32
}

// GobEncode keeps all the space holds.
func (g *Graph) GobEncode() ([]byte, error) {
	k := kept{Around: g.around, Center: g.center, Members: map[Node][]keptMember{}, Of: g.of, Most: g.Most}
	for _, n := range g.nodes {
		k.By, k.Sums, k.To, k.Total = append(k.By, n.by), append(k.Sums, n.sums), append(k.To, n.to), append(k.Total, n.total)
	}
	for b, ms := range g.members {
		for _, m := range ms {
			k.Members[b] = append(k.Members[b], keptMember{m.n, m.sure})
		}
	}
	var buf bytes.Buffer
	err := gob.NewEncoder(&buf).Encode(k)
	return buf.Bytes(), err
}

// GobDecode takes up the space as it was kept.
func (g *Graph) GobDecode(b []byte) error {
	var k kept
	if err := gob.NewDecoder(bytes.NewReader(b)).Decode(&k); err != nil {
		return err
	}
	*g = Graph{members: map[Node][]member{}, around: k.Around, center: k.Center, of: k.Of, Most: k.Most}
	for i := range k.By {
		n := node{by: k.By[i], sums: k.Sums[i], to: k.To[i], total: k.Total[i]}
		// gob leaves out a map with nothing in it.
		if n.by == nil {
			n.by = map[Label]map[Node]float32{}
		}
		if n.sums == nil {
			n.sums = map[Label]float32{}
		}
		if n.to == nil {
			n.to = map[Node]float32{}
		}
		// The strongest of each label are what the strengths say, the
		// lower node first among equals, as placed keeps them.
		n.top = map[Label][]Node{}
		for l, m := range n.by {
			top := make([]Node, 0, len(m))
			for to := range m {
				top = append(top, to)
			}
			slices.SortFunc(top, func(x, y Node) int { return cmp.Or(cmp.Compare(m[y], m[x]), cmp.Compare(x, y)) })
			n.top[l] = top[:min(len(top), topMost)]
		}
		g.nodes = append(g.nodes, n)
	}
	for len(g.of) < len(g.nodes) {
		g.of = append(g.of, nil)
	}
	for b, ms := range k.Members {
		for _, m := range ms {
			g.members[b] = append(g.members[b], member{m.N, m.Sure})
		}
	}
	return nil
}
