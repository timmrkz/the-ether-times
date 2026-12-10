package main

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/collect"
	istore "ethertimes/internal/store"
)

// Collecting is the collection as Today and Sources show it: whether one
// runs, how far it came, and how the last one ended, see the spec's
// Collect. The app collects as it starts, unless it collected within the
// hour, and again each time Collect is pressed, and never on a timer.
type Collecting struct {
	Running bool `json:"running"`
	// Stopping is a collection asked to stop that has not yet.
	Stopping bool `json:"stopping"`
	Done     int  `json:"done"`
	Total    int  `json:"total"`
	Found    int  `json:"found"`
	// Last is how the last collection ended, null before the first.
	Last *CollectionEnd `json:"last"`
}

// CollectionEnd is how one collection ended.
type CollectionEnd struct {
	At      time.Time `json:"at"`
	Sources int       `json:"sources"`
	Found   int       `json:"found"`
	Failed  int       `json:"failed"`
	// Stopped is a collection stopped by hand, which kept what it read.
	Stopped bool `json:"stopped"`
	// Error is why it could not write what it read, empty when it could.
	Error string `json:"error"`
}

// collecting runs one collection at a time and says how it goes.
type collecting struct {
	mu     sync.Mutex
	state  Collecting
	cancel context.CancelFunc
	// told is told the state each time it changes.
	told func(Collecting)
	// collector is the collection of the app, made once in main.
	collector *collect.Collector
}

// start begins a collection unless one runs, and says the state at once,
// so the control that asked shows it in the frame it was pressed in.
func (c *collecting) start() Collecting {
	c.mu.Lock()
	if c.state.Running {
		st := c.state
		c.mu.Unlock()
		return st
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.state = Collecting{Running: true, Last: c.state.Last}
	st := c.state
	c.mu.Unlock()
	c.tell(st)
	go c.run(ctx, cancel)
	return st
}

// run is one collection, behind a recover: a collection that panics ends
// with its reason, and the app carries on.
func (c *collecting) run(ctx context.Context, cancel context.CancelFunc) {
	var end CollectionEnd
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "collect").Str("stack", string(debug.Stack())).Msgf("the collection stopped unexpectedly: %v", v)
			end.Error = fmt.Sprintf("The collection stopped unexpectedly: %v", v)
		}
		cancel()
		c.mu.Lock()
		end.At = time.Now()
		c.state = Collecting{Last: &end}
		st := c.state
		c.cancel = nil
		c.mu.Unlock()
		c.tell(st)
	}()
	started := time.Now()
	theLog.line(zerolog.InfoLevel, "collect").Msg("a collection starts")
	res, err := c.collector.Collect(ctx, func(p collect.Progress) {
		logRead(p.Last)
		c.mu.Lock()
		c.state.Done, c.state.Total, c.state.Found = p.Done, p.Total, p.Found
		st := c.state
		c.mu.Unlock()
		c.tell(st)
	})
	end = CollectionEnd{Sources: res.Sources, Found: res.Found, Failed: res.Failed, Stopped: res.Stopped}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "collect").Err(err).Msg("what was collected could not be written")
		end.Error = err.Error()
	}
	theLog.line(zerolog.InfoLevel, "collect").Int("sources", res.Sources).Int("found", res.Found).
		Int("failed", res.Failed).Bool("stopped", res.Stopped).Int64("ms", time.Since(started).Milliseconds()).
		Msg("the collection ended")
}

// logRead puts how one source's reading went in the log: which source,
// what it found, what it cost, and why it failed or was not read. A
// source's address is public, an item's text never comes here.
func logRead(o collect.Outcome) {
	level := zerolog.InfoLevel
	if o.Error != "" {
		level = zerolog.WarnLevel
	}
	ev := theLog.line(level, "collect").Int64("source", o.Source).Str("kind", string(o.Kind)).Str("address", o.Address).
		Int("found", o.Found).Int64("ms", o.Took.Milliseconds())
	if o.Cost > 0 {
		ev = ev.Int64("cost", o.Cost)
	}
	switch {
	case o.Error != "":
		ev.Str("why", o.Error).Msg("a source failed")
	case o.Skipped != "":
		ev.Str("why", o.Skipped).Msg("a source was not read")
	default:
		ev.Msg("a source was read")
	}
}

// atStart is the collection as the app starts: how the last one ended,
// kept from before the restart, and a new one only when the last is an
// hour old, so starting the app again and again costs nothing.
func (c *collecting) atStart(st *istore.Store) {
	now := st.Now()
	var last *istore.CollectionEnd
	st.Read(func(d *istore.Data) { last = d.Collected })
	if last != nil {
		c.mu.Lock()
		c.state.Last = &CollectionEnd{At: last.At, Sources: last.Sources, Found: last.Found, Failed: last.Failed, Stopped: last.Stopped}
		c.mu.Unlock()
	}
	if !collect.DueAtStart(st, now) {
		theLog.line(zerolog.InfoLevel, "collect").Time("last", last.At).
			Msg("no collection at start, the last one was less than an hour ago")
		return
	}
	c.start()
}

// stop asks the running collection to stop: what is being read is
// dropped and asked again next time, what was read is kept.
func (c *collecting) stop() Collecting {
	c.mu.Lock()
	if c.state.Running && c.cancel != nil {
		c.state.Stopping = true
		c.cancel()
	}
	st := c.state
	c.mu.Unlock()
	c.tell(st)
	return st
}

func (c *collecting) now() Collecting {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *collecting) tell(st Collecting) {
	if c.told != nil {
		c.told(st)
	}
}

// Collect starts a collection, unless one runs, and says how it stands.
func (s *EtherTimes) Collect() Collecting { return s.collecting.start() }

// StopCollecting stops the running collection. What it read is kept.
func (s *EtherTimes) StopCollecting() Collecting { return s.collecting.stop() }

// Collection says whether a collection runs, how far it came and how the
// last one ended.
func (s *EtherTimes) Collection() Collecting { return s.collecting.now() }
