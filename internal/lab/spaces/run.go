package spaces

import (
	"context"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"unicode"
)

// The kinds of learner.
const (
	KindCounting = iota
	KindRules
	KindNetwork
)

// Variant is one learner tried: its kind, the views it reads, and for rules
// how its pools read them and how many levels of bubbles it may draw.
type Variant struct {
	Key, Name string
	Kind      int
	Pools     [][views]bool
	Levels    int
	// Reads is the views counting reads.
	Reads [views]bool
	// Beside is the key of a learner it is held against beside the first of
	// its trial, "" for none.
	Beside string
}

// Plan is how much a run learns, the same for every learner.
type Plan struct {
	Sizes Sizes
	// Steps are the corrections before the first bubbles are drawn, and More
	// those after each time they may be.
	Steps, More int
	// Judged is how many gaps of each size are judged, Tuned how many of the
	// texts kept from training say how a learner does on the way.
	Judged, Tuned int
}

// Against is how many words each correction holds the truth against.
const Against = 31

// Trained is what came of learning one variant with one seed.
type Trained struct {
	Learner Learner
	// Right says of each judged gap whether the truth was among the ten
	// words expected most.
	Right [exercises][]bool
	// Losses is its loss after each window, and Tuned the share it found
	// before each level and at the end, both on texts kept from training.
	Losses []float64
	Tuned  []float64
	// Levels is how many levels of bubbles the rules learned with.
	Levels int
}

// Judge is the one place that knows what a number or a month is.
type Judge struct {
	c     *Corpus
	gym   *Gym
	gaps  [exercises][]Gap
	tuned [exercises][]Gap
	learn *Gym
}

// NewJudge splits the texts: one in twenty of the training texts tunes, the
// rest teach, and the texts judged are never taught.
func NewJudge(c *Corpus, plan Plan) *Judge {
	var teach, tune [][]int32
	for i, t := range c.Train {
		if i%20 == 19 {
			tune = append(tune, t)
		} else {
			teach = append(teach, t)
		}
	}
	j := &Judge{c: c, gym: NewGym(c, c.Judge, plan.Sizes), learn: NewGym(c, teach, plan.Sizes)}
	j.gaps = j.gym.Gaps(7, plan.Judged)
	j.tuned = NewGym(c, tune, plan.Sizes).Gaps(11, plan.Tuned)
	return j
}

// New makes the learner of v.
func (j *Judge) New(v Variant, plan Plan, seed uint64) Learner {
	all := [views]bool{true, true, true}
	switch v.Kind {
	case KindCounting:
		return NewCounting(plan.Sizes, v.Reads)
	case KindNetwork:
		return NewNetwork(plan.Sizes, all, seed)
	}
	return NewRules(plan.Sizes, j.learn.target, v.Pools, seed)
}

