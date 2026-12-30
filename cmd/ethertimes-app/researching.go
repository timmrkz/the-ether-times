package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/rs/zerolog"

	"ethertimes/engine"
	"ethertimes/engine/trace"
	"ethertimes/internal/discover"
	"ethertimes/internal/research"
	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/data"
	"ethertimes/internal/sources/page"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Research researches a story, as Tim asked on its pane, and then drafts
// it from what research found, his act, which Z takes back like a
// redraft. Like Write, it puts the story among those he worked on, in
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
	if err := s.missing(); err != nil {
		return review.Today{}, err
	}
	e := s.editor()
	if e.Model == nil {
		return review.Today{}, errors.New("research needs the language model. Download it in Settings")
	}
	w, done := s.begin(brief, id, workAs{research: true})
	defer done()
	return s.redrafts.through(w, func(ctx context.Context, as workAs) (review.Today, error) {
		return s.research(ctx, brief, id, e, as)
	})
}

// research researches the story id of brief and drafts it from what it
// found, in ctx, which the caller began, see redrafts.begin, for
// Research, pressed, and for a story taken into the brief, see takenIn,
// behind the work Tim started when the app took it in, see takeBehind.
// The window hears how far it has come, and when it ends.
// The drafts of a pressed research are Tim's act, which Undo takes back
// with what research found. A story taken in gets its first drafts with
// no act, as drafting after an act always did, so Undo (⌘Z) goes on
// taking back what Tim did, not work that ended meanwhile. as says
// which it is: Research Tim pressed is research that is not taken, and
// a Research a Relaunch ended is his still, see relaunched.
func (s *EtherTimes) research(ctx context.Context, brief, id string, e *stories.Editor, as workAs) (_ review.Today, err error) {
	pressed := as.research && !as.taken
	begin := func(ctx context.Context, fields ...trace.Field) (context.Context, *trace.Span) {
		if as.trial {
			return trace.Start(ctx, "try research", fields...)
		}
		return startTimed(ctx, jobResearch, pressed && !as.resumed, fields...)
	}
	ctx, timing := begin(ctx, trace.Word("story", id), trace.Word("by", as.by()))
	defer timing.EndWith(&err)
	// The story may be carried into the next brief while the run goes, or
	// waits its turn, and the run goes with it: everything it reads and
	// tells is of the brief that holds the story then, issue 494.
	home := func() string { return s.store.data.Home(brief, id) }
	// Research's asks of the language model, its drafts' too, wait while
	// a Collect's judging or a Write Tim pressed runs, issue 393.
	ctx = engine.Behind(ctx)
	// A story of Tim's own with an empty note is said at once, before
	// it is taken in or waits its turn: it failed only after both, once
	// after 26 minutes in line, issue 192. Read again once its turn came.
	if err := s.researchable(brief, id); err != nil {
		return review.Today{}, err
	}
	// What it found may back words of Tim's no source did, or say
	// otherwise.
	defer func() { s.checkWords(home(), id) }()
	// Research pressed puts the story among those worked on, in the list
	// it is in, see review.Work. Research of a story taken in, or started
	// again after a Relaunch, does once its turn begins, with no act, see
	// review.Began.
	if pressed && !as.resumed {
		if err := s.work(brief, id); err != nil {
			return review.Today{}, err
		}
	}
	// Work that ends with no drafts, stopped, failed or ended by Z, no
	// longer counts as worked on now, see review.Halted.
	placed := false
	defer func() {
		if !placed {
			s.placed(s.review.Halted(brief, id))
		}
	}()
	// As many researches at once as the model answers asks at once, see
	// modelSlots: more would each wait behind the others' asks and all
	// end late. A run waiting its turn shows its place in the line, and
	// the story is read once its turn comes, with what changed meanwhile.
	// The run as it goes, once its turn came, so the line at the foot of
	// the pane shows each page as it is read, as Tim asked on 17
	// December 2026. Only the research's own goroutine touches it.
	var live *liveRun
	tell := func(f float64) {
		r := Researching{Brief: home(), Story: id, Fraction: f, Room: s.researchTurn.size()}
		if live != nil {
			live.fraction = f
			r.Run, r.Step, r.Reading, r.Since = live.told(), live.step, live.reading, live.since
			r.Drafting = live.step == stepDrafting
		}
		researchEvent.to(s.tell, r)
	}
	defer func() { researchEvent.to(s.tell, Researching{Brief: home(), Story: id, Fraction: 1, Done: true}) }()
	waited := time.Now()
	take := s.researchTurn.take
	if as.yields() {
		take = s.researchTurn.takeBehind
	}
	lined := func() {
		if as.lined != nil {
			as.lined()
		}
	}
	if as.follows != nil {
		select {
		case <-as.follows:
		case <-ctx.Done():
		}
	}
	given, err := take(ctx, func(place int) {
		lined()
		researchEvent.to(s.tell, Researching{Brief: home(), Story: id, Fraction: -1, Place: place, Room: s.researchTurn.size()})
	})
	lined()
	if err != nil {
		return s.stoppedToday()
	}
	defer given()
	if !pressed || as.resumed {
		s.placed(s.review.Began(brief, id, as.byApp))
	}
	story, items, err := s.storyOf(brief, id)
	if err != nil {
		return review.Today{}, err
	}
	if stories.Empty(story) {
		// The note was emptied while the run waited.
		return review.Today{}, stories.ErrNothingToResearch
	}
	live = &liveRun{run: review.ResearchRun{N: runsOf(story) + 1, Start: s.store.data.Now()}, clock: s.store.data.Now}
	s.reads.start(brief, id)
	defer s.reads.end(brief, id)
	tell(0)
	held, err := s.store.data.Brief(home())
	if err != nil {
		return review.Today{}, err
	}
	// What the story is about is settled before anything is looked for, and the
	// drafts at the end go by the same line.
	story, settled := e.Settle(ctx, home(), story, stories.Items(&held))
	var questions string
	s.store.data.Read(func(d *istore.Data) { questions = d.Text(istore.ResearchQuestions) })
	var sought discover.Sought
	// Seek asks with what Place made of the open questions.
	picked := new(discover.Picked)
	run := research.Run{
		Model: e.Model,
		Slots: s.modelSlots(),
		Read:  s.readPage,
		Now:   s.store.data.Now,
		Day:   held.Day(),
		// A data story reads what the dashboards say behind its finding
		// first, how it moved day by day, what moved a chain's number on
		// growthepie and DefiLlama, what a protocol is, or the hours of a
		// spike of the base fee.
		Numbers: func(ctx context.Context, finding istore.Item) data.Behind {
			return s.lookups.Breakdown(ctx, finding, s.store.data.Now())
		},
		Listed:    s.whatIs,
		Hacks:     s.oldHacks,
		Questions: research.Questions(questions),
		Shares:    held.Shares,
		// The page that would answer one of them where the app knows it, a
		// dashboard's or a maker's releases, is read before the web is
		// searched, see discover.Finder.Place.
		Place: func(ctx context.Context, found istore.Research, open []istore.Question, fresh func(string) bool) []istore.Lead {
			placed := s.place(ctx, e.Model, discover.Seeking{Story: story, Found: found, Open: open, Fresh: fresh, Picked: picked})
			if placed.Link == "" {
				return nil
			}
			return []istore.Lead{{Link: placed.Link, Why: research.FromPlace, Step: 1, For: placed.Questions}}
		},
		// One question it leaves open is searched for on the web, before
		// its last turn, see discover.Finder.Seek.
		Seek: func(ctx context.Context, found istore.Research, open []istore.Question, fresh func(string) bool) []istore.Lead {
			sought = s.seek(ctx, e.Model, discover.Seeking{Story: story, News: began(items), Found: found, Open: open, Fresh: fresh, Picked: picked, Asks: func() {
				live.now(research.StepSearching, "")
				tell(live.fraction)
			}})
			var leads []istore.Lead
			for _, l := range sought.Links {
				leads = append(leads, istore.Lead{Link: l, Why: research.FromWeb, Step: 1, For: []int{sought.Question}})
			}
			return leads
		},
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
			s.reads.kept(brief, id, r.Link)
			tell(live.fraction)
		},
		Pages: func() []istore.ResearchPage { return s.store.data.PagesOf(id) },
		KeepPages: func(pages []istore.ResearchPage) {
			if err := s.store.data.AddPages(home(), id, pages); err != nil {
				theLog.line(zerolog.WarnLevel, "research").Err(err).Int("pages", len(pages)).Msg("the pages research read could not be kept")
			}
		},
		Graded: s.graded,
		Right:  s.right,
		Told: func(t research.Turn) {
			theLog.line(zerolog.InfoLevel, "research").Int("turn", t.Turn).Int("archive", t.Archive).Int("pages", t.Pages).Int("taken_in", t.Taken).Int("dead", t.Dead).Int("lost", t.Lost).Int("failed", t.Failed).Int("unfit", t.Unfit).Int("blank", t.Blank).Int("other", t.Other).Int("strayed", t.Strayed).Int("beside", t.Beside).
				Int("facts", t.Facts).Int("dropped", t.Dropped).Int("cut", t.Cut).Int("closed", t.Closed).Int("reasons", t.Reasons).Int("led", t.Led).Int("elsewhere", t.Elsewhere).Bool("explore", t.Explore).Bool("unsorted", t.Unsorted).Bool("unplanned", t.Unplanned).Float64("chance", t.Chance).Bool("always", t.Always).Msg("a turn of research ended")
		},
	}
	// The other briefs come from the shelf, so the run reads only its
	// own brief from disk, issue 400.
	built := time.Now()
	at, step := trace.Start(ctx, "read the earlier briefs")
	earlier, archive, learned, err := s.shelf.For(s.store.data, home(), s.store.data.Now())
	if err != nil {
		step.End(err)
		return review.Today{}, err
	}
	run.Archive, run.Learned = archive, learned
	s.learnedOf(learned)
	madeIn := time.Since(built)
	var best []float64
	embed, done := e.Asking()
	defer done()
	run.Embed = embed
	read, doneReading := e.Reading()
	defer doneReading()
	run.Mark = read
	if read == nil {
		// In Tim's report of 30 December 2026 the model had never been downloaded, eight
		// researches ran without it, and the log said nothing of it.
		theLog.line(zerolog.WarnLevel, "research").Bool("downloading", s.downloads.running(kindReading)).Msg("research goes on without the reading model, which is not on this Mac")
	}
	run.Tools = s.toolbox(at, s.toolPoints.Embed(embed, e.Embedder))
	run.Known, run.Raising = s.knownPoints.Embed(embed, e.Embedder), s.raising()
	run.Doubts, run.Verbs = s.trusted(istore.ChoiceAnswers).Doubts, &s.verbs
	run.Chose = func(c []istore.Choice) { s.chose(home(), c) }
	run.Apart = research.Apart(embed, held.Items, story, run.Note)
	run.Near = research.Near(embed, held.Items, story)
	run.Earlier, best = research.Related(at, s.earlierPoints.Embed(embed, e.Embedder), story, items, earlier)
	step.End(nil)
	// The best scores say how near the line the closest earlier stories
	// came, to set the line from a report.
	theLog.line(zerolog.InfoLevel, "research").Int("items", len(items)).Bool("again", story.Found() != nil).Bool("news_settled", settled).Int64("waited_ms", time.Since(waited).Milliseconds()).
		Int("earlier_stories", len(earlier)).Int("earlier_related", len(run.Earlier)).Floats64("earlier_best", best).
		Int("archive_items", run.Archive.Len()).Int64("archive_ms", madeIn.Milliseconds()).Msg("research starts")
	res, c, err := run.Research(ctx, story, items)
	// The drafts need the memory more than two models this story asks no more.
	done()
	doneReading()
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Int("turns", c.Turns).Bool("stopped", stopped(ctx)).
			Int("note_splits", c.NoteSplits).Int("note_failed", c.NoteFailed).Int("note_questions", c.NoteQuestions).Msg("research failed")
		// What the whole turns before found is kept, so Research again
		// goes on from there, after a stop by hand too.
		if c.Turns > 0 {
			if _, kept := s.worked(s.review.Researched(brief, id, res, pressed, story.Items)); kept != nil {
				return review.Today{}, kept
			}
		}
		if stopped(ctx) {
			return s.stoppedToday()
		}
		return review.Today{}, err
	}
	// The run going says what became of the note while its drafts are written.
	ran := res.Ran[len(res.Ran)-1]
	live.run.Steps = review.StepsOf(ran)
	unanswered := 0
	for _, q := range ran.Steps {
		if q.What == istore.StepAnswer && !q.Found {
			unanswered++
		}
	}
	open, noted, why := 0, 0, ""
	for _, q := range res.Questions {
		if q.Reason {
			why = q.State
		}
		if q.Asked() {
			noted++
		}
		if q.State == istore.QuestionOpen {
			open++
		}
	}
	theLog.line(zerolog.InfoLevel, "research").Int("turns", c.Turns).Int("pages", c.Pages).Int("taken_in", c.Taken).Int("dead", c.Dead).Int("failed", c.Failed).Int("blank", c.Blank).Int("other", c.Other).Int("strayed", c.Strayed).Int("beside", c.Beside).
		Int("facts_added", c.Facts).Int("facts", len(res.Facts)).Bool("short_failed", c.ShortFailed).Int("closed", c.Closed).Int("open", open).Str("why", why).Bool("why_failed", c.ReasonFailed).Int("why_another", c.ReasonAnother).Bool("maker_failed", c.MakerFailed).Int("facts_apart", c.Apart).Bool("apart_failed", c.ApartFailed).Bool("apart_unmeasured", c.Unmeasured).Int("near", c.Near).Bool("near_failed", c.NearFailed).Int("reasons", c.Reasons).Int("led", c.Led).Int("elsewhere", c.Elsewhere).Str("course", c.Course).Str("senders", c.Senders).Bool("who", res.Who != "").Bool("nobody", res.Nobody != "").Int("day_news", c.DayNews).Int("compared", c.Compared).Int("compare_failed", c.CompareFailed).Int("asked_of_gaps", c.Gaps).Int("gaps_failed", c.GapsFailed).Int("lent", c.Lent).Int("kept_pages", c.Kept).Int("answered_again", c.Again).Int("answered_likely", c.Likely).Int("adds", c.Adds).Bool("unread", c.Unread).Int("questions_held", c.Held).Int("questions_unsaid", c.Unsaid).Int("answers_doubted", c.Doubted).Int("asked_of_memory", c.Remembered).Int("offered_of_another", c.Offered).Int("answered_before", c.Before).Bool("known_failed", c.KnownFailed).Bool("answered_again_failed", c.AgainFailed).Int("placed_pages", c.Placed).Int("sought_pages", c.Sought).Int("sought_answers", len(c.Answer)).Int("frontier", len(res.Frontier)).
		Str("why_lost", c.ReasonLost).Str("what_it_is", isFrom(res.Is)).
		Str("stopped", c.Stopped).Float64("left_chance", c.Left).Int("note_splits", c.NoteSplits).Int("note_failed", c.NoteFailed).Int("note_questions", c.NoteQuestions).
		Int("note_asks", noted).Int("note_unanswered", unanswered).
		Int("note_terms_given", c.NoteTermsGiven).Int("note_terms", c.NoteTerms).Msg("research ended")
	if _, err := s.worked(s.review.Researched(brief, id, res, pressed, story.Items)); err != nil {
		return review.Today{}, err
	}
	if c.Dates > 0 || c.PastDue {
		theLog.line(zerolog.InfoLevel, "research").Str("story", id).Int("dates", c.Dates).Int("old_hacks", c.OldHacks).Bool("past_due", c.PastDue).Bool("old_news", res.Happened != nil).Bool("latest", res.Happened != nil && res.Happened.Latest).Bool("failed", c.WhenFailed).Msg("the day the news happened was asked for")
	}
	if len(c.Answer) > 0 {
		s.soughtCounted("answered", sought.Key)
	}
	// unwritten ends a run that writes no drafts. It is no failure: the log at
	// the foot of the pane says it, and no toast comes over the work of a
	// story the app researched by itself.
	unwritten := func(why string, say func(brief, id string, at time.Time) error) (review.Today, error) {
		theLog.line(zerolog.InfoLevel, "research").Str("story", id).Msg("no drafts were written, since " + why)
		err := say(brief, id, s.store.data.Now())
		// Off the stories worked on before Today is read, so what the press
		// answers shows it where it now stands.
		s.placed(s.review.Halted(brief, id))
		placed = true
		return s.worked(err)
	}
	if found, of, err := s.storyOf(brief, id); err == nil && stories.NoStoryYet(found, stories.Items(&istore.Brief{Items: of})) {
		return unwritten("research found neither who moved the story's number nor why", s.review.NoStoryYet)
	}
	// The drafts are the run's last step, told on the same rule, and
	// said in the line at the foot of the pane, as Tim asked on 17
	// December 2026, while Research still says Researching.
	live.now(stepDrafting, "")
	draft := func(f float64) { tell(researchShare + (1-researchShare)*f) }
	draft(0)
	s.before(ctx, brief, id, e)
	drafting := asksTold(e, draft)
	at, step = trace.Start(ctx, "draft")
	round, _, took, err := drafting.Redraft(at, brief, id, "")
	step.End(err)
	theLog.line(zerolog.InfoLevel, "research").Int("draft_asks", took.DraftAsks).Int("off_words", took.OffWords).Int("copies", took.Copies).Int("echoes", took.Echoes).Int("paged", took.Paged).Int("explained", took.Explained).Int("hyped", took.Hyped).Int("long_headlines", took.LongHeadlines).Int("torn", took.Torn).Int("short", took.Short).Int("off_news", took.OffNews).Int("news_unmeasured", took.NewsUnmeasured).Int("unsettled", took.Unsettled).Int("thin", took.Thin).Int("made", took.Made).EmbedObject(factCheckOf(took)).Msg("the drafts from the research file ended")
	if err != nil && stopped(ctx) {
		// Old news stays where it is, since the user who stopped it is on
		// the story, and the line of research says the day.
		return s.stoppedToday()
	}
	if errors.Is(err, stories.ErrNothingSaid) {
		return unwritten("the story's items hold no words and research found none", s.review.NothingSaid)
	}
	if err != nil {
		s.rejectOld(home(), id)
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("the drafts from the research file failed")
		if errors.Is(err, stories.ErrNoFit) {
			return review.Today{}, errors.New("research is kept, but the language model's drafts did not keep to the rules. Press Write")
		}
		return review.Today{}, err
	}
	s.factChecked(brief, id, took, false)
	if err := s.review.DraftsLanded(brief, id, s.store.data.Now()); err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("when the drafts from research landed could not be kept")
	}
	s.goesOn(ctx, brief, id, e, earlier)
	if len(c.Answer) > 0 {
		s.answerReached(brief, id, round, c.Answer, sought.Key)
	}
	draft(1)
	placed = true
	if !pressed {
		// Its drafts landing place it with no act, see review.Ended, so
		// showing them after changes nothing more and logs no act either.
		s.placed(s.review.Ended(brief, id, as.byApp))
		if len(story.Drafts) > 0 {
			err = s.review.CaughtUp(brief, id, round)
		} else {
			err = s.review.Redrafted(brief, id, round, "")
		}
	} else {
		err = s.review.ResearchDrafted(brief, id, round)
	}
	// Old news leaves the brief once its drafts are there, as the last act,
	// so one Z brings it back with them.
	if err == nil {
		s.rejectOld(home(), id)
	}
	return s.worked(err)
}

