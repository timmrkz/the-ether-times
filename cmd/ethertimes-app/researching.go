package main

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/research"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Research researches a story, as Tim asked on its pane, and then drafts
// it from what research found, his act, which Z takes back like a
// redraft. Like Draft, it puts the story among those he worked on, in
// the list it is in, the moment it is pressed, and its button says it works
// meanwhile, minutes on his Mac. What it found stays on the story, so
// Research again goes on from there. His note is read before every turn,
// so a note he writes while it runs steers it, see research.Run.Note.
func (s *EtherTimes) Research(id string) (review.Today, error) {
	brief, err := s.open()
	if err != nil {
		return review.Today{}, err
	}
	if brief == "" {
		return review.Today{}, errors.New("there is no brief yet")
	}
	e := s.editor()
	if e.Model == nil {
		return review.Today{}, errors.New("research needs the language model. Download it in Settings")
	}
	ctx, done := s.redrafts.begin(brief, id, false)
	defer done()
	return s.research(ctx, brief, id, e, true)
}

// research researches the story id of brief and drafts it from what it
// found, in ctx, which the caller began, see redrafts.begin, for
// Research, pressed, and for a story taken into the brief, see takenIn. The window hears how far it has come, and when it ends.
// The drafts of a pressed research are Tim's act, which Undo takes back
// with what research found. A story taken in gets its first drafts with
// no act, as drafting after an act always did, so Undo (⌘Z) goes on
// taking back what Tim did, not work that ended meanwhile.
func (s *EtherTimes) research(ctx context.Context, brief, id string, e *stories.Editor, pressed bool) (review.Today, error) {
	// A story of Tim's own with an empty note is said at once, before
	// it is taken in or waits its turn: it failed only after both, once
	// after 26 minutes in line, issue 192. Read again once its turn came.
	if err := s.researchable(brief, id); err != nil {
		return review.Today{}, err
	}
	// Research pressed puts the story among those worked on, in the list
	// it is in, see review.Work. Research of a story taken in is no
	// press of Tim's and leaves it where it is.
	if pressed {
		if err := s.work(brief, id); err != nil {
			return review.Today{}, err
		}
	}
	// One research at a time: they share the one model, so two at once
	// each wait behind the other's asks and both end late. A run waiting
	// its turn shows the rule's waiting strokes, and the story is read
	// once its turn comes, with what changed meanwhile.
	// The run as it goes, once its turn came, so the line at the foot of
	// the pane shows each page as it is read, as Tim asked on 17
	// December 2026. Only the research's own goroutine touches it.
	var live *liveRun
	tell := func(f float64) {
		r := Researching{Brief: brief, Story: id, Fraction: f}
		if live != nil {
			live.fraction = f
			r.Run, r.Step, r.Reading, r.Since = live.told(), live.step, live.reading, live.since
			r.Drafting = live.step == stepDrafting
		}
		researchEvent.to(s.tell, r)
	}
	defer researchEvent.to(s.tell, Researching{Brief: brief, Story: id, Fraction: 1, Done: true})
	waited := time.Now()
	given, err := s.researchTurn.take(ctx, func(place int) {
		researchEvent.to(s.tell, Researching{Brief: brief, Story: id, Fraction: -1, Place: place})
	})
	if err != nil {
		return s.stoppedToday()
	}
	defer given()
	story, items, err := s.storyOf(brief, id)
	if err != nil {
		return review.Today{}, err
	}
	if stories.Empty(story) {
		// The note was emptied while the run waited.
		return review.Today{}, stories.ErrNothingToResearch
	}
	live = &liveRun{run: review.ResearchRun{N: runsOf(story) + 1, Start: time.Now()}}
	s.reads.start(brief, id)
	defer s.reads.end()
	tell(0)
	var questions string
	s.store.data.Read(func(d *istore.Data) { questions = d.Text(istore.ResearchQuestions) })
	run := research.Run{
		Model:     e.Model,
		Read:      s.readPage,
		Questions: research.Questions(questions),
		Note: func() string {
			now, _, err := s.storyOf(brief, id)
			if err != nil {
				return story.Note
			}
			return now.Note
		},
		// The rule fills by the pages read, out of the most the run may
		// read, up to researchShare, and the drafts fill the rest.
		Progress: func(read, most int) { tell(researchShare * float64(read) / float64(most)) },
		Doing: func(step, link string) {
			live.now(step, link)
			tell(live.fraction)
		},
		Kept: func(r istore.Read) {
			live.pages = append(live.pages, review.PageOf(r))
			s.reads.kept(r.Link)
			tell(live.fraction)
		},
		Told: func(t research.Turn) {
			theLog.line(zerolog.InfoLevel, "research").Int("turn", t.Turn).Int("archive", t.Archive).Int("pages", t.Pages).Int("dead", t.Dead).Int("failed", t.Failed).
				Int("facts", t.Facts).Int("dropped", t.Dropped).Int("cut", t.Cut).Int("closed", t.Closed).Bool("explore", t.Explore).Msg("a turn of research ended")
		},
	}
	earlier, err := s.earlierStories(brief)
	if err != nil {
		return review.Today{}, err
	}
	var best []float64
	run.Earlier, best = research.Related(ctx, s.earlierPoints.Embed(e.Embed, e.Embedder), story, items, earlier)
	built := time.Now()
	run.Archive, err = s.archive()
	if err != nil {
		return review.Today{}, err
	}
	// The best scores say how near the line the closest earlier stories
	// came, to set the line from a report.
	theLog.line(zerolog.InfoLevel, "research").Int("items", len(items)).Bool("again", story.Found() != nil).Int64("waited_ms", time.Since(waited).Milliseconds()).
		Int("earlier_stories", len(earlier)).Int("earlier_related", len(run.Earlier)).Floats64("earlier_best", best).
		Int("archive_items", run.Archive.Len()).Int64("archive_ms", time.Since(built).Milliseconds()).Msg("research starts")
	res, c, err := run.Research(ctx, story, items)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Int("turns", c.Turns).Bool("stopped", stopped(ctx)).Msg("research failed")
		// What the whole turns before found is kept, so Research again
		// goes on from there, after a stop by hand too.
		if c.Turns > 0 {
			if _, kept := s.worked(s.review.Researched(brief, id, res, pressed)); kept != nil {
				return review.Today{}, kept
			}
		}
		if stopped(ctx) {
			return s.stoppedToday()
		}
		if errors.Is(err, research.ErrNoFit) {
			return review.Today{}, errors.New("the language model's answers did not keep to their form. What research found so far is kept. Try Research again")
		}
		return review.Today{}, err
	}
	open := 0
	for _, q := range res.Questions {
		if q.State == istore.QuestionOpen {
			open++
		}
	}
	theLog.line(zerolog.InfoLevel, "research").Int("turns", c.Turns).Int("pages", c.Pages).Int("dead", c.Dead).Int("failed", c.Failed).
		Int("facts_added", c.Facts).Int("facts", len(res.Facts)).Int("closed", c.Closed).Int("open", open).Int("frontier", len(res.Frontier)).
		Str("stopped", c.Stopped).Msg("research ended")
	if _, err := s.worked(s.review.Researched(brief, id, res, pressed)); err != nil {
		return review.Today{}, err
	}
	// The drafts are the run's last step, told on the same rule, and
	// said in the line at the foot of the pane, as Tim asked on 17
	// December 2026, while Research still says Researching.
	live.now(stepDrafting, "")
	draft := func(f float64) { tell(researchShare + (1-researchShare)*f) }
	draft(0)
	drafting := asksTold(e, draft)
	round, _, took, err := drafting.Redraft(ctx, brief, id, "")
	theLog.line(zerolog.InfoLevel, "research").Int("draft_asks", took.DraftAsks).Int("off_words", took.OffWords).Int("fact_checks", took.FactChecks).Int("fact_check_fails", took.FactCheckFails).Msg("the drafts from the research file ended")
	if err != nil && stopped(ctx) {
		return s.stoppedToday()
	}
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("the drafts from the research file failed")
		if errors.Is(err, stories.ErrNoFit) {
			return review.Today{}, errors.New("research is kept, but the language model's drafts did not keep to the rules. Press Draft")
		}
		return review.Today{}, err
	}
	if err := s.review.DraftsLanded(brief, id, time.Now()); err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("when the drafts from research landed could not be kept")
	}
	draft(1)
	if !pressed {
		return s.worked(s.review.Redrafted(brief, id, round, ""))
	}
	return s.worked(s.review.ResearchDrafted(brief, id, round))
}

