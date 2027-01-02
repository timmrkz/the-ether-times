package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"

	"ethertimes/engine"
	"ethertimes/engine/trace"
	"ethertimes/internal/lab"
	"ethertimes/internal/lab/spaces"
	"ethertimes/internal/sources"
)

// Laboratory is the page of the same name: the tests of this build, what came
// of each, and the run going. The page is in the app only while a build has
// tests, see internal/lab.
type Laboratory struct {
	Tests    []LabTest `json:"tests"`
	Running  bool      `json:"running"`
	Stopping bool      `json:"stopping"`
	// Waiting is a run whose next case waits behind research.
	Waiting bool `json:"waiting"`
	// Done of Total cases are tried, and Seconds is about how long the rest
	// takes, or a new run once the last one ended.
	Done    int `json:"done"`
	Total   int `json:"total"`
	Seconds int `json:"seconds"`
	// Ended is when the last run ended, null before it did.
	Ended *time.Time `json:"ended"`
	// Error is why the last run did not go on.
	Error string `json:"error"`
	// Lines are how the cases of the run are doing as they run, kept until
	// the next run starts.
	Lines []LabLine `json:"lines"`
	// poured is how many texts the lines of test held together at the times
	// the last points came, for how fast they come now.
	poured []poured
}

type poured struct {
	test  string
	at    time.Time
	texts int
}

// fastWithin is how far back how fast the lines come is measured: the last
// minutes alone, since a memory grows slower to pour as it grows.
const fastWithin = 2 * time.Minute

// LabLine is one line a test draws while it runs: its points, Y once X of Of
// were done.
type LabLine struct {
	Test string    `json:"test"`
	Line string    `json:"line"`
	Of   int       `json:"of"`
	X    []int     `json:"x"`
	Y    []float64 `json:"y"`
	// done of whole steps of its work are done, for how long the rest takes.
	done, whole int
}

// drew adds p, which came at at, to the line it belongs to.
func (l Laboratory) drew(p lab.Point, at time.Time) Laboratory {
	lines := slices.Clone(l.Lines)
	i := slices.IndexFunc(lines, func(o LabLine) bool { return o.Test == p.Test && o.Line == p.Line })
	if i < 0 {
		lines = append(lines, LabLine{Test: p.Test, Line: p.Line})
		i = len(lines) - 1
	}
	line := lines[i]
	n := len(line.X)
	switch {
	case n > 0 && p.X == line.X[n-1] && p.Done > line.done:
		// Only how far the work has come, such as judging.
	case n > 0 && p.X <= line.X[n-1]:
		// A case goes on from the one before, so a point further back
		// starts the line anew.
		line.X, line.Y = []int{p.X}, []float64{p.Y}
	default:
		line.X, line.Y = append(slices.Clone(line.X), p.X), append(slices.Clone(line.Y), p.Y)
	}
	line.Of, line.done, line.whole = p.Of, p.Done, p.Whole
	if p.Whole == 0 {
		line.done, line.whole = p.X, p.Of
	}
	lines[i] = line
	l.Lines = lines
	sum := 0
	for _, o := range lines {
		if o.Test == p.Test && len(o.X) > 0 {
			sum += o.done
		}
	}
	// What another test or a line begun anew poured goes, and so does what
	// is older than fastWithin, but for the last of that, so what is
	// measured spans fastWithin once it can.
	kept := []poured{}
	for _, o := range l.poured {
		if o.test != p.Test || o.texts > sum {
			continue
		}
		if at.Sub(o.at) >= fastWithin {
			kept = kept[:0]
		}
		kept = append(kept, o)
	}
	l.poured = append(kept, poured{test: p.Test, at: at, texts: sum})
	return l
}

