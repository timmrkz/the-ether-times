package sources

import "sync"

// Group does work side by side the way sync.WaitGroup does, but a fault in
// one piece is raised again by Wait, on the goroutine of the caller. A
// recover holds only for its own goroutine, so the collection's, which
// fails one source, saw nothing of a fault on a goroutine the reader
// started, and that fault closed the whole app, issue 564. Its zero value
// is ready. Whatever reads something from outside beside other work runs in
// one, or recovers by itself where one piece may fail alone, held by
// TestNoGoroutineTakesTheAppDown.
type Group struct {
	wait sync.WaitGroup
	once sync.Once
	// fault is the first fault of a piece, nil for none.
	fault any
}

// Go does work on a goroutine of its own.
func (g *Group) Go(work func()) {
	g.wait.Go(func() {
		defer func() {
			if fault := recover(); fault != nil {
				g.once.Do(func() { g.fault = fault })
			}
		}()
		work()
	})
}

// Wait waits until all work is done, and raises the first fault in it again.
func (g *Group) Wait() {
	g.wait.Wait()
	if g.fault != nil {
		panic(g.fault)
	}
}
