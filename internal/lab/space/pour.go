package space

// Weighed is a node at a place of a line, and how much of the place it is.
type Weighed struct {
	N Node
	W float32
}

// Pour takes a line into the space, and then, for each level above the first,
// the line of the bubbles the nodes of the level below are in, so bubbles get
// connections and bubbles of their own, and those again: bubbles are
// fractal. A level is a line as any other and asks the same rule.
func (s *Space) Pour(line [][]Weighed) {
	s.pour(line)
	for range s.Levels - 1 {
		line = s.Up(line)
		s.pour(line)
	}
}

// Up is the line one level up: at each place the bubbles its nodes are in, the
// surest of each node, weighed by the node's weight and how sure the rule was.
func (s *Space) Up(line [][]Weighed) [][]Weighed {
	out := make([][]Weighed, len(line))
	for i, here := range line {
		for _, a := range here {
			ks := s.Kinds(a.N, upMost)
			sum := float32(0)
			for _, b := range ks {
				sum += s.sure(a.N, b)
			}
			for _, b := range ks {
				out[i] = append(out[i], Weighed{b, a.W * s.sure(a.N, b) / sum})
			}
		}
	}
	return out
}

// upMost is how many of the bubbles a node is in stand for it one level up.
// It only bounds the cost.
const upMost = 4

// pour takes one level of a line into the space. A place of the line may hold several
// nodes, each weighed. Each two within Reach of each other are connected, both
// ways, labelled with how far apart they stood, where the rule says the
// connection grows. Then the bubble around each node of the line is reshaped:
// the nodes that stood in the same slot beside its neighbours are asked into
// it, and the member the rule is least sure of is asked again whether it
// stays. Only what was poured is reshaped, so a line costs what it holds and
// not what the space holds.
func (s *Space) pour(line [][]Weighed) {
	for i, here := range line {
		for j := max(0, i-s.Reach); j <= min(len(line)-1, i+s.Reach); j++ {
			if j == i {
				continue
			}
			l := Label(j - i)
			for _, a := range here {
				for _, b := range line[j] {
					if a.N != b.N && s.Rule.Holds(s.Joining(a.N, b.N, l)) >= 0.5 {
						s.Connect(a.N, b.N, l, a.W*b.W)
					}
				}
			}
		}
	}
	for i, here := range line {
		for _, a := range here {
			b := s.Around(a.N)
			for _, c := range s.Stood(line, i, a.N) {
				s.Reshape(c, b)
			}
			if least := s.least(b); least >= 0 {
				s.Reshape(s.members[b][least].n, b)
			}
		}
	}
}

// Stood are the nodes other than a that stood in the same slot as the place i
// of line, beside its neighbours as far away, the strongest of each, once.
func (s *Space) Stood(line [][]Weighed, i int, a Node) []Node {
	var out []Node
	for j := max(0, i-s.Reach); j <= min(len(line)-1, i+s.Reach); j++ {
		if j == i {
			continue
		}
		for _, x := range line[j] {
			for _, c := range s.Best(x.N, Label(i-j)) {
				if c != a && !contains(out, c) {
					out = append(out, c)
				}
			}
		}
	}
	return out
}

func contains(ns []Node, n Node) bool {
	for _, m := range ns {
		if m == n {
			return true
		}
	}
	return false
}

// Words is a line of one node a place, each whole.
func Words(ns []Node) [][]Weighed {
	out := make([][]Weighed, len(ns))
	for i, n := range ns {
		out[i] = []Weighed{{n, 1}}
	}
	return out
}
