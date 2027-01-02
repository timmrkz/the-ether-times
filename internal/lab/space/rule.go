package space

// Shown is what a space says of one question of its shape, each a share from 0
// to 1, and it is all a rule is shown. The question is whether the node N joins
// the bubble B, or, where Connection says so, whether the connection from N to
// another node grows.
type Shown struct {
	Connection bool
	// Tie is how strongly the first node is tied to the second, the node the
	// bubble is around for a bubble, and Back the other way, as Space.Tie.
	Tie, Back float32
	// Share is, for a connection, its share of those of its label that leave
	// the first node, and for a bubble the share of its members the node is
	// tied to either way.
	Share float32
	// Slot is the share of the strongest places the second node stood in that
	// the first stood in too, beside the same neighbour as far away. It is
	// how the space sees that one can stand in for the other.
	Slot float32
	// Overlap is the share of the bubble around the first node that is in the
	// bubble around the second as well.
	Overlap float32
	// In says the connection is there already, or the node is in the bubble.
	In bool
}

// Shares is what is shown, as shares, In and Connection as 1 or 0.
func (f Shown) Shares() [7]float32 {
	in, of := float32(0), float32(0)
	if f.In {
		in = 1
	}
	if f.Connection {
		of = 1
	}
	return [7]float32{f.Tie, f.Back, f.Share, f.Slot, f.Overlap, in, of}
}

// Rule is the learner of a space's rules: it is shown what the space says and
// answers yes or no, and the truth corrects it. It knows no text.
type Rule interface {
	// Holds is how sure it is that the answer is yes, from 0 to 1.
	Holds(f Shown) float64
	// Correct teaches it the answer to f.
	Correct(f Shown, yes bool)
}

// Joining is what the space says of the connection from a to b of label. Slot
// and Overlap say what two nodes share in their places, and are no question of
// two that stand side by side, so they are 0.
func (s *Space) Joining(a, b Node, label Label) Shown {
	return Shown{Connection: true, Tie: s.Tie(a, b), Back: s.Tie(b, a), Share: s.Share(a, b, label), In: s.Strength(a, b, label) > 0}
}

// Belonging is what the space says of the node n and the bubble b.
func (s *Space) Belonging(n, b Node) Shown {
	c := s.center[b]
	f := Shown{Tie: s.Tie(n, c), Back: s.Tie(c, n), Slot: s.slot(n, c), Overlap: s.overlap(n, c), In: s.In(n, b)}
	if ms := s.members[b]; len(ms) > 0 {
		tied := 0
		for _, m := range ms {
			if m.n != n && (s.Tie(n, m.n) > 0 || s.Tie(m.n, n) > 0) {
				tied++
			}
		}
		f.Share = float32(tied) / float32(len(ms))
	}
	return f
}

// slot is the share of the strongest places c stood in, a neighbour x as far
// before or after it, where n stood beside x as far too, each place weighed by
// how strong it is.
func (s *Space) slot(n, c Node) float32 {
	all, both := float32(0), float32(0)
	for label, xs := range s.nodes[c].best {
		for _, x := range xs {
			w := s.nodes[c].by[label][x]
			all += w
			if s.Strength(x, n, -label) > 0 {
				both += w
			}
		}
	}
	if all == 0 {
		return 0
	}
	return both / all
}

// overlap is the share of the bubble around a that is in the bubble around b.
func (s *Space) overlap(a, b Node) float32 {
	x, y := s.around[a], s.around[b]
	if x < 0 || y < 0 || len(s.members[x]) == 0 {
		return 0
	}
	both := 0
	for _, m := range s.members[x] {
		if s.In(m.n, y) {
			both++
		}
	}
	return float32(both) / float32(len(s.members[x]))
}

// Reshape asks the rule whether n belongs in the bubble b, and puts it in or
// takes it out as the rule says.
func (s *Space) Reshape(n, b Node) {
	if sure := s.Rule.Holds(s.Belonging(n, b)); sure >= 0.5 {
		s.join(n, b, float32(sure))
	} else {
		s.leave(n, b)
	}
}
