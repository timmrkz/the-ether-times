package main

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
)

// Collecting is the collection as Today and Sources show it: whether one
// runs, how far it came, and how the last one ended, see the spec's
// Collect. The app collects once as it starts and again each time Collect
// is pressed, and never on a timer.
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
	// done is closed when the running collection has ended, so a test
	// hears it end rather than wait for it.
	done chan struct{}
	// told is told the state each time it changes.
	told func(Collecting)
	// collector is made once, the first time a collection runs.
	collector func() *collect.Collector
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
	c.done = make(chan struct{})
	c.state = Collecting{Running: true, Last: c.state.Last}
	st, done := c.state, c.done
	c.mu.Unlock()
	c.tell(st)
	go c.run(ctx, cancel, done)
	return st
}

// run is one collection, behind a recover: a collection that panics ends
// with its reason, and the app carries on.
func (c *collecting) run(ctx context.Context, cancel context.CancelFunc, done chan struct{}) {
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
		close(done)
	}()
	res, err := c.collector().Collect(ctx, func(p collect.Progress) {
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

// wait is closed once the collection running now has ended.
func (c *collecting) wait() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return c.done
}

func (c *collecting) tell(st Collecting) {
	if c.told != nil {
		c.told(st)
	}
}

// collector is the collection of the app: every kind of source read
// through the client the sources share, with the keys of the app.
func (s *EtherTimes) collector() *collect.Collector {
	return &collect.Collector{Store: s.store.data, Keys: s.store.keys, Kinds: collect.Readers(sources.Client())}
}

// Collect starts a collection, unless one runs, and says how it stands.
func (s *EtherTimes) Collect() Collecting { return s.collecting.start() }

// StopCollecting stops the running collection. What it read is kept.
func (s *EtherTimes) StopCollecting() Collecting { return s.collecting.stop() }

// Collection says whether a collection runs, how far it came and how the
// last one ended.
func (s *EtherTimes) Collection() Collecting { return s.collecting.now() }
