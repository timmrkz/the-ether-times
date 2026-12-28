package main

import (
	"sync"
	"time"

	"github.com/rs/zerolog"
)

// soundParts asks macOS for its audio parts, the programs in it that decode
// and play sound, before WebKit does.
//
// This is why the window stood empty for one to two seconds, 26 and 27
// December 2026. WebKit draws every page in a process of its own, the GPU
// process, which plays its sound too. Before that process takes anything to
// draw, it finds out which kinds of sound this Mac can decode, see
// GPUConnectionToWebProcess in WebKit, and waits for a service of macOS to
// say so, AudioComponentRegistrar. The service answers in 2 ms once it runs.
// Asked for the first time in a while it took 1.6 and 2.1 seconds, and the
// whole page waited behind it, though the app plays no sound in it.
//
// WebKit has no setting to leave the question out. So the app wakes the
// service: as the program starts, about half a second before WebKit asks, in
// the step that puts a build in place, and once a build is ready for Relaunch,
// so it is awake when the new one opens.
type soundParts struct {
	now func() time.Time
	// ask waits for macOS's answer and says how many parts it named, below
	// zero where the system has no such service.
	ask func() int

	mu sync.Mutex
	// asked is when the ask in hand began, and none is one that is over.
	asked time.Time
	last  soundAnswer
	done  chan struct{}
}

// soundAnswer is the last answer: how long it took, and how many parts it
// named. In hand is one that has not come.
type soundAnswer struct {
	took   time.Duration
	parts  int
	inHand bool
}

func newSoundParts(now func() time.Time, ask func() int) *soundParts {
	return &soundParts{now: now, ask: ask, last: soundAnswer{parts: -1}}
}

// wake asks, and returns at once. One ask in hand is enough. The channel is
// closed once it is answered.
func (p *soundParts) wake() <-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last.inHand {
		return p.done
	}
	done := make(chan struct{})
	p.asked, p.done, p.last = p.now(), done, soundAnswer{inHand: true}
	answered := func(parts int) {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.last = soundAnswer{took: p.now().Sub(p.asked), parts: parts}
	}
	go func() {
		defer close(done)
		// An ask that ends on a fault heard of no parts, and the next one
		// asks again.
		behind("window", "asking macOS for its audio parts", func() { answered(p.ask()) }, func(any) { answered(-1) })
	}()
	return done
}

// answer is what came of the last ask, with the time so far of one in hand.
func (p *soundParts) answer() soundAnswer {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.last
	if a.inHand {
		a.took = p.now().Sub(p.asked)
	}
	return a
}

// on puts the answer into a line of the log: how long macOS took, and whether
// it is still at it. Where there is no such service it says nothing.
func (a soundAnswer) on(line *zerolog.Event) *zerolog.Event {
	switch {
	case a.inHand:
		return line.Int64("sounds_ms", a.took.Milliseconds()).Bool("sounds_waited_for", true)
	case a.parts >= 0:
		return line.Int64("sounds_ms", a.took.Milliseconds()).Int("sounds", a.parts)
	}
	return line
}
