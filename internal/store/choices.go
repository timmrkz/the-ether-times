package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// ChoicesFile is the file in a brief's folder that holds what was chosen among a
// few for it, see Choice.
const ChoicesFile = "choices.json"

// Choice is one choice among a few, or none of them: which post tells the same
// event, which earlier story one goes on from. It is the one thing the app learns
// from, whatever is chosen: By says who chose, so what is learned can be held to
// the choices of others it never saw, and a new way of learning can be tried on
// all there are.
//
// It holds IDs and numbers and no word of anybody's, so nothing of it is
// forgotten with the words. What the user chooses is a line of the decision log
// and never one of these, or there would be two records of what they did.
type Choice struct {
	// Kind is what was asked, one of the kinds below, About what it was asked of,
	// and Of what there was to choose from.
	Kind  string   `json:"kind"`
	About string   `json:"about"`
	Of    []string `json:"of"`
	// Hints is what was known of each of Of before, as numbers whose meaning Way
	// counts: hints of another way teach nothing.
	Hints [][]float64 `json:"hints,omitempty"`
	Way   int         `json:"way,omitempty"`
	// Best is the place in Of of the one chosen, counted from 1, 0 for none.
	Best int `json:"best"`
	// Sure is how sure whoever chose was of it, from 0 to 1, and By who that was.
	Sure float64   `json:"sure"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

// The kinds of Choice.
const (
	// ChoiceEvent is whether a post tells the same event as another.
	ChoiceEvent = "same event"
	// ChoiceAsks is which sentence of the tools was taken as the answer to a
	// question, Of the name of the tool of each one shown, never whom it was asked
	// about, which may be an address somebody posted.
	ChoiceAsks = "asks"
	// ChoiceGoesOn is which earlier story a story goes on from, and ChoiceKnown
	// which sentence found for its storyline before its reader needs, each of Of a
	// story and the number of the fact, see Known.ID.
	ChoiceGoesOn = "goes on"
	ChoiceKnown  = "known before"
)

// Who made a Choice.
const (
	ChosenByModel = "model"
	// ChosenByWeights is one that what the app learned settled alone. It teaches
	// nothing, or the app would learn from its own guesses, but for one the user
	// put right since: its hints are what their act is about.
	ChosenByWeights = "weights"
	// ChosenByUser is one the user pressed an answer to. No file holds it: it is
	// a line of the decision log, read as a choice beside the others.
	ChosenByUser = "user"
)

// choicesMostBytes is the most the file is read to: a day of 1,000 choices is
// about 300 KB.
const choicesMostBytes = 16 << 20

func (s *Store) choicesPath(brief string) (string, error) {
	path, err := s.briefPath(brief)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), ChoicesFile), nil
}

// Choices is what was chosen for the brief id, none where there is no file or
// one that cannot be read: the brief goes on without it, and what is chosen next
// starts it again.
func (s *Store) Choices(id string) ([]Choice, error) {
	path, err := s.choicesPath(id)
	if err != nil {
		return nil, err
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.readChoices(path)
}

func (s *Store) readChoices(path string) ([]Choice, error) {
	info, err := s.files.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.Size() > choicesMostBytes {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	raw, err := afero.ReadFile(s.files, path)
	if err != nil {
		return nil, err
	}
	var out []Choice
	if json.Unmarshal(raw, &out) != nil {
		return nil, nil //nolint:nilerr // Damaged, and started again.
	}
	return out, nil
}

// AddChoices keeps what was chosen for the brief id, after what is kept.
func (s *Store) AddChoices(id string, chosen []Choice) error {
	if len(chosen) == 0 {
		return nil
	}
	path, err := s.choicesPath(id)
	if err != nil {
		return err
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	all, err := s.readChoices(path)
	if err != nil {
		return err
	}
	body, err := json.Marshal(append(all, chosen...))
	if err != nil {
		return err
	}
	return fileio.WriteUnflushed(s.files, path, body)
}
