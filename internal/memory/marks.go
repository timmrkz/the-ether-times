package memory

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"ethertimes/engine/reader"
	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
	"ethertimes/internal/weigh"
)

// The words of a sentence that are the answer teach the app where answers stand. The
// user marks others than the app did, or says Right and leaves its mark as it is, and
// both are lessons: of the corrections alone the app would have been wrong each time.
// They teach the last step of the reading model, which is used once it did better on marks
// it had not seen, see reader.Learn. A lesson is read off the sentence, so it lasts as long
// as the app keeps that, 60 days, see store.Forget.

// LearntMarks is the kind of the Learnt that is of them, which has no cards of its own.
const LearntMarks = "marks"

// Mark is one lesson, the brief of its question, and whether the app had marked the
// same by itself.
type Mark struct {
	reader.Asked
	Brief string
	Same  bool
}

// marked keeps what the presses came to, since research and a page that opens wait for it.
type marked struct {
	mu   sync.Mutex
	from []store.Pressed
	of   []Mark
	// taught is what the lessons of made, the presses it was made of, taught.
	made   []store.Pressed
	taught *reader.Layer
	trial  weigh.Trial
	// cards is what MarkCards had the model mark.
	cards map[markedOn]store.Letters
}

// Lessons reads the reading model's states of each of asked, see engine.Reading.
type Lessons func(ctx context.Context, asked []reader.Asked) ([]reader.Lesson, error)

// Marks is the lessons in the presses that stand, the oldest first.
func (m *Memory) Marks() ([]Mark, error) {
	m.marks.mu.Lock()
	defer m.marks.mu.Unlock()
	return m.marks.read(m)
}

// Taught is the last step of the reading model as the user's marks taught it, nil while
// they have not won. It asks the model through lessons where a mark is new since, so who
// calls it has the model running.
func (m *Memory) Taught(ctx context.Context, lessons Lessons) (*reader.Layer, Trust, error) {
	k := &m.marks
	of, err := m.Marks()
	if err != nil {
		return nil, Trust{}, err
	}
	k.mu.Lock()
	from, taught, trust := k.from, k.taught, k.trust()
	known := slices.Equal(k.made, from)
	k.mu.Unlock()
	if known || len(of) < reader.Needed {
		return taught, trust, nil
	}
	asked := make([]reader.Asked, len(of))
	for i, a := range of {
		asked[i] = a.Asked
	}
	read, err := lessons(ctx, asked)
	if err != nil {
		return taught, Trust{}, err
	}
	taught, trial := reader.Learn(read)
	k.mu.Lock()
	defer k.mu.Unlock()
	k.made, k.taught, k.trial = from, taught, trial
	return taught, k.trust(), nil
}

// Unmarked is the cards of Answers the page is dealt that have no answer marked, and that
// the page had the reading model read none of yet. Most are of before the app had it.
func (m *Memory) Unmarked() ([]Card, error) {
	d, err := m.Deck()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(d.Cards[store.ChoiceAnswers], func(c Card) bool {
		return c.Other.Answer != (store.Letters{}) || m.marks.has(markedOn{c.One.Words, c.Other.Words})
	}), nil
}

// MarkCards has the reading model mark the answer in each of cards and gives where. What it
// marked is on the card from then on, until the app quits.
func (m *Memory) MarkCards(ctx context.Context, read stories.Read, cards []Card) ([]CardMark, error) {
	out := []CardMark{}
	for _, c := range cards {
		on := markedOn{c.One.Words, c.Other.Words}
		got, err := read(ctx, on.question, []string{on.sentence})
		if err != nil {
			return out, err
		}
		var at store.Letters
		if len(got) == 1 {
			if from, to, ok := research.Marked(got[0], on.sentence); ok {
				at = store.LettersOf(on.sentence, from, to)
				out = append(out, CardMark{c.About, c.Of, at})
			}
		}
		m.marks.put(on, at)
	}
	return out, nil
}

// CardMark is where the answer stands in the sentence of the card on Answers of About and Of.
type CardMark struct {
	About  string        `json:"about"`
	Of     string        `json:"of"`
	Answer store.Letters `json:"answer"`
}

// markedOn is a question and a sentence the page had the reading model mark.
type markedOn struct{ question, sentence string }

