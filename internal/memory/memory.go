// Package memory is what the app learns of the stories it told from small tasks,
// which it tries itself and the user corrects, one question each, as they laid
// out on 28 December 2026: "that can be learned, that the app can try itself,
// that I can help steer. It's very simple."
//
//   - Storyline: does the later story continue the earlier one?
//   - Answer: does this story answer the question?
//   - Stranger: which of four headlines does not belong with the others?
//
// Stories they put together are the ones a stranger is mixed among. Whether a
// question makes sense was a fourth. They found it "full of ambiguity", and of
// the questions research asked of its own the ones whose answer was sent read
// no better than the others.
//
// The app answers a case before the user sees it, twice, with the same words:
// once with what they said of cases like it, and once without. So their answer
// says whether it learns, see Score. A press on Today that says the same of two
// stories teaches as much.
//
// It is tried in the Laboratory, see
// docs/decisions/2026-12-28-a-memory-of-questions.md.
package memory

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/store"
)

// Task is one of the things the app learns.
type Task string

// The tasks, as the window and the file name them.
const (
	Storyline Task = "storyline"
	Answer    Task = "answer"
	Stranger  Task = "stranger"
)

// Tasks is every task, in the order the page shows them.
func Tasks() []Task { return []Task{Storyline, Answer, Stranger} }

// What is said of a case: Yes or No, and of Stranger the place of the headline,
// from 1 to strangers. 0 is nothing said.
const (
	Yes       = 1
	No        = 2
	strangers = 4
)

func (t Task) most() int {
	if t == Stranger {
		return strangers
	}
	return No
}

// Story names a story and the brief that tells it.
type Story struct {
	Brief string `json:"brief"`
	Story string `json:"story"`
}

// Case is one thing to answer, with what the app said of it and what the user
// did.
type Case struct {
	Task Task `json:"task"`
	// Stories are the earlier and the later one of a Storyline, the one story of
	// Answer, and the four of Stranger as they stand on the page.
	Stories []Story `json:"stories"`
	// Question is that of Answer, and Of the story that raised it. Of
	// Stranger is the story the others were found by.
	Question string `json:"question,omitempty"`
	Of       string `json:"of,omitempty"`
	// Taught is what the app said knowing Lessons things the user had said, and
	// Alone what it said knowing none.
	Taught  int       `json:"taught"`
	Alone   int       `json:"alone"`
	Lessons int       `json:"lessons"`
	At      time.Time `json:"at"`
	// Said is what the user said, and SaidAt when.
	Said   int       `json:"said,omitempty"`
	SaidAt time.Time `json:"said_at,omitzero"`
}

// Key names the case, the same one each time it is made. There is one Stranger
// for each story, since those closest to it change with every brief. It holds
// none of the words of a question, since the app's log says it.
func (c Case) Key() string {
	if c.Task == Stranger {
		return string(c.Task) + "/" + c.Of
	}
	parts := []string{string(c.Task)}
	for _, s := range c.Stories {
		parts = append(parts, s.Story)
	}
	if c.Question != "" {
		parts = append(parts, strconv.FormatUint(mixed(c.Question), 36))
	}
	return strings.Join(parts, "/")
}

// held is the memory as it is kept, in memory.json.
type held struct {
	Cases []Case `json:"cases"`
}

func (h held) find(key string) int {
	return slices.IndexFunc(h.Cases, func(c Case) bool { return c.Key() == key })
}

// Memory is the one that reads and writes the file. A growth and an answer may
// come at once.
type Memory struct {
	Store *store.Store
	mu    sync.Mutex
	asked store.PerBrief[map[string][]asked]
}

// read is the memory as it is kept, empty where there is none, and where the
// file is damaged, since it is an experiment that begins anew rather than one
// that never grows again. What the user said is in the decision log too.
func (m *Memory) read() (held, error) {
	body, err := m.Store.Memory()
	if err != nil {
		return held{}, fmt.Errorf("what the app learned cannot be read: %w", err)
	}
	var h held
	if json.Unmarshal(body, &h) != nil {
		h = held{}
	}
	return h, nil
}

func (m *Memory) change(do func(*held) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, err := m.read()
	if err != nil {
		return err
	}
	if err := do(&h); err != nil {
		return err
	}
	body, err := json.MarshalIndent(h, "", " ")
	if err != nil {
		return err
	}
	if err := m.Store.KeepMemory(body); err != nil {
		return fmt.Errorf("what the app learned could not be kept: %w", err)
	}
	return nil
}

