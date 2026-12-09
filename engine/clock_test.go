package engine

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// A ticking clock ticks each time its time has passed, leaves out a tick
// that comes while the one before it is unread, the way a time.Ticker
// does, and ticks no more once it is stopped.
func TestTickingTicksEachTimeItsTimeHasPassed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ticks, stop := ticking(SystemClock{}, 500*time.Millisecond)
		time.Sleep(499 * time.Millisecond) //nolint:forbidigo // synctest bubble
		synctest.Wait()
		if len(ticks) != 0 {
			t.Fatal("it ticked before its time")
		}
		time.Sleep(time.Millisecond) //nolint:forbidigo // synctest bubble
		synctest.Wait()
		if len(ticks) != 1 {
			t.Fatal("it did not tick once its time had passed")
		}
		<-ticks
		// Three ticks' time with nobody reading is one tick, not three.
		time.Sleep(1500 * time.Millisecond) //nolint:forbidigo // synctest bubble
		synctest.Wait()
		<-ticks
		if len(ticks) != 0 {
			t.Fatal("it kept the ticks nobody read")
		}
		stop()
		time.Sleep(time.Hour) //nolint:forbidigo // synctest bubble
		synctest.Wait()
		if len(ticks) != 0 {
			t.Error("it ticked after it was stopped")
		}
	})
}

// handClock is a clock a test moves by hand. It stands still, and tick
// makes the calls set on it, the way the walks' clock does while a walk
// holds it.
type handClock struct {
	mu    sync.Mutex
	at    time.Time
	calls []func()
	asked []time.Duration
}

func (h *handClock) Now() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.at
}

func (h *handClock) AfterFunc(d time.Duration, f func()) func() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = append(h.asked, d)
	i := len(h.calls)
	h.calls = append(h.calls, f)
	return func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		was := h.calls[i] != nil
		h.calls[i] = nil
		return was
	}
}

// tick runs the clock on by d and makes every call set so far.
func (h *handClock) tick(d time.Duration) {
	h.mu.Lock()
	h.at = h.at.Add(d)
	calls := h.calls
	h.calls = make([]func(), len(calls))
	h.mu.Unlock()
	for _, f := range calls {
		if f != nil {
			f()
		}
	}
}
