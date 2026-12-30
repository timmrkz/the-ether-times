package grammar

import (
	"encoding/binary"
	"math"
	"math/rand"
	"runtime"
	"slices"
	"sync"

	"ethertimes/internal/weigh"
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
		cases := holdAll(lot.Cases)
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

// How marks are learned from: markRounds times through them at markRate, as with the
// questions of research the shipped weights learned last, in markBlocks parts, each but
// the first cut by what the ones before it taught.
const (
	markRounds = 4
	markRate   = 0.02
	markBlocks = 5
)

// MarksNeeded is how many marks there have to be before any of them is tried on what
// others taught.
const MarksNeeded = markBlocks

// Learn starts at the shipped weights and moves them by answers somebody marked, the
// oldest first. The cutter it gives has learned from them all where that did better, by
// more than chance, on marks it had not seen yet. Until then it is the shipped one. The
// trial says how both did. A few marks move little: the cues they share are kinds of
// questions and of words, and no words themselves.
func Learn(marked []Marked) (*Cutter, weigh.Trial) {
	var cases []held
	for _, c := range marked {
		if h := c.hold(); h.cues != nil {
			cases = append(cases, h)
		}
	}
	var trial weigh.Trial
	for block := 1; block < markBlocks; block++ {
		from, to := len(cases)*block/markBlocks, len(cases)*(block+1)/markBlocks
		if from == to {
			continue
		}
		learned := Shipped().after(cases[:from])
		for _, h := range cases[from:to] {
			ours, _ := learned.choose(h.cues)
			theirs, _ := Shipped().choose(h.cues)
			trial.Add(h.right[ours], h.right[theirs], 1)
		}
	}
	if !trial.Won() {
		return Shipped(), trial
	}
	return Shipped().after(cases), trial
}

// after is c once it learned from cases.
func (c *Cutter) after(cases []held) *Cutter {
	weight, moved := make([]float64, cueSlots), make([]float64, cueSlots)
	for i, w := range c.weight {
		weight[i] = float64(w)
	}
	for range markRounds {
		for _, h := range cases {
			h.learn(weight, moved, markRate)
		}
	}
	out := &Cutter{weight: make([]float32, cueSlots)}
	for i, w := range weight {
		out.weight[i] = float32(w)
	}
	return out
}

// holdAll reads the questions and their sentences, several at a time, and leaves out
// those whose answer is near none of the pieces.
func holdAll(cases []Answered) []held {
	m := weights()
	out := make([]held, len(cases))
	var wait sync.WaitGroup
	for from := range runtime.NumCPU() {
		// No recover: only the command teach runs it, never the app.
		wait.Go(func() {
			for i := from; i < len(cases); i += runtime.NumCPU() {
				out[i] = m.hold(cases[i])
			}
		})
	}
	wait.Wait()
	return slices.DeleteFunc(out, func(h held) bool { return h.cues == nil })
}

// hold is one of them, without cues where none of its pieces is near the answer.
func (m *Model) hold(c Answered) held {
	if c.From < 0 || c.To <= c.From || c.To > len(c.Sentence) {
		return held{}
	}
	return Marked{m.options(c.Question, c.Sentence), c.From, c.To}.hold()
}

// options is every piece of sentence that could answer question, with its cues.
func (m *Model) options(question, sentence string) []Option {
	q, w := m.ask(question), words(sentence)
	if q == nil || q.Kind == "yes" || len(w) == 0 || len(w) > MostWords {
		return nil
	}
	k := &taker{}
	t := m.read(plainWords(w), k)
	t.names = nameChances(w, k)
	pieces := t.pieces()
	out := make([]Option, len(pieces))
	for i, cues := range q.cues(t, k.named, pieces) {
		out[i] = Option{w[pieces[i].from].from, w[pieces[i].to-1].to, cues}
	}
	return out
}

// Option is a piece of a sentence that could answer a question, From the first of its
// bytes up to To, and what speaks for it, each cue as the place of its weight.
type Option struct {
	From, To int
	Cues     []uint32
}

// CuesWay counts the ways cues were worked out: those of another way teach nothing.
const CuesWay = 1

// Options is what can be learned from a sentence whose answer somebody marks: its
// pieces, without the cues all of them have, which tell none from another. It holds no
// word of the question or the sentence, so it can be kept once both are forgotten.
func Options(question, sentence string) []Option {
	out := weights().options(question, sentence)
	in := map[uint32]int{}
	for _, o := range out {
		slices.Sort(o.Cues)
		for _, c := range slices.Compact(slices.Clone(o.Cues)) {
			in[c]++
		}
	}
	for i, o := range out {
		out[i].Cues = slices.DeleteFunc(o.Cues, func(c uint32) bool { return len(out) > 1 && in[c] == len(out) })
	}
	return out
}

// Marked is the pieces of a sentence and where the answer stands in it, From and To
// counted as theirs are.
type Marked struct {
	Options  []Option
	From, To int
}

func (c Marked) hold() held {
	alike, best := make([]float64, len(c.Options)), 0.0
	for i, o := range c.Options {
		alike[i] = Overlap(o.From, o.To, c.From, c.To)
		best = max(best, alike[i])
	}
	if best < 0.6 {
		return held{}
	}
	// They may come from a file.
	if slices.ContainsFunc(c.Options, func(o Option) bool { return slices.ContainsFunc(o.Cues, func(x uint32) bool { return x >= cueSlots }) }) {
		return held{}
	}
	h := held{cues: make([][]uint32, len(c.Options)), right: make([]bool, len(c.Options))}
	for i, a := range alike {
		h.cues[i], h.right[i] = c.Options[i].Cues, a > best-0.02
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
