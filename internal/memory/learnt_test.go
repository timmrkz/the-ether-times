package memory

import (
	"testing"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
)

func learntOf(t *testing.T, w *world, kind string) Learnt {
	t.Helper()
	all, err := w.Learnt()
	if err != nil || len(all) != len(Kinds())+3 {
		t.Fatal(all, err)
	}
	for _, l := range all {
		if l.Kind == kind {
			return l
		}
	}
	t.Fatalf("nothing of %s", kind)
	return Learnt{}
}

// The app was right by itself where the user said its pick comes near, and where
// it picked none and they found none of the few near either. A question is counted
// once, however many of its sentences they pressed.
func TestProgressCountsWhatTheAppHadRightByItself(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		best        int
		one, other  int
		right, seen bool
	}{
		"its pick is right":                    {best: 1, one: store.GradeRight, right: true, seen: true},
		"its pick is a little near":            {best: 1, one: store.GradeCloser, right: true, seen: true},
		"its pick is wrong":                    {best: 1, one: store.GradeWrong, seen: true},
		"its pick is wrong and another right":  {best: 1, one: store.GradeWrong, other: store.GradeRight, seen: true},
		"another is right and nobody said it":  {best: 1, other: store.GradeRight, seen: true},
		"it picked none and one is right":      {one: store.GradeRight, seen: true},
		"it picked none and the user found so": {one: store.GradeWrong, right: true, seen: true},
		"the user left it":                     {best: 1},
	} {
		w := newWorld(t)
		brief := w.day(told{id: "s", words: "A bridge was drained"})
		choice := store.Choice{Kind: store.ChoiceAnswers, About: whoPaid, Of: []string{"a", "b"}, Best: c.best, Sure: 0.8, By: store.ChosenByModel}
		if err := w.Store.AddChoices(brief, []store.Choice{choice}); err != nil {
			t.Fatal(err)
		}
		for of, grade := range map[string]int{"a": c.one, "b": c.other} {
			if err := w.Press("", store.Press{Kind: choice.Kind, About: whoPaid, Of: of, Grade: grade}); err != nil {
				t.Fatal(err)
			}
		}
		l := learntOf(t, w, store.ChoiceAnswers)
		if l.Pressed != 2 {
			t.Errorf("%s: %d presses stand", name, l.Pressed)
		}
		if !c.seen {
			if len(l.Judged) != 0 {
				t.Errorf("%s: %+v", name, l.Judged)
			}
			continue
		}
		if len(l.Judged) != 1 || l.Judged[0].Brief != brief || l.Judged[0].Of != 1 || (l.Judged[0].Same == 1) != c.right {
			t.Errorf("%s: %+v", name, l.Judged)
		}
	}
}

// What was found in all the app holds is asked of the user first, since the app
// goes by none of it, and says nothing of how often the app was right by itself.
func TestAnAnswerFromEverywhereIsAskedOfTheUserFirst(t *testing.T) {
	t.Parallel()
	w, brief, first, second := asking(t)
	const text = "Who audited it?"
	about := store.AskedOf("s", store.Question{ID: 5, Text: text})
	w.update(brief, func(s *store.Story) {
		s.Research.Questions = append(s.Research.Questions, store.Question{ID: 5, Text: text, Own: true, State: store.QuestionUnfound, Held: []store.Sentence{first, second}})
	})
	everywhere := store.Choice{Kind: store.ChoiceAnswers, About: about, Of: []string{first.ID(), second.ID()}, Way: 2, Hints: [][]float64{{0.7, 0.5, 0}, {0.6, 0.5, 0}}, Best: 2, Sure: 0.98, By: store.ChosenByModel, Doubted: true}
	if !research.FromEverywhere(everywhere) {
		t.Fatal("the choice is of another kind")
	}
	if err := w.Store.AddChoices(brief, []store.Choice{everywhere}); err != nil {
		t.Fatal(err)
	}
	c := w.next(store.ChoiceAnswers)
	if c == nil || c.One.Words != text || c.Other.Words != second.Words {
		t.Fatalf("the first card is %+v, want what was found in all the app holds", c)
	}
	if !c.Teaches || !c.Everywhere {
		t.Errorf("the card says it is no lesson: %+v", c)
	}
	w.press(c, store.GradeRight)
	if l := learntOf(t, w, store.ChoiceAnswers); l.Pressed != 1 || len(l.Judged) != 0 || l.Lessons != 1 {
		t.Errorf("a pick nobody went by counts as the app's: %+v", l)
	}
}

// An answer taken because its question was asked before is gone by, though another story
// brought it, stands on Memory however sure that was, and a press on it teaches.
func TestAnAnswerFromBeforeIsGoneByAndCanBeCalledWrong(t *testing.T) {
	t.Parallel()
	w, brief, first, second := asking(t)
	const text = "Who audited it?"
	w.update(brief, func(s *store.Story) {
		s.Research.Questions = append(s.Research.Questions, store.Question{ID: 5, Text: text, Own: true, State: store.QuestionAnswered, Held: []store.Sentence{second}})
	})
	before := store.Choice{Kind: store.ChoiceAnswers, About: store.AskedOf("s", store.Question{ID: 5, Text: text}), Of: []string{second.ID()}, Way: 5, Hints: [][]float64{{0, 0, 0, 0, 0.5, 0, 0, 0.5, 0.95}}, Best: 1, Sure: 0.95, By: store.ChosenByWeights}
	trust, err := w.Trust(store.ChoiceAnswers)
	if err != nil {
		t.Fatal(err)
	}
	byModel := before
	byModel.By = store.ChosenByModel
	if trust.Doubts(before) || !trust.Doubts(byModel) {
		t.Errorf("one from before is doubted: %v, one the model picked: %v", trust.Doubts(before), trust.Doubts(byModel))
	}
	if err := w.Store.AddChoices(brief, []store.Choice{before}); err != nil {
		t.Fatal(err)
	}
	var c *Card
	for c = w.next(store.ChoiceAnswers); c != nil && c.One.Words != text; c = w.next(store.ChoiceAnswers) {
		w.press(c, store.GradeRight)
	}
	if c == nil || c.Other.Words != second.Words || !c.Teaches || c.Everywhere {
		t.Fatalf("its card is %+v, not %q", c, first.Words)
	}
	lessons := learntOf(t, w, store.ChoiceAnswers).Lessons
	w.press(c, store.GradeWrong)
	if l := learntOf(t, w, store.ChoiceAnswers); l.Lessons != lessons+1 {
		t.Errorf("a press on it makes %d lessons of %d", l.Lessons, lessons)
	}
}

func TestProgressSaysWhetherTheLessonsAreUsed(t *testing.T) {
	t.Parallel()
	few, many := learntOf(t, taughtOf(t, 4, true), store.ChoiceAnswers), learntOf(t, taughtOf(t, 20, true), store.ChoiceAnswers)
	if few.Used || few.Lessons != 16 || few.Needs != trustLeast || few.Tried != 0 {
		t.Errorf("after 16 lessons it is %+v", few)
	}
	if !many.Used || many.Lessons != 80 || many.Tried != 80 || many.Start != 40 || many.Right <= many.Start || len(many.Judged) != 4 {
		t.Errorf("after 80 lessons it is %+v", many)
	}
}
