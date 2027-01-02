package spaces

import (
	"cmp"
	"slices"
)

// Space is what stays of learning, kept apart from the learner that shapes
// it, and it can be looked at. Its nodes are the words. A bubble is the words
// one rule counts for, drawn when a level ends, and on the next level it is a
// bit of causation. A connection leads from a bit a rule holds, a word at a
// place or a bubble at a place, to each word of its bubble, as strong as the
// rule counts for that word. No list says what a bubble is about.
type Space struct {
	Levels []*Level
}

// Connection is one connection of the space: from the bit From, held by the
// rule of bubble Bubble of level Level, to the word To, among the words
// guessed, as strong as Strength.
type Connection struct {
	From          uint32
	To            int32
	Level, Bubble int
	Strength      float32
}

// Connections are all the connections of the space, the strongest first.
func (s *Space) Connections() []Connection {
	var out []Connection
	for k, lv := range s.Levels {
		for b, held := range lv.clauses {
			for _, f := range held {
				for i, w := range lv.Bubbles[b] {
					out = append(out, Connection{From: f, To: w, Level: k, Bubble: b, Strength: lv.Strength[b][i]})
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Connection) int { return cmp.Compare(b.Strength, a.Strength) })
	return out
}