// goesOn keeps which stories of earlier the story id of brief goes on from, by
// the draft it has now, see memory.From, and the closest ones, for the user to
// connect one the app missed. Without the answer the drafts stand all the same,
// and the research log says nothing of it.
func (s *EtherTimes) goesOn(ctx context.Context, brief, id string, e *stories.Editor, earlier []research.Earlier) {
	ctx, step := trace.Start(ctx, "find what the story goes on from")
	story, items, err := s.storyOf(brief, id)
	var from []istore.Continued
	var near []istore.Near
	if d, ok := story.Chosen(); err == nil && ok {
		embed, done := e.Asking()
		near, err = research.Closest(ctx, s.earlierPoints.Embed(embed, e.Embedder), d, earlier)
		var told []istore.Told
		if m := s.memory; err == nil && m != nil {
			told, err = m.From(ctx, s.earlierPoints.Embed(embed, e.Embedder), toldAs(s.store.data.Home(brief, id), &story, items))
		}
		for _, t := range told {
			from = append(from, istore.Continued{Brief: t.Brief, Story: t.Story, Headline: t.Headline, Sent: t.Sent})
		}
		done()
	}
	step.End(err)
	if err == nil {
		err = s.review.GoesOn(brief, id, from, near)
	}
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Str("story", id).Msg("what the story goes on from could not be found")
		return
	}
	for _, f := range from {
		theLog.line(zerolog.InfoLevel, "research").Str("story", id).Str("told_in", f.Brief).Str("told_as", f.Story).Msg("the story goes on from one an earlier brief told")
	}
}

