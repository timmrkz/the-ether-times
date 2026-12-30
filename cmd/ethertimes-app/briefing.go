package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine/trace"
	"ethertimes/internal/brief"
	"ethertimes/internal/keys"
	"ethertimes/internal/publish"
	"ethertimes/internal/publish/ghost"
	"ethertimes/internal/publish/substack"
	"ethertimes/internal/research"
	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The brief: the drafts of each story and Tim's acts on them, the
// preview with its checks, publishing through Ghost and the briefs before,
// see internal/stories, internal/review, internal/brief and
// internal/publish. Each binding asks the package and passes its answer
// on, as today.go does.

// PickDraft puts the draft n of a story into the brief, -1 for Tim's own
// wording on the card at, see review.Card.
func (s *EtherTimes) PickDraft(id string, n, at int) (review.Today, error) {
	return s.acted(s.review.Pick(s.shown(), id, n, at))
}

// EditDraft keeps Tim's own wording of a story as it is typed into the
// card at, see review.Card, on the brief it was typed on, see writtenOn,
// as every word typed on Today is.
func (s *EtherTimes) EditDraft(brief, id string, at int, headline, blurb string) error {
	on, err := s.writtenOn(brief)
	if err != nil {
		return err
	}
	return s.review.Edit(on, id, at, headline, blurb)
}

// EditEmail keeps what the user typed into a story in the email of
// Preview, over the draft the email showed there, from what it read there
// before, see review.EditEmail, and EditDone logs it once it is left.
func (s *EtherTimes) EditEmail(brief, id string, draft int, before, now brief.Words) error {
	on, err := s.writtenOn(brief)
	if err != nil {
		return err
	}
	return s.review.EditEmail(on, id, draft, before, now)
}

// EditDone logs what was typed into a story, or into the brief's title
// and opening line for "", once the field is left, and answers with
// Today, which has an act more to undo, see logged. The words typed into a
// story are then checked against its sources, see checkWords.
func (s *EtherTimes) EditDone(brief, id string) (review.Today, error) {
	on, err := s.writtenOn(brief)
	if err != nil {
		return review.Today{}, err
	}
	t, err := s.logged(s.review.EditDone(on, id))
	if err == nil && id != "" {
		s.checkWords(on, id)
	}
	return t, err
}

// Redraft asks the model for a new round of drafts of a story, as Tim
// asked with asked, and shows it, his act, which Z takes back. The pages
// the links in asked lead to are read for the model first. It takes the
// model's time, and the button says so meanwhile.
func (s *EtherTimes) Redraft(id, asked string) (review.Today, error) {
	return s.draft(id, asked, false)
}

// Polish asks the model to polish the card picked of a story, Tim's own
// wording or a draft, into one blurb that reads as one piece, every fact
// kept and none added, in place of the card's words, his act, which Z
// takes back, see stories.Polish. Write's split button offers it on every story, as
// he asked on 21 December 2026, and shows it first while his own
// wording is picked, as he chose on 20 December 2026. It runs as Write
// does, on Write's button.
func (s *EtherTimes) Polish(id string) (review.Today, error) {
	return s.draft(id, "", true)
}

// draft is Redraft, or Polish with polish.
func (s *EtherTimes) draft(id, asked string, polish bool) (review.Today, error) {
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
	// The story takes its place among those worked on the moment Write
	// is pressed, in the list it is in, see review.Work. The window is
	// told at once, without afterAct, and the drafting after an act
	// leaves the story to this Write while it runs, see redrafts.
	w, done := s.begin(brief, id, workAs{polish: polish})
	defer done()
	return s.redrafts.through(w, func(ctx context.Context, as workAs) (review.Today, error) {
		return s.drafting(ctx, brief, id, asked, as)
	})
}

// drafting writes the drafts of story id of brief, or polishes its card, as the
// work as says, in ctx, see draft.
func (s *EtherTimes) drafting(ctx context.Context, brief, id, asked string, as workAs) (_ review.Today, err error) {
	polish := as.polish
	what := jobWrite
	if polish {
		what = jobPolish
	}
	ctx, run := startTimed(ctx, what, !as.resumed, trace.Word("story", id))
	defer run.EndWith(&err)
	// The user waits on the Write they pressed, so research's asks wait
	// while it runs, see engine.Machine.HoldBehind.
	if s.holdBehind != nil {
		defer s.holdBehind()()
	}
	if as.resumed {
		s.placed(s.review.Began(brief, id, false))
	} else if err := s.work(brief, id); err != nil {
		return review.Today{}, err
	}
	// A Write that ends with no drafts no longer counts as worked on
	// now, see review.Halted.
	drafted := false
	defer func() {
		if !drafted {
			s.placed(s.review.Halted(brief, id))
		}
	}()
	if err := s.stillKnown(brief, id); err != nil {
		return review.Today{}, err
	}
	// Write's rule fills as the model answers, see draftShare.
	e := asksTold(s.editor(), func(f float64) { draftingEvent.to(s.tell, Drafting{Brief: brief, Story: id, Fraction: f}) })
	if polish {
		polished, took, err := e.Polish(ctx, brief, id)
		theLog.line(zerolog.InfoLevel, "today").Int("draft_asks", took.DraftAsks).EmbedObject(factCheckOf(took)).Int("thin", took.Thin).Int("made", took.Made).Msg("the polish's asks ended")
		if err != nil && stopped(ctx) {
			return s.stoppedToday()
		}
		if err != nil {
			theLog.line(zerolog.WarnLevel, "today").Err(err).Msg("the polish failed")
			if errors.Is(err, stories.ErrNoFit) {
				return review.Today{}, errors.New("the language model's polish did not keep to the rules. The card stays as it was. Try Polish again")
			}
			return review.Today{}, err
		}
		err = s.review.Polished(brief, id, polished)
		drafted = err == nil
		if drafted {
			s.factChecked(brief, id, took, true)
			s.checkWords(brief, id)
		}
		return s.worked(err)
	}
	theLog.line(zerolog.InfoLevel, "today").Msg("a redraft starts")
	if err := s.pickFirst(ctx, brief, id, e); err != nil {
		if stopped(ctx) {
			return s.stoppedToday()
		}
		return review.Today{}, err
	}
	round, unread, took, err := e.Redraft(ctx, brief, id, asked)
	theLog.line(zerolog.InfoLevel, "today").Int("draft_asks", took.DraftAsks).Int("off_words", took.OffWords).Int("copies", took.Copies).Int("echoes", took.Echoes).Int("paged", took.Paged).Int("explained", took.Explained).Int("hyped", took.Hyped).Int("long_headlines", took.LongHeadlines).Int("torn", took.Torn).Int("short", took.Short).Int("off_news", took.OffNews).Int("news_unmeasured", took.NewsUnmeasured).Int("unsettled", took.Unsettled).Int("thin", took.Thin).Int("made", took.Made).EmbedObject(factCheckOf(took)).Msg("the redraft's asks ended")
	if len(unread) > 0 {
		// How many, never which: a link is what the note says, which the
		// log never holds. The story's pane says which, see
		// review.Story.Unread.
		theLog.line(zerolog.InfoLevel, "today").Int("unread", len(unread)).Msg("links of the note were not read")
	}
	if err != nil && stopped(ctx) {
		return s.stoppedToday()
	}
	if err != nil {
		theLog.line(zerolog.WarnLevel, "today").Err(err).Msg("the redraft failed")
		if errors.Is(err, stories.ErrNoFit) {
			return review.Today{}, errors.New("the language model's drafts did not keep to the rules, the words of a blurb among them. Try Write again")
		}
		return review.Today{}, err
	}
	drafted = true
	s.factChecked(brief, id, took, false)
	return s.worked(s.review.Redrafted(brief, id, round, asked))
}

