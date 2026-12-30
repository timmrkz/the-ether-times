package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine"
	"ethertimes/engine/reader"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Today: the stories of the brief, grouped and judged after each
// collection, and Tim's acts on them, see internal/stories and
// internal/review. Each binding asks the package and passes its answer
// on: an act gives Today as it is after it, so the window shows the act in
// the frame it was pressed in.

// editor is the work after a collection, with the local model the
// settings name when it is there to ask, and none when it is not, so the
// items are grouped by what they share and Today says why nothing is
// judged.
func (s *EtherTimes) editor() *stories.Editor {
	e := &stories.Editor{Store: s.store.data, Pages: s.pages, Drafting: s.redrafts.has, Slots: s.modelSlots}
	if s.askModel != nil {
		e.Model, e.Embed, e.Hold = asksTimed(func(ctx context.Context, a stories.Ask) (string, engine.Answer, error) {
			text, err := s.askModel(ctx, a)
			return text, engine.Answer{}, err
		}), s.embed, s.holdEmbed
		if s.marks != nil {
			e.HoldReader = func(context.Context) (stories.Read, func(), error) { return s.marks, func() {}, nil }
		}
		return e
	}
	opts := s.store.Settings().options()
	eng := engine.NewEngine(engineLog("stories"), s.store.machine)
	s.store.setUp(eng, &opts)
	// The embedding model groups by meaning when it is on this Mac, with
	// or without the language model.
	if engine.EmbeddingModel().Installed(engine.EmbeddingDir()) && s.store.machine.HasLlamaServer() {
		e.Embedder = engine.Embedder()
		e.Embed = func(ctx context.Context, texts []string) ([][]float32, error) {
			// Each start of the embedding model is a line of the log, with
			// how many texts it was asked and how long it took, so its
			// cost on the Mac is read off the runs: grouping's start and
			// the one after the drafts, see internal/stories/waits.go.
			started := time.Now()
			points, err := eng.Embed(ctx, opts.LLMServer, texts)
			theLog.line(zerolog.InfoLevel, "stories").Int("texts", len(texts)).Int64("ms", time.Since(started).Milliseconds()).Bool("failed", err != nil).Msg("the embedding model answered")
			return points, err
		}
		// While a Collect reads its sources, or a story is researched, the
		// model is held and asked again and again, see Editor.Asking. Who
		// holds it at the same time shares one server, see
		// engine.Embedding. Each answer is a line of the log, held marking
		// it as one of those.
		e.Hold = func(ctx context.Context) (stories.Embed, func(), error) {
			started := time.Now()
			m, err := eng.StartEmbedding(ctx, opts.LLMServer)
			theLog.line(zerolog.InfoLevel, "stories").Int64("ms", time.Since(started).Milliseconds()).Bool("failed", err != nil).Msg("the embedding model started to be asked again")
			if err != nil {
				return nil, nil, err
			}
			return func(ctx context.Context, texts []string) ([][]float32, error) {
				started := time.Now()
				points, err := m.Embed(ctx, texts)
				theLog.line(zerolog.InfoLevel, "stories").Int("texts", len(texts)).Int64("ms", time.Since(started).Milliseconds()).Bool("failed", err != nil).Bool("held", true).Msg("the embedding model answered")
				return points, err
			}, m.Stop, nil
		}
	}
	if engine.ReadingModel().Installed(engine.ReadingDir()) && s.store.machine.HasLlamaServer() {
		e.HoldReader = func(ctx context.Context) (stories.Read, func(), error) {
			started := time.Now()
			m, err := eng.StartReading(ctx, opts.LLMServer)
			theLog.line(zerolog.InfoLevel, "stories").Int64("ms", time.Since(started).Milliseconds()).Bool("failed", err != nil).Msg("the reading model started")
			if err != nil {
				return nil, nil, err
			}
			return func(ctx context.Context, question string, sentences []string) ([]reader.Mark, error) {
				started := time.Now()
				marks, err := m.Read(ctx, question, sentences)
				theLog.line(zerolog.InfoLevel, "stories").Int("sentences", len(sentences)).Int64("ms", time.Since(started).Milliseconds()).Bool("failed", err != nil).Msg("the reading model answered")
				return marks, err
			}, m.Stop, nil
		}
	}
	e.Same = s.sameEvent(e)
	if !s.hasModel(opts) {
		return e
	}
	e.Model = asksTimed(func(ctx context.Context, a stories.Ask) (string, engine.Answer, error) {
		answer, err := eng.Ask(ctx, opts, engine.Question{
			Messages:  a.Messages(),
			Schema:    []byte(a.Schema),
			MaxTokens: a.MaxTokens, Think: a.Think, Seed: a.Seed, Temperature: a.Temperature, Choices: a.Choices,
		})
		text := answer.Text
		if err == nil && a.Choices != nil {
			var odds []byte
			odds, err = json.Marshal(answer.Odds)
			text = string(odds)
		}
		return text, answer, err
	})
	return e
}

