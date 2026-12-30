package memory

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sync"

	"ethertimes/internal/grammar"
	"ethertimes/internal/store"
	"ethertimes/internal/weigh"
)

// The words of a sentence that are the answer teach the app where answers stand. The
// user marks others than the app did, or says Right and leaves its mark as it is, and
// both are lessons: of the corrections alone the app would have been wrong each time.
// What they teach is used once it did better on marks it had not seen, see
// grammar.Learn, for the mark on the page and for how many pages give one answer, see
// research.Run.Cut.

// LearntMarks is the kind of the Learnt that is of them, which has no cards of its own.
const LearntMarks = "marks"

// Marks is what the user's marks came to: what finds the answer in a sentence by now,
// how the marks were tried, and whether the app goes by them.
type Marks struct {
	Cut   *grammar.Cutter
	Of    []Mark
	Trial weigh.Trial
	Used  bool
}

// Mark is one lesson, the brief of its question, and whether the app had marked the
// same by itself.
type Mark struct {
	grammar.Marked
	Brief string
	Same  bool
}

// marked keeps what the presses came to, since a page that opens waits for it.
type marked struct {
	mu   sync.Mutex
	of   []store.Pressed
	made Marks
}

// Marks is what the presses that stand say of where answers are.
func (m *Memory) Marks() (Marks, error) {
	pressed, err := m.Store.Decisions().Presses()
	if err != nil {
		return Marks{Cut: grammar.Shipped()}, err
	}
	pressed = slices.DeleteFunc(pressed, func(p store.Pressed) bool { return p.Answer() == store.Letters{} })
	m.marks.mu.Lock()
	defer m.marks.mu.Unlock()
	if m.marks.made.Cut != nil && slices.Equal(pressed, m.marks.of) {
		return m.marks.made, nil
	}
	of, err := m.marksOf(pressed)
	if err != nil {
		return Marks{Cut: grammar.Shipped()}, err
	}
	cases := make([]grammar.Marked, len(of))
	for i, a := range of {
		cases[i] = a.Marked
	}
	made := Marks{Of: of}
	made.Cut, made.Trial = grammar.Learn(cases)
	made.Used = made.Trial.Won()
	m.marks.of, m.marks.made = pressed, made
	return made, nil
}

// keepMark keeps what p, a press on a card of brief, can teach of where answers stand: the
// pieces of its sentence, each by where it is and what speaks for it, and which the app
// had marked. Which is right is the press's to say. It holds no word, so the lesson
// stays once the sentence is forgotten.
func (m *Memory) keepMark(brief string, p store.Press) error {
	if p.Answer() == (store.Letters{}) {
		return nil
	}
	chosen, err := m.Store.Choices(brief)
	if err != nil || slices.ContainsFunc(chosen, marksIn(p)) {
		return err
	}
	c := Card{Kind: p.Kind, About: p.About, Of: p.Of}
	if full, err := m.readsOf([]string{brief}).wordsOf(brief, nil).fill(&c); err != nil || !full {
		return err
	}
	kept := store.Choice{Kind: store.ChoiceMarks, Way: grammar.CuesWay, About: p.About, Said: []string{p.Of}, By: store.ChosenByWeights, Sure: 1}
	for i, o := range grammar.Options(c.One.Words, c.Other.Words) {
		at := store.LettersOf(c.Other.Words, o.From, o.To)
		cues := make([]float64, len(o.Cues))
		for j, x := range o.Cues {
			cues[j] = float64(x)
		}
		kept.Of, kept.Hints = append(kept.Of, fmt.Sprintf("%d-%d", at.From, at.To)), append(kept.Hints, cues)
		if at == p.Shown {
			kept.Best = i + 1
		}
	}
	if len(kept.Of) == 0 {
		return nil
	}
	return m.Store.AddChoices(brief, []store.Choice{kept})
}

// marksIn says of a choice that it is the pieces of the sentence p was pressed on.
func marksIn(p store.Press) func(store.Choice) bool {
	return func(c store.Choice) bool {
		return c.Kind == store.ChoiceMarks && c.Way == grammar.CuesWay && c.About == p.About && slices.Contains(c.Said, p.Of)
	}
}

// marksOf is the lessons of pressed, in their order.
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
		chosen = slices.DeleteFunc(chosen, func(c store.Choice) bool { return c.Kind != store.ChoiceMarks })
		for i, p := range pressed {
			if at := slices.IndexFunc(chosen, marksIn(p.Press)); found[i] == nil && at >= 0 {
				right := p.Answer()
				found[i] = &Mark{grammar.Marked{Options: optionsOf(chosen[at]), From: right.From, To: right.To}, id, right == p.Shown}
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

// optionsOf is the pieces c holds, none where it is damaged.
func optionsOf(c store.Choice) []grammar.Option {
	out := make([]grammar.Option, len(c.Of))
	for i, at := range c.Of {
		o := &out[i]
		if _, err := fmt.Sscanf(at, "%d-%d", &o.From, &o.To); err != nil || i >= len(c.Hints) || o.To <= o.From {
			return nil
		}
		for _, x := range c.Hints[i] {
			o.Cues = append(o.Cues, uint32(max(0, min(x, math.MaxUint32))))
		}
	}
	return out
}

// learntOfMarks is what became of them, for Performance.
func (m *Memory) learntOfMarks() (Learnt, error) {
	made, err := m.Marks()
	l := Learnt{Kind: LearntMarks, Judged: []Judged{}, Pressed: len(made.Of), Lessons: len(made.Of), Needs: grammar.MarksNeeded}
	l.Tried, l.Right, l.Start, l.Used = int(made.Trial.Tried), int(made.Trial.Right), int(made.Trial.Start), made.Used
	for _, a := range made.Of {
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
