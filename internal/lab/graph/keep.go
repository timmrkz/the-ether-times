package graph

import (
	"bytes"
	"encoding/gob"
)

// kept is a space as a file holds it, all of it, so that what is added up
// later comes out as it would have without a stop.
type kept struct {
	By      []map[Label]map[Node]float32
	Sums    []map[Label]float32
	To      []map[Node]float32
	Total   []float32
	Top     []map[Label][]Node
	Around  []Node
	Center  []Node
	Members map[Node][]keptMember
	Of      [][]Node
	Most    int
}

type keptMember struct {
	N     Node
	Sure  float32
	Asked float32
}

// GobEncode keeps all the space holds.
func (g *Graph) GobEncode() ([]byte, error) {
	k := kept{Around: g.around, Center: g.center, Members: map[Node][]keptMember{}, Of: g.of, Most: g.Most}
	for _, n := range g.nodes {
		k.By, k.Sums, k.To, k.Total, k.Top = append(k.By, n.by), append(k.Sums, n.sums), append(k.To, n.to), append(k.Total, n.total), append(k.Top, n.top)
	}
	for b, ms := range g.members {
		for _, m := range ms {
			k.Members[b] = append(k.Members[b], keptMember{m.n, m.sure, m.asked})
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
		// Which belong most was worked out as they were poured, and is
		// kept as it was.
		n.top = k.Top[i]
		if n.top == nil {
			n.top = map[Label][]Node{}
		}
		g.nodes = append(g.nodes, n)
	}
	for len(g.of) < len(g.nodes) {
		g.of = append(g.of, nil)
	}
	for b, ms := range k.Members {
		for _, m := range ms {
			g.members[b] = append(g.members[b], member{m.N, m.Sure, m.Asked})
		}
	}
	return nil
}
