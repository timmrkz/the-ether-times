package memory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"iter"
	"slices"

	"ethertimes/engine/trace"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Grower answers the next cases before the user sees them.
type Grower struct {
	Memory *Memory
	Model  stories.Model
	// Embed gives the points of texts.
	Embed stories.Embed
	// Turn waits for the turn of the next case and gives it back, so the user's
	// own research is held up by one case at most. Nil never waits.
	Turn func(ctx context.Context) (func(), error)
}

const (
	// ahead is how many cases of a task stand ready. Few, since a case is
	// answered with what the user had said by then, and enough to go on with
	// while a research runs, when none is made.
	ahead = 5
	// rounds is how many earlier stories a story is held against, the closest
	// first, once every story was held against one.
	rounds = 3
	// farthest is how close two stories have to be to be asked of, seen from
	// the middle of them all, which takes middle of them: that of a few is
	// about what those few are about.
	farthest, middle = 0.2, 16
	// fewest is how many stories there have to be for a stranger among them.
	fewest = 8
	// failsMost is how many cases gone wrong end a growth.
	failsMost = 3
)

// Grow has ahead cases of every task ready, one of each at a time, and keeps
// each as it is answered. heard hears each. A case the language model has no
// fitting answer for is left out until the next growth.
func (g *Grower) Grow(ctx context.Context, heard func()) error {
	// With enough ready it waits for no research and embeds nothing.
	if h, err := g.Memory.read(); err != nil {
		return err
	} else if t, err := g.Memory.told(); err != nil {
		return err
	} else if !slices.ContainsFunc(Tasks(), func(task Task) bool { return t.ready(h, task) < ahead }) {
		return nil
	}
	var p *pool
	if err := g.turn(ctx, func() (err error) {
		p, err = g.pool(ctx)
		return err
	}); err != nil {
		return err
	}
	left, fails := map[string]bool{}, 0
	for {
		h, err := g.Memory.read()
		if err != nil {
			return err
		}
		// What the user said meanwhile teaches the next one.
		if p.told, err = g.Memory.told(); err != nil {
			return err
		}
		made := 0
		for _, task := range Tasks() {
			c, ok := p.next(h, task, left)
			if !ok {
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			err := g.turn(ctx, func() error { return g.answer(ctx, p, h, &c) })
			if errors.Is(err, errNoAnswer) {
				left[c.Key()] = true
				if fails++; fails == failsMost {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			if err := g.Memory.change(func(h *held) error {
				h.Cases = append(h.Cases, c)
				return nil
			}); err != nil {
				return err
			}
			made++
			heard()
		}
		if made == 0 {
			return nil
		}
	}
}

// turn does work in a turn of its own.
func (g *Grower) turn(ctx context.Context, work func() error) error {
	if g.Turn != nil {
		give, err := g.Turn(ctx)
		if err != nil {
			return err
		}
		defer give()
	}
	return work()
}

// pool is what cases are made of: the stories told, the closest of each, and
// the questions they raised.
type pool struct {
	told
	// ids are the stories the points are of, by their place.
	ids   []store.Told
	place map[string]int
	close func(i, j int) float64
	// near is the other stories of each, the closest first.
	near [][]int
	asks []raised
}

// raised is a question, the place of the story it is of, how many that story
// raised before it, and the stories of its day or later, the one closest to
// what would answer it first.
type raised struct {
	asked
	of, turn int
	by       []int
}

func textOf(s store.Told) string { return s.Headline + "\n" + s.Blurb }

func (g *Grower) pool(ctx context.Context) (_ *pool, err error) {
	ctx, step := trace.Start(ctx, "find what to ask")
	defer step.EndWith(&err)
	t, err := g.Memory.told()
	if err != nil {
		return nil, err
	}
	p := &pool{told: t, ids: slices.Clone(t.stories), place: map[string]int{}}
	slices.SortStableFunc(p.ids, newest)
	n := len(p.ids)
	if n == 0 {
		return p, nil
	}
	var briefs, texts []string
	for i, s := range p.ids {
		p.place[s.Story] = i
		texts = append(texts, stories.SameEvent(textOf(s)))
		if !slices.Contains(briefs, s.Brief) {
			briefs = append(briefs, s.Brief)
		}
	}
	for _, s := range p.ids {
		texts = append(texts, textOf(s))
	}
	questions, err := g.Memory.questions(briefs)
	if err != nil {
		return nil, err
	}
	for i, s := range p.ids {
		for turn, q := range questions[s.Story] {
			p.asks = append(p.asks, raised{asked: q, of: i, turn: turn})
			texts = append(texts, stories.PagesThatAnswer(q.text))
		}
	}
	points, err := g.Embed(ctx, texts)
	if err != nil {
		return nil, err
	}
	if len(points) != len(texts) {
		return nil, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	p.close = seen(points[:n])
	for i := range p.ids {
		p.near = append(p.near, sorted(n, func(j int) bool { return j != i }, func(j int) float64 { return p.close(i, j) }))
	}
	for i := range p.asks {
		q := &p.asks[i]
		q.by = sorted(n, func(j int) bool { return p.ids[j].Brief >= p.ids[q.of].Brief }, func(j int) float64 { return dot(points[2*n+i], points[n+j]) })
	}
	// Those the user asked before the app's, and one of every story before a
	// second of any.
	slices.SortStableFunc(p.asks, func(a, b raised) int {
		if a.yours != b.yours {
			if a.yours {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.turn, b.turn)
	})
	return p, nil
}

// sorted is the places below n that take, the closest first.
func sorted(n int, take func(int) bool, close func(int) float64) []int {
	var out []int
	for i := range n {
		if take(i) {
			out = append(out, i)
		}
	}
	slices.SortStableFunc(out, func(a, b int) int { return cmp.Compare(close(b), close(a)) })
	return out
}

// seen is how close two of points lie, from the middle of them where they are
// enough for one.
func seen(points [][]float32) func(i, j int) float64 {
	if len(points) > middle {
		return stories.FromTheMiddle(points)
	}
	return func(i, j int) float64 { return dot(points[i], points[j]) }
}

func dot(a, b []float32) float64 {
	sum := 0.0
	for i := range a {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum
}

func (p *pool) at(i int) Story { return Story{Brief: p.ids[i].Brief, Story: p.ids[i].Story} }

// ready is how many cases of task stand ready.
func (t told) ready(h held, task Task) int {
	n := 0
	for _, c := range h.Cases {
		if c.Task == task && t.waits(c) {
			n++
		}
	}
	return n
}

// next is the next case of task that is not in h, none where enough stand
// ready or there is none.
func (p *pool) next(h held, task Task, left map[string]bool) (Case, bool) {
	if p.ready(h, task) >= ahead {
		return Case{}, false
	}
	had := map[string]bool{}
	for _, c := range h.Cases {
		had[c.Key()] = true
	}
	of := map[Task]iter.Seq[Case]{Storyline: p.storylines, Answer: p.answers, Stranger: p.strangers}[task]
	for c := range of {
		if key := c.Key(); !had[key] && !left[key] && p.saidOf(c) == 0 {
			return c, true
		}
	}
	return Case{}, false
}

// storylines holds every story against the earlier one closest to it, the
// newest story first, then against the next.
func (p *pool) storylines(yield func(Case) bool) {
	for round := range rounds {
		for i := range p.ids {
			earlier := slices.DeleteFunc(slices.Clone(p.near[i]), func(j int) bool { return p.ids[j].Brief >= p.ids[i].Brief })
			if round >= len(earlier) || p.close(i, earlier[round]) < farthest {
				continue
			}
			if !yield(Case{Task: Storyline, Stories: []Story{p.at(earlier[round]), p.at(i)}}) {
				return
			}
		}
	}
}

// answers holds each question against the story of its day or later that lies
// closest to an answer.
func (p *pool) answers(yield func(Case) bool) {
	for _, q := range p.asks {
		if !yield(Case{Task: Answer, Stories: []Story{p.at(q.by[0])}, Question: q.text, Of: p.ids[q.of].Story}) {
			return
		}
	}
}

// strangers takes two stories that belong with each story, those the user put
// together with it before those closest to it, and one that lies in the middle
// between close and far, so it is neither one of them nor plain to see.
func (p *pool) strangers(yield func(Case) bool) {
	if len(p.ids) < fewest {
		return
	}
	for i := range p.ids {
		with := func(j int) int { return p.said[[2]string{p.ids[i].Story, p.ids[j].Story}] }
		near := slices.DeleteFunc(slices.Clone(p.near[i]), func(j int) bool { return with(j) == No })
		slices.SortStableFunc(near, func(a, b int) int { return cmp.Compare(with(b), with(a)) })
		if len(near) < fewest-1 || with(near[1]) != Yes && p.close(i, near[1]) < farthest {
			continue
		}
		four := []Story{p.at(i), p.at(near[0]), p.at(near[1]), p.at(near[len(near)/2])}
		slices.SortFunc(four, func(a, b Story) int { return cmp.Compare(mixed(a.Story), mixed(b.Story)) })
		if !yield(Case{Task: Stranger, Stories: four, Of: p.ids[i].Story}) {
			return
		}
	}
}

// mixed is a number of id that says nothing of it, so four stories stand in an
// order that gives none away and is the same each time.
func mixed(id string) uint64 {
	f := fnv.New64a()
	f.Write([]byte(id)) //nolint:errcheck // a hash takes every write.
	return f.Sum64()
}
