package store

import (
	"fmt"
	"testing"
)

// Picking or typing into one card never takes Tim's words off another,
// as he asked on 21 December 2026: Hand moves his wording of the card in
// hand to Edits and back, and loses none on the way.
func TestHandKeepsEveryCardsWords(t *testing.T) {
	t.Parallel()
	zero := 0
	s := Story{Drafts: make([]Draft, 3), HandEdit: &Draft{Headline: "A"}, EditOf: &zero}
	held := func() string {
		out := "none"
		if s.HandEdit != nil {
			out = fmt.Sprintf("%s@%d", s.HandEdit.Headline, *s.EditOf)
		}
		for _, e := range s.Edits {
			out += fmt.Sprintf(" %s@%d", e.Draft.Headline, e.Of)
		}
		return out
	}
	s.Hand(1)
	if got, want := held(), "none A@0"; got != want {
		t.Fatalf("a card never typed into in hand: %s, want %s", got, want)
	}
	s.HandEdit, s.EditOf = &Draft{Headline: "B"}, new(1)
	s.Hand(0)
	if got, want := held(), "A@0 B@1"; got != want {
		t.Errorf("the first card back in hand: %s, want %s", got, want)
	}
	s.Hand(0)
	if got, want := held(), "A@0 B@1"; got != want {
		t.Errorf("the card in hand taken again: %s, want %s", got, want)
	}
	if got := s.Edited(); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Errorf("edited %v, want [0 1]", got)
	}
	if got := s.Worded(); len(got) != 2 || got[0].Headline != "A" || got[1].Headline != "B" {
		t.Errorf("worded %v, want A then B", got)
	}
}
