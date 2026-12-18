package stories

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"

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
// the texts grouping asks, see asksOf, each once, and Keep puts the
// points with those of the brief, where grouping finds them. A nil
// Ahead asks nothing.
type Ahead struct {
	ctx      context.Context
	st       *store.Store
	embedder string
	embed    Embed
	hold     Hold

	mu       sync.Mutex
	todo     []string
	asked    map[[32]byte]bool
	examples bool
	closed   bool
	made     map[[32]byte][]float32
	failed   error

	wake chan struct{}
	done chan struct{}
}

// Ahead starts asking ahead for one Collect, nil when there is no
// embedding model to ask. It asks through Hold when there is one, so
// the model is started once, at the first item, and stopped once every
// text asked is answered and Keep was called, and through Embed when
// not. It ends with ctx too.
func (e *Editor) Ahead(ctx context.Context) *Ahead {
	if e == nil || e.Embed == nil && e.Hold == nil {
		return nil
	}
	a := &Ahead{ctx: ctx, st: e.Store, embedder: e.Embedder, embed: e.Embed, hold: e.Hold,
		asked: map[[32]byte]bool{}, made: map[[32]byte][]float32{},
		wake: make(chan struct{}, 1), done: make(chan struct{})}
	go a.run()
	return a
}

// Add asks about items, new in the brief. It only queues them, so the
// source that brought them is not held up.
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
			// What an item is about is held against these, see aside.go.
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

// run asks what is queued until Keep closes the queue and it is empty,
// or ctx ends, or the model fails: then the texts not answered are left
// to grouping, which asks them again.
func (a *Ahead) run() {
	stop := func() {}
	defer close(a.done)
	defer func() { stop() }()
	defer func() {
		// A fault here costs only the head start: grouping asks again.
		if v := recover(); v != nil {
			a.mu.Lock()
			a.failed = fmt.Errorf("asking ahead stopped on a fault: %v", v)
			a.mu.Unlock()
		}
	}()
	embed := a.embed
	ready := a.hold == nil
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
		if !ready {
			e, s, err := a.hold(a.ctx)
			if err != nil {
				a.fail(err)
				return
			}
			embed, stop, ready = e, s, true
		}
		points, err := embed(a.ctx, texts)
		if err == nil && len(points) != len(texts) {
			err = fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
		}
		if err != nil {
			a.fail(err)
			return
		}
		a.mu.Lock()
		for i, t := range texts {
			a.made[sha256.Sum256([]byte(t))] = points[i]
		}
		a.mu.Unlock()
	}
}

func (a *Ahead) fail(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ctx.Err() == nil {
		a.failed = err
	}
}

// Made is what asking ahead did, for the app's log: how many texts it
// was given, how many points it kept, and why it stopped early, empty
// when it did not.
type Made struct {
	Asked  int
	Kept   int
	Failed string
}

// Keep takes no more items, waits until every text queued is answered,
// and keeps the points with those of the brief id, store.Points, where
// grouping finds them, so it asks the model only about what came after.
// A brief that went out meanwhile keeps none.
func (a *Ahead) Keep(id string) Made {
	if a == nil {
		return Made{}
	}
	a.mu.Lock()
	a.closed = true
	a.mu.Unlock()
	a.poke()
	<-a.done
	out := Made{Asked: len(a.asked), Kept: len(a.made)}
	if a.failed != nil {
		out.Failed = a.failed.Error()
	}
	if len(a.made) == 0 || a.st == nil {
		return out
	}
	kept, err := a.st.Points(id)
	if err != nil || kept.Model != a.embedder || kept.Of == nil {
		// Points that cannot be read, or of another embedder, are no
		// points, as grouping reads them.
		kept = store.Points{Model: a.embedder, Of: map[[32]byte][]float32{}}
	}
	for sum, p := range a.made {
		kept.Of[sum] = p
	}
	if err := a.st.WritePoints(id, kept); err != nil && !errors.Is(err, store.ErrOut) && !errors.Is(err, store.ErrEarlier) {
		out.Kept = 0
		out.Failed = "the points could not be kept: " + err.Error()
	}
	return out
}