// rejectOld moves a story to Rejected whose news research found to be days
// old, see review.RejectOld, and tells the window, since drafts that failed
// tell it nothing. The line of research on its pane says when it happened. A
// story that could not be moved stays where it is, and its drafts say the
// day.
func (s *EtherTimes) rejectOld(brief, id string) {
	moved, err := s.review.RejectOld(brief, id)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Str("story", id).Msg("a story of old news could not be moved to Rejected")
		return
	}
	if moved {
		theLog.line(zerolog.InfoLevel, "research").Str("story", id).Msg("a story whose news happened days ago was moved to Rejected")
		s.storiesChanged()
	}
}

// isFrom is where research found what the thing of a story is, for the log,
// "" for nowhere.
func isFrom(is *istore.Is) string {
	if is == nil {
		return ""
	}
	return is.From
}

// whatIs is what DefiLlama's list of projects says name is, see
// research.Run.Listed. A list that cannot be read costs the story that one
// sentence and is in the log.
func (s *EtherTimes) whatIs(ctx context.Context, name string) (research.Listed, bool) {
	l, ok, err := s.index.Project(ctx, name)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("DefiLlama's list of projects could not be read")
	}
	says := l.Is(stories.Praises)
	return research.Listed{Words: says, Page: l.Page(), Site: l.Site, Handle: l.Handle}, ok && says != ""
}

