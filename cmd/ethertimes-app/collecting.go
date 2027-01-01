package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine/trace"
	"ethertimes/internal/collect"
	"ethertimes/internal/discover"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Collecting is the collection as Today and Sources show it: whether one
// runs, how far it came, and how the last one ended, see the spec's
// Collect. The app collects as it starts, unless it collected within the
// hour, and again each time Collect is pressed, and never on a timer.
// After each collection the stories are grouped and judged,
// see internal/stories, and Collect shows that work too, as the rest of
// what it started.
type Collecting struct {
	Running bool `json:"running"`
	// Stopping is a collection asked to stop that has not yet.
	Stopping bool `json:"stopping"`
	Done     int  `json:"done"`
	Total    int  `json:"total"`
	Found    int  `json:"found"`
	// Stage is the work after the collection, group, judge or
	// draft, empty while it collects, with StageDone of StageTotal
	// done in it. Collecting's stage in api.ts names each of them.
	Stage      string `json:"stage"`
	StageDone  int    `json:"stage_done"`
	StageTotal int    `json:"stage_total"`
	// Working is the IDs of the stories the stage still works on, see
	// stories.Progress, whose marks run on Today. Empty while it
	// collects and groups.
	Working []string `json:"working"`
	// Units is how many units of work each step of this run had so far,
	// see store.Units, so the rule shares the run by them.
	Units istore.Units `json:"units,omitempty"`
	// Picks says why this run could not read the posts Tim picked
	// himself, his bookmarks on X, null when it could, see
	// collect.Kinds.UnreadPicks.
	Picks *UnreadPicks `json:"picks,omitempty"`
	// Last is how the last collection ended, null before the first.
	Last *CollectionEnd `json:"last"`
}

// UnreadPicks is why the posts Tim picked could not be read, in words,
// and whether the read failed, rather than waits for something only Tim
// can do.
type UnreadPicks struct {
	Why    string `json:"why"`
	Failed bool   `json:"failed"`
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
	// Took is how long the reading, "read", and each stage after it
	// took, and Units how many units of work each had, kept for the next
	// run's rule, see store.Took and store.Units.
	Took  istore.Took  `json:"took,omitempty"`
	Units istore.Units `json:"units,omitempty"`
}

// collecting runs one collection at a time and says how it goes.
// runs counts the runs going and the one a run starts again as it ends,
// so a test hears when the work after every act is done.
type collecting struct {
	runner[Collecting]
	// collector is the collection of the app, made once in main.
	collector *collect.Collector
	// editor is the work after a collection, made for each run, so it
	// asks the model the settings name then. Nil does none.
	editor func() *stories.Editor
	// ahead holds research's asks of the language model back while the
	// work after a collection runs, so judging does not wait behind
	// them, see engine.Machine.HoldBehind. Nil holds nothing back.
	ahead func() (done func())
	// ager moves the sources on by their yield after each collection,
	// see discover.Finder.Age. Nil moves none.
	ager interface {
		Age() ([]istore.Moved, error)
	}
	// pour brings what was collected, and what research read, into the one memory of
	// all stories, see EtherTimes.pour. nil in a test without one.
	pour func(context.Context)
	// fielder adds the free homes of the biggest makers on Ethereum the
	// app reads nothing of, a few after each collection, see
	// discover.Finder.Field. Nil adds none.
	fielder interface {
		Field(ctx context.Context) (discover.FieldResult, error)
	}
	// find starts the batch of Find sources a collection ends with, once
	// the stories are judged, see finding.after. Nil starts none.
	find func()
	// queue puts the data story that stands out most and the best
	// stories that can wait in Queued after a Collect, takes back to
	// Rejected those that waited three days in Queued, takes the judge's
	// best news into the brief up to Settings' least, and says which, see
	// review.AutoQueue. Nil queues none.
	queue func(brief string) (review.Queued, error)
	// picks takes the stories with a post Tim bookmarked on X into the
	// brief as soon as the items are grouped, before any is judged, and
	// says which, see review.TakeBookmarked. Nil takes none.
	picks func(brief string) ([]string, error)
	// changed is told when that work changed the stories, and when a
	// collection opened a new brief.
	changed func()
	// handed marks the brief sent before a collection when Tim sent it
	// from Substack and never pressed Mark sent, so the stories it sent
	// are not added to again and sent twice. Nil marks none.
	handed func(ctx context.Context)
	// again asks for the work after a collection once more when the
	// running one ends, see redo.
	again bool
	// held says something the work needs is missing, see setup.go, and nil
	// that nothing ever is. later is the work an act asked for meanwhile,
	// under mu, see ready.
	held  func() bool
	later bool
	// reading is closed once the collection running has written what it
	// read, nil when none runs, under mu, see written.
	reading chan struct{}
}

