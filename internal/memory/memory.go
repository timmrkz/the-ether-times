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
// story the newer one answers, or none.
//
// Beside it runs a way without the memory, which reads as many pairs, found by
// likeness alone, with the same words but for what the memory holds. Where one
// way takes a pair for a link and the other does not, the user's answer says
// which was right, see Score.
//
// What the user says of two stories is kept apart from all of it, in
// store.Data.Judged, and a press on Today that names two is such an answer too.
package memory

import (
	"cmp"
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
	// ByNext is the next closest after those, as many as the memory found, read
	// by the way without it, so both ways have as many chances.
	ByNext = "next"
)

// Look is one story held against one earlier story.
type Look struct {
	New Story `json:"new"`
	Old Story `json:"old"`
	// By is how Old was found.
	By string `json:"by"`
	// Alone is what the language model said without the memory, nil where only
	// the memory found the pair. Known is what it said with links and answers
	// the memory held, nil where it held none and so read as without.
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

// With is the reading of the way with the memory, nil for a pair it never
// looked at.
func (l Look) With() *Reading {
	switch {
	case l.Known != nil:
		return l.Known
	case l.By == ByNext:
		return nil
	}
	return l.Alone
}

// Claimed is the reading that takes the pair for a link, that of the way with
// the memory first, nil where neither does.
func (l Look) Claimed() *Reading {
	for _, r := range []*Reading{l.With(), l.Alone} {
		if r.Goes() {
			return r
		}
	}
	return nil
}

// Asks is what a story left open, and the brief that told it.
type Asks struct {
	Brief     string     `json:"brief"`
	Questions []Question `json:"questions,omitempty"`
}

// Held is the memory as it is kept, in memory.json.
type Held struct {
	// Open is what each story left open, by its ID.
	Open map[string]Asks `json:"open,omitempty"`
	// Looks are the pairs read, and Read the stories held against earlier
	// ones, by their IDs, those nothing was close to among them.
	Looks []Look          `json:"looks,omitempty"`
	Read  map[string]bool `json:"read,omitempty"`
}

// Last is the memory as it is kept, empty where there is none, and where the
// file is damaged, since it is an experiment that begins anew rather than one
// that never grows again. The user's answers are not in it.
func Last(st *store.Store) (Held, error) {
	body, err := st.Memory()
	if err != nil {
		return Held{}, fmt.Errorf("what the app remembers cannot be read: %w", err)
	}
	var h Held
	if json.Unmarshal(body, &h) != nil {
		h = Held{}
	}
	if h.Open == nil {
		h.Open = map[string]Asks{}
	}
	if h.Read == nil {
		h.Read = map[string]bool{}
	}
	return h, nil
}

// kept is how long the sentences of other people and the links to them stay, as
// those of a brief's items do, see collect.Kept. The questions stay.
const kept = 60 * 24 * time.Hour

// forget takes them out, and says whether there were any.
func (h *Held) forget(now time.Time) bool {
	before, had := now.Add(-kept).Format(time.DateOnly), false
	bare := func(f *Fact, brief string) {
		if brief < before && *f != (Fact{}) {
			*f, had = Fact{}, true
		}
	}
	for i, l := range h.Looks {
		for _, r := range []*Reading{h.Looks[i].Alone, h.Looks[i].Known} {
			if r != nil {
				bare(&r.Raised, l.Old.Brief)
				bare(&r.Answer, l.New.Brief)
			}
		}
	}
	for _, a := range h.Open {
		for i := range a.Questions {
			bare(&a.Questions[i].Fact, a.Brief)
		}
	}
	return had
}

// Forget takes the sentences of other people out of the memory of st once they
// are old, also while it does not grow. Never during a growth, which would
// write what it had read before.
func Forget(st *store.Store) error {
	h, err := Last(st)
	if err != nil || !h.forget(st.Now()) {
		return err
	}
	return h.keep(st)
}

func (h *Held) keep(st *store.Store) error {
	h.forget(st.Now())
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
// one that waited in Queued alone, and what the user answered of pairs of them.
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
		for _, c := range d.Judged {
			said := d.JudgedAs(c.A, c.B)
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

// pairs is the pairs read, and before them those the user connected or took
// apart on Today that never were.
func (h Held) pairs(t told) []Look {
	read := map[[2]string]bool{}
	for _, l := range h.Looks {
		read[[2]string{l.Old.Story, l.New.Story}] = true
	}
	var out []Look
	for pair := range t.said {
		older, ok := t.of(pair[0])
		newer, ok2 := t.of(pair[1])
		if ok && ok2 && older.Brief < newer.Brief && !read[pair] {
			out = append(out, Look{Old: Story{older.Brief, older.Story}, New: Story{newer.Brief, newer.Story}})
		}
	}
	slices.SortFunc(out, func(a, b Look) int {
		return cmp.Or(cmp.Compare(a.New.Brief, b.New.Brief), cmp.Compare(a.New.Story, b.New.Story), cmp.Compare(a.Old.Story, b.Old.Story))
	})
	return append(out, h.Looks...)
}

// stands says the link of l is one the memory goes by: read so, and not taken
// back by the user, or said by the user.
func (t told) stands(l Look) bool {
	said := t.saidOf(l)
	return said == store.SaidOne || said == store.SaidNothing && l.With().Goes()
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

// Picture is the memory as the page shows it. Nothing in it tells the user how
// a pair they have not answered was read, but that one of the two ways took it
// for a link.
type Picture struct {
	// Ask are the pairs one of the two ways takes for a link and the user has
	// said nothing of, those the two read differently first, then the newest.
	// Links are those they answered, the newest first, and Open the questions
	// left open, the newest first.
	Ask   []Link `json:"ask"`
	Links []Link `json:"links"`
	Open  []Left `json:"open"`
	// Stories is how many stories were held against earlier ones, and Left how
	// many are still to be.
	Stories int   `json:"stories"`
	Left    int   `json:"left"`
	Score   Score `json:"score"`
}

// Score is what the user's answers say so far. Until there are enough of them
// it says only how many there are, since a count that moves with each answer
// would tell which way read the pair how.
type Score struct {
	// Said is how many pairs the user answered after they were read, and Differ
	// how many of them the two ways had read differently.
	Said   int `json:"said"`
	Differ int `json:"differ"`
	// Enough is how many of those decide it, and Verdict what they say once
	// there are as many, "" before.
	Enough  int    `json:"enough"`
	Verdict string `json:"verdict"`
	// Won is how many of Differ the way with the memory had right, Early that
	// of the first half of them and Late that of the second, by the day they
	// were read, since a memory should get better as it grows.
	Won   int   `json:"won"`
	Early Tally `json:"early"`
	Late  Tally `json:"late"`
	// Found is, for each way an earlier story was found, how many of the pairs
	// answered were links, and of how many.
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
	enough = 20
	won    = 15
	Better = "better"
	Same   = "same"
	Worse  = "worse"
)

// deciding is a pair the two ways read differently, and whether the one with
// the memory had it right.
type deciding struct {
	at  time.Time
	won bool
}

func (s *Score) decide(pairs []deciding) {
	s.Enough, s.Differ = enough, len(pairs)
	if s.Differ < enough {
		s.Found = map[string]Tally{}
		return
	}
	slices.SortStableFunc(pairs, func(a, b deciding) int { return a.at.Compare(b.at) })
	for i, p := range pairs {
		half := &s.Early
		if i >= len(pairs)/2 {
			half = &s.Late
		}
		half.Of++
		if p.won {
			half.Right++
			s.Won++
		}
	}
	switch {
	case s.Won*enough >= won*s.Differ:
		s.Verdict = Better
	case (s.Differ-s.Won)*enough >= won*s.Differ:
		s.Verdict = Worse
	default:
		s.Verdict = Same
	}
}

// Shows is the memory as the page shows it.
func Shows(st *store.Store) (Picture, error) {
	p := Picture{Ask: []Link{}, Links: []Link{}, Open: []Left{}, Score: Score{Enough: enough, Found: map[string]Tally{}}}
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
	var decides []deciding
	for _, l := range slices.Backward(h.Looks) {
		newer, ok := shown(l.New)
		older, ok2 := shown(l.Old)
		if !ok || !ok2 {
			continue
		}
		said, r := t.saidOf(l), cmp.Or(l.Claimed(), &Reading{})
		link := Link{New: newer, Old: older, Question: r.Question, Raised: shownFact(r.Raised), Answer: shownFact(r.Answer), By: l.By, Foreseen: r.Open > 0, Said: said}
		switch {
		case said != store.SaidNothing:
			p.Links = append(p.Links, link)
			if said == store.SaidOne && r.Open > 0 {
				answered[at{l.Old.Story, r.Open}] = &newer
			}
			// What was said before the pair was read says nothing of how it was.
			if l.Said == store.SaidNothing {
				p.Score.Said++
				f := p.Score.Found[l.By]
				f.Of++
				if said == store.SaidOne {
					f.Right++
				}
				p.Score.Found[l.By] = f
				if l.differs() {
					decides = append(decides, deciding{l.At, l.With().Goes() == (said == store.SaidOne)})
				}
			}
		case !r.Goes():
		case l.differs():
			differ = append(differ, link)
		default:
			others = append(others, link)
		}
	}
	p.Ask = append(append(p.Ask, differ...), others...)
	for _, s := range slices.Backward(t.stories) {
		if h.Read[s.Story] {
			p.Stories++
		}
		for i, q := range h.Open[s.Story].Questions {
			p.Open = append(p.Open, Left{Story: Shown{Story: Story{Brief: s.Brief, Story: s.Story}, Headline: s.Headline}, Question: q.Text, Fact: q.Fact, Yours: q.Yours, Answered: answered[at{s.Story, i + 1}]})
		}
	}
	p.Left = len(waiting(h, t, st.Now()))
	p.Score.decide(decides)
	return p, nil
}

// shownFact is f as the page shows it, also one kept before its links were left
// out.
func shownFact(f Fact) Fact {
	f.Words = oneLine(f.Words, factRunes)
	return f
}

// differs says one way takes the pair for a link and the other does not, a pair
// a way never looked at being none it takes for one.
func (l Look) differs() bool { return l.With().Goes() != l.Alone.Goes() }

// errNoAnswer is an answer of the language model that says nothing usable.
var errNoAnswer = errors.New("the language model's answer did not fit")

// oneLine is text on one line without its links, which say nothing to a reader,
// at most most letters of it.
func oneLine(text string, most int) string {
	text = strings.Join(slices.DeleteFunc(strings.Fields(text), func(w string) bool { return strings.Contains(w, "://") }), " ")
	if r := []rune(text); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return text
}
