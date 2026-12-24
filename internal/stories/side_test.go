package stories

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

// Work side by side is done in its order whatever comes back first, never
// more pieces at once than it may, and a piece added at the end is done
// too.
func TestSideBySideKeepsTheOrder(t *testing.T) {
	t.Parallel()
	for n := range 4 {
		pieces := []string{"a", "b", "c", "d", "e"}
		// The first pieces, as many as may run at once, each end only once
		// all of them run and the one after it has ended, so their answers
		// come back turned round.
		first := max(n, 1)
		var together sync.WaitGroup
		together.Add(first)
		ended := make([]chan struct{}, first)
		for i := range ended {
			ended[i] = make(chan struct{})
		}
		var running, most atomic.Int32
		var got []string
		err := SideBySide(context.Background(), n, func(i int) (func(context.Context) string, bool) {
			if i >= len(pieces) {
				return nil, false
			}
			piece := pieces[i]
			return func(context.Context) string {
				now := running.Add(1)
				for was := most.Load(); now > was && !most.CompareAndSwap(was, now); was = most.Load() {
				}
				defer running.Add(-1)
				if i < first {
					together.Done()
					together.Wait()
					if i+1 < first {
						<-ended[i+1]
					}
					defer close(ended[i])
				}
				return piece
			}, true
		}, func(i int, s string) error {
			got = append(got, fmt.Sprint(i, s))
			if i == 4 {
				pieces = append(pieces, "f")
			}
			return nil
		})
		if want := []string{"0a", "1b", "2c", "3d", "4e", "5f"}; err != nil || !slices.Equal(got, want) {
			t.Errorf("%d at once did %q, %v, want %q", n, got, err, want)
		}
		if int(most.Load()) != first {
			t.Errorf("%d at once ran %d side by side", n, most.Load())
		}
	}
}

// What goes wrong ends the run where one goroutine would have ended it:
// nothing after it is done or begun, and what ran beside it is stopped and
// gone before the run is over.
func TestSideBySideEndsAtTheFirstThingThatGoesWrong(t *testing.T) {
	t.Parallel()
	wrong := errors.New("wrong")
	for name, c := range map[string]struct {
		work  func(context.Context) error
		done  func(context.CancelFunc) error
		fault any
		want  error
	}{
		"what is done with an answer fails": {done: func(context.CancelFunc) error { return wrong }, want: wrong},
		"the run is stopped":                {done: func(end context.CancelFunc) error { end(); return nil }, want: context.Canceled},
		"a piece has a fault":               {work: func(context.Context) error { panic("a fault") }, fault: "a fault"},
	} {
		ctx, end := context.WithCancel(context.Background())
		defer end()
		var beside atomic.Bool
		begun, did := 0, 0
		var fault any
		var err error
		func() {
			defer func() { fault = recover() }()
			err = SideBySide(ctx, 2, func(i int) (func(context.Context) error, bool) {
				begun++
				if i == 0 {
					if c.work != nil {
						return c.work, true
					}
					return func(context.Context) error { return nil }, true
				}
				return func(ctx context.Context) error {
					<-ctx.Done()
					beside.Store(true)
					return ctx.Err()
				}, true
			}, func(int, error) error { did++; return c.done(end) })
		}()
		if !errors.Is(err, c.want) || fault != c.fault {
			t.Errorf("%s: ended with %v and the fault %v, want %v and %v", name, err, fault, c.want, c.fault)
		}
		if !beside.Load() || begun != 2 || c.done != nil && did != 1 {
			t.Errorf("%s: began %d and did %d, the piece beside it ended: %v", name, begun, did, beside.Load())
		}
	}
}
