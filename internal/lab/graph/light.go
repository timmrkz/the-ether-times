package graph

import (
	"cmp"
	"maps"
	"slices"
)

// The nodes of the behavior space: the steps light can take. The behavior
// space is a Graph like the others, and its connections say which step goes
// on from which, as strongly as that led light to the truth before.
const (
	// Start is where light sets out from, the words that can be seen.
	Start Node = iota
	// Follow goes along the connections that lead to the place asked.
	Follow
	// Into goes into the bubble around a lit node, to all it holds, and the
	// light stays as far from the place asked as it was.
	Into
	// Ask asks the causation space what kind of thing is missing at the place
	// asked, from the kind of a lit node and how far it stands: it answers
	// with kinds, and the light goes to all they hold, at the place.
	Ask
	// Lens keeps the light in its story: of the light at the place asked,
	// only what stands on the words of the text asked, or on the words that
	// stood in a text with them before, stays, by how much of the text
	// lights each.
	Lens
	// Again takes the step before once more, so a way can loop.
	Again
	// Stop ends the way, and the light that stands at the place asked then
	// is the answer.
	Stop
	Steps
)

// Behavior is a behavior space at its start: every step goes on to every
// other as strongly, and it learns which ways to keep. Steps taken one after
// the other that lead to the truth gather into a step of their own as it
// learns, see Gather, which is a bubble of the behavior space holding its
// steps in order.
func Behavior() *Graph {
	b := New()
	for range Steps {
		b.Add()
	}
	for _, from := range []Node{Start, Follow, Into, Ask, Lens, Again} {
		for _, to := range []Node{Follow, Into, Ask, Lens, Again, Stop} {
			if (from != Start || to != Stop && to != Again) && from != to {
				b.Connect(from, to, 0, 1)
			}
		}
	}
	return b
}

// gatherEvery is how much reward behavior takes in between two times it
// looks for steps that gather into one.
const gatherEvery = 256

// gatherMost is how many gathered steps behavior holds at most, so that a way
// costs what a few steps cost.
const gatherMost = 4

// Gather makes two steps taken one after the other into a step of its own,
// where rule, behavior's learner, holds that the two lead right together: a
// bubble holding the two in order, set out to be taken from every step as
// often as the rest, and going on as the second did. Of the pairs it holds
// to, the one taken most gathers. It gives whether it made one.
func Gather(b *Graph, rule Rule) bool {
	if b.Nodes()-int(Steps) >= gatherMost {
		return false
	}
	from, to, most := Node(-1), Node(-1), float32(0)
	for a := Follow; a < Node(b.Nodes()); a++ {
		if a == Stop {
			continue
		}
		for _, c := range b.Out(a) {
			if t := b.Tie(a, c.To); c.To != Stop && t > most && !b.gathered(a, c.To) && rule.Holds(b.Joining(a, c.To, 0)) >= .5 {
				from, to, most = a, c.To, t
			}
		}
	}
	if from < 0 {
		return false
	}
	g := b.Add()
	b.Join(from, g, 1)
	b.Join(to, g, 1)
	for a := Start; a < g; a++ {
		if a == Stop {
			continue
		}
		if n := len(b.Out(a)); n > 0 {
			b.Connect(a, g, 0, b.nodes[a].total/float32(n))
		}
	}
	for _, c := range b.Out(to) {
		b.Connect(g, c.To, 0, c.Strength)
	}
	return true
}

// gathered says whether a step holding a and then b is already there.
func (b *Graph) gathered(x, y Node) bool {
	for g := Steps; g < Node(b.Nodes()); g++ {
		if m := b.Members(g); len(m) == 2 && m[0] == x && m[1] == y {
			return true
		}
	}
	return false
}

// spot is a node with light on it, and how many places from the place asked
// it stands, 0 at the place itself.
type spot struct {
	n    Node
	away Label
}

// Light is the light on the nodes of a space.
type Light map[spot]float32

// most is how many spots light keeps after each step, the brightest, so that a
// way costs what it reaches and not what the space holds.
const most = 256

// deepest is how many steps a way takes at most before it stops.
const deepest = Deepest

// Deepest is how many steps a way of the light takes at most.
const Deepest = 3

// Way is how one way through the behavior space went: the steps it took, the
// light it gave the place asked, and how much of that was on the truth, once
// it is known.
type Way struct {
	Steps []Node
	Share float32
	Gave  map[Node]float32
}

