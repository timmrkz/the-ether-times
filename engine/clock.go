package engine

import (
	"time"
)

// Clock is the time kept for work that waits on its own: the time of
// day, and a call once a while has gone by, which can be stopped. The
// programs keep the system's, SystemClock. A test of the engine hands in
// one it holds, see heldClock in ask_test.go, or runs in a synctest
// bubble, whose clock is the system's to the engine and moves only as
// the bubble lets it.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, f func()) (stop func() bool)
}

// SystemClock is the system's clock.
type SystemClock struct{}

// Now is the time of day.
func (SystemClock) Now() time.Time { return time.Now() }

// AfterFunc calls f once d has passed.
func (SystemClock) AfterFunc(d time.Duration, f func()) func() bool {
	// No recover: it is the clock alone, and whoever gives f says why f needs none.
	return time.AfterFunc(d, f).Stop
}
