package graph

import (
	"slices"
	"testing"
)

// always says the same to every question.
type always bool

func (a always) Holds(Belongs) float64 {
	if a {
		return 1
	}
	return 0
}
func (always) Correct(Belongs, bool) {}

func line(g *Graph, n int) []Node {
	for g.Nodes() < n {
		g.Add()
	}
	out := make([]Node, n)
	for i := range out {
		out[i] = Node(i)
	}
	return out
}

// Pouring connects the nodes of a line within reach both ways, labelled with
// how far apart they stand, and a line poured again makes them stronger.
func TestPouringConnectsWhatStandsTogether(t *testing.T) {
	t.Parallel()
	g := New()
	l := line(g, 5)
	g.Pour(l, 2, always(false))
	g.Pour(l, 2, always(false))
	if s := g.Strength(0, 2, 2); s != 2 {
		t.Errorf("0 to 2, two places on, is %v strong, not 2", s)
	}
	if s := g.Strength(2, 0, -2); s != 2 {
		t.Errorf("2 back to 0 is %v strong, not 2", s)
	}
	if s := g.Strength(0, 3, 3); s != 0 {
		t.Errorf("0 and 3 stand out of reach and are %v strong", s)
	}
	if tie := g.Tie(0, 1) + g.Tie(0, 2); tie != 1 {
		t.Errorf("all that leaves 0 adds up to %v, not 1", tie)
	}
}

// The bubble around a node holds what the rule says belongs there, and always
// the node itself, and bubbles overlap.
func TestBubblesHoldWhatTheRuleSays(t *testing.T) {
	t.Parallel()
	g := New()
	l := line(g, 4)
	g.Pour(l, 1, always(true))
	around1 := g.Around(1)
	if got := g.Members(around1); !slices.Equal(got, []Node{1, 0, 2}) {
		t.Errorf("the bubble around 1 holds %v", got)
	}
	if !g.In(2, g.Around(1)) || !g.In(2, g.Around(3)) {
		t.Errorf("2 is not in the bubbles around both its neighbours")
	}
	g.Pour(l, 1, always(false))
	if got := g.Members(around1); !slices.Equal(got, []Node{1}) {
		t.Errorf("told nothing belongs, the bubble around 1 holds %v", got)
	}
	if c, ok := g.Center(around1); !ok || c != 1 {
		t.Errorf("the bubble around 1 says it is around %d", c)
	}
}

// What the graph tells a rule are shares.
func TestBelongingIsShares(t *testing.T) {
	t.Parallel()
	g := New()
	l := line(g, 6)
	g.Pour(l, 2, always(true))
	for _, n := range l {
		for _, m := range l {
			f := g.Belonging(n, g.Around(m))
			for _, v := range []float32{f.Tie, f.Back, f.Members, f.Overlap} {
				if v < 0 || v > 1 {
					t.Fatalf("%d in the bubble around %d is told %+v", n, m, f)
				}
			}
		}
	}
}
