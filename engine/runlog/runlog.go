// Package runlog is the log of a run: timestamped lines in the terminal,
// a progress line, steps that say how long they took, and every line and
// every progress as an event for the app, through one Sink. It knows
// nothing of the engine above it, see docs/ARCHITECTURE.md.
package runlog

import (
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/num"
	"ethertimes/engine/runes"
)

// Log writes timestamped output. Every line carries wall clock and elapsed
// time, so a stalled step is obvious and a slow one can be measured after the
// fact.
type Log struct {
	mu           sync.Mutex
	out          io.Writer
	tty          bool
	colour       bool
	verbose      bool
	t0           time.Time
	progressOpen bool

	sinkMu  sync.Mutex
	sink    Sink
	busy    bool
	stageMu sync.Mutex
	stages  []string
}

// New makes a logger writing to w. Colour is only used when w is a
// terminal and the environment does not ask for plain output.
func New(w io.Writer, colour, verbose bool) *Log {
	tty := isTerminal(w)
	return &Log{
		out: w,
		tty: tty,
		colour: colour && tty &&
			os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb",
		verbose: verbose,
		t0:      time.Now(),
	}
}

// Verbose reports whether detail lines are shown.
func (l *Log) Verbose() bool { return l.verbose }

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func (l *Log) c(code, text string) string {
	if !l.colour {
		return text
	}
	return "\033[" + code + "m" + text + "\033[0m"
}

func (l *Log) stamp() string {
	return l.c("2", fmt.Sprintf("%s %6.1fs", time.Now().Format("15:04:05"),
		time.Since(l.t0).Seconds()))
}

func (l *Log) emit(kind EventKind, marker, text, colour string, tinted bool) {
	l.mu.Lock()
	shown := text
	if tinted {
		shown = l.c(colour, text)
	}
	l.clearProgressLocked()
	fmt.Fprintf(l.out, "%s  %s %s\n", l.stamp(), l.c(colour, marker), shown)
	l.mu.Unlock()
	l.send(Event{Kind: kind, Text: text, Fraction: Unknown, Remaining: Unknown})
}

// Info is an ordinary line.
func (l *Log) Info(format string, a ...any) {
	l.emit(EventInfo, "·", runes.Format(format, a...), "0", false)
}

// OK marks something that finished well.
func (l *Log) OK(format string, a ...any) {
	l.emit(EventOK, "+", runes.Format(format, a...), "32", false)
}

// Warn is something the operator should read.
func (l *Log) Warn(format string, a ...any) {
	l.emit(EventWarn, "!", runes.Format(format, a...), "33", true)
}

// Error is a failure.
func (l *Log) Error(format string, a ...any) {
	l.emit(EventError, "x", runes.Format(format, a...), "31", true)
}

// Detail is only shown with --verbose. Use it for anything you would want in
// a bug report but not in the normal run. A sink gets it either way.
func (l *Log) Detail(format string, a ...any) {
	text := runes.Format(format, a...)
	if !l.verbose {
		l.send(Event{Kind: EventDetail, Text: text, Fraction: Unknown, Remaining: Unknown})
		return
	}
	l.emit(EventDetail, " ", text, "2", true)
}

// Progress writes a single line that rewrites itself, so a long step visibly
// ticks. Use it where the share done is not known.
func (l *Log) Progress(text string) {
	l.showProgress(text)
	l.send(Event{Kind: EventProgress, Text: text, Fraction: Unknown, Remaining: Unknown})
}

// ProgressOf reports how far a task is, as a share from 0 to 1 and the
// seconds left. Either may be Unknown. The terminal shows a bar.
func (l *Log) ProgressOf(label string, fraction, remaining float64) {
	// math.Min and math.Max hand a NaN straight back, so a share that is
	// not a number has to be caught before it is held to 0 and 1.
	fraction = sane(fraction)
	if fraction != Unknown {
		fraction = math.Max(0, math.Min(1, fraction))
	}
	remaining = sane(remaining)
	text := label
	if fraction != Unknown {
		bar := strings.Repeat("#", int(fraction*24))
		text = fmt.Sprintf("%s [%-24s] %3.0f%%", label, bar, fraction*100)
		if remaining != Unknown {
			text += fmt.Sprintf("  %4.0fs left", remaining)
		}
	}
	l.showProgress(text)
	l.send(Event{Kind: EventProgress, Text: label, Fraction: num.RoundTo(fraction, 4),
		Remaining: num.RoundTo(remaining, 1)})
}

func (l *Log) showProgress(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.tty {
		return
	}
	fmt.Fprintf(l.out, "\r\033[K%s    %s", l.stamp(), text)
	l.progressOpen = true
}

// ClearProgress removes a progress line if one is showing. A sink is told
// that nothing is in progress any more.
func (l *Log) ClearProgress() {
	l.mu.Lock()
	l.clearProgressLocked()
	l.mu.Unlock()
	l.send(Event{Kind: EventIdle, Fraction: Unknown, Remaining: Unknown})
}

func (l *Log) clearProgressLocked() {
	if l.progressOpen && l.tty {
		fmt.Fprint(l.out, "\r\033[K")
	}
	l.progressOpen = false
}

// Step announces a named stage, runs it, and reports how long it took or that
// it failed. Events sent while it runs carry its name as their stage.
func (l *Log) Step(name string, fn func() error) error {
	l.writeLine(">", l.c("36;1", name), "36;1")
	l.send(Event{Kind: EventStepStart, Stage: name, Text: name,
		Fraction: Unknown, Remaining: Unknown})
	l.pushStage(name)
	start := time.Now()
	err := fn()
	l.popStage()
	took := num.RoundTo(time.Since(start).Seconds(), 3)
	if err != nil {
		l.writeLine("x", l.c("31", fmt.Sprintf("%s failed after %.1fs", name, took)), "31")
		l.send(Event{Kind: EventStepFailed, Stage: name, Text: err.Error(),
			Duration: took, Fraction: Unknown, Remaining: Unknown})
		return err
	}
	l.writeLine("+", name+" "+l.c("2", fmt.Sprintf("(%.1fs)", took)), "32")
	// A step that is done has nothing more in progress.
	l.ClearProgress()
	l.send(Event{Kind: EventStepDone, Stage: name, Text: name,
		Duration: took, Fraction: 1, Remaining: 0})
	return nil
}

// writeLine writes to the terminal only, for lines whose event is sent
// separately.
func (l *Log) writeLine(marker, shown, colour string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clearProgressLocked()
	fmt.Fprintf(l.out, "%s  %s %s\n", l.stamp(), l.c(colour, marker), shown)
}
