package reader

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
)

// The last layer is taught once, by hand, with answers people marked in public texts, and
// shipped, see the command teach. Everything before it stays as its maker made it, so it is
// 768 weights that are held to where they began.
//
// The user's own marks do not teach it. Tried the way the app would get them, a hundred to
// two hundred were needed before it could be seen to gain, and marks dealt out at random
// were let in now and then, see docs/decisions/2026-12-30-a-small-model-that-reads.md.

// Asked is a question with a sentence that answers it, and the bytes of the sentence its
// answer stands at.
type Asked struct {
	Question, Sentence string
	From, To           int
}

// Lesson is an Asked as the last layer sees it: a state for each piece of the sentence, and
// the pieces its answer begins and ends with.
type Lesson struct {
	states   [][]float64
	from, to int
}

// Lesson is the answer from byte from up to to of a's sentence with the model's states of
// a, and ok false where no piece stands there. States of another shape are refused.
func (a Ask) Lesson(states [][]float64, from, to int) (l Lesson, ok bool, err error) {
	if err := a.fits(states); err != nil {
		return Lesson{}, false, err
	}
	l = Lesson{from: -1, to: -1}
	for i, p := range a.of {
		if l.from < 0 && p.to > from {
			l.from = i
		}
		if p.from < to {
			l.to = i
		}
	}
	if l.from < 0 || l.to < l.from || l.to-l.from >= mostPieces {
		return Lesson{}, false, nil
	}
	l.states = states[a.start : a.start+len(a.of)]
	return l, true, nil
}

const (
	// rate, handed and hold are how far a step goes, how many lessons it is of, and how
	// hard the weights are held to the maker's, in lessons.
	rate   = 0.002
	handed = 16
	hold   = 1.0
	// rounds is how often the lessons are gone through.
	rounds = 3
)

// Teach is the maker's last layer once it learned from lessons, as taught.f32 holds it.
func Teach(lessons []Lesson) []byte {
	h := after(lessons)
	var out []byte
	for _, w := range [][wide]float64{h.from, h.to} {
		for _, x := range w {
			out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(x)))
		}
	}
	return out
}

// after is the maker's layer once it learned from lessons, by Adam's rule. The order is the
// same each time, so the same lessons teach the same.
func after(lessons []Lesson) *head {
	out := maker
	weights := [2]*[wide]float64{&out.from, &out.to}
	start := [2]*[wide]float64{&maker.from, &maker.to}
	var mean, spread [2][wide]float64
	order := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same order each time, no secret
	step := 0.0
	for range rounds {
		turn := order.Perm(len(lessons))
		for at := 0; at < len(turn); at += handed {
			some := turn[at:min(at+handed, len(turn))]
			step++
			for end, w := range weights {
				var pull [wide]float64
				for _, i := range some {
					lessons[i].pull(w, end, &pull)
				}
				for j := range w {
					g := pull[j]/float64(len(some)) + hold*(w[j]-start[end][j])/float64(len(lessons))
					mean[end][j] = 0.9*mean[end][j] + 0.1*g
					spread[end][j] = 0.999*spread[end][j] + 0.001*g*g
					w[j] -= rate * mean[end][j] / (1 - math.Pow(0.9, step)) / (math.Sqrt(spread[end][j]/(1-math.Pow(0.999, step))) + 1e-8)
				}
			}
		}
	}
	return &out
}

// pull adds to sum how w would have to change for the piece l begins with, or for end 1 the
// one it ends with, to stand further ahead of the others.
func (l Lesson) pull(w *[wide]float64, end int, sum *[wide]float64) {
	says, most := make([]float64, len(l.states)), math.Inf(-1)
	for i, s := range l.states {
		says[i] = dot(w, s)
		most = max(most, says[i])
	}
	all := 0.0
	for i := range says {
		says[i] = math.Exp(says[i] - most)
		all += says[i]
	}
	right := [2]int{l.from, l.to}[end]
	for i, s := range l.states {
		by := says[i] / all
		if i == right {
			by--
		}
		for j, x := range s {
			sum[j] += by * x
		}
	}
}