// written waits until the collection running, if one does, has written
// what it read into the brief, which it does soon after a stop: the
// collection writes its items once a round of sources is read, so the
// app quitting in the middle of the reading would lose them, issue 230.
// The work after it, grouping and judging, is not waited for.
func (c *collecting) written() {
	c.mu.Lock()
	reading := c.reading
	c.mu.Unlock()
	if reading != nil {
		<-reading
	}
}

// clock is the time by the store the collection writes to, which dates
// its end there too, or the system's with no store.
func (c *collecting) clock() time.Time {
	if c.collector == nil || c.collector.Store == nil {
		return time.Now()
	}
	return c.collector.Store.Now()
}

func (c Collecting) running() bool { return c.Running }

func (c Collecting) stopping() Collecting {
	c.Stopping = true
	return c
}

// redo runs the work after a collection again, without the collection,
// so a story Split made is judged. A story an act took into the brief
// is researched and drafted outside it, see takenIn. While a run is
// on, it is run once more when that one ends, since the running one may
// have passed the story already.
func (c *collecting) redo() {
	if c.editor == nil {
		return
	}
	held := c.held != nil && c.held()
	c.mu.Lock()
	if held && !c.state.Running {
		c.later = true
		c.mu.Unlock()
		return
	}
	if c.state.Running {
		c.again = true
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	c.begin(false, false)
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
	return c.begin(last == nil || !last.Stopped || last.StoppedIn == "", true)
}

// modelHere carries on the work on the stories once a language model is
// loaded, when the last run ended for want of one. A model downloaded or
// chosen in Settings then judges what was collected, with
// no second Collect and no source read again.
func (c *collecting) modelHere() {
	if c.held != nil && c.held() {
		return
	}
	c.ready()
}

// ready starts the work on the stories that waited for a language model, or
// for something else the app needs, see setup.go.
func (c *collecting) ready() {
	c.mu.Lock()
	wanted := !c.state.Running && (c.later || c.state.Last != nil && c.state.Last.NoModel)
	c.later = c.later && !wanted
	c.mu.Unlock()
	if wanted && c.editor != nil {
		c.begin(false, false)
	}
}

// begin is start, with the collection itself left out when collect is
// false: only the work after it. pressed says the user pressed Collect or
// Continue for it.
func (c *collecting) begin(collect, pressed bool) Collecting {
	c.mu.Lock()
	if c.state.Running {
		st := c.state
		c.mu.Unlock()
		return st
	}
	st := Collecting{Running: true, Last: c.state.Last}
	if !collect {
		st.Stage = stories.StageGroup
	}
	var reading chan struct{}
	if collect {
		reading = make(chan struct{})
		c.reading = reading
	}
	return c.launch(st, func(ctx context.Context, cancel context.CancelFunc) { c.run(ctx, cancel, collect, pressed, reading) })
}

// run is one collection, behind a recover: a collection that panics ends
// with its reason, and the app carries on.
func (c *collecting) run(ctx context.Context, cancel context.CancelFunc, collecting, pressed bool, reading chan struct{}) {
	var end CollectionEnd
	// The work after a collection, carried on or asked for by an act, reads
	// no source, so it is a run by another name.
	what := jobCollect
	if !collecting {
		what = jobStories
	}
	ctx, timing := startTimed(ctx, what, pressed)
	// Done last, after the run it may start again as it ends.
	defer c.runs.Done()
	// What was read is written by the time the collection returns, or
	// panicked, and Quit waits for no more.
	if reading != nil {
		defer c.read(reading)
	}
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "collect").Str("stack", string(debug.Stack())).Msgf("the collection stopped unexpectedly: %v", v)
			end.Error = fmt.Sprintf("The collection stopped unexpectedly: %v", v)
		}
		// Before cancel, which would make it look stopped.
		timing.End(failedWith(end.Error))
		cancel()
		c.mu.Lock()
		// The work after a collection, run by itself, ends with the
		// collection it came after, which keeps its time.
		if collecting || end.At.IsZero() {
			end.At = c.clock()
		}
		c.state = Collecting{Last: &end}
		c.cancel = nil
		again := c.again && !end.Stopped
		c.again = false
		c.unlockTell()
		if again {
			c.redo()
		}
	}()
	// Each step is timed as it is told, and kept with how the run ended,
	// so the next run's rule fills by the share each step takes.
	var laps istore.Laps
	// edited is when the work on the stories ended, so a look at the
	// field that outlasts it adds nothing to the last step's time.
	var edited time.Time
	defer func() { c.keepEnd(&end, laps.End(cmp.Or(edited, time.Now())), laps.Units()) }()
	if collecting {
		if c.handed != nil {
			at, step := trace.Start(ctx, "look for the brief on Substack")
			c.handed(at)
			step.End(nil)
		}
		laps.At(stepRead, time.Now())
		// The embedding model is asked about each source's new items
		// while the others are read, see stories.Ahead. The work after
		// the reading makes its own editor, so a model chosen in Settings
		// meanwhile judges.
		var ahead *stories.Ahead
		if c.editor != nil {
			ahead = c.editor().Ahead(ctx)
		}
		var brief string
		at, step := trace.Start(ctx, "read the sources")
		end, brief = c.collect(at, ahead)
		step.Know(trace.Int("sources", end.Sources), trace.Int("found", end.Found), trace.Int("failed", end.Failed))
		step.End(failedWith(end.Error))
		c.read(reading)
		laps.Count(stepRead, end.Sources)
		_, step = trace.Start(ctx, "finish asking the embedding model")
		step.End(c.keepAhead(ahead, brief, &laps, !end.Stopped && end.Error == ""))
		if end.Stopped || end.Error != "" {
			return
		}
	} else if last := c.now().Last; last != nil {
		end = *last
	}
	// The sources move on by their yield after a collection, not after
	// the work an act on Today asks for again. It reads only the briefs.
	// The field is looked at while the stories are worked on: it asks
	// only the network, and the model only the stories, so Today waits
	// for none of it.
	if collecting {
		_, moving := trace.Start(ctx, "move the sources on")
		moving.End(c.age())
		looked := make(chan struct{})
		// No recover: field has its own.
		go func() {
			defer close(looked)
			c.field(ctx)
		}()
		defer func() { <-looked }()
		defer c.pouring(ctx)()
	}
	if collecting {
		at, step := trace.Start(ctx, "work on the stories")
		c.edit(at, &end, &laps)
		step.End(failedWith(end.Error))
	} else {
		c.edit(ctx, &end, &laps)
	}
	edited = time.Now()
	// Find sources runs a batch of its own after a collection, once the
	// judge is done with the stories, so it asks the model after them and
	// works from the stories as judged. It runs beside the next Collect
	// and Today, and Stop on Sources ends it.
	if collecting && ctx.Err() == nil && c.find != nil && (c.held == nil || !c.held()) {
		c.find()
	}
}

