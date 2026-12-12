package main

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/discover"
	istore "ethertimes/internal/store"
)

// SourceFinding is Find sources as Sources shows it on Suggested: whether a run
// goes, what it is doing and how far it came, and how the last one
// ended. A run starts only when Find sources is pressed, never after a
// collection, as the app starts or on a timer, as Tim asked on 12
// December 2026, see docs/decisions/2026-12-12-finding-sources-on-demand.md.
type SourceFinding struct {
	Running bool `json:"running"`
	// Stopping is a run asked to stop that has not yet.
	Stopping bool `json:"stopping"`
	// Step is what the run is doing, see discover.Step, with Done of
	// Total done in it, 0 of 0 while it is not known yet.
	Step  discover.Step `json:"step"`
	Done  int           `json:"done"`
	Total int           `json:"total"`
	// Last is how the last run ended, null before the first.
	Last *SourceFindingEnd `json:"last"`
}

// SourceFindingEnd is how one run of Find sources ended: what the store keeps
// of it, and why it failed, which only this run of the app knows.
type SourceFindingEnd struct {
	istore.FindEnd
	Error string `json:"error"`
}

// finding runs one search for new sources at a time and says how it
// goes. It runs beside a collection and the work on the stories: a draft
// asked for on Today never waits for it, and never stops it.
type finding struct {
	mu     sync.Mutex
	state  SourceFinding
	cancel context.CancelFunc
	// told is told the state each time it changes.
	told func(SourceFinding)
	// finder finds the sources, discover.Finder in the app.
	finder interface {
		Find(context.Context, func(discover.Progress)) (discover.Result, error)
	}
	// runs counts the runs going, so a test hears when one is done.
	runs sync.WaitGroup
}

// start begins a run unless one goes, and says the state at once, so
// Find sources shows it in the frame it was pressed in.
func (f *finding) start() SourceFinding {
	f.mu.Lock()
	if f.state.Running || f.finder == nil {
		st := f.state
		f.mu.Unlock()
		return st
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	f.state = SourceFinding{Running: true, Last: f.state.Last}
	st := f.state
	f.runs.Add(1)
	f.mu.Unlock()
	f.tell(st)
	go f.run(ctx, cancel)
	return st
}

// run is one search, behind a recover: a run that panics ends with its
// reason, and the app carries on.
func (f *finding) run(ctx context.Context, cancel context.CancelFunc) {
	started := time.Now()
	end := SourceFindingEnd{}
	defer f.runs.Done()
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "sources").Str("stack", string(debug.Stack())).Msgf("finding sources stopped unexpectedly: %v", v)
			end.Error = fmt.Sprintf("Finding sources stopped unexpectedly: %v", v)
		}
		cancel()
		if end.At.IsZero() {
			end.At = time.Now()
		}
		f.mu.Lock()
		f.state = SourceFinding{Last: &end}
		f.cancel = nil
		st := f.state
		f.mu.Unlock()
		f.tell(st)
	}()
	theLog.line(zerolog.InfoLevel, "sources").Msg("finding sources starts")
	res, err := f.finder.Find(ctx, func(p discover.Progress) {
		f.mu.Lock()
		f.state.Step, f.state.Done, f.state.Total = p.Step, p.Done, p.Total
		st := f.state
		f.mu.Unlock()
		f.tell(st)
	})
	end.At, end.Suggested, end.Stopped = time.Now(), len(res.Suggested), ctx.Err() != nil
	for _, src := range res.Suggested {
		theLog.line(zerolog.InfoLevel, "sources").Int64("source", src.ID).Str("kind", string(src.Kind)).Str("address", src.Address).
			Str("why", src.Why).Msg("a source was suggested")
	}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("new sources could not be found")
		end.Error = "New sources could not be found. " + err.Error()
	}
	theLog.line(zerolog.InfoLevel, "sources").Int("suggested", len(res.Suggested)).Int("asked", res.Asked).
		Int("unread", res.Unread).Bool("stopped", end.Stopped).Int64("ms", time.Since(started).Milliseconds()).Msg("finding sources ended")
}

// stop asks the running search to stop. What it found is kept.
func (f *finding) stop() SourceFinding {
	f.mu.Lock()
	if f.state.Running && f.cancel != nil {
		f.state.Stopping = true
		f.cancel()
	}
	st := f.state
	f.mu.Unlock()
	f.tell(st)
	return st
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

func (f *finding) now() SourceFinding {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

func (f *finding) tell(st SourceFinding) {
	if f.told != nil {
		f.told(st)
	}
}

// FindSources starts looking for new sources, unless a search runs, and
// says how it stands.
func (s *EtherTimes) FindSources() SourceFinding { return s.finding.start() }

// StopFinding stops the running search for sources. What it found is
// kept.
func (s *EtherTimes) StopFinding() SourceFinding { return s.finding.stop() }

// SourceFinding says whether a search for sources runs, how far it came
// and how the last one ended.
func (s *EtherTimes) SourceFinding() SourceFinding { return s.finding.now() }