// askEnded is the log's line of one ask of the language model: which ask
// it was and which try, what it took, why the answer ended, stop, or
// length when it ran out of tokens, and whether it fitted what its caller
// reads. Nothing read how an answer ended, and no line said whose it was,
// so an answer cut off or thrown away looked like any other, as Tim's
// look for silent failures found on 25 December 2026. It holds counts and
// the app's own words, never what was asked or answered. span is the ask's
// line in timings.log, which says what its time went into, see timings.go.
func askEnded(span string, a stories.Ask, answer engine.Answer, fits bool, err error) {
	level := zerolog.InfoLevel
	if !fits && !errors.Is(err, context.Canceled) {
		level = zerolog.WarnLevel
	}
	line := theLog.line(level, "stories").Str("ask", a.Name).Str("prompt", a.Print()).Int("try", a.Try)
	if span != "" {
		line.Str("span", span)
	}
	// One that thought until its tokens were spent wrote nothing, and how it
	// ended is what says so.
	if err == nil || answer.Finish != "" {
		line.Str("ended", answer.Finish).Int64("ms", answer.Took.Milliseconds()).
			Int("read", answer.PromptTokens).Int("wrote", answer.Written).Int("kept", answer.Kept).
			Int("guessed", answer.Guessed).Int("right", answer.Right)
	}
	if err != nil {
		line.Err(err).Msg("the language model gave no answer")
		return
	}
	line.Bool("fits", fits).Msg("the language model answered")
}

// hasModel says the language model opts name and llama-server are both
// there to run.
func (s *EtherTimes) hasModel(opts engine.Options) bool {
	if opts.LLMURL != "" {
		return true
	}
	model := opts.LLMModel
	if model == "" {
		found, err := engine.DefaultLocalModel()
		if err != nil {
			return false
		}
		model = found
	}
	if _, err := s.store.files.Stat(model); err != nil {
		return false
	}
	return s.store.machine.HasLlamaServer()
}

// current is the brief the work is on, the one not sent yet, "" while
// there is none: the one a test email and Publish send, and whose checks
// run.
func (s *EtherTimes) current() string {
	id, err := stories.Current(s.store.data)
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("the briefs could not be read")
	}
	return id
}

// newest is the newest brief, the one Today shows unless an earlier day
// was chosen by the arrows or the calendar, see stories.Shown.
func (s *EtherTimes) newest() string {
	id, err := stories.Shown(s.store.data)
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("the briefs could not be read")
	}
	return id
}

// viewing is the earlier brief chosen with the arrows or the calendar
// beside the date, and the newest brief when it was chosen. A newer
// brief opened since, by a collection, ends the choice, so Today goes
// on to the new work by itself.
type viewing struct {
	mu     sync.Mutex
	id     string
	newest string
	// seq counts the choices, see review.Today's View.
	seq int
}

// shown is the brief Today shows: the one chosen by the arrows or the calendar, or
// the newest, also once it went out. Reads and acts go to it, and the
// store refuses an act on any but the newest, see store.UpdateOpen.
func (s *EtherTimes) shown() string {
	id, _ := s.shownOf(s.newest())
	return id
}

// shownOf is shown with the newest brief already read, so an act reads
// the briefs folder once, and the count of choices it was read under.
func (s *EtherTimes) shownOf(newest string) (string, int) {
	s.viewing.mu.Lock()
	defer s.viewing.mu.Unlock()
	if s.viewing.id != "" && s.viewing.newest == newest {
		return s.viewing.id, s.viewing.seq
	}
	s.viewing.id, s.viewing.newest = "", ""
	return newest, s.viewing.seq
}