// oldHacks is every hack DefiLlama lists, see research.Run.Hacks.
func (s *EtherTimes) oldHacks(ctx context.Context) []stories.ListedHack {
	all, err := s.index.Hacks(ctx)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("DefiLlama's list of hacks could not be read")
	}
	var out []stories.ListedHack
	for _, h := range all {
		if h.Lost != nil {
			out = append(out, stories.ListedHack{Name: h.Name, On: h.At, Lost: *h.Lost, Page: h.Page()})
		}
	}
	return out
}

// learnedOf logs what the briefs teach research once a brief changed it, see
// research.Learned: how many of the pages it chose paid off in each brief,
// the newest first, and by form of page, and how many sites are left alone.
// The weights they teach come with how often those and the ones research
// started with put the better of two pages first, on pages neither was
// trained on, and with which of the two research uses.
func (s *EtherTimes) learnedOf(l *research.Learned) {
	of := func(ps []research.Paid) *zerolog.Array {
		out := zerolog.Arr()
		for _, p := range ps {
			out.Str(fmt.Sprintf("%s %d of %d", p.Of, p.Paid, p.Pages))
		}
		return out
	}
	s.taught.Lock()
	defer s.taught.Unlock()
	if said := fmt.Sprint(*l); said != s.taught.said {
		s.taught.said = said
		theLog.line(zerolog.InfoLevel, "research").Array("briefs_paid", of(l.Briefs)).Array("forms_paid", of(l.Forms)).Strs("sites_left", l.Left).
			Floats64("weights", l.Weights[:]).Int("tried_pairs", l.Trial.Pairs).Float64("start_right", l.Trial.Start).Float64("learned_right", l.Trial.Learned).Bool("learned_used", l.Trial.Better()).Msg("the briefs taught research which pages pay off")
	}
}

