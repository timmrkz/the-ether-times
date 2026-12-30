package memory

import (
	"cmp"
	"fmt"
	"slices"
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
		{Kind: store.ChoiceAsks, About: whoPaid, Of: []string{"trades", "fees"}, Said: []string{first.ID(), second.ID()}, Way: 2, Hints: [][]float64{{1, 1, 0}, {1, 0, 0}}, Best: 1, Sure: 1, By: store.ChosenByModel}}); err != nil {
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
	if err := w.Press(c.Brief, p); err != nil {
		w.t.Fatal(err)
	}
}

func TestACardAsksOfTheAppsPickAndThenOfTheNext(t *testing.T) {
	w, _, first, second := asking(t)
	c := w.next(store.ChoiceAnswers)
	if c == nil || c.One.Words != "Who paid the users back?" || c.Story != "A bridge was drained" || c.Other != (Side{Words: first.Words, More: "The bridge", From: "news.example", Page: said, Day: noon, Answer: store.Letters{From: 24, To: 28}}) {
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

// The answer is marked in its sentence, counted in letters as the window counts them,
// and nothing is where the app is not sure. The words the user marked are kept with
// their press, which stands on the card whatever was marked.
func TestACardMarksTheAnswerInItsSentence(t *testing.T) {
	w := newWorld(t)
	brief := w.day(told{id: "s", words: "A bridge was drained"})
	const asks = "How much did the attacker take?"
	sure := store.Sentence{Words: "Acme’s attacker took $39.3 million from the bridge on Monday.", Page: said}
	unsure := store.Sentence{Words: "Nobody has said so far.", Page: said}
	w.update(brief, func(s *store.Story) {
		s.Research.Questions = []store.Question{{ID: 4, Text: asks, Own: true, State: store.QuestionAnswered, Held: []store.Sentence{sure, unsure}}}
	})
	about := store.AskedOf("s", store.Question{ID: 4, Text: asks})
	if err := w.Store.AddChoices(brief, []store.Choice{{Kind: store.ChoiceAnswers, About: about, Of: []string{sure.ID(), unsure.ID()}, Best: 1, Sure: 0.6, By: store.ChosenByModel}}); err != nil {
		t.Fatal(err)
	}
	c := w.next(store.ChoiceAnswers)
	at := c.Other.Answer
	if got := string([]rune(c.Other.Words)[at.From:at.To]); got != "$39.3 million" {
		t.Errorf("marked is %q, %+v", got, at)
	}
	p := c.On()
	p.Grade, p.Marked = store.GradeRight, store.Letters{From: 0, To: 15}
	if err := w.Press(brief, p); err != nil {
		t.Fatal(err)
	}
	if was, err := w.Standing(c.On()); err != nil || was.Marked != p.Marked {
		t.Errorf("kept is %+v, %v, want the words marked", was, err)
	}
	p.Grade, p.Marked = store.GradeWrong, store.Letters{}
	if err := w.Press("", p); err != nil {
		t.Fatal(err)
	}
	if c = w.next(store.ChoiceAnswers); c == nil || c.Other.Words != unsure.Words || c.Other.Answer != (store.Letters{}) {
		t.Errorf("the card after is %+v, want nothing marked", c)
	}
}

// What the reading model marked as research held the sentence is what the card marks, and
// a mark that is not in the sentence marks nothing the app could show.
func TestACardMarksWhatResearchRead(t *testing.T) {
	for name, c := range map[string]struct {
		at   store.Letters
		want string
	}{
		"as it was read":    {store.Letters{From: 0, To: 4}, "Acme"},
		"past the sentence": {store.Letters{From: 0, To: 400}, "$39.3 million"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			brief := w.day(told{id: "s", words: "A bridge was drained"})
			q := store.Question{ID: 4, Text: "How much did the attacker take?", Own: true, State: store.QuestionAnswered}
			q.Held = []store.Sentence{{Words: "Acme’s attacker took $39.3 million from the bridge on Monday.", Page: said, Answer: c.at}}
			w.update(brief, func(s *store.Story) { s.Research.Questions = []store.Question{q} })
			if err := w.Store.AddChoices(brief, []store.Choice{{Kind: store.ChoiceAnswers, About: store.AskedOf("s", q), Of: []string{q.Held[0].ID()}, Best: 1, Sure: 0.6, By: store.ChosenByModel}}); err != nil {
				t.Fatal(err)
			}
			other := w.next(store.ChoiceAnswers).Other
			if got := string([]rune(other.Words)[other.Answer.From:other.Answer.To]); got != c.want {
				t.Errorf("marked is %q, want %q", got, c.want)
			}
		})
	}
}

// A card says what its question was asked of, the sentence too, without what the page
// of an earlier brief puts around it. A question the user said is a bad one has no
// more cards, and one taken back has them again.
func TestACardSaysWhatItsQuestionGrewFrom(t *testing.T) {
	w, brief, first, _ := asking(t)
	grew := func(want string) *Card {
		t.Helper()
		c := w.next(store.ChoiceAnswers)
		if c == nil || c.Grew != want {
			t.Fatalf("the card is %+v, want it to have grown from %q", c, want)
		}
		return c
	}
	grew("")
	w.update(brief, func(s *store.Story) { s.Research.Questions[0].From = 1 })
	grew(first.Words)
	w.update(brief, func(s *store.Story) {
		s.Research.Questions[0].Grew = store.Sentence{Words: `(news) "Acme calls it \"the bridge\"."`, Page: said}
	})
	c := grew(`Acme calls it "the bridge".`)
	bad := store.Press{Kind: store.ChoiceWorth, About: "s", Of: c.About, Grade: store.GradeWrong}
	if err := w.Press("", bad); err != nil {
		t.Fatal(err)
	}
	if c := w.next(store.ChoiceAnswers); c != nil {
		t.Errorf("a bad question still has the card %+v", c)
	}
	was, err := w.Standing(bad)
	if err != nil || w.Unpress(was) != nil || w.next(store.ChoiceAnswers) == nil {
		t.Errorf("taken back it has no card, %v", err)
	}
	bad.About = "other"
	if err := w.Press("", bad); err == nil {
		t.Error("a press on the question of another story was kept")
	}
}

// What is learned from is what the user said, on a brief that went out too.
func TestThePressesStandOverTheAppsChoices(t *testing.T) {
	w, brief, _, _ := asking(t)
	if err := w.Store.UpdateBrief(brief, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	w.press(w.next(store.ChoiceAnswers), store.GradeWrong)
	chosen, err := w.settled(brief)
	if err != nil || len(chosen) != 2 || chosen[0].Best != 0 || chosen[0].By != store.ChosenByUser || chosen[1].Best != 0 {
		t.Errorf("what is learned from is %+v, %v, want the user's no of the sentence and so of the tool", chosen, err)
	}
}

// A tool learns from the presses on what it said: the one whose sentence is right
// gave the answer, though the model took another's or was sure of none, and it is
// counted on Progress.
func TestAPressOnWhatAToolSaidIsOfTheToolToo(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		first, second int
		unsure        bool
		best          int
		by            string
	}{
		"another tool's is right":               {first: store.GradeWrong, second: store.GradeRight, best: 2, by: store.ChosenByUser},
		"both are wrong":                        {first: store.GradeWrong, second: store.GradeWrong, by: store.ChosenByUser},
		"the app was unsure and both are wrong": {first: store.GradeWrong, second: store.GradeWrong, unsure: true, by: store.ChosenByUser},
		"left as they are":                      {best: 1, by: store.ChosenByModel},
	} {
		w, brief, first, second := asking(t)
		if c.unsure {
			chosen, err := w.Store.Choices(brief)
			if err != nil {
				t.Fatal(err)
			}
			chosen[1].Best = -1
			if err := w.Store.AddChoices(brief, chosen[1:]); err != nil {
				t.Fatal(err)
			}
		}
		for of, grade := range map[string]int{first.ID(): c.first, second.ID(): c.second} {
			if err := w.Press("", store.Press{Kind: store.ChoiceAnswers, About: whoPaid, Of: of, Grade: grade}); err != nil {
				t.Fatal(err)
			}
		}
		chosen, err := w.settled(brief)
		if err != nil || len(chosen) < 2 || chosen[len(chosen)-1].Best != c.best || chosen[len(chosen)-1].By != c.by {
			t.Errorf("%s: what the tools learn from is %+v, %v", name, chosen, err)
		}
		l := learntOf(t, w, store.ChoiceAsks)
		if on := c.first != 0; on != (l.Pressed == 2 && len(l.Judged) == 1 && (l.Judged[0].Same == 1) == c.unsure) || l.Lessons != min(1, c.best) {
			t.Errorf("%s: Progress says %+v", name, l)
		}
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

// A pair may stand beside what an earlier brief told, a post of it or its own words.
func TestAPostOfAnEarlierBriefHasItsWords(t *testing.T) {
	w := newWorld(t)
	before := w.day(told{id: "a", words: "Congress bans bets on war"})
	brief := w.day(told{id: "b", words: "Bets on war are against the law"})
	for id, it := range map[string]store.Item{before: {ID: "o", Text: "Both chambers passed it."}, brief: {ID: "p", Title: "It is the law"}} {
		if err := w.Store.UpdateBrief(id, func(b *store.Brief) error {
			b.Items = append(b.Items, it)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	said := store.Again{Brief: before, Story: "a"}.ID()
	for of, want := range map[string]Side{"o": {Words: "Both chambers passed it."}, said: {Words: "Congress bans bets on war", Brief: before}} {
		if err := w.Store.AddChoices(brief, []store.Choice{{Kind: store.ChoiceEvent, About: "p", Of: []string{of}, Best: 1, Sure: 0.7, By: store.ChosenByModel}}); err != nil {
			t.Fatal(err)
		}
		c := w.next(store.ChoiceEvent)
		if c == nil || c.Of != of || c.One.Words != "It is the law" || c.Other != want {
			t.Errorf("the card beside %q is %+v, want %+v", of, c, want)
			continue
		}
		w.press(c, store.GradeRight)
	}
	// A press of a brief that is not there opens nothing.
	if page, err := w.Page("2020-01-01", store.Press{Kind: store.ChoiceEvent, About: "p", Of: said}); page != "" || err != nil {
		t.Errorf("a brief nobody wrote opens %q, %v", page, err)
	}
}

func TestAPressOfNoCardIsRefused(t *testing.T) {
	w, _, first, _ := asking(t)
	for _, p := range []store.Press{
		{Kind: "taste", About: whoPaid, Of: first.ID()},
		{Kind: store.ChoiceAnswers, About: whoPaid, Of: first.ID(), Grade: 3},
		{Kind: store.ChoiceAnswers, Of: first.ID()},
		{Kind: store.ChoiceAnswers, About: whoPaid, Of: first.ID(), Grade: store.GradeWrong, Marked: store.Letters{From: 1, To: 4}},
		{Kind: store.ChoiceAnswers, About: whoPaid, Of: first.ID(), Grade: store.GradeRight, Marked: store.Letters{From: 4, To: 4}},
		{Kind: store.ChoiceGoesOn, About: "a", Of: "b", Grade: store.GradeRight, Marked: store.Letters{From: 1, To: 4}},
	} {
		if err := w.Press("", p); err == nil {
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
	chosen, err := w.settled(brief)
	if err != nil || chosen[1].By != store.ChosenByUser || chosen[1].Best != 0 {
		t.Errorf("the pair is %+v, %v, want the user's no", chosen, err)
	}
	w.press(c, store.GradeRight)
	if c = w.next(store.ChoiceEvent); c != nil {
		t.Errorf("a pair the weights are sure of is asked: %+v", c)
	}
}

// With the doubtful cards alone the user would never meet one the app is sure of.
func TestOneCardInTenIsDrawnByLot(t *testing.T) {
	const all = 60
	var cards []Card
	for i := range all {
		cards = append(cards, Card{About: fmt.Sprint("q", i), Of: "a", Teaches: i < 50, doubt: float64(all-i) / 200})
	}
	drawnAt := func(pressed int) (drawn []int) {
		dealt := slices.Clone(cards)
		mixIn(dealt, pressed)
		if len(dealt) != all || len(slices.CompactFunc(slices.SortedFunc(slices.Values(dealt), func(a, b Card) int { return cmp.Compare(a.About, b.About) }), func(a, b Card) bool { return a.About == b.About })) != all {
			t.Fatal("a card was lost or came twice")
		}
		rest := slices.DeleteFunc(slices.Clone(dealt), func(c Card) bool {
			i := slices.IndexFunc(dealt, func(d Card) bool { return d.About == c.About })
			return i < deckMost && i%oneIn == oneIn-1-pressed%oneIn
		})
		if !slices.IsSortedFunc(rest, func(a, b Card) int { return cmp.Compare(b.doubt, a.doubt) }) {
			t.Error("the others lost their order")
		}
		for i := oneIn - 1 - pressed%oneIn; i < deckMost; i += oneIn {
			if !dealt[i].Teaches {
				t.Errorf("the one drawn at %d teaches nothing", i)
			}
			drawn = append(drawn, i)
		}
		return drawn
	}
	if got := drawnAt(0); !slices.Equal(got, []int{9, 19, 29, 39}) {
		t.Errorf("drawn at %v", got)
	}
	// Counted on from the presses before, so one who answers a few a day meets them too.
	if got := drawnAt(17); !slices.Equal(got, []int{2, 12, 22, 32}) {
		t.Errorf("after 17 presses drawn at %v", got)
	}
	few := []Card{{About: "a"}, {About: "b"}}
	mixIn(few, 9)
	if few[0].About != "a" {
		t.Error("with nothing to teach the order changed")
	}
}

// settled is what was chosen for brief with what the user pressed over it.
func (w *world) settled(brief string) ([]store.Choice, error) {
	over, err := w.Settled()
	if err != nil {
		return nil, err
	}
	return over.Choices(brief)
}

// A sentence the user said is right is a voice for what it tells, but not for the story
// they said it of, which asks the same thing again in other words.
func TestWhatTheUserSaidIsRightSpeaksForOtherStories(t *testing.T) {
	w, _, first, second := asking(t)
	w.press(w.next(store.ChoiceAnswers), store.GradeWrong)
	w.press(w.next(store.ChoiceAnswers), store.GradeRight)
	for story, want := range map[string]int{"s": 0, "another": 1} {
		got, err := w.Rights(store.AskedOf(story, store.Question{ID: 9, Text: "Who made the users whole?"}))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want || got[first.ID()] || want == 1 && !got[second.ID()] {
			t.Errorf("for %s the right ones are %v, want %d", story, got, want)
		}
	}
}
