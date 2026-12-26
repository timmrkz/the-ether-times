package main

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"ethertimes/engine/trace"
)

// opening times one start of the app, from its program being started to
// Today being on the screen, as the run "open the app", see Timings in
// docs/LOGGING.md. Tim saw the window empty for a second or two after two
// updates, 26 December 2026, and the log of 104 starts could not show it:
// it ended where the page had its stories, and nothing said when they
// were drawn.
//
// The step that counts is "draw the window", from the page being loaded,
// when Wails puts the window up, to the first drawing of Today in it, which
// is how long it stands there empty. Its parts say what it waited for: the
// window coming into sight, the stories, WebKit giving the page a frame,
// the app hearing of it, or that frame reaching the screen.
//
// Work that takes much of the Mac waits until then, see afterDrawn.
type opening struct {
	now func() time.Time
	// uses reads what the page and the Mac are up to, and present waits
	// until the page as it is now has been drawn.
	uses    func() openUse
	present func() presented

	mu   sync.Mutex
	ctx  context.Context
	run  *trace.Span
	main time.Time
	// sight is when macOS said the window was in sight, zero before, at
	// what was used by then, and asked how long the main thread took to
	// say so.
	sight time.Time
	at    openUse
	asked time.Duration
	// told says the page has said Today is there, and over that nothing
	// waits for the window any more.
	told, over bool
	held       []func()
}

// openUse is what WebKit and the app had used of the processor at one
// moment, and how short of memory the Mac was then, 1 for not at all, 2 and
// 4 for more and more, below zero where the system does not say.
type openUse struct {
	cpu      cpuUse
	pressure int
}

// What came of waiting for the page to be drawn.
const (
	presentNoWebView = iota
	presentNoSetting
	presentLate
	presentDone
	presentNotAsked
)

// presented is what came of it, and how long the main thread took to
// answer at all, below zero where it did not.
type presented struct {
	done int
	main time.Duration
}

// presentWithin is the longest the app waits to hear that its first
// drawing is on the screen.
const presentWithin = 10 * time.Second

// drawnWithin is how long the models wait for the window at most, so a page
// that never says it is there costs their load nothing more.
const drawnWithin = 5 * time.Second

// emptyLong is from when on a window standing empty is a warning in the
// log.
const emptyLong = 500 * time.Millisecond

// errNotDrawn is a start in which WebKit never said it drew the page.
var errNotDrawn = errors.New("the first drawing was not heard of in time")

// newOpening starts timing the app that began at began, whose own code
// first ran at main, on a context that hears of spans. updated says it is
// the first start of a build.
func newOpening(ctx context.Context, now func() time.Time, began, main time.Time, updated bool) *opening {
	if began.IsZero() || began.After(main) {
		began = main
	}
	o := &opening{now: now, main: main, at: openUse{cpu: cpuUse{web: -1, gpu: -1, app: -1}, pressure: -1}}
	o.uses = func() openUse { return openUse{cpu: cpuUse{web: -1, gpu: -1, app: -1}, pressure: -1} }
	o.present = func() presented { return presented{done: presentNotAsked, main: -1} }
	o.ctx, o.run = trace.StartAt(ctx, "open the app", began, trace.Yes("updated", updated))
	trace.Took(o.ctx, "start the program", began, main.Sub(began), nil)
	return o
}

// watch has the opening hear the window come into sight, and ask it what
// it draws.
func (o *opening) watch(window *application.WebviewWindow) {
	o.uses = func() openUse {
		use := openUse{cpu: cpuUse{app: ownUse().cpu}, pressure: memoryPressure()}
		application.InvokeSync(func() {
			web, gpu := webProcesses(window.NativeWindow())
			use.cpu.web, use.cpu.gpu = useOf(web).cpu, useOf(gpu).cpu
		})
		return use
	}
	o.present = func() presented { return nextPresented(window.NativeWindow(), presentWithin) }
	window.OnWindowEvent(events.Mac.WindowShow, func(*application.WindowEvent) { o.inSight() })
}

// inSight hears that the window is in sight, the first time it is.
func (o *opening) inSight() {
	o.mu.Lock()
	first := o.sight.IsZero()
	if first {
		o.sight = o.now()
	}
	o.mu.Unlock()
	if !first {
		return
	}
	from := o.now()
	use := o.uses()
	took := o.now().Sub(from)
	o.mu.Lock()
	o.at, o.asked = use, took
	o.mu.Unlock()
}

// PageOpened is when the page came how far as the app opened, each in ms
// since 1970: asked for by the window, loaded whole, holding Today, and
// given its first frame with Today in it. See lib/opening.ts.
type PageOpened struct {
	Asked  float64 `json:"asked"`
	Loaded float64 `json:"loaded"`
	Today  float64 `json:"today"`
	Frame  float64 `json:"frame"`
}

// Opened hears from the page that Today is there, in the frame it is first
// drawn in.
func (s *EtherTimes) Opened(p PageOpened) { s.opening.opened(p) }

