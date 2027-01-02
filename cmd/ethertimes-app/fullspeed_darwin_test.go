package main

import "testing"

// A Mac takes the app at its word and gives it something to end it with, twice
// over, as a day of Collects and research does. Whether macOS then leaves an app
// out of sight its speed shows only on a Mac with windows, in app_fast_cpu_ms.
func TestTheMacHearsThatTheAppWorks(t *testing.T) {
	t.Parallel()
	for range 2 {
		end := askFullSpeed()
		if end == nil {
			t.Fatal("macOS gave nothing to end the work with, so it was not told")
		}
		end()
	}
}

// What the app worked on the fast cores is part of what it worked.
func TestTheMacSaysWhatRanOnTheFastCores(t *testing.T) {
	t.Parallel()
	fast := fastCPU()
	if all := ownUse().cpu; fast < 0 || fast > all {
		t.Errorf("%.1f ms of %.1f ms ran on the fast cores", fast, all)
	}
}
