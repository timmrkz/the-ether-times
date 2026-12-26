package sources

import (
	"fmt"
	"runtime/debug"
	"sync"
)

// Fault is a panic somebody recovered: what was raised, and the stack of
// the goroutine that raised it, for the app's log, which would otherwise
// not hold where it was.
type Fault struct {
	What  any
	Stack string
}

func (f Fault) String() string { return fmt.Sprint(f.What) }

// Caught is what a recover gave as a Fault, with the stack here, or as the
// Fault it is already where Group raised it again. Call it in the deferred
// function itself, while the stack still names the fault's place.
func Caught(raised any) Fault {
	if f, ok := raised.(Fault); ok {
		return f
	}
	return Fault{What: raised, Stack: string(debug.Stack())}
}

// Group does work side by side the way sync.WaitGroup does, but a fault in
// one piece is raised again by Wait, as a Fault, on the goroutine of the
// caller. A recover holds only for its own goroutine, so the collection's,
// which fails one source, saw nothing of a fault on a goroutine the reader
// started, and that fault closed the whole app, issue 564. Its zero value
// is ready. Whatever reads something from outside beside other work runs in
// one, or recovers by itself where one piece may fail alone, held by
// TestNoGoroutineTakesTheAppDown.
type Group struct {
	wait sync.WaitGroup
	once sync.Once
	// fault is the first fault of a piece, nil for none.
	fault *Fault
}

// Go does work on a goroutine of its own.
func (g *Group) Go(work func()) {
	g.wait.Go(func() {
		defer func() {
			if raised := recover(); raised != nil {
				fault := Caught(raised)
				g.once.Do(func() { g.fault = &fault })
			}
		}()
		work()
	})
}

// Wait waits until all work is done, and raises the first fault in it again.
func (g *Group) Wait() {
	g.wait.Wait()
	if g.fault != nil {
		panic(*g.fault)
	}
}