// seek looks on the web for a page that answers one of the questions a
// run of research left open, see discover.Finder.Seek, and logs what
// came of it, or why nothing was searched for, ids and counts and never a
// question's words. A search that failed ends no research: the run goes
// on with the pages it has.
func (s *EtherTimes) seek(ctx context.Context, m stories.Model, of discover.Seeking) discover.Sought {
	if s.seeker == nil {
		return discover.Sought{}
	}
	started, asked, asks := time.Now(), false, of.Asks
	of.Asks = func() {
		asked = true
		asks()
	}
	got, err := s.seeker.Seek(ctx, m, of)
	if err != nil && ctx.Err() != nil {
		return got
	}
	level := zerolog.InfoLevel
	if err != nil {
		level = zerolog.WarnLevel
	}
	theLog.line(level, "research").Err(err).Str("story", of.Story.ID).Bool("searched", asked).Str("held", got.Held).Int("open", len(of.Open)).Int("question", got.Question).Int("pages", len(got.Links)).
		Int64("spent_micros", got.Spent).Bool("paid_before", got.Kept).Int64("ms", time.Since(started).Milliseconds()).Msg("research looked for an answer to a question left open")
	return got
}

// place gives the page that would answer a question a run of research left
// open where the app knows it, see discover.Finder.Place, and logs which kind
// it is, or that there is none. One that failed ends no research.
func (s *EtherTimes) place(ctx context.Context, m stories.Model, of discover.Seeking) discover.Placed {
	if s.seeker == nil {
		return discover.Placed{}
	}
	started := time.Now()
	got, err := s.seeker.Place(ctx, m, of)
	if err != nil && ctx.Err() != nil {
		return got
	}
	level := zerolog.InfoLevel
	if err != nil {
		level = zerolog.WarnLevel
	}
	theLog.line(level, "research").Err(err).Str("story", of.Story.ID).Int("open", len(of.Open)).Ints("questions", got.Questions).Str("kind", got.Kind).
		Int64("ms", time.Since(started).Milliseconds()).Msg("research looked for the page that would answer a question left open")
	return got
}

// answerReached counts the answer of the question the search of key asked
// for as told when a draft of round tells it, see stories.Reached, and
// logs whether one did.
func (s *EtherTimes) answerReached(brief, id string, round int, answer []istore.Fact, key string) {
	story, _, err := s.storyOf(brief, id)
	if err != nil {
		return
	}
	told := stories.Reached(story, round, answer)
	if told {
		s.soughtCounted("told", key)
	}
	theLog.line(zerolog.InfoLevel, "research").Str("story", id).Bool("told", told).Msg("the drafts were read for the answer of the question searched for")
}

// soughtCounted has the search of key counted as answered or told, see
// discover.Finder.Answered. A count that cannot be kept costs a number on
// Searches and no more.
func (s *EtherTimes) soughtCounted(what, key string) {
	count := s.seeker.Answered
	if what == "told" {
		count = s.seeker.Told
	}
	if err := count(key); err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Str("count", what).Msg("what the search for an open question brought could not be counted")
	}
}

// began is when a story's news began, the time of its first item, zero
// for one of Tim's own with none.
func began(items []istore.Item) time.Time {
	var at time.Time
	for _, it := range items {
		if at.IsZero() || it.At.Before(at) {
			at = it.At
		}
	}
	return at
}

// turn lets as many pieces of work run at once as room says, one when
// it is nil, the rest waiting theirs in the order they came, each told
// its place in the line as it changes, so Today shows where every story
// waits, as Tim asked on 17 December 2026. Work Tim started goes ahead
// of the app's own that waits, see takeBehind. Its zero value is ready.
type turn struct {
	mu sync.Mutex
	// room is how many may run at once, read as each takes the turn, so
	// a language model chosen in Settings meanwhile counts from the next,
	// and last is what it said then, see size.
	room func() int
	last atomic.Int32
	// held is how many run now.
	held int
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
	// behind is the app's own work, which Tim's goes ahead of.
	behind bool
}

// take waits for the turn, telling place where it stands in the line
// while the turn is taken, and gives what hands it on. Work stopped
// while it waits leaves the line, with why it was stopped, and the work
// behind it moves up. The places are told under the turn's lock, so
// they never reach the window out of order.
func (t *turn) take(ctx context.Context, place func(int)) (func(), error) {
	return t.takeAs(ctx, place, false)
}

