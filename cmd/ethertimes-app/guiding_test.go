package main

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/memory"
	istore "ethertimes/internal/store"
)

const saidOn = "https://news.example/said"

// aMemory gives s a story of an earlier day and one of the newest brief, which
// asks two questions, each held against two sentences, and goes on from the
// earlier one, as the app has it.
func aMemory(t *testing.T, s *EtherTimes) (brief string, first istore.Press) {
	t.Helper()
	st := s.store.data
	s.memory = &memory.Memory{Store: st}
	of := func(at time.Time, story istore.Story) string {
		b, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *istore.Brief) error {
			b.Stories, b.Order = append(b.Stories, story), append(b.Order, story.ID)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	of(testNow.AddDate(0, 0, -1), istore.Story{ID: "m0", State: istore.StateBrief, Drafts: []istore.Draft{{Headline: "A bridge was drained", Blurb: "Two million left it."}}})
	paid, built := istore.Sentence{Words: "Acme paid the users back.", Page: saidOn}, istore.Sentence{Words: "The bridge was built by Acme.", Page: saidOn}
	when, no := istore.Sentence{Words: "It opens again on Monday.", Page: saidOn}, istore.Sentence{Words: "Acme runs it.", Page: saidOn}
	brief = of(testNow, istore.Story{ID: "m1", State: istore.StateBrief, Drafts: []istore.Draft{{Headline: "The bridge pays its users", Blurb: "All of them."}},
		Research: &istore.Research{Questions: []istore.Question{
			{ID: 1, Text: "Who paid the users back?", Own: true, State: istore.QuestionAnswered, Held: []istore.Sentence{built, paid}},
			{ID: 2, Text: "When does it open again?", Own: true, State: istore.QuestionAnswered, Held: []istore.Sentence{when, no}},
		}}})
	at := func(id int) string { return istore.AskedOf("m1", id) }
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
	d, err := s.Memory(istore.ChoiceAnswers)
	if err != nil || len(d.Cards) != 2 || d.Pressed[istore.ChoiceAnswers] != 1 {
		t.Errorf("the deck is %+v, %v, want the other sentence and the other question", d, err)
	}
}