// pouring runs pour beside what comes next in a run, which waits for nothing of it, and gives
// what the run ends with, so the run shows for as long as memory is at work and a
// quit waits for it.
func (c *collecting) pouring(ctx context.Context) (wait func()) {
	if c.pour == nil {
		return func() {}
	}
	poured := make(chan struct{})
	// No recover: pour has its own.
	go func() {
		defer close(poured)
		c.pour(ctx)
	}()
	return func() { <-poured }
}

// field adds the homes of the field's biggest makers the app reads
// nothing of, see discover.Finder.Field, and says each in the app's log,
// behind a recover of its own, since it runs beside the stories: a
// look that panics ends with its reason, and the collection carries on.
func (c *collecting) field(ctx context.Context) {
	if c.fielder == nil {
		return
	}
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "sources").Str("stack", string(debug.Stack())).Msgf("looking at the field stopped unexpectedly: %v", v)
		}
	}()
	started := time.Now()
	at, step := trace.Start(ctx, "look at the field")
	res, err := c.fielder.Field(at)
	step.End(err)
	for _, src := range res.Added {
		theLog.line(zerolog.InfoLevel, "sources").Int64("source", src.ID).Str("kind", string(src.Kind)).Str("by", src.By).
			Str("address", src.Address).Str("why", src.Why).Msg("a home on the field was added")
	}
	for name, f := range res.Faults {
		theLog.line(zerolog.ErrorLevel, "sources").Str("name", name).Str("stack", f.Stack).Msgf("looking at a home on the field stopped unexpectedly: %v", f)
	}
	for _, l := range res.LeftOut {
		theLog.line(zerolog.InfoLevel, "sources").Str("kind", string(l.Source.Kind)).Str("by", l.Source.By).Str("address", l.Source.Address).Strs("failed", l.Failed).Msg("a source was left out")
	}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("the field could not be looked at")
		return
	}
	if res.Looked {
		theLog.line(zerolog.InfoLevel, "sources").Int("names", res.Names).Int("asked", res.Asked).Int("failed", len(res.Faults)).Int("added", len(res.Added)).
			Int64("ms", time.Since(started).Milliseconds()).Msg("the field was looked at")
	}
}

