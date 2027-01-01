package main

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/memory"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
)

const saidOn = "https://news.example/said"

// aMemory gives s a story of an earlier day, whose brief takes no more changes and
// which asks a question, and one of the newest brief, which asks two, each held
// against two sentences, and goes on from the earlier one, as the app has it.
func aMemory(t *testing.T, s *EtherTimes) (brief string, first istore.Press) {
	t.Helper()
	st := s.store.data
	s.memory = &memory.Memory{Store: st}
	if s.review == nil {
		s.review = &review.Review{Store: st, Said: s.graded}
	}
	of := func(at time.Time, story istore.Story) string {
		b, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *istore.Brief) error {
			// The post it came from, whose words its light begins on.
			story.Items = []string{"post of " + story.ID}
			b.Items = append(b.Items, istore.Item{ID: story.Items[0], At: at, Text: story.Drafts[0].Headline + " on Monday.\nAcme opened the bridge to everyone on Monday."})
			b.Stories, b.Order = append(b.Stories, story), append(b.Order, story.ID)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	took := istore.Sentence{Words: "A thief took two million from it.", Page: saidOn}
	who := istore.Question{ID: 1, Text: "Who drained the bridge?", Own: true, State: istore.QuestionAnswered, Answer: []int{1}, Best: 1, Sure: 0.9, Held: []istore.Sentence{took}}
	earlier := of(testNow.AddDate(0, 0, -1), istore.Story{ID: "m0", State: istore.StateBrief, Drafts: []istore.Draft{{Headline: "A bridge was drained", Blurb: "Two million left it."}},
		Research: &istore.Research{Questions: []istore.Question{who}, Facts: []istore.Fact{{ID: 1, Quote: took.Words, Page: saidOn}}}})
	if err := st.AddChoices(earlier, []istore.Choice{{Kind: istore.ChoiceAnswers, About: istore.AskedOf("m0", who), Of: []string{took.ID()}, Best: 1, Sure: 0.9, By: istore.ChosenByModel}}); err != nil {
		t.Fatal(err)
	}
	paid, built := istore.Sentence{Words: "Acme paid the users back.", Page: saidOn}, istore.Sentence{Words: "The bridge was built by Acme.", Page: saidOn, Answer: istore.Letters{From: 24, To: 28}}
	when, no := istore.Sentence{Words: "It opens again on Monday.", Page: saidOn}, istore.Sentence{Words: "Acme runs it.", Page: saidOn}
	asked := []istore.Question{
		{ID: 1, Text: "Who paid the users back?", Own: true, Grew: istore.Sentence{Words: "The bridge pays every loss.", Page: saidOn}, State: istore.QuestionAnswered, Answer: []int{1}, Best: 1, Sure: 0.5, Held: []istore.Sentence{built, paid}},
		{ID: 2, Text: "When does it open again?", Own: true, State: istore.QuestionAnswered, Answer: []int{2}, Best: 2, Sure: 0.9, Held: []istore.Sentence{when, no}},
	}
	brief = of(testNow, istore.Story{ID: "m1", State: istore.StateBrief, Drafts: []istore.Draft{{Headline: "The bridge pays its users", Blurb: "All of them."}},
		Research: &istore.Research{Questions: asked, Facts: []istore.Fact{{ID: 1, Quote: built.Words, Page: saidOn}, {ID: 2, Quote: when.Words, Page: saidOn}}}})
	at := func(id int) string { return istore.AskedOf("m1", asked[id-1]) }
	if err := st.AddChoices(brief, []istore.Choice{
		{Kind: istore.ChoiceAnswers, About: at(1), Of: []string{built.ID(), paid.ID()}, Best: 1, Sure: 0.5, By: istore.ChosenByModel},
		{Kind: istore.ChoiceAnswers, About: at(2), Of: []string{when.ID(), no.ID()}, Best: 1, Sure: 0.9, By: istore.ChosenByModel},
		{Kind: istore.ChoiceGoesOn, About: "m1", Of: []string{"m0"}, Best: 1, Sure: 0.9, By: istore.ChosenByModel},
	}); err != nil {
		t.Fatal(err)
	}
	return brief, istore.Press{Kind: istore.ChoiceAnswers, About: at(1), Of: built.ID()}
}

// The page of a card is one the app kept, whatever the window names.
func TestMemoryOpensOnlyAPageTheAppKept(t *testing.T) {
	t.Parallel()
	s := &EtherTimes{store: memoryStore()}
	brief, first := aMemory(t, s)
	// With no app to open it from, a page that would open says so.
	if err := s.OpenMemory(brief, first); err == nil || !strings.Contains(err.Error(), "no app") {
		t.Errorf("the page of a card did not open: %v", err)
	}
	first.Of = "https://evil.example"
	if err := s.OpenMemory(brief, first); err != nil {
		t.Errorf("a link of the window's was to open: %v", err)
	}
}

// Research is told what the user said of a question's sentences.
func TestResearchHearsWhatWasPressed(t *testing.T) {
	t.Parallel()
	s := &EtherTimes{store: memoryStore()}
	if s.graded("s?1") != nil {
		t.Error("an app with no memory says something of a question")
	}
	brief, p := aMemory(t, s)
	p.Grade = istore.GradeWrong
	if err := s.PressMemory(brief, p); err != nil {
		t.Fatal(err)
	}
	if got := s.graded(p.About); len(got) != 1 || got[p.Of] != istore.GradeWrong {
		t.Errorf("research is told %v", got)
	}
	d, err := s.Memory()
	if err != nil || len(d.Cards[istore.ChoiceAnswers]) != 3 || d.Pressed[istore.ChoiceAnswers] != 1 {
		t.Errorf("the deck is %+v, %v, want the other sentence and the two other questions", d, err)
	}
}

// A question the user said is a bad one reaches research and its story.
func TestABadQuestionReachesItsStory(t *testing.T) {
	t.Parallel()
	s := &EtherTimes{store: memoryStore()}
	brief, p := aMemory(t, s)
	bad := istore.Press{Kind: istore.ChoiceWorth, About: "m1", Of: p.About, Grade: istore.GradeWrong}
	state := func() string {
		t.Helper()
		b, err := s.store.data.Brief(brief)
		if err != nil {
			t.Fatal(err)
		}
		return b.Stories[0].Research.Questions[0].State
	}
	if err := s.PressMemory(brief, bad); err != nil || state() != istore.QuestionAside || s.graded(p.About)[""] != istore.GradeWrong {
		t.Errorf("the question is %s, %v", state(), err)
	}
	if err := s.UnpressMemory(brief, bad); err != nil || state() != istore.QuestionAnswered || len(s.graded(p.About)) != 0 {
		t.Errorf("taken back the question is %s, %v", state(), err)
	}
}

// What a press on each kind of card makes of its story, on the brief being made and
// on one that went out, and taken back.
func TestAPressOnMemoryReachesItsStory(t *testing.T) {
	t.Parallel()
	for _, sent := range []bool{false, true} {
		s := &EtherTimes{store: memoryStore()}
		brief, answer := aMemory(t, s)
		if sent {
			if err := s.store.data.UpdateBrief(brief, func(b *istore.Brief) error { b.Step = istore.StepSent; return nil }); err != nil {
				t.Fatal(err)
			}
		}
		look := func() (best, earlier int) {
			t.Helper()
			shown, err := s.review.Story(brief, "m1")
			if err != nil {
				t.Fatal(err)
			}
			b, err := s.store.data.Brief(brief)
			if err != nil {
				t.Fatal(err)
			}
			return b.Stories[0].Research.Questions[0].Best, len(shown.Earlier)
		}
		line := istore.Press{Kind: istore.ChoiceGoesOn, About: "m1", Of: "m0"}
		for _, press := range []istore.Press{answer, line} {
			best, earlier := look()
			press.Grade = istore.GradeRight
			if press.Kind == istore.ChoiceAnswers {
				press.Grade = istore.GradeWrong
			}
			if err := s.PressMemory(brief, press); err != nil {
				t.Fatalf("a press on a brief sent %v: %v", sent, err)
			}
			gotBest, gotEarlier := look()
			if press.Kind == istore.ChoiceAnswers && (gotBest == 0) == sent {
				t.Errorf("sent %v, Wrong left the answer %d, want it out unless the brief went out", sent, gotBest)
			}
			if press.Kind == istore.ChoiceGoesOn && gotEarlier != 1 {
				t.Errorf("sent %v, Right shows %d earlier stories, want one", sent, gotEarlier)
			}
			if err := s.UnpressMemory(brief, press); err != nil {
				t.Fatal(err)
			}
			if a, b := look(); a != best || b != earlier {
				t.Errorf("sent %v, taken back it is %d and %d, want %d and %d", sent, a, b, best, earlier)
			}
		}
	}
}

// Z on Today takes back the act a press on a storyline is, and the press with it,
// so the card is there again.
func TestUndoOnTodayTakesThePressBack(t *testing.T) {
	t.Parallel()
	s := &EtherTimes{store: memoryStore()}
	brief, _ := aMemory(t, s)
	if err := s.PressMemory(brief, istore.Press{Kind: istore.ChoiceGoesOn, About: "m1", Of: "m0", Grade: istore.GradeRight}); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Memory(); err != nil || len(d.Cards[istore.ChoiceGoesOn]) != 0 {
		t.Fatalf("the deck is %+v, %v, want none left", d, err)
	}
	if _, err := s.review.Undo(brief); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Memory(); err != nil || len(d.Cards[istore.ChoiceGoesOn]) != 1 {
		t.Errorf("the deck is %+v, %v, want the card back", d, err)
	}
}