// factChecked keeps in the story's research log how the fact check of the
// drafts just written ended, see review.FactChecked.
func (s *EtherTimes) factChecked(brief, id string, took stories.Result, polish bool) {
	if err := s.review.FactChecked(brief, id, took, polish, s.store.data.Now()); err != nil {
		theLog.line(zerolog.WarnLevel, "today").Str("story", id).Err(err).Msg("how the fact check ended could not be kept")
	}
}

// pickFirst picks the pages the drafts of a story read whole, where its last
// research was stopped before it did or was of a build that picked none, of all
// that research read. A story never researched has none. Where the embedding
// model does not answer the drafts are written without them, and the next Write
// picks again.
func (s *EtherTimes) pickFirst(ctx context.Context, brief, id string, e *stories.Editor) error {
	story, items, err := s.storyOf(brief, id)
	if err != nil {
		return err
	}
	found := story.Found()
	if e.Model == nil || found == nil || found.NewsPicked {
		return nil
	}
	held, err := s.store.data.Brief(s.store.data.Home(brief, id))
	if err != nil {
		return err
	}
	embed, done := e.Asking()
	defer done()
	began := time.Now()
	run := research.Run{
		Apart: research.Apart(embed, held.Items, story, func() string { return story.Note }),
		Near:  research.Near(embed, held.Items, story),
		Pages: func() []istore.ResearchPage { return s.store.data.PagesOf(id) },
	}
	picked, c, err := run.Pick(ctx, story, items, *found)
	theLog.line(zerolog.InfoLevel, "today").Err(err).Int("facts", len(found.Facts)).Int("facts_apart", c.Apart).Bool("apart_failed", c.ApartFailed).Bool("apart_unmeasured", c.Unmeasured).Int("near", c.Near).Bool("near_failed", c.NearFailed).Int64("ms", time.Since(began).Milliseconds()).Msg("the pages a research had not picked were picked")
	if err != nil {
		return err
	}
	return s.review.Picked(brief, id, picked)
}

// Drafting is how far Write has come on a story, from 0 to 1, what its
// button's rule and its cards waiting show, see draftShare.
type Drafting struct {
	Brief    string  `json:"brief"`
	Story    string  `json:"story"`
	Fraction float64 `json:"fraction"`
}

// asksTold is e with its model telling how far a drafting has come after
// each answer, by draftShare.
func asksTold(e *stories.Editor, tell func(float64)) *stories.Editor {
	d := *e
	if d.Model == nil {
		return &d
	}
	inner := e.Model
	var asks atomic.Int32
	d.Model = func(ctx context.Context, a stories.Ask) (string, error) {
		answer, err := inner(ctx, a)
		tell(draftShare(int(asks.Add(1))))
		return answer, err
	}
	return &d
}

// draftShare is how far a drafting has come after asks answers of the
// model. Its first ask thinks and takes about twice as long as each ask
// after it, 16 s and 7 to 10 s in the log of 15 December 2026, and a
// drafting usually asks once, then checks the facts once. So the first
// answer counts two parts and each after it one, of four, and an ask
// beyond those makes room for one more, so the rule only moves forward
// and is full only when the drafts land.
func draftShare(asks int) float64 {
	if asks <= 0 {
		return 0
	}
	done := asks + 1
	return float64(done) / float64(max(4, done+1))
}

// redrafts are the stories Tim's Write or Research is writing now. A
// story Write took into the brief has no drafts until they land, so the
// drafting after any act would write it a second time meanwhile, and
// Tim's Write would wait behind it at the model. The first drafts leave
// such a story to the Write, see stories.Editor.Drafting. Each piece of
// work holds a context Stop ends, see StopStory. Moving the story,
// into the brief, to Queued or to Rejected, ends nothing, as Tim asked
// on 18 December 2026, but for the research the app started by itself
// on a story it took in, which Rejected ends, see rejected. Besides
// Stop, only Remove or a merge ends it, see gone, Undo of the act that
// took a story in ends the research that act started, see left, and a
// Relaunch ends research to start it again as the app comes back, see
// relaunch.
//
// A story keeps its ID as it is carried into the next brief, and the
// work on it goes with it, so the work is kept by its story and says
// itself which brief that is in now, see work.on.
type redrafts struct {
	mu  sync.Mutex
	now map[string][]*work
	// begun counts the work begun, so a Relaunch keeps its order.
	begun int
}