// newestAgain ends a choice of an earlier brief, so Today shows the
// newest, and says whether there was one. The count of choices moves on,
// so a Today told under the choice is dropped by the window.
func (s *EtherTimes) newestAgain() bool {
	s.viewing.mu.Lock()
	defer s.viewing.mu.Unlock()
	if s.viewing.id == "" {
		return false
	}
	s.viewing.id, s.viewing.newest = "", ""
	s.viewing.seq++
	return true
}

// open is the brief Today shows, refused with store.ErrEarlier when it
// is not the newest, for what would start slow work on it first, a
// redraft or a publish. Every other act on it is refused by the store
// itself, see store.UpdateOpen.
func (s *EtherTimes) open() (string, error) {
	newest := s.newest()
	if id, _ := s.shownOf(newest); id != newest {
		return "", istore.ErrEarlier
	}
	return newest, nil
}

// writtenOn is the brief words were typed on, as the window names it,
// rather than the brief Today shows when the call comes: H pressed right
// after a note shows another brief first, and the pane, going, logs the
// note and leaves the story after that, issue #77, and a Collect that
// opened the next brief put yesterday's subject on it, issue #570. Only
// the newest brief takes words, so the name is checked against it and
// never reaches the store as it is.
func (s *EtherTimes) writtenOn(brief string) (string, error) {
	if newest := s.newest(); brief != newest {
		return "", istore.ErrEarlier
	}
	return brief, nil
}

// ShowBrief shows the brief id on Today, "" or the newest for the
// newest, as the arrows and the calendar by the date ask. The ID is
// checked against the briefs there are, never taken from the window as
// it is.
func (s *EtherTimes) ShowBrief(id string) (review.Today, error) {
	ids, err := s.store.data.Briefs()
	if err != nil {
		return review.Today{}, err
	}
	if id != "" && !slices.Contains(ids, id) {
		return review.Today{}, fmt.Errorf("there is no brief of %q", id)
	}
	newest := s.newest()
	s.viewing.mu.Lock()
	if id == newest {
		id = ""
	}
	s.viewing.id, s.viewing.newest = id, newest
	if id == "" {
		s.viewing.newest = ""
	}
	s.viewing.seq++
	s.viewing.mu.Unlock()
	t, err := s.Today()
	if err == nil {
		s.settleShown(t)
	}
	return t, err
}

// Today is the brief as Today shows it: the stories in the brief, the
// queued ones and the rejected, and whether there is an act to undo.
func (s *EtherTimes) Today() (review.Today, error) {
	// The window listens once it asks, so the research a Relaunch ended
	// starts now, see researchAtStart.
	s.resuming.run()
	s.damage.listen()
	s.todayMade.mu.Lock()
	defer s.todayMade.mu.Unlock()
	id, view := s.shownOf(s.newest())
	t, err := s.review.Today(id)
	for errors.Is(err, istore.ErrDamaged) {
		// It is no brief from now on, so the newest of the others shows.
		s.newestAgain()
		id, view = s.shownOf(s.newest())
		t, err = s.review.Today(id)
	}
	t.View = view
	s.todayMade.n++
	t.Made = s.todayMade.n
	return t, err
}

// made counts what the app made for the window, under the lock it is
// made in, so a later count holds what an earlier one did, see
// review.Today's Made.
type made struct {
	mu sync.Mutex
	n  int64
}

// Story is one story as its pane shows it, with the items it was built
// from.
func (s *EtherTimes) Story(id string) (review.Story, error) {
	brief := s.shown()
	if brief == "" {
		return review.Story{}, errors.New("there is no brief yet")
	}
	st, err := s.review.Story(brief, id)
	if err == nil && st.Group == review.GroupBrief {
		// Its checks show in its pane: those that ask the model and the
		// web run on what changed, and tell the window as they land.
		s.checking.run(s, brief)
	}
	return st, err
}