// Say keeps what the user says of the case key, 0 for nothing any more, once
// also has kept it where it is needed beside the memory.
func (m *Memory) Say(key string, said int, also func(Case) error) error {
	return m.change(func(h *held) error {
		i := h.find(key)
		if i < 0 {
			return errors.New("this one is not there any more")
		}
		c := &h.Cases[i]
		if said < 0 || said > c.Task.most() {
			return errors.New("that is no answer to it")
		}
		c.Said, c.SaidAt = said, m.Store.Now()
		if said == 0 {
			c.SaidAt = time.Time{}
		}
		return also(*c)
	})
}

// told is the stories every brief tells that have words, the newest telling of
// one that waited in Queued alone, and what the user said of two of them.
type told struct {
	stories []store.Told
	at      map[string]int
	said    map[[2]string]int
}

func (m *Memory) told() (told, error) {
	all, err := m.Store.Told()
	if err != nil {
		return told{}, err
	}
	t := told{at: map[string]int{}, said: map[[2]string]int{}}
	seen := map[string]bool{}
	for _, s := range slices.Backward(all) {
		if s.Headline != "" && !seen[s.Story] {
			seen[s.Story] = true
			t.stories = append(t.stories, s)
		}
	}
	slices.Reverse(t.stories)
	for i, s := range t.stories {
		t.at[s.Story] = i
	}
	m.Store.Read(func(d *store.Data) {
		for _, c := range d.Judged {
			said := Yes
			if c.Apart {
				said = No
			}
			t.said[[2]string{c.A, c.B}], t.said[[2]string{c.B, c.A}] = said, said
		}
	})
	return t, nil
}

func (t told) has(c Case) bool {
	return !slices.ContainsFunc(c.Stories, func(s Story) bool { _, ok := t.at[s.Story]; return !ok })
}

// waits says that c is still to answer.
func (t told) waits(c Case) bool { return t.has(c) && t.saidOf(c) == 0 }

// saidOf is what the user said of c. Of two stories it is what they said last,
// here or on Today.
func (t told) saidOf(c Case) int {
	if c.Task == Storyline {
		return t.said[[2]string{c.Stories[0].Story, c.Stories[1].Story}]
	}
	return c.Said
}

// Shown is a story as the page shows it.
type Shown struct {
	Story
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
}

// Asked is a case as the page asks it. It never says what the app said.
type Asked struct {
	Key      string  `json:"key"`
	Stories  []Shown `json:"stories"`
	Question string  `json:"question"`
}

// Said is the case of a task the user answered last, and what each said.
type Said struct {
	Asked
	You int `json:"you"`
	App int `json:"app"`
}

// Picture is the memory as the page shows it: of each task the cases ready to
// answer, the one answered last, nil for none, and how the app does.
type Picture struct {
	Ready map[Task][]Asked `json:"ready"`
	Last  map[Task]*Said   `json:"last"`
	Score Score            `json:"score"`
}

// Shows is the memory as the page shows it.
func (m *Memory) Shows() (Picture, error) {
	p := Picture{Ready: map[Task][]Asked{}, Last: map[Task]*Said{}}
	for _, task := range Tasks() {
		p.Ready[task], p.Last[task] = []Asked{}, nil
	}
	h, err := m.read()
	if err != nil {
		return p, err
	}
	t, err := m.told()
	if err != nil {
		return p, err
	}
	var answered []Case
	for _, c := range h.Cases {
		if t.waits(c) {
			p.Ready[c.Task] = append(p.Ready[c.Task], t.asks(c))
		} else if t.has(c) && c.Said != 0 {
			// One said on Today before it was asked here is no answer to it.
			c.Said = t.saidOf(c)
			answered = append(answered, c)
		}
	}
	slices.SortStableFunc(answered, func(a, b Case) int { return a.SaidAt.Compare(b.SaidAt) })
	for _, c := range answered {
		p.Last[c.Task] = &Said{Asked: t.asks(c), You: c.Said, App: c.Taught}
	}
	p.Score = score(answered)
	return p, nil
}

func (t told) asks(c Case) Asked {
	a := Asked{Key: c.Key(), Stories: []Shown{}, Question: c.Question}
	for _, s := range c.Stories {
		now := t.stories[t.at[s.Story]]
		a.Stories = append(a.Stories, Shown{Story: Story{Brief: now.Brief, Story: s.Story}, Headline: now.Headline, Blurb: now.Blurb})
	}
	return a
}