// read says the collection that reading stands for has written what it
// read, once: whoever waits in written goes on.
func (c *collecting) read(reading chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.reading == reading {
		c.reading = nil
	}
	select {
	case <-reading:
	default:
		close(reading)
	}
}

// keepAhead waits for the embedding model to answer the last of the
// texts the collection asked it ahead, and has the points of the brief
// kept, where grouping finds them, see stories.Ahead. The wait is
// grouping's, so Collect says Grouping through it. A collection that
// stopped or failed goes on to no grouping, so the asking stops at once
// and keeps nothing. It gives why the model did not answer.
func (c *collecting) keepAhead(ahead *stories.Ahead, brief string, laps *istore.Laps, grouping bool) error {
	if ahead == nil {
		return nil
	}
	if !grouping {
		ahead.Drop()
		return nil
	}
	started := time.Now()
	laps.At(stories.StageGroup, started)
	c.mu.Lock()
	c.state.Stage = stories.StageGroup
	c.state.Units = laps.Units()
	c.unlockTell()
	made := ahead.Keep(brief)
	if made.Asked == 0 && made.Failed == "" {
		return nil
	}
	ev := theLog.line(zerolog.InfoLevel, "stories").Int("asked", made.Asked).Int("after", made.After).Int64("ms", time.Since(started).Milliseconds())
	if made.Failed != "" {
		ev = ev.Str("error", made.Failed)
	}
	ev.Msg("the embedding model's points of the new items were made while the sources were read")
	return failedWith(made.Failed)
}

// stepRead is how Took names the reading of the sources, the step before
// the stages of the stories.
const stepRead = "read"

// keepEnd puts the times of the steps a run went through over those
// end had, each with its units, or none when the run counted none for
// it, and keeps them with how the last collection ended, so they are
// there after a restart. A run of the work after an act times only
// its stages, and the reading keeps the time of the collection before.
// It keeps whether the work on the stories was stopped, and in which
// stage, too, so after a restart Collect still says Continue and reads
// no source again, issue #44: collect.Collector keeps only the end of
// the reading.
func (c *collecting) keepEnd(end *CollectionEnd, took istore.Took, units istore.Units) {
	if len(took) > 0 {
		merged, counted := istore.Took{}, istore.Units{}
		for k, ms := range end.Took {
			merged[k] = ms
			if n := end.Units[k]; n > 0 {
				counted[k] = n
			}
		}
		for k, ms := range took {
			merged[k] = ms
			delete(counted, k)
			if n := units[k]; n > 0 {
				counted[k] = n
			}
		}
		end.Took, end.Units = merged, counted
		if len(counted) == 0 {
			end.Units = nil
		}
	}
	if c.collector == nil || c.collector.Store == nil {
		return
	}
	err := c.collector.Store.Update(func(d *istore.Data) error {
		if d.Collected == nil {
			return nil
		}
		if len(end.Took) > 0 {
			d.Collected.Took, d.Collected.Units = end.Took, end.Units
		}
		d.Collected.Stopped, d.Collected.StoppedIn = end.Stopped, end.StoppedIn
		return nil
	})
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "collect").Err(err).Msg("how the run ended could not be kept")
	}
}