// work is one Write or Research on a story: the brief that holds the
// story now, see store.Store.Home, the context it runs in, what ends it,
// what it is, and ended, closed once it ended.
type work struct {
	on     func() string
	ctx    context.Context
	cancel context.CancelCauseFunc
	workAs
	ended chan struct{}
	// nth is where it was begun among all the work, 1 for the first.
	nth int
}

// workAs is what a piece of work on a story is: research or a Write,
// the research of a story taken in, which nobody pressed and Undo of
// the taking in ends, the app's own after a Collect, which waits behind
// Tim's, and work started again, resumed: research a Relaunch ended, see
// relaunched, or work whose story has other sources now, see redrafts.over.
type workAs struct {
	research bool
	// polish is a Polish, which reads the words of one card and no source.
	polish bool
	taken  bool
	byApp  bool
	// bookmarked is a story the app took in for a post Tim bookmarked on X.
	// The bookmark is his pick, so its research waits in line as his does,
	// see yields.
	bookmarked bool
	// grown is a story that moved on since its research, see catchUp.
	grown   bool
	resumed bool
	// after is the last line of the decision log as research of a story
	// taken in began, so Undo knows whether the act it takes back
	// started it, see redrafts.left.
	after int64
	// trial is research for a test of the Laboratory, on a copy, see draftedBothWays. It
	// is timed as a part of that run, so Performance counts no research more.
	trial bool
	// follows is closed once the story taken in before this one, by the same
	// act or Collect, has its place in the line of research, and lined says
	// this one has its own, so they are researched in the order they were
	// taken in, see researchAll. Both are nil for a press.
	follows <-chan struct{}
	lined   func()
}

// yields says whether the work waits its turn of research behind Tim's: the
// app's own does, but not for a story he bookmarked. He saw two stories he
// moved to Brief go ahead of one he had bookmarked before, on 30 December
// 2026.
func (w workAs) yields() bool { return w.byApp && !w.bookmarked }

// by says who began the work, for its line in the timings: a press, the
// taking in of a story, the app itself, or an earlier run that a Relaunch or
// other sources ended.
func (w workAs) by() string {
	switch {
	case w.resumed:
		return "again"
	case w.grown:
		return "moved on"
	case w.bookmarked:
		return "bookmarked"
	case w.byApp:
		return "app"
	case w.taken:
		return "taken in"
	}
	return "press"
}

// errStopped is why work Tim stopped by hand ended.
var errStopped = errors.New("stopped by hand")

// errGone is why work on a story ended when the story was removed, by
// Remove or a merge into another, so there is nothing left to write it
// to.
var errGone = errors.New("the story was removed")

// errUndone is why the research of a story taken in ended: Undo took
// back the act that took the story in, and the work it started with it.
var errUndone = errors.New("the taking in was undone")

// errRejected is why the research the app started by itself on a story
// it took in ended: Tim rejected the story.
var errRejected = errors.New("the story the app took in was rejected")

// errParted is why work ended when a source was taken out of its story, or put
// back: it was made from the sources before, and begins again on those there
// are now, see redrafts.over.
var errParted = errors.New("a source of the story was taken out")

// errRelaunch is why research ended as the app quit into a new build,
// to start again as it comes back, see relaunch.
var errRelaunch = errors.New("the app relaunches")

// errQuit is why work on a story ended as the app quit, before the models
// go, so its asks are stopped rather than failed.
var errQuit = errors.New("the app quits")

// begin begins work on story id of brief, see redrafts.begin, which goes
// with the story as it is carried into the next brief.
func (s *EtherTimes) begin(brief, id string, as workAs) (*work, func()) {
	return s.redrafts.begin(id, func() string { return s.store.data.Home(brief, id) }, as)
}

// begin says Write or Research works on story id of the brief on gives,
// until the func it gives is called, and gives the work, to run through. as
// says what the work is.
func (r *redrafts) begin(id string, on func() string, as workAs) (*work, func()) {
	ctx, cancel := context.WithCancelCause(context.Background())
	w := &work{on: on, ctx: ctx, cancel: cancel, workAs: as, ended: make(chan struct{})}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.now == nil {
		r.now = map[string][]*work{}
	}
	r.begun++
	w.nth = r.begun
	r.now[id] = append(r.now[id], w)
	return w, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		w.cancel(nil)
		r.now[id] = slices.DeleteFunc(r.now[id], func(o *work) bool { return o == w })
		if len(r.now[id]) == 0 {
			delete(r.now, id)
		}
		close(w.ended)
	}
}

// through runs the work w by do, in the context stop ends, and again, resumed,
// each time a source left its story or came back to it meanwhile, see over: what
// was made of the sources before is not what the user asked for.
func (r *redrafts) through(w *work, do func(context.Context, workAs) (review.Today, error)) (review.Today, error) {
	r.mu.Lock()
	ctx, as := w.ctx, w.workAs
	r.mu.Unlock()
	for {
		t, err := do(ctx, as)
		r.mu.Lock()
		if w.ctx == ctx && errors.Is(err, stories.ErrParted) {
			// The source went a moment before over was asked, or by an Undo of
			// a merge.
			r.afresh(w)
		}
		next := w.ctx
		r.mu.Unlock()
		if next == ctx {
			return t, err
		}
		ctx, as.resumed = next, true
	}
}

// afresh ends the run of w going and gives w the context its next one runs in,
// so the work counts as running all the while. r.mu is held.
func (r *redrafts) afresh(w *work) {
	w.cancel(errParted)
	w.ctx, w.cancel = context.WithCancelCause(context.Background())
}

// relaunch ends every research, running or waiting its turn, as the app
// quits into a new build, and gives, by brief, the stories it ended and
// what each was, to start again as the app comes back, see
// store.Resume, and the channels closed as each has ended. A Write runs
// on to the quitting, see quit, and is not started again.
func (r *redrafts) relaunch() (map[string]map[string]istore.Resume, []<-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cut := map[string]map[string]istore.Resume{}
	var ended []<-chan struct{}
	for id, all := range r.now {
		for _, w := range all {
			if !w.research || w.ctx.Err() != nil {
				continue
			}
			w.cancel(errRelaunch)
			brief := w.on()
			if cut[brief] == nil {
				cut[brief] = map[string]istore.Resume{}
			}
			cut[brief][id] = istore.Resume{Taken: w.taken, ByApp: w.byApp, Nth: w.nth}
			ended = append(ended, w.ended)
		}
	}
	return cut, ended
}

