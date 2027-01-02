package spaces

import (
	"context"
	"errors"
	"fmt"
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
	// Most is as many corrections as a learner may have while it grows. Each
	// learns until its size stops growing, and then all of a trial have as
	// many as the one that learned longest.
	Most int
}

// Against is how many words each correction holds the truth against.
const Against = 31

// Trained is what came of learning one variant with one seed.
type Trained struct {
	Learner Learner
	// Right says of each judged gap whether the truth was among the ten
	// words expected most.
	Right [exercises][]bool
	// Losses is how high it ranked the truth after each window, as ranks
	// has it, and Tuned the share it found
	// before each level and at the end, both on texts kept from training.
	Losses []float64
	Tuned  []float64
	// Levels is how many levels of bubbles the rules learned with, and
	// Lessons how many corrections it had.
	Levels, Lessons int
	// Renewed is how many times a rule that never fired started again.
	Renewed int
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

// training is one learner as it learns: where it stands, and what came of it
// so far.
type training struct {
	v       Variant
	l       Learner
	r       *rand.Rand
	src     *rand.PCG
	out     Trained
	rules   *Rules
	grows   Grower
	law     grower
	draws   int
	lessons int
	// keep puts it on the shelf, nil for no shelf.
	keep func() error
}

// start is v before its first lesson. Every learner gets the same gaps in the
// same order for the same seed.
func (j *Judge) start(v Variant, plan Plan, seed uint64) *training {
	src := rand.NewPCG(seed, 1)
	t := &training{v: v, l: j.New(v, plan, seed), r: rand.New(src), src: src, draws: max(1, v.Levels) - 1}
	t.out.Learner = t.l
	t.rules, _ = t.l.(*Rules)
	t.grows, _ = t.l.(Grower)
	return t
}

// least is as many lessons as every learner gets, so that one with levels has
// room to draw them all.
func (p Plan) least() int { return p.Steps + (levelsMost-1)*p.More }

// most is as many lessons as any learner gets.
func (p Plan) most() int { return max(p.least(), p.Most) }

// grown says whether t learned all a learner must and its size stopped
// growing, so that more lessons would only be to be as long as the others.
func (t *training) grown(plan Plan) bool {
	return t.lessons >= plan.least() && (t.grows == nil || t.law.stopped)
}

// learn teaches t until it had until lessons, or, with rest, once it has grown.
func (j *Judge) teach(ctx context.Context, t *training, plan Plan, until int, rest bool) error {
	against := make([]int32, 0, Against)
	for ; t.lessons < until && !(rest && t.grown(plan)); t.lessons++ {
		i := t.lessons
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				// What it learned is kept, so a stop loses nothing.
				return errors.Join(err, t.put())
			}
		}
		if i > 0 && i%(keepEvery*window) == 0 {
			if err := t.put(); err != nil {
				return err
			}
		}
		if at := i - plan.Steps; at >= 0 && plan.More > 0 && at%plan.More == 0 && at/plan.More < levelsMost-1 {
			t.out.Tuned = append(t.out.Tuned, j.score(t.l, j.tuned, plan))
			// A level is added for as long as the last one made the
			// guesses on the kept gaps better. The first is drawn from the
			// words alone, so it is always tried.
			n := len(t.out.Tuned)
			if t.rules != nil && at/plan.More < t.draws && (n == 1 || t.out.Tuned[n-1] > t.out.Tuned[n-2]) {
				t.rules.Draw()
			} else {
				t.draws = 0
			}
		}
		// The gaps get bigger over the first lessons, and then come in every
		// size.
		size := min(t.r.IntN(exercises), 3*i/max(1, plan.Steps))
		gap := j.learn.Gap(t.r, size)
		against = against[:0]
		for len(against) < Against {
			if w := j.learn.some(t.r); w != gap.Truth {
				against = append(against, w)
			}
		}
		t.l.Correct(plan.Sizes.seen(gap), gap.Truth, against)
		// Only a learner that grows is looked at on the way.
		if (i+1)%window == 0 && t.rules != nil {
			t.out.Renewed += t.rules.Renew()
		}
		if (i+1)%window == 0 && t.grows != nil && !t.law.stopped {
			ranks := j.ranks(t.l, plan)
			t.out.Losses = append(t.out.Losses, mean(ranks))
			// The rules are whole only once causation has its first
			// bubbles, so until then their size is not judged.
			if (t.rules == nil || len(t.rules.space.Levels) > 0) && t.law.tick(ranks) {
				t.grows.Grow()
			}
		}
	}
	return t.put()
}

