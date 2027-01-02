package graph

// Pour takes one line of nodes into the space: each two that stand within
// reach of each other are connected both ways, labelled with how many places
// apart they stand, and those further apart in the line, up to storyReach,
// as of one Story, where rule says the connection should grow. Then the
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
