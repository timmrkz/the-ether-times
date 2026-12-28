// Package memory is what the app remembers of the stories it told, as one
// picture that grows with every brief: the facts are its points, a question
// one fact raises and a later one answers is the link between them, and the
// questions nobody has answered yet are where it grows. The user asked for it
// on 28 December 2026 as an experiment: "let's just build a laboratory for
// this". It stands on a tab of the Laboratory, and
// docs/decisions/2026-12-28-a-memory-of-questions.md says what would show that
// it works and what that it does not.
//
// Every story the briefs tell is held once against earlier ones, see Grow. The
// embedding model, the links there are and the open questions say which, and
// the language model says of one pair at a time which question of the older
// story the newer one answers, or none. Each pair the embedding model gives is
// read two ways, from the two stories alone and with what the memory holds of
// them, and what the user then says of it shows which of the two was right, see
// Score.
//
// What the user says of two stories is kept where Connect on Today keeps it,
// store.Connected, so a press on Today teaches the memory too, and an answer
// here connects the stories there.
package memory

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// Fact is one sentence somebody wrote, as it stands, and the page it is from.
type Fact struct {
	Words string `json:"words"`
	Page  string `json:"page,omitempty"`
}

// Question is one a story leaves open, with the fact that raises it. Yours says
// the user asked it in the story's note.
type Question struct {
	Text  string `json:"text"`
	Fact  Fact   `json:"fact,omitzero"`
	Yours bool   `json:"yours,omitempty"`
}

// Story names a story and the brief that tells it.
type Story struct {
	Brief string `json:"brief"`
	Story string `json:"story"`
}

// How an earlier story was found, see Look.By.
const (
	ByCloseness = "close"
	ByLink      = "link"
	ByQuestion  = "question"
)

// Look is one story held against one earlier story.
type Look struct {
	New Story `json:"new"`
	Old Story `json:"old"`
	// By is how Old was found: among the closest in meaning, by a link of one
	// of those, or by a question it left open.
	By string `json:"by"`
	// Alone is what the language model said of the two stories alone, nil
	// where only the memory found the pair, and Known with what the memory
	// held of them, nil where it held nothing.
	Alone *Reading `json:"alone,omitempty"`
	Known *Reading `json:"known,omitempty"`
	// Said is what the user had said of the two before, so such a pair counts
	// for neither way.
	Said store.Said `json:"said,omitempty"`
	At   time.Time  `json:"at"`
}

// Reading is what the language model said of a pair.
type Reading struct {
	// Is is one of the letters of the ask, see carries.
	Is string `json:"is"`
	// Question is what the newer story answers, raised by Raised of the older
	// one and answered by Answer of the newer, and Open its place among the
	// questions the older story had left open, from 1, 0 for one nobody saw
	// coming. All empty where nothing is answered.
	Question string `json:"question,omitempty"`
	Raised   Fact   `json:"raised,omitzero"`
	Answer   Fact   `json:"answer,omitzero"`
	Open     int    `json:"open,omitempty"`
}

// Goes says the newer story goes on from the older one.
func (r *Reading) Goes() bool { return r != nil && r.Question != "" }

// Best is the reading the memory goes by: with what it held, where it held
// something.
func (l Look) Best() *Reading {
	if l.Known != nil {
		return l.Known
	}
	return l.Alone
}

// Held is the memory as it is kept, in memory.json.
type Held struct {
	// Open is the questions each story left open, by its ID.
	Open map[string][]Question `json:"open,omitempty"`
	// Looks are the pairs read, and Read the stories held against earlier
	// ones, by their IDs, those nothing was close to among them.
	Looks []Look          `json:"looks,omitempty"`
	Read  map[string]bool `json:"read,omitempty"`
}

// Last is the memory as it is kept, empty where there is none.
func Last(st *store.Store) (Held, error) {
	h := Held{Open: map[string][]Question{}, Read: map[string]bool{}}
	body, err := st.Memory()
	if err != nil || body == nil {
		return h, err
	}
	if err := json.Unmarshal(body, &h); err != nil {
		return h, fmt.Errorf("what the app remembers cannot be read: %w", err)
	}
	if h.Open == nil {
		h.Open = map[string][]Question{}
	}
	if h.Read == nil {
		h.Read = map[string]bool{}
	}
	return h, nil
}