// acted is Today after an act, or the act's error, which the press the
// act came from takes as its answer. The window is not told it too: it
// read and drew Today twice for every act, once as told and once as
// answered, see issue 225. The email in Preview is told when the act
// changed it, see previewAgain. A story the act took into the brief
// gets its drafts, see afterAct.
func (s *EtherTimes) acted(err error) (review.Today, error) {
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("an act on a story could not be kept")
		return review.Today{}, err
	}
	t, err := s.Today()
	if err == nil {
		s.previewAgain()
		s.afterAct(t)
	}
	return t, err
}

// worked is acted for work that ends by itself, research and drafting,
// and for an act no press waits on, a story left as it came: the window
// is told Today too, since nothing may ask for it, a story taken in being
// researched with no press, or the press was answered minutes ago.
func (s *EtherTimes) worked(err error) (review.Today, error) {
	t, err := s.acted(err)
	if err == nil {
		todayEvent.to(s.tell, t)
	}
	return t, err
}

// Accept marks a story done and puts it under the stories done in its
// list, see review.Accept. While Research or Write works on the story, or
// waits its turn, it is not marked done, as Tim asked on 23 December 2026:
// Done shows that it waits, and a press that came before the window heard
// of that work changes nothing. The drafting after a Collect is held back
// by the window alone.
func (s *EtherTimes) Accept(id string) (review.Today, error) {
	brief := s.shown()
	if s.redrafts.has(brief, id) {
		theLog.line(zerolog.InfoLevel, "today").Msg("a story worked on was not marked done")
		return s.Today()
	}
	return s.acted(s.review.Accept(brief, id))
}

// TakeIn takes a story into the brief, keeping its Done, as a drop on
// Brief's tab and A do. A story the app took in before is Tim's from
// then on, see appPicks.
func (s *EtherTimes) TakeIn(id string) (review.Today, error) {
	brief := s.shown()
	err := s.review.TakeIn(brief, id)
	if err == nil {
		s.appPicks.forget(brief + "/" + id)
	}
	return s.acted(err)
}

// Reject leaves a story out of the brief. The research the app started
// by itself on a story it took in ends with it, see afterAct.
func (s *EtherTimes) Reject(id string) (review.Today, error) {
	return s.acted(s.review.Reject(s.shown(), id))
}

// RemoveStory takes a story of Tim's own away, see review.Remove.
func (s *EtherTimes) RemoveStory(id string) (review.Today, error) {
	return s.acted(s.review.Remove(s.shown(), id))
}

// Queue puts a story in Queued, for the next brief to start with, as Q,
// the Queue button and a drag onto its tab do.
func (s *EtherTimes) Queue(id string) (review.Today, error) {
	return s.acted(s.review.Queue(s.shown(), id))
}

// Reopen takes back a Reject or a Queue, see review.Reopen.
func (s *EtherTimes) Reopen(id string) (review.Today, error) {
	return s.acted(s.review.Reopen(s.shown(), id))
}

// Undone takes the Done mark off a story and leaves it where it is,
// Done pressed again, see review.Undone.
func (s *EtherTimes) Undone(id string) (review.Today, error) {
	return s.acted(s.review.Undone(s.shown(), id))
}

// SetMain chooses the item a story's headline links to.
func (s *EtherTimes) SetMain(id, item string) (review.Today, error) {
	return s.acted(s.review.SetMain(s.shown(), id, item))
}

// FixLink gives the main source of a story the link Tim typed, on its
// pane, see review.FixLink.
func (s *EtherTimes) FixLink(id, link string) (review.Today, error) {
	err := s.review.FixLink(s.shown(), id, link)
	if errors.Is(err, review.ErrNotALink) {
		// A link typed wrong is said at the field, and is no failure of
		// the app to keep in its log.
		return review.Today{}, err
	}
	return s.acted(err)
}

// Split takes a source out of a story into a story of its own, in the list to
// it was let go over, see review.Split, and runs the work after a collection
// again, so the judge reads the new story and the one it left.
func (s *EtherTimes) Split(id, item, to string) (review.Today, error) {
	brief := s.shown()
	st, err := s.review.Split(brief, id, item, to, s.redrafts.has(brief, id))
	if err == nil {
		theLog.line(zerolog.InfoLevel, "today").Str("story", id).Str("fresh", st.Story).Str("to", to).Bool("drafts_went", st.Untold).Msg("a source was taken out of a story")
		s.parted(brief, st)
	}
	t, err := s.acted(err)
	if err == nil {
		s.collecting.redo()
	}
	return t, err
}

