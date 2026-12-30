package memory

import (
	"testing"

	"ethertimes/internal/store"
)

// What came of the questions a story asked is counted by brief, whether or not it went
// out, one nobody had the answer to beside the others, and what the user pressed
// stands over an answer that was found.
func TestWhatCameOfQuestionsIsCountedByBrief(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	brief := w.day(told{id: "s", words: "A bridge was drained"})
	answer := store.Sentence{Words: "Two firms looked at it.", Page: "https://audits.example"}
	questions := []store.Question{
		{ID: 1, Text: "Who audited the bridge?", Own: true, State: store.QuestionAnswered, Best: 1, Sure: 1, Held: []store.Sentence{answer}},
		{ID: 2, Text: "Who runs the bridge?", Own: true, State: store.QuestionAnswered, Best: 1, Sure: 1},
		{ID: 3, Text: "Which wallet paid?", Own: true, State: store.QuestionDead},
	}
	choice := store.Choice{Kind: store.ChoiceWorth, About: "s", Way: 3, Took: []int{1, 2, 3}, Best: 1, By: store.ChosenByWeights}
	for i, q := range questions {
		choice.Of, choice.Hints = append(choice.Of, store.AskedOf("s", q)), append(choice.Hints, []float64{0, 0, 0, float64(i), 0, 0, 0, 0})
	}
	if err := w.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Stories[0].Research = &store.Research{Questions: questions, Facts: []store.Fact{{ID: 1, Quote: answer.Words, Page: answer.Page}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Store.AddChoices(brief, []store.Choice{choice}); err != nil {
		t.Fatal(err)
	}
	is := func(when string, of, same, pressed int) {
		t.Helper()
		if l := learntOf(t, w, store.ChoiceWorth); l.Lessons != 3 || len(l.Judged) != 1 || l.Judged[0] != (Judged{Brief: brief, Of: of, Same: same}) || l.Pressed != pressed {
			t.Errorf("%s it is %+v", when, l)
		}
	}
	is("with two answers", 2, 2, 0)
	if err := w.Press("", store.Press{Kind: store.ChoiceWorth, About: "s", Of: choice.Of[1], Grade: store.GradeWrong}); err != nil {
		t.Fatal(err)
	}
	is("after Bad question", 2, 1, 1)
	if err := w.Press("", store.Press{Kind: store.ChoiceAnswers, About: choice.Of[0], Of: answer.ID(), Grade: store.GradeWrong}); err != nil {
		t.Fatal(err)
	}
	is("after Wrong on the answer", 1, 0, 1)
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