// turn lets one piece of work run at a time, the rest waiting theirs in
// the order they came, each told its place in the line as it changes,
// so Today shows where every story waits, as Tim asked on 17 December
// 2026. Its zero value is ready.
type turn struct {
	mu   sync.Mutex
	held bool
	line []*waiter
	// waits hears a piece of work that found the turn taken, before it
	// waits, so a test knows it waits.
	waits func()
}

// waiter is a piece of work in the line: ready is closed when the turn
// is handed to it, and place hears where it stands, 1 for the next.
type waiter struct {
	ready chan struct{}
	place func(int)
}

// take waits for the turn, telling place where it stands in the line
// while the turn is taken, and gives what hands it on. Work stopped
// while it waits leaves the line, with why it was stopped, and the work
// behind it moves up. The places are told under the turn's lock, so
// they never reach the window out of order.
func (t *turn) take(ctx context.Context, place func(int)) (func(), error) {
	t.mu.Lock()
	if !t.held {
		t.held = true
		t.mu.Unlock()
		return t.give, nil
	}
	w := &waiter{ready: make(chan struct{}), place: place}
	t.line = append(t.line, w)
	place(len(t.line))
	t.mu.Unlock()
	if t.waits != nil {
		t.waits()
	}
	select {
	case <-w.ready:
		return t.give, nil
	case <-ctx.Done():
	}
	t.mu.Lock()
	select {
	case <-w.ready:
		// Handed the turn as it was stopped: it goes on to the next.
		t.mu.Unlock()
		t.give()
		return nil, context.Cause(ctx)
	default:
	}
	t.line = slices.DeleteFunc(t.line, func(o *waiter) bool { return o == w })
	t.moved()
	t.mu.Unlock()
	return nil, context.Cause(ctx)
}

