package graph

import (
	"cmp"
	"slices"
)

// Pour takes one line of nodes into the space: each two that stand within
// reach of each other are connected both ways, labelled with how many places
// apart they stand, and those further apart in the line, up to storyReach,
// as of one Story, where rule says the connection should grow. Where one
// grows, rule is asked whether it should reach what stands in surest for its
// other end as well, at half the strength at most. Then the
// bubble of each node of the line, its kind, is reshaped: the nodes that
// stood most often where it stands now, beside the same neighbours at the
// same distance, are asked into it, as rule says. So a bubble holds what can
// stand in for its node, not what stands near it. Only what was poured is
// reshaped, so a line costs what it holds and not what the space holds.
func (g *Graph) Pour(line []Node, reach int, rule Rule) {
	for i, a := range line {
		for j := max(0, i-reach); j <= min(len(line)-1, i+reach); j++ {
			if j != i && rule.Holds(g.Joining(a, line[j], Label(j-i))) >= 0.5 {
				g.Connect(a, line[j], Label(j-i), 1)
				g.inferred(a, line[j], Label(j-i), rule)
			}
		}
		// Beyond reach, in the same story, a connection has no place.
		for j := max(0, i-storyReach); j <= min(len(line)-1, i+storyReach); j++ {
			if (j < i-reach || j > i+reach) && line[j] != a && rule.Holds(g.Joining(a, line[j], Story)) >= 0.5 {
				g.Connect(a, line[j], Story, 1)
			}
		}
	}
	for i, a := range line {
		b := g.Around(a)
		for j := max(0, i-reach); j <= min(len(line)-1, i+reach); j++ {
			if j == i {
				continue
			}
			for k, c := range g.Strongest(line[j], Label(i-j)) {
				if k == asked {
					break
				}
				if c != a {
					g.Reshape(c, b, rule)
				}
			}
		}
	}
}

// inferred asks rule whether the connection from a to what stands in surest
// for b, in b's bubble, should grow as well, as far as the rule is sure: so
// the learner writes into the graph what it holds true beyond what was
// poured, and the graph is more than what it counted.
func (g *Graph) inferred(a, b Node, label Label, rule Rule) {
	k := g.around[b]
	if k < 0 {
		return
	}
	for _, m := range g.surest(k, inferredMost) {
		if m == a {
			continue
		}
		if sure := rule.Holds(g.Joining(a, m, label)); sure >= 0.5 {
			g.Connect(a, m, label, float32(sure)/2)
		}
	}
}

// inferredMost is how many of the nodes that stand in surest for another a
// connection to it is asked to reach as well.
const inferredMost = 2

// surest are the members of the bubble k the rule was surest of, but its own
// node, at most n, the surest first, the lower node first among equals.
func (g *Graph) surest(k Node, n int) []Node {
	ms := slices.Clone(g.members[k])
	slices.SortFunc(ms, func(x, y member) int { return cmp.Or(cmp.Compare(y.sure, x.sure), cmp.Compare(x.n, y.n)) })
	var out []Node
	for _, m := range ms {
		if len(out) == n {
			break
		}
		if m.n != g.center[k] {
			out = append(out, m.n)
		}
	}
	return out
}

// Story is the label of the connections between words that stood in one text
// beyond the reach of the others, up to storyReach places apart, which the
// lens lights the story with.
const Story Label = 1 << 14

// storyReach is how far apart two words of one text are connected as of one
// story.
const storyReach = 8

// asked is how many of the nodes that stood most often beside a neighbour
// are asked into a bubble for each neighbour.
const asked = 4