// Walk sends light from the nodes of a line that can be seen within reach of
// the place at through the space g, along the ways of behavior, asking
// causation where a way says so, and says how each way went. Each way carries
// the share of the light behavior gives it, the ties along it multiplied.
func Walk(g, behavior, causation *Graph, line []Node, seen func(int) bool, at, reach int) []Way {
	start := Light{}
	for i := max(0, at-reach); i <= min(len(line)-1, at+reach); i++ {
		if i != at && seen(i) {
			start[spot{line[i], Label(at - i)}] += 1
		}
	}
	lens := Lit(g, line, seen)
	var ways []Way
	var walk func(from Node, l Light, share float32, steps []Node, last Node)
	walk = func(from Node, l Light, share float32, steps []Node, last Node) {
		for _, c := range behavior.Out(from) {
			s := share * behavior.Tie(from, c.To)
			way := append(slices.Clip(steps), c.To)
			if c.To == Stop || len(way) == deepest {
				gave := map[Node]float32{}
				for sp, v := range l {
					if sp.away == 0 {
						gave[sp.n] += v
					}
				}
				if c.To != Stop {
					way = append(way, Stop)
				}
				ways = append(ways, Way{Steps: way, Share: s, Gave: gave})
				continue
			}
			next, took := l, last
			for _, st := range behavior.taken(c.To, last) {
				next, took = g.step(st, next, causation, lens), st
			}
			walk(c.To, next, s, way, took)
		}
	}
	walk(Start, start, 1, nil, Start)
	return ways
}

// taken are the steps s stands for after last: itself, the step before for
// Again, none where there is none, or the steps a gathered step holds.
func (b *Graph) taken(s, last Node) []Node {
	switch {
	case s == Again && last == Start:
		return nil
	case s == Again:
		return []Node{last}
	case s >= Steps:
		var out []Node
		for _, m := range b.Members(s) {
			out = append(out, b.taken(m, last)...)
			if len(out) > 0 {
				last = out[len(out)-1]
			}
		}
		return out
	}
	return []Node{s}
}

// step takes the light one step on.
// The spots are taken in their order, so that what is added up comes out the
// same every time.
func (g *Graph) step(s Node, l Light, causation *Graph, lens map[Node]float32) Light {
	next := Light{}
	for _, sp := range l.spots() {
		v := l[sp]
		switch s {
		case Lens:
			if sp.away != 0 {
				next[sp] += v
			} else if w := lens[sp.n]; w > 0 {
				next[sp] += v * w
			}
		case Follow:
			if sp.away == 0 {
				continue
			}
			m := g.nodes[sp.n].by[sp.away]
			sum := g.nodes[sp.n].sums[sp.away]
			for to, w := range m {
				next[spot{to, 0}] += v * w / sum
			}
		case Ask:
			b := g.Kind(sp.n)
			if sp.away == 0 || b < 0 || int(b) >= causation.Nodes() {
				continue
			}
			sum := causation.nodes[b].sums[sp.away]
			by := causation.nodes[b].by[sp.away]
			// In the order of the kinds, since they share members and what
			// is added up must come out the same every time.
			for _, kind := range slices.Sorted(maps.Keys(by)) {
				if int(kind) < g.Nodes() {
					g.spread(next, kind, 0, v*by[kind]/sum)
				}
			}
		case Into:
			b := g.around[sp.n]
			if b < 0 {
				continue
			}
			g.spread(next, b, sp.away, v)
		}
	}
	return brightest(next)
}

// Lit is the lens of line, the story it tells, over the nodes: each word seen
// lights itself and the words that stood most often in a text with it, beyond
// the reach of its connections, and each word is lit by the share of the
// words seen that light it.
func Lit(g *Graph, line []Node, seen func(int) bool) map[Node]float32 {
	lens, n := map[Node]float32{}, float32(0)
	for i, w := range line {
		if !seen(i) {
			continue
		}
		n++
		lens[w]++
		for _, o := range g.Strongest(w, Story) {
			if o != w {
				lens[o]++
			}
		}
	}
	for w := range lens {
		lens[w] /= n
	}
	return lens
}

// spread gives light v to the members of the bubble b, by how sure the rule
// was of each, as far from the place asked as away.
func (g *Graph) spread(l Light, b Node, away Label, v float32) {
	sum := float32(0)
	for _, m := range g.members[b] {
		sum += m.sure
	}
	for _, m := range g.members[b] {
		l[spot{m.n, away}] += v * m.sure / sum
	}
}

// Kinds is line as causation hears it: each node swapped for its kind in g,
// see Graph.Kind, and causation grown to hold every node of g, so its nodes
// are g's bubbles.
func Kinds(g, causation *Graph, line []Node) []Node {
	out := make([]Node, len(line))
	for i, n := range line {
		out[i] = g.Kind(n)
		if out[i] < 0 {
			out[i] = g.Around(n)
		}
	}
	// After the kinds, since a bubble made for one is a node of g too.
	for causation.Nodes() < g.Nodes() {
		causation.Add()
	}
	return out
}

