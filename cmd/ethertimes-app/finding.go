package main

import (
	"context"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine/trace"
	"ethertimes/internal/discover"
	istore "ethertimes/internal/store"
)

// SourceFinding is Find as Sources shows it on Suggested: whether a run
// goes, what it is doing and how far it came, and how the last one
// ended. A run starts when Find is pressed, and a smaller one by
// itself after each collection, as Tim chose on 21 December 2026, never
// as the app starts or on a timer, see
// docs/decisions/2026-12-21-the-field-mapped.md.
type SourceFinding struct {
	Running bool `json:"running"`
	// Stopping is a run asked to stop that has not yet.
	Stopping bool `json:"stopping"`
	// After is a run the app started after a collection, a batch. Sources
	// shows it as one the user pressed, as they asked on 29 December 2026.
	After bool `json:"after,omitempty"`
	// Waiting is a batch that waits for its turn behind the research of the
	// stories, while no run goes, see after.
	Waiting bool `json:"waiting,omitempty"`
	// Step is what the run is doing, see discover.Step, with Done of
	// Total done in it, 0 of 0 while it is not known yet.
	Step  discover.Step `json:"step"`
	Done  int           `json:"done"`
	Total int           `json:"total"`
	// Last is how the last run ended, null before the first.
	Last *SourceFindingEnd `json:"last"`
}

// SourceFindingEnd is how one run of Find ended: what the store keeps
// of it, and why it failed, which only this run of the app knows.
type SourceFindingEnd struct {
	istore.FindEnd
	Error string `json:"error"`
}

// finding runs one search for new sources at a time and says how it
// goes. It runs beside a collection and the work on the stories, and
// never stops them. With the language model there it asks the one
// llama-server Today asks, so a press may hold one of its slots while a
// draft asked for on Today waits, see
// docs/decisions/2026-12-13-the-model-in-find-sources.md. The batch
// after a collection asks in the line of the app's own research, a
// question a turn, see discover.Finder.Behind.
type finding struct {
	runner[SourceFinding]
	// finder finds the sources, discover.Finder in the app.
	finder interface {
		Find(context.Context, func(discover.Progress)) (discover.Result, error)
	}
	// batch is the run after a collection, a few searches only,
	// discover.Finder.AfterCollect in the app. Nil runs none.
	batch func(context.Context, func(discover.Progress)) (discover.Result, error)
	// line gives the batch its turn behind the research of the stories,
	// see turn.takeBehind, before it begins at all: begun before, it said
	// Finding for the 21 minutes six stories took, on 26 December 2026,
	// and a press of Find only stopped it. Nil begins at once.
	line func(context.Context) (func(), error)
	// waiting ends the wait of a batch for its turn, nil when none waits,
	// under mu.
	waiting context.CancelFunc
	// running is closed once the run going has ended and written what it
	// found, nil when none runs, under mu, see ended.
	running chan struct{}
	// closed is set by Quit, see close: no run starts after it.
	closed bool
}

// close stops the run going for good, on the way out: a press after it
// starts nothing, so ended waits only for the run it stopped, never for
// one pressed for while the app quits.
func (f *finding) close() {
	f.mu.Lock()
	f.closed = true
	f.waitNoMore()
	f.mu.Unlock()
	f.stop()
}

// ended waits until the run going, if one does, has ended and written
// the sources it found, which it does soon after a stop: the app quitting
// in the middle of a run would lose them, and leave a site Exa named
// unasked for good, issue 304.
func (f *finding) ended() {
	f.mu.Lock()
	running := f.running
	f.mu.Unlock()
	if running != nil {
		<-running
	}
}

func (f SourceFinding) running() bool { return f.Running }

func (f SourceFinding) stopping() SourceFinding {
	f.Stopping = true
	return f
}

// start begins a run unless one goes, and says the state at once, so
// Find shows it in the frame it was pressed in.
func (f *finding) start() SourceFinding {
	if f.finder == nil {
		return f.now()
	}
	// Continue after a batch stopped by hand carries on the batch.
	if last := f.now().Last; last != nil && last.Stopped && last.After && f.batch != nil {
		return f.begin(f.batch, true, true)
	}
	return f.begin(f.finder.Find, false, true)
}

