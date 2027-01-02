package spaces

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"

	"ethertimes/internal/lab/graph"
	learn "ethertimes/internal/lab/rules"
)

// Shaper is a learner of the rules of the memory's spaces, as a trial names it.
type Shaper struct {
	Key, Name string
	New       func(seed uint64) graph.Rule
}

// never lets every connection grow and says no to every bubble, so no bubble
// holds more than the node it is around, and light goes along connections alone.
type never struct{}

func (never) Holds(f graph.Belongs) float64 {
	if f.Connection {
		return 1
	}
	return 0
}
func (never) Correct(graph.Belongs, bool) {}

// Shapers are the learners the memory is tried with, the first held against
// the others: the space with no bubbles, then each learner of their rule.
var Shapers = []Shaper{
	{Key: "none", Name: "No learner: every connection grows, no bubbles", New: func(uint64) graph.Rule { return never{} }},
	{Key: "counting", Name: "Graph and bubbles shaped by counting", New: func(uint64) graph.Rule { return learn.NewCounting() }},
	{Key: "tsetlin", Name: "Graph and bubbles shaped by the Tsetlin Machine", New: func(s uint64) graph.Rule { return learn.NewTsetlin(s) }},
	{Key: "network", Name: "Graph and bubbles shaped by a small network", New: func(s uint64) graph.Rule { return learn.NewNetwork(s) }},
}

// Point is how a memory is doing as it is poured full: of the gaps it was
// asked last, the share it found among its first ten guesses, once Texts of
// the Of texts are poured in.
type Point struct {
	Line      string
	Texts, Of int
	Found     float64
}

// watchEvery is how many texts are poured between two points, and asked how
// many of the gaps asked last a point counts.
const (
	watchEvery = 500
	asked      = 250
)

// MemoryPlan is how a memory is taught and judged: among how many words it
// guesses, how many texts are poured in for each gap it is asked, and how many
// gaps of each size it is judged on.
type MemoryPlan struct {
	Guessed, PourEvery, Judged int
}

// MemoryStandard pours in every text and asks a gap after every fourth.
var MemoryStandard = MemoryPlan{Guessed: 1000, PourEvery: 4, Judged: 2000}

// taught is one memory as it learned, in one order of chance.
type taught struct {
	shaper Shaper
	seed   uint64
	memory *Memory
	chance *rand.PCG
	right  [exercises][]bool
}

// RunMemory pours teach into a memory for each of shapers in both orders of
// chance, at most beside at once, asking it gaps on the way, until it holds
// the share part of all the texts. Then it judges each on gaps of held and
// says what came of it. Each goes on from what shelf kept of it, and is kept
// there as it is poured and when it is stopped, so a part after another pours
// only what the one before did not.
//
// watch, when it is not nil, hears how each memory is doing as it is poured,
// from several goroutines at once.
func RunMemory(ctx context.Context, teach, held []byte, shapers []Shaper, plan MemoryPlan, part float64, beside int, shelf Shelf, watch func(Point)) (string, error) {
	var c *Corpus
	var gym *Gym
	var judged [exercises][]Gap
	if err := safely("the gym", func() error {
		c = Read(teach, held)
		gym = NewGym(c, c.Train, Sizes{Guessed: plan.Guessed})
		judged = NewGym(c, c.Judge, Sizes{Guessed: plan.Guessed}).Gaps(7, plan.Judged)
		return nil
	}); err != nil {
		return "", err
	}
	var runs []*taught
	for _, s := range shapers {
		for _, seed := range seeds {
			runs = append(runs, &taught{shaper: s, seed: seed})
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
			room <- struct{}{}
			defer func() { <-room }()
			err := safely(r.shaper.Name, func() error { return r.learn(ctx, c, gym, judged, plan, int(part*float64(len(c.Train))), shelf, watch) })
			if err != nil {
				once.Do(func() { failed = err; stop() })
			}
		})
	}
	all.Wait()
	if failed != nil {
		return "", failed
	}
	return sayMemory(judged, runs, len(shapers)), nil
}

// Memories is how many memories RunMemory pours with shapers, each drawing a
// line of its own.
func Memories(shapers []Shaper) int { return len(shapers) * len(seeds) }

