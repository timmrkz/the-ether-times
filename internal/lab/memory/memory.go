package memory

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"ethertimes/internal/lab/space"
)

// The steps light can take, the nodes of the behavior space. Asking causation
// what kind is missing is no step of its own: it is zooming out, following
// causation's connections and zooming in, and behavior learns that order.
const (
	// Start is where light sets out from, the words that can be seen.
	Start space.Node = iota
	// Follow goes along the connections that lead to the covered place.
	Follow
	// Out zooms out, from a node to the bubbles it is in.
	Out
	// In zooms in, from a bubble to the nodes it holds.
	In
	// Stop ends the way, and the light then on words at the covered place is
	// its answer.
	Stop
	steps
)

// StepName is what each step is called on the page.
var StepName = [steps]string{"start", "follow", "zoom out", "zoom in", "stop"}

// Limits that only bound the cost, not what is learned.
const (
	// reach is how many places either side a node is connected to.
	reach = 2
	// bubbleMost is how many nodes a bubble holds at most.
	bubbleMost = 32
	// lit is how many spots light keeps after each step, the brightest.
	lit = 256
	// deepest is how many steps a way takes at most.
	deepest = 6
	// causeLevels is how many levels of kinds causation holds. How many help
	// is to be learned.
	causeLevels = 3
	// wayCount is how many ways light takes to each covered place.
	wayCount = 8
)

// Memory is the three spaces.
type Memory struct {
	Info, Behavior, Cause *space.Space
	// kind is the node of causation for each bubble of information, and
	// bubble the bubble of information for each node of causation, -1 for a
	// bubble of causation's own.
	kind   map[space.Node]space.Node
	bubble []space.Node
	// asked is what the last question left for its correction.
	asked asked
	// Fixed has light always take one way, follow a tie and stop, and learn
	// no other. It is the control's: the best way there is without bubbles.
	Fixed bool
}

// NewMemory is a memory of as many words as the corpus has, each space shaped
// by its own learner.
func NewMemory(words int, info, behavior, cause space.Rule) *Memory {
	m := &Memory{Info: space.New(info, reach, bubbleMost), Behavior: space.New(behavior, reach, bubbleMost),
		Cause: space.New(cause, reach, bubbleMost), kind: map[space.Node]space.Node{}}
	// Causation's nodes are information's bubbles, the first level of kinds,
	// and it holds the kinds of those above them.
	m.Cause.Levels = causeLevels
	// Information holds the shapes and bubbles of its words one level up,
	// tied to the words beside them, and causation the levels above that.
	m.Info.Levels = 2
	for range words {
		m.Info.Add()
	}
	for range steps {
		m.Behavior.Add()
	}
	// At first every step goes on to every other as strongly.
	for _, from := range []space.Node{Start, Follow, Out, In} {
		for _, to := range []space.Node{Follow, Out, In, Stop} {
			if from != Start || to != Stop {
				m.Behavior.Connect(from, to, 1, 1)
			}
		}
	}
	return m
}

// kindNode is the node of causation for the bubble b of information, made the
// first time it is asked for.
func (m *Memory) kindNode(b space.Node) space.Node {
	if k, ok := m.kind[b]; ok {
		return k
	}
	for m.Cause.Nodes() > len(m.bubble) {
		m.bubble = append(m.bubble, -1)
	}
	k := m.Cause.Add()
	m.kind[b] = k
	m.bubble = append(m.bubble, b)
	return k
}

// isBubble says whether the node n of information is a bubble.
func (m *Memory) isBubble(n space.Node) bool {
	_, ok := m.Info.Center(n)
	return ok
}

// bubbleOf is the bubble of information a node of causation stands for.
func (m *Memory) bubbleOf(k space.Node) (space.Node, bool) {
	if int(k) < len(m.bubble) && m.bubble[k] >= 0 {
		return m.bubble[k], true
	}
	return -1, false
}

