package space

import (
	"cmp"
	"slices"
)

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
		up := s.Up(line)
		s.pour(up)
		s.across(up, line)
		line = up
	}
}

// across ties each node of a level to the nodes of the level below that stood
// within Reach of it, but at its own place, which it holds, both ways, growing
// by as much as the rule says. So a shape is tied to what came after it.
func (s *Space) across(up, below [][]Weighed) {
	for i, here := range up {
		for j := max(0, i-s.Reach); j <= min(len(below)-1, i+s.Reach); j++ {
			if j == i {
				continue
			}
			l := Label(j - i)
			for _, a := range here {
				for _, b := range below[j] {
					if a.N != b.N {
						s.Connect(a.N, b.N, l, a.W*b.W*float32(s.Rule.Holds(s.Joining(a.N, b.N, l))))
						s.Connect(b.N, a.N, -l, a.W*b.W*float32(s.Rule.Holds(s.Joining(b.N, a.N, -l))))
					}
				}
			}
		}
	}
}

// Up is the line one level up: at each place the bubbles the rule carries its
// nodes up by, see Carried, a shape at the place of its second node.
func (s *Space) Up(line [][]Weighed) [][]Weighed {
	out := make([][]Weighed, len(line))
	for i, here := range line {
		at, on := s.Carried(here)
		out[i] = append(out[i], at...)
		if i+1 < len(line) {
			out[i+1] = append(out[i+1], on...)
		}
	}
	for i := range out {
		out[i] = Heaviest(out[i], carryMost)
	}
	return out
}

// Carried are the bubbles that carry a place one level up, each weighed by
// the weight of the nodes it carries, how sure the rule was of each in it, and
// how sure it is that the bubble carries it. Which carry it, the rule says: it
// is asked of the surest carryAsked bubbles each node is in. A shape stands
// where its second node stands, so a shape whose first node is here is on,
// one place after, and the rest are at the place. The heaviest carryMost of
// each stay, which only bounds the cost.
func (s *Space) Carried(here []Weighed) (at, on []Weighed) {
	for _, a := range here {
		sum := float32(0)
		for _, sure := range s.ofSure[a.N] {
			sum += sure
		}
		for k, b := range s.of[a.N][:min(carryAsked, len(s.of[a.N]))] {
			share := s.ofSure[a.N][k] / sum
			if sure := s.Rule.Holds(s.Carrying(a.N, b, share)); sure >= 0.5 {
				w := Weighed{b, a.W * share * float32(sure)}
				if p, ok := s.parts[b]; ok && p[0] == a.N && p[1] != a.N {
					on = append(on, w)
				} else {
					at = append(at, w)
				}
			}
		}
	}
	return Heaviest(at, carryMost), Heaviest(on, carryMost)
}

// Heaviest merges the weights of each node of a place and keeps the most
// heaviest, the heaviest first.
func Heaviest(here []Weighed, most int) []Weighed {
	w := map[Node]float32{}
	for _, x := range here {
		w[x.N] += x.W
	}
	out := make([]Weighed, 0, len(w))
	for n, v := range w {
		out = append(out, Weighed{n, v})
	}
	slices.SortFunc(out, func(x, y Weighed) int { return cmp.Or(cmp.Compare(y.W, x.W), cmp.Compare(x.N, y.N)) })
	return out[:min(most, len(out))]
}

// CarryShare is the share of n's place that the bubble b holds, as Carried
// weighs it, 0 where n is not in b.
func (s *Space) CarryShare(n, b Node) float32 {
	sum := float32(0)
	for _, sure := range s.ofSure[n] {
		sum += sure
	}
	if sum == 0 {
		return 0
	}
	return s.sure(n, b) / sum
}

// carryMost is how many bubbles carry a place up at most. It only bounds the
// cost: every node at a place is tied to every node at the places beside it,
// so twice as many a place is four times the work, and 16 a place poured 500
// texts in over 200 s where 4 took 8.
const carryMost = 4

// carryAsked is how many of the bubbles a node is in the rule is asked about
// carrying it, the surest first. A common word is in thousands, so it only
// bounds the cost.
const carryAsked = 16

// pour takes one level of a line into the space. A place of the line may hold several
// nodes, each weighed. Each two within Reach of each other are connected, both
// ways, labelled with how far apart they stood, growing by as much as the
// rule says. Then the bubble around each node of the line is reshaped:
// the nodes that stood in the same slot beside its neighbours are asked into
// it, and the member the rule is least sure of is asked again whether it
// stays. Only what was poured is reshaped, so a line costs what it holds and
// not what the space holds.
func (s *Space) pour(line [][]Weighed) {
	// Each node and the heaviest one after it are asked whether they are a
	// shape, where that one is among the strongest that followed it. They are
	// asked before the line's own ties are made, so only a pair that came in
	// a row before is asked: a shape is what comes in a row again and again.
	// Asked after, every pair a rare node is first seen in was among its
	// strongest, since it had no others, and became a shape.
	for i := 0; i+1 < len(line); i++ {
		next := heaviest(line[i+1])
		for _, a := range line[i] {
			if next.W > 0 && a.N != next.N && slices.Contains(s.Best(a.N, 1), next.N) {
				if sure := s.Rule.Holds(s.Shaping(a.N, next.N)); sure >= 0.5 {
					s.shape(a.N, next.N, float32(sure))
				}
			}
		}
	}
	for i, here := range line {
		for j := max(0, i-s.Reach); j <= min(len(line)-1, i+s.Reach); j++ {
			if j == i {
				continue
			}
			l := Label(j - i)
			for _, a := range here {
				for _, b := range line[j] {
					// What stood side by side is kept: the rule says how
					// much the tie grows by, never whether it is there.
					if a.N != b.N {
						s.Connect(a.N, b.N, l, a.W*b.W*float32(s.Rule.Holds(s.Joining(a.N, b.N, l))))
					}
				}
			}
		}
	}
	// A node and a bubble are asked about once a line: a word that comes
	// again in it would ask the same again.
	asked := map[pair]bool{}
	reshape := func(n, b Node) {
		if !asked[pair{n, b}] {
			asked[pair{n, b}] = true
			s.Reshape(n, b)
		}
	}
	for i, here := range line {
		for _, a := range here {
			b := s.Around(a.N)
			for _, c := range s.Stood(line, i, a.N) {
				reshape(c, b)
			}
			if least := s.least(b); least >= 0 {
				reshape(s.members[b][least].n, b)
			}
		}
	}
}

// Stood are the nodes other than a that stood in the same slot as the place i
// of line, beside its neighbours as far away, the strongest few beside the
// heaviest node of each neighbouring place, once.
// heaviest is the node of a place with the most weight, none for none.
func heaviest(here []Weighed) Weighed {
	var x Weighed
	for _, y := range here {
		if y.W > x.W {
			x = y
		}
	}
	return x
}

func (s *Space) Stood(line [][]Weighed, i int, a Node) []Node {
	var out []Node
	for j := max(0, i-s.Reach); j <= min(len(line)-1, i+s.Reach); j++ {
		if j == i || len(line[j]) == 0 {
			continue
		}
		x := line[j][0]
		for _, y := range line[j][1:] {
			if y.W > x.W {
				x = y
			}
		}
		best := s.Best(x.N, Label(i-j))
		for _, c := range best[:min(stood, len(best))] {
			if c != a && !contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// stood is how many of the strongest beside each neighbour are asked into a
// bubble. It only bounds the cost.
const stood = 4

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
