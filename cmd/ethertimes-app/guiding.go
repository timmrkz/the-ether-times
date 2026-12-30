package main

import (
	"context"
	"errors"
	"strings"

	"github.com/rs/zerolog"

	"ethertimes/engine"
	"ethertimes/engine/reader"
	"ethertimes/internal/memory"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
)

// Memory is the page of the same name, the next cards of kind, see
// memory.Deck.
func (s *EtherTimes) Memory() (memory.Deck, error) {
	if s.memory == nil {
		return memory.NoCards(), nil
	}
	return s.memory.Deck()
}

// MemoryLearnt is what became of the user's presses, by kind, for the
// tab Memory of Performance.
func (s *EtherTimes) MemoryLearnt() ([]memory.Learnt, error) {
	if s.memory == nil {
		return []memory.Learnt{}, nil
	}
	return s.memory.Learnt()
}

// PressMemory keeps what the user said on a card of Memory, in place of what they
// said of it before, see memory.Press, and has its story go by it, see
// review.Guided. A storyline goes by the act Connect or Take this story out is.
func (s *EtherTimes) PressMemory(brief string, press istore.Press) error {
	if s.memory == nil {
		return errNoMemory
	}
	if err := memory.Pressable(press); err != nil {
		return err
	}
	s.guiding.Lock()
	defer s.guiding.Unlock()
	if err := s.takeBackStoryline(brief, press); err != nil {
		return err
	}
	if says := press.Says(); press.Kind == istore.ChoiceGoesOn && says != istore.SaidNothing {
		in, err := s.memory.ToldIn(press.Of)
		if err != nil {
			return err
		}
		if press.Acted, err = s.review.SayGoesOn(brief, press.About, in, press.Of, says); err != nil {
			return err
		}
	}
	if err := s.memory.Press(press); err != nil {
		return err
	}
	return s.guided(brief, press)
}

// UnpressMemory takes it back.
func (s *EtherTimes) UnpressMemory(brief string, press istore.Press) error {
	if s.memory == nil {
		return errNoMemory
	}
	s.guiding.Lock()
	defer s.guiding.Unlock()
	was, err := s.memory.Standing(press)
	if err != nil || was.Seq == 0 {
		return err
	}
	if err := s.takeBackStoryline(brief, press); err != nil {
		return err
	}
	if err := s.memory.Unpress(was); err != nil {
		return err
	}
	return s.guided(brief, press)
}

var errNoMemory = errors.New("the app has no memory to guide")

// takeBackStoryline takes back the act the press before on the card of press was.
func (s *EtherTimes) takeBackStoryline(brief string, press istore.Press) error {
	was, err := s.memory.Standing(press)
	if err != nil || was.Acted == 0 {
		return err
	}
	return s.review.TakeBack(brief, was.Acted)
}

// guided has the story the card of press is of go by what the user said by now.
func (s *EtherTimes) guided(brief string, press istore.Press) error {
	story, _, _ := strings.Cut(press.About, "?")
	switch press.Kind {
	case istore.ChoiceAnswers, istore.ChoiceWorth:
		return s.review.Guided(brief, story)
	case istore.ChoiceKnown:
		known, err := s.memory.Needed(brief, story)
		if err != nil {
			return err
		}
		err = s.review.Knew(brief, story, known)
		if errors.Is(err, istore.ErrOut) || errors.Is(err, istore.ErrSending) || errors.Is(err, istore.ErrEarlier) {
			return nil // It stays as it was sent.
		}
		return err
	}
	return nil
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

// right is the sentences the user said are right for other stories than about names.
func (s *EtherTimes) right(about string) map[string]bool {
	if s.memory == nil {
		return nil
	}
	out, err := s.memory.Rights(about)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "memory").Err(err).Msg("the answers the user said are right could not be read")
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

// readerTaught is the last step of the reading model on, as the user's marks taught it, nil for
// the maker's.
func (s *EtherTimes) readerTaught(ctx context.Context, on *engine.Reading) *reader.Layer {
	if s.memory == nil {
		return nil
	}
	by, how, err := s.memory.Taught(ctx, on.Lessons)
	if err != nil && ctx.Err() == nil {
		theLog.line(zerolog.WarnLevel, "memory").Err(err).Msg("the answers the user marked could not be learned from")
	}
	sayTrust(how)
	return by
}

// MemoryMarks has the reading model mark the answers in the cards of Answers research
// marked none in, see memory.MarkCards. The page is there before it, and the marks come
// as they are ready.
func (s *EtherTimes) MemoryMarks() (marks []memory.CardMark, err error) {
	if s.memory == nil {
		return []memory.CardMark{}, nil
	}
	left, err := s.memory.Unmarked()
	read, done := s.editor().Reading()
	defer done()
	if err != nil || read == nil || len(left) == 0 {
		return []memory.CardMark{}, err
	}
	ctx, run := startTimed(context.Background(), jobAnswers, false)
	defer func() { run.End(err) }()
	return s.memory.MarkCards(ctx, read, left)
}

// sayTrust says in the log how what the user taught of a kind of pick did on briefs
// it had not seen, and nothing before they taught anything.
func sayTrust(t memory.Trust) {
	if t.Cases > 0 {
		theLog.line(zerolog.InfoLevel, "memory").Str("kind", t.Kind).Int("cases", t.Cases).Int("tried", t.Tried).Int("right", t.Right).Int("start", t.Start).Bool("used", t.Learned).Msg("what the user taught was tried on picks it had not seen")
	}
}
