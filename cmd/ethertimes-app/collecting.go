package main

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/collect"
	"ethertimes/internal/discover"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Collecting is the collection as Today and Sources show it: whether one
// runs, how far it came, and how the last one ended, see the spec's
// Collect. The app collects as it starts, unless it collected within the
// hour, and again each time Collect is pressed, and never on a timer.
// After each collection the stories are grouped, judged and simulated,
// see internal/stories, and Collect shows that work too, as the rest of
// what it started.
type Collecting struct {
	Running bool `json:"running"`
	// Stopping is a collection asked to stop that has not yet.
	Stopping bool `json:"stopping"`
	Done     int  `json:"done"`
	Total    int  `json:"total"`
	Found    int  `json:"found"`
	// Stage is the work after the collection, group, judge, simulate,
	// draft or find, empty while it collects, with StageDone of StageTotal
	// done in it. Collecting's stage in api.ts names each of them.
	Stage      string `json:"stage"`
	StageDone  int    `json:"stage_done"`
	StageTotal int    `json:"stage_total"`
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
	// StoppedIn is the stage of the work after the collection it was
	// stopped in, empty when it was stopped while reading the sources.
	// Continue then carries on with the stories and reads no source.
	StoppedIn string `json:"stopped_in"`
	// Error is why it could not write what it read, or why the stories
	// could not be judged, empty when nothing went wrong.
	Error string `json:"error"`
	// NoModel says there is no language model to judge with, so the
	// stories were only grouped.
	NoModel bool `json:"no_model"`
	// Unfit is how many answers of the model did not fit, twice.
	Unfit int `json:"unfit"`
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
	// editor is the work after a collection, made for each run, so it
	// asks the model the settings name then. Nil does none.
	editor func() *stories.Editor
	// finder finds new sources after each collection, and moves the
	// sources on by their yield, see discover.Finder. Nil finds none.
	finder interface {
		Find(context.Context, func(discover.Progress)) (discover.Result, error)
	}
	// finding stops the sites finder still asks, so drafts asked for
	// while it runs wait for none of them, see redo. Nil while it does
	// not run.
	finding context.CancelFunc
	// changed is told when that work changed the stories.
	changed func()
	// again asks for the work after a collection once more when the
	// running one ends, see redo.
	again bool
	// asked is every story, by brief and ID, an act asked drafts for,
	// see draftsFor.
	asked map[string]bool
	// runs counts the runs going and the one a run starts again as it
	// ends, so a test hears when the work after every act is done.
	runs sync.WaitGroup
}

// draftsFor runs the work after a collection again for the stories of
// brief that an act took into the brief undrafted, once for each: a story
// the model could not draft, or with no model there, is not asked for
// again at every key. The next collection, or Draft on the story, does.
func (c *collecting) draftsFor(brief string, ids []string) {
	c.mu.Lock()
	fresh := false
	for _, id := range ids {
		if key := brief + "/" + id; !c.asked[key] {
			if c.asked == nil {
				c.asked = map[string]bool{}
			}
			c.asked[key], fresh = true, true
		}
	}
	c.mu.Unlock()
	if fresh {
		c.redo()
	}
}

