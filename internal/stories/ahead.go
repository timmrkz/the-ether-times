package stories

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sync"

	"ethertimes/engine/reader"
	"ethertimes/internal/store"
)

// Asking the embedding model ahead, while a Collect still reads its
// sources, issue 191 and
// docs/decisions/2026-12-18-embedding-while-the-sources-are-read.md.
// Grouping needs the point of every item, and asked them all only once
// the slowest source was read: 14 to 22 s on the Mac for a Collect that
// found 265 to 339 items, in Tim's logs of 16 and 17 December 2026,
// while the reading itself waits on the network and leaves the model
// idle. So the items of each source are asked about as it is read, and
// grouping finds their points kept.

// Hold starts the embedding model once and gives the Embed that asks
// it, and the stop that ends it, so the texts of many sources are asked
// of one start, see engine.Embedding.
type Hold func(ctx context.Context) (Embed, func(), error)

// Ahead asks the embedding model about the items of one Collect as each
// source brings them, on a goroutine of its own, one request after
// another: whatever came in while one was asked is the next. It asks
// the texts grouping asks, see asksOf, each once. Keep then has
// grouping's own meaningsOf keep the points with the brief, asking on
// the same start of the model whatever is still missing, so grouping
// asks nothing. A nil Ahead asks nothing.
type Ahead struct {
	ctx      context.Context
	cancel   context.CancelFunc
	st       *store.Store
	embedder string

	mu       sync.Mutex
	todo     []string
	asked    map[[32]byte]bool
	examples bool
	closed   bool
	made     map[[32]byte][]float32
	failed   error

	// embed asks the model and stop ends it, see Editor.Asking. Only run
	// asks, and Keep once run is done.
	embed Embed
	stop  func()

	wake chan struct{}
	done chan struct{}
}

// Asking gives the embedding model to ask as often as wanted until stop,
// nil without one: about a Collect's items, or the links of a research. It
// is started through Hold at the first text, so who asks nothing starts
// nothing, and through Embed, a start each time, where there is no Hold.
func (e *Editor) Asking() (ask Embed, stop func()) {
	if e == nil {
		return nil, func() {}
	}
	if e.Hold == nil {
		return e.Embed, func() {}
	}
	start, stop := once(e.Hold)
	return func(ctx context.Context, texts []string) ([][]float32, error) {
		embed, err := start(ctx)
		if err != nil {
			return nil, err
		}
		return embed(ctx, texts)
	}, stop
}

// Reading gives the reading model to ask as often as wanted until stop, nil without one.
// It is started at the first question, as Asking does it.
func (e *Editor) Reading() (read Read, stop func()) {
	if e == nil || e.HoldReader == nil {
		return nil, func() {}
	}
	start, stop := once(e.HoldReader)
	return func(ctx context.Context, question string, sentences []string) ([]reader.Mark, error) {
		read, err := start(ctx)
		if err != nil {
			return nil, err
		}
		return read(ctx, question, sentences)
	}, stop
}

// once holds a small model from the first time start is asked for it until stop.
func once[Model any](hold func(context.Context) (Model, func(), error)) (start func(context.Context) (Model, error), stop func()) {
	var mu sync.Mutex
	var model Model
	var end func()
	return func(ctx context.Context) (Model, error) {
			mu.Lock()
			defer mu.Unlock()
			if end == nil {
				started, stop, err := hold(ctx)
				if err != nil {
					return model, err
				}
				model, end = started, stop
			}
			return model, nil
		}, sync.OnceFunc(func() {
			mu.Lock()
			defer mu.Unlock()
			if end != nil {
				end()
			}
		})
}

// Ahead starts asking ahead for one Collect, nil when there is no
// embedding model to ask. It asks through Hold when there is one, so
// the model is started once, at the first text, and stopped by Keep or
// Drop, and through Embed when not. It ends with ctx too.
func (e *Editor) Ahead(ctx context.Context) *Ahead {
	embed, stop := e.Asking()
	if embed == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	a := &Ahead{ctx: ctx, cancel: cancel, st: e.Store, embedder: e.Embedder, embed: embed, stop: stop,
		asked: map[[32]byte]bool{}, made: map[[32]byte][]float32{},
		wake: make(chan struct{}, 1), done: make(chan struct{})}
	// No recover: run recovers by itself.
	go a.run()
	return a
}

// Add asks about items, new in the brief. It only queues them, so the
// source that brought them is not held up. Items added after Keep or
// Drop are left to grouping.
func (a *Ahead) Add(items []store.Item) {
	if a == nil || len(items) == 0 {
		return
	}
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	for _, it := range items {
		event, topic := asksOf(it)
		a.ask(event)
		a.ask(topic)
		if topic != "" && !a.examples {
			// What an item is about is held against these, see aside.go:
			// asked now rather than after the reading, though Keep would
			// ask them too.
			a.examples = true
			for _, t := range topicExamples.texts() {
				a.ask(t)
			}
		}
	}
	a.mu.Unlock()
	a.poke()
}

