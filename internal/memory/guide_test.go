package memory

import (
	"testing"
	"time"

	"ethertimes/internal/store"
)

const said = "https://news.example/said"

// whoPaid names the question of the story s of asking.
var whoPaid = store.AskedOf("s", store.Question{ID: 4, Text: "Who paid the users back?"})

// asking is a brief whose story s asks who paid, held against two sentences, the
// app having picked the first.
func asking(t *testing.T) (w *world, brief string, first, second store.Sentence) {
	t.Helper()
	w = newWorld(t)
	brief = w.day(told{id: "s", words: "A bridge was drained"})
	first = store.Sentence{Words: "The bridge was built by Acme.", Page: said, Title: "The bridge", Day: noon}
	second = store.Sentence{Words: "Acme paid the users back.", Page: said}
	w.update(brief, func(s *store.Story) {
		s.Research.Facts = []store.Fact{{ID: 1, Quote: first.Words, Page: said}}
		s.Research.Questions = []store.Question{{ID: 4, Text: "Who paid the users back?", Own: true, State: store.QuestionAnswered, Answer: []int{1}, Best: 1, Sure: 0.6, Held: []store.Sentence{first, second}}}
	})
	if err := w.Store.AddChoices(brief, []store.Choice{{Kind: store.ChoiceAnswers, About: whoPaid, Of: []string{first.ID(), second.ID()}, Best: 1, Sure: 0.6, By: store.ChosenByModel},
		{Kind: store.ChoiceAsks, About: whoPaid, Of: []string{"trades | bridge"}, Best: 1, Sure: 1, By: store.ChosenByModel}}); err != nil {
		t.Fatal(err)
	}
	return w, brief, first, second
}

func (w *world) update(brief string, fn func(s *store.Story)) {
	w.t.Helper()
	if err := w.Store.UpdateBrief(brief, func(b *store.Brief) error { fn(&b.Stories[0]); return nil }); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) next(kind string) *Card {
	w.t.Helper()
	d, err := w.Deck()
	if err != nil {
		w.t.Fatal(err)
	}
	if d.Waiting[kind] != len(d.Cards[kind]) {
		w.t.Errorf("%d cards wait and %d are there", d.Waiting[kind], len(d.Cards[kind]))
	}
	if len(d.Cards[kind]) == 0 {
		return nil
	}
	return &d.Cards[kind][0]
}

func (w *world) press(c *Card, grade int) {
	w.t.Helper()
	p := c.On()
	p.Grade = grade
	if err := w.Press(p); err != nil {
		w.t.Fatal(err)
	}
}

func TestACardAsksOfTheAppsPickAndThenOfTheNext(t *testing.T) {
	w, _, first, second := asking(t)
	c := w.next(store.ChoiceAnswers)
	if c == nil || c.One.Words != "Who paid the users back?" || c.Story != "A bridge was drained" || c.Other != (Side{Words: first.Words, More: "The bridge", From: "news.example", Page: said, Day: noon}) {
		t.Fatalf("the first card is %+v", c)
	}
	picked := c
	w.press(c, store.GradeWrong)
	if c = w.next(store.ChoiceAnswers); c == nil || c.Other.Words != second.Words {
		t.Fatalf("after a wrong one the card is %+v, want the other sentence", c)
	}
	w.press(c, store.GradeRight)
	if c = w.next(store.ChoiceAnswers); c != nil {
		t.Errorf("a question settled is asked again: %+v", c)
	}
	// Taken back, the card is there again.
	for _, of := range []store.Sentence{second, first} {
		p := picked.On()
		p.Of = of.ID()
		was, err := w.Standing(p)
		if err != nil || was.Seq == 0 {
			t.Fatal(was, err)
		}
		if err := w.Unpress(was); err != nil {
			t.Fatal(err)
		}
	}
	if c = w.next(store.ChoiceAnswers); c == nil || c.On() != picked.On() {
		t.Errorf("with both taken back the card is %+v, want the first", c)
	}
}