// left is how many seconds the lines of t still take at the speed they came
// lately, and false while that is not known yet.
func (l Laboratory) left(t lab.Test) (int, bool) {
	if t.Lines == 0 || len(l.poured) < 2 {
		return 0, false
	}
	first, last := l.poured[0], l.poured[len(l.poured)-1]
	took := last.at.Sub(first.at).Seconds()
	if first.test != t.Key || last.test != t.Key || took <= 0 || last.texts <= first.texts {
		return 0, false
	}
	// Lines that have not drawn yet have as much to do as the largest.
	whole, drawn := 0, 0
	for _, o := range l.Lines {
		if o.Test == t.Key {
			whole, drawn = max(whole, o.whole), drawn+1
		}
	}
	rest := max(0, whole*max(t.Lines-drawn, 0))
	for _, o := range l.Lines {
		if o.Test == t.Key {
			rest += max(0, o.whole-o.done)
		}
	}
	return int(float64(rest) * took / float64(last.texts-first.texts)), true
}

// LabTest is a test, how many cases it has and what came of those tried.
type LabTest struct {
	lab.Test
	Cases int           `json:"cases"`
	Came  []lab.Outcome `json:"came"`
}

func (l Laboratory) running() bool { return l.Running }

func (l Laboratory) stopping() Laboratory {
	l.Stopping = true
	return l
}

// filled is l with its tests a list, also before the last run was read, see
// atStart, since the window reads how many there are.
func (l Laboratory) filled() Laboratory {
	if l.Tests == nil {
		l.Tests = []LabTest{}
	}
	if l.Lines == nil {
		l.Lines = []LabLine{}
	}
	return l
}

// laboratory runs the tests, one run at a time, beside everything else and
// behind research, see lab.Lab.Turn.
type laboratory struct {
	runner[Laboratory]
	tests []lab.Test
	// make is the Lab of a run, or why there can be none yet.
	make func() (*lab.Lab, error)
	// kept is the last run, under mu.
	kept lab.Kept
}

// view is what the page shows of kept, with the rest of st as it is.
func (l *laboratory) view(st Laboratory, kept lab.Kept) Laboratory {
	st.Tests, st.Done, st.Total, st.Seconds, st.Ended = []LabTest{}, 0, 0, 0, nil
	all := 0
	for _, t := range l.tests {
		came := append([]lab.Outcome{}, kept.Came[t.Key]...)
		st.Tests = append(st.Tests, LabTest{Test: t, Cases: len(t.Cases), Came: came})
		st.Total += len(t.Cases)
		st.Done += len(came)
		if left, ok := st.left(t); ok && st.Running && len(came) < len(t.Cases) {
			st.Seconds += left
		} else {
			st.Seconds += (len(t.Cases) - len(came)) * t.Seconds
		}
		all += len(t.Cases) * t.Seconds
	}
	if !kept.Ended.IsZero() {
		st.Ended = &kept.Ended
	}
	// With every case tried, the next press runs them all anew.
	if st.Seconds == 0 && !st.Running {
		st.Seconds = all
	}
	return st
}

// atStart shows the last run as the app starts, and starts nothing.
func (l *laboratory) atStart(kept lab.Kept) {
	l.mu.Lock()
	l.kept = kept
	l.state = l.view(Laboratory{}, kept)
	l.mu.Unlock()
}

// start runs the tests, or goes on with a run that was stopped, unless one
// goes.
func (l *laboratory) start() Laboratory {
	l.mu.Lock()
	if l.state.Running || len(l.tests) == 0 || l.make == nil {
		st := l.state
		l.mu.Unlock()
		return st
	}
	on, err := l.make()
	if err != nil {
		l.state.Error = err.Error()
		st := l.state
		l.unlockTell()
		return st
	}
	from := l.kept.Next(l.tests)
	return l.launch(l.view(Laboratory{Running: true}, from), func(ctx context.Context, cancel context.CancelFunc) {
		l.run(ctx, cancel, on, from)
	})
}

