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
