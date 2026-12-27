package main

import "testing"

// The app's window is veiled before Wails puts it up, WebKit gives its page
// a frame and draws it all the same, and then the window is in sight, whole
// and taking clicks. Were it not so, every start would wait drawnWithin for
// its window, or show it empty.
//
// It is the Laboratory's window, opened by the test binary started again,
// since a window needs the main thread.
//
// On the real disk: the window is another process, and its log is how the
// test hears of it.
func TestTheMacDrawsAWindowOutOfSight(t *testing.T) {
	t.Parallel()
	d, err := tryWindow(t.Context())
	if err != nil || !d.Hidden {
		t.Fatalf("the window came up out of sight and whole: %v, %v, %q", d.Hidden, err, d.Trace)
	}
	t.Log(d.Said, len(d.Trace))
}
