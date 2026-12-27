package main

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// macLogStart is when the made up start of these tests began.
var macLogStart = time.Date(2026, time.December, 27, 15, 59, 39, 0, time.UTC)

func macLogLine(at, program, pid, message string) string {
	return `{"timestamp":"2026-12-27 16:59:` + at + `+0100","processImagePath":"` + program + `","processID":` + pid + `,"subsystem":"com.apple.WebKit","category":"ViewState","eventMessage":"` + message + `"}`
}

// A report carries the lines about the app in the order they came, the WebKit
// processes it names among them, and of the rest of the Mac neither a word nor
// the name of a program that is not Apple's.
func TestOnlyWhatTellsOfTheAppIsKeptOfTheMacsLog(t *testing.T) {
	t.Parallel()
	const web = "/System/Library/Frameworks/WebKit.framework/XPCServices/com.apple.WebKit.WebContent.xpc/com.apple.WebKit.WebContent"
	log := "[" + strings.Join([]string{
		macLogLine("38.900000", "/Applications/The Ether Times.app/ethertimes-app", "7", "before it"),
		macLogLine("40.500000", web, "71", "freezeLayerTree"),
		macLogLine("39.250000", "/Applications/The Ether Times.app/ethertimes-app", "7", `launched PID=71 for wails://x/y?z in /Users/somebody/Library`),
		macLogLine("39.300000", web, "717", "a page of Safari's"),
		macLogLine("39.400000", "/usr/libexec/runningboardd", "2", "com.ethertimes.app got it"),
		macLogLine("39.500000", "/usr/libexec/runningboardd", "2", "somebody else got it"),
		macLogLine("39.600000", "/Applications/Diary.app/Diary", "9", "ethertimes, my secret"),
		macLogLine("39.700000", "/System/x/MTLCompilerService", "11", "compiles"),
		macLogLine("43.000000", "/Applications/The Ether Times.app/ethertimes-app", "7", "after it"),
		`{"eventMessage":"no time"}`,
	}, ",\n") + "]"
	got, err := readMacLog(strings.NewReader(log), macLogStart, macLogStart.Add(3*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"0.250 app com.apple.WebKit:ViewState launched PID=71 for <address> in /Users/<user>/Library",
		"0.400 runningboardd com.apple.WebKit:ViewState com.ethertimes.app got it",
		"0.700 MTLCompilerService com.apple.WebKit:ViewState compiles",
		"1.500 com.apple.WebKit.WebContent com.apple.WebKit:ViewState freezeLayerTree",
		"beside it com.apple.WebKit.WebContent wrote 1 lines",
		"beside it runningboardd wrote 1 lines",
	}
	if !slices.Equal(got.Trace, want) {
		t.Errorf("kept %q, want %q", got.Trace, want)
	}
	if want := "1 lines of the app, 1 of WebKit's page, 0 of WebKit's drawing"; got.Said != want {
		t.Errorf("said %q, want %q", got.Said, want)
	}
}

// A Mac that has let go of the time says so, a log cut short is work that went
// wrong, and one with no line about the app is empty.
func TestAMacsLogThatHoldsNothing(t *testing.T) {
	t.Parallel()
	to := macLogStart.Add(3 * time.Second)
	if _, err := readMacLog(strings.NewReader(""), macLogStart, to); !errors.Is(err, errNoMacLog) {
		t.Errorf("no log gave %v", err)
	}
	if _, err := readMacLog(strings.NewReader(`[{"timestamp":`), macLogStart, to); err == nil || errors.Is(err, errNoMacLog) {
		t.Errorf("a log cut short gave %v", err)
	}
	if got, err := readMacLog(strings.NewReader(`[]`), macLogStart, to); err != nil || len(got.Trace) != 0 || got.Said != "" {
		t.Errorf("an empty log gave %+v, %v", got, err)
	}
}

// Whatever macOS prints, no line kept is longer or has a line break in it, and
// no more are kept than the report has room for.
func FuzzReadMacLog(f *testing.F) {
	f.Add([]byte("[" + macLogLine("39.250000", "/x/ethertimes-app", "7", `PID=71\nnext`) + "]"))
	f.Add([]byte(`[{"timestamp":"2026-12-27 16:59:39.250000+0100","processImagePath":"kernel","eventMessage":"ethertimes"}]`))
	f.Fuzz(func(t *testing.T, log []byte) {
		got, err := readMacLog(bytes.NewReader(log), macLogStart, macLogStart.Add(3*time.Second))
		if err != nil {
			return
		}
		if len(got.Trace) > macLogMost+21 {
			t.Errorf("%d lines are kept", len(got.Trace))
		}
		for _, l := range got.Trace {
			if strings.Contains(l, "\n") || utf8.RuneCountInString(l) > macLogLong {
				t.Errorf("a line is too long or holds a break: %q", l)
			}
		}
	})
}
