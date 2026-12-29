package main

import (
	"errors"

	"github.com/rs/zerolog"

	"ethertimes/internal/memory"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
)

// Memory is the page of the same name, the next cards of kind, see
// memory.Deck.
func (s *EtherTimes) Memory(kind string) (memory.Deck, error) {
	if s.memory == nil {
		return memory.NoCards(kind), nil
	}
	return s.memory.Deck(kind)
}

// PressMemory keeps what the user said on a card of Memory, see memory.Press.
func (s *EtherTimes) PressMemory(brief string, press istore.Press) error {
	return s.pressing(func() error { return s.memory.Press(brief, press) })
}

// UnpressMemory takes it back.
func (s *EtherTimes) UnpressMemory(brief string, press istore.Press) error {
	return s.pressing(func() error { return s.memory.Unpress(brief, press) })
}

func (s *EtherTimes) pressing(press func() error) error {
	if s.memory == nil {
		return errors.New("the app has no memory to guide")
	}
	return press()
}

// OpenMemory opens the page the card of press shows a sentence or a post of, in
// the browser: one the app kept, never a link the window names.
func (s *EtherTimes) OpenMemory(brief string, press istore.Press) error {
	if s.memory == nil {
		return nil
	}
	link, err := s.memory.Page(brief, press)
	if err != nil || link == "" {
		return err
	}
	u, err := review.WebLink(link)
	if err != nil {
		return err
	}
	return s.openWeb(u)
}

// graded is how near the user said sentences come to a question, for research.
func (s *EtherTimes) graded(about string) map[string]int {
	if s.memory == nil {
		return nil
	}
	out, err := s.memory.Grades(about)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "memory").Err(err).Msg("what the user said of a question could not be read")
	}
	return out
}

// trusted is what the user taught of when to go by the model's picks of kind.
// Research is as good without it as with a memory nobody guided.
func (s *EtherTimes) trusted(kind string) memory.Trust {
	if s.memory == nil {
		return memory.Trust{}
	}
	t, err := s.memory.Trust(kind)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "memory").Err(err).Msg("what the user taught of the app's picks could not be read")
	}
	sayTrust(t)
	return t
}

// sayTrust says in the log how what the user taught of a kind of pick did on briefs
// it had not seen, and nothing before they taught anything.
func sayTrust(t memory.Trust) {
	if t.Cases > 0 {
		theLog.line(zerolog.InfoLevel, "memory").Str("kind", t.Kind).Int("cases", t.Cases).Int("tried", t.Tried).Int("right", t.Right).Int("start", t.Start).Bool("used", t.Learned).Msg("what the user taught was tried on picks it had not seen")
	}
}