// What is learned from is what the user said, on a brief that went out too.
func TestThePressesStandOverTheAppsChoices(t *testing.T) {
	w, brief, _, _ := asking(t)
	if err := w.Store.UpdateBrief(brief, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	w.press(w.next(store.ChoiceAnswers), store.GradeWrong)
	chosen, err := w.Choices(brief)
	if err != nil || len(chosen) != 2 || chosen[0].Best != 0 || chosen[0].By != store.ChosenByUser || chosen[1].Best != 0 {
		t.Errorf("what is learned from is %+v, %v, want the user's no of the sentence and so of the tool", chosen, err)
	}
}

// Every run before questions were held against sentences closed them by its plan.
// Once the brief went out nothing goes by that any more, and it is no card.
func TestAQuestionThePlanClosedIsACardToo(t *testing.T) {
	w := newWorld(t)
	brief := w.day(told{id: "s", words: "A bridge was drained"})
	w.update(brief, func(s *store.Story) {
		s.Research.Facts = []store.Fact{{ID: 1, Quote: "Acme paid the users back.", Page: said}}
		s.Research.Questions = []store.Question{
			{ID: 4, Text: "Who paid?", Own: true, State: store.QuestionAnswered, Answer: []int{1}},
			{ID: 5, Text: "Why did it happen?", Reason: true, State: store.QuestionAnswered, Answer: []int{1}},
			{ID: 6, Text: "Who else?", Own: true, State: store.QuestionOpen},
		}
	})
	c := w.next(store.ChoiceAnswers)
	if c == nil || c.One.Words != "Who paid?" || c.Other.Words != "Acme paid the users back." {
		t.Fatalf("the card is %+v", c)
	}
	if err := w.Store.UpdateBrief(brief, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	if c = w.next(store.ChoiceAnswers); c != nil {
		t.Errorf("a brief that went out asks %+v", c)
	}
}

func TestEachKindHasCardsOfItsOwnWords(t *testing.T) {
	w := newWorld(t)
	before := w.day(told{id: "a", words: "The upgrade has a date"})
	w.update(before, func(s *store.Story) {
		s.Research.Facts = []store.Fact{{ID: 3, Quote: "The upgrade doubles the blobs.", Page: said}}
	})
	brief := w.day(told{id: "b", words: "The upgrade is live"})
	if err := w.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items = append(b.Items, store.Item{ID: "p", Title: "It is live", Text: "More of it.", Author: "a client", URL: said, At: noon}, store.Item{ID: "o", Text: "The upgrade went live."})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Store.AddChoices(brief, []store.Choice{
		{Kind: store.ChoiceGoesOn, About: "b", Of: []string{"a"}, Best: 1, Sure: 0.95, By: store.ChosenByModel},
		{Kind: store.ChoiceKnown, About: "b", Of: []string{"a/3"}, Best: 1, Sure: 0.9, By: store.ChosenByModel},
		{Kind: store.ChoiceEvent, About: "p", Of: []string{"o"}, Best: 0, Sure: 0.7, By: store.ChosenByModel},
	}); err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[string][2]Side{
		store.ChoiceGoesOn: {{Words: "The upgrade is live", Brief: brief}, {Words: "The upgrade has a date", Brief: before}},
		store.ChoiceKnown:  {{Words: "The upgrade is live", Brief: brief}, {Words: "The upgrade doubles the blobs.", From: "news.example", Page: said, Day: noon.Add(2 * 24 * time.Hour).Truncate(24 * time.Hour)}},
		store.ChoiceEvent:  {{Words: "It is live", More: "More of it.", From: "a client", Page: said, Day: noon}, {Words: "The upgrade went live."}},
	} {
		if c := w.next(kind); c == nil || c.Kind != kind || c.One != want[0] || c.Other != want[1] {
			t.Errorf("the card of %q is %+v, want %+v", kind, c, want)
		}
	}
	// What the reader is told first goes with a press.
	c := w.next(store.ChoiceKnown)
	w.press(c, store.GradeRight)
	known := func() *store.Known {
		k, err := w.Needed(brief, "b")
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	if k := known(); k == nil || k.Quote != "The upgrade doubles the blobs." {
		t.Errorf("the reader is told %+v first, want the sentence", k)
	}
	w.press(c, store.GradeWrong)
	if k := known(); k != nil {
		t.Errorf("the reader is told %+v first, want nothing", k)
	}
}

func TestAPressOfNoCardIsRefused(t *testing.T) {
	w, _, first, _ := asking(t)
	for _, p := range []store.Press{
		{Kind: "taste", About: whoPaid, Of: first.ID()},
		{Kind: store.ChoiceAnswers, About: whoPaid, Of: first.ID(), Grade: 3},
		{Kind: store.ChoiceAnswers, Of: first.ID()},
	} {
		if err := w.Press(p); err == nil {
			t.Errorf("the press %+v was taken", p)
		}
	}
	if pressed, err := w.Store.Decisions().Presses(); err != nil || len(pressed) != 0 {
		t.Errorf("the log has %v, %v, want nothing", pressed, err)
	}
}

// A post is held against several others, each a card of its own, and a pair the
// weights were sure of is none.
func TestEveryPairInDoubtIsACard(t *testing.T) {
	w := newWorld(t)
	brief := w.day(told{id: "s", words: "The upgrade is live"})
	if err := w.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for _, id := range []string{"p", "o", "q", "r"} {
			b.Items = append(b.Items, store.Item{ID: id, Title: "It is live, says " + id})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Store.AddChoices(brief, []store.Choice{
		{Kind: store.ChoiceEvent, About: "p", Of: []string{"o"}, Best: 1, Sure: 0.9, By: store.ChosenByModel},
		{Kind: store.ChoiceEvent, About: "p", Of: []string{"q"}, Sure: 0.6, By: store.ChosenByWeights},
		{Kind: store.ChoiceEvent, About: "p", Of: []string{"r"}, Sure: 0.99, By: store.ChosenByWeights},
	}); err != nil {
		t.Fatal(err)
	}
	c := w.next(store.ChoiceEvent)
	if c == nil || c.Of != "q" {
		t.Fatalf("the first card is %+v, want the pair in most doubt", c)
	}
	w.press(c, store.GradeWrong)
	if c = w.next(store.ChoiceEvent); c == nil || c.Of != "o" {
		t.Fatalf("the second card is %+v, want the other pair", c)
	}
	chosen, err := w.Choices(brief)
	if err != nil || chosen[1].By != store.ChosenByUser || chosen[1].Best != 0 {
		t.Errorf("the pair is %+v, %v, want the user's no", chosen, err)
	}
	w.press(c, store.GradeRight)
	if c = w.next(store.ChoiceEvent); c != nil {
		t.Errorf("a pair the weights are sure of is asked: %+v", c)
	}
}
