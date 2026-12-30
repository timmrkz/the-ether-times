package reader

import (
	"math"
	"math/rand/v2"

	"ethertimes/internal/weigh"
)

// The last step of the model learns from words a person marked. Everything before it stays
// as its maker made it, so a lesson moves 768 weights that are held to where they began: a
// few marks move them little. In a first try 160 answers people marked in public texts put
// the right words of 1,415 other questions at 64 of 100, where the maker's have 57.

// Layer is the last step as somebody's marks taught it, nil for the maker's own.
type Layer struct{ head }

// Asked is a question with a sentence that answers it, and the bytes of the sentence its
// answer stands at.
type Asked struct {
	Question, Sentence string
	From, To           int
}

// Lesson is an Asked as the last step sees it: a state for each piece of the sentence, and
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
	// blocks is into how many parts the lessons are cut, each but the first tried with what
	// those before it taught.
	blocks = 5
	// Needed is how many lessons there have to be before any is tried.
	Needed = blocks
	// rate, handed and hold are how far a step goes, how many lessons it is of, and how
	// hard the weights are held to the maker's, in lessons. They were chosen in a try with
	// 40 to 2,808 lessons, and in none was it worse than the maker's on the app's own.
	rate   = 0.002
	handed = 16
	hold   = 1.0
	// passes is about how many lessons are gone through in all, the same ones again where
	// they are few, but from fewest to oftest times.
	passes = 3000
	fewest = 3
	oftest = 30
)

// Learn is the last step taught by lessons, in the order they were given, and how that did
// on lessons it had not seen beside the maker's. It is nil unless it won by more than
// chance gives. Made 12 times of public answers, 320 lessons won 9 times and 160 won 4.
func Learn(lessons []Lesson) (*Layer, weigh.Trial) {
	var trial weigh.Trial
	for block := 1; block < blocks; block++ {
		from, to := len(lessons)*block/blocks, len(lessons)*(block+1)/blocks
		if from == 0 || from == to {
			continue
		}
		taught := after(lessons[:from])
		for _, l := range lessons[from:to] {
			trial.Add(l.right(taught), l.right(&shipped), 1)
		}
	}
	if !trial.Won() {
		return nil, trial
	}
	return &Layer{*after(lessons)}, trial
}

// right says that by h the words of l are mostly the answer: what both have is at least
// half of all that either has.
func (l Lesson) right(h *head) bool {
	from, to := h.best(l.states)
	both := min(to, l.to) - max(from, l.from) + 1
	return 2*both >= max(to, l.to)-min(from, l.from)+1
}

// after is the maker's step once it learned from lessons, by Adam's rule. The order is the
// same each time, so the same lessons teach the same.
func after(lessons []Lesson) *head {
	out := shipped
	weights := [2]*[wide]float64{&out.from, &out.to}
	start := [2]*[wide]float64{&shipped.from, &shipped.to}
	var mean, spread [2][wide]float64
	order := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same order each time, no secret
	step := 0.0
	for range max(fewest, min(oftest, passes/max(1, len(lessons)))) {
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