// ask queues text, once. Called with mu held.
func (a *Ahead) ask(text string) {
	if text == "" {
		return
	}
	sum := sha256.Sum256([]byte(text))
	if a.asked[sum] {
		return
	}
	a.asked[sum] = true
	a.todo = append(a.todo, text)
}

func (a *Ahead) poke() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// run asks what is queued until the queue is closed and empty, or ctx
// ends, or the model fails: then the texts not answered are left to
// grouping, which asks them again.
func (a *Ahead) run() {
	defer close(a.done)
	defer func() {
		// A fault here costs only the head start: grouping asks again.
		if v := recover(); v != nil {
			a.mu.Lock()
			a.failed = fmt.Errorf("asking ahead stopped on a fault: %v", v)
			a.mu.Unlock()
		}
	}()
	for {
		a.mu.Lock()
		texts, closed := a.todo, a.closed
		a.todo = nil
		a.mu.Unlock()
		if a.ctx.Err() != nil {
			return
		}
		if len(texts) == 0 {
			if closed {
				return
			}
			select {
			case <-a.wake:
			case <-a.ctx.Done():
			}
			continue
		}
		if err := a.answer(texts); err != nil {
			a.mu.Lock()
			if a.ctx.Err() == nil {
				a.failed = err
			}
			a.mu.Unlock()
			return
		}
	}
}

// answer asks the model about texts and keeps their points in made.
func (a *Ahead) answer(texts []string) error {
	points, err := a.embed(a.ctx, texts)
	if err == nil && len(points) != len(texts) {
		err = fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, t := range texts {
		a.made[sha256.Sum256([]byte(t))] = points[i]
	}
	return nil
}

// Made is what asking ahead did, for the app's log: how many texts it
// asked while the sources were read, Asked, how many grouping still
// needed once they were, After, which Keep asked on the same start of
// the model, and why it stopped early, empty when it did not.
type Made struct {
	Asked  int
	After  int
	Failed string
}

// Keep takes no more items, waits until every text queued is answered,
// and has meaningsOf, as grouping asks it, keep the points of the brief
// id: those made ahead, and, asked on the same start of the model,
// those still missing, like the items a new brief carried in with its
// queued stories. Grouping then finds every point kept. The model is
// stopped once that is done. When asking ahead failed, or nothing was
// new, nothing more is asked here, and grouping asks what it needs, as
// it did before.
func (a *Ahead) Keep(id string) Made {
	if a == nil {
		return Made{}
	}
	a.close()
	defer a.end()
	out := Made{Asked: len(a.made)}
	switch {
	case a.failed != nil:
		out.Failed = a.failed.Error()
		return out
	case len(a.made) == 0 || a.ctx.Err() != nil || a.st == nil:
		return out
	}
	b, err := a.st.Brief(id)
	if err != nil {
		out.Failed = "the brief could not be read: " + err.Error()
		return out
	}
	embed := func(_ context.Context, texts []string) ([][]float32, error) {
		var missing []string
		for _, t := range texts {
			if _, ok := a.made[sha256.Sum256([]byte(t))]; !ok {
				missing = append(missing, t)
			}
		}
		out.After += len(missing)
		if len(missing) > 0 {
			if err := a.answer(missing); err != nil {
				return nil, err
			}
		}
		points := make([][]float32, len(texts))
		for i, t := range texts {
			points[i] = a.made[sha256.Sum256([]byte(t))]
		}
		return points, nil
	}
	before, err := earlierNews(a.st, &b)
	if err != nil {
		out.Failed = "the briefs before could not be read: " + err.Error()
		return out
	}
	if _, err := meaningsOf(a.ctx, a.st, &b, before, embed, a.embedder); err != nil && a.ctx.Err() == nil {
		out.Failed = err.Error()
	}
	return out
}

// Drop takes no more items, stops asking at once, and keeps nothing: the
// collection stopped or failed, and the work after it does not run.
func (a *Ahead) Drop() {
	if a == nil {
		return
	}
	a.cancel()
	a.close()
	a.end()
}

// close ends the queue and waits for run to be done with it.
func (a *Ahead) close() {
	a.mu.Lock()
	a.closed = true
	a.mu.Unlock()
	a.poke()
	<-a.done
}

// end stops the model and the context of the asking.
func (a *Ahead) end() {
	a.stop()
	a.cancel()
}