// takeBehind is take for the app's own work, the research of the
// stories it took into the brief after a Collect: work Tim starts while
// it waits goes ahead of it, so his Research and the stories he takes
// in never wait behind the app's picks, only behind what already runs.
func (t *turn) takeBehind(ctx context.Context, place func(int)) (func(), error) {
	return t.takeAs(ctx, place, true)
}

// takeAs is take and takeBehind. Work that was stopped never gets the
// turn, also when the turn is free or comes at the same moment.
func (t *turn) takeAs(ctx context.Context, place func(int), behind bool) (func(), error) {
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	t.mu.Lock()
	if t.held < t.roomNow() && len(t.line) == 0 {
		t.held++
		t.mu.Unlock()
		return t.give, nil
	}
	w := &waiter{ready: make(chan struct{}), place: place, behind: behind}
	at := len(t.line)
	if !behind {
		if i := slices.IndexFunc(t.line, func(o *waiter) bool { return o.behind }); i >= 0 {
			at = i
		}
	}
	t.line = slices.Insert(t.line, at, w)
	_, waiting := trace.Start(ctx, "wait in line", trace.Int("place", at+1))
	defer waiting.EndWith(nil)
	if at == len(t.line)-1 {
		place(len(t.line))
	} else {
		t.moved()
	}
	// A room that grew lets the line in, from its first.
	t.pump()
	t.mu.Unlock()
	if t.waits != nil {
		t.waits()
	}
	select {
	case <-w.ready:
	case <-ctx.Done():
	}
	// With the turn and the stop both there, select picks either, so the
	// stop is asked for by itself.
	if ctx.Err() == nil {
		return t.give, nil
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

// modelSlots is how many asks the language model chosen in Settings
// answers at once on this Mac, see engine.Machine.Slots, two on Tim's,
// which he chose on 19 December 2026 after timing them. As many runs of
// research go at once, and a run alone notes as many pages, and a Collect
// judges as many stories. One that cannot be found answers one.
func (s *EtherTimes) modelSlots() int {
	if s.store == nil || s.store.machine == nil {
		return 1
	}
	model := s.store.Settings().LLMModel
	if model == "" {
		found, err := engine.DefaultLocalModel()
		if err != nil {
			return 1
		}
		model = found
	}
	return s.store.machine.Slots(model)
}

// roomNow is how many may run at once, at least one. t.mu is held.
func (t *turn) roomNow() int {
	n := 1
	if t.room != nil {
		n = max(t.room(), 1)
	}
	t.last.Store(int32(n))
	return n
}

// size is how many may run at once, as room last said, at least one.
// It takes no lock, so a place told under the turn's lock may ask it.
func (t *turn) size() int { return max(int(t.last.Load()), 1) }

// give hands the turn on to the first in the line, or frees it. A
// turn whose room shrank while it ran is freed rather than handed on
// until as few run as the room has.
func (t *turn) give() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.held--
	t.pump()
}

// pump hands the turn to the line, its first first, while there is
// room, and tells those left their places. t.mu is held.
func (t *turn) pump() {
	room, handed := t.roomNow(), false
	for t.held < room && len(t.line) > 0 {
		first := t.line[0]
		t.line = t.line[1:]
		close(first.ready)
		t.held++
		handed = true
	}
	if handed {
		t.moved()
	}
}

// moved tells everyone in the line their place. t.mu is held.
func (t *turn) moved() {
	for i, w := range t.line {
		w.place(i + 1)
	}
}

// takenIn researches the stories an act took into the brief with no
// drafts, each once, and drafts them from what it found, as Tim asked on
// 15 December 2026: a story taken in is researched, whether by Research,
// a drag, A or a pull in, or by the app after a Collect, byApp, whose
// research waits behind Tim's, see workAs.yields. Each runs on its own
// goroutine, behind a recover, and waits its turn, see research. One that fails says why in
// a toast, and Research or Write on its pane, or the next collection,
// drafts it.
func (s *EtherTimes) takenIn(brief string, ids []string, byApp bool) {
	as := workAs{research: true, taken: true, byApp: byApp}
	s.researchAll(brief, ids, func(string) workAs { return as })
}

// catchUp researches those of rows, stories of t's brief, that moved on after
// their research again, see stories.Outgrown, behind Tim's work, and drafts them
// from what it finds, see review.CaughtUp: all of the brief after a Collect, and
// the one an act took in. Each once a brief, so one that fails, or that Tim
// stopped, is not tried at every Collect.
func (s *EtherTimes) catchUp(t review.Today, rows []review.Row) {
	if s.editor().Model == nil || s.held() {
		return
	}
	var grown []string
	for _, row := range rows {
		if row.Outgrown && !s.redrafts.has(t.Brief, row.ID) && s.researchAsked.first(outgrown(t.Brief, row.ID)) {
			s.researchAsked.forget(t.Brief + "/" + row.ID)
			theLog.line(zerolog.InfoLevel, "research").Str("story", row.ID).Msg("a story that moved on after its research is researched again")
			grown = append(grown, row.ID)
		}
	}
	if len(grown) > 0 {
		as := workAs{research: true, taken: true, byApp: true, grown: true}
		s.researchAll(t.Brief, grown, func(string) workAs { return as })
	}
}

// arrived are the stories in t's brief that did not stand there when this was
// last asked.
func (s *EtherTimes) arrived(t review.Today) []review.Row {
	for _, left := range [][]review.Row{t.Queued, t.LeftOut} {
		for _, row := range left {
			s.stands.forget(t.Brief + "/" + row.ID)
		}
	}
	var came []review.Row
	for _, row := range t.InBrief {
		if s.stands.first(t.Brief + "/" + row.ID) {
			came = append(came, row)
		}
	}
	return came
}

// askAgain has story id of brief researched by itself once more when it is
// next taken in, whatever for, see takenIn and catchUp.
func (s *EtherTimes) askAgain(brief, id string) {
	s.researchAsked.forget(brief + "/" + id)
	s.researchAsked.forget(outgrown(brief, id))
}

// outgrown is the key of researchAsked for catching up story id of brief.
func outgrown(brief, id string) string { return brief + "/" + id + "/outgrown" }

// researchAll researches each story of ids that no act asked for
// before, see researchAsked, as what as says it is, see takenIn, and in the
// order of ids. Each has a goroutine of its own, and whichever came first took
// the turn: on 30 December 2026 the last of three bookmarked stories was
// researched before the second.
func (s *EtherTimes) researchAll(brief string, ids []string, as func(id string) workAs) {
	e := s.editor()
	if s.held() {
		s.researchLater(brief, ids, as)
		return
	}
	if e.Model == nil {
		return
	}
	after := s.lastAct()
	var bookmarks []string
	if apps := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !as(id).byApp }); len(apps) > 0 {
		var err error
		if bookmarks, err = s.review.Bookmarks(brief, apps); err != nil {
			// They wait behind Tim's own work then, and are researched all the same.
			theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("which stories were bookmarked on X could not be read")
		}
	}
	var before <-chan struct{}
	for _, id := range ids {
		if !s.researchAsked.first(brief + "/" + id) {
			continue
		}
		w := as(id)
		w.after = after
		w.bookmarked = w.byApp && !w.grown && slices.Contains(bookmarks, id)
		has := make(chan struct{})
		w.follows, w.lined = before, sync.OnceFunc(func() { close(has) })
		before = has
		if w.byApp {
			s.appPicks.first(brief + "/" + id)
		}
		// The work is begun before its goroutine, so an act right after
		// this one finds it, see redrafts.left and gone.
		run, done := s.begin(brief, id, w)
		s.researchRuns.Go(func() {
			defer done()
			defer w.lined()
			defer s.storiesChanged()
			failed := func(why string) {
				theLog.line(zerolog.WarnLevel, "research").Str("why", why).Msg("the research of a story taken in failed")
				researchEvent.to(s.tell, Researching{Brief: s.store.data.Home(brief, id), Story: id, Fraction: 1, Done: true, Error: why})
			}
			defer func() {
				if v := recover(); v != nil {
					theLog.line(zerolog.ErrorLevel, "research").Str("stack", string(debug.Stack())).Msgf("the research of a story taken in stopped unexpectedly: %v", v)
					failed(fmt.Sprintf("the research stopped unexpectedly: %v", v))
				}
			}()
			if _, err := s.redrafts.through(run, func(ctx context.Context, as workAs) (review.Today, error) {
				return s.research(ctx, brief, id, e, as)
			}); err != nil {
				failed(err.Error())
			}
		})
	}
}

