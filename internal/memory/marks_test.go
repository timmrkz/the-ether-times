package memory

import (
	"context"
	"fmt"
	"strings"
	"slices"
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

func (w *world) learntOfMarks() Learnt {
	w.t.Helper()
	all, err := w.Learnt()
	if err != nil {
		w.t.Fatal(err)
	}
	return all[slices.IndexFunc(all, func(l Learnt) bool { return l.Kind == LearntMarks })]
}

// What the user marks says whether the app marks right, and so does its own mark where they
// say Right and leave it. Closer without a mark says nothing of where, and neither does a
// press taken back.
func TestAMarkSaysWhetherTheAppMarksRight(t *testing.T) {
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
	if l := w.learntOfMarks(); l.Kind != LearntMarks || l.Pressed != 2 || len(l.Judged) != 1 || l.Judged[0] != (Judged{brief, 2, 1}) {
		t.Errorf("Performance has %+v, want the app's mark and the one by hand", l)
	}
	was, err := w.Standing(byHand)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Unpress(was); err != nil {
		t.Fatal(err)
	}
	if l := w.learntOfMarks(); l.Pressed != 1 || len(l.Judged) != 1 || l.Judged[0] != (Judged{brief, 1, 1}) {
		t.Errorf("with one taken back Performance has %+v", l)
	}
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