// after begins the batch a collection ends with once its turn comes,
// unless a run goes: one the user pressed is never stopped for it, and
// covers it, also while the batch still waits. One batch waits at a time,
// and works from the stories as they are when it begins, so a later
// collection needs none of its own.
func (f *finding) after() {
	if f.batch == nil {
		return
	}
	if f.line == nil {
		f.begin(f.batch, true, false)
		return
	}
	f.mu.Lock()
	if f.state.Running || f.closed || f.waiting != nil {
		f.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.waiting = cancel
	f.state.Waiting = true
	f.runs.Add(1)
	f.unlockTell()
	theLog.line(zerolog.InfoLevel, "sources").Msg("finding sources after a collection waits for its turn behind the research")
	go func() {
		defer f.runs.Done()
		defer func() {
			if v := recover(); v != nil {
				theLog.line(zerolog.ErrorLevel, "sources").Str("stack", string(debug.Stack())).Msgf("the wait of finding sources stopped unexpectedly: %v", v)
				f.mu.Lock()
				// Its own wait, never that of a collection since.
				if ctx.Err() == nil {
					f.waitNoMore()
				}
				f.unlockTell()
			}
		}()
		give, err := f.line(ctx)
		if err == nil {
			// Each question takes a turn of its own, see
			// discover.Finder.Behind.
			give()
		}
		f.mu.Lock()
		off := ctx.Err() != nil
		if !off {
			f.waitNoMore()
		}
		if err != nil {
			f.unlockTell()
		} else {
			// The run says itself next, with no moment at rest between.
			f.mu.Unlock()
		}
		if off || err != nil {
			theLog.line(zerolog.InfoLevel, "sources").Msg("finding sources after a collection waits no more: Find was pressed, or the app quits")
			return
		}
		f.begin(f.batch, true, false)
	}()
}

// waitNoMore ends the wait of a batch for its turn, if one waits. mu is
// held.
func (f *finding) waitNoMore() {
	if f.waiting != nil {
		f.waiting()
		f.waiting = nil
		f.state.Waiting = false
	}
}

func (f *finding) begin(find func(context.Context, func(discover.Progress)) (discover.Result, error), after, pressed bool) SourceFinding {
	f.mu.Lock()
	if f.state.Running || f.closed {
		st := f.state
		f.mu.Unlock()
		return st
	}
	f.waitNoMore()
	running := make(chan struct{})
	f.running = running
	return f.launch(SourceFinding{Running: true, After: after, Last: f.state.Last}, func(ctx context.Context, cancel context.CancelFunc) {
		defer close(running)
		f.run(ctx, cancel, find, after, pressed)
	})
}

// run is one search, behind a recover: a run that panics ends with its
// reason, and the app carries on.
func (f *finding) run(ctx context.Context, cancel context.CancelFunc, find func(context.Context, func(discover.Progress)) (discover.Result, error), after, pressed bool) {
	started := time.Now()
	end := SourceFindingEnd{}
	ctx, timing := startTimed(ctx, jobFindSources, pressed, trace.Yes("after", after))
	defer f.runs.Done()
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "sources").Str("stack", string(debug.Stack())).Msgf("finding sources stopped unexpectedly: %v", v)
			end.Error = fmt.Sprintf("Finding sources stopped unexpectedly: %v", v)
		}
		// Before cancel, which would make it look stopped.
		timing.End(failedWith(end.Error))
		cancel()
		if end.At.IsZero() {
			end.At = time.Now()
		}
		f.mu.Lock()
		f.state = SourceFinding{Last: &end}
		f.cancel = nil
		f.running = nil
		f.unlockTell()
	}()
	theLog.line(zerolog.InfoLevel, "sources").Bool("after", after).Msg("finding sources starts")
	res, err := find(ctx, func(p discover.Progress) {
		f.mu.Lock()
		f.state.Step, f.state.Done, f.state.Total = p.Step, p.Done, p.Total
		f.unlockTell()
	})
	if res.End != nil {
		end.FindEnd = *res.End
	} else {
		end.At, end.Suggested, end.Spent, end.Stopped, end.After = time.Now(), len(res.Suggested), res.Spent, ctx.Err() != nil, after
	}
	for i, by := range res.Failed {
		theLog.line(zerolog.WarnLevel, "sources").Str("by", by).Err(res.Errors[i]).Msg("asking for new sources failed")
	}
	// Where each trail went, page by page: addresses only, as a source
	// suggested is logged, never what a page says.
	for _, t := range res.Trail {
		line := theLog.line(zerolog.InfoLevel, "sources").Str("page", t.Link).Int("step", t.Step).Int("offered", t.Offered).Strs("cited", t.Cited).Str("verdict", string(t.Verdict))
		if t.Elsewhere {
			line = line.Bool("elsewhere", true)
		}
		if t.Failed != "" {
			line = line.Str("failed", t.Failed)
		}
		line.Msg("a trail page was read")
	}
	for _, src := range res.Suggested {
		line := theLog.line(zerolog.InfoLevel, "sources").Int64("source", src.ID).Str("kind", string(src.Kind)).Str("by", src.By)
		// A source found in a note says where the note linked and the
		// story it is on, which stay out of the log, like the note.
		if src.By != discover.ByNote {
			line = line.Str("address", src.Address).Str("why", src.Why)
		}
		line.Msg("a source was suggested")
	}
	// What the run read and left out, with the tests it failed, so a
	// report shows whether the tests leave out a good source. A source
	// found in a note keeps where the note linked out of the log.
	for _, l := range res.LeftOut {
		line := theLog.line(zerolog.InfoLevel, "sources").Str("kind", string(l.Source.Kind)).Str("by", l.Source.By).Strs("failed", l.Failed)
		if l.Source.By != discover.ByNote {
			line = line.Str("address", l.Source.Address)
		}
		line.Msg("a source was left out")
	}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("new sources could not be found")
		end.Error = "New sources could not be found. " + err.Error()
	}
	theLog.line(zerolog.InfoLevel, "sources").Int("suggested", len(res.Suggested)).Int("asked", res.Asked).
		Int("unread", res.Unread).Int("trail_pages", res.TrailPages).Bool("after", after).Bool("stopped", end.Stopped).Int64("ms", time.Since(started).Milliseconds()).Msg("finding sources ended")
}

// atStart is the search as the app starts: how the last one ended, kept
// from before the restart, and nothing more.
func (f *finding) atStart(st *istore.Store) {
	var last *istore.FindEnd
	st.Read(func(d *istore.Data) { last = d.Found })
	if last == nil {
		return
	}
	f.mu.Lock()
	f.state.Last = &SourceFindingEnd{FindEnd: *last}
	f.mu.Unlock()
}

// FindSources starts looking for new sources, unless a search runs, and
// says how it stands. None starts while something it needs is missing, see
// setup.go.
func (s *EtherTimes) FindSources() SourceFinding {
	if s.held() {
		return s.finding.now()
	}
	return s.finding.start()
}

// StopFinding stops the running search for sources. What it found is
// kept.
func (s *EtherTimes) StopFinding() SourceFinding { return s.finding.stop() }

// SourceFinding says whether a search for sources runs, how far it came
// and how the last one ended.
func (s *EtherTimes) SourceFinding() SourceFinding { return s.finding.now() }