// give hands the turn to the first in the line, or frees it.
func (t *turn) give() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.line) == 0 {
		t.held = false
		return
	}
	first := t.line[0]
	t.line = t.line[1:]
	close(first.ready)
	t.moved()
}

// moved tells everyone in the line their place. t.mu is held.
func (t *turn) moved() {
	for i, w := range t.line {
		w.place(i + 1)
	}
}

// takenIn researches the stories an act took into the brief with no
// drafts, each once, and drafts them from what it found, as Tim asked on
// 15 December 2026: a story taken in is researched, whether by Research
// or by a drag, A or a pull in. Each runs on its own goroutine, behind a
// recover, and waits its turn, see research. One that fails says why in
// a toast, and Research or Draft on its pane, or the next collection,
// drafts it.
func (s *EtherTimes) takenIn(brief string, ids []string) {
	e := s.editor()
	if e.Model == nil {
		return
	}
	for _, id := range ids {
		if !s.researchAsked.first(brief + "/" + id) {
			continue
		}
		// The work is begun before its goroutine, so an act right after
		// this one finds it, see redrafts.left and gone.
		ctx, done := s.redrafts.begin(brief, id, true)
		s.researchRuns.Go(func() {
			defer done()
			defer s.storiesChanged()
			failed := func(why string) {
				theLog.line(zerolog.WarnLevel, "research").Str("why", why).Msg("the research of a story taken in failed")
				researchEvent.to(s.tell, Researching{Brief: brief, Story: id, Fraction: 1, Done: true, Error: why})
			}
			defer func() {
				if v := recover(); v != nil {
					theLog.line(zerolog.ErrorLevel, "research").Str("stack", string(debug.Stack())).Msgf("the research of a story taken in stopped unexpectedly: %v", v)
					failed(fmt.Sprintf("the research stopped unexpectedly: %v", v))
				}
			}()
			if _, err := s.research(ctx, brief, id, e, false); err != nil {
				failed(err.Error())
			}
		})
	}
}