// kept is how long the sentences of other people stay, as those of a brief's
// items do, see collect.Kept. The questions stay.
const kept = 60 * 24 * time.Hour

func (h *Held) keep(st *store.Store) error {
	before := st.Now().Add(-kept).Format(time.DateOnly)
	briefs := map[string]string{}
	for i, l := range h.Looks {
		briefs[l.New.Story], briefs[l.Old.Story] = l.New.Brief, l.Old.Brief
		for _, r := range []**Reading{&h.Looks[i].Alone, &h.Looks[i].Known} {
			if *r == nil || l.New.Brief >= before && l.Old.Brief >= before {
				continue
			}
			bare := **r
			if l.Old.Brief < before {
				bare.Raised.Words = ""
			}
			if l.New.Brief < before {
				bare.Answer.Words = ""
			}
			*r = &bare
		}
	}
	for id, questions := range h.Open {
		if briefs[id] != "" && briefs[id] < before {
			for i := range questions {
				questions[i].Fact.Words = ""
			}
		}
	}
	body, err := json.MarshalIndent(h, "", " ")
	if err != nil {
		return err
	}
	if err := st.KeepMemory(body); err != nil {
		return fmt.Errorf("what the app remembers could not be kept: %w", err)
	}
	return nil
}

// told is the stories every brief tells that have words, the newest telling of
// one that waited in Queued alone, and what the user said of pairs of them.
type told struct {
	stories []store.Told
	at      map[string]int
	said    map[[2]string]store.Said
}

func toldIn(st *store.Store) (told, error) {
	all, err := st.Told()
	if err != nil {
		return told{}, err
	}
	t := told{at: map[string]int{}, said: map[[2]string]store.Said{}}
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
	st.Read(func(d *store.Data) {
		for _, c := range d.Connected {
			said := store.SaidOne
			if c.Apart {
				said = store.SaidApart
			}
			t.said[[2]string{c.A, c.B}], t.said[[2]string{c.B, c.A}] = said, said
		}
	})
	return t, nil
}

func (t told) of(id string) (store.Told, bool) {
	i, ok := t.at[id]
	if !ok {
		return store.Told{}, false
	}
	return t.stories[i], true
}

func (t told) saidOf(l Look) store.Said { return t.said[[2]string{l.New.Story, l.Old.Story}] }

// stands says the link of l is one the memory goes by: read so, and not taken
// back by the user, or said by the user.
func (t told) stands(l Look) bool {
	said := t.saidOf(l)
	return said == store.SaidOne || said == store.SaidNothing && l.Best().Goes()
}

// Shown is a story as the page names it.
type Shown struct {
	Story
	Headline string `json:"headline"`
}

// Link is a pair of stories as the page shows it: the question that joins them,
// the two facts at its ends, and what the user said of it.
type Link struct {
	New      Shown      `json:"new"`
	Old      Shown      `json:"old"`
	Question string     `json:"question"`
	Raised   Fact       `json:"raised"`
	Answer   Fact       `json:"answer"`
	By       string     `json:"by"`
	Foreseen bool       `json:"foreseen"`
	Said     store.Said `json:"said"`
}

// Left is a question a story left open, and the story that answered it since,
// nil for none.
type Left struct {
	Story    Shown  `json:"story"`
	Question string `json:"question"`
	Fact     Fact   `json:"fact"`
	Yours    bool   `json:"yours"`
	Answered *Shown `json:"answered"`
}

// Picture is the memory as the page shows it.
type Picture struct {
	// Ask are the links the user has said nothing of, those the two ways read
	// differently first, then the newest. Links are all there are, the newest
	// first, and Open the questions left open, the newest first.
	Ask   []Link `json:"ask"`
	Links []Link `json:"links"`
	Open  []Left `json:"open"`
	// Stories is how many stories were held against earlier ones, and Left how
	// many are still to be.
	Stories int   `json:"stories"`
	Left    int   `json:"left"`
	Score   Score `json:"score"`
}

// Score is what the user's answers say so far.
type Score struct {
	// Said is how many pairs the user said something of after they were read,
	// and Right how many of them the memory had read as they are.
	Said  int `json:"said"`
	Right int `json:"right"`
	// Differ is how many of them were read differently with the memory than
	// from the two stories alone, and Won how many of those the memory had
	// right.
	Differ int `json:"differ"`
	Won    int `json:"won"`
	// Enough is how many of those decide it, and Verdict what they say once
	// there are as many, "" before.
	Enough  int    `json:"enough"`
	Verdict string `json:"verdict"`
	// Found is, for each way an earlier story was found, how many of the pairs
	// said something of were links, and of how many.
	Found map[string]Tally `json:"found"`
}