// parted sees to the work on the story of brief the act st took a source out of,
// or gave it back to. Research or a Write that runs or waits was begun from the
// sources before, so it begins again on the story as it is now. A story whose
// drafts went with the source is researched by itself as one taken in is, if it
// is in the brief, see afterAct.
func (s *EtherTimes) parted(brief string, st review.Step) {
	if st.Untold {
		s.askAgain(brief, st.From)
	}
	s.redrafts.over(brief, st.From)
}

// Merge puts the story gone into the story keep, as a row dropped on the
// sources of the story open on the pane does, see review.Merge, and runs
// the work after a collection again, so the judge reads the story that
// took the other in.
func (s *EtherTimes) Merge(keep, gone string) (review.Today, error) {
	err := s.review.Merge(s.shown(), keep, gone)
	t, err := s.acted(err)
	if err == nil {
		s.collecting.redo()
	}
	return t, err
}

// Connectable is the stories of other days the search on a story's pane
// offers, see review.Connectable.
func (s *EtherTimes) Connectable(id string) ([]review.Connectable, error) {
	return s.review.Connectable(s.shown(), id)
}

// Connect makes the story id and the story other of the brief in one running
// story, see review.Connect.
func (s *EtherTimes) Connect(id, in, other string) (review.Today, error) {
	return s.acted(s.review.Connect(s.shown(), id, in, other))
}

// Disconnect takes the story other of the brief in out of the running story
// the story id is in, or id itself, see review.Disconnect.
func (s *EtherTimes) Disconnect(id, in, other string) (review.Today, error) {
	return s.acted(s.review.Disconnect(s.shown(), id, in, other))
}

// Move moves a story of the brief up, -1, or down, 1, in its order.
func (s *EtherTimes) Move(id string, by int) (review.Today, error) {
	return s.acted(s.review.Move(s.shown(), id, by))
}

// Place puts a story before another of its list, or last for "", where a
// drag let go of it: the brief or Queued. Rejected takes no drag.
func (s *EtherTimes) Place(id, before string) (review.Today, error) {
	return s.acted(s.review.Place(s.shown(), id, before))
}

// AddStory adds a story of Tim's own under group, Brief or Queued,
// and gives its ID, for the window to open it once it read Today
// again, see review.Add.
func (s *EtherTimes) AddStory(group string) (string, error) {
	id, err := s.review.Add(s.shown(), group)
	if _, err := s.acted(err); err != nil {
		return "", err
	}
	return id, nil
}

// LeaveStory is said when the pane of a story closes or gives its place
// to another: a story of Tim's own left as it came is taken back, see
// review.Leave, and the window is told Today only then.
func (s *EtherTimes) LeaveStory(brief, id string) error {
	on, err := s.writtenOn(brief)
	if err != nil {
		return err
	}
	gone, err := s.review.Leave(on, id)
	if err != nil || !gone {
		return err
	}
	_, err = s.worked(nil)
	return err
}

// Note keeps the note on a story as it is typed or dictated, on the
// brief it was written on, see writtenOn. The checks wait until it is
// left, see checking.hold.
func (s *EtherTimes) Note(brief, id, text string) error {
	on, err := s.writtenOn(brief)
	if err != nil {
		return err
	}
	s.checking.hold(id)
	return s.review.Note(on, id, text)
}

// NoteDone logs the note on a story once the field is left, or its pane
// goes, and answers with Today, which has an act more to undo, see
// logged.
func (s *EtherTimes) NoteDone(brief, id string) (review.Today, error) {
	defer s.checking.rest(s, brief, id)
	on, err := s.writtenOn(brief)
	if err != nil {
		return review.Today{}, err
	}
	t, err := s.logged(s.review.NoteDone(on, id))
	if err == nil {
		// The user's words are checked against the note too.
		s.checkWords(on, id)
	}
	return t, err
}

// logged is Today once words typed were logged, or the error of that. It
// is the answer rather than told, as after an act, see acted: the window
// shows what was typed by itself until Today holds it, and takes the one
// for the other in one step, which it could not with the two on ways of
// their own. No story moved, so nothing is researched for it.
func (s *EtherTimes) logged(err error) (review.Today, error) {
	if err != nil {
		return review.Today{}, err
	}
	t, err := s.Today()
	if err == nil {
		s.previewAgain()
	}
	return t, err
}

