package memory

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ethertimes/engine/reader"
	"ethertimes/internal/store"
)

// asked puts questions on the story s, one for each of sentences, whose pick each is, with
// answer marked in it as the reading model did.
func (w *world) asked(brief, asks, answer string, sentences []string) {
	w.t.Helper()
	var chosen []store.Choice
	w.update(brief, func(s *store.Story) {
		s.Research.Questions = nil
		for i, words := range sentences {
			held := store.Sentence{Words: words, Page: said}
			if at := strings.Index(words, answer); at >= 0 && answer != "" {
				held.Answer = store.LettersOf(words, at, at+len(answer))
			}
			q := store.Question{ID: i + 1, Text: asks, Own: true, State: store.QuestionAnswered, Held: []store.Sentence{held}}
			s.Research.Questions = append(s.Research.Questions, q)
			chosen = append(chosen, store.Choice{Kind: store.ChoiceAnswers, About: store.AskedOf(s.ID, q), Of: []string{held.ID()}, Best: 1, Sure: 0.6, By: store.ChosenByModel})
		}
	})
	if err := w.Store.AddChoices(brief, chosen); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) lessons() []Mark {
	w.t.Helper()
	of, err := w.Marks()
	if err != nil {
		w.t.Fatal(err)
	}
	return of
}