// redo runs the work after a collection again, without the collection,
// so a story an act took into the brief gets its drafts. While a run is
// on, it is run once more when that one ends, since the running one may
// have passed the story already.
func (c *collecting) redo() {
	if c.editor == nil {
		return
	}
	c.mu.Lock()
	if c.state.Running {
		c.again = true
		if c.finding != nil {
			c.finding()
		}
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	c.begin(false)
}

// start begins a collection unless one runs, and says the state at once,
// so the control that asked shows it in the frame it was pressed in. Work
// on the stories stopped by hand is carried on instead, since its
// collection is done: reading the sources again would spend the budget
// of the paid ones for nothing.
func (c *collecting) start() Collecting {
	c.mu.Lock()
	last := c.state.Last
	c.mu.Unlock()
	return c.begin(last == nil || !last.Stopped || last.StoppedIn == "")
}

// modelHere carries on the work on the stories once a language model is
// loaded, when the last run ended for want of one. A model downloaded or
// chosen in Settings then judges and simulates what was collected, with
// no second Collect and no source read again.
func (c *collecting) modelHere() {
	c.mu.Lock()
	wanted := !c.state.Running && c.state.Last != nil && c.state.Last.NoModel
	c.mu.Unlock()
	if wanted && c.editor != nil {
		c.begin(false)
	}
}

// begin is start, with the collection itself left out when collect is
// false: only the work after it.
func (c *collecting) begin(collect bool) Collecting {
	c.mu.Lock()
	if c.state.Running {
		st := c.state
		c.mu.Unlock()
		return st
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.state = Collecting{Running: true, Last: c.state.Last}
	if !collect {
		c.state.Stage = stories.StageGroup
	}
	st := c.state
	c.runs.Add(1)
	c.mu.Unlock()
	c.tell(st)
	go c.run(ctx, cancel, collect)
	return st
}

// run is one collection, behind a recover: a collection that panics ends
// with its reason, and the app carries on.
func (c *collecting) run(ctx context.Context, cancel context.CancelFunc, collecting bool) {
	var end CollectionEnd
	// Done last, after the run it may start again as it ends.
	defer c.runs.Done()
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "collect").Str("stack", string(debug.Stack())).Msgf("the collection stopped unexpectedly: %v", v)
			end.Error = fmt.Sprintf("The collection stopped unexpectedly: %v", v)
		}
		cancel()
		c.mu.Lock()
		// The work after a collection, run by itself, ends with the
		// collection it came after, which keeps its time.
		if collecting || end.At.IsZero() {
			end.At = time.Now()
		}
		c.state = Collecting{Last: &end}
		st := c.state
		c.cancel = nil
		again := c.again && !end.Stopped
		c.again = false
		c.mu.Unlock()
		c.tell(st)
		if again {
			c.begin(false)
		}
	}()
	if collecting {
		end = c.collect(ctx)
		if end.Stopped || end.Error != "" {
			return
		}
	} else if last := c.now().Last; last != nil {
		end = *last
	}
	c.edit(ctx, &end)
	// New sources are looked for after a collection, not after the work
	// an act on Today asks for again, and not when that work was stopped.
	if collecting && !end.Stopped {
		c.find(ctx)
	}
}

// StageFind is the work after a collection that finds new sources, see
// internal/discover, as Collect says it.
const StageFind = "find"

// find finds new sources and moves the sources on by their yield, after
// the stories, since the judge needs none of it. What it did goes in the
// app's log, and on Sources. A stop ends the sites it asks, and what it
// found is kept. So do drafts asked for on Today meanwhile, which then
// wait for no site: the next collection asks the sites left.
func (c *collecting) find(ctx context.Context) {
	if c.finder == nil {
		return
	}
	started := time.Now()
	ctx, cut := context.WithCancel(ctx)
	c.mu.Lock()
	c.finding = cut
	if c.again {
		cut()
	}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.finding = nil
		c.mu.Unlock()
		cut()
	}()
	c.stage(StageFind, 0, 0)
	res, err := c.finder.Find(ctx, func(p discover.Progress) { c.stage(StageFind, p.Done, p.Total) })
	for _, m := range res.Moved {
		theLog.line(zerolog.InfoLevel, "sources").Int64("source", m.After.ID).Str("kind", string(m.After.Kind)).Str("address", m.After.Address).
			Str("from", string(m.Before.State)).Str("to", string(m.After.State)).Str("why", m.After.Why).Msg("a source moved on by its yield")
	}
	for _, src := range res.Suggested {
		theLog.line(zerolog.InfoLevel, "sources").Int64("source", src.ID).Str("kind", string(src.Kind)).Str("address", src.Address).
			Str("why", src.Why).Msg("a source was suggested")
	}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("new sources could not be found")
	}
	theLog.line(zerolog.InfoLevel, "sources").Int("suggested", len(res.Suggested)).Int("moved", len(res.Moved)).Int("asked", res.Asked).
		Int("unread", res.Unread).Int64("ms", time.Since(started).Milliseconds()).Msg("finding new sources ended")
}

