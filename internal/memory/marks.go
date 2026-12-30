package memory

import (
	"cmp"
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
	grammar.Answered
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
	cases := make([]grammar.Answered, len(of))
	for i, a := range of {
		cases[i] = a.Answered
	}
	made := Marks{Of: of}
	made.Cut, made.Trial = grammar.Learn(cases)
	made.Used = made.Trial.Won()
	m.marks.of, m.marks.made = pressed, made
	return made, nil
}

// marksOf is the lessons of pressed, in their order, but for one whose question or
// sentence is in no brief any more.
func (m *Memory) marksOf(pressed []store.Pressed) ([]Mark, error) {
	if len(pressed) == 0 {
		return nil, nil
	}
	ids, err := m.Store.Briefs()
	if err != nil {
		return nil, err
	}
	reads, found := m.readsOf(ids), make([]*Mark, len(pressed))
	left := len(pressed)
	for _, id := range slices.Backward(ids) {
		if left == 0 {
			break
		}
		chosen, err := m.Store.Choices(id)
		if err != nil {
			return nil, err
		}
		w := reads.wordsOf(id, nil)
		for i, p := range pressed {
			if found[i] != nil || !slices.ContainsFunc(chosen, func(c store.Choice) bool { return c.Kind == p.Kind && c.About == p.About }) {
				continue
			}
			c := Card{Kind: p.Kind, About: p.About, Of: p.Of}
			full, err := w.fill(&c)
			if err != nil {
				return nil, err
			}
			if !full {
				continue
			}
			from, to, ok := p.Answer().In(c.Other.Words)
			if !ok {
				continue
			}
			found[i] = &Mark{grammar.Answered{Question: c.One.Words, Sentence: c.Other.Words, From: from, To: to}, id, p.Answer() == p.Shown}
			left--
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
