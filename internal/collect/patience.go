package collect

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"ethertimes/internal/store"
)

// errHung is why a source was given up on, as Sources says it. What it
// published meanwhile is not lost: the next Collect asks it from its last
// whole read, see askedFrom.
var errHung = errors.New("it had not answered when every other source was read, so the next Collect asks it again")

// patience gives up on the sources of a round that hang once nothing else
// is left to wait for. On 24 December 2026 one forum, which answers in
// 0.5 to 0.9 s, answered nothing in two Collects, and each waited the whole
// sources.Timeout of 30 s for it, 17 s after the last of the 160 others was
// read.
//
// A source hangs when it has taken twice as long as the longest whole
// read its health keeps, so one only a little slower than usual is waited
// for. It is given up only once every source of the round still not done
// hangs, so nobody else is cut short for it and no time is set by hand. A
// source given up last time is waited for this time: one that has become
// slow for good is then read whole, its health knows the longer time, and
// it is not given up again. One asked again within a Collect, busy a
// moment ago, is waited for too: the wait before it was asked again was
// longer than what giving it up would save.
//
// A source none of whose kept reads was whole has no longest one. It hangs
// once it took as long as the slowest of the round usually has to, so it
// holds up nobody, see dead. On 28 December 2026 one dead forum held each of
// three Collects up by 6 to 15 s. Given up on in every read its health keeps,
// it is waited for once, in case it only became slow.
type patience struct {
	now  func() time.Time
	wait func(context.Context, time.Duration) error

	mu sync.Mutex
	// left is how many sources of the round are not done, and reading
	// those of them being read now.
	left    int
	reading map[int64]*hanging
	// again says the round asks sources again.
	again bool
	// usual is the longest a source of the round usually has to take.
	usual time.Duration
}

// hanging is a source being read: when it hangs, and what ends its read.
// never says it is waited for however long it takes.
type hanging struct {
	at    time.Time
	never bool
	stop  context.CancelCauseFunc
}

func newPatience(c *Collector, round []store.Source, try int) *patience {
	p := &patience{again: try > 0, now: c.Store.Now, wait: c.Wait, left: len(round), reading: map[int64]*hanging{}}
	for _, s := range round {
		p.usual = max(p.usual, usualTook(s))
	}
	return p
}

// begin says src of kind is being read, and gives the context to read it
// with, which ends with errHung when it is given up, and what to call once
// it is read. ctx is the round's: it ends the waits for the sources that
// hang.
func (p *patience) begin(ctx context.Context, src store.Source, kind Kind) (context.Context, func()) {
	reading, stop := context.WithCancelCause(ctx)
	longest, known := longestWhole(src)
	hangs, waited := 2*longest, !known || gaveUpLast(src)
	if dead(src) {
		hangs, waited = p.usual, p.usual == 0 || gaveUpAlways(src)
	}
	h := &hanging{at: p.now().Add(hangs), stop: stop,
		// A paid read may have spent, and a walk holds the many places it
		// read before the one that hangs, so neither is thrown away. The
		// same two are never asked again within a Collect, see again.
		never: p.again || waited || kind.Paid != "" || kind.Walks}
	p.mu.Lock()
	p.reading[src.ID] = h
	p.mu.Unlock()
	p.look(ctx)
	return reading, func() {
		p.mu.Lock()
		delete(p.reading, src.ID)
		p.mu.Unlock()
		stop(nil)
	}
}

// done says a source of the round is done, its links followed too.
func (p *patience) done(ctx context.Context) {
	p.mu.Lock()
	p.left--
	p.mu.Unlock()
	p.look(ctx)
}

// look gives up on the sources being read when they are all that is left
// and all of them hang, or looks again once the last of them will.
func (p *patience) look(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.reading) == 0 || len(p.reading) < p.left {
		return
	}
	var last time.Time
	for _, h := range p.reading {
		if h.never {
			return
		}
		if h.at.After(last) {
			last = h.at
		}
	}
	if d := last.Sub(p.now()); d > 0 {
		if p.wait != nil {
			// No recover: this waits and stops what hangs, and reads nothing.
			go func() {
				if p.wait(ctx, d) == nil {
					p.look(ctx)
				}
			}()
		}
		return
	}
	for _, h := range p.reading {
		h.stop(errHung)
	}
}

// longestWhole is the longest a whole read of s took in the collections
// its health keeps, less what it filled its room with, and whether it was
// read often enough to say, see leastTimes. A time of nothing says
// nothing.
func longestWhole(s store.Source) (time.Duration, bool) {
	var most time.Duration
	n := 0
	for _, c := range s.Health {
		if c.Skipped == "" && c.Error == "" {
			most = max(most, c.Took-c.Filled)
			n++
		}
	}
	return most, n >= leastTimes && most > 0
}

// dead says none of the reads the health of s keeps was whole, and that they
// are enough to say so, see leastTimes.
func dead(s store.Source) bool {
	n := 0
	for _, c := range s.Health {
		if c.Skipped != "" {
			continue
		}
		if c.Error == "" {
			return false
		}
		n++
	}
	return n >= leastTimes
}

// gaveUpAlways says every read the health of s keeps was given up on. Such a dead
// source is waited for whole, so one that only grew slow is found out. The read
// that was waited for is kept with the others, so it comes once in eleven Collects.
func gaveUpAlways(s store.Source) bool {
	return !slices.ContainsFunc(s.Health, func(c store.Collection) bool { return c.Skipped == "" && !c.Hung })
}

// gaveUpLast says the last read of s was given up on.
func gaveUpLast(s store.Source) bool {
	return len(s.Health) > 0 && s.Health[len(s.Health)-1].Hung
}