// put keeps t on its shelf, if it has one.
func (t *training) put() error {
	if t.keep == nil {
		return nil
	}
	return t.keep()
}

// finish judges t once it learned.
func (j *Judge) finish(t *training, plan Plan) Trained {
	t.out.Tuned = append(t.out.Tuned, j.score(t.l, j.tuned, plan))
	t.out.Lessons = t.lessons
	if t.rules != nil {
		// The bubbles it ends with are drawn once more, to be looked at.
		t.out.Levels = len(t.rules.space.Levels)
		t.rules.Draw()
	}
	for size, gaps := range j.gaps {
		t.out.Right[size] = j.right(t.l, gaps, plan)
	}
	return t.out
}

// Train teaches v alone until it has grown, and judges it.
func (j *Judge) Train(ctx context.Context, v Variant, plan Plan, seed uint64) (Trained, error) {
	t := j.start(v, plan, seed)
	if err := j.teach(ctx, t, plan, plan.most(), true); err != nil {
		return t.out, err
	}
	return j.finish(t, plan), nil
}

// ranks are, for every gap kept from training, the share of the words guessed
// that l holds likelier than the truth there, a tie as half. It is the same
// measure for every learner, whether it counts, votes or has a loss.
func (j *Judge) ranks(l Learner, plan Plan) []float64 {
	scores := make([]float32, plan.Sizes.Guessed)
	var out []float64
	for _, gaps := range j.tuned {
		for _, gap := range gaps {
			clear(scores)
			l.Expect(plan.Sizes.seen(gap), scores)
			above := 0.0
			for w, s := range scores {
				switch {
				case w == int(gap.Truth):
				case s > scores[gap.Truth]:
					above++
				case s == scores[gap.Truth]:
					above += 0.5
				}
			}
			out = append(out, above/float64(len(scores)-1))
		}
	}
	return out
}

func mean(x []float64) float64 {
	sum := 0.0
	for _, v := range x {
		sum += v
	}
	return sum / float64(max(1, len(x)))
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
		l.Expect(plan.Sizes.seen(gap), scores)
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
		if len(l.space.Levels) == 0 {
			return Kinds{}
		}
		lv := l.space.Levels[len(l.space.Levels)-1]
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
	if len(l.space.Levels) == 0 {
		return nil
	}
	lv := l.space.Levels[len(l.space.Levels)-1]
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
	at := f - s.causation()
	level, place, b := at/(places*bubbleRoom), at/bubbleRoom%places, at%bubbleRoom
	where := "at the gap"
	if place < places-1 {
		d := besides[place]
		where = fmt.Sprintf("%d after", d)
		if d < 0 {
			where = fmt.Sprintf("%d before", -d)
		}
	}
	return fmt.Sprintf("bubble %d of level %d %s", b, level+1, where)
}

// Connections says the n strongest connections of the space of l in words.
func (j *Judge) Connections(l *Rules, n int) []string {
	var out []string
	for _, c := range l.space.Connections() {
		if len(out) >= n {
			break
		}
		out = append(out, fmt.Sprintf("%s → %s (%.2f)", j.bit(c.From), j.c.Word[j.learn.target[c.To]], c.Strength))
	}
	return out
}
