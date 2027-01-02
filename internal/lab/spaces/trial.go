package spaces

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
)

// Trial is learners tried side by side, each with both orders of chance. The
// others are held against the first, and against the one their Beside names.
type Trial struct {
	Name     string
	Variants []Variant
}

// seeds are the two orders of chance every learner is taught in. What holds in
// only one of them does not hold.
var seeds = [2]uint64{1, 2}

// The learners, by what they are.
var (
	each   = [][views]bool{{Information: true}, {Behavior: true}, {Causation: true}}
	shared = [][views]bool{{true, true, true}}

	common  = Variant{Key: "common", Name: "How common words are, alone", Kind: KindCounting}
	placed  = Variant{Key: "placed", Name: "Counting which word stands where", Kind: KindCounting, Reads: [views]bool{Behavior: true}}
	near    = Variant{Key: "near", Name: "Counting that and the words near", Kind: KindCounting, Reads: [views]bool{Information: true, Behavior: true}}
	network = Variant{Key: "network", Name: "Small network", Kind: KindNetwork}
	rules   = Variant{Key: "rules", Name: "Tsetlin, three pools", Kind: KindRules, Pools: each, Levels: levelsMost}
)

// levelsMost is how many levels of bubbles a learner of rules draws.
const levelsMost = 3

// without is the rules with one space taken out.
func without(view int) Variant {
	v := Variant{Key: "no " + ViewName[view], Name: "Without " + ViewName[view], Kind: KindRules, Levels: levelsMost, Beside: rules.Key}
	for i, p := range each {
		if i != view {
			v.Pools = append(v.Pools, p)
		}
	}
	// The bubbles are only read by causation, so without it there is no
	// second level to learn.
	if view == Causation {
		v.Levels = 1
	}
	return v
}

// Trials are the trials of issue 797, in the order they run. In each the
// learners are held against the stronger way of counting.
var Trials = []Trial{
	{Name: "The Tsetlin Machine, a small network and counting", Variants: []Variant{placed, near, common, network, rules}},
	{Name: "The Tsetlin Machine with each space taken out", Variants: []Variant{placed, rules, without(Information), without(Behavior), without(Causation)}},
	{Name: "The Tsetlin Machine in one pool for all three spaces", Variants: []Variant{placed, rules,
		{Key: "one pool", Name: "Tsetlin, one pool", Kind: KindRules, Pools: shared, Levels: levelsMost, Beside: rules.Key}}},
}

// Standard is how much each learner of a trial learns and how much is judged.
var Standard = Plan{Sizes: Sizes{Known: 5000, Guessed: 1000}, Steps: 200_000, More: 100_000, Most: 4_000_000, Judged: 2000, Tuned: 500}

// Run teaches every learner of t with both orders of chance, at most beside of
// them at once, and says what came of it in words and numbers. Each goes on
// from what shelf kept of it, and is kept there as it learns.
func (t Trial) Run(ctx context.Context, teach, held []byte, plan Plan, beside int, shelf Shelf) (string, error) {
	j := NewJudge(Read(teach, held), plan)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var runs []*training
	for _, v := range t.Variants {
		for _, seed := range seeds {
			r := j.start(v, plan, seed)
			if _, err := shelf.take(r, plan, seed); err != nil {
				// What cannot be read is learned anew.
				r = j.start(v, plan, seed)
			}
			r.keep = func() error { return shelf.put(r, plan, seed) }
			runs = append(runs, r)
		}
	}
	// Each learns until it has grown, then all as long as the longest, then
	// each is judged.
	if err := forAll(ctx, runs, beside, func(r *training) error { return j.teach(ctx, r, plan, plan.most(), true) }); err != nil {
		return "", err
	}
	longest := 0
	for _, r := range runs {
		longest = max(longest, r.lessons)
	}
	if err := forAll(ctx, runs, beside, func(r *training) error { return j.teach(ctx, r, plan, longest, false) }); err != nil {
		return "", err
	}
	got := make([][len(seeds)]Trained, len(t.Variants))
	if err := forAll(ctx, runs, beside, func(r *training) error {
		i := slices.IndexFunc(runs, func(o *training) bool { return o == r })
		got[i/len(seeds)][i%len(seeds)] = j.finish(r, plan)
		return nil
	}); err != nil {
		return "", err
	}
	return j.say(t, got), nil
}