// quit ends every Write and Research still going, the way Stop does, as
// the app quits. The models went from under them before, and work the user
// closed the app on stood on Performance as failed.
func (r *redrafts) quit() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, all := range r.now {
		for _, w := range all {
			w.cancel(errQuit)
		}
	}
}

// any says whether Write or Research works on any story, work on its way
// out too.
func (r *redrafts) any() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.now) > 0
}

// has says whether Write or Research works on story id of brief now. Work
// that was ended and is on its way out writes nothing more, so a story
// taken in as it goes is researched again.
func (r *redrafts) has(brief, id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.ContainsFunc(r.now[id], func(w *work) bool { return w.ctx.Err() == nil && w.on() == brief })
}

// stop ends the work on story id of brief, and says whether any ran.
func (r *redrafts) stop(brief, id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	ran := false
	for _, w := range r.now[id] {
		if w.on() == brief {
			w.cancel(errStopped)
			ran = true
		}
	}
	return ran
}

// gone ends the work on every story of brief that is on none of
// Today's lists any more, waiting its turn or running, and gives their
// IDs: Remove removed it, or a merge into another. A story that only
// moved, into the brief, to Queued or to Rejected, keeps its work going
// until Tim stops it, as he asked on 18 December 2026, after a research
// nearly done ended as he queued its story, but for the app's own
// research of a story it took in, which Rejected ends, see rejected.
func (r *redrafts) gone(brief string, on func(id string) bool) []string {
	return r.end(brief, on, errGone, func(*work) bool { return true })
}

// left ends the research the act on line seq of the log started as it
// took story id into brief, waiting its turn or running, and says
// whether there was any: Undo took that act back, and the minutes of
// research go with it. Research that ran before the act, of a story
// taken in, queued and taken in again, is an earlier act's and runs on,
// and what Tim pressed himself runs on until he stops it.
func (r *redrafts) left(brief, id string, seq int64) bool {
	return len(r.end(brief, func(o string) bool { return o != id }, errUndone, func(w *work) bool { return w.taken && w.after >= seq })) > 0
}

// rejected ends the research the app started by itself on every story
// of brief it took in after a Collect that out says is in Rejected now,
// waiting its turn or running, and gives their IDs: Reject, a drop on
// Rejected's tab or Redo of either put it there. Tim asked for it on the
// brief of 20 December 2026, issue 378: "when I reject it I want
// drafting and researching to stop automatically". What he pressed or
// took in himself runs on until Stop, as he asked on 18 December 2026.
func (r *redrafts) rejected(brief string, out func(id string) bool) []string {
	return r.end(brief, func(id string) bool { return !out(id) }, errRejected, func(w *work) bool { return w.byApp })
}