// researchAtStart counts the stories in the newest brief with no drafts
// as researched already, as the app starts, so the first act after a
// restart starts no research of stories Tim did not take in this time,
// which would run for minutes he never asked for. Research or Draft on
// a story's pane drafts it.
func (s *EtherTimes) researchAtStart() {
	brief := s.newest()
	if brief == "" {
		return
	}
	t, err := s.review.Today(brief)
	if err != nil {
		return
	}
	for _, row := range t.InBrief {
		if row.ToDraft {
			s.researchAsked.first(brief + "/" + row.ID)
		}
	}
}

// onToday says whether story id is on one of t's lists: in the brief,
// Queued or Rejected, and not removed.
func onToday(t review.Today, id string) bool {
	is := func(r review.Row) bool { return r.ID == id }
	return slices.ContainsFunc(t.InBrief, is) || slices.ContainsFunc(t.Queued, is) || slices.ContainsFunc(t.LeftOut, is)
}

// once tells the first time a key is asked for apart from every later.
type once struct {
	mu   sync.Mutex
	seen map[string]bool
}

// first says whether key is asked for the first time.
func (o *once) first(key string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.seen[key] {
		return false
	}
	if o.seen == nil {
		o.seen = map[string]bool{}
	}
	o.seen[key] = true
	return true
}

// forget makes key asked for the first time again.
func (o *once) forget(key string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.seen, key)
}

// Researching is how far the research of a story has come, -1 while it
// waits its turn and then from 0 to 1, what its button's rule shows,
// and Done once it ended, with Error when it failed by itself, since no
// press waits for its answer. Place is where it waits in the line, 1 for
// the next, told again each time the line moves, 0 once its turn came,
// and Drafting says the research ended and the drafts from it are
// written.
type Researching struct {
	Brief    string  `json:"brief"`
	Story    string  `json:"story"`
	Fraction float64 `json:"fraction"`
	Place    int     `json:"place,omitempty"`
	Drafting bool    `json:"drafting,omitempty"`
	// Run is the run as it goes, Step what it does now, since Since,
	// one of research's steps or drafting, and Reading the page it
	// reads, see liveRun.
	Run     *review.ResearchRun `json:"run,omitempty"`
	Step    string              `json:"step,omitempty"`
	Since   time.Time           `json:"since,omitzero"`
	Reading string              `json:"reading,omitempty"`
	Done    bool                `json:"done,omitempty"`
	Error   string              `json:"error,omitempty"`
}

// stepDrafting is the last step of a run, the drafts written from
// what it found, after research's own steps.
const stepDrafting = "drafting"

// liveRun is a run of research as it goes: the pages it kept, oldest
// first, the step it is at since when, the page it reads now, and how
// far it came.
type liveRun struct {
	run      review.ResearchRun
	pages    []review.ReadPage
	step     string
	since    time.Time
	reading  string
	fraction float64
}

// now starts step, with the page it reads for research.StepReading.
func (l *liveRun) now(step, link string) {
	l.step, l.reading, l.since = step, link, time.Now()
}

// liveReads is the pages the run going now kept, which the line at the
// foot of its pane opens before the run is kept on the story, see
// OpenReadPage. One research runs at a time, so it holds one run.
type liveReads struct {
	mu           sync.Mutex
	brief, story string
	links        map[string]bool
}

func (l *liveReads) start(brief, story string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.brief, l.story, l.links = brief, story, map[string]bool{}
}

func (l *liveReads) kept(link string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.links[link] = true
}

