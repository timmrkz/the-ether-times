package store

import (
	"encoding/json"
	"errors"
	"hash/fnv"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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
// It holds IDs and numbers and no word of anybody's, so nothing of it is ever
// forgotten. What the user chooses is a line of the decision log and never one of
// these, or there would be two records of what they did.
type Choice struct {
	// Kind is what was asked, one of the kinds below, About what it was asked of,
	// and Of what there was to choose from.
	Kind  string   `json:"kind"`
	About string   `json:"about"`
	Of    []string `json:"of"`
	// Said is, for ChoiceAsks, the sentence each of Of gave, as ChoiceAnswers names
	// it, so what the user says of an answer reaches the tool that gave it.
	Said []string `json:"said,omitempty"`
	// Hints is what was known of each of Of before, as numbers whose meaning Way
	// counts: hints of another way teach nothing.
	Hints [][]float64 `json:"hints,omitempty"`
	Way   int         `json:"way,omitempty"`
	// Best is the place in Of of the one chosen, counted from 1, 0 for none
	// and -1 where whoever chose was sure of neither.
	Best int `json:"best"`
	// Took is, for ChoiceWorth, where several are chosen, the places of all of them,
	// the best first, which is Best.
	Took []int `json:"took,omitempty"`
	// Sure is how sure whoever chose was of it, from 0 to 1, and By who that was.
	Sure float64   `json:"sure"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
	// Doubted says that nobody went by Best: what the user taught spoke against it
	// when it was chosen, see memory.Trust, or it was found in all the app holds, see
	// research.FromEverywhere.
	Doubted bool `json:"doubted,omitempty"`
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
	// ChoiceAnswers is which sentence answers a question a story left open, About
	// the question, see AskedOf, and each of Of a sentence, see Sentence.ID.
	ChoiceAnswers = "answers"
	// ChoiceWorth is which of the questions a story, About, raised were worth asking,
	// each of Of a question, see AskedOf, in the order the language model raised them,
	// so its own first ones can be held against those taken. What came of them says
	// whether it was right, and the user, see Press.
	ChoiceWorth = "worth asking"
	// ChoiceMarks is which words of a sentence, Said, are the answer to a question,
	// About, each of Of where a piece of it stands, see Letters. Best is what the app had
	// marked, and what the user marked is the press's to say.
	ChoiceMarks = "marks"
)

// AskedOf names the question q of story in a Choice, by its words too: research
// taken back and run again counts its questions from 1 again.
func AskedOf(story string, q Question) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(q.Text))
	return story + "?" + strconv.Itoa(q.ID) + "." + strconv.FormatUint(uint64(h.Sum32()), 16)
}

// Sentence is what somebody wrote on a page, Title and Day the page's, empty
// where it does not say.
type Sentence struct {
	Words string    `json:"words"`
	Page  string    `json:"page"`
	Title string    `json:"title,omitempty"`
	Day   time.Time `json:"day,omitzero"`
	// Kind is the page's, Unnamed whom it never names, and Given the small facts in it
	// that the app knows whole, for the fact it becomes, see Fact.
	Kind    string   `json:"kind,omitempty"`
	Unnamed []string `json:"unnamed,omitzero"`
	Given   []Given  `json:"given,omitempty"`
	// Answer is where the answer to the question it is held for stands in Words, as the
	// reading model marked it, nothing where it was not sure or not asked.
	Answer Letters `json:"answer,omitzero"`
}

// In says f holds the sentence whole.
func (s Sentence) In(f Fact) bool { return f.Page == s.Page && strings.Contains(f.Quote, s.Words) }

// Sentence is f as a Choice names it.
func (f Fact) Sentence() Sentence { return Sentence{Words: f.Quote, Page: f.Page} }

// ID names the sentence in a Choice, which holds no word of anybody's.
func (s Sentence) ID() string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s.Page + "\n" + strings.Join(strings.Fields(s.Words), " ")))
	return strconv.FormatUint(h.Sum64(), 16)
}

// Who made a Choice.
const (
	ChosenByModel = "model"
	// ChosenByUser is one the user settled on Memory, see Press. No file holds
	// it: their press is a line of the decision log, and memory.Memory puts it
	// over what was chosen before.
	ChosenByUser = "user"
	// ChosenByWeights is one that what the app learned settled alone. It teaches
	// nothing, or the app would learn from its own guesses, but for one the user
	// put right since: its hints are what their act is about. A ChoiceWorth teaches by
	// what came of its questions, never by which it took.
	ChosenByWeights = "weights"
)

// LessonBriefs is how many briefs, the newest, the app learns from. The choices of
// any older one are kept all the same, for a way of learning nobody thought of yet.
const LessonBriefs = 60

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

// Links is the choices of the brief id between its stories and earlier ones, which
// a storyline is worked out from. They are asked of every brief there is, several
// times a research, so each brief's are read from its file once a run of the app.
func (s *Store) Links(id string) ([]Choice, error) {
	path, err := s.choicesPath(id)
	if err != nil {
		return nil, err
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	links, there := s.links[id]
	if !there {
		all, err := s.readChoices(path)
		if err != nil {
			return nil, err
		}
		links = slices.Clone(slices.DeleteFunc(all, func(c Choice) bool { return c.Kind != ChoiceGoesOn }))
		if s.links == nil {
			s.links = map[string][]Choice{}
		}
		s.links[id] = links
	}
	return slices.Clone(links), nil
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
	delete(s.links, id)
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