// age moves the sources on by their yield, see discover.Finder.Age, and
// says each move in the app's log.
func (c *collecting) age() error {
	if c.ager == nil {
		return nil
	}
	moved, err := c.ager.Age()
	for _, m := range moved {
		theLog.line(zerolog.InfoLevel, "sources").Int64("source", m.After.ID).Str("kind", string(m.After.Kind)).Str("address", m.After.Address).
			Str("from", string(m.Before.State)).Str("to", string(m.After.State)).Str("why", m.After.Why).Msg("a source moved on by its yield")
	}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "sources").Err(err).Msg("the sources could not be moved on by their yield")
	}
	return err
}

// collect is one collection, and how it ended.
func (c *collecting) collect(ctx context.Context, ahead *stories.Ahead) (CollectionEnd, string) {
	started := time.Now()
	theLog.line(zerolog.InfoLevel, "collect").Msg("a collection starts")
	res, err := c.collector.Collect(ctx, func(p collect.Progress) {
		// The first is told before any source is read, with nothing
		// done. A collection after a brief went out opens a new one
		// then, and Today goes to it the moment Collect is pressed, not
		// once the stories are grouped, as Tim asked on 17 December 2026.
		// An earlier brief chosen by the arrows gives way to it too, see
		// viewing.
		if p.Done == 0 {
			if p.Opened != "" && c.changed != nil {
				c.changed()
			}
			return
		}
		logRead(p.Last)
		ahead.Add(p.New)
		c.mu.Lock()
		c.state.Done, c.state.Total, c.state.Found = p.Done, p.Total, p.Found
		if why := c.collector.Kinds.UnreadPicks(p.Last); why != "" {
			c.state.Picks = &UnreadPicks{Why: why, Failed: p.Last.Error != ""}
		}
		c.unlockTell()
	})
	end := CollectionEnd{Sources: res.Sources, Found: res.Found, Failed: res.Failed, Stopped: res.Stopped}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "collect").Err(err).Msg("what was collected could not be written")
		end.Error = "What was collected could not be saved. " + err.Error()
	}
	if res.ForgetFailed != "" {
		theLog.line(zerolog.ErrorLevel, "collect").Str("error", res.ForgetFailed).Msg("the words of old items could not be taken out")
	}
	for _, f := range res.Faults {
		theLog.line(zerolog.ErrorLevel, "collect").Int64("source", f.Source).Str("stack", f.Fault.Stack).Msgf("reading stopped unexpectedly: %v", f.Fault)
	}
	theLog.line(zerolog.InfoLevel, "collect").Int("sources", res.Sources).Int("found", res.Found).
		Int("carried", res.Carried).Int("forgot", res.Forgot).Int("failed", res.Failed).Int("followed", res.Followed.Read).
		Int("follow_late", res.Followed.Late).Int("follow_unread", res.Followed.Unread).Int("follow_left", res.Followed.Left).Int("follow_unknown", res.Followed.Unknown).Bool("stopped", res.Stopped).Int64("ms", time.Since(started).Milliseconds()).
		Msg("the collection ended")
	return end, res.Brief
}