// end ends, for why, the work of each story of brief that keep does not
// keep, when of is the kind to end, and gives their IDs.
func (r *redrafts) end(brief string, keep func(id string) bool, why error, of func(*work) bool) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for id, all := range r.now {
		if keep(id) {
			continue
		}
		for _, w := range all {
			if of(w) && w.ctx.Err() == nil && w.on() == brief {
				w.cancel(why)
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// over has the work on story id of brief begin again, waiting its turn or
// running, but a Polish, since the story's sources are others now. Work stopped
// before stays stopped.
func (r *redrafts) over(brief, id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, w := range r.now[id] {
		if !w.polish && w.ctx.Err() == nil && w.on() == brief {
			r.afresh(w)
		}
	}
}

// stopped says whether the work of ctx was stopped, by hand, by Undo of
// its taking in, because its story was removed or rejected or has other sources
// now, by a Relaunch or by a quit: it ends quietly, keeping what it found.
func stopped(ctx context.Context) bool {
	cause := context.Cause(ctx)
	return errors.Is(cause, errStopped) || errors.Is(cause, errUndone) || errors.Is(cause, errGone) || errors.Is(cause, errRejected) || errors.Is(cause, errParted) || errors.Is(cause, errRelaunch) || errors.Is(cause, errQuit)
}

// StopStory stops the Research or the Write running on story id, at
// once, as Tim asked on 16 December 2026, by pressing the button again
// and answering Stop. What the model was writing is thrown away, what
// research found in its whole turns is kept, and the press that started
// the work answers with Today as it is, without an error. The story is
// not researched again by itself, see takenIn: he stopped it.
func (s *EtherTimes) StopStory(id string) error {
	brief, err := s.open()
	if err != nil || brief == "" {
		return err
	}
	s.researchAsked.first(brief + "/" + id)
	s.researchAsked.first(outgrown(brief, id))
	if s.redrafts.stop(brief, id) {
		theLog.line(zerolog.InfoLevel, "today").Msg("the work on a story was stopped by hand")
	}
	return nil
}

// stoppedToday is what Write and Research answer when they were stopped
// by hand: Today as it is now, told to the window too.
func (s *EtherTimes) stoppedToday() (review.Today, error) {
	t, err := s.Today()
	if err == nil {
		todayEvent.to(s.tell, t)
		s.previewAgain()
	}
	return t, err
}

// Retitle keeps the brief's title, the email's subject, as Tim types
// it, "" for the brief's own.
func (s *EtherTimes) Retitle(brief, title string) error {
	on, err := s.writtenOn(brief)
	if err != nil {
		return err
	}
	return s.review.Retitle(on, title)
}

// afterAct researches what an act took into the brief and drafts it
// from what it found, see takenIn: a story with no drafts, by the rule of
// stories.ToDraft, read from Today as the act left it. A story Write or
// Research works on now is left to it. One the act took in that moved on after
// its research is researched again, see catchUp. The work shows on the story,
// not on Collect, since no collection runs.
func (s *EtherTimes) afterAct(t review.Today) {
	if t.Earlier {
		// Connecting two stories is all an earlier brief takes, and starts
		// no work there.
		return
	}
	// Work on a story removed ends, and a story Undo brings back is
	// researched again once it is in the brief. A story that only moved
	// keeps its work, see redrafts.gone, but for the app's own research
	// of a story it took in, which Rejected ends, see redrafts.rejected.
	for _, id := range s.redrafts.gone(t.Brief, func(id string) bool { return onToday(t, id) }) {
		s.askAgain(t.Brief, id)
		theLog.line(zerolog.InfoLevel, "research").Msg("the work on a story ended, as the story was removed")
	}
	for _, id := range s.redrafts.rejected(t.Brief, func(id string) bool {
		return slices.ContainsFunc(t.LeftOut, func(r review.Row) bool { return r.ID == id })
	}) {
		s.askAgain(t.Brief, id)
		theLog.line(zerolog.InfoLevel, "research").Msg("the research the app started by itself ended, as its story was rejected")
	}
	// A story of the app's own that Z brought back is researched as the
	// app's own again, behind Tim's work.
	var todo, picks []string
	for _, row := range t.InBrief {
		if row.ToDraft && !s.redrafts.has(t.Brief, row.ID) {
			if s.appPicks.has(t.Brief + "/" + row.ID) {
				picks = append(picks, row.ID)
			} else {
				todo = append(todo, row.ID)
			}
		}
	}
	if len(todo) > 0 {
		s.takenIn(t.Brief, todo, false)
	}
	if len(picks) > 0 {
		s.takenIn(t.Brief, picks, true)
	}
	s.catchUp(t, s.arrived(t))
}

// Preview is the brief as Preview shows it, the email itself, and starts
// the checks that ask the web on what changed since they last ran. Each finding tells the window the preview again.
func (s *EtherTimes) Preview() (review.Preview, error) {
	id := s.shown()
	if id == "" {
		return review.Preview{}, errors.New("there is no brief yet")
	}
	p, err := s.previewed.read(func() (review.Preview, error) { return s.previewOf(id) })
	if err != nil {
		return p, err
	}
	s.checking.run(s, id)
	return p, nil
}

// Previewing says whether the window shows the email in Preview: on as
// it opens, off as it gives way. While it is on, the Go side tells the
// window the preview again whenever an act or the work on the stories
// changed the email, and only then, see previewAgain. seq counts what
// the window said, so a saying that comes late is not taken over a
// later one.
func (s *EtherTimes) Previewing(on bool, seq int) {
	s.previewed.watch(on, seq)
}

// previewAgain tells the window the preview of the brief shown when
// Preview is open and the email is not the one the window last had, and
// runs its checks on what changed, as reading it does. The window read
// the preview again itself for every Today told, as each story was
// judged or drafted too, which is what issue 225 took away.
func (s *EtherTimes) previewAgain() {
	if !s.previewed.open() {
		return
	}
	id := s.shown()
	if id == "" {
		return
	}
	if s.previewed.tell(func() (review.Preview, error) { return s.previewOf(id) }, s.tell, false) {
		s.checking.run(s, id)
	}
}

// previewed is the email in Preview as the Go side last gave it, as the
// answer to a read or as told, and whether Preview is open. Its lock is
// held from making a preview to giving it, and each it gives counts one
// more in its Made, so the window keeps the newest whichever way it
// came, and what it keeps is what last holds.
type previewed struct {
	mu   sync.Mutex
	on   bool
	seq  int
	last []byte
	made int64
}

func (p *previewed) watch(on bool, seq int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if seq <= p.seq {
		return
	}
	p.seq, p.on = seq, on
	if !on {
		p.last = nil
	}
}

func (p *previewed) open() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.on
}

// read is the preview build makes, kept as the one the window has,
// since it answers the window's read.
func (p *previewed) read(build func() (review.Preview, error)) (review.Preview, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := build()
	if err == nil {
		p.last, _ = json.Marshal(v)
		p.made++
		v.Made = p.made
	}
	return v, err
}

// tell tells w the preview build makes, when always says to or it is
// not the one the window has, and says whether it did.
func (p *previewed) tell(build func() (review.Preview, error), w emitter, always bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := build()
	if err != nil {
		return false
	}
	raw, err := json.Marshal(v)
	if err != nil || (!always && bytes.Equal(raw, p.last)) {
		return false
	}
	p.last = raw
	p.made++
	v.Made = p.made
	previewEvent.to(w, v)
	return true
}

// OpenLink opens a link Tim clicked in the preview's email in the
// browser, the preview staying as it is, when the email links to it,
// see review.EmailLink.
func (s *EtherTimes) OpenLink(link string) error {
	u, err := s.review.EmailLink(s.shown(), link)
	if err != nil {
		return err
	}
	return s.openWeb(u)
}

// checking runs the checks of one brief at a time, behind a recover. A
// run asked for meanwhile runs after, for the brief it last asked for.
type checking struct {
	mu      sync.Mutex
	running bool
	again   bool
	next    string
	// noting is each story whose note is typed into now, see hold.
	noting map[string]bool
	// runs counts the runs going, for a test to wait on.
	runs sync.WaitGroup
}

// hold keeps the checks from starting while the note on a story is typed
// into: the links of a story of the user's own stand there, and one half
// typed is another site's address, which nobody asked to reach. rest says
// the field was left, and the checks run on what it holds then.
func (c *checking) hold(story string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.noting == nil {
		c.noting = map[string]bool{}
	}
	c.noting[story] = true
}

func (c *checking) rest(s *EtherTimes, id, story string) {
	c.mu.Lock()
	held := c.noting[story]
	delete(c.noting, story)
	c.mu.Unlock()
	if held {
		c.run(s, id)
	}
}

func (c *checking) run(s *EtherTimes, id string) {
	c.mu.Lock()
	if len(c.noting) > 0 {
		// It runs once the note is left, see rest.
		c.mu.Unlock()
		return
	}
	if c.running {
		c.again = true
		c.next = id
		c.mu.Unlock()
		return
	}
	c.running = true
	c.runs.Add(1)
	c.mu.Unlock()
	go func() {
		defer c.runs.Done()
		defer func() {
			if v := recover(); v != nil {
				theLog.line(zerolog.ErrorLevel, "brief").Str("stack", string(debug.Stack())).Msgf("the checks stopped unexpectedly: %v", v)
			}
			c.mu.Lock()
			c.running = false
			again, next := c.again, c.next
			c.again, c.next = false, ""
			c.mu.Unlock()
			if again {
				c.run(s, next)
			}
		}()
		s.check(id)
	}()
}

// check runs the checks of the brief id that ask the model and the web.
func (s *EtherTimes) check(id string) {
	b, err := s.store.data.Brief(id)
	// A brief that went out is checked no more, and an earlier one,
	// which is only read, not at all: its links are not asked for.
	if err != nil || b.Out() || id != s.newest() {
		return
	}
	is, err := brief.IssueOf(s.store.data, &b)
	if err != nil {
		return
	}
	c := &brief.Checker{Store: s.store.data, Get: brief.LinkWorks}
	if s.getLink != nil {
		c.Get = s.getLink
	}
	err = c.Run(context.Background(), id, is, func() { s.previewChanged(id) })
	if err != nil {
		theLog.line(zerolog.WarnLevel, "brief").Err(err).Msg("the checks could not run")
	}
}

// previewChanged tells the window the preview of the brief id as it is.
func (s *EtherTimes) previewChanged(id string) {
	s.previewed.tell(func() (review.Preview, error) { return s.previewOf(id) }, s.tell, true)
}

// publisher is the publisher of the app, through Ghost with its token.
func (s *EtherTimes) publisher() *publish.Publisher {
	s.publishOnce.Do(func() {
		if s.service == nil {
			s.service = &ghost.Ghost{Client: sources.Client(), Key: func() (string, error) { return s.store.keys.Get(keys.Ghost) },
				Host: func() string {
					var host string
					s.store.data.Read(func(d *istore.Data) { host = d.Text(istore.GhostAddress) })
					return host
				},
				TestTo: func() string {
					var to string
					s.store.data.Read(func(d *istore.Data) { to = d.Text(istore.GhostTestTo) })
					return to
				},
				Kept: func(err error) {
					theLog.line(zerolog.WarnLevel, "brief").Err(err).Msg("the post of a test email could not be removed from Ghost")
				}}
		}
		s.publishing = &publish.Publisher{Store: s.store.data, Service: s.service, Networks: s.networks, Posted: s.previewChanged, After: s.after, Trying: s.tryingAgain}
		if s.budgets != nil {
			s.publishing.Budgets = func(api string) publish.Budget { return s.budgets.Of(api) }
		}
	})
	return s.publishing
}

// after is the wait before Ghost is asked once more, see EtherTimes.again.
func (s *EtherTimes) after(wait time.Duration) <-chan time.Time {
	if s.again != nil {
		return s.again(wait)
	}
	return time.After(wait)
}

// tryingAgain logs why a try of Publish failed that is made again by
// itself, and says so in a toast after the first, since Publishing then
// stands on the button for longer than ever.
func (s *EtherTimes) tryingAgain(failed int, why error) {
	theLog.line(zerolog.WarnLevel, "brief").Int("failed", failed).Err(why).Msg("Ghost did not answer Publish, which tries again")
	if failed == 1 {
		sendNewsEvent.to(s.tell, "Ghost is not answering for the moment. Publish tries again by itself for up to two minutes, and never sends the brief twice.")
	}
}

// sent is how a publishing act ended: the preview after it, or why it
// failed, behind a recover, since it reaches out to the web.
func (s *EtherTimes) sent(id, what string, fn func(ctx context.Context) error) (p review.Preview, err error) {
	ctx, timing := startTimed(context.Background(), jobPublish, true)
	defer timing.EndWith(&err)
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "brief").Str("stack", string(debug.Stack())).Msgf("%s stopped unexpectedly: %v", what, v)
			err = fmt.Errorf("%s stopped unexpectedly: %v", what, v)
		}
	}()
	theLog.line(zerolog.InfoLevel, "brief").Str("publish", what).Msg("publishing")
	if err := fn(ctx); err != nil {
		theLog.line(zerolog.WarnLevel, "brief").Str("publish", what).Err(err).Msg("publishing failed")
		s.storiesChanged()
		return review.Preview{}, err
	}
	s.storiesChanged()
	return s.previewOf(id)
}

