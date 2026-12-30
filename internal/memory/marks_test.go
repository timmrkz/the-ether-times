package memory

import (
	"fmt"
	"slices"
	"testing"

	"ethertimes/internal/grammar"
	"ethertimes/internal/store"
)

// asked puts questions on the story s, one for each of sentences, whose pick each is.
func (w *world) asked(brief, asks string, sentences []string) {
	w.t.Helper()
	var chosen []store.Choice
	w.update(brief, func(s *store.Story) {
		s.Research.Questions = nil
		for i, words := range sentences {
			q := store.Question{ID: i + 1, Text: asks, Own: true, State: store.QuestionAnswered, Held: []store.Sentence{{Words: words, Page: said}}}
			s.Research.Questions = append(s.Research.Questions, q)
			chosen = append(chosen, store.Choice{Kind: store.ChoiceAnswers, About: store.AskedOf(s.ID, q), Of: []string{q.Held[0].ID()}, Best: 1, Sure: 0.6, By: store.ChosenByModel})
		}
	})
	if err := w.Store.AddChoices(brief, chosen); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) marks() Marks {
	w.t.Helper()
	m, err := w.Marks()
	if err != nil {
		w.t.Fatal(err)
	}
	return m
}

// What the user marks is a lesson, by the words of its card, and so is the app's own
// mark where they say Right and leave it. Closer without a mark says nothing of where,
// and a press taken back is no lesson any more.
func TestAMarkIsALessonOfWhereTheAnswerStands(t *testing.T) {
	w := newWorld(t)
	brief := w.day(told{id: "s", words: "A bridge was drained"})
	const asks = "How much did the attacker take?"
	var sentences []string
	for i := range 3 {
		sentences = append(sentences, fmt.Sprintf("Acme’s attacker took $3%d.3 million from the bridge on Monday.", i))
	}
	w.asked(brief, asks, sentences)
	press := func(grade int, marked store.Letters) store.Press {
		t.Helper()
		c := w.next(store.ChoiceAnswers)
		p := c.On()
		p.Grade, p.Marked, p.Shown = grade, marked, c.Other.Answer
		if err := w.Press(brief, p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	press(store.GradeRight, store.Letters{})
	byHand := press(store.GradeRight, store.Letters{From: 0, To: 15})
	press(store.GradeCloser, store.Letters{})
	got := w.marks()
	if len(got.Of) != 2 || !got.Of[0].Same || got.Of[1].Same || got.Used || got.Cut != grammar.Shipped() {
		t.Fatalf("the lessons are %+v, want the app's mark and the one by hand, not in use yet", got)
	}
	for i, want := range []int{21, 0} {
		if a := got.Of[i]; a.Brief != brief || a.From != want || len(a.Options) == 0 {
			t.Errorf("lesson %d is %+v, want the answer from %d", i, a, want)
		}
	}
	all, err := w.Learnt()
	if err != nil {
		t.Fatal(err)
	}
	if l := all[slices.IndexFunc(all, func(l Learnt) bool { return l.Kind == LearntMarks })]; l.Kind != LearntMarks || l.Lessons != 2 || len(l.Judged) != 1 || l.Judged[0] != (Judged{brief, 2, 1}) {
		t.Errorf("Performance has %+v", l)
	}
	// It holds no word, so it is still there once the sentence is forgotten.
	w.update(brief, func(s *store.Story) { s.Research = nil })
	w.Memory = &Memory{Store: w.Store}
	if kept := w.marks(); len(kept.Of) != 2 || !slices.Equal(kept.Of[0].Options[0].Cues, got.Of[0].Options[0].Cues) {
		t.Errorf("with the words forgotten the lessons are %+v", kept.Of)
	}
	was, err := w.Standing(byHand)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Unpress(was); err != nil {
		t.Fatal(err)
	}
	if got := w.marks(); len(got.Of) != 1 {
		t.Errorf("with one taken back the lessons are %+v", got.Of)
	}
}

// Marked otherwise often enough, the app marks that way by itself.
func TestTheAppMarksAsTheUserTaughtIt(t *testing.T) {
	w := newWorld(t)
	brief := w.day(told{id: "s", words: "A bridge was drained"})
	var sentences []string
	for i := range 40 {
		sentences = append(sentences, fmt.Sprintf("Acme's attacker took $%d.3 million from the bridge on Monday.", i+10))
	}
	w.asked(brief, "How much did the attacker take?", sentences)
	const whole = " from the bridge on Monday"
	for i := range 39 {
		p := store.Press{Kind: store.ChoiceAnswers, About: store.AskedOf("s", store.Question{ID: i + 1, Text: "How much did the attacker take?"}), Of: store.Sentence{Words: sentences[i], Page: said}.ID(), Grade: store.GradeRight}
		p.Shown, p.Marked = store.Letters{From: 21, To: 34}, store.Letters{From: 21, To: 34 + len(whole)}
		if err := w.Press(brief, p); err != nil {
			t.Fatal(err)
		}
	}
	got := w.marks()
	if !got.Used || got.Trial.Right <= got.Trial.Start {
		t.Fatalf("39 marks alike are not in use: %+v", got.Trial)
	}
	c := w.next(store.ChoiceAnswers)
	if at := c.Other.Answer; c.Other.Words[at.From:at.To] != "$49.3 million"+whole {
		t.Errorf("the next card marks %q", c.Other.Words[at.From:at.To])
	}
}
