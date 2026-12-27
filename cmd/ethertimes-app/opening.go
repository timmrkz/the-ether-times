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
// when Wails puts the window up, to the first drawing of Today in it. Its
// parts say what it waited for: the stories, WebKit giving the page a
// frame, the app hearing of it, or that frame reaching the screen.
//
// The next day it stood empty twice, for 1.6 and 2.0 seconds, nearly all of
// it for WebKit to give the page its frame. WebKit waited for macOS's audio
// parts, which the app wakes earlier now, see soundParts. What is left of the
// wait nobody sees as an empty window: it is in no one's sight until Today is
// drawn in it, see veil, the way Electron has a window wait for its
// ready-to-show.
//
// Work that takes much of the Mac waits until then, see afterDrawn.
type opening struct {
	now func() time.Time
	// uses reads what the page and the Mac are up to, and present waits
	// until the page as it is now has been drawn.
	uses    func() openUse
	present func() presented
	// show brings the window into sight and says whether it is, whole.
	show func() bool
	// sounds is how long macOS took to name its audio parts, which WebKit
	// waits for before it draws, see soundParts.
	sounds func() soundAnswer

	mu   sync.Mutex
	ctx  context.Context
	run  *trace.Span
	main time.Time
	// at is what was used by the time the page ran, and asked how long the
	// main thread took to say so.
	at    openUse
	asked time.Duration
	// veiled is what came of keeping the window out of sight, and up says
	// it was brought into it since.
	veiled int
	up     bool
	// told says the page has said Today is there, and over that nothing
	// waits for the window any more.
	told, over bool
	held       []func()
}

// openUse is what WebKit and the app had used of the processor at one
// moment, what the Mac had brought back into memory by then, and how short
// of memory it was, 1 for not at all, 2 and 4 for more and more, below zero
// where the system does not say.
type openUse struct {
	cpu      cpuUse
	back     broughtBack
	pressure int
}

// noUse is a system that says nothing of it.
func noUse() openUse {
	return openUse{cpu: cpuUse{web: -1, gpu: -1, app: -1}, back: broughtBack{read: -1, swapped: -1, unpacked: -1}, pressure: -1}
}

// broughtBack is what the whole Mac has brought back into memory since it
// started, in MB: read from files, from the swap, and unpacked from memory
// it had compressed. Much of it during a slow start says that the start
// waited for memory other work had pushed out, which the processor's time
// does not show. Below zero where the system does not say.
type broughtBack struct {
	read, swapped, unpacked float64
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

// drawnWithin is how long the window and the models wait for Today at most,
// so a page that never says it is there still comes up, and costs the
// models' load nothing more.
const drawnWithin = 5 * time.Second

// emptyLong is from when on a window waiting for its first drawing is a
// warning in the log.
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
	o := &opening{now: now, main: main, at: noUse(), uses: noUse, show: func() bool { return true },
		sounds: func() soundAnswer { return soundAnswer{parts: -1} }}
	o.present = func() presented { return presented{done: presentNotAsked, main: -1} }
	o.ctx, o.run = trace.StartAt(ctx, "open the app", began, trace.Yes("updated", updated))
	trace.Took(o.ctx, "start the program", began, main.Sub(began), nil)
	return o
}

// watch has the opening veil the window before Wails puts it up, bring it
// into sight once Today is drawn, and ask it what it draws.
func (o *opening) watch(window *application.WebviewWindow) {
	o.uses = func() openUse {
		use := openUse{cpu: cpuUse{app: ownUse().cpu}, back: memoryBack(), pressure: memoryPressure()}
		application.InvokeSync(func() {
			web, gpu := webProcesses(window.NativeWindow())
			use.cpu.web, use.cpu.gpu = useOf(web).cpu, useOf(gpu).cpu
		})
		return use
	}
	o.present = func() presented { return nextPresented(window.NativeWindow(), presentWithin) }
	o.show = func() bool {
		return application.InvokeSyncWithResult(func() bool { return unveil(window.NativeWindow()) })
	}
	// Wails puts the window up once its page is loaded, in a listener of
	// that event, and runs every hook of it before the first listener. So
	// the veil is on by then, whatever the main thread is busy with.
	var loaded, runs sync.Once
	window.RegisterHook(events.Mac.WebViewDidFinishNavigation, func(*application.WindowEvent) {
		loaded.Do(func() {
			o.hide(func() int {
				return application.InvokeSyncWithResult(func() int { return veil(window.NativeWindow()) })
			})
		})
	})
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { runs.Do(o.pageRuns) })
}

// What came of veiling the window.
const (
	veilNotAsked = iota
	veilNoWebView
	veilNotKept
	veilTooLate
	veilOn
)

// hide veils the window, unless it was brought into sight for good: one
// veiled from then on would never come back.
func (o *opening) hide(veil func() int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.up {
		o.veiled = veil()
	}
}