// errGhostOff is a send through Ghost with Ghost switched off in
// Settings.
var errGhostOff = errors.New("Ghost is switched off under Publish to in Settings")

// ghostOn says whether Publish sends through Ghost, by Settings.
func (s *EtherTimes) ghostOn() bool {
	var on bool
	s.store.data.Read(func(d *istore.Data) { on = d.On(istore.PublishGhost) })
	return on
}

// substackOn says whether the brief goes out on Substack, by Settings.
func (s *EtherTimes) substackOn() bool {
	var on bool
	s.store.data.Read(func(d *istore.Data) { on = d.On(istore.PublishSubstack) })
	return on
}

// Publish sends the brief to every subscriber at at, a time in RFC 3339,
// or now for "". It cannot be taken back, so the window waits five seconds
// in which the press can, and sends only the brief it was pressed on,
// version, the preview's VersionNow: one that changed since is refused. It is never sent twice, see
// internal/publish. With Ghost and Substack both off, it posts the brief
// on the social networks switched on alone, now, see
// publish.PostOnly.
func (s *EtherTimes) Publish(at, version string) (review.Preview, error) {
	if version == "" {
		return review.Preview{}, errors.New("publish names no brief that was looked at")
	}
	email := s.ghostOn()
	social := !email && !s.substackOn()
	if !email && !social {
		return review.Preview{}, errGhostOff
	}
	if _, err := s.open(); err != nil {
		// Publish sends the newest brief, never one Today does not show.
		return review.Preview{}, err
	}
	id := s.current()
	if id == "" {
		// A brief shown and none to work on: the one shown went out.
		if s.shown() != "" {
			return review.Preview{}, publish.ErrOut
		}
		return review.Preview{}, errors.New("there is no brief yet")
	}
	if s.working() {
		return review.Preview{}, errWorking
	}
	if social {
		// No email place is switched on: the brief goes out on the social
		// networks alone, now, since nothing runs on a timer.
		if at != "" {
			return review.Preview{}, errors.New("a brief posted on social networks alone goes out now, never at a set time")
		}
		return s.sent(id, "post", func(ctx context.Context) error {
			b, err := s.publisher().PostOnly(id, version)
			if err == nil {
				s.shareAfter(b)
			}
			return err
		})
	}
	var when time.Time
	if at != "" {
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return review.Preview{}, fmt.Errorf("%q is no time to send at", at)
		}
		when = t
	}
	return s.sent(id, "publish", func(ctx context.Context) error {
		b, err := s.publisher().Send(ctx, id, when, version)
		if err == nil {
			s.shareAfter(b)
		} else {
			b, _ = s.store.data.Brief(id)
		}
		// On its way, or asked for with no answer from Ghost, which leaves
		// open whether it is.
		if b.Step == istore.StepSending && !b.Stopped {
			go behind("brief", "following a brief on its way", func() { s.follow(id) })
		}
		return err
	})
}