// run is one run, behind a recover.
func (l *laboratory) run(ctx context.Context, cancel context.CancelFunc, on *lab.Lab, from lab.Kept) {
	defer l.runs.Done()
	ctx, timing := startTimed(ctx, jobLaboratory, true, trace.Int("left", from.Left(l.tests)))
	why := ""
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "laboratory").Str("stack", string(debug.Stack())).Msgf("the tests stopped unexpectedly: %v", v)
			why = fmt.Sprintf("The tests stopped unexpectedly: %v", v)
		}
		timing.End(failedWith(why))
		cancel()
		l.mu.Lock()
		l.state = l.view(Laboratory{Error: why, Lines: l.state.Lines}, l.kept)
		l.cancel = nil
		l.unlockTell()
	}()
	if on.Close != nil {
		defer on.Close()
	}
	on.Watch = func(p lab.Point) {
		l.mu.Lock()
		l.state = l.view(l.state.drew(p, time.Now()), l.kept) //nolint:forbidigo // how fast the lines come is measured on the real clock
		l.unlockTell()
	}
	turn := on.Turn
	on.Turn = func(ctx context.Context) (func(), error) {
		l.waits(true)
		defer l.waits(false)
		return turn(ctx)
	}
	theLog.line(zerolog.InfoLevel, "laboratory").Int("left", from.Left(l.tests)).Msg("the tests start")
	err := on.Run(engine.Behind(ctx), l.tests, from, func(k lab.Kept) {
		l.mu.Lock()
		l.kept = k
		l.state = l.view(l.state, k)
		l.unlockTell()
	})
	if err != nil && ctx.Err() == nil {
		theLog.line(zerolog.ErrorLevel, "laboratory").Err(err).Msg("the tests failed")
		why = "The tests failed. " + err.Error()
	}
	theLog.line(zerolog.InfoLevel, "laboratory").Bool("stopped", ctx.Err() != nil).Msg("the tests ended")
}

func (l *laboratory) waits(on bool) {
	l.mu.Lock()
	l.state.Waiting = on
	l.unlockTell()
}

// textsWait is how long one text to learn from may take to fetch, 9 MB.
const textsWait = 5 * time.Minute

// newLab is the app's own parts for a run: its models, and the folder of the
// Mac's caches where the texts to learn from stay, whatever build runs.
func (s *EtherTimes) newLab() (*lab.Lab, error) {
	if blocks := s.lookAtSetup().blocks(); len(blocks) > 0 {
		return nil, errors.New("Set this up in Settings first: " + strings.Join(blocks, ", ") + ".") //nolint:staticcheck // shown as it is.
	}
	e := s.editor()
	if e.Model == nil {
		return nil, errors.New("The tests need the language model, which Settings fetches.") //nolint:staticcheck // shown as it is.
	}
	texts := spaces.Library{Files: afero.NewOsFs(), Client: sources.PublicClient(textsWait)}
	if caches := cachesDir(); caches != "" {
		texts.Dir = filepath.Join(caches, "The Ether Times", "texts")
	}
	learned := spaces.Shelf{Files: afero.NewOsFs()}
	if caches := cachesDir(); caches != "" {
		learned.Dir = filepath.Join(caches, "The Ether Times", "learned")
	}
	embed, stop := e.Asking()
	return &lab.Lab{
		Store: s.store.data, Build: runningVersion(), Model: e.Model,
		Embed: embed, Close: stop, Texts: texts, Learned: learned,
		Turn: func(ctx context.Context) (func(), error) {
			return s.researchTurn.takeBehind(ctx, func(int) {})
		},
	}, nil
}

// Laboratory says which tests this build has, what came of them and whether
// they run.
func (s *EtherTimes) Laboratory() Laboratory { return s.laboratory.now().filled() }

// StartLaboratory runs the tests, or goes on with a run that was stopped.
func (s *EtherTimes) StartLaboratory() Laboratory { return s.laboratory.start().filled() }

// StopLaboratory stops the run going. What came of the cases tried is kept.
func (s *EtherTimes) StopLaboratory() Laboratory { return s.laboratory.stop().filled() }
