package grammar

import (
	"math"
	"math/rand"
)

// How the kinds are learned: so many times through the questions, each weight moving
// by a rate that falls as it moves, and pulled towards nothing a little.
const (
	kindRounds = 6
	kindRate   = 0.3
	leastKind  = 0.05
)

// kindCase is a question by its cues, with the kind of its answer.
type kindCase struct {
	cues []uint64
	kind int
}

// TeachKinds learns from questions with their answers what kind of thing each asks
// for, and gives the bytes of internal/grammar/kinds.bin. Nobody marks a kind: it is
// read off the answer in its sentence.
func TeachKinds(answered []Answered) []byte {
	m := weights()
	var cases []kindCase
	for _, a := range answered {
		t, r, q := m.kindAsked(a.Question)
		k := m.kindSaid(a.Sentence, a.From, a.To)
		if q >= 0 && k >= 0 && t.kindSays(r) < 0 {
			cases = append(cases, kindCase{t.kindCues(r, q), k})
		}
	}
	type weight struct{ w, moved [kindCount]float64 }
	rows := map[uint64]*weight{}
	order := rand.New(rand.NewSource(1)) //nolint:gosec // the same order each time, so the same weights
	score := make([]float32, kindCount)
	for range kindRounds {
		for _, i := range order.Perm(len(cases)) {
			c := cases[i]
			clear(score)
			for _, h := range c.cues {
				if rows[h] == nil {
					rows[h] = &weight{}
				}
				for k := range kindCount {
					score[k] += float32(rows[h].w[k])
				}
			}
			for k, says := range likely(score) {
				if k == c.kind {
					says--
				}
				for _, h := range c.cues {
					x := rows[h]
					g := says + 1e-3*x.w[k]
					x.moved[k] += g * g
					x.w[k] -= kindRate * g / math.Sqrt(x.moved[k]+1)
				}
			}
		}
	}
	out := make([]row, 0, len(rows))
	for h, x := range rows {
		w := make([]float32, kindCount)
		for k := range w {
			w[k] = float32(x.w[k])
		}
		out = append(out, row{h, w})
	}
	return pack(kindCount, out, leastKind, mostWeight).bytes(nil)
}

// kindAsked is a question with the word that asks, none where nothing does or where it
// asks how or why.
func (m *Model) kindAsked(question string) (*tree, reading, int) {
	w := words(question)
	if len(w) == 0 || len(w) > MostWords {
		return nil, reading{}, none
	}
	t := m.read(plainWords(w), &taker{})
	r, q := t.apart(), t.question()
	if is(r.Kind, "yes", "why") || r.Kind == "how" && !t.degree(q) {
		q = none
	}
	return t, r, q
}

// kindSaid is the kind of what a sentence says between two bytes, as a place of kinds,
// none where no word is there.
func (m *Model) kindSaid(sentence string, from, to int) int {
	w := words(sentence)
	if len(w) == 0 || len(w) > MostWords {
		return none
	}
	k := &taker{}
	t := m.read(plainWords(w), k)
	says := capitals(plainWords(w))
	day, count, named, all := false, false, 0, 0
	for i, x := range w {
		if x.from < from || x.to > to {
			continue
		}
		switch {
		case when(x.text):
			day = true
		case t.tags[i] == "NUM" || t.tags[i] == "SYM":
			count = true
		case is(t.tags[i], "NOUN", "PROPN", "VERB", "ADJ", "X"):
			if nameChance(x.text, k.named[i], says[i]) >= 0.5 {
				named++
			}
		default:
			continue
		}
		all++
	}
	switch {
	case all == 0:
		return none
	case day && named <= all/2:
		return dayKind
	case named*2 >= all:
		return nameKind
	case count:
		return amountKind
	}
	return thingKind
}

// Answered is a question with a sentence that answers it, and the bytes of the
// sentence the answer stands at.
type Answered struct {
	Question string `json:"question"`
	Sentence string `json:"sentence"`
	From     int    `json:"from"`
	To       int    `json:"to"`
}
