package space

import "testing"

// yes says yes to every question, and no says no to each.
type yes struct{}

func (yes) Holds(Shown) float64 { return 1 }
func (yes) Correct(Shown, bool) {}

type no struct{}

func (no) Holds(Shown) float64 { return 0 }
func (no) Correct(Shown, bool) {}

func spaceOf(rule Rule, n int) *Space {
	s := New(rule, 2, 0)
	for range n {
		s.Add()
	}
	return s
}

// Pouring connects the nodes within reach, both ways, labelled by how far apart
// they stood, and how much each grows is the rule's to say.
func TestPouringConnectsWhatStandsWithinReach(t *testing.T) {
	t.Parallel()
	s := spaceOf(yes{}, 4)
	s.Pour(Words([]Node{0, 1, 2, 3}))
	if s.Strength(0, 1, 1) != 1 || s.Strength(1, 0, -1) != 1 || s.Strength(0, 2, 2) != 1 {
		t.Errorf("connections %v %v %v", s.Strength(0, 1, 1), s.Strength(1, 0, -1), s.Strength(0, 2, 2))
	}
	if s.Strength(0, 3, 3) != 0 {
		t.Error("a node out of reach was connected")
	}
	n := spaceOf(no{}, 4)
	n.Pour(Words([]Node{0, 1, 2, 3}))
	if n.Strength(0, 1, 1) != 0 || n.Strength(0, 2, 2) != 0 {
		t.Error("connections grew where the rule said they grow by nothing")
	}
}

// Two nodes that stood in the same slot beside the same neighbours end up in
// each other's bubble, and a node that stood only beside them does not: a
// bubble holds what can stand in a node's place, not what stands next to it.
func TestABubbleHoldsWhatStoodInTheSameSlot(t *testing.T) {
	t.Parallel()
	// 0 and 4 both stand between 1 and 2, 3 only after them.
	s := spaceOf(yes{}, 5)
	s.Pour(Words([]Node{1, 0, 2, 3}))
	s.Pour(Words([]Node{1, 4, 2, 3}))
	b, _ := s.Bubble(4)
	if !s.In(0, b) {
		t.Error("what stood in the same slot is not in the bubble")
	}
	if s.In(1, b) || s.In(2, b) {
		t.Error("a neighbour is in the bubble")
	}
	if f := s.Belonging(0, b); f.Slot != 1 {
		t.Errorf("slot %.2f, want 1", f.Slot)
	}
}

// A full bubble keeps the members the rule is surest of.
func TestAFullBubbleKeepsWhatItIsSurestOf(t *testing.T) {
	t.Parallel()
	s := New(yes{}, 1, 2)
	for range 4 {
		s.Add()
	}
	b := s.Around(0)
	s.join(1, b, .6)
	s.join(2, b, .9)
	s.join(3, b, .5)
	if !s.In(0, b) || !s.In(2, b) || s.In(1, b) || s.In(3, b) {
		t.Errorf("members %v", s.members[b])
	}
}

// The strongest connections of a label are kept in order as they grow.
func TestTheStrongestConnectionsStayInOrder(t *testing.T) {
	t.Parallel()
	s := spaceOf(yes{}, top+3)
	for i := 1; i < top+3; i++ {
		s.Connect(0, Node(i), 1, float32(i))
	}
	best := s.Best(0, 1)
	if len(best) != top || best[0] != Node(top+2) || best[top-1] != 3 {
		t.Errorf("best %v", best)
	}
}

// With two levels, the bubbles of what was poured are poured as a line too, so
// bubbles are connected to bubbles and gather in bubbles of their own.
func TestBubblesGatherInBubbles(t *testing.T) {
	t.Parallel()
	s := spaceOf(yes{}, 7)
	s.Levels = 2
	// 0 and 4 stand in one slot, 5 and 6 in another.
	s.Pour(Words([]Node{1, 0, 2, 5, 3}))
	s.Pour(Words([]Node{1, 4, 2, 6, 3}))
	s.Pour(Words([]Node{1, 0, 2, 6, 3}))
	a, _ := s.Bubble(0)
	b, _ := s.Bubble(5)
	if s.Strength(a, b, 2) == 0 {
		t.Fatal("the bubbles of what was poured are not connected")
	}
	up, ok := s.Bubble(a)
	if !ok || s.Size(up) < 2 {
		t.Errorf("a bubble is in no bubble of bubbles")
	}
}

// Two nodes that come in a row again and again become a shape, a bubble of
// their own that holds both and knows which comes first, and a rule that says
// no makes none.
func TestWhatComesInARowBecomesAShape(t *testing.T) {
	t.Parallel()
	s := spaceOf(yes{}, 4)
	for range 3 {
		s.Pour(Words([]Node{0, 1, 2}))
	}
	b, ok := s.Shape(0, 1)
	if !ok || !s.In(0, b) || !s.In(1, b) {
		t.Fatalf("no shape of 0 then 1: %v %v", b, ok)
	}
	if p, _ := s.Parts(b); p != [2]Node{0, 1} {
		t.Errorf("parts %v", p)
	}
	if _, ok := s.Shape(1, 0); ok {
		t.Error("a shape of 1 then 0, which never came in that order")
	}
	n := spaceOf(no{}, 4)
	for range 3 {
		n.Pour(Words([]Node{0, 1, 2}))
	}
	if _, ok := n.Shape(0, 1); ok {
		t.Error("a shape where the rule said no")
	}
}
