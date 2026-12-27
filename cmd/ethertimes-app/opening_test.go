package main

import (
	"context"
	"slices"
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

// What Tim saw on 26 December 2026: the window stood empty for over a
// second. The steps say what it waited for, and that the page had its
// stories and its frame early, so it was the screen that was waited for.
func TestASlowWindowIsToldByWhatItWaitedFor(t *testing.T) {
	t.Parallel()
	s := startOfTheApp(t)
	s.present = func() presented {
		s.to(1900)
		return presented{done: presentDone, main: 3 * time.Millisecond}
	}
	s.to(490)
	s.opened(PageOpened{Asked: after(s, 200), Loaded: after(s, 400), Today: after(s, 450), Frame: after(s, 480)})
	// A page loaded anew says it again, and is no start of the app.
	s.opened(PageOpened{Asked: after(s, 5000), Loaded: after(s, 5000), Today: after(s, 5000), Frame: after(s, 5000)})

	want := `open the app 1.9s updated=true
  start the program 80ms
  set up the app 120ms
  load the page 200ms
  draw the window 1.5s
    wait for Today 50ms
    wait for a frame 30ms
    wait for the app 10ms
    wait for the screen 1.41s
`
	if got := s.spans.Tree(); got != want {
		t.Errorf("the start is\n%s\nwant\n%s", got, want)
	}
}

// A main thread that hangs as the window comes up brings the page's call
// late, which counts as the wait for the app that it is.
func TestABusyMainThreadIsNoShortStart(t *testing.T) {
	t.Parallel()
	s := startOfTheApp(t)
	s.to(1900)
	s.present = func() presented {
		s.to(1950)
		return presented{done: presentDone}
	}
	s.opened(PageOpened{Asked: after(s, 200), Loaded: after(s, 400), Today: after(s, 420), Frame: after(s, 480)})
	want := `open the app 1.95s updated=true
  start the program 80ms
  set up the app 120ms
  load the page 200ms
  draw the window 1.55s
    wait for Today 20ms
    wait for a frame 60ms
    wait for the app 1.42s
    wait for the screen 50ms
`
	if got := s.spans.Tree(); got != want {
		t.Errorf("the start is\n%s\nwant\n%s", got, want)
	}
}

// Whatever the page's clock says, and where macOS does not say that the page
// is drawn, no step is shorter than nothing or ends after the start did.
func TestAStartIsTimedWithWhatIsKnown(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		page PageOpened
		done int
		want string
	}{
		"nobody says when it is on the screen": {PageOpened{Asked: 200, Loaded: 400, Today: 350, Frame: 480}, presentNotAsked,
			"open the app 600ms updated=true\n  start the program 80ms\n  set up the app 120ms\n  load the page 200ms\n  draw the window 200ms\n    wait for a frame 80ms\n    wait for the app 120ms\n"},
		"it was not heard in time": {PageOpened{Asked: 200, Loaded: 400, Today: 400, Frame: 480}, presentLate,
			"open the app 10.6s failed updated=true\n  start the program 80ms\n  set up the app 120ms\n  load the page 200ms\n  draw the window 10.2s failed\n    wait for a frame 80ms\n    wait for the app 120ms\n    wait for the screen 10s failed\n"},
		"a page with no clock": {PageOpened{Asked: -99, Loaded: -99, Today: -99, Frame: 99_999_999}, presentDone,
			"open the app 600ms updated=true\n  start the program 80ms\n  draw the window 520ms\n    wait for a frame 520ms\n"},
	} {
		s := startOfTheApp(t)
		s.present = func() presented {
			if c.done == presentLate {
				s.to(10_600)
			}
			return presented{done: c.done, main: -1}
		}
		s.to(600)
		s.opened(PageOpened{Asked: after(s, int(c.page.Asked)), Loaded: after(s, int(c.page.Loaded)), Today: after(s, int(c.page.Today)), Frame: after(s, int(c.page.Frame))})
		if got := s.spans.Tree(); got != c.want {
			t.Errorf("%s: the start is\n%s\nwant\n%s", name, got, c.want)
		}
	}
}

// What Tim saw again on 27 December 2026: WebKit gave the page no frame for
// 1.6 seconds, and the window stood empty all the while. It is out of sight
// from before it comes up until Today is drawn in it.
func TestTheWindowIsNeverSeenEmpty(t *testing.T) {
	t.Parallel()
	s := startOfTheApp(t)
	var did []string
	s.show = func() { did = append(did, "shown") }
	s.present = func() presented {
		did = append(did, "drawn")
		return presented{done: presentDone}
	}
	veil := func() int { did = append(did, "veiled"); return veilOn }
	s.hide(veil)
	s.afterDrawn(func() { did = append(did, "models") })
	s.opened(PageOpened{})
	// The page loaded anew finds its window in sight, and leaves it there.
	s.hide(veil)
	if want := []string{"veiled", "drawn", "shown", "models"}; !slices.Equal(did, want) {
		t.Errorf("the window was %v, want %v", did, want)
	}
}

// The models wait for the window, so their gigabytes are not read beside
// its first drawing, and load at once from then on.
func TestWhatIsHeavyWaitsForTheWindow(t *testing.T) {
	t.Parallel()
	s := startOfTheApp(t)
	k := newKeeping()
	(&EtherTimes{opening: s.opening, keeping: k}).modelsAtStart()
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
// A fault in one thing that waited holds up no other, and not the app.
func TestAWindowNeverDrawnHoldsNothingBack(t *testing.T) {
	t.Parallel()
	s := startOfTheApp(t)
	ran, shown := 0, 0
	s.show = func() { shown++ }
	s.hide(func() int { return veilOn })
	s.afterDrawn(func() { panic("a fault in what waited") })
	s.afterDrawn(func() { ran++ })
	late := make(chan time.Time, 1)
	late <- s.at
	s.waitAtMost(late)
	if ran != 1 || shown != 1 {
		t.Fatalf("once it was late what waited ran %d times and the window was shown %d times, want 1 and 1", ran, shown)
	}
	s.hide(func() int { t.Error("a page that runs after that put its window out of sight for good"); return veilOn })
	s.opened(PageOpened{})
	if ran != 1 {
		t.Errorf("what waited ran %d times, want 1", ran)
	}
	if got := s.spans.All(); len(got) == 0 || got[0].Name != "open the app" {
		t.Errorf("a start drawn late was not timed: %v", got)
	}
}
