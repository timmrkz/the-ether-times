package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"

	"ethertimes/engine"
	"ethertimes/engine/trace"
	"ethertimes/internal/lab"
	"ethertimes/internal/lab/memory"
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
	// Live is how the memories of the case running learn, or of the case a
	// run was stopped in, null while there is none.
	Live *memory.Live `json:"live"`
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
		st.Seconds += (len(t.Cases) - len(came)) * t.Seconds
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
	// A run that was stopped shows its curves as they were last kept.
	l.state = l.view(Laboratory{Live: kept.Running}, kept)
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
		l.state = l.view(Laboratory{Error: why}, l.kept)
		l.cancel = nil
		l.unlockTell()
	}()
	if on.Close != nil {
		defer on.Close()
	}
	turn := on.Turn
	on.Turn = func(ctx context.Context) (func(), error) {
		l.waits(true)
		defer l.waits(false)
		return turn(ctx)
	}
	// The curves are told about once a second, since a memory tells each
	// point it draws.
	// The time left comes from how fast the memories pour, so it is right
	// on this Mac and not a guess made in the cloud.
	var told time.Time
	began := time.Now()
	on.Live = func(v memory.Live) {
		if now := time.Now(); now.Sub(told) >= time.Second || allDone(v) {
			told = now
			l.mu.Lock()
			l.state.Live = &v
			if left, ok := leftOf(v, now.Sub(began)); ok {
				l.state.Seconds = left
			}
			l.unlockTell()
		}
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

// leftOf is how many seconds the memories of v still take, had they poured
// for so long, once they poured enough to tell.
func leftOf(v memory.Live, so time.Duration) (int, bool) {
	texts, of := 0, 0
	for _, c := range v.Curves {
		texts, of = texts+c.Texts, of+c.Of
	}
	if of == 0 || texts*100 < of {
		return 0, false
	}
	return int(so.Seconds() * float64(of-texts) / float64(texts)), true
}

// allDone says whether every memory of v is judged.
func allDone(v memory.Live) bool {
	for _, c := range v.Curves {
		if !c.Done {
			return false
		}
	}
	return true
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
	texts := memory.Library{Files: afero.NewOsFs(), Client: sources.PublicClient(textsWait)}
	if caches := cachesDir(); caches != "" {
		texts.Dir = filepath.Join(caches, "The Ether Times", "texts")
	}
	embed, stop := e.Asking()
	return &lab.Lab{
		Store: s.store.data, Build: runningVersion(), Model: e.Model,
		Embed: embed, Close: stop, Texts: texts,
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
