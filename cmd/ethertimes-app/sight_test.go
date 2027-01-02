package main

import (
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// A glance in Mission Control at an app covered for a minute is two lines
// in the log, out of sight and back after a minute, and macOS telling the
// window the same twice is one. An app that starts in sight says nothing,
// since it came back from nowhere. Coming back says what WebKit and the
// app's own process used while the app was away, and nothing it cannot
// know: a process it does not name, or one started again in between.
func TestTheLogSaysHowLongTheAppWasOutOfSight(t *testing.T) {
	start := time.Date(2026, 10, 25, 13, 47, 46, 0, time.UTC)
	unknown := cpuUse{web: -1, gpu: -1, app: -1, fast: -1}
	steps := []struct {
		visible bool
		after   time.Duration
		used    cpuUse
		said    bool
		back    bool
		away    time.Duration
		spent   cpuUse
	}{
		{true, 0, cpuUse{100, 50, 10, 9}, false, false, 0, unknown},
		{false, 2 * time.Second, cpuUse{1200, 300, 500, 400}, true, false, 0, unknown},
		{false, 3 * time.Second, cpuUse{1210, 301, 501, 401}, false, false, 0, unknown},
		{true, 72 * time.Second, cpuUse{1500, 340, 900, 650}, true, true, 70 * time.Second, cpuUse{300, 40, 400, 250}},
		{true, 73 * time.Second, cpuUse{1510, 341, 901, 651}, false, false, 0, unknown},
		{false, 74 * time.Second, cpuUse{1520, -1, 910, 660}, true, false, 0, unknown},
		{true, 75*time.Second + 354*time.Millisecond, cpuUse{1540, 400, 915, -1}, true, true, 1354 * time.Millisecond, cpuUse{20, -1, 5, -1}},
		{false, 80 * time.Second, cpuUse{1600, 410, -1, 670}, true, false, 0, unknown},
		{true, 90 * time.Second, cpuUse{40, 420, 950, 670}, true, true, 10 * time.Second, cpuUse{-1, 10, -1, 0}},
	}
	s := &sight{}
	for i, st := range steps {
		change, said := s.seen(st.visible, start.Add(st.after), st.used)
		if said != st.said {
			t.Fatalf("step %d, in sight %v: said %v, want %v", i, st.visible, said, st.said)
		}
		if said && (change.back != st.back || change.away != st.away || change.used != st.spent) {
			t.Errorf("step %d, in sight %v: said back %v after %s using %v, want back %v after %s using %v", i, st.visible, change.back, change.away, change.used, st.back, st.away, st.spent)
		}
	}
}

// The page kept drawn while the app is covered is said once in the log,
// and a WebKit without the setting is a warning, since a test build
// then tests nothing.
func TestTheLogSaysWhetherThePageStaysDrawnWhileCovered(t *testing.T) {
	cases := []struct {
		done  int
		level zerolog.Level
		says  string
	}{
		{drawingKept, zerolog.InfoLevel, "stays drawn while the app is covered"},
		{drawingNotDropped, zerolog.DebugLevel, "as this system's web view draws a covered window"},
		{drawingNoSetting, zerolog.WarnLevel, "no setting to keep it"},
		{drawingNoWebView, zerolog.WarnLevel, "no web view to set"},
	}
	for _, c := range cases {
		level, msg := drawingSaid(c.done)
		if level != c.level || !strings.Contains(msg, c.says) {
			t.Errorf("done %d said %s %q, want %s with %q", c.done, level, msg, c.level, c.says)
		}
	}
}

// The app's own process says what it has used: processor time that only
// grows, and the goroutines running, of which this test is one.
func TestTheAppSaysWhatItsOwnProcessUses(t *testing.T) {
	before := appNow()
	sum := 0
	for i := range 1_000_000 {
		sum += i
	}
	after := appNow()
	if before.CPUMs < 0 || after.CPUMs < before.CPUMs {
		t.Errorf("processor time went from %d ms to %d ms (sum %d)", before.CPUMs, after.CPUMs, sum)
	}
	if after.Goroutines < 1 {
		t.Errorf("%d goroutines, while this test runs in one", after.Goroutines)
	}
}
