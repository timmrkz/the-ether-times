package main

import (
	"context"
	"testing"
	"time"

	"ethertimes/engine/trace/tracetest"
)

// aStart is a start of the app whose program macOS started at 21:00:00,
// with a clock that moves only as the test moves it.
type aStart struct {
	*opening
	at    time.Time
	spans *tracetest.Spans
}

func startOfTheApp(t *testing.T) *aStart {
	t.Helper()
	s := &aStart{at: time.Date(2026, 12, 26, 21, 0, 0, 0, time.UTC)}
	now := func() time.Time { return s.at }
	ctx, spans := tracetest.On(context.Background(), now)
	s.spans = spans
	s.opening = newOpening(ctx, now, s.at, s.at.Add(80*time.Millisecond), true)
	return s
}

// after is the moment ms after the program was started, as the page says it.
func after(s *aStart, ms int) float64 {
	return float64(time.Date(2026, 12, 26, 21, 0, 0, 0, time.UTC).UnixMilli() + int64(ms))
}

func (s *aStart) to(ms int) { s.at = time.UnixMilli(int64(after(s, ms))).UTC() }

// What Tim saw on 26 December 2026: the window came into sight and stood
// empty for over a second. The steps say so, and that the page had its
// stories and its frame early, so it was the screen that was waited for.
func TestAnEmptyWindowIsToldByWhatItWaitedFor(t *testing.T) {
	t.Parallel()
	s := startOfTheApp(t)
	s.present = func() presented {
		s.to(1900)
		return presented{done: presentDone, main: 3 * time.Millisecond}
	}
	s.to(420)
	s.inSight()
	s.to(430)
	s.inSight()
	s.to(500)
	s.opened(PageOpened{Asked: after(s, 200), Loaded: after(s, 400), Today: after(s, 450), Frame: after(s, 480)})
	// A page loaded anew says it again, and is no start of the app.
	s.opened(PageOpened{Asked: after(s, 5000), Loaded: after(s, 5000), Today: after(s, 5000), Frame: after(s, 5000)})

	want := `open the app 1.9s updated=true
  start the program 80ms
  set up the app 120ms
  load the page 200ms
  bring up the window 20ms
  draw the window 1.48s
    wait for Today 30ms
    wait for a frame 30ms
    wait for the screen 1.42s
`
	if got := s.spans.Tree(); got != want {
		t.Errorf("the start is\n%s\nwant\n%s", got, want)
	}
}

// Whatever the page's clock says, and where macOS says neither that the
// window is in sight nor that its page is drawn, no step is shorter than
// nothing or ends after the start did.
func TestAStartIsTimedWithWhatIsKnown(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		page PageOpened
		done int
		want string
	}{
		"nobody says when it is on the screen": {PageOpened{Asked: 200, Loaded: 400, Today: 350, Frame: 480}, presentNotAsked,
			"open the app 480ms updated=true\n  start the program 80ms\n  set up the app 120ms\n  load the page 200ms\n  draw the window 80ms\n    wait for a frame 80ms\n"},
		"it was not heard in time": {PageOpened{Asked: 200, Loaded: 400, Today: 400, Frame: 480}, presentLate,
			"open the app 600ms updated=true\n  start the program 80ms\n  set up the app 120ms\n  load the page 200ms\n  draw the window 200ms\n    wait for a frame 80ms\n    wait for the screen 120ms\n"},
		"a page with no clock": {PageOpened{Asked: -99, Loaded: -99, Today: -99, Frame: 99_999_999}, presentDone,
			"open the app 600ms updated=true\n  start the program 80ms\n  draw the window 520ms\n    wait for a frame 520ms\n"},
	} {
		s := startOfTheApp(t)
		s.present = func() presented { return presented{done: c.done, main: -1} }
		s.to(600)
		s.opened(PageOpened{Asked: after(s, int(c.page.Asked)), Loaded: after(s, int(c.page.Loaded)), Today: after(s, int(c.page.Today)), Frame: after(s, int(c.page.Frame))})
		if got := s.spans.Tree(); got != c.want {
			t.Errorf("%s: the start is\n%s\nwant\n%s", name, got, c.want)
		}
	}
}

// The models wait for the window, so their gigabytes are not read beside
// its first drawing, and load at once from then on.
func TestWhatIsHeavyWaitsForTheWindow(t *testing.T) {
	t.Parallel()
	s := startOfTheApp(t)
	k := newKeeping()
	s.afterDrawn(k.ask)
	drawnFirst := false
	s.present = func() presented {
		drawnFirst = len(k.wake) == 0
		return presented{done: presentDone}
	}
	s.opened(PageOpened{})
	if !drawnFirst || len(k.wake) != 1 {
		t.Errorf("before the window was drawn the models waited: %v, and after it %d asks for them, want true and 1", drawnFirst, len(k.wake))
	}
	ran := 0
	s.afterDrawn(func() { ran++ })
	// A start nobody times, as in the other tests, holds nothing back.
	var none *opening
	none.afterDrawn(func() { ran++ })
	none.opened(PageOpened{})
	if ran != 2 {
		t.Errorf("%d of 2 ran at once", ran)
	}
}

// A window that is never drawn holds the models back no longer than the
// time they are given, and a late drawing asks for them no second time.
func TestAWindowNeverDrawnHoldsNothingBack(t *testing.T) {
	t.Parallel()
	s := startOfTheApp(t)
	ran := 0
	s.afterDrawn(func() { ran++ })
	late := make(chan time.Time, 1)
	late <- s.at
	s.waitAtMost(late)
	if ran != 1 {
		t.Fatalf("what waited ran %d times once it was late, want 1", ran)
	}
	s.opened(PageOpened{})
	if ran != 1 {
		t.Errorf("what waited ran %d times, want 1", ran)
	}
	if got := s.spans.All(); len(got) == 0 || got[0].Name != "open the app" {
		t.Errorf("a start drawn late was not timed: %v", got)
	}
}