// Tally is how many of Of were right.
type Tally struct {
	Right int `json:"right"`
	Of    int `json:"of"`
}

// What the answers say, set before the first of them, so nobody can choose the
// line once they have seen the numbers: of enough pairs the two ways read
// differently, won or more were read right with the memory by chance one time
// in fifty.
const (
	enough  = 20
	won     = 15
	Better  = "better"
	Same    = "same"
	Worse   = "worse"
	Leaning = "leaning"
)

func (s *Score) decide() {
	s.Enough = enough
	switch {
	case s.Differ < enough:
	case s.Won*enough >= won*s.Differ:
		s.Verdict = Better
	case s.Won*2 > s.Differ:
		s.Verdict = Leaning
	case (s.Differ-s.Won)*enough >= won*s.Differ:
		s.Verdict = Worse
	default:
		s.Verdict = Same
	}
}

// Shows is the memory as the page shows it.
func Shows(st *store.Store) (Picture, error) {
	p := Picture{Ask: []Link{}, Links: []Link{}, Open: []Left{}, Score: Score{Found: map[string]Tally{}}}
	h, err := Last(st)
	if err != nil {
		return p, err
	}
	t, err := toldIn(st)
	if err != nil {
		return p, err
	}
	shown := func(s Story) (Shown, bool) {
		now, ok := t.of(s.Story)
		return Shown{Story: Story{Brief: now.Brief, Story: s.Story}, Headline: now.Headline}, ok
	}
	type at struct {
		story string
		open  int
	}
	answered := map[at]*Shown{}
	var differ, others []Link
	for _, l := range slices.Backward(h.Looks) {
		newer, ok := shown(l.New)
		older, ok2 := shown(l.Old)
		if !ok || !ok2 {
			continue
		}
		said := t.saidOf(l)
		p.Score.count(l, said)
		r := l.Best()
		if !r.Goes() && l.Alone != nil {
			r = l.Alone
		}
		if r == nil || !r.Goes() && said != store.SaidOne {
			continue
		}
		link := Link{New: newer, Old: older, Question: r.Question, Raised: r.Raised, Answer: r.Answer, By: l.By, Foreseen: r.Open > 0, Said: said}
		switch {
		case said == store.SaidNothing && l.differs():
			differ = append(differ, link)
		case said == store.SaidNothing:
			others = append(others, link)
		}
		if t.stands(l) {
			p.Links = append(p.Links, link)
			if r.Open > 0 {
				answered[at{l.Old.Story, r.Open}] = &newer
			}
		}
	}
	p.Ask = append(append(p.Ask, differ...), others...)
	for _, s := range slices.Backward(t.stories) {
		if h.Read[s.Story] {
			p.Stories++
		}
		for i, q := range h.Open[s.Story] {
			p.Open = append(p.Open, Left{Story: Shown{Story: Story{Brief: s.Brief, Story: s.Story}, Headline: s.Headline}, Question: q.Text, Fact: q.Fact, Yours: q.Yours, Answered: answered[at{s.Story, i + 1}]})
		}
	}
	p.Left = len(waiting(h, t, st.Now()))
	p.Score.decide()
	return p, nil
}

// differs says the memory changed what was read of the pair.
func (l Look) differs() bool {
	return l.Alone != nil && l.Known != nil && l.Alone.Goes() != l.Known.Goes()
}

func (s *Score) count(l Look, said store.Said) {
	if said == store.SaidNothing || l.Said != store.SaidNothing || l.Best() == nil {
		return
	}
	is := said == store.SaidOne
	s.Said++
	if l.Best().Goes() == is {
		s.Right++
	}
	if l.differs() {
		s.Differ++
		if l.Known.Goes() == is {
			s.Won++
		}
	}
	f := s.Found[l.By]
	f.Of++
	if is {
		f.Right++
	}
	s.Found[l.By] = f
}

// errNoAnswer is an answer of the language model that says nothing usable.
var errNoAnswer = errors.New("the language model's answer did not fit")

// oneLine is text on one line, at most most letters of it.
func oneLine(text string, most int) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return text
}
