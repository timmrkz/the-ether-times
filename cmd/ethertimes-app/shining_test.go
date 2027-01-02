package main

import "testing"

// Picking another story ends the work on the one before, and only that: the
// one picked last goes on when the one before lets go of its work.
func TestPickingAnotherStoryEndsTheWorkOnTheOneBefore(t *testing.T) {
	t.Parallel()
	var x shining
	first, letGo := x.next()
	second, done := x.next()
	if first.Err() == nil {
		t.Error("the story before is still worked on")
	}
	letGo()
	if second.Err() != nil {
		t.Error("the story picked last was ended with the one before")
	}
	third, _ := x.next()
	if second.Err() == nil {
		t.Error("after the first let go, a third no longer ends the second")
	}
	done()
	if third.Err() != nil {
		t.Error("the third was ended")
	}
}

// Stop on the light ends the work on the story picked, and its memory goes with it.
func TestStoppingTheLightEndsItsWork(t *testing.T) {
	t.Parallel()
	s := &EtherTimes{}
	going, _ := s.shining.next()
	s.StopLight()
	if going.Err() == nil {
		t.Error("the story is still worked on")
	}
}
