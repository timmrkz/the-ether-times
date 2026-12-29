package grammar

// five are the parts a question can be in doubt about, in the order of names.
const five = 5

var names = [five]string{"asked", "of", "verb", "doer", "object"}

// reading is the parts with the word of the question each hangs on, -1 for none.
type reading struct {
	Parts
	heads [five]int
}

// A part is in doubt where turning one choice of the parser that was nearly
// taken the other way gives another. near is how close such a choice was, and
// turns the most that are tried.
//
// near is where a part left empty was right about as often as wrong, 56 of 100,
// counted on 3,200 public questions the parser never learned from, against the
// trees Stanza makes of them: 94 of 100 filled parts stay, and 92 of 100 of those
// are right, 90 before.
const (
	near  = 3
	turns = 12
)

// sure reads the question once more for each close choice, turned, and empties
// the parts that come out another way.
func (m *Model) sure(w []string, k *taker, r reading) Parts {
	var doubt [five]bool
	for _, c := range k.close(near, turns) {
		other := m.read(w, &taker{turned: c}).apart()
		for i := range doubt {
			doubt[i] = doubt[i] || other.heads[i] != r.heads[i]
		}
	}
	return r.leave(doubt)
}

// leave empties the parts in doubt. What stood in one is then among the Rest.
func (r reading) leave(doubt [five]bool) Parts {
	for i, p := range []*string{&r.Asked, &r.Of, &r.Verb, &r.Doer, &r.Object} {
		if !doubt[i] {
			continue
		}
		if *p != "" && names[i] != "verb" {
			r.Rest = append(r.Rest, *p)
		}
		*p, r.Unsure = "", append(r.Unsure, names[i])
	}
	return r.Parts
}
