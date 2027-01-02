package memory

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"sync"

	"ethertimes/internal/lab/rules"
	"ethertimes/internal/lab/space"
)

// Shaper is a learner of the rules of the spaces, as the trial names it. Each
// space gets one of its own.
type Shaper struct {
	Key, Name string
	New       func(seed uint64) space.Rule
	// Fixed has light always follow a tie and stop, see Memory.Fixed.
	Fixed bool
	// Once pours it in the first order of chance alone. The control always
	// takes the same way and learns no rule, so a second order only costs.
	Once bool
}

// never lets every connection grow and lets no node join a bubble but the one
// around itself, so light goes along connections alone. With light always
// following a tie and stopping, it is the control.
type never struct{}

func (never) Holds(f space.Shown) float64 {
	if f.Connection {
		return 1
	}
	return 0
}
func (never) Correct(space.Shown, bool) {}

// Shapers are the memories tried, the first held against the others. Counting
// is not among them: it found as much as the network in every run, so it told
// nothing new, as Tim chose on 2 January 2027.
var Shapers = []Shaper{
	{Key: "none", Name: "No learner, no bubbles", New: func(uint64) space.Rule { return never{} }, Fixed: true, Once: true},
	{Key: "tsetlin", Name: "Tsetlin Machine", New: func(s uint64) space.Rule { return rules.NewTsetlin(s) }},
	{Key: "network", Name: "Small network", New: func(s uint64) space.Rule { return rules.NewNetwork(s) }},
}

// Plan is how a memory is taught and judged: among how many words it guesses,
// how many gaps of each size it is judged on at the end, how many texts of the
// training it pours at most, 0 for all, and how many judged gaps a point of
// its curve is.
type Plan struct {
	Guessed, Judged, Texts, Checked, Window int
}

// Standard pours all of the text, and judges on 1,000 gaps of each size.
var Standard = Plan{Guessed: 1000, Judged: 1000, Checked: 200, Window: 512}

// seeds are the two orders of chance every memory is poured in. What holds in
// only one of them does not hold.
var seeds = [2]uint64{1, 2}

// Point is a point of a learning curve: how many texts were poured, and the
// share of covered words found among the first ten guesses, in percent.
type Point struct {
	Texts int     `json:"texts"`
	Found float32 `json:"found"`
}

// Curve is how one memory learns, as the page draws it.
type Curve struct {
	Name  string `json:"name"`
	Key   string `json:"key"`
	Order int    `json:"order"`
	// Texts of Of are poured.
	Texts int `json:"texts"`
	Of    int `json:"of"`
	// Size is the biggest part the gym covers now.
	Size string `json:"size"`
	// Asked is the share found of single covered words of each text just
	// before it was poured, over the last window of them, and Held the share
	// found of the same single covered words of texts it never learns from.
	Asked []Point `json:"asked"`
	Held  []Point `json:"held"`
	// Words, Bubbles and Connections are what information holds, and Kinds
	// what causation holds.
	Words, Bubbles, Connections, Kinds int  `json:"-"`
	Done                               bool `json:"done"`
}

// Live is the curves of every memory, as they learn.
type Live struct {
	Curves []Curve `json:"curves"`
}

// points is how many points a curve keeps at most: past it every second one
// goes, so a long run draws as finely as a short one.
const points = 240

// run is one memory as it learns, in one order of chance.
type run struct {
	shaper Shaper
	seed   uint64
	memory *Memory
	// of is which of the shapers it is.
	of    int
	right [sizes][]bool
	// owed is how many of the gaps of each size it found it would not have
	// found without each of what light goes through.
	owed  [sizes][through]int
	curve Curve
}

