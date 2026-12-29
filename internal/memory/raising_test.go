package memory

import (
	"testing"

	"ethertimes/internal/store"
)

// What came of the questions a story asked is counted by brief once it went out, and
// the user's Bad question stands over an answer that was found.
func TestWhatCameOfQuestionsIsCountedByBrief(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	brief := w.day(told{id: "s", words: "A bridge was drained"})
	questions := []store.Question{
		{ID: 1, Text: "Who audited the bridge?", Own: true, State: store.QuestionAnswered, Best: 1},
		{ID: 2, Text: "Who runs the bridge?", Own: true, State: store.QuestionAnswered, Best: 1},
		{ID: 3, Text: "Which wallet paid?", Own: true, State: store.QuestionDead},
	}
	choice := store.Choice{Kind: store.ChoiceWorth, About: "s", Way: 1, Took: []int{1, 2, 3}, Best: 1, By: store.ChosenByWeights}
	for i, q := range questions {
		choice.Of, choice.Hints = append(choice.Of, store.AskedOf("s", q)), append(choice.Hints, []float64{0, 0, 0, float64(i), 0})
	}
	put := func(step string) {
		t.Helper()
		if err := w.Store.UpdateBrief(brief, func(b *store.Brief) error {
			b.Step = step
			b.Stories[0].Research = &store.Research{Questions: questions, Facts: []store.Fact{{ID: 1, Quote: "Two firms looked at it.", Page: "https://audits.example"}}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	put("")
	if err := w.Store.AddChoices(brief, []store.Choice{choice}); err != nil {
		t.Fatal(err)
	}
	if l := learntOf(t, w, store.ChoiceWorth); l.Lessons != 0 || len(l.Judged) != 0 || l.Used {
		t.Errorf("before the brief went out it is %+v", l)
	}
	put(store.StepSent)
	if l := learntOf(t, w, store.ChoiceWorth); l.Lessons != 3 || len(l.Judged) != 1 || l.Judged[0] != (Judged{Brief: brief, Of: 3, Same: 2}) || l.Pressed != 0 {
		t.Errorf("once it went out it is %+v", l)
	}
	if err := w.Press(store.Press{Kind: store.ChoiceWorth, About: "s", Of: choice.Of[1], Grade: store.GradeWrong}); err != nil {
		t.Fatal(err)
	}
	if l := learntOf(t, w, store.ChoiceWorth); l.Judged[0].Same != 1 || l.Pressed != 1 {
		t.Errorf("after Bad question it is %+v", l)
	}
	// It has no card: nobody is asked which question to ask.
	deck, err := w.Deck()
	if err != nil {
		t.Fatal(err)
	}
	for kind, cards := range deck.Cards {
		for _, c := range cards {
			if c.Kind == store.ChoiceWorth {
				t.Errorf("%s has a card of %+v", kind, c)
			}
		}
	}
}