// Train teaches v and judges it. Every learner gets the same gaps in the same
// order, and as many: one with levels draws its bubbles on the way, and a level
// that is of no use earns nothing, so its rules let go of it by themselves.
func (j *Judge) Train(ctx context.Context, v Variant, plan Plan, seed uint64) (Trained, error) {
	l := j.New(v, plan, seed)
	r := rand.New(rand.NewPCG(seed, 1))
	out := Trained{Learner: l}
	rules, _ := l.(*Rules)
	grows, _ := l.(Grower)
	var law grower
	draws := max(1, v.Levels) - 1
	total := plan.Steps + (levelsMost-1)*plan.More
	against := make([]int32, 0, Against)
	for i := range total {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return out, err
			}
		}
		if at := i - plan.Steps; at >= 0 && plan.More > 0 && at%plan.More == 0 {
			out.Tuned = append(out.Tuned, j.score(l, j.tuned, plan))
			// A level is added for as long as the last one made the
			// guesses on the kept gaps better. The first is drawn from the
			// words alone, so it is always tried.
			n := len(out.Tuned)
			if rules != nil && at/plan.More < draws && (n == 1 || out.Tuned[n-1] > out.Tuned[n-2]) {
				rules.Draw()
			} else {
				draws = 0
			}
		}
		// The gaps get bigger over the first lessons, and then come in every
		// size.
		size := min(r.IntN(exercises), 3*i/max(1, plan.Steps))
		gap := j.learn.Gap(r, size)
		against = against[:0]
		for len(against) < Against {
			if w := j.learn.some(r); w != gap.Truth {
				against = append(against, w)
			}
		}
		l.Correct(plan.Sizes.words(gap), gap.Truth, against)
		// Only a learner that grows needs its loss on the way.
		if (i+1)%window == 0 && grows != nil {
			// The rules say what their mistakes were, where the network
			// is judged on its loss over the kept gaps. Mistakes rise while
			// the gaps get bigger, which is no sign of too little room, so
			// the rules are judged only once every size comes.
			var now float64
			switch {
			case rules == nil:
				now = j.loss(l, plan)
			case 3*i < 2*plan.Steps:
				rules.Mistakes()
				continue
			default:
				now = rules.Mistakes()
			}
			out.Losses = append(out.Losses, now)
			if law.tick(now) {
				grows.Grow()
			}
		}
	}
	out.Tuned = append(out.Tuned, j.score(l, j.tuned, plan))
	if rules != nil {
		// The bubbles it ends with are drawn once more, to be looked at.
		out.Levels = len(rules.levels)
		rules.Draw()
	}
	for size, gaps := range j.gaps {
		out.Right[size] = j.right(l, gaps, plan)
	}
	return out, nil
}

// loss is how far off l is on the gaps kept from training, over every word
// guessed.
func (j *Judge) loss(l Learner, plan Plan) float64 {
	scores, z := make([]float32, plan.Sizes.Guessed), make([]float64, plan.Sizes.Guessed)
	sum, n := 0.0, 0
	for _, gaps := range j.tuned {
		for _, gap := range gaps {
			clear(scores)
			l.Expect(plan.Sizes.words(gap), scores)
			for w, s := range scores {
				z[w] = float64(s)
			}
			z[0], z[gap.Truth] = z[gap.Truth], z[0]
			sum += softmax(z)
			n++
		}
	}
	return sum / float64(max(1, n))
}

// some is a word guessed, each as likely as any other, so what a learner
// learns of the words held against the truth is fair to every word.
func (g *Gym) some(r *rand.Rand) int32 { return int32(r.IntN(len(g.target))) }

// right says of each gap whether its truth is among the ten words l expects
// most. A word that ties the truth counts against it.
func (j *Judge) right(l Learner, gaps []Gap, plan Plan) []bool {
	out := make([]bool, len(gaps))
	scores := make([]float32, plan.Sizes.Guessed)
	for i, gap := range gaps {
		clear(scores)
		l.Expect(plan.Sizes.words(gap), scores)
		t := scores[gap.Truth]
		above := 0
		for w, s := range scores {
			if s > t || s == t && int32(w) != gap.Truth {
				above++
			}
		}
		out[i] = above < 10
	}
	return out
}

// score is the share of gaps found, over every size.
func (j *Judge) score(l Learner, gaps [exercises][]Gap, plan Plan) float64 {
	n, right := 0, 0
	for _, g := range gaps {
		for _, ok := range j.right(l, g, plan) {
			n++
			if ok {
				right++
			}
		}
	}
	return float64(right) / float64(max(1, n))
}

// Kinds is whether the words that share most with a number are numbers, and
// with a month months, against how often they would be by lot.
type Kinds struct {
	Numbers, Months       [2]int // of the five nearest of each: how many are of its kind, of how many
	NumbersLot, MonthsLot float64
}

var months = []string{"january", "february", "march", "april", "june", "july", "august", "september", "october", "november", "december"}

func number(w string) bool {
	digit := false
	for _, r := range w {
		switch {
		case unicode.IsDigit(r):
			digit = true
		case r != ',' && r != '.':
			return false
		}
	}
	return digit
}