// researchLater marks the stories of ids that no act asked for before, to be
// researched once nothing the app needs is missing, in the brief's file, so an
// app installed again for it still knows, see setUpNow.
func (s *EtherTimes) researchLater(brief string, ids []string, as func(id string) workAs) {
	marks := map[string]istore.Resume{}
	for _, id := range ids {
		if s.researchAsked.has(brief + "/" + id) {
			continue
		}
		w := as(id)
		if w.byApp {
			s.appPicks.first(brief + "/" + id)
		}
		marks[id] = istore.Resume{Taken: w.taken, ByApp: w.byApp, Waited: true, Nth: len(marks) + 1}
	}
	if err := s.store.data.MarkResume(brief, marks); err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("the research that waits for the setup could not be kept")
		return
	}
	// What was missing may have come while the marks were written.
	if len(marks) > 0 && !s.held() {
		s.setUpNow()
	}
}

// lastAct is the number of the last line of the decision log, 0 while
// it has none or cannot be read, which the act itself said already.
func (s *EtherTimes) lastAct() int64 {
	all, err := s.store.data.Decisions().All()
	if err != nil || len(all) == 0 {
		return 0
	}
	return all[len(all)-1].Seq
}

// researchAtStart counts the stories in the newest brief with no drafts,
// as researched already, and every story there as standing in it, see arrived,
// as the app starts, so the first act after a restart starts no research of stories Tim did not take in this time,
// which would run for minutes he never asked for. Research or Write on
// a story's pane drafts it. Only the research a Relaunch ended starts
// again, as it was, Tim's ahead of the app's own, as he asked on 21
// December 2026, issue 392, see relaunched.
func (s *EtherTimes) researchAtStart() {
	brief := s.newest()
	if brief == "" {
		return
	}
	ids, start := s.resumed(brief)
	if t, err := s.review.Today(brief); err == nil {
		s.arrived(t)
		for _, row := range t.InBrief {
			if row.ToDraft && !slices.Contains(ids, row.ID) {
				s.researchAsked.first(brief + "/" + row.ID)
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	// It starts once the window first asked for Today, so the window
	// hears each story's place in the line, see resuming, and once Today
	// is drawn, since it loads the models, see opening.afterDrawn.
	s.resuming.hold(func() { s.opening.afterDrawn(start) })
}

// resumed takes the research of brief to start by itself off its marks, what a
// Relaunch ended and what waited for the setup, and gives its stories and what
// starts it. With no language model, or something else missing, the marks stay
// until nothing is, see setUpNow. A story that waited and was taken out of the
// brief since, or drafted, is left.
func (s *EtherTimes) resumed(brief string) (ids []string, start func()) {
	if s.editor().Model == nil || s.held() {
		return nil, nil
	}
	ids, marks, err := s.store.data.TakeResumes(brief)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("the research a Relaunch ended could not be read")
	}
	if t, err := s.review.Today(brief); err == nil {
		ids, marks = stillWanted(ids, marks, t)
	}
	return ids, func() {
		theLog.line(zerolog.InfoLevel, "research").Int("stories", len(ids)).Msg("the research a Relaunch ended, or that waited for the setup, starts")
		s.researchAll(brief, ids, func(id string) workAs {
			m := marks[slices.Index(ids, id)]
			return workAs{research: true, taken: m.Taken, byApp: m.ByApp, resumed: true}
		})
	}
}

// stillWanted leaves out of ids, with their marks, those that waited for the
// setup and are not in t's brief without drafts any more.
func stillWanted(ids []string, marks []istore.Resume, t review.Today) ([]string, []istore.Resume) {
	var keep []string
	var kept []istore.Resume
	for i, id := range ids {
		if marks[i].Waited && !slices.ContainsFunc(t.InBrief, func(r review.Row) bool { return r.ID == id && r.ToDraft }) {
			continue
		}
		keep, kept = append(keep, id), append(kept, marks[i])
	}
	return keep, kept
}

// heldForWindow is work that waits for the window, run once it first asks.
type heldForWindow struct {
	mu sync.Mutex
	fn func()
}

// hold keeps fn until run.
func (h *heldForWindow) hold(fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fn = fn
}

// run runs what is held, once.
func (h *heldForWindow) run() {
	h.mu.Lock()
	fn := h.fn
	h.fn = nil
	h.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// relaunched ends every research as the app quits into a new build,
// the way Stop does, keeping what its whole turns found, and marks its
// stories to start again as the app comes back, see researchAtStart: a
// Relaunch on 21 December 2026 cut one research in the middle of an ask
// and dropped the six waiting, issue 392. It waits for each to end, so
// what it found is written before the models go, at most relaunchWait.
func (s *EtherTimes) relaunched(wait <-chan time.Time) {
	cut, ended := s.redrafts.relaunch()
	for brief, marks := range cut {
		if err := s.store.data.MarkResume(brief, marks); err != nil {
			theLog.line(zerolog.WarnLevel, "research").Err(err).Int("stories", len(marks)).Msg("the research a Relaunch ends could not be marked to start again")
			continue
		}
		theLog.line(zerolog.InfoLevel, "research").Int("stories", len(marks)).Msg("the research a Relaunch ends starts again as the app comes back")
	}
	for _, e := range ended {
		select {
		case <-e:
		case <-wait:
			theLog.line(zerolog.WarnLevel, "research").Msg("a research did not end in time for the Relaunch")
			return
		}
	}
}

// relaunchWait is the longest a Relaunch waits for the research it ends
// to write what it found. Each ends at its next step, a page or an ask.
const relaunchWait = 10 * time.Second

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

// has says whether key was asked for and not forgotten since.
func (o *once) has(key string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.seen[key]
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
	// Room is how many researches run at once, see modelSlots, so a
	// Research pressed beside them says its place in the frame of the
	// press, see placeAtPress in the window.
	Room     int  `json:"room,omitempty"`
	Drafting bool `json:"drafting,omitempty"`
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
	// clock is the store's, which the run is dated by.
	clock func() time.Time
}

// now starts step, with the page it reads for research.StepReading.
func (l *liveRun) now(step, link string) {
	l.step, l.reading, l.since = step, link, l.clock()
}

// liveReads is the pages each run going now kept, by its brief and
// story, which the line at the foot of its pane opens before the run is
// kept on the story, see OpenReadPage. As many runs go at once as the
// language model answers asks, see modelSlots.
type liveReads struct {
	mu   sync.Mutex
	runs map[[2]string]map[string]bool
}

func (l *liveReads) start(brief, story string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.runs == nil {
		l.runs = map[[2]string]map[string]bool{}
	}
	l.runs[[2]string{brief, story}] = map[string]bool{}
}

func (l *liveReads) kept(brief, story, link string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if links := l.runs[[2]string{brief, story}]; links != nil {
		links[link] = true
	}
}

func (l *liveReads) end(brief, story string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.runs, [2]string{brief, story})
}

// read says whether a run going on story kept link, one of the brief
// that holds the story now, by home, see store.Store.Home, since the
// story may have been carried there since its run began.
func (l *liveReads) read(home func(brief, story string) string, brief, story, link string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for run, links := range l.runs {
		if run[1] == story && links[link] && home(run[0], story) == brief {
			return true
		}
	}
	return false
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

// storyOf is the story id of brief and its items, as the brief that
// holds it now has them, see store.Store.Home.
func (s *EtherTimes) storyOf(brief, id string) (istore.Story, []istore.Item, error) {
	b, err := s.store.data.Brief(s.store.data.Home(brief, id))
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
		if slices.Contains(st.Told(), it.ID) {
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
	text := cmp.Or(l.Laid, l.Text)
	// An item keeps 600 letters of what GitHub says of a link. Research reads
	// a release or a README as far as any other page.
	if whole := sources.Plain(l.Whole, page.MaxText); l.Laid == "" && utf8.RuneCountInString(l.Text) <= sources.MaxLinked && len(whole) > len(l.Text) {
		text = whole
	}
	return research.Page{Link: link, Title: l.Title, Text: text, Whole: l.Whole, Links: l.Links, Said: l.Said, Profiles: l.Profiles, Paywall: l.Paywall, At: l.Published}, nil
}

// placed tells the window a place the app gave a story by itself, see
// review.Began, and logs a place that could not be kept: the research
// goes on, and only the order of the list is off.
func (s *EtherTimes) placed(changed bool, err error) {
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("the place of a story researched by itself could not be kept")
		return
	}
	if changed {
		s.storiesChanged()
	}
}

// work is Research or Write pressed on the story id of brief, which puts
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
