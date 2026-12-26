package main

import (
	"os"
	"testing"
	"time"
)

// On a Mac the page is held to sixty, and a window that is not there yet
// is no fault.
func TestTheMacHoldsThePageToSixty(t *testing.T) {
	if got := refreshFree(nil); got.done != refreshNoWebView {
		t.Errorf("refreshFree(nil) did %d, want %d", got.done, refreshNoWebView)
	}
}

// On a Mac a covered page is told to stay drawn, and a window that is not
// there yet is no fault.
func TestTheMacKeepsACoveredPageDrawn(t *testing.T) {
	if got := drawingKeep(nil); got != drawingNoWebView {
		t.Errorf("drawingKeep(nil) did %d, want %d", got, drawingNoWebView)
	}
}

// On a Mac the white behind the page is taken away, and a window that is
// not there yet is no fault.
func TestTheMacTakesTheWhiteFromBehindThePage(t *testing.T) {
	if got := backgroundOff(nil); got != backgroundNoWebView {
		t.Errorf("backgroundOff(nil) did %d, want %d", got, backgroundNoWebView)
	}
}

// WebKit on this Mac says when it has drawn, by the name the app asks for,
// and a window that is not there yet is no fault.
func TestTheMacSaysWhenThePageIsDrawn(t *testing.T) {
	switch got := nextPresented(nil, time.Second); got.done {
	case presentNoWebView:
	case presentNoSetting:
		t.Error("this WebKit has no _doAfterNextPresentationUpdate:, so an empty window is timed to its first frame alone")
	default:
		t.Errorf("nextPresented(nil) did %d, want %d", got.done, presentNoWebView)
	}
}

// macOS says when a program was started, which is before its first file
// was written.
//
// On the real disk: the moment the file was made is the system's own.
func TestTheMacSaysWhenTheProgramStarted(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "now")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if at := programStarted(); at.IsZero() || at.After(info.ModTime()) || info.ModTime().Sub(at) > time.Hour {
		t.Errorf("the program started at %v, and wrote a file at %v", at, info.ModTime())
	}
	if p := memoryPressure(); p < 1 {
		t.Errorf("the memory pressure is %d, want 1 or more", p)
	}
}