// each does work for every run, at most beside at once, and stops them all at
// the first that fails.
func forAll(ctx context.Context, runs []*training, beside int, work func(*training) error) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	room := make(chan struct{}, max(1, beside))
	var all sync.WaitGroup
	var once sync.Once
	var failed error
	for _, r := range runs {
		// No recover: safely has one around all that can go wrong here.
		all.Go(func() {
			room <- struct{}{}
			defer func() { <-room }()
			if err := safely(r.v.Name, func() error { return work(r) }); err != nil {
				once.Do(func() { failed = err; stop() })
			}
		})
	}
	all.Wait()
	if failed == nil {
		failed = ctx.Err()
	}
	return failed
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

// say is what came of a trial: first whether more was found, then the numbers
// of each learner, and for a learner of rules a few of its bubbles.
func (j *Judge) say(t Trial, got [][len(seeds)]Trained) string {
	at := map[string]int{}
	for i, v := range t.Variants {
		at[v.Key] = i
	}
	var verdicts, numbers []string
	for i, v := range t.Variants {
		if i > 0 {
			verdicts = append(verdicts, v.Name+" "+against(got[i], got[0], t.Variants[0].Name))
		}
		if v.Beside != "" {
			verdicts = append(verdicts, v.Name+" "+against(got[i], got[at[v.Beside]], t.Variants[at[v.Beside]].Name))
		}
		for s, o := range got[i] {
			numbers = append(numbers, fmt.Sprintf("%s, order %d: %s", v.Name, s+1, j.numbers(o)))
		}
	}
	return strings.Join(append(verdicts, numbers...), ".\n") + "."
}

// numbers are those of one learner taught once.
func (j *Judge) numbers(o Trained) string {
	var parts []string
	for size, right := range o.Right {
		parts = append(parts, ExerciseName[size]+" "+share(count(right), len(right)))
	}
	// Most covered words are "the" and the like, so the others are told apart.
	n, all := 0, 0
	for size, right := range o.Right {
		for i, ok := range right {
			if j.gaps[size][i].Truth >= 10 {
				all++
				if ok {
					n++
				}
			}
		}
	}
	parts = append(parts, "but for the ten commonest words "+share(n, all), fmt.Sprintf("size %d", o.Learner.Size()), fmt.Sprintf("lessons %d", o.Lessons), fmt.Sprintf("on the way %.3f", o.Tuned))
	// Only a learner that grows is looked at on the way.
	if len(o.Losses) > 0 {
		parts = append(parts, fmt.Sprintf("words ranked over the truth on the way %.3f", o.Losses))
	}
	if _, ok := o.Learner.(*Rules); ok {
		parts = append(parts, fmt.Sprintf("levels of bubbles %d", o.Levels), fmt.Sprintf("rules used again %d", o.Renewed))
	}
	if k := j.Kinds(o.Learner); k.Numbers[1]+k.Months[1] > 0 {
		parts = append(parts, fmt.Sprintf("beside a number a number %s, by lot %.0f %%", share(k.Numbers[0], k.Numbers[1]), 100*k.NumbersLot),
			fmt.Sprintf("beside a month a month %s, by lot %.0f %%", share(k.Months[0], k.Months[1]), 100*k.MonthsLot))
	}
	if r, ok := o.Learner.(*Rules); ok {
		if few := j.Bubbles(r, 6); len(few) > 0 {
			parts = append(parts, "bubbles: "+strings.Join(few, " | "))
		}
		if few := j.Connections(r, 8); len(few) > 0 {
			parts = append(parts, "strongest connections: "+strings.Join(few, " | "))
		}
	}
	return strings.Join(parts, ", ")
}

// against says of each exercise whether a found more than b, fewer, or no
// different, by the gaps only one of the two found. It counts only what holds
// in both orders of chance.
func against(a, b [len(seeds)]Trained, name string) string {
	var parts []string
	for size := range exercises {
		word := ""
		for s := range seeds {
			w := "no different"
			switch z := apart(a[s].Right[size], b[s].Right[size]); {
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
		parts = append(parts, ExerciseName[size]+" "+word)
	}
	return "against " + name + ": " + strings.Join(parts, ", ")
}

// sure is how far apart two learners have to be for luck to bring it about
// once in 100 tries.
const sure = 2.326

// apart is how far a is ahead of b in standard deviations of luck, by the
// gaps only one of them found, which is McNemar's test.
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
