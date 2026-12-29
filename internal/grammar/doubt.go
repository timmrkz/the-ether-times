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
// near is where a part in doubt is right about as often as wrong, 52 of 100,
// counted on 3,200 public questions the parser never learned from, against the
// trees Stanza makes of them. Of the parts it is sure of, 93 of 100, 91 are right.
const (
	near  = 3
	turns = 12
)

// sure reads the question once more for each close choice, turned, and names the
// parts that come out another way. They stay, since more of them are right than
// wrong, and whoever reads them can count them for less.
func (m *Model) sure(w []string, k *taker, r reading) Parts {
	var doubt [five]bool
	for _, c := range k.close(near, turns) {
		other := m.read(w, &taker{turned: c}).apart()
		for i := range doubt {
			doubt[i] = doubt[i] || other.heads[i] != r.heads[i]
		}
	}
	for i, d := range doubt {
		if d {
			r.Unsure = append(r.Unsure, names[i])
		}
	}
	return r.Parts
}