// Score is what the answers say so far.
type Score struct {
	Tasks []Doing `json:"tasks"`
	// Differ is how many cases the app answered one way with what the user had
	// said and another without, one of the two right, and Won how many of those
	// it had right with it. Enough of them decide, and Verdict is what they say
	// once there are as many, "" before.
	Differ  int    `json:"differ"`
	Won     int    `json:"won"`
	Enough  int    `json:"enough"`
	Verdict string `json:"verdict"`
}

// Doing is how the app does at a task: how often it was right in the first
// lately answers and in the last lately after those, and in those last ones
// without what the user had said.
type Doing struct {
	Task  Task  `json:"task"`
	Said  int   `json:"said"`
	First Tally `json:"first"`
	Last  Tally `json:"last"`
	Alone Tally `json:"alone"`
}

// Tally is how many of Of were right.
type Tally struct {
	Right int `json:"right"`
	Of    int `json:"of"`
}

func (t *Tally) count(right bool) {
	t.Of++
	if right {
		t.Right++
	}
}

// What the answers say, set before the first of them, so nobody can choose the
// line once they have seen the numbers: of enough cases that differ, won or
// more were right with what the user said by chance one time in fifty.
const (
	lately = 20
	enough = 20
	won    = 15
	Better = "better"
	Same   = "same"
	Worse  = "worse"
)

// score counts the cases answered, the oldest answer first.
func score(answered []Case) Score {
	s := Score{Enough: enough, Tasks: []Doing{}}
	for _, task := range Tasks() {
		of := slices.DeleteFunc(slices.Clone(answered), func(c Case) bool { return c.Task != task })
		d := Doing{Task: task, Said: len(of)}
		for _, c := range of[:min(lately, len(of))] {
			d.First.count(c.Taught == c.Said)
		}
		for _, c := range of[max(min(lately, len(of)), len(of)-lately):] {
			d.Last.count(c.Taught == c.Said)
			d.Alone.count(c.Alone == c.Said)
		}
		s.Tasks = append(s.Tasks, d)
	}
	for _, c := range answered {
		if with, without := c.Taught == c.Said, c.Alone == c.Said; with != without {
			s.Differ++
			if with {
				s.Won++
			}
		}
	}
	switch {
	case s.Differ < enough:
	case s.Won*enough >= won*s.Differ:
		s.Verdict = Better
	case (s.Differ-s.Won)*enough >= won*s.Differ:
		s.Verdict = Worse
	default:
		s.Verdict = Same
	}
	return s
}

// asked is a question a story raised, as research asked it, and Yours one the
// user asked in the story's note.
type asked struct {
	text  string
	yours bool
}

// fromList is the number a question has where the language model listed them,
// and ofFacts one that speaks of facts by their numbers, which only research
// can read.
var (
	fromList = regexp.MustCompile(`^[A-Z]?\d+\.\s+`)
	ofFacts  = regexp.MustCompile(`(?i)\bfacts?\s+\d`)
)

// questions is what the research of each story asked of its own, by the
// story's ID, the shortest first, since hardly anybody follows the long ones.
// Those every story is asked are not among them.
func (m *Memory) questions(briefs []string) (map[string][]asked, error) {
	out := map[string][]asked{}
	for _, id := range briefs {
		of, err := m.asked.Of(m.Store, id, func(b store.Brief) map[string][]asked {
			of := map[string][]asked{}
			for _, s := range b.Stories {
				found := s.Found()
				if found == nil {
					continue
				}
				for _, q := range found.Questions {
					text := fromList.ReplaceAllString(strings.Join(strings.Fields(q.Text), " "), "")
					// The note's own words are none until they are split into
					// questions, which name the words they are from.
					if yours := q.Note && q.Words != ""; (q.Own || yours) && text != "" && !ofFacts.MatchString(text) {
						of[s.ID] = append(of[s.ID], asked{text, yours})
					}
				}
				slices.SortStableFunc(of[s.ID], func(a, b asked) int { return cmp.Compare(len(a.text), len(b.text)) })
			}
			return of
		})
		if err != nil {
			return nil, err
		}
		maps.Copy(out, of)
	}
	m.asked.Keep(briefs)
	return out, nil
}

// newest orders stories by the day of their brief, the newest first.
func newest(a, b store.Told) int { return cmp.Compare(b.Brief, a.Brief) }