func (l *liveReads) end() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.brief, l.story, l.links = "", "", nil
}

// read says whether the run going on story kept link.
func (l *liveReads) read(brief, story, link string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.brief == brief && l.story == story && l.links[link]
}

// told is the run as the window hears it, its pages the newest first,
// a copy of its own, since an event is sent after it is made.
func (l *liveRun) told() *review.ResearchRun {
	r := l.run
	r.Pages = make([]review.ReadPage, len(l.pages))
	for i, p := range l.pages {
		r.Pages[len(l.pages)-1-i] = p
	}
	return &r
}

// runsOf is how many runs of research story had, none once Undo set
// them aside.
func runsOf(story istore.Story) int {
	if f := story.Found(); f != nil {
		return f.Runs
	}
	return 0
}

// researchShare is the part of the rule research fills, the drafts
// after it the rest: a run of 16 pages reads for about 3 minutes and
// drafts for about 40 s, by the times in the log of 15 December 2026.
const researchShare = 0.8

// earlierStories is the stories the briefs that went out before brief
// ran, see research.EarlierFrom, each brief read from disk only as it is
// reached.
func (s *EtherTimes) earlierStories(brief string) ([]research.Earlier, error) {
	ids, err := s.store.data.Briefs()
	if err != nil {
		return nil, err
	}
	at := slices.Index(ids, brief)
	if at < 0 {
		at = len(ids)
	}
	return research.EarlierFrom(s.briefsBefore(ids, at)), nil
}

// briefsBefore is the briefs of ids before at, newest first, each read
// from disk only as it is reached, one that cannot be read left out.
func (s *EtherTimes) briefsBefore(ids []string, at int) iter.Seq[istore.Brief] {
	return func(yield func(istore.Brief) bool) {
		for i := at - 1; i >= 0; i-- {
			b, err := s.store.data.Brief(ids[i])
			if err != nil {
				continue
			}
			if !yield(b) {
				return
			}
		}
	}
}

// archive is every item the app keeps, in every brief, newest first,
// for research to search, see research.Archive: built for one run.
func (s *EtherTimes) archive() (*research.Archive, error) {
	ids, err := s.store.data.Briefs()
	if err != nil {
		return nil, err
	}
	return research.ArchiveFrom(s.briefsBefore(ids, len(ids))), nil
}

// researchable refuses research of the story id of brief that nothing
// could draft, see stories.Empty.
func (s *EtherTimes) researchable(brief, id string) error {
	story, _, err := s.storyOf(brief, id)
	if err != nil {
		return err
	}
	if stories.Empty(story) {
		return stories.ErrNothingToResearch
	}
	return nil
}

// storyOf is the story id of brief and its items.
func (s *EtherTimes) storyOf(brief, id string) (istore.Story, []istore.Item, error) {
	b, err := s.store.data.Brief(brief)
	if err != nil {
		return istore.Story{}, nil, err
	}
	i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == id })
	if i < 0 {
		return istore.Story{}, nil, fmt.Errorf("%s: the brief has no such story", id)
	}
	st := b.Stories[i]
	var items []istore.Item
	for _, it := range b.Items {
		if slices.Contains(st.Items, it.ID) {
			items = append(items, it)
		}
	}
	return st, items, nil
}

// readPage reads a page for research through the page reader every link
// of the app is read through, its links with it.
func (s *EtherTimes) readPage(ctx context.Context, link string) (research.Page, error) {
	l, err := s.pages(ctx, link)
	if err != nil {
		return research.Page{}, err
	}
	return research.Page{Link: link, Title: l.Title, Text: l.Text, Links: l.Links}, nil
}

// work is Research or Draft pressed on the story id of brief, which puts
// it among the stories Tim worked on, in the list it is in, see
// review.Work, and tells the window at once when it changed.
func (s *EtherTimes) work(brief, id string) error {
	changed, err := s.review.Work(brief, id)
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("an act on a story could not be kept")
		return err
	}
	if changed {
		s.storiesChanged()
	}
	return nil
}