// stage says the work after a collection is at stage, done of total.
func (c *collecting) stage(stage string, done, total int) {
	c.mu.Lock()
	c.state.Stage, c.state.StageDone, c.state.StageTotal = stage, done, total
	st := c.state
	c.mu.Unlock()
	c.tell(st)
}

// collect is one collection, and how it ended.
func (c *collecting) collect(ctx context.Context) CollectionEnd {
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
	end := CollectionEnd{Sources: res.Sources, Found: res.Found, Failed: res.Failed, Stopped: res.Stopped}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "collect").Err(err).Msg("what was collected could not be written")
		end.Error = "What was collected could not be saved. " + err.Error()
	}
	theLog.line(zerolog.InfoLevel, "collect").Int("sources", res.Sources).Int("found", res.Found).
		Int("failed", res.Failed).Int("followed", res.Followed.Read).
		Int("follow_unread", res.Followed.Unread).Int("follow_left", res.Followed.Left).Int("follow_unknown", res.Followed.Unknown).Bool("stopped", res.Stopped).Int64("ms", time.Since(started).Milliseconds()).
		Msg("the collection ended")
	return end
}

// edit is the work after a collection: the stories grouped, judged and
// simulated, see stories.Editor, said in end.
func (c *collecting) edit(ctx context.Context, end *CollectionEnd) {
	if c.editor == nil {
		return
	}
	started := time.Now()
	ed := c.editor()
	res, err := ed.Run(ctx, func(p stories.Progress) {
		c.mu.Lock()
		c.state.Stage, c.state.StageDone, c.state.StageTotal = p.Stage, p.Done, p.Total
		st := c.state
		c.mu.Unlock()
		c.tell(st)
		if c.changed != nil {
			c.changed()
		}
	})
	if c.changed != nil {
		c.changed()
	}
	end.NoModel, end.Unfit, end.Stopped, end.StoppedIn = res.NoModel, res.Unfit, res.Stopped, ""
	if res.Stopped {
		end.StoppedIn = c.now().Stage
		if end.StoppedIn == "" {
			end.StoppedIn = stories.StageGroup
		}
	}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "stories").Err(err).Msg("the stories could not be judged")
		end.Error = "The stories could not be judged. " + err.Error()
	}
	theLog.line(zerolog.InfoLevel, "stories").Int("stories", res.Stories).Int("judged", res.Judged).
		Int("simulated", res.Simulated).Int("drafted", res.Drafted).Int("drafts", res.Drafts).Int("draft_asks", res.DraftAsks).Int("off_words", res.OffWords).Int("unfit", res.Unfit).Bool("no_model", res.NoModel).Bool("stopped", res.Stopped).
		Int64("ms", time.Since(started).Milliseconds()).Msg("the work on the stories ended")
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
// kept from before the restart, and nothing more. The app collects,
// groups, judges, simulates and drafts only when Collect is pressed, or
// for a story an act took in, never by itself as it starts: Tim wants
// to know what runs and what it costs, and to send the log of a
// collection he started, 11 December 2026. A collection stopped
// halfway says Continue on Collect, see start.
func (c *collecting) atStart(st *istore.Store) {
	var last *istore.CollectionEnd
	st.Read(func(d *istore.Data) { last = d.Collected })
	if last == nil {
		return
	}
	c.mu.Lock()
	c.state.Last = &CollectionEnd{At: last.At, Sources: last.Sources, Found: last.Found, Failed: last.Failed, Stopped: last.Stopped}
	c.mu.Unlock()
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
