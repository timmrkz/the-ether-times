package sources

import (
	"errors"
	"sync"
	"time"
)

// Room is a collection's time for work that can wait: an exchange's
// history, the links the collection before left over. It is the one way
// work is spread over the collections, see
// docs/decisions/2026-12-22-one-room-for-work-that-can-wait.md. The
// collection works out how long it lasts from what the other sources
// usually take, and hands one to every reader, Request.Room. A reader
// first does what keeps its source up to date, then its work that can
// wait inside Fill, the most useful piece first, asking Take before each,
// and keeps what is left where it carries on from, its cursor or its
// map.
//
// A nil Room has no time and lets nothing begin.
type Room struct {
	now  func() time.Time
	end  time.Time
	mu   sync.Mutex
	took bool
	// filled is how long Fill's work took.
	filled time.Duration
}

// ErrRoomOver is a piece of work not begun since the room is over. The
// next collection carries on with it, so it fails nothing.
var ErrRoomOver = errors.New("the collection's room is over")

// NewRoom is room for lasts from now on, by the clock now.
func NewRoom(lasts time.Duration, now func() time.Time) *Room {
	return &Room{now: now, end: now().Add(lasts)}
}

// Left is how much of the room is left.
func (r *Room) Left() time.Duration {
	if r == nil {
		return 0
	}
	return max(0, r.end.Sub(r.now()))
}

// Take says whether one more piece of work may begin: while the room
// lasts, and the first one always, so work gets on in a collection with
// no room too.
func (r *Room) Take() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.took && !r.now().Before(r.end) {
		return false
	}
	r.took = true
	return true
}

// Fill does work, which can wait, and counts how long it took, so the
// collection knows it from what the source had to do, see Filled. It is
// called by one goroutine at a time.
func (r *Room) Fill(work func()) {
	if r == nil {
		return
	}
	start := r.now()
	defer func() {
		r.mu.Lock()
		r.filled += r.now().Sub(start)
		r.mu.Unlock()
	}()
	work()
}

// Filled is how long the work that could wait took. Room is given by
// what the other sources have to do, so two sources on hosts of their
// own that fill never give each other room for it: four exchanges each
// filled for as long as the others had, and every Collect took the 20 s
// one first read had set, 20 and 21 December 2026.
func (r *Room) Filled() time.Duration {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.filled
}
