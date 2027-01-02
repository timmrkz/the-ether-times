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

// connects says yes to every connection and no to every bubble.
type connects struct{}

func (connects) Holds(f Belongs) float64 {
	if f.Connection {
		return 1
	}
	return 0
}
func (connects) Correct(Belongs, bool) {}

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
	g.Pour(l, 2, connects{})
	g.Pour(l, 2, connects{})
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

// Light follows the connections that lead to the place asked, and goes into
// the bubbles of what is seen, and the rule is told that the truth belongs.
func TestLightReachesWhatStoodThere(t *testing.T) {
	t.Parallel()
	g := New()
	l := line(g, 4)
	g.Pour(l, 2, always(true))
	seen := func(i int) bool { return i != 2 }
	ways := Walk(g, Behavior(), New(), l, seen, 2, 2)
	if len(ways) != 39 {
		t.Errorf("light went %d ways, not the 39 of three steps at most", len(ways))
	}
	for _, w := range ways {
		if w.Steps[0] == Follow && w.Steps[1] == Stop && w.Gave[2] != 3 {
			t.Errorf("following the connections gives the covered node %v, not 3", w.Gave[2])
		}
	}
	if a := Answer(ways); a[2] == 0 {
		t.Errorf("the covered node is not lit")
	}
	told := &tally{}
	g.Taught(l, seen, 2, 2, 2, 0, told)
	if told.yes != 6 || told.no != 2 {
		t.Errorf("the rule is told yes %d and no %d times, not 6 and 2", told.yes, told.no)
	}
}

// Behavior takes more often the ways that led to the truth.
func TestBehaviorLearnsTheWaysThatLeadRight(t *testing.T) {
	t.Parallel()
	b := Behavior()
	right := Way{Steps: []Node{Follow, Stop}, Gave: map[Node]float32{1: 1}}
	wrong := Way{Steps: []Node{Into, Stop}, Gave: map[Node]float32{2: 1}}
	for range 10 {
		Reward(b, []Way{right, wrong}, 1)
	}
	if b.Tie(Start, Follow) <= b.Tie(Start, Into) {
		t.Errorf("following is taken %.2f of the time and going into bubbles %.2f", b.Tie(Start, Follow), b.Tie(Start, Into))
	}
}

type tally struct{ yes, no int }

func (*tally) Holds(Belongs) float64 { return 1 }
func (t *tally) Correct(_ Belongs, yes bool) {
	if yes {
		t.yes++
	} else {
		t.no++
	}
}

// What causation was told was missing beside a bubble, asking it gives light
// to, at the place asked.
func TestCausationAnswersWhatWasMissing(t *testing.T) {
	t.Parallel()
	g := New()
	l := line(g, 3)
	c := New()
	seen := func(i int) bool { return i != 1 }
	Asked(g, c, l, seen, 1, 1, 1)
	b := New()
	for range Steps {
		b.Add()
	}
	b.Connect(Start, Ask, 0, 1)
	b.Connect(Ask, Stop, 0, 1)
	ways := Walk(g, b, c, l, seen, 1, 1)
	if len(ways) != 1 || ways[0].Gave[1] != 2 {
		t.Errorf("asking causation went %+v", ways)
	}
}
