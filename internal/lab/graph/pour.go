package graph

// Pour takes one line of nodes into the space: each two that stand within
// reach of each other are connected both ways, labelled with how many places
// apart they stand, and then the bubble around each node of the line is
// reshaped for every other node of the line, as rule says. Only what was
// poured is reshaped, so a line costs what it holds and not what the space
// holds.
func (g *Graph) Pour(line []Node, reach int, rule Rule) {
	for i, a := range line {
		for j := max(0, i-reach); j <= min(len(line)-1, i+reach); j++ {
			if j != i {
				g.Connect(a, line[j], Label(j-i), 1)
			}
		}
	}
	for i, a := range line {
		b := g.Around(a)
		for j := max(0, i-reach); j <= min(len(line)-1, i+reach); j++ {
			if line[j] != a {
				g.Reshape(line[j], b, rule)
			}
		}
	}
}
