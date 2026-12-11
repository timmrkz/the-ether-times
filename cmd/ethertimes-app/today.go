package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/rs/zerolog"

	"ethertimes/engine"
	"ethertimes/internal/review"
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
	e := &stories.Editor{Store: s.store.data}
	if s.askModel != nil {
		e.Model = s.askModel
		return e
	}
	opts := s.store.Settings().options()
	if !s.hasModel(opts) {
		return e
	}
	eng := engine.NewEngine(engineLog("stories", ""), s.store.machine)
	s.store.setUp(eng, &opts)
	e.Model = func(ctx context.Context, a stories.Ask) (string, error) {
		answer, err := eng.Ask(ctx, opts, engine.Question{
			Messages:  []engine.Message{{Role: "system", Content: a.System}, {Role: "user", Content: a.User}},
			Schema:    []byte(a.Schema),
			MaxTokens: a.MaxTokens, Seed: a.Seed, Temperature: a.Temperature,
		})
		return answer.Text, err
	}
	return e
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
// was chosen in the title bar, see stories.Shown.
func (s *EtherTimes) newest() string {
	id, err := stories.Shown(s.store.data)
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("the briefs could not be read")
	}
	return id
}

// viewing is the earlier brief chosen with the arrows or the calendar
// in the title bar, and the newest brief when it was chosen. A newer
// brief opened since, by a collection, ends the choice, so Today goes
// on to the new work by itself.
type viewing struct {
	mu     sync.Mutex
	id     string
	newest string
}

// shown is the brief Today shows: the one chosen in the title bar, or
// the newest, also once it went out. Reads go to it, and acts to the
// brief open for work, see open.
func (s *EtherTimes) shown() string {
	return s.shownOf(s.newest())
}

// shownOf is shown with the newest brief already read, so an act reads
// the briefs folder once.
func (s *EtherTimes) shownOf(newest string) string {
	s.viewing.mu.Lock()
	defer s.viewing.mu.Unlock()
	if s.viewing.id != "" && s.viewing.newest == newest {
		return s.viewing.id
	}
	s.viewing.id, s.viewing.newest = "", ""
	return newest
}

// errEarlier refuses an act on an earlier brief, which Today only shows.
var errEarlier = errors.New("an earlier brief is only read. Go to the newest with the arrow beside the date")

// open is the brief every act goes to: the one shown, when it is the
// newest. A brief that went out takes no act either: the store refuses
// every change to it but publishing's, see store.UpdateOpen, so work
// still running at the send writes nothing into it.
func (s *EtherTimes) open() (string, error) {
	newest := s.newest()
	if s.shownOf(newest) != newest {
		return "", errEarlier
	}
	return newest, nil
}

// on runs an act on the brief open for work, see open.
func (s *EtherTimes) on(act func(brief string) error) error {
	id, err := s.open()
	if err != nil {
		return err
	}
	return act(id)
}

// ShowBrief shows the brief id on Today, "" or the newest for the
// newest, as the arrows and the calendar in the title bar ask. The ID is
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
	s.viewing.mu.Unlock()
	t, err := s.Today()
	if err == nil {
		s.settleShown(t)
	}
	return t, err
}

// Today is the brief as Today shows it: the stories in the brief, the
// undecided ones and those left out, and whether there is an act to undo.
func (s *EtherTimes) Today() (review.Today, error) {
	return s.review.Today(s.shown())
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

// acted is Today after an act, or the act's error. A story the act took
// into the brief gets its drafts, see afterAct.
func (s *EtherTimes) acted(err error) (review.Today, error) {
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("an act on a story could not be kept")
		return review.Today{}, err
	}
	t, err := s.Today()
	if err == nil {
		todayEvent.to(s.tell, t)
		s.afterAct(t)
	}
	return t, err
}

// Accept takes a story into the brief.
func (s *EtherTimes) Accept(id string) (review.Today, error) {
	return s.acted(s.on(func(b string) error { return s.review.Accept(b, id) }))
}

// TakeIn takes a story into the brief, not done, as a drop on Brief's
// tab and A do.
func (s *EtherTimes) TakeIn(id string) (review.Today, error) {
	return s.acted(s.on(func(b string) error { return s.review.TakeIn(b, id) }))
}

// Reject leaves a story out of the brief.
func (s *EtherTimes) Reject(id string) (review.Today, error) {
	return s.acted(s.on(func(b string) error { return s.review.Reject(b, id) }))
}

// Undecide puts a story in Undecided, as a drag onto its tab does.
func (s *EtherTimes) Undecide(id string) (review.Today, error) {
	return s.acted(s.on(func(b string) error { return s.review.Undecide(b, id) }))
}

// Reopen takes back a Done or a Reject, so the votes place the story.
func (s *EtherTimes) Reopen(id string) (review.Today, error) {
	return s.acted(s.on(func(b string) error { return s.review.Reopen(b, id) }))
}

// SetMain chooses the item a story's headline links to.
func (s *EtherTimes) SetMain(id, item string) (review.Today, error) {
	return s.acted(s.on(func(b string) error { return s.review.SetMain(b, id, item) }))
}

// Move moves a story of the brief up, -1, or down, 1, in its order.
func (s *EtherTimes) Move(id string, by int) (review.Today, error) {
	return s.acted(s.on(func(b string) error { return s.review.Move(b, id, by) }))
}

// Place puts a story of the brief before another, or last for "", where a
// drag let go of it.
func (s *EtherTimes) Place(id, before string) (review.Today, error) {
	return s.acted(s.on(func(b string) error { return s.review.Place(b, id, before) }))
}

// Note keeps the note on a story as it is typed or dictated.
func (s *EtherTimes) Note(id, text string) error {
	return s.on(func(b string) error { return s.review.Note(b, id, text) })
}

// NoteDone logs the note on a story once the field is left, and tells
// the window Today, which has an act more to undo.
func (s *EtherTimes) NoteDone(id string) error {
	if err := s.on(func(b string) error { return s.review.NoteDone(b, id) }); err != nil {
		return err
	}
	s.storiesChanged()
	return nil
}

// UndoAct takes back the last act on the brief, and RedoAct does the last
// act undone again.
func (s *EtherTimes) UndoAct() (review.Today, error) {
	return s.acted(s.on(func(b string) error {
		_, err := s.review.Undo(b)
		return err
	}))
}

// RedoAct does the last act undone again.
func (s *EtherTimes) RedoAct() (review.Today, error) {
	return s.acted(s.on(func(b string) error {
		_, err := s.review.Redo(b)
		return err
	}))
}

// storiesChanged tells the window Today as it is, once the work after a
// collection changed the stories.
func (s *EtherTimes) storiesChanged() {
	t, err := s.Today()
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("Today could not be read")
		return
	}
	todayEvent.to(s.tell, t)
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

// SimulationsSay is what Settings says under Simulations: how long the
// last simulations took, beside their number, and how often the default
// agreed with what Tim published, over the last briefs and per lens.
type SimulationsSay struct {
	Timing    stories.Timing    `json:"timing"`
	Agreement stories.Agreement `json:"agreement"`
}

// Simulations is what Settings says under Simulations.
func (s *EtherTimes) Simulations() (SimulationsSay, error) {
	timing, err := stories.SimulationTiming(s.store.data)
	if err != nil {
		return SimulationsSay{}, err
	}
	agreement, err := stories.AgreementOf(s.store.data)
	if err != nil {
		return SimulationsSay{}, err
	}
	if agreement.Lenses == nil {
		agreement.Lenses = []stories.LensAgreement{}
	}
	return SimulationsSay{Timing: timing, Agreement: agreement}, nil
}
