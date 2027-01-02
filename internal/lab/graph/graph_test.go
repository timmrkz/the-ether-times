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
	if s, story := g.Strength(0, 3, 3), g.Strength(0, 3, Story); s != 0 || story != 2 {
		t.Errorf("0 and 3 stand out of reach and are %v strong, and %v as of one story, not 2", s, story)
	}
	if tie := g.Tie(0, 1) + g.Tie(0, 2) + g.Tie(0, 3) + g.Tie(0, 4); tie != 1 {
		t.Errorf("all that leaves 0 adds up to %v, not 1", tie)
	}
}

// The bubble of a node holds what stood where it stands, between the same
// neighbours, as the rule says, not what stood near it, and always the node
// itself.
func TestBubblesHoldWhatStandsInForTheirNode(t *testing.T) {
	t.Parallel()
	g := New()
	line(g, 5)
	for _, l := range [][]Node{{0, 1, 2}, {0, 3, 2}, {0, 1, 2}} {
		g.Pour(l, 1, always(true))
	}
	around1 := g.Around(1)
	if got := g.Members(around1); !slices.Equal(got, []Node{1, 3}) {
		t.Errorf("the bubble of 1 holds %v, not 1 and 3, which stood between 0 and 2 too", got)
	}
	if !g.In(1, g.Around(3)) || g.In(0, around1) || g.In(2, around1) {
		t.Errorf("3 holds %v, and 1 holds %v", g.Members(g.Around(3)), g.Members(around1))
	}
	if a := g.Alike(1, 3); a != 1 {
		t.Errorf("1 and 3 stand alike %v, not 1", a)
	}
	g.Pour([]Node{0, 1, 2}, 1, always(false))
	if got := g.Members(around1); !slices.Equal(got, []Node{1}) {
		t.Errorf("told nothing belongs, the bubble of 1 holds %v", got)
	}
	if c, ok := g.Center(around1); !ok || c != 1 {
		t.Errorf("the bubble of 1 says it is around %d", c)
	}
}