func nodes(text []int32) []space.Node {
	out := make([]space.Node, len(text))
	for i, w := range text {
		out[i] = space.Node(w)
	}
	return out
}

// Pour takes a text into information as it stands, and into causation as the
// kinds its words are in.
func (m *Memory) Pour(text []int32) {
	words := nodes(text)
	m.Info.Pour(space.Words(words))
	line := make([][]space.Weighed, len(words))
	for i, w := range words {
		at, on := m.kinds(w)
		line[i] = append(line[i], at...)
		if i+1 < len(words) {
			line[i+1] = append(line[i+1], on...)
		}
	}
	for i := range line {
		line[i] = space.Heaviest(line[i], len(line[i]))
	}
	m.Cause.Pour(line)
}

// kinds are the nodes of causation of the bubbles information carries w up
// by, each weighed as it carries it: those at w's place, and the shapes w is
// the first of, on at the place after.
func (m *Memory) kinds(w space.Node) (at, on []space.Weighed) {
	at, on = m.Info.Carried([]space.Weighed{{N: w, W: 1}})
	for _, ks := range [][]space.Weighed{at, on} {
		for i := range ks {
			ks[i].N = m.kindNode(ks[i].N)
		}
	}
	return at, on
}

// kindsAt are the kinds at w's own place.
func (m *Memory) kindsAt(w space.Node) []space.Weighed {
	at, _ := m.kinds(w)
	return at
}

// spot is a node with light on it: in which space, causation or not, and how
// many places after it the covered place is, 0 at the place, negative where
// it stands after it.
type spot struct {
	cause bool
	n     space.Node
	away  space.Label
}

// light is the light on the spots.
type light map[spot]float32

// step takes the light one step on.
func (m *Memory) step(s space.Node, l light) light {
	next := light{}
	for _, sp := range l.order() {
		v := l[sp]
		on := m.Info
		if sp.cause {
			on = m.Cause
		}
		switch s {
		case Follow:
			// Light follows the ties toward the covered place, as far as a
			// tie reaches: straight there where it is near, and a part of
			// the way where it is far, so a next step goes on from there.
			far, sign := sp.away, space.Label(1)
			if far < 0 {
				far, sign = -far, -1
			}
			most := min(far, reach)
			for l := space.Label(1); l <= most; l++ {
				on.Each(sp.n, sign*l, func(to space.Node, share float32) {
					next[spot{sp.cause, to, sp.away - sign*l}] += v * share / float32(most)
				})
			}
		case Out:
			// A bubble of information goes out to its kind in causation, one
			// level up. Anything else goes out by the bubbles the learner
			// carries it up by, in its own space, as pouring does, not spread
			// over every bubble it is in.
			if !sp.cause && m.isBubble(sp.n) {
				// Asking changes nothing: a bubble causation was never
				// poured with is not lit there.
				if k, ok := m.kind[sp.n]; ok {
					next[spot{true, k, sp.away}] += v
				}
				continue
			}
			// A shape stands where its second node stands, so light from
			// its first goes one place on, a place nearer a gap after it.
			at, after := on.Carried([]space.Weighed{{N: sp.n, W: 1}})
			sum := float32(0)
			for _, c := range append(at, after...) {
				sum += c.W
			}
			for by, carried := range [][]space.Weighed{at, after} {
				for _, c := range carried {
					next[spot{sp.cause, c.N, sp.away - space.Label(by)}] += v * c.W / sum
				}
			}
		case In:
			// A kind goes in to the bubble of information it stands for, and
			// a bubble to its members.
			if b, ok := m.bubbleOf(sp.n); ok && sp.cause {
				next[spot{false, b, sp.away}] += v
				continue
			}
			if _, bubble := on.Center(sp.n); !bubble {
				continue
			}
			// A shape's first node stands one place before its second.
			parts, shape := on.Parts(sp.n)
			on.Members(sp.n, func(n space.Node, share float32) {
				away := sp.away
				if shape && n == parts[0] && n != parts[1] {
					away++
				}
				next[spot{sp.cause, n, away}] += v * share
				switch {
				case away != 0:
				case sp.cause:
					m.asked.kindsDelivered[pair{sp.n, n}] += v * share
				default:
					m.asked.delivered[pair{sp.n, n}] += v * share
				}
			})
		}
	}
	return next.brightest()
}