// edit is the work after a collection: the stories grouped and judged,
// see stories.Editor, said in end, and the stories that wait queued,
// see autoQueue.
func (c *collecting) edit(ctx context.Context, end *CollectionEnd, laps *istore.Laps) {
	if c.editor == nil {
		return
	}
	if c.ahead != nil {
		defer c.ahead()()
	}
	started := time.Now()
	ed := c.editor()
	ed.Grouped = c.takePicks
	res, err := ed.Run(ctx, func(p stories.Progress) {
		c.mu.Lock()
		c.state.Stage, c.state.StageDone, c.state.StageTotal, c.state.Working = p.Stage, p.Done, p.Total, p.Stories
		laps.At(string(p.Stage), time.Now())
		laps.Count(string(p.Stage), p.Total)
		c.state.Units = laps.Units()
		c.unlockTell()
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
	theLog.line(zerolog.InfoLevel, "stories").Int("stories", res.Stories).Int("judged", res.Judged).Int64("judged_ms", res.JudgedMS).Int("led", res.Led).Int64("led_ms", res.LedMS).Int("mixed", res.Mixed).Int("parted", len(res.Parted)).
		Int("drafted", res.Drafted).Int("drafts", res.Drafts).Int("wordless", res.Wordless).Int("no_story", res.NoStory).Int("draft_asks", res.DraftAsks).Int("off_words", res.OffWords).Int("copies", res.Copies).Int("echoes", res.Echoes).Int("paged", res.Paged).Int("explained", res.Explained).Int("hyped", res.Hyped).Int("long_headlines", res.LongHeadlines).Int("torn", res.Torn).Int("short", res.Short).Int("off_news", res.OffNews).Int("news_unmeasured", res.NewsUnmeasured).Int("unsettled", res.Unsettled).Int("thin", res.Thin).Int("made", res.Made).EmbedObject(factCheckOf(res)).Int("elsewhere", res.Elsewhere).Int("unlisted", res.Unlisted).Int("aside", res.Aside).Int("points_kept", res.PointsKept).Int("looked", res.Looked).Int("waits", res.Waits).Int("joined", len(res.Joins)).Int("moved", len(res.Moved)).Int("unfit", res.Unfit).Bool("no_model", res.NoModel).Bool("stopped", res.Stopped).
		Int64("ms", time.Since(started).Milliseconds()).Msg("the work on the stories ended")
	logJoins(res)
	if err == nil && !res.Stopped {
		_, step := trace.Start(ctx, "queue and take in")
		c.autoQueue(res.Brief)
		step.End(nil)
	}
	// How close the embedding model put the day's items, by pairs at each
	// step, so the tie of meaning can be set from the Mac's own runs.
	if res.Near != nil {
		theLog.line(zerolog.InfoLevel, "stories").Ints("near", res.Near).Strs("pairs", res.Pairs).Msg("pairs of items at cosine 0.70, 0.75, 0.80, 0.85 and 0.90 or more")
	}
	if res.NoMeaning != "" {
		theLog.line(zerolog.WarnLevel, "stories").Str("error", res.NoMeaning).Msg("the items were grouped without the embedding model")
	}
	if res.PointsUnkept != "" {
		theLog.line(zerolog.WarnLevel, "stories").Str("error", res.PointsUnkept).Msg("the embedding model's points could not be kept for the next Collect")
	}
	if res.NoWaits != "" {
		theLog.line(zerolog.WarnLevel, "stories").Str("error", res.NoWaits).Msg("no story was marked for whether it could wait: the embedding model gave nothing")
	}
}

// afterCollect is what the app does by itself to brief once a Collect's
// work on the stories ran through, see review.AutoQueue. A story in
// Queued goes along for istore.FreshDays, so the app looks that many briefs
// back for an act on an item before it queues one. A story the app takes into the
// brief is researched and drafted, see tookIn, and one there that moved on
// after its research is researched again, see catchUp.
func (s *EtherTimes) afterCollect(brief string) (review.Queued, error) {
	q, err := s.review.AutoQueue(brief, istore.FreshDays)
	err = errors.Join(err, s.tookIn(brief, q.Brief))
	t, stood := s.review.Today(brief)
	if stood == nil {
		s.arrived(t)
		s.catchUp(t, t.InBrief)
	}
	return q, errors.Join(err, stood)
}

// bookmarked takes the stories with a post Tim bookmarked on X into
// brief, see review.TakeBookmarked, and has them researched and drafted,
// see tookIn.
func (s *EtherTimes) bookmarked(brief string) ([]string, error) {
	in, err := s.review.TakeBookmarked(brief)
	return in, errors.Join(err, s.tookIn(brief, in))
}

// tookIn researches and drafts the stories of in, which the app took
// into brief by itself, as those Tim takes in are, behind his own work,
// see takenIn, but for one that has its drafts. While the judge works,
// the research waits for the model behind it, see
// engine.Machine.HoldBehind.
func (s *EtherTimes) tookIn(brief string, in []string) error {
	if len(in) == 0 {
		return nil
	}
	b, err := s.store.data.Brief(brief)
	if err != nil {
		return err
	}
	drafted := func(id string) bool {
		return !slices.ContainsFunc(b.Stories, func(st istore.Story) bool { return st.ID == id && stories.ToDraft(st) })
	}
	s.takenIn(brief, slices.DeleteFunc(slices.Clone(in), drafted), true)
	return nil
}

// takePicks takes the stories with a post Tim bookmarked on X into
// brief, says each in the log by its ID, and tells Today. One that could
// not be taken in keeps its mark, so the next run takes it.
func (c *collecting) takePicks(brief string) {
	if c.picks == nil {
		return
	}
	in, err := c.picks(brief)
	for _, id := range in {
		theLog.line(zerolog.InfoLevel, "stories").Str("brief", brief).Str("story", id).Msg("a story with a post bookmarked on X was taken into the brief")
	}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "stories").Err(err).Msg("the stories with a post bookmarked on X could not be taken in")
	}
	if len(in) > 0 && c.changed != nil {
		c.changed()
	}
}