// UndoAct takes back the last act on the brief, and RedoAct does the last
// act undone again. Either may bring words of the user's back, which the
// log keeps without the marks a check put on them, see checkWords.
func (s *EtherTimes) UndoAct() (review.Today, error) {
	st, err := s.review.Undo(s.shown())
	if err == nil {
		stepped("an act was undone", st)
		s.undid(st)
		s.checkStep(st)
	}
	return s.acted(err)
}

// undid ends the research that the act st, which Undo took back, started
// by taking its story into the brief, see redrafts.left, and lets taking
// it in once more research it then. An act on another story, or one that
// left this one where it was, ends nothing, issue 495: every story taken
// in and moved to Queued since lost its research to any Z.
func (s *EtherTimes) undid(st review.Step) {
	brief := s.shown()
	switch {
	case st.Untold:
		// Its drafts are back, so the research the split started ends, and
		// what ran before it begins again from every source.
		if s.redrafts.left(brief, st.From, st.Seq) {
			theLog.line(zerolog.InfoLevel, "research").Msg("the research of a story ended, as Undo gave it its source and its drafts back")
		}
		s.redrafts.over(brief, st.From)
	case st.From != "":
		s.parted(brief, st)
	}
	if !st.TookOut {
		return
	}
	if s.redrafts.left(brief, st.Story, st.Seq) {
		s.askAgain(brief, st.Story)
		theLog.line(zerolog.InfoLevel, "research").Msg("the research of a story taken in ended, as Undo took back its taking in")
	}
}

// RedoAct does the last act undone again.
func (s *EtherTimes) RedoAct() (review.Today, error) {
	st, err := s.review.Redo(s.shown())
	if err == nil {
		stepped("an act was done again", st)
		if st.From != "" {
			s.parted(s.shown(), st)
		}
		s.checkStep(st)
	}
	return s.acted(err)
}

// checkStep checks the user's words of the story of st again, which connecting
// two stories left as they were.
func (s *EtherTimes) checkStep(st review.Step) {
	if st.Did() && st.Story != "" && !st.OfRunning() {
		s.checkWords(s.shown(), st.Story)
	}
}

// stepped logs the act Undo or Redo took, by its name, step, and the ids
// of its stories, never their words, so a report tells which act Z or
// Shift Z took back, a merge too, see issue 135. The line's act is the
// press it came from, as on every line. Nothing to take is no line.
func stepped(msg string, st review.Step) {
	if !st.Did() {
		return
	}
	line := theLog.line(zerolog.InfoLevel, "today").Str("step", st.Act).Str("story", st.Story)
	if st.Gone != "" {
		line = line.Str("gone", st.Gone)
	}
	line.Msg(msg)
}

// storiesChanged tells the window Today as it is, once the work after a
// collection changed the stories, or a setting the brief reads changed,
// see SetEditorSetting.
func (s *EtherTimes) storiesChanged() {
	t, err := s.Today()
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("Today could not be read")
		return
	}
	todayEvent.to(s.tell, t)
	s.previewAgain()
}

// OpenReadPage opens a page research read on a story, as the line at
// the foot of its pane lists it, in the browser: one the story's
// research kept, see review.ReadLink, or one the run going now kept,
// which the story keeps only once the run ends.
func (s *EtherTimes) OpenReadPage(id, link string) error {
	brief := s.shown()
	if s.reads.read(s.store.data.Home, brief, id, link) {
		u, err := review.WebLink(link)
		if err != nil {
			return err
		}
		return s.openWeb(u)
	}
	u, err := s.review.ReadLink(brief, id, link)
	if err != nil {
		return err
	}
	return s.openWeb(u)
}

// OpenItem opens item n of a story, as its pane lists them under
// Sources, in the browser. The address is read from the brief, never
// taken from the window, see review.ItemLink.
func (s *EtherTimes) OpenItem(id string, n int) error {
	u, err := s.review.ItemLink(s.shown(), id, n)
	if err != nil {
		return err
	}
	return s.openWeb(u)
}