// errWorking is a brief not sent since the app still works on it.
var errWorking = errors.New("nothing was sent, since a Collect, research or writing still runs or waits its turn. Publish once it has ended, or stop it")

// working says whether the app works on the newest brief: a Collect, or
// Research, Write or Polish on a story in any list, running or waiting its
// turn. Publish waits for it, since the brief may still change, as the
// user asked on 25 December 2026. Work begun once a send is on its way
// waits for the send, see store.AfterSend.
func (s *EtherTimes) working() bool { return s.collecting.now().Running || s.redrafts.any() }

// Days is every brief there is, the oldest first, as the calendar by
// the date offers them, at once. A brief still on its way is read
// from Ghost after, and Today is told again when one of them changed, so
// the calendar never waits on Ghost.
func (s *EtherTimes) Days() ([]review.Day, error) {
	days, err := s.review.Days()
	if err != nil {
		return nil, err
	}
	var ways []string
	for _, d := range days {
		if d.Step == istore.StepSending || d.Step == istore.StepScheduled {
			ways = append(ways, d.ID)
		}
	}
	s.settleSoon(ways)
	return days, nil
}

// settleShown reads from Ghost how the brief Today shows stands, when it
// is still on its way.
func (s *EtherTimes) settleShown(t review.Today) {
	if t.Step == istore.StepSending || t.Step == istore.StepScheduled {
		s.settleSoon([]string{t.Brief})
	}
}

// settleSoon reads how the briefs ids stand in Ghost, after, when there is
// a key for Ghost.
func (s *EtherTimes) settleSoon(ids []string) {
	if len(ids) > 0 && s.store.keys.Has(keys.Ghost) {
		// No recover: settle has its own.
		go s.settle(ids)
	}
}

// follow asks Ghost how the brief id, sent just now, stands until its
// email is out, each time after twice the wait, up to a quarter of an
// hour: Ghost hands the email over after it answered the send, and Today
// would say Sending until it was opened again. After that, Today asks as
// it is opened. A send Ghost gave no answer to is asked after every ten
// minutes for a day, as Publish said, and once Ghost turns out to have
// taken it, its threads are posted as Publish would have done.
func (s *EtherTimes) follow(id string) {
	const most = 10 * time.Minute
	b, err := s.store.data.Brief(id)
	open := err == nil && !b.Asked.IsZero()
	wait := 2 * time.Second
	for range 24 * time.Hour / most {
		<-s.after(wait)
		s.settle([]string{id})
		b, err := s.store.data.Brief(id)
		if err != nil {
			return
		}
		if open && b.Asked.IsZero() && b.Out() {
			open = false
			s.shareAfter(b)
		}
		if b.Step != istore.StepSending || b.Stopped {
			return
		}
		if wait *= 2; wait > most {
			if !open {
				return
			}
			wait = most
		}
	}
}

// settle reads how the briefs ids stand in Ghost, behind a recover, and
// tells Today when one changed. An email Ghost stopped stays said on its
// brief, and in a toast as it is found.
func (s *EtherTimes) settle(ids []string) {
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "brief").Str("stack", string(debug.Stack())).Msgf("reading Ghost stopped unexpectedly: %v", v)
		}
	}()
	changed := false
	for _, id := range ids {
		was, _ := s.store.data.Brief(id)
		now, err := s.publisher().Settle(context.Background(), id)
		if errors.Is(err, publish.ErrAborted) {
			if !was.Stopped {
				theLog.line(zerolog.WarnLevel, "brief").Msg("Ghost stopped sending a brief")
				sendStoppedEvent.to(s.tell, "Ghost stopped the email of the brief, so readers may not have it. Look at it in Ghost, which can try again.")
				changed = true
			}
			continue
		}
		if errors.Is(err, publish.ErrNeverArrived) {
			theLog.line(zerolog.WarnLevel, "brief").Msg("Ghost never got a brief, which is open again")
			sendStoppedEvent.to(s.tell, "Ghost never got the brief, so it did not go out, and nobody got an email. Press Publish to send it.")
			changed = true
			continue
		}
		if err != nil {
			theLog.line(zerolog.WarnLevel, "brief").Err(err).Msg("how a brief stands in Ghost could not be read")
		}
		if now.ID == "" {
			continue
		}
		if !was.Asked.IsZero() && now.Asked.IsZero() && now.Out() {
			theLog.line(zerolog.InfoLevel, "brief").Str("step", now.Step).Msg("Ghost had taken a brief it gave no answer to")
			sendNewsEvent.to(s.tell, "Ghost did take the brief after all. It goes out once, and there is nothing left to press.")
			changed = true
		}
		changed = changed || now.Step != was.Step || now.Link != was.Link || now.Stopped != was.Stopped
	}
	if changed {
		s.storiesChanged()
	}
}

// OpenBriefLink opens a brief that went out on the web, read from the
// brief, never taken from the window: its page on Substack beside Ghost's
// with substack, see store.Brief.Substack.
func (s *EtherTimes) OpenBriefLink(id string, substack bool) error {
	b, err := s.store.data.Brief(id)
	if err != nil {
		return err
	}
	link := b.Link
	if substack {
		link = b.Substack
	}
	if link == "" {
		return errors.New("the brief is not on the web yet")
	}
	return s.openWeb(link)
}