// autoQueue puts in Queued the data story that stands out most of the
// brief and its best stories that can wait, as Tim chose on 16 December
// 2026, and takes the judge's best news into the brief up to Settings'
// least, as he chose on 19 December 2026, and queues the hacks left over,
// once for each Collect: on the first run of the work on the stories that runs through after
// it, a Continue or a run an act asks for included, while the last
// collection says it has not queued yet, store.CollectionEnd's Queue.
// It says each story in the log by its ID.
func (c *collecting) autoQueue(brief string) {
	if c.queue == nil || brief == "" || c.collector == nil || c.collector.Store == nil {
		return
	}
	owed := false
	c.collector.Store.Read(func(d *istore.Data) { owed = d.Collected != nil && d.Collected.Queue })
	if !owed {
		return
	}
	q, err := c.queue(brief)
	for _, o := range q.Out {
		theLog.line(zerolog.InfoLevel, "stories").Str("brief", brief).Str("story", o).Msg("a story that waited three days in Queued went back to Rejected by itself")
	}
	if q.Numbers != "" {
		theLog.line(zerolog.InfoLevel, "stories").Str("brief", brief).Str("story", q.Numbers).Msg("a data story was queued by itself")
	}
	for _, w := range q.Waits {
		theLog.line(zerolog.InfoLevel, "stories").Str("brief", brief).Str("story", w).Msg("a story that can wait was queued by itself")
	}
	for _, h := range q.Hacks {
		theLog.line(zerolog.InfoLevel, "stories").Str("brief", brief).Str("story", h).Msg("a hack the brief had no room for was queued by itself")
	}
	for _, in := range q.Brief {
		theLog.line(zerolog.InfoLevel, "stories").Str("brief", brief).Str("story", in).Msg("a story was taken into the brief by itself")
	}
	if q.Numbers != "" || len(q.Waits) > 0 || len(q.Hacks) > 0 || len(q.Out) > 0 || len(q.Brief) > 0 {
		if c.changed != nil {
			c.changed()
		}
	}
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "stories").Err(err).Msg("the stories could not be queued or taken in by themselves")
		return
	}
	err = c.collector.Store.Update(func(d *istore.Data) error {
		if d.Collected != nil {
			d.Collected.Queue = false
		}
		return nil
	})
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "stories").Err(err).Msg("that the stories were queued could not be kept")
	}
}

