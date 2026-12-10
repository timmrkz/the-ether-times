package main

import (
	"context"
	"errors"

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

// current is the brief Today shows, "" while there is none.
func (s *EtherTimes) current() string {
	id, err := stories.Current(s.store.data)
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("the briefs could not be read")
	}
	return id
}

// Today is the brief as Today shows it: the stories in the brief, the
// undecided ones and those left out, and whether there is an act to undo.
func (s *EtherTimes) Today() (review.Today, error) {
	return s.review.Today(s.current())
}

// Story is one story as its pane shows it, with the items it was built
// from.
func (s *EtherTimes) Story(id string) (review.Story, error) {
	brief := s.current()
	if brief == "" {
		return review.Story{}, errors.New("there is no brief yet")
	}
	return s.review.Story(brief, id)
}

// acted is Today after an act, or the act's error.
func (s *EtherTimes) acted(err error) (review.Today, error) {
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "today").Err(err).Msg("an act on a story could not be kept")
		return review.Today{}, err
	}
	t, err := s.Today()
	if err == nil {
		todayEvent.to(s.tell, t)
	}
	return t, err
}

// Accept takes a story into the brief.
func (s *EtherTimes) Accept(id string) (review.Today, error) {
	return s.acted(s.review.Accept(s.current(), id))
}

// Reject leaves a story out of the brief.
func (s *EtherTimes) Reject(id string) (review.Today, error) {
	return s.acted(s.review.Reject(s.current(), id))
}

// Move moves a story of the brief up, -1, or down, 1, in its section.
func (s *EtherTimes) Move(id string, by int) (review.Today, error) {
	return s.acted(s.review.Move(s.current(), id, by))
}

// Place puts a story of the brief before another, or last for "", where a
// drag let go of it.
func (s *EtherTimes) Place(id, before string) (review.Today, error) {
	return s.acted(s.review.Place(s.current(), id, before))
}

// Note keeps the note on a story as it is typed or dictated.
func (s *EtherTimes) Note(id, text string) error {
	return s.review.Note(s.current(), id, text)
}

// NoteDone logs the note on a story once the field is left, and tells
// the window Today, which has an act more to undo.
func (s *EtherTimes) NoteDone(id string) error {
	if err := s.review.NoteDone(s.current(), id); err != nil {
		return err
	}
	s.storiesChanged()
	return nil
}

// SimulationNote keeps the note on a simulation as it is typed or
// dictated, see review.SimulationNote.
func (s *EtherTimes) SimulationNote(sim, text string) error {
	return s.review.SimulationNote(s.current(), sim, text)
}

// SimulationNoteDone logs the note on a simulation once its field is
// left, and tells the window Today, which has an act more to undo.
func (s *EtherTimes) SimulationNoteDone(sim string) error {
	if err := s.review.SimulationNoteDone(s.current(), sim); err != nil {
		return err
	}
	s.storiesChanged()
	return nil
}

// UndoAct takes back the last act on the brief, and RedoAct does the last
// act undone again.
func (s *EtherTimes) UndoAct() (review.Today, error) {
	_, err := s.review.Undo(s.current())
	return s.acted(err)
}

// RedoAct does the last act undone again.
func (s *EtherTimes) RedoAct() (review.Today, error) {
	_, err := s.review.Redo(s.current())
	return s.acted(err)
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
	u, err := s.review.ItemLink(s.current(), id, n)
	if err != nil {
		return err
	}
	if s.app == nil {
		return errors.New("there is no app to open it from")
	}
	return s.app.Browser.OpenURL(u)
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