// bring brings the window into sight, once.
func (o *opening) bring() {
	o.mu.Lock()
	first := !o.up
	o.up = true
	o.mu.Unlock()
	if first && !o.show() {
		theLog.line(zerolog.ErrorLevel, "window").Msg("the window did not come into sight whole")
	}
}

// veilSaid is how what came of it reads in the log.
func veilSaid(done int) string {
	switch done {
	case veilOn:
		return "out of sight until then"
	case veilTooLate:
		return "in sight before, it was up already"
	case veilNotKept:
		return "in sight before, this WebKit draws no page out of sight"
	case veilNoWebView:
		return "in sight before, it had no web view yet"
	default:
		return "in sight before, not asked on this system"
	}
}

// pageRuns reads what was used by the time the page's script runs.
func (o *opening) pageRuns() {
	from := o.now()
	use := o.uses()
	took := o.now().Sub(from)
	o.mu.Lock()
	o.at, o.asked = use, took
	o.mu.Unlock()
}

// PageOpened is when the page came how far as the app opened, each in ms
// since 1970: asked for by the window, loaded whole, holding Today, and
// given its first frame with Today in it. Seen is when WebKit began to
// count the page as in sight, and Painted when it first painted anything of
// it, before that frame, each 0 when it had not. See lib/opening.ts.
type PageOpened struct {
	Asked   float64 `json:"asked"`
	Loaded  float64 `json:"loaded"`
	Seen    float64 `json:"seen"`
	Painted float64 `json:"painted"`
	Today   float64 `json:"today"`
	Frame   float64 `json:"frame"`
}

// Opened hears from the page that Today is there, in the frame it is first
// drawn in.
func (s *EtherTimes) Opened(p PageOpened) { s.opening.opened(p) }

// opened ends the timing once the frame is drawn, brings the window into
// sight and lets go of what waited for it. Only the first word of a start
// counts: a page loaded anew has a window in sight already.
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
	o.bring()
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
	step(ctx, "wait for Today", loaded, today, nil)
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
		Int64("today_ms", today.Sub(loaded).Milliseconds()).
		Int64("frame_ms", frame.Sub(today).Milliseconds()).
		Int64("heard_ms", heard.Sub(frame).Milliseconds()).
		Int64("screen_ms", drawn.Sub(heard).Milliseconds()).
		Str("screen", presentSaid(shown.done)).
		Str("window", veilSaid(o.veiled))
	// From the page being loaded too, and 0 for one that came before. Left
	// out, it had not come by the time Today was given its frame.
	for _, m := range []struct {
		name string
		at   float64
	}{{"seen_ms", p.Seen}, {"painted_ms", p.Painted}} {
		if m.at > 0 {
			line = line.Int64(m.name, int64(math.Round(max(0, m.at-p.Loaded))))
		}
	}
	shown.main = max(shown.main, o.asked)
	if shown.main >= 0 {
		line = line.Int64("main_thread_ms", shown.main.Milliseconds())
	}
	used, back := use.cpu.since(o.at.cpu), use.back.since(o.at.back)
	for _, u := range []struct {
		name string
		n    float64
	}{
		{"web_cpu_ms", used.web}, {"gpu_cpu_ms", used.gpu}, {"app_cpu_ms", used.app},
		{"mac_read_mb", back.read}, {"mac_swapped_in_mb", back.swapped}, {"mac_decompressed_mb", back.unpacked},
	} {
		if u.n >= 0 {
			line = line.Int64(u.name, int64(math.Round(u.n)))
		}
	}
	if use.pressure >= 0 {
		line = line.Int("memory_pressure", use.pressure)
	}
	o.sounds().on(line).Msg(msg)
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

// since is what the Mac brought back from the earlier reading to this one,
// below zero where either is not known.
func (b broughtBack) since(before broughtBack) broughtBack {
	more := func(now, then float64) float64 {
		if now < 0 || then < 0 || now < then {
			return -1
		}
		return now - then
	}
	return broughtBack{read: more(b.read, before.read), swapped: more(b.swapped, before.swapped), unpacked: more(b.unpacked, before.unpacked)}
}

// afterDrawn runs fn once Today is on the screen, or at once when it is
// already, or when nobody times the start, as in a test. Loading the
// models reads gigabytes into memory, which the first drawing of the window
// is kept clear of. It is not what made the slow one of 27 December 2026,
// when no model was loading yet.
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

// letGo brings the window into sight, where it is not yet, and runs what
// waited for it, once.
func (o *opening) letGo() {
	o.mu.Lock()
	held := o.held
	o.held, o.over = nil, true
	o.mu.Unlock()
	o.bring()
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
	theLog.line(zerolog.WarnLevel, "window").Msg("Today is still not drawn, so the window comes up and what waited for it goes on")
	o.letGo()
}