// logJoins puts in the log each story a run joined to another that
// tells the same news, and each that tells the news of a recent brief
// again, each made of a second event of another, and each item that left a
// story, by their IDs only, so a wrong one can be traced in a report.
func logJoins(res stories.Result) {
	for _, j := range res.Joins {
		theLog.line(zerolog.InfoLevel, "stories").Str("brief", res.Brief).Str("story", j.Story).Str("into", j.Into).
			Msg("a story was joined to another that tells the same news")
	}
	for _, p := range res.Parted {
		theLog.line(zerolog.InfoLevel, "stories").Str("brief", res.Brief).Str("story", p.Story).Str("of", p.Into).
			Msg("a story was made of the second event of another")
	}
	for _, m := range res.Moved {
		theLog.line(zerolog.InfoLevel, "stories").Str("brief", res.Brief).Str("item", m.Item).Str("from", m.From).Str("to", m.To).
			Msg("an item left a story it does not belong to")
	}
	for _, a := range res.Again {
		theLog.line(zerolog.InfoLevel, "stories").Str("brief", res.Brief).Str("story", a.Story).Str("told_in", a.Again.Brief).Str("told_as", a.Again.Story).
			Msg("a story tells the news of a recent brief again")
	}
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
		Int("found", o.Found).Int("given", o.Given).Int("seen_before", o.Seen).Int64("ms", o.Took.Milliseconds())
	if o.Cost > 0 {
		ev = ev.Int64("cost", o.Cost)
	}
	// How much of ms went into work that could wait, see sources.Room.
	if o.Filled > 0 {
		ev = ev.Int64("filled_ms", o.Filled.Milliseconds())
	}
	// A dashboard says how many calls it took, and any source that its
	// cut-off held says what it left out.
	if o.Visited > 0 {
		ev = ev.Int("calls", o.Calls).Int("places", o.Visited)
	}
	if o.Cut > 0 || o.More {
		ev = ev.Int("cut", o.Cut).Bool("left_more", o.More)
	}
	// A forum whose list does not answer is read through its feed.
	if o.By != "" {
		ev = ev.Str("by", o.By)
	}
	// A source asked again, see collect.Waits, says how many times, so
	// the log shows whether asking again helped.
	if o.Tries > 1 {
		ev = ev.Int("tries", o.Tries)
	}
	switch {
	case o.Hung:
		ev.Str("why", o.Error).Msg("a source that hung was given up")
	case o.Error != "":
		ev.Str("why", o.Error).Msg("a source failed")
	case o.Skipped != "":
		ev.Str("why", o.Skipped).Msg("a source was not read")
	default:
		ev.Msg("a source was read")
	}
	logWalk(o)
}

// logWalk puts each place a walk of a dashboard visited in the log, by
// its key and name, with how many findings it gave or why it gave none,
// so a collection whose dashboards found nothing new says where they
// looked, as Tim asked on 13 December 2026. A place's name is the
// site's public name of a chart or a list, never an item's text.
func logWalk(o collect.Outcome) {
	for _, v := range o.Walk {
		ev := theLog.line(zerolog.InfoLevel, "collect").Int64("source", o.Source).Str("place", v.Place).Str("name", v.Name).Int("findings", v.Findings)
		if v.Unnamed != "" {
			ev = ev.Str("unnamed", v.Unnamed)
		}
		if v.Unproved != "" {
			ev = ev.Str("unproved", v.Unproved)
		}
		switch {
		case v.Failed != "":
			ev.Str("why", v.Failed).Msg("a place of a dashboard could not be read")
		case v.Gone:
			ev.Msg("a place of a dashboard is not there any more")
		default:
			ev.Msg("a place of a dashboard was visited")
		}
	}
}

// atStart is the collection as the app starts: how the last one ended,
// kept from before the restart, and nothing more. The app collects,
// groups, judges and drafts only when Collect is pressed, or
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
	c.state.Last = &CollectionEnd{At: last.At, Sources: last.Sources, Found: last.Found, Failed: last.Failed, Stopped: last.Stopped, StoppedIn: last.StoppedIn, Took: last.Took, Units: last.Units}
	c.mu.Unlock()
}

// stop asks the running collection to stop: what is being read is
// dropped and asked again next time, what was read is kept.
// Collect starts a collection, unless one runs, and says how it stands.
// An earlier brief chosen by the arrows gives way to the newest, where
// the collection's work lands. None starts while something it needs is
// missing, as the user asked on 30 December 2026, see setup.go.
func (s *EtherTimes) Collect() Collecting {
	if s.held() {
		return s.collecting.now()
	}
	st := s.collecting.start()
	if s.newestAgain() {
		s.storiesChanged()
	}
	return st
}

// StopCollecting stops the running collection. What it read is kept.
func (s *EtherTimes) StopCollecting() Collecting { return s.collecting.stop() }

// Collection says whether a collection runs, how far it came and how the
// last one ended.
func (s *EtherTimes) Collection() Collecting { return s.collecting.now() }