// order is the spots in one order, so that what is added up comes out the
// same every time.
func (l light) order() []spot {
	all := make([]spot, 0, len(l))
	for sp := range l {
		all = append(all, sp)
	}
	slices.SortFunc(all, func(a, b spot) int {
		return cmp.Or(cmp.Compare(l[b], l[a]), cmp.Compare(a.n, b.n), cmp.Compare(a.away, b.away), boolCompare(a.cause, b.cause))
	})
	return all
}

func boolCompare(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// brightest keeps the brightest spots.
func (l light) brightest() light {
	if len(l) <= lit {
		return l
	}
	for _, sp := range l.order()[lit:] {
		delete(l, sp)
	}
	return l
}

// Way is one way light took to the covered place: its steps, and the light it
// gave the words there.
type Way struct {
	Steps []space.Node
	gave  map[space.Node]float32
	sum   float32
}

// What a way went through, the deepest it reached: the ties of words alone,
// the bubbles of information, or causation above them.
const (
	WordsAlone = iota
	Bubbles
	Causation
	through
)

// ThroughName is what the page calls each.
var ThroughName = [through]string{"ties of words alone", "bubbles of information", "causation"}

// Through is the deepest the way went: each zoom out goes a level up and each
// zoom in one down, and from the second level up light is in causation.
func (w Way) Through() int {
	level, deepest := 0, WordsAlone
	for _, s := range w.Steps {
		switch s {
		case Out:
			level++
		case In:
			level = max(0, level-1)
		}
		deepest = max(deepest, min(level, Causation))
	}
	return deepest
}

// Without is the score of each word guessed with the light of the ways of the
// last question that went through what is left out, as Ask added it, taken
// off again. scores are those Ask gave, and stay as they are.
func (m *Memory) Without(left int, guess []int32, scores []float32) []float32 {
	out := slices.Clone(scores)
	for _, w := range m.asked.ways {
		if w.Through() != left || w.sum == 0 {
			continue
		}
		for n, v := range w.gave {
			if i := guess[n]; i >= 0 {
				out[i] -= v / w.sum / wayCount
			}
		}
	}
	return out
}

// asked is what the memory keeps of the last question until it is told the
// truth.
type asked struct {
	ways []Way
	// seen are the words that could be seen within reach, and how far from
	// the place each stood.
	seen []placed
	// delivered is the light each member of a bubble of information brought
	// to the covered place as the light zoomed in, and kindsDelivered the
	// same of the bubbles of causation.
	delivered, kindsDelivered map[pair]float32
}

// pair is a node in a bubble.
type pair struct{ bubble, n space.Node }

type placed struct {
	n    space.Node
	away space.Label
}

// next is the step behavior takes after the steps so far, drawn by how sure
// behavior's learner is that each step after the last one helps. It is taught
// by what ways added, so a step it is unsure of is still drawn now and then,
// and a way that was never taken is not lost for good.
func (m *Memory) next(so []space.Node, r *rand.Rand) space.Node {
	last := so[len(so)-1]
	if m.Fixed {
		if last == Start {
			return Follow
		}
		return Stop
	}
	var bright [steps]float32
	for to := Follow; to <= Stop; to++ {
		if last == Start && to == Stop {
			continue
		}
		bright[to] = float32(m.Behavior.Rule.Holds(m.Behavior.Joining(last, to, 1)))
	}
	sum := float32(0)
	for _, v := range bright {
		sum += v
	}
	if sum == 0 {
		return Stop
	}
	x := r.Float32() * sum
	for s, v := range bright {
		if x < v {
			return space.Node(s)
		}
		x -= v
	}
	return Stop
}

// Ask sends light from the seen words of text around the covered place at,
// along wayCount ways behavior draws, and adds to scores the light that
// reaches each word guessed, by guess, the index of a word among those guessed.
func (m *Memory) Ask(text []int32, seen func(int) bool, at int, r *rand.Rand, guess []int32, scores []float32) {
	start := light{}
	m.asked = asked{delivered: map[pair]float32{}, kindsDelivered: map[pair]float32{}}
	a := &m.asked
	// Light starts from the nearest words seen on either side of the
	// covered place, however far: reach of them each side.
	for _, side := range []int{-1, 1} {
		n := 0
		for i := at + side; i >= 0 && i < len(text) && n < reach; i += side {
			if seen(i) {
				p := placed{space.Node(text[i]), space.Label(at - i)}
				a.seen = append(a.seen, p)
				start[spot{false, p.n, p.away}] += 1
				n++
			}
		}
	}
	memo := map[string]light{"": start}
	for range wayCount {
		so := []space.Node{Start}
		key := ""
		l := start
		for {
			s := Stop
			if len(so) <= deepest {
				s = m.next(so, r)
			}
			so = append(so, s)
			if s == Stop {
				break
			}
			key += string(rune('0' + s))
			if had, ok := memo[key]; ok {
				l = had
			} else {
				l = m.step(s, l)
				memo[key] = l
			}
		}
		w := Way{Steps: so, gave: map[space.Node]float32{}}
		for sp, v := range l {
			// Only a word can be the covered word, not a bubble of them.
			if !sp.cause && sp.away == 0 && int(sp.n) < len(guess) {
				w.gave[sp.n] += v
				w.sum += v
			}
		}
		a.ways = append(a.ways, w)
		for n, v := range w.gave {
			if i := guess[n]; i >= 0 {
				scores[i] += v / w.sum / wayCount
			}
		}
	}
}

// Told tells the memory the truth at the place it was last asked, and the
// word it guessed there. Behavior is poured with each way, weighed by how much
// of its light was on the truth, and its learner told which of its steps did
// better than the ways did on the whole. Information's and causation's
// learners are told which connections should have grown and which nodes can
// stand in for the truth. Nothing is poured into information or causation:
// the text they are asked about is poured in after, as any other.
func (m *Memory) Told(truth, guess space.Node) {
	a := m.asked
	// A way helped where the guess of all the ways together stood the truth
	// further above the best wrong word than it would have without it: the
	// memory is rewarded as a whole, so ways that find what the others miss
	// count, and not only the one best way.
	total := map[space.Node]float32{}
	for _, w := range a.ways {
		for n, v := range w.gave {
			total[n] += v / w.sum
		}
	}
	margin := func(skip int) float32 {
		part := func(n space.Node) float32 {
			if skip < 0 || a.ways[skip].sum == 0 {
				return 0
			}
			return a.ways[skip].gave[n] / a.ways[skip].sum
		}
		best := float32(0)
		for n, v := range total {
			if n != truth {
				best = max(best, v-part(n))
			}
		}
		return total[truth] - part(truth) - best
	}
	all := margin(-1)
	for i, w := range a.ways {
		added := all - margin(i)
		for k := 1; k < len(w.Steps); k++ {
			m.Behavior.Rule.Correct(m.Behavior.Joining(w.Steps[k-1], w.Steps[k], 1), added > 0)
		}
		if added > 0 {
			line := make([][]space.Weighed, len(w.Steps))
			for k, s := range w.Steps {
				line[k] = []space.Weighed{{N: s, W: sqrt(added)}}
			}
			m.Behavior.Pour(line)
		}
	}
	teach(m.Info, a.seen, truth, guess)
	// A member that brought light to the place made the guess better where it
	// is the truth, and worse where it is the wrong word guessed.
	for _, p := range order(a.delivered) {
		switch p.n {
		case truth:
			m.Info.Rule.Correct(m.Info.Belonging(p.n, p.bubble), true)
		case guess:
			m.Info.Rule.Correct(m.Info.Belonging(p.n, p.bubble), false)
		}
	}
	// A bubble that brought light to the place carried a word seen up well
	// where it gave the truth, and badly where it gave only the wrong word
	// guessed.
	carried(m.Info, a.seen, a.delivered, truth, guess)
	if tk, gk := m.kindsAt(truth), m.kindsAt(guess); len(tk) > 0 && len(gk) > 0 {
		var seen []placed
		for _, p := range a.seen {
			if ks := m.kindsAt(p.n); len(ks) > 0 {
				seen = append(seen, placed{ks[0].N, p.away})
			}
		}
		teach(m.Cause, seen, tk[0].N, gk[0].N)
	}
	// So with the bubbles of causation: a kind that brought light to the
	// place helped where the truth is of that kind, and not where only the
	// wrong word guessed is.
	for _, p := range order(a.kindsDelivered) {
		b, ok := m.bubbleOf(p.n)
		if !ok {
			continue
		}
		if has := m.Info.In(truth, b); has || m.Info.In(guess, b) {
			m.Cause.Rule.Correct(m.Cause.Belonging(p.n, p.bubble), has)
		}
	}
	var kinds []placed
	for _, p := range a.seen {
		for _, k := range m.kindsAt(p.n) {
			kinds = append(kinds, placed{k.N, p.away})
		}
	}
	gave := map[pair]float32{}
	for p, v := range a.kindsDelivered {
		if b, ok := m.bubbleOf(p.n); ok {
			switch {
			case m.Info.In(truth, b):
				gave[pair{p.bubble, truth}] += v
			case m.Info.In(guess, b):
				gave[pair{p.bubble, guess}] += v
			}
		}
	}
	carried(m.Cause, kinds, gave, truth, guess)
}

// carried teaches the learner of s which bubbles carry a node seen up: of
// those that gave light to the truth yes, and of those that gave it only to
// the wrong word guessed no, for each node seen that is in one.
func carried(s *space.Space, seen []placed, gave map[pair]float32, truth, guess space.Node) {
	yes := map[space.Node]bool{}
	for _, p := range order(gave) {
		switch {
		case p.n == truth:
			yes[p.bubble] = true
		case p.n == guess && !yes[p.bubble]:
			yes[p.bubble] = false
		}
	}
	bubbles := make([]space.Node, 0, len(yes))
	for b := range yes {
		bubbles = append(bubbles, b)
	}
	slices.Sort(bubbles)
	for _, b := range bubbles {
		for _, p := range seen {
			if s.In(p.n, b) {
				s.Rule.Correct(s.Carrying(p.n, b, s.CarryShare(p.n, b)), yes[b])
			}
		}
	}
}

// teach tells the learner of s which connections should have grown: those
// from what was seen to the truth, and not those to a wrong guess.
func teach(s *space.Space, seen []placed, truth, guess space.Node) {
	for _, p := range seen {
		// A tie reaches only so far.
		if p.away > space.Label(s.Reach) || p.away < -space.Label(s.Reach) {
			continue
		}
		s.Rule.Correct(s.Joining(p.n, truth, p.away), true)
		if guess != truth && s.Strength(p.n, guess, p.away) > 0 {
			s.Rule.Correct(s.Joining(p.n, guess, p.away), false)
		}
	}
}

// order is the members that brought light in one order.
func order(delivered map[pair]float32) []pair {
	all := make([]pair, 0, len(delivered))
	for p := range delivered {
		all = append(all, p)
	}
	slices.SortFunc(all, func(x, y pair) int { return cmp.Or(cmp.Compare(x.bubble, y.bubble), cmp.Compare(x.n, y.n)) })
	return all
}

func sqrt(v float32) float32 {
	x := v
	for range 20 {
		if x == 0 {
			return 0
		}
		x = (x + v/x) / 2
	}
	return x
}