// spots are the spots of l in their order.
func (l Light) spots() []spot {
	all := make([]spot, 0, len(l))
	for sp := range l {
		all = append(all, sp)
	}
	slices.SortFunc(all, func(a, b spot) int { return cmp.Or(cmp.Compare(a.n, b.n), cmp.Compare(a.away, b.away)) })
	return all
}

// total is all the light of gave, added up in the order of the nodes, so that
// it comes out the same every time.
func total(gave map[Node]float32) float32 {
	ns := make([]Node, 0, len(gave))
	for n := range gave {
		ns = append(ns, n)
	}
	slices.Sort(ns)
	sum := float32(0)
	for _, n := range ns {
		sum += gave[n]
	}
	return sum
}

// brightest keeps the most spots with the most light.
func brightest(l Light) Light {
	if len(l) <= most {
		return l
	}
	all := make([]spot, 0, len(l))
	for sp := range l {
		all = append(all, sp)
	}
	slices.SortFunc(all, func(a, b spot) int {
		return cmp.Or(cmp.Compare(l[b], l[a]), cmp.Compare(a.n, b.n), cmp.Compare(a.away, b.away))
	})
	for _, sp := range all[most:] {
		delete(l, sp)
	}
	return l
}

// Answer is the light every way gave the place asked, each way by its share
// and the light it gave as a share of all it gave.
func Answer(ways []Way) map[Node]float32 {
	out := map[Node]float32{}
	for _, w := range ways {
		sum := total(w.Gave)
		for n, v := range w.Gave {
			out[n] += w.Share * v / sum
		}
	}
	return out
}

// Reward strengthens the connections of the behavior space along every way
// by how much of the light it gave the place asked was on the truth, so the
// ways that lead to it are taken more, and teaches rule, behavior's learner,
// which steps go together, see Gather.
func Reward(behavior *Graph, ways []Way, truth Node, rule Rule) {
	before := behavior.nodes[Start].total
	defer func() {
		if int(behavior.nodes[Start].total/gatherEvery) > int(before/gatherEvery) {
			Gather(behavior, rule)
		}
	}()
	best, worst := -1, -1
	rights := make([]float32, len(ways))
	for i, w := range ways {
		sum := total(w.Gave)
		if sum == 0 {
			continue
		}
		rights[i] = w.Gave[truth] / sum
		if best < 0 || rights[i] > rights[best] {
			best = i
		}
		if worst < 0 || rights[i] < rights[worst] {
			worst = i
		}
		from := Start
		for _, s := range w.Steps {
			behavior.Connect(from, s, 0, rights[i])
			from = s
		}
	}
	// The learner is told that the steps of the way that led most right go
	// together, and those of the way that led least right do not, as they
	// stand once the light went along them.
	if best >= 0 && rights[best] > rights[worst] {
		behavior.teach(ways[best].Steps, true, rule)
		behavior.teach(ways[worst].Steps, false, rule)
	}
}

// teach tells rule of each two steps one after the other in steps, but for
// the start and the stop, which gather with nothing, whether they go together.
func (b *Graph) teach(steps []Node, yes bool, rule Rule) {
	for i := 1; i < len(steps); i++ {
		if x, y := steps[i-1], steps[i]; x != Stop && y != Stop {
			rule.Correct(b.Joining(x, y, 0), yes)
		}
	}
}

// Taught corrects rule where the light went astray at the place at. The
// connections from the nodes seen to the truth should grow, and those to a
// wrong guess should not. And a member of the bubble of a node seen, one that
// stands in for it, belongs there where it leads to the truth from where that
// node stood, and does not where it leads only to the wrong guess: so the
// bubbles keep the stand-ins that help.
func (g *Graph) Taught(line []Node, seen func(int) bool, at, reach int, truth, guess Node, rule Rule) {
	for i := max(0, at-reach); i <= min(len(line)-1, at+reach); i++ {
		if i == at || !seen(i) {
			continue
		}
		w, l := line[i], Label(at-i)
		rule.Correct(g.Joining(w, truth, l), true)
		if guess != truth && g.Strength(w, guess, l) > 0 {
			rule.Correct(g.Joining(w, guess, l), false)
		}
		b := g.around[w]
		if b < 0 {
			continue
		}
		for _, m := range slices.Clone(g.members[b]) {
			switch {
			case m.n == w:
			case g.Strength(m.n, truth, l) > 0:
				rule.Correct(g.Belonging(m.n, b), true)
			case guess != truth && g.Strength(m.n, guess, l) > 0:
				rule.Correct(g.Belonging(m.n, b), false)
			}
		}
	}
}
