package lab

import "context"

// Tests are the tests of this build, in the order they run. The pull request
// that asks a question adds its test here, and the one that builds the answer
// takes it out.
var Tests = []Test{emptyWindow}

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