// learn pours the texts in, in the order of r's chance, until it holds until
// of them, and asks a gap after every plan.PourEvery, then judges the memory.
// It goes on from where shelf kept it, and keeps it there on the way, once it
// holds until and when it is stopped.
func (r *taught) learn(ctx context.Context, c *Corpus, gym *Gym, judged [exercises][]Gap, plan MemoryPlan, until int, shelf Shelf, watch func(Point)) error {
	from, err := shelf.takeMemory(r, plan)
	if err != nil || from == 0 {
		// What cannot be read is poured anew.
		from = 0
		r.memory = NewMemory(len(c.Word), r.shaper.New(r.seed))
		r.chance = rand.NewPCG(r.seed, 31)
	}
	order := rand.New(rand.NewPCG(r.seed, 29)).Perm(len(c.Train))
	chance := rand.New(r.chance)
	scores := make([]float32, plan.Guessed)
	var last []bool
	until = min(until, len(order))
	for i := from; i < until; i++ {
		if i%256 == 0 && ctx.Err() != nil {
			if err := shelf.putMemory(r, plan, i); err != nil {
				return err
			}
			return ctx.Err()
		}
		if i > from && i%keepTexts == 0 {
			if err := shelf.putMemory(r, plan, i); err != nil {
				return err
			}
		}
		r.memory.Pour(c.Train[order[i]])
		if i%plan.PourEvery == 0 && len(gym.spots) > 0 {
			gap := gym.Gap(chance, chance.IntN(exercises))
			clear(scores)
			r.memory.Expect(gym, gap, scores)
			last = append(last, above(scores, int(gap.Truth)) < found)
			if len(last) > asked {
				last = last[1:]
			}
			r.memory.Correct(gym, gap, best(scores))
		}
		if watch != nil && (i+1)%watchEvery == 0 && len(last) > 0 {
			watch(Point{Line: r.name(), Texts: i + 1, Of: len(order), Found: float64(count(last)) / float64(len(last))})
		}
	}
	if from < until {
		if err := shelf.putMemory(r, plan, until); err != nil {
			return err
		}
	}
	for size, gaps := range judged {
		r.right[size] = make([]bool, len(gaps))
		for i, gap := range gaps {
			clear(scores)
			r.memory.Expect(gym, gap, scores)
			r.right[size][i] = above(scores, int(gap.Truth)) < found
		}
	}
	return nil
}

// name is what the memory is called on a line of the report.
func (r *taught) name() string {
	for s, seed := range seeds {
		if seed == r.seed {
			return fmt.Sprintf("%s, order %d", r.shaper.Name, s+1)
		}
	}
	return r.shaper.Name
}

// found is how many words a memory may guess before the truth and still have
// found it.
const found = 10

// best is the word guessed with the highest score, the first of a tie.
func best(scores []float32) int {
	b := 0
	for i, v := range scores {
		if v > scores[b] {
			b = i
		}
	}
	return b
}

// above is how many words guessed stand over the truth, ties counted half.
func above(scores []float32, truth int) int {
	over, tie := 0, 0
	for i, v := range scores {
		switch {
		case v > scores[truth]:
			over++
		case v == scores[truth] && i != truth:
			tie++
		}
	}
	return over + tie/2
}

// sayMemory is what came of the runs, a line each: first whether each learner
// found more than the memory with no learner, then the numbers of each memory.
func sayMemory(judged [exercises][]Gap, runs []*taught, shapers int) string {
	var verdicts, numbers []string
	for i := 0; i < shapers; i++ {
		a, b := runs[2*i], runs[2*i+1]
		if i > 0 {
			verdicts = append(verdicts, a.shaper.Name+" "+against(rights{a.right, b.right}, rights{runs[0].right, runs[1].right}, runs[0].shaper.Name))
		}
		for _, r := range []*taught{a, b} {
			var parts []string
			for size, right := range r.right {
				parts = append(parts, ExerciseName[size]+" "+share(count(right), len(right)))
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
			parts = append(parts, "other than the ten commonest words "+share(n, all))
			numbers = append(numbers, r.name()+": "+strings.Join(parts, ", ")+". Ways of the light: "+ways(r.memory.Behavior))
		}
	}
	return strings.Join(append(verdicts, numbers...), ".\n") + "."
}

// stepName is what each step of the behavior space is called.
var stepName = map[graph.Node]string{graph.Start: "start", graph.Follow: "follow", graph.Into: "into a bubble", graph.Ask: "ask causation", graph.Stop: "stop"}

// ways says how often behavior takes each step after each other.
func ways(b *graph.Graph) string {
	var parts []string
	for _, from := range []graph.Node{graph.Start, graph.Follow, graph.Into, graph.Ask} {
		for _, c := range b.Out(from) {
			parts = append(parts, fmt.Sprintf("%s then %s %.0f %%", stepName[from], stepName[c.To], 100*b.Tie(from, c.To)))
		}
	}
	return strings.Join(parts, ", ")
}