// A node keeps at hand the connections of each label whose other end belongs
// there most, in order, a node that stands everywhere less than one that
// stands there above all, and a space taken up again keeps them the same.
func TestTheStrongestStayInOrder(t *testing.T) {
	t.Parallel()
	g := New()
	line(g, 12)
	for to := Node(1); to < 12; to++ {
		for range int(to) {
			g.Connect(0, to, 1, 1)
		}
	}
	g.Connect(0, 2, 1, 20)
	want := []Node{2, 11, 10, 9, 8, 7, 6, 5}
	if got := g.Strongest(0, 1); !slices.Equal(got, want) {
		t.Errorf("the strongest are %v, not %v", got, want)
	}
	b, err := g.GobEncode()
	again := New()
	if err == nil {
		err = again.GobDecode(b)
	}
	if got := again.Strongest(0, 1); err != nil || !slices.Equal(got, want) {
		t.Errorf("taken up again, with %v, the strongest are %v", err, got)
	}
	// 11 stands everywhere else too, so beside 0 it belongs less than 5.
	for range 100 {
		g.Connect(11, 1, 2, 1)
	}
	g.Connect(0, 4, 1, 1)
	want = []Node{2, 10, 9, 8, 7, 6, 4, 5}
	if got := g.Strongest(0, 1); !slices.Equal(got, want) {
		t.Errorf("with 11 everywhere, the ones that belong most are %v, not %v", got, want)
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
	if len(ways) != 84 {
		t.Errorf("light went %d ways, not the 84 of three steps at most", len(ways))
	}
	for _, w := range ways {
		if w.Steps[0] == Follow && w.Steps[1] == Stop && w.Gave[2] != 3 {
			t.Errorf("following the connections gives the covered node %v, not 3", w.Gave[2])
		}
	}
	if a := Answer(ways); a[2] == 0 {
		t.Errorf("the covered node is not lit")
	}
}

// Where a connection grows, the learner is asked whether it should reach what
// stands in for its other end as well, so the graph holds more than was
// poured.
func TestTheLearnerWritesWhatItHoldsTrue(t *testing.T) {
	t.Parallel()
	g := New()
	line(g, 6)
	for _, l := range [][]Node{{0, 1, 2}, {0, 3, 2}, {0, 1, 2}} {
		g.Pour(l, 1, always(true))
	}
	if s := g.Strength(4, 3, 1); s != 0 {
		t.Fatalf("4 to 3 is %v strong before 4 was ever poured", s)
	}
	// 3 stands in for 1, so 4 before 1 reaches 3 as well, at half.
	g.Pour([]Node{4, 1}, 1, always(true))
	if s := g.Strength(4, 3, 1); s != .5 {
		t.Errorf("4 to 3, which stands in for 1, is %v strong, not .5", s)
	}
}

// Again takes the step before once more, and two steps behavior takes most
// gather into a step of its own, which takes the two in order.
func TestBehaviorGathersItsOwnSteps(t *testing.T) {
	t.Parallel()
	b := Behavior()
	if got := b.taken(Again, Follow); !slices.Equal(got, []Node{Follow}) {
		t.Errorf("again after follow takes %v", got)
	}
	if got := b.taken(Again, Start); got != nil {
		t.Errorf("again at the start takes %v", got)
	}
	if Gather(b, taken{}) {
		t.Fatal("with every step as strong, two steps gathered")
	}
	b.Connect(Into, Follow, 0, 20)
	if Gather(b, never{}) {
		t.Fatal("two steps gathered that the learner holds do not go together")
	}
	if !Gather(b, taken{}) || b.Nodes() != int(Steps)+1 {
		t.Fatalf("into then follow, taken most, did not gather: %d nodes", b.Nodes())
	}
	g := Steps
	if got := b.Members(g); !slices.Equal(got, []Node{Into, Follow}) {
		t.Errorf("the gathered step holds %v", got)
	}
	if got := b.taken(g, Lens); !slices.Equal(got, []Node{Into, Follow}) {
		t.Errorf("the gathered step takes %v", got)
	}
	if b.Tie(Start, g) == 0 || b.Tie(g, Stop) == 0 {
		t.Errorf("the gathered step is not set out from the start or does not stop")
	}
	if Gather(b, taken{}) && b.Members(Steps + 1)[0] == Into && b.Members(Steps + 1)[1] == Follow {
		t.Errorf("into then follow gathered twice")
	}
}

// A member the rule was asked about often settles: one no does not take it
// out. One asked about once keeps moving.
func TestDensePlacesSettle(t *testing.T) {
	t.Parallel()
	g := New()
	line(g, 3)
	b := g.Around(0)
	for range 4 {
		g.Reshape(1, b, always(true))
	}
	g.Reshape(2, b, always(true))
	g.Reshape(1, b, always(false))
	g.Reshape(2, b, always(false))
	if !g.In(1, b) || g.In(2, b) {
		t.Errorf("after one no, the bubble holds %v, not 0 and 1", g.Members(b))
	}
	for range 4 {
		g.Reshape(1, b, always(false))
	}
	if g.In(1, b) {
		t.Errorf("told no as often as yes, 1 stays")
	}
}

// The lens keeps the light at the place asked on the words of the story: the
// words of the text asked and those that stood in a text with them before.
func TestTheLensKeepsTheLightInItsStory(t *testing.T) {
	t.Parallel()
	g := New()
	line(g, 20)
	// 9 stood in a story with 0, 10 apart and never within reach.
	g.Pour([]Node{0, 1, 2, 3, 9}, 1, always(true))
	lens := Lit(g, []Node{0, 5, 6}, func(i int) bool { return i != 1 })
	if lens[0] != .5 || lens[6] != .5 || lens[9] != .5 || lens[5] != 0 || lens[7] != 0 {
		t.Errorf("the lens lights %v", lens)
	}
	l := g.step(Lens, Light{{9, 0}: 1, {7, 0}: 1, {6, 2}: 1}, New(), lens)
	if l[spot{9, 0}] != .5 || l[spot{6, 2}] != 1 || len(l) != 2 {
		t.Errorf("through the lens, the light is %v", l)
	}
}

// Teaching tells the rule that the connections to the truth should grow, and
// that a stand-in belongs in its bubble where it leads to the truth, and does
// not where it leads only to the wrong guess.
func TestTheStandInsThatHelpAreKept(t *testing.T) {
	t.Parallel()
	g := New()
	line(g, 8)
	for _, l := range [][]Node{{0, 1, 2}, {0, 4, 2}, {0, 6, 7}, {0, 1, 2}} {
		g.Pour(l, 2, always(true))
	}
	if got := g.Members(g.Around(1)); !slices.Equal(got, []Node{1, 4, 6}) {
		t.Fatalf("the bubble of 1 holds %v", got)
	}
	told := &tally{}
	g.Taught([]Node{0, 1, 2}, func(i int) bool { return i != 2 }, 2, 2, 2, 7, told)
	// No for 0 to 7, two places on, and for 6 in the bubble of 1.
	if told.yes != 3 || told.no != 2 {
		t.Errorf("the rule is told yes %d and no %d times, not 3 and 2", told.yes, told.no)
	}
}

// Behavior takes more often the ways that led to the truth.
func TestBehaviorLearnsTheWaysThatLeadRight(t *testing.T) {
	t.Parallel()
	b := Behavior()
	right := Way{Steps: []Node{Follow, Stop}, Gave: map[Node]float32{1: 1}}
	wrong := Way{Steps: []Node{Into, Stop}, Gave: map[Node]float32{2: 1}}
	for range 10 {
		Reward(b, []Way{right, wrong}, 1, taken{})
	}
	if b.Tie(Start, Follow) <= b.Tie(Start, Into) {
		t.Errorf("following is taken %.2f of the time and going into bubbles %.2f", b.Tie(Start, Follow), b.Tie(Start, Into))
	}
}

// Behavior's learner is told that the steps of the way that led most right go
// together, and those of the way that led least right do not.
func TestBehaviorsLearnerIsToldWhichStepsGoTogether(t *testing.T) {
	t.Parallel()
	b := Behavior()
	right := Way{Steps: []Node{Follow, Into, Stop}, Gave: map[Node]float32{1: 1}}
	wrong := Way{Steps: []Node{Into, Lens, Follow, Stop}, Gave: map[Node]float32{2: 1}}
	told := &tally{}
	Reward(b, []Way{right, wrong}, 1, told)
	if told.yes != 1 || told.no != 2 {
		t.Errorf("the learner is told yes %d and no %d times, not 1 and 2", told.yes, told.no)
	}
}

// taken is a learner of behavior that holds two steps go together where the
// one is taken after the other more than half of the time.
type taken struct{}

func (taken) Holds(f Belongs) float64 {
	if f.Tie > .5 {
		return 1
	}
	return 0
}
func (taken) Correct(Belongs, bool) {}

// never is a learner that holds nothing goes together.
type never struct{}

func (never) Holds(Belongs) float64 { return 0 }
func (never) Correct(Belongs, bool) {}

type tally struct{ yes, no int }

func (*tally) Holds(Belongs) float64 { return 1 }
func (t *tally) Correct(_ Belongs, yes bool) {
	if yes {
		t.yes++
	} else {
		t.no++
	}
}

// Causation hears a line as the kinds of its nodes, and asking it gives light
// to what the kind that stood at the place asked holds.
func TestCausationAnswersWhatKindWasMissing(t *testing.T) {
	t.Parallel()
	g := New()
	l := line(g, 5)
	// 1 and 3 both stand between 0 and 2, so they are of one kind.
	for _, x := range [][]Node{{0, 1, 2}, {0, 3, 2}, {0, 1, 2}, {0, 3, 2}} {
		g.Pour(x, 1, always(true))
	}
	if g.Kind(1) != g.Kind(3) || g.Kind(1) == g.Kind(0) {
		t.Fatalf("1 is of kind %d, 3 of %d and 0 of %d", g.Kind(1), g.Kind(3), g.Kind(0))
	}
	c := New()
	c.Pour(Kinds(g, c, []Node{0, 1, 2}), 1, always(true))
	b := New()
	for range Steps {
		b.Add()
	}
	b.Connect(Start, Ask, 0, 1)
	b.Connect(Ask, Stop, 0, 1)
	seen := func(i int) bool { return i != 1 }
	ways := Walk(g, b, c, l[:3], seen, 1, 1)
	if len(ways) != 1 || ways[0].Gave[1] == 0 || ways[0].Gave[3] == 0 {
		t.Errorf("asking causation went %+v", ways)
	}
}
