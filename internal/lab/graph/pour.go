package graph

// Pour takes one line of nodes into the space: each two that stand within
// reach of each other are connected both ways, labelled with how many places
// apart they stand, where rule says the connection should grow. Then the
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

// asked is how many of the nodes that stood most often beside a neighbour
// are asked into a bubble for each neighbour.
const asked = 4
