package grammar

import (
	"encoding/binary"
	"math"
	"math/rand"
	"runtime"
	"slices"
	"sync"
)

// Answered is a question with a sentence that answers it, and the bytes of the
// sentence the answer stands at: what the cutter learns from.
type Answered struct {
	Question string `json:"question"`
	Sentence string `json:"sentence"`
	From     int    `json:"from"`
	To       int    `json:"to"`
}

// AnswerLot is answered questions that are gone through so many Rounds, each
// changing the weights by Rate at most at first and by less the more often it did.
type AnswerLot struct {
	Cases  []Answered
	Rounds int
	Rate   float64
}

// held is one answered question as the cutter sees it: the cues of each piece,
// and which of the pieces is the answer or as near to it as any.
type held struct {
	cues  [][]uint32
	right []bool
}

// TeachAnswers makes a cutter that learned one lot after the other, so the last
// says most, and writes it the way answers.bin has it.
func TeachAnswers(lots []AnswerLot) []byte {
	weight := make([]float64, cueSlots)
	order := rand.New(rand.NewSource(1)) //nolint:gosec // the same order each time, so the same weights
	for _, lot := range lots {
		cases := hold(lot.Cases)
		moved, sum, taken := make([]float64, cueSlots), make([]float64, cueSlots), 0.0
		for round := range lot.Rounds {
			for n, i := range order.Perm(len(cases)) {
				cases[i].learn(weight, moved, lot.Rate)
				// The mean over the way is steadier than where it ends.
				if round > 0 && n%500 == 0 {
					taken++
					for j, w := range weight {
						sum[j] += w
					}
				}
			}
		}
		for j := range sum {
			if taken > 0 {
				weight[j] = sum[j] / taken
			}
		}
	}
	return writeCutter(weight)
}

// learn moves the weights towards the pieces that are right, by how likely each
// was taken to be.
func (h held) learn(weight, moved []float64, rate float64) {
	sums := make([]float64, len(h.cues))
	for i, f := range h.cues {
		for _, x := range f {
			sums[i] += weight[x]
		}
	}
	top, all, right := slices.Max(sums), 0.0, 0.0
	for i := range sums {
		sums[i] = math.Exp(sums[i]-top) + 1e-9
		all += sums[i]
		if h.right[i] {
			right += sums[i]
		}
	}
	for i, s := range sums {
		off := s / all
		if h.right[i] {
			off -= s / right
		}
		if math.Abs(off) < 0.002 {
			continue
		}
		for _, x := range h.cues[i] {
			moved[x] += off * off
			weight[x] -= rate * off / math.Sqrt(moved[x]+5)
		}
	}
}

// hold reads the questions and their sentences, several at a time, and leaves out
// those whose answer is near none of the pieces.
func hold(cases []Answered) []held {
	m := weights()
	out := make([]held, len(cases))
	var wait sync.WaitGroup
	for from := range runtime.NumCPU() {
		wait.Go(func() {
			for i := from; i < len(cases); i += runtime.NumCPU() {
				out[i] = m.hold(cases[i])
			}
		})
	}
	wait.Wait()
	return slices.DeleteFunc(out, func(h held) bool { return h.cues == nil })
}

func (m *Model) hold(c Answered) held {
	q, w := m.ask(c.Question), words(c.Sentence)
	if q == nil || len(w) == 0 || len(w) > MostWords {
		return held{}
	}
	k := &taker{}
	t := m.read(plainWords(w), k)
	pieces := t.pieces()
	alike, best := make([]float64, len(pieces)), 0.0
	for i, p := range pieces {
		alike[i] = Overlap(w[p.from].from, w[p.to-1].to, c.From, c.To)
		best = max(best, alike[i])
	}
	if best < 0.6 {
		return held{}
	}
	h := held{cues: q.cues(t, k.named, pieces), right: make([]bool, len(pieces))}
	for i, a := range alike {
		h.right[i] = a > best-0.02
	}
	return h
}

// Overlap is how much two stretches of one text have in common, 1 where they are
// the same and 0 where they do not meet.
func Overlap(from, to, otherFrom, otherTo int) float64 {
	return 2 * float64(max(0, min(to, otherTo)-max(from, otherFrom))) / float64(to-from+otherTo-otherFrom)
}

// writeCutter writes the weights as whole numbers of one byte, all by one step.
func writeCutter(weight []float64) []byte {
	top := 1e-9
	for _, w := range weight {
		top = max(top, math.Abs(w))
	}
	step := top / math.MaxInt8
	out := binary.LittleEndian.AppendUint32(nil, math.Float32bits(float32(step)))
	for _, w := range weight {
		out = append(out, byte(int8(math.Round(w/step))))
	}
	return out
}
