package main

import (
	"context"
	"sync"
)

// runState is what a run tells the window: whether it runs, and itself
// asked to stop.
type runState[S any] interface {
	running() bool
	stopping() S
}

// runner is what a run the user starts with a button and stops with the
// same button has, Collect and Find sources alike: its state under one
// lock, the cancel of the run going, who hears the state, and a count of
// the runs going, so a test hears when one is done. Each run keeps its
// own state and its own work, see collecting.go and finding.go.
type runner[S runState[S]] struct {
	mu     sync.Mutex
	state  S
	cancel context.CancelFunc
	// told is told the state each time it changes.
	told func(S)
	runs sync.WaitGroup
}

// launch starts work as the run with st as its state, and says st at
// once, so the button shows it in the frame it was pressed in. It is
// called with mu held, and lets it go.
func (r *runner[S]) launch(st S, work func(ctx context.Context, cancel context.CancelFunc)) S {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.state = st
	r.runs.Add(1)
	r.mu.Unlock()
	r.tell(st)
	go work(ctx, cancel)
	return st
}

// stop asks the run going to stop, and says Stopping at once. What it
// did is kept.
func (r *runner[S]) stop() S {
	r.mu.Lock()
	if r.state.running() && r.cancel != nil {
		r.state = r.state.stopping()
		r.cancel()
	}
	st := r.state
	r.mu.Unlock()
	r.tell(st)
	return st
}

func (r *runner[S]) now() S {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

func (r *runner[S]) tell(st S) {
	if r.told != nil {
		r.told(st)
	}
}
