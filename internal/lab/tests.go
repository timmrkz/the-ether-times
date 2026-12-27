package lab

import (
	"context"
	"time"
)

// Tests are the tests of this build, in the order they run. The pull request
// that asks a question adds its test here, and the one that builds the answer
// takes it out.
var Tests = []Test{slowStarts, emptyWindow}

// emptyWindow asks why the first drawing of the app's window sometimes takes
// one to two seconds, which the user saw on 26 and 27 December 2026. Both slow
// starts came long after the start before, so the first case is the slow one
// where the app was open for an hour, and the second is what it is measured
// against. It also checks that the window is out of sight until then.
var emptyWindow = Test{
	Key:     "window",
	Tab:     "Empty window",
	Name:    "Why does the app's window sometimes stand empty?",
	Does:    "Opens a second window of the app twice and closes it again, and times every step until it is drawn. Best after the app was open for an hour. Your stories stay as they are.",
	Costs:   "Costs nothing.",
	Seconds: 10,
	Says:    Words{Told: "Came up drawn", Whole: "Seen empty"},
	Of:      "Window",
	Head:    "What it waited for",
	Means:   "Came up drawn is a window that was out of sight until its page was drawn, and whole after that. Seen empty is one that was not.",
	Cases:   []Case{{No: 1, Name: "The first window"}, {No: 2, Name: "Another right after it"}},
	Try: func(ctx context.Context, l *Lab, _ Asked) (Outcome, error) {
		d, err := l.Window(ctx)
		o := Outcome{Came: Whole, Said: d.Said, Trace: d.Trace}
		if d.Hidden {
			o.Came = Told
		}
		return o, err
	},
}

// slowStarts asks what held the first drawing up in the two slow starts of 27
// December 2026, which stood empty for 1.6 and 2.0 seconds. macOS keeps what
// every program wrote down for some days, WebKit's own steps included, so the
// starts themselves are read, beside the fast one that came 8 seconds after the
// second. Each is read from its program being started until just after it was
// drawn, see maclog.go.
var slowStarts = Test{
	Key:     "slowstarts",
	Tab:     "Slow starts",
	Name:    "What held up the two slow starts of 27 December?",
	Does:    "Reads what macOS wrote down of the app and its web view in the seconds of three starts, two slow ones and a fast one. Nothing is opened, and your stories stay as they are.",
	Costs:   "Costs nothing.",
	Seconds: 20,
	Says:    Words{Told: "Found", Whole: "Nothing kept"},
	Of:      "Start",
	Head:    "What macOS wrote down",
	Means:   "Found is a start macOS still has lines of, and a report carries them. Nothing kept is one it has let go of.",
	Cases: []Case{
		{No: 1, Name: "Slow, 27 December at 16:59", From: on27December(15, 59, 39, 300), To: on27December(15, 59, 42, 300)},
		{No: 2, Name: "Slow, 27 December at 18:12", From: on27December(17, 12, 41, 0), To: on27December(17, 12, 44, 500)},
		{No: 3, Name: "Fast, 8 seconds after it", From: on27December(17, 12, 48, 700), To: on27December(17, 12, 50, 200)},
	},
	Try: func(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
		p, err := l.Past(ctx, a.Case.From, a.Case.To)
		o := Outcome{Came: Whole, Said: p.Said, Trace: p.Trace}
		if len(p.Trace) > 0 {
			o.Came = Told
		}
		return o, err
	},
}

// on27December is a moment of that day, in UTC, an hour behind Berlin.
func on27December(hour, minute, second, ms int) time.Time {
	return time.Date(2026, time.December, 27, hour, minute, second, ms*int(time.Millisecond), time.UTC)
}