// What the user marks is a lesson, by the words of its card, and so is the app's own
// mark where they say Right and leave it. Closer without a mark says nothing of where,
// and a press taken back is no lesson any more, nor is one whose sentence is forgotten.
func TestAMarkIsALessonOfWhereTheAnswerStands(t *testing.T) {
	w := newWorld(t)
	brief := w.day(told{id: "s", words: "A bridge was drained"})
	const asks = "How much did the attacker take?"
	var sentences []string
	for i := range 3 {
		sentences = append(sentences, fmt.Sprintf("Acme’s attacker took $39.3 million from bridge %d on Monday.", i))
	}
	w.asked(brief, asks, "$39.3 million", sentences)
	press := func(grade int, marked store.Letters) store.Press {
		t.Helper()
		c := w.next(store.ChoiceAnswers)
		p := c.On()
		p.Grade, p.Marked, p.Shown = grade, marked, c.Other.Answer
		if err := w.Press(p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	press(store.GradeRight, store.Letters{})
	byHand := press(store.GradeRight, store.Letters{From: 0, To: 15})
	press(store.GradeCloser, store.Letters{})
	got := w.lessons()
	if len(got) != 2 || !got[0].Same || got[1].Same {
		t.Fatalf("the lessons are %+v, want the app's mark and the one by hand", got)
	}
	for i, want := range []string{"$39.3 million", "Acme’s attacker"} {
		if a := got[i]; a.Brief != brief || a.Question != asks || a.Sentence[a.From:a.To] != want {
			t.Errorf("lesson %d is %+v, want the answer %q", i, a, want)
		}
	}
	all, err := w.Learnt()
	if err != nil {
		t.Fatal(err)
	}
	if l := all[len(all)-1]; l.Kind != LearntMarks || l.Lessons != 2 || len(l.Judged) != 1 || l.Judged[0] != (Judged{brief, 2, 1}) {
		t.Errorf("Performance has %+v", l)
	}
	was, err := w.Standing(byHand)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Unpress(was); err != nil {
		t.Fatal(err)
	}
	if got := w.lessons(); len(got) != 1 {
		t.Errorf("with one taken back the lessons are %+v", got)
	}
	w.update(brief, func(s *store.Story) { s.Research = nil })
	w.Memory = &Memory{Store: w.Store}
	if got := w.lessons(); len(got) != 0 {
		t.Errorf("with the words forgotten the lessons are %+v", got)
	}
}

// The marks teach the reading model once they do better on marks they had not seen. It is
// asked about them once, and again only after a new one, and a model that can't be asked
// leaves everything as it was.
func TestTheMarksTeachTheReadingModel(t *testing.T) {
	w := newWorld(t)
	brief := w.day(told{id: "s", words: "A bridge was drained"})
	const asks, answer = "How much did the attacker take?", "from the bridge"
	var sentences []string
	for i := range 41 {
		sentences = append(sentences, fmt.Sprintf("Attackers took $%d.3 million from the bridge on Monday.", i+10))
	}
	w.asked(brief, asks, "", sentences)
	press := func(i int) {
		t.Helper()
		q := store.Question{ID: i + 1, Text: asks}
		p := store.Press{Kind: store.ChoiceAnswers, About: store.AskedOf("s", q), Of: store.Sentence{Words: sentences[i], Page: said}.ID(), Grade: store.GradeRight}
		at := strings.Index(sentences[i], answer)
		p.Marked = store.LettersOf(sentences[i], at, at+len(answer))
		if err := w.Press(p); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 40 {
		press(i)
	}
	var handed []int
	lessons := func(_ context.Context, asked []reader.Asked) ([]reader.Lesson, error) {
		handed = append(handed, len(asked))
		var out []reader.Lesson
		for _, a := range asked {
			ask := reader.NewAsk(a.Question, a.Sentence)
			l, ok, err := ask.Lesson(pointing(ask, a), a.From, a.To)
			if err != nil || !ok {
				t.Fatalf("%+v is no lesson, %v", a, err)
			}
			out = append(out, l)
		}
		return out, nil
	}
	gone := errors.New("gone")
	if by, _, err := w.Taught(t.Context(), func(context.Context, []reader.Asked) ([]reader.Lesson, error) { return nil, gone }); by != nil || !errors.Is(err, gone) {
		t.Errorf("a model that can't be asked taught %v, %v", by, err)
	}
	for range 2 {
		by, how, err := w.Taught(t.Context(), lessons)
		if err != nil || by == nil || !how.Learned || how.Cases != 40 || how.Right <= how.Start {
			t.Fatalf("40 marks alike taught %+v, %v", how, err)
		}
	}
	all, err := w.Learnt()
	if err != nil {
		t.Fatal(err)
	}
	if l := all[len(all)-1]; !l.Used || l.Tried != 32 {
		t.Errorf("Performance has %+v", l)
	}
	press(40)
	if all, err = w.Learnt(); err != nil || all[len(all)-1].Tried != 0 {
		t.Errorf("with a mark nobody read Performance has %+v, %v", all[len(all)-1], err)
	}
	if _, _, err := w.Taught(t.Context(), lessons); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(handed, []int{40, 41}) {
		t.Errorf("the model read %v marks, want each time once", handed)
	}
}

// pointing is states of ask that hold where the answer of a begins and ends, each on a
// number of its own, which the maker's last step makes little of.
func pointing(ask reader.Ask, a reader.Asked) [][]float64 {
	states := make([][]float64, len(ask.Pieces))
	for i := range states {
		states[i] = make([]float64, 384)
	}
	// One piece stands behind each sentence.
	states[len(reader.NewAsk(a.Question, a.Sentence[:a.From]).Pieces)-1][0] = 30
	states[len(reader.NewAsk(a.Question, a.Sentence[:a.To]).Pieces)-2][1] = 30
	return states
}

// The page has the answers marked in cards from before the app had the reading model, once
// each, and leaves those research marked. What it is too unsure of stays unmarked.
func TestThePageHasOldCardsMarked(t *testing.T) {
	w := newWorld(t)
	brief := w.day(told{id: "s", words: "A bridge was drained"})
	const marked, old, none = "Acme’s attacker took $39.3 million.", "Its attacker took $12 million.", "Nobody has said so far."
	w.asked(brief, "How much did the attacker take?", "$39.3 million", []string{marked, old, none})
	left, err := w.Unmarked()
	if err != nil || len(left) != 2 {
		t.Fatalf("unmarked are %+v, %v", left, err)
	}
	read := func(_ context.Context, _ string, sentences []string) ([]reader.Mark, error) {
		at := strings.Index(sentences[0], "$")
		if at < 0 {
			return []reader.Mark{{To: 6, Sure: 0.01}}, nil
		}
		return []reader.Mark{{From: at, To: len(sentences[0]) - 1, Sure: 0.9}}, nil
	}
	got, err := w.MarkCards(t.Context(), read, left)
	if err != nil || len(got) != 1 || got[0].Answer != (store.Letters{From: 18, To: 29}) {
		t.Fatalf("marked %+v, %v", got, err)
	}
	if left, err = w.Unmarked(); err != nil || len(left) != 0 {
		t.Errorf("still unmarked are %+v, %v", left, err)
	}
	d, err := w.Deck()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range d.Cards[store.ChoiceAnswers] {
		from, to, _ := c.Other.Answer.In(c.Other.Words)
		if got, want := c.Other.Words[from:to], map[string]string{marked: "$39.3 million", old: "$12 million"}[c.Other.Words]; got != want {
			t.Errorf("%q marks %q, want %q", c.Other.Words, got, want)
		}
	}
}
