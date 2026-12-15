package main

import (
	"runtime"
	"syscall"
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
	return appUse{CPUMs: int64(ownCPU()), MemoryMB: ownMemory() >> 20, Goroutines: runtime.NumGoroutine()}
}

// ownCPU is the processor time the app's own process has used since it
// started, in ms, or -1.
func ownCPU() float64 {
	var use syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &use); err != nil {
		return -1
	}
	ms := func(t syscall.Timeval) float64 { return float64(t.Sec)*1e3 + float64(t.Usec)/1e3 }
	return ms(use.Utime) + ms(use.Stime)
}
