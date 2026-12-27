//go:build !darwin

package main

import (
	"time"
	"unsafe"
)

// refreshFree has nothing to do away from macOS: Chromium in WebView2 and
// WebKitGTK update a page as often as the screen refreshes.
func refreshFree(unsafe.Pointer) refreshRaw { return refreshRaw{done: refreshNotHeld} }

// drawingKeep does nothing away from macOS. Whether WebView2 and WebKitGTK
// stop drawing a window another covers was not looked at.
func drawingKeep(unsafe.Pointer) int { return drawingNotDropped }

// backgroundOff does nothing away from macOS, where the white strip under
// a window being resized was not seen.
func backgroundOff(unsafe.Pointer) int { return backgroundLeft }

// veil does nothing away from macOS, where an empty window was not seen.
func veil(unsafe.Pointer) int { return veilNotAsked }

// unveil has nothing to bring back there.
func unveil(unsafe.Pointer) bool { return true }

// webProcesses is not asked away from macOS, where nobody reads what they
// use.
func webProcesses(unsafe.Pointer) (web, gpu int) { return 0, 0 }

// nextPresented is not asked there either.
func nextPresented(unsafe.Pointer, time.Duration) presented {
	return presented{done: presentNotAsked, main: -1}
}
