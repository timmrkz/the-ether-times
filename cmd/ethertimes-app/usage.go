package main

import (
	"os"
	"runtime"
	"sync/atomic"
	"syscall"

	"github.com/rs/zerolog"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// appUse is what the app's own process uses, the part of the app that
// is not WebKit's: the Go side, the speech model it keeps, and what they
// run. A report and the log say it, so a fan that runs or memory that
// grows can be read back to its process, which Tim's report of 15
// December 2026 could not.
type appUse struct {
	// CPUMs is the processor time the process has used since it started,
	// in ms, below zero where the system does not say.
	CPUMs int64 `json:"cpuMs"`
	// MemoryMB is the memory the process holds, as Activity Monitor counts
	// it on a Mac, below zero where the system does not say.
	MemoryMB int64 `json:"memoryMB"`
	// Goroutines is how many goroutines run in it.
	Goroutines int `json:"goroutines"`
}

// appNow is what the app's own process has used so far.
func appNow() appUse {
	use := ownUse()
	return appUse{CPUMs: int64(use.cpu), MemoryMB: use.memory >> 20, Goroutines: runtime.NumGoroutine()}
}

// processUse is what one process has used: its processor time since it
// started, in ms, and the memory it holds as Activity Monitor counts it, in
// bytes, each below zero where the system does not say.
type processUse struct {
	cpu    float64
	memory int64
}

// ownUse is what the app's own process has used. Its processor time every
// Unix says.
func ownUse() processUse {
	use := useOf(os.Getpid())
	var own syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &own); err == nil {
		ms := func(t syscall.Timeval) float64 { return float64(t.Sec)*1e3 + float64(t.Usec)/1e3 }
		use.cpu = ms(own.Utime) + ms(own.Stime)
	}
	return use
}

// macUse is what the app takes of the Mac at one moment: its own process,
// and WebKit's two for the page in its window. The timings say it, see took.
type macUse struct {
	app, window processUse
	// awake is how long the Mac was awake since it started, in ms, below
	// zero where the system does not say. The time it sleeps is no time an
	// app was at rest in.
	awake int64
}

// on puts it on a line, whatever the system says.
func (u macUse) on(ev *zerolog.Event) *zerolog.Event {
	for _, p := range []struct {
		name string
		use  processUse
	}{{"app", u.app}, {"window", u.window}} {
		if p.use.memory >= 0 {
			ev = ev.Int64(p.name+"_mb", p.use.memory>>20)
		}
		if p.use.cpu >= 0 {
			ev = ev.Int64(p.name+"_cpu_ms", int64(p.use.cpu))
		}
	}
	if u.awake >= 0 {
		ev = ev.Int64("awake_ms", u.awake)
	}
	return ev
}

// macUsed gives what the app takes of the Mac each time it is called, from
// whatever goroutine. Which processes draw the page only the main thread
// may ask of WebKit, and a step that ends must not wait for that, so each
// call reads the ones known and asks which they are for the next one:
// WebKit may start one anew at any time.
func macUsed(window *application.WebviewWindow) func() macUse {
	var web, gpu atomic.Int64
	return func() macUse {
		use := macUse{app: ownUse(), window: together(useOf(int(web.Load())), useOf(int(gpu.Load()))), awake: awake()}
		application.InvokeAsync(func() {
			page, draws := webProcesses(window.NativeWindow())
			web.Store(int64(page))
			gpu.Store(int64(draws))
		})
		return use
	}
}

// together is what two processes used, known only where both are.
func together(a, b processUse) processUse {
	sum := processUse{cpu: -1, memory: -1}
	if a.cpu >= 0 && b.cpu >= 0 {
		sum.cpu = a.cpu + b.cpu
	}
	if a.memory >= 0 && b.memory >= 0 {
		sum.memory = a.memory + b.memory
	}
	return sum
}