func (k *marked) has(on markedOn) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	_, ok := k.cards[on]
	return ok
}

func (k *marked) put(on markedOn, at store.Letters) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.cards == nil {
		k.cards = map[markedOn]store.Letters{}
	}
	k.cards[on] = at
}

// markIn puts on each of cards what the page had the model mark in it.
func (k *marked) markIn(cards []Card) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for i, c := range cards {
		if c.Other.Answer == (store.Letters{}) {
			cards[i].Other.Answer = k.cards[markedOn{c.One.Words, c.Other.Words}]
		}
	}
}

// trust is how the lessons did, for the log and for Performance.
func (k *marked) trust() Trust {
	t := Trust{Kind: LearntMarks, Cases: len(k.of)}
	if slices.Equal(k.made, k.from) {
		t.Tried, t.Right, t.Start, t.Learned = int(k.trial.Tried), int(k.trial.Right), int(k.trial.Start), k.taught != nil
	}
	return t
}

// read is the lessons of the presses that stand by now, worked out again only once one is
// made or taken back.
func (k *marked) read(m *Memory) ([]Mark, error) {
	pressed, err := m.Store.Decisions().Presses()
	if err != nil {
		return nil, err
	}
	pressed = slices.DeleteFunc(pressed, func(p store.Pressed) bool { return p.Answer() == store.Letters{} })
	if k.from != nil && slices.Equal(pressed, k.from) {
		return k.of, nil
	}
	of, err := m.marksOf(pressed)
	if err != nil {
		return nil, err
	}
	k.from, k.of = pressed, of
	return of, nil
}

// marksOf is the lessons of pressed, in their order: each card in the newest brief that
// asks it and still has its words.
func (m *Memory) marksOf(pressed []store.Pressed) ([]Mark, error) {
	if len(pressed) == 0 {
		return nil, nil
	}
	ids, err := m.Store.Briefs()
	if err != nil {
		return nil, err
	}
	found := make([]*Mark, len(pressed))
	for _, id := range slices.Backward(ids) {
		if !slices.Contains(found, nil) {
			break
		}
		chosen, err := m.Store.Choices(id)
		if err != nil {
			return nil, err
		}
		w := m.readsOf([]string{id}).wordsOf(id, nil)
		for i, p := range pressed {
			if found[i] != nil || p.Kind != store.ChoiceAnswers || !slices.ContainsFunc(chosen, func(c store.Choice) bool { return c.About == p.About && slices.Contains(c.Of, p.Of) }) {
				continue
			}
			c := Card{Kind: p.Kind, About: p.About, Of: p.Of}
			if full, err := w.fill(&c); err != nil {
				return nil, err
			} else if !full {
				continue
			}
			if from, to, ok := p.Answer().In(c.Other.Words); ok {
				found[i] = &Mark{reader.Asked{Question: c.One.Words, Sentence: c.Other.Words, From: from, To: to}, id, p.Answer() == p.Shown}
			}
		}
	}
	out := make([]Mark, 0, len(found))
	for _, f := range found {
		if f != nil {
			out = append(out, *f)
		}
	}
	return out, nil
}

// learntOfMarks is what became of them, for Performance. They are tried as research next
// asks the reading model, so until then nothing says how they did.
func (m *Memory) learntOfMarks() (Learnt, error) {
	m.marks.mu.Lock()
	defer m.marks.mu.Unlock()
	of, err := m.marks.read(m)
	t := m.marks.trust()
	l := Learnt{Kind: LearntMarks, Judged: []Judged{}, Pressed: len(of), Lessons: len(of), Needs: reader.Needed, Tried: t.Tried, Right: t.Right, Start: t.Start, Used: t.Learned}
	for _, a := range of {
		i := slices.IndexFunc(l.Judged, func(j Judged) bool { return j.Brief == a.Brief })
		if i < 0 {
			i, l.Judged = len(l.Judged), append(l.Judged, Judged{Brief: a.Brief})
		}
		l.Judged[i].Of++
		if a.Same {
			l.Judged[i].Same++
		}
	}
	slices.SortFunc(l.Judged, func(a, b Judged) int { return cmp.Compare(a.Brief, b.Brief) })
	return l, err
}