// OpenThread opens the first post of the brief's thread on network, as
// people name it, X or Farcaster, read from the brief, never taken from
// the window, see threadLink.
func (s *EtherTimes) OpenThread(id, network string) error {
	b, err := s.store.data.Brief(id)
	if err != nil {
		return err
	}
	for _, t := range b.Threads {
		if istore.NetworkTitle(t.Network) != network {
			continue
		}
		if link := threadLink(t); link != "" {
			return s.openWeb(link)
		}
	}
	return fmt.Errorf("the brief's thread on %s is not out yet", network)
}

// Substack has no way for an app to post, so with Substack in Settings
// Publish hands the brief to it by the clipboard: the subject, as a new
// post opens in the browser, then the email, which Tim pastes and sends
// from Substack, then Mark sent, which finds the post on the
// publication's feed. See internal/publish's handoff.go.

// substackHost is the publication's host by Settings, "" for none.
func (s *EtherTimes) substackHost() string {
	var host string
	s.store.data.Read(func(d *istore.Data) { host = d.Text(istore.SubstackAddress) })
	return host
}

// handed is the brief a mark is for: the newest, never one
// Today shows from before.
func (s *EtherTimes) handed() (string, error) {
	if _, err := s.open(); err != nil {
		return "", err
	}
	id := s.current()
	if id == "" {
		if s.shown() != "" {
			return "", publish.ErrOut
		}
		return "", errors.New("there is no brief yet")
	}
	return id, nil
}

// CopySubject puts the subject of the brief id, the one the preview
// shows, on the clipboard, whatever Settings publishes to, see
// publish.ForClipboard.
func (s *EtherTimes) CopySubject(id string) (review.Preview, error) {
	return s.sent(id, "copy subject", func(context.Context) error {
		post, _, err := s.publisher().ForClipboard(id, false)
		if err != nil {
			return err
		}
		if !s.copyText(post.Subject) {
			return errors.New("the clipboard did not take the subject")
		}
		return nil
	})
}

// CopyEmail puts the email of the brief id on the clipboard as formatted
// text, with its Markdown for a paste that takes only text. With Substack
// on, that hands the brief over, which Mark sent then waits for.
func (s *EtherTimes) CopyEmail(id string) (review.Preview, error) {
	return s.sent(id, "copy email", func(context.Context) error {
		post, md, err := s.publisher().ForClipboard(id, true)
		if err != nil {
			return err
		}
		if !s.copyRich(post.HTML, md) {
			return errors.New("the clipboard did not take the email")
		}
		return nil
	})
}

// Marked is how Mark sent ended: the preview after it, and Missing, why
// the post was not found on the feed, "" once the brief is marked sent,
// so the window asks before it marks it sent anyway.
type Marked struct {
	Preview review.Preview `json:"preview"`
	Missing string         `json:"missing"`
}

// MarkSent marks the brief sent once the publication's feed shows the
// post, or anyway when Tim said so after the feed did not.
func (s *EtherTimes) MarkSent(anyway bool) (Marked, error) {
	id, err := s.marked()
	if err != nil {
		return Marked{}, err
	}
	if id == s.newest() && s.working() {
		return Marked{}, errWorking
	}
	feed := s.substackFinder()
	var missing string
	p, err := s.sent(id, "mark sent", func(ctx context.Context) error {
		b, err := s.publisher().MarkSent(ctx, id, feed, anyway)
		if errors.Is(err, publish.ErrNotFound) || errors.Is(err, publish.ErrUnread) {
			// Either way Tim is asked whether it went.
			missing = err.Error()
			return nil
		}
		if err == nil {
			// Marked sent by hand, it went out now, so its thread is
			// posted as one sent now is. One found sent before a
			// collection keeps its thread for Post the rest.
			s.shareAfter(b)
		}
		return err
	})
	return Marked{Preview: p, Missing: missing}, err
}

// marked is the brief Mark sent is for: the one Today shows when its
// email was copied, even an earlier one whose day went by before it was
// marked sent, see store.Brief.Over, or else the newest.
func (s *EtherTimes) marked() (string, error) {
	if id := s.shown(); id != "" {
		if b, err := s.store.data.Brief(id); err == nil && b.Step == istore.StepEmailCopied {
			return id, nil
		}
	}
	return s.handed()
}

// substackFinder is the feed Mark sent reads, the publication's by
// Settings unless a test hands in its own.
func (s *EtherTimes) substackFinder() publish.Finder {
	if s.substackFeed != nil {
		return s.substackFeed
	}
	return substack.Feed{Client: sources.Client(), Host: s.substackHost}
}

// sentFromSubstack marks a brief sent, before a collection, when its
// email was copied and the feed shows the post: Tim sent it and did not
// press Mark sent. With Ghost on too, it is not sent until Ghost sent it,
// and only its page on Substack is kept, see publish.Look. That is the newest brief, or one its day left behind,
// see stories.Copied. A brief the feed does not show stays as it is: the
// collection adds to it on its own day, and starts the next brief on a
// later one, without its stories, see store.Brief.Over.
func (s *EtherTimes) sentFromSubstack(ctx context.Context) {
	ids, err := stories.Copied(s.store.data)
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "brief").Err(err).Msg("the briefs could not be read")
	}
	if len(ids) == 0 {
		return
	}
	feed := s.substackFinder()
	for _, id := range ids {
		sent, err := s.publisher().Look(ctx, id, feed)
		if err != nil {
			theLog.line(zerolog.InfoLevel, "brief").Err(err).Msg("a brief copied for Substack was not found sent before the collection")
			continue
		}
		theLog.line(zerolog.InfoLevel, "brief").Bool("marked_sent", sent).Msg("a brief copied for Substack was found sent before the collection")
	}
}

// copyRich puts html on the clipboard with text beside it, for a paste
// that takes only text. Tests put their own in its place.
func (s *EtherTimes) copyRich(html, text string) bool {
	if s.richClipboard != nil {
		return s.richClipboard(html, text)
	}
	return setRichClipboard(html, text, s.copyText)
}
