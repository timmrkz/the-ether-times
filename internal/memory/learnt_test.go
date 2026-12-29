package memory

import (
	"testing"

	"ethertimes/internal/store"
)

func learntOf(t *testing.T, w *world, kind string) Learnt {
	t.Helper()
	all, err := w.Learnt()
	if err != nil || len(all) != len(Kinds())+1 {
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
			if err := w.Press(store.Press{Kind: choice.Kind, About: whoPaid, Of: of, Grade: grade}); err != nil {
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
