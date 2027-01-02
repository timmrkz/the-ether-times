package main

import (
	"context"
	"sync"

	"ethertimes/internal/memory"
	"ethertimes/internal/review"
)

// shining tells the story picked on the tab Light of Memory by its light, one
// at a time. It reads what the app keeps and writes nothing.
type shining struct {
	lenses memory.Lenses

	mu sync.Mutex
	// asked counts the stories asked for, and cancel ends the work on the last
	// one, which nobody waits for once another was picked.
	asked  int
	cancel context.CancelFunc
}

// next ends the work on the story before and gives the one asked for now its
// context, and what lets go of it.
func (x *shining) next() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.cancel != nil {
		x.cancel()
	}
	x.asked++
	mine := x.asked
	x.cancel = cancel
	return ctx, func() {
		cancel()
		x.mu.Lock()
		defer x.mu.Unlock()
		if x.asked == mine {
			x.cancel = nil
		}
	}
}

// StopLight ends the work on the story picked and lets go of the memory of its
// day, some 200 MB that only the tab Light uses.
func (s *EtherTimes) StopLight() {
	_, done := s.shining.next()
	done()
	s.shining.lenses.Drop()
}

// LightStories is the stories whose light can be followed on Memory, every one
// a brief has or had, the newest first.
func (s *EtherTimes) LightStories() ([]review.Connectable, error) { return s.review.Briefed() }

// StoryLight is the light of a story of a brief going through both spaces of
// the memory, see memory.Lenses. The first of a brief pours the memory as it
// stood that day, so it takes seconds where the next ones take none.
func (s *EtherTimes) StoryLight(brief, story string) (told memory.Shone, err error) {
	ctx, done := s.shining.next()
	defer done()
	ctx, run := startTimed(ctx, jobLight, true)
	defer func() { run.End(err) }()
	return s.shining.lenses.Shine(ctx, s.store.data, brief, story)
}