// Run pours teach into a memory for each of shapers in both orders of chance,
// at most beside at once, asking each text before it is poured, and then
// judges each on gaps of held and says what came of it. watch hears the curves
// as they grow.
func Run(ctx context.Context, teach, held []byte, shapers []Shaper, plan Plan, beside int, watch func(Live)) (string, Live, error) {
	var c *Corpus
	var gym *Gym
	var judged, checked [sizes][]Gap
	if err := safely("the gym", func() error {
		c = Read(teach, held)
		gym = NewGym(c, plan.Guessed)
		judged = gym.Gaps(c.Judge, plan.Judged, 7)
		checked = gym.Gaps(c.Judge, plan.Checked, 11)
		return nil
	}); err != nil {
		return "", Live{}, err
	}
	texts := len(c.Train)
	if plan.Texts > 0 {
		texts = min(texts, plan.Texts)
	}
	var runs []*run
	for k, s := range shapers {
		for o, seed := range seeds {
			if s.Once && o > 0 {
				break
			}
			runs = append(runs, &run{shaper: s, of: k, seed: seed, curve: Curve{Name: s.Name, Key: s.Key, Order: o + 1, Of: texts, Size: SizeName[OneWord]}})
		}
	}
	var mu sync.Mutex
	live := func() Live {
		l := Live{}
		for _, r := range runs {
			cv := r.curve
			cv.Asked, cv.Held = append([]Point{}, cv.Asked...), append([]Point{}, cv.Held...)
			l.Curves = append(l.Curves, cv)
		}
		return l
	}
	tell := func(r *run, change func(*Curve)) {
		mu.Lock()
		defer mu.Unlock()
		change(&r.curve)
		if watch != nil {
			watch(live())
		}
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	room := make(chan struct{}, max(1, beside))
	var all sync.WaitGroup
	var once sync.Once
	var failed error
	for _, r := range runs {
		// No recover: safely has one around all that can go wrong here.
		all.Go(func() {
			select {
			case room <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-room }()
			err := safely(r.shaper.Name, func() error { return r.learn(ctx, c, gym, judged, checked[OneWord], plan, texts, tell) })
			if err != nil {
				once.Do(func() { failed = err; stop() })
			}
		})
	}
	all.Wait()
	if failed != nil {
		return "", live(), failed
	}
	if err := ctx.Err(); err != nil {
		return "", live(), err
	}
	return say(judged, runs), live(), nil
}

// learn asks a gap of each text and pours it in, the texts in the order of r's
// chance, then judges the memory.
func (r *run) learn(ctx context.Context, c *Corpus, gym *Gym, judged [sizes][]Gap, checked []Gap, plan Plan, texts int, tell func(*run, func(*Curve))) error {
	r.memory = NewMemory(len(c.Word), r.shaper.New(r.seed), r.shaper.New(r.seed+100), r.shaper.New(r.seed+200))
	r.memory.Fixed = r.shaper.Fixed
	order := rand.New(rand.NewPCG(r.seed, 29)).Perm(len(c.Train))[:texts]
	chance := rand.New(rand.NewPCG(r.seed, 31))
	scores := make([]float32, len(gym.target))
	harder := &Harder{Window: plan.Window}
	var window []bool
	every := max(1, texts/points)
	checkEvery := max(1, texts/20)
	for i, t := range order {
		if i%64 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		text := c.Train[t]
		size := harder.Draw(chance)
		if gap, ok := gym.Gap(text, size, chance); ok {
			above, guessed := gym.Ask(r.memory, gap, chance, scores)
			gym.Tell(r.memory, gap, guessed)
			harder.Count(size, above < found)
			if size == OneWord {
				window = append(window, above < found)
				if len(window) > plan.Window {
					window = window[1:]
				}
			}
		}
		r.memory.Pour(text)
		if (i+1)%every == 0 || i+1 == texts {
			at, share, grown := i+1, percent(window), SizeName[harder.Size]
			tell(r, func(cv *Curve) {
				cv.Texts, cv.Size = at, grown
				cv.Asked = thin(append(cv.Asked, Point{at, share}))
			})
		}
		if (i+1)%checkEvery == 0 || i+1 == texts {
			share := percent(r.judge(gym, checked, rand.New(rand.NewPCG(r.seed, 41)), scores, nil))
			at := i + 1
			tell(r, func(cv *Curve) { cv.Held = thin(append(cv.Held, Point{at, share})) })
		}
	}
	judge := rand.New(rand.NewPCG(r.seed, 43))
	for size, gaps := range judged {
		r.right[size] = r.judge(gym, gaps, judge, scores, &r.owed[size])
	}
	words, bubbles, connections, _ := r.memory.Info.Counts()
	kinds, _, _, _ := r.memory.Cause.Counts()
	tell(r, func(cv *Curve) {
		cv.Words, cv.Bubbles, cv.Connections, cv.Kinds, cv.Done = words, bubbles, connections, kinds, true
	})
	return nil
}

// judge asks each gap and says which were found. It tells the memory nothing.
// owed, where it is not nil, counts the gaps found that would not have been
// without each of what light goes through.
func (r *run) judge(gym *Gym, gaps []Gap, chance *rand.Rand, scores []float32, owed *[through]int) []bool {
	right := make([]bool, len(gaps))
	for i, gap := range gaps {
		above, _ := gym.Ask(r.memory, gap, chance, scores)
		right[i] = above < found
		if right[i] && owed != nil {
			for k, ok := range gym.Owed(r.memory, gap, scores) {
				if ok {
					owed[k]++
				}
			}
		}
	}
	return right
}

// thin halves a curve that grew past points, keeping its last point.
func thin(ps []Point) []Point {
	if len(ps) <= points {
		return ps
	}
	out := ps[:0]
	for i := 0; i < len(ps); i += 2 {
		out = append(out, ps[i])
	}
	if last := ps[len(ps)-1]; out[len(out)-1] != last {
		out = append(out, last)
	}
	return out
}

func percent(right []bool) float32 {
	if len(right) == 0 {
		return 0
	}
	return 100 * float32(count(right)) / float32(len(right))
}

// say is what came of the runs: first whether each memory found more than the
// control, then the numbers of each.
func say(judged [sizes][]Gap, runs []*run) string {
	var verdicts, numbers []string
	rights := func(of int) (out [][sizes][]bool) {
		for _, r := range runs {
			if r.of == of {
				out = append(out, r.right)
			}
		}
		return out
	}
	for _, r := range runs {
		if r.of > 0 && r.seed == seeds[0] {
			verdicts = append(verdicts, r.shaper.Name+" "+against(rights(r.of), rights(0), runs[0].shaper.Name))
		}
	}
	for _, r := range runs {
		var parts []string
		for size, right := range r.right {
			parts = append(parts, SizeName[size]+" "+share(count(right), len(right)))
		}
		n, all := 0, 0
		for size, right := range r.right {
			for k, ok := range right {
				if judged[size][k].Truth >= 10 {
					all++
					if ok {
						n++
					}
				}
			}
		}
		parts = append(parts, "but for the ten commonest words "+share(n, all))
		for size := range sizes {
			var of []string
			for k := range through {
				of = append(of, fmt.Sprintf("%s %s", ThroughName[k], share(r.owed[size][k], count(r.right[size]))))
			}
			parts = append(parts, "of "+SizeName[size]+" found, lost without "+strings.Join(of, ", "))
		}
		parts = append(parts,
			fmt.Sprintf("%d words, %d bubbles, %d connections, %d kinds", r.curve.Words, r.curve.Bubbles, r.curve.Connections, r.curve.Kinds),
			"ways "+ways(r.memory.Behavior))
		numbers = append(numbers, fmt.Sprintf("%s, order %d: %s", r.shaper.Name, r.curve.Order, strings.Join(parts, ", ")))
	}
	return strings.Join(append(verdicts, numbers...), ".\n") + "."
}

// ways says how often behavior takes each step after each other.
func ways(b *space.Space) string {
	var parts []string
	for _, from := range []space.Node{Start, Follow, Out, In} {
		for _, to := range []space.Node{Follow, Out, In, Stop} {
			if s := b.Share(from, to, 1); s > 0 {
				parts = append(parts, fmt.Sprintf("%s then %s %.0f %%", StepName[from], StepName[to], 100*s))
			}
		}
	}
	return strings.Join(parts, ", ")
}

// safely is work behind a recover, since it runs on a goroutine of its own,
// where a panic would end the app and not the case.
func safely(name string, work func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s stopped unexpectedly: %v", name, r)
		}
	}()
	return work()
}