// opened ends the timing once the frame is on the screen, and lets go of
// what waited for it. Only the first word of a start counts: a page loaded
// anew has a window in sight already.
func (o *opening) opened(p PageOpened) {
	if o == nil {
		return
	}
	// The call comes through the main thread, so one that is busy is seen
	// in how late this is.
	heard := o.now()
	o.mu.Lock()
	first := !o.told
	o.told = true
	o.mu.Unlock()
	if !first {
		return
	}
	defer o.letGo()
	shown := o.present()
	drawn := o.now()
	use := o.uses()

	o.mu.Lock()
	defer o.mu.Unlock()
	// Each moment lies between the one before it and the end, whatever a
	// clock said.
	last := o.main
	next := func(ms float64) time.Time {
		if t := time.UnixMicro(int64(ms * 1000)); t.After(last) {
			last = t
		}
		if last.After(drawn) {
			last = drawn
		}
		return last
	}
	asked, loaded, today, frame := next(p.Asked), next(p.Loaded), next(p.Today), next(p.Frame)
	// A page out of sight is given no frame, so the window was in sight by
	// then, however late macOS's word of it came through.
	sight := loaded
	if o.sight.After(sight) {
		sight = o.sight
	}
	if sight.After(frame) {
		sight = frame
	}
	if today.Before(sight) {
		today = sight
	}
	if heard.Before(frame) {
		heard = frame
	}
	msg, err := "Today is drawn for the first time", error(nil)
	switch shown.done {
	case presentDone:
	case presentLate:
		// Nobody knows how long the window stood empty, so it is no time to
		// compare another with.
		msg, err = "Today was not heard to be drawn", errNotDrawn
	default:
		// Nobody says when a frame reached the screen.
		drawn = heard
	}

	step := func(ctx context.Context, name string, from, to time.Time, err error) {
		if to.After(from) {
			trace.Took(ctx, name, from, to.Sub(from), err)
		}
	}
	step(o.ctx, "set up the app", o.main, asked, nil)
	step(o.ctx, "load the page", asked, loaded, nil)
	ctx, empty := trace.StartAt(o.ctx, "draw the window", loaded)
	step(ctx, "bring up the window", loaded, sight, nil)
	step(ctx, "wait for Today", sight, today, nil)
	step(ctx, "wait for a frame", today, frame, nil)
	step(ctx, "wait for the app", frame, heard, nil)
	step(ctx, "wait for the screen", heard, drawn, err)
	empty.EndAt(drawn, err)
	o.run.EndAt(drawn, err)

	level := zerolog.InfoLevel
	if drawn.Sub(loaded) >= emptyLong {
		level = zerolog.WarnLevel
	}
	line := theLog.line(level, "window").Str("span", trace.ID(o.ctx)).
		Int64("empty_ms", drawn.Sub(loaded).Milliseconds()).
		Int64("sight_ms", sight.Sub(loaded).Milliseconds()).
		Int64("today_ms", today.Sub(sight).Milliseconds()).
		Int64("frame_ms", frame.Sub(today).Milliseconds()).
		Int64("heard_ms", heard.Sub(frame).Milliseconds()).
		Int64("screen_ms", drawn.Sub(heard).Milliseconds()).
		Bool("in_sight_heard", !o.sight.IsZero()).
		Str("screen", presentSaid(shown.done))
	shown.main = max(shown.main, o.asked)
	if shown.main >= 0 {
		line = line.Int64("main_thread_ms", shown.main.Milliseconds())
	}
	used := use.cpu.since(o.at.cpu)
	for _, u := range []struct {
		name string
		ms   float64
	}{{"web_cpu_ms", used.web}, {"gpu_cpu_ms", used.gpu}, {"app_cpu_ms", used.app}} {
		if u.ms >= 0 {
			line = line.Int64(u.name, int64(math.Round(u.ms)))
		}
	}
	if use.pressure >= 0 {
		line = line.Int("memory_pressure", use.pressure)
	}
	line.Msg(msg)
}

// presentSaid is how the end of the wait for the screen reads in the log.
func presentSaid(done int) string {
	switch done {
	case presentDone:
		return "heard"
	case presentLate:
		return "not heard in time"
	case presentNoSetting:
		return "this WebKit does not say"
	case presentNoWebView:
		return "the window has no web view"
	default:
		return "not asked on this system"
	}
}

// afterDrawn runs fn once Today is on the screen, or at once when it is
// already, or when nobody times the start, as in a test. Loading the
// models reads gigabytes into memory, and beside the first drawing of the
// window it may be what leaves the window empty.
func (o *opening) afterDrawn(fn func()) {
	if o == nil {
		fn()
		return
	}
	o.mu.Lock()
	if !o.over {
		o.held = append(o.held, fn)
		o.mu.Unlock()
		return
	}
	o.mu.Unlock()
	fn()
}

// letGo runs what waited for the window, once.
func (o *opening) letGo() {
	o.mu.Lock()
	held := o.held
	o.held, o.over = nil, true
	o.mu.Unlock()
	for _, fn := range held {
		runHeld(fn)
	}
}

// runHeld runs one thing that waited, whose fault ends neither the app nor
// what waited beside it.
func runHeld(fn func()) {
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "window").Interface("panic", v).Msg("what waited for the window stopped unexpectedly")
		}
	}()
	fn()
}

// waitAtMost lets go of what waits for the window when late comes first:
// the window may never be shown, or its page never get as far as Today.
func (o *opening) waitAtMost(late <-chan time.Time) {
	<-late
	o.mu.Lock()
	over := o.over
	o.mu.Unlock()
	if over {
		return
	}
	theLog.line(zerolog.WarnLevel, "window").Msg("Today is still not drawn, so what waited for it goes on")
	o.letGo()
}
