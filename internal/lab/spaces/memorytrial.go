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
	{Key: "none", Name: "No learner", New: func(uint64) graph.Rule { return never{} }},
	{Key: "counting", Name: "Counting", New: func(uint64) graph.Rule { return learn.NewCounting() }},
	{Key: "tsetlin", Name: "Tsetlin Machine", New: func(s uint64) graph.Rule { return learn.NewTsetlin(s) }},
	{Key: "network", Name: "Small network", New: func(s uint64) graph.Rule { return learn.NewNetwork(s) }},
}

// Point is how a memory is doing as it is poured full: of the same words
// covered in texts it is never poured, the share it found among its first ten
// guesses, once Texts of the Of texts are poured in. Since every point asks the
// same words, a line that climbs is a memory that learned.
type Point struct {
	Line      string
	Texts, Of int
	Found     float64
	// Judged is how many covered words the memory was judged on once poured
	// as far as the case asks, a point that adds nothing to the line and says
	// how far the judging has come.
	Judged int
}

// Work is how many steps a memory takes to pour texts in, a step a text poured
// or a word asked, and to be judged judgings times after that, so that how
// long the rest takes counts the judging too.
func Work(texts int, plan MemoryPlan, judgings int) int {
	return texts + texts/plan.PourEvery + (texts/watchEvery+1)*watched + judgings*exercises*plan.Judged
}

// judgedEvery is how many covered words are judged between two points that
// say how far the judging has come.
const judgedEvery = 100

// watchEvery is how many texts are poured between two points, and watched how
// many covered words of those it is judged on at the end a point asks.
const (
	watchEvery = 500
	watched    = 200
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

// asksSeed sets the learner of causation's rules apart from information's.
const asksSeed = 1 << 32

// actsSeed sets the learner of behavior's rules apart from the other two.
const actsSeed = 2 << 32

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
		r.memory = NewMemory(len(c.Word), r.shaper.New(r.seed), r.shaper.New(r.seed+asksSeed), r.shaper.New(r.seed+actsSeed))
		r.chance = rand.NewPCG(r.seed, 31)
	}
	order := rand.New(rand.NewPCG(r.seed, 29)).Perm(len(c.Train))
	chance := rand.New(r.chance)
	scores := make([]float32, plan.Guessed)
	until = min(until, len(order))
	point := func(texts int) error {
		if watch == nil {
			return nil
		}
		gaps := judged[0][:min(watched, len(judged[0]))]
		n := 0
		for _, gap := range gaps {
			if err := ctx.Err(); err != nil {
				return err
			}
			clear(scores)
			r.memory.Expect(gym, gap, scores)
			if above(scores, int(gap.Truth)) < found {
				n++
			}
		}
		if len(gaps) > 0 {
			watch(Point{Line: r.name(), Texts: texts, Of: len(order), Found: float64(n) / float64(len(gaps))})
		}
		return nil
	}
	if from == 0 {
		if err := point(0); err != nil {
			return err
		}
	}
	for i := from; i < until; i++ {
		// Stop is heard at every text, so it takes what one text takes.
		if ctx.Err() != nil {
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
		// A text is asked about before it is poured in, so what is asked
		// was never seen and the answer is not already connected.
		if i%plan.PourEvery == 0 {
			if gap, ok := gym.GapIn(chance, chance.IntN(exercises), order[i]); ok {
				clear(scores)
				r.memory.Expect(gym, gap, scores)
				r.memory.Correct(gym, gap, best(scores))
			}
		}
		r.memory.Pour(c.Train[order[i]])
		if (i+1)%watchEvery == 0 {
			if err := point(i + 1); err != nil {
				if err := shelf.putMemory(r, plan, i+1); err != nil {
					return err
				}
				return ctx.Err()
			}
		}
	}
	if from < until {
		if err := shelf.putMemory(r, plan, until); err != nil {
			return err
		}
	}
	n := 0
	for size, gaps := range judged {
		r.right[size] = make([]bool, len(gaps))
		for i, gap := range gaps {
			if err := ctx.Err(); err != nil {
				return err
			}
			if n++; watch != nil && n%judgedEvery == 0 {
				watch(Point{Line: r.name(), Texts: until, Of: len(order), Judged: n})
			}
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
	both := func(i int) rights { return rights{runs[2*i].right, runs[2*i+1].right} }
	var lines []string
	for size := range exercises {
		var parts []string
		for i := range shapers {
			r := both(i)
			part := runs[2*i].shaper.Name + " " + percent(count(r[0][size])+count(r[1][size]), len(r[0][size])+len(r[1][size]))
			if w := than(r, both(0), size); i > 0 && w != "" {
				part += " (" + w + ")"
			}
			parts = append(parts, part)
		}
		lines = append(lines, upper(ExerciseName[size])+": "+strings.Join(parts, ", "))
	}
	var rare, light []string
	for i := range shapers {
		n, all := 0, 0
		for _, right := range both(i) {
			for size := range exercises {
				for k, ok := range right[size] {
					if judged[size][k].Truth >= 10 {
						all++
						if ok {
							n++
						}
					}
				}
			}
		}
		rare = append(rare, runs[2*i].shaper.Name+" "+percent(n, all))
		light = append(light, runs[2*i].shaper.Name+" "+brightest(runs[2*i].memory.Behavior))
	}
	lines = append(lines, "Other than the ten commonest words: "+strings.Join(rare, ", "), "Light goes most: "+strings.Join(light, ", "))
	return strings.Join(lines, ".\n") + "."
}

// percent is n of all as a whole percent.
func percent(n, all int) string {
	if all == 0 {
		return "none"
	}
	return fmt.Sprintf("%.0f %%", 100*float64(n)/float64(all))
}

func upper(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// brightest is the way behavior takes most, from the start, step by step
// along its strongest tie, until it stops or has taken as many steps as
// light does.
func brightest(b *graph.Graph) string {
	way, at := []string{}, graph.Start
	for range graph.Deepest {
		next, most := graph.Stop, float32(-1)
		for _, c := range b.Out(at) {
			if t := b.Tie(at, c.To); t > most {
				next, most = c.To, t
			}
		}
		way = append(way, named(b, next))
		if next == graph.Stop {
			break
		}
		at = next
	}
	return strings.Join(way, " then ")
}

// stepName is what each step of the behavior space is called.
var stepName = map[graph.Node]string{graph.Start: "start", graph.Follow: "follow", graph.Into: "into a bubble", graph.Ask: "ask causation", graph.Lens: "through the lens", graph.Again: "again", graph.Stop: "stop"}

// named is what the step s of behavior b is called, the steps a gathered one
// holds in brackets.
func named(b *graph.Graph, s graph.Node) string {
	if s < graph.Steps {
		return stepName[s]
	}
	var parts []string
	for _, m := range b.Members(s) {
		parts = append(parts, named(b, m))
	}
	return "(" + strings.Join(parts, " and ") + ")"
}
