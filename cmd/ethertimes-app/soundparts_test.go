package main

import (
	"testing"
	"time"
)

// macOS is asked for its audio parts once, however often the app wakes them
// meanwhile, and again once it has answered: it may have gone to sleep since.
func TestMacOSIsAskedForItsSoundsOnceAtATime(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 27, 18, 12, 41, 0, time.UTC)
	asks, answers := make(chan struct{}, 3), make(chan int)
	p := newSoundParts(func() time.Time { return at }, func() int { asks <- struct{}{}; return <-answers })
	if got := p.answer(); got != (soundAnswer{parts: -1}) {
		t.Errorf("before it was asked, macOS answered %+v", got)
	}
	first := p.wake()
	<-asks
	p.wake()
	at = at.Add(1800 * time.Millisecond)
	if got := p.answer(); got != (soundAnswer{took: 1800 * time.Millisecond, inHand: true}) {
		t.Errorf("while macOS is at it, the answer is %+v", got)
	}
	answers <- 21
	<-first
	if got := p.answer(); got != (soundAnswer{took: 1800 * time.Millisecond, parts: 21}) || len(asks) != 0 {
		t.Errorf("macOS answered %+v and was asked %d times more, want 21 parts in 1.8 s and none", got, len(asks))
	}
	again := p.wake()
	<-asks
	answers <- 21
	<-again
	if got := p.answer(); got.took != 0 {
		t.Errorf("the second answer took %v", got.took)
	}
}

// An ask that ends on a fault is over, so nobody waits for it, and the next
// one asks again.
func TestAnAskForSoundsThatFaultsIsOver(t *testing.T) {
	t.Parallel()
	asked := 0
	p := newSoundParts(func() time.Time { return time.Time{} }, func() int {
		if asked++; asked == 1 {
			panic("a fault in macOS's answer")
		}
		return 21
	})
	<-p.wake()
	if got := p.answer(); got != (soundAnswer{parts: -1}) {
		t.Errorf("after the fault the answer is %+v", got)
	}
	<-p.wake()
	if got := p.answer(); got.parts != 21 {
		t.Errorf("the ask after it gave %+v", got)
	}
}
