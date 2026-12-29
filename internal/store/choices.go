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
// It holds IDs and numbers and no word of anybody's, so none of it is forgotten
// with the words, only once nothing learns from it, see LessonBriefs. What the
// user chooses is a line of the decision log and never one of these, or there
// would be two records of what they did.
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
	// Sure is how sure whoever chose was of it, from 0 to 1, and By who that was.
	Sure float64   `json:"sure"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
	// Doubted says that what the user taught spoke against Best when it was
	// chosen, so nobody went by it, see memory.Trust.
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
	// ChoiceWorth is which questions of a story, About, are worth asking, each of Of
	// a question, see AskedOf. Only the user has said so yet, see Press.
	ChoiceWorth = "worth asking"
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
	// Kind is the page's, and Unnamed whom it never names, for the fact it becomes,
	// see Fact.
	Kind    string   `json:"kind,omitempty"`
	Unnamed []string `json:"unnamed,omitzero"`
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
	// put right since: its hints are what their act is about.
	ChosenByWeights = "weights"
)

// LessonBriefs is how many briefs, the newest, the app learns from. The choices of
// any older one teach nobody. Forget keeps two of them: ChoiceGoesOn, the links a
// storyline is worked out from, and what the user pressed on, the rarest lessons
// there are, which nobody could work out again.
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

// forgetChoices leaves the brief id its links and what is in pressed, see
// LessonBriefs, and remembers it as done, so each is read once a run of the app.
func (s *Store) forgetChoices(id string, pressed map[Press]bool) error {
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
	left := slices.DeleteFunc(slices.Clone(all), func(c Choice) bool { return c.Kind != ChoiceGoesOn && !c.in(pressed) })
	if len(left) < len(all) {
		body, err := json.Marshal(left)
		if err != nil {
			return err
		}
		if err := fileio.WriteUnflushed(s.files, path, body); err != nil {
			return err
		}
	}
	if s.forgotten == nil {
		s.forgotten = map[string]bool{}
	}
	s.forgotten[id] = true
	return nil
}

// in says one of pressed is about c. A sentence a tool gave is pressed on as the
// answer it is, see Said.
func (c Choice) in(pressed map[Press]bool) bool {
	kind, of := c.Kind, c.Of
	if kind == ChoiceAsks {
		kind, of = ChoiceAnswers, c.Said
	}
	return slices.ContainsFunc(of, func(of string) bool { return pressed[Press{Kind: kind, About: c.About, Of: of}] })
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
	delete(s.forgotten, id)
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