// Kinds judges the words by how alike a learner holds them: for the rules by
// the bubbles two words share, for the network by how alike it reads them out.
func (j *Judge) Kinds(l Learner) Kinds {
	words := j.learn.target
	var alike func(a, b int) float64
	has := func(int) bool { return true }
	switch l := l.(type) {
	case *Rules:
		if len(l.levels) == 0 {
			return Kinds{}
		}
		lv := l.levels[len(l.levels)-1]
		of := func(i int) []int32 { return lv.Of[words[i]] }
		has = func(i int) bool { return len(of(i)) > 0 }
		alike = func(a, b int) float64 {
			x, y := of(a), of(b)
			both := 0
			for _, v := range x {
				if slices.Contains(y, v) {
					both++
				}
			}
			return float64(both) / float64(len(x)+len(y)-both)
		}
	case *Network:
		alike = func(a, b int) float64 {
			x, y := l.out[a], l.out[b]
			dot, nx, ny := 0.0, 0.0, 0.0
			for u := range x {
				dot += float64(x[u] * y[u])
				nx += float64(x[u] * x[u])
				ny += float64(y[u] * y[u])
			}
			return dot / math.Sqrt(nx*ny+1e-12)
		}
	default:
		return Kinds{}
	}
	var k Kinds
	var with []int
	numbers, monthsIn := 0, 0
	for i := range words {
		if has(i) {
			with = append(with, i)
			w := j.c.Word[words[i]]
			if number(w) {
				numbers++
			}
			if slices.Contains(months, w) {
				monthsIn++
			}
		}
	}
	if len(with) < 2 {
		return k
	}
	k.NumbersLot = float64(numbers) / float64(len(with))
	k.MonthsLot = float64(monthsIn) / float64(len(with))
	for _, i := range with {
		w := j.c.Word[words[i]]
		isNumber, isMonth := number(w), slices.Contains(months, w)
		if !isNumber && !isMonth {
			continue
		}
		near := slices.Clone(with)
		near = slices.DeleteFunc(near, func(o int) bool { return o == i })
		sims := make(map[int]float64, len(near))
		for _, o := range near {
			sims[o] = alike(i, o)
		}
		slices.SortFunc(near, func(a, b int) int {
			switch {
			case sims[a] > sims[b]:
				return -1
			case sims[a] < sims[b]:
				return 1
			}
			return a - b
		})
		for _, o := range near[:min(5, len(near))] {
			ow := j.c.Word[words[o]]
			if isNumber {
				k.Numbers[1]++
				if number(ow) {
					k.Numbers[0]++
				}
			} else {
				k.Months[1]++
				if slices.Contains(months, ow) {
					k.Months[0]++
				}
			}
		}
	}
	return k
}

// Bubbles says a few bubbles in words: the bits of the rule and the words it
// holds, the largest first.
func (j *Judge) Bubbles(l *Rules, n int) []string {
	if len(l.levels) == 0 {
		return nil
	}
	lv := l.levels[len(l.levels)-1]
	var out []string
	for b, rule := range lv.clauses {
		if len(lv.Bubbles[b]) < 4 || len(out) >= n {
			continue
		}
		var when []string
		for _, f := range rule {
			when = append(when, j.bit(f))
		}
		var in []string
		for _, w := range lv.Bubbles[b][:min(8, len(lv.Bubbles[b]))] {
			in = append(in, j.c.Word[j.learn.target[w]])
		}
		out = append(out, strings.Join(when, " and ")+" → "+strings.Join(in, ", "))
	}
	return out
}

// bit says a bit in words.
func (j *Judge) bit(f uint32) string {
	s := j.learn.sizes
	switch {
	case f < s.behavior():
		return `"` + j.c.Word[f] + `" near`
	case f < s.causation():
		k := uint32(s.Known + 2)
		slot, w := int((f-s.behavior())/k), (f-s.behavior())%k
		d := slot - far
		if d >= 0 {
			d++
		}
		word := "covered"
		switch {
		case int(w) == s.Known+1:
			word = "the edge"
		case int(w) < s.Known:
			word = `"` + j.c.Word[w] + `"`
		}
		where := "after"
		if d < 0 {
			where, d = "before", -d
		}
		return word + " " + string(rune('0'+d)) + " " + where
	}
	return "a bubble"
}