// against says of each size whether a found more than b, fewer, or no
// different, by the gaps only one of the two found. It counts only what holds
// in every order of chance a was poured in, each held against b in the same
// order, or in b's one order where b was poured once.
func against(a, b [][sizes][]bool, name string) string {
	var parts []string
	for size := range sizes {
		word := ""
		for s := range a {
			w := "no different"
			switch z := apart(a[s][size], b[min(s, len(b)-1)][size]); {
			case z > sure:
				w = "more"
			case z < -sure:
				w = "fewer"
			}
			if s > 0 && w != word {
				w = "no different"
			}
			word = w
		}
		parts = append(parts, SizeName[size]+" "+word)
	}
	return "against " + name + ": " + strings.Join(parts, ", ")
}

// sure is how far apart two memories have to be for luck to bring it about
// once in 100 tries.
const sure = 2.326

// apart is how far a is ahead of b in standard deviations of luck, by the gaps
// only one of them found, which is McNemar's test.
func apart(a, b []bool) float64 {
	only, other := 0, 0
	for i := range a {
		switch {
		case a[i] && !b[i]:
			only++
		case b[i] && !a[i]:
			other++
		}
	}
	if only+other == 0 {
		return 0
	}
	return float64(only-other) / math.Sqrt(float64(only+other))
}

func count(right []bool) int {
	n := 0
	for _, ok := range right {
		if ok {
			n++
		}
	}
	return n
}

// share is n of all as the user reads it, the percentage first.
func share(n, all int) string {
	return fmt.Sprintf("%.0f %% (%d of %d)", 100*float64(n)/float64(max(1, all)), n, all)
}
