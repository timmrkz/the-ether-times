package main

import (
	"context"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine/trace"
	"ethertimes/internal/memory"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// pour brings every post and page the app keeps into the one memory of all stories, see
// memory.Information, as a step of the run that brought new ones, so it shows while it
// runs. The first of each start pours them all. A run is the same without it, so a failure is a
// line of the log, counts alone.
func (s *EtherTimes) pour(ctx context.Context) {
	behind("memory", "pouring the news into memory", func() {
		m := s.memory
		if m == nil {
			return
		}
		ctx, step := trace.Start(ctx, "pour the news into memory")
		began := time.Now()
		p, err := m.Information.Pour(ctx, s.store.data)
		step.Know(trace.Int("texts", p.In))
		step.End(err)
		level := zerolog.InfoLevel
		if err != nil && !stopped(ctx) {
			level = zerolog.WarnLevel
		}
		theLog.line(level, "memory").Err(err).Int("texts_in", p.In).Int("texts_out", p.Out).Int("texts", p.Texts).Int("tellings", p.Tellings).Int("words", p.Words).Int("places", p.Places).
			Int64("ms", time.Since(began).Milliseconds()).Msg("the news was poured into memory")
	})
}

// before has the memory link the story id of brief to what it goes on from and
// pick what of that its reader needs, for its drafts to say, see memory.Before.
// Without it the story is written all the same.
func (s *EtherTimes) before(ctx context.Context, brief, id string, e *stories.Editor) {
	m := s.memory
	if m == nil {
		return
	}
	ctx, step := trace.Start(ctx, "find what came before")
	began := time.Now()
	story, items, err := s.storyOf(brief, id)
	var found memory.Before
	if err == nil {
		embed, done := e.Asking()
		found, err = m.Before(ctx, s.earlierPoints.Embed(embed, e.Embedder), e.Model, toldAs(s.store.data.Home(brief, id), &story, items), s.store.data.Now)
		done()
	}
	step.End(err)
	if err == nil {
		err = s.review.Knew(brief, id, found.Known)
	}
	level := zerolog.InfoLevel
	if err != nil && !stopped(ctx) {
		level = zerolog.WarnLevel
	}
	line := theLog.line(level, "memory").Err(err).Str("story", id).Bool("asked", found.Asked).Int("from", len(found.From)).Int("line", len(found.Line)).Int("facts", found.Of).Int64("ms", time.Since(began).Milliseconds())
	if k := found.Known; k != nil {
		line = line.Str("known", k.ID())
	}
	line.Msg("what came before the story was looked for")
	for _, t := range found.Trusts {
		sayTrust(t)
	}
}

// stillKnown takes from the story id of brief what an earlier story lent it, see
// before, once the user took that one out of its storyline, so no draft of a later
// Write or Polish says it.
func (s *EtherTimes) stillKnown(brief, id string) error {
	if s.memory == nil {
		return nil
	}
	story, _, err := s.storyOf(brief, id)
	if err != nil {
		return err
	}
	found := story.Found()
	if found == nil || found.Known == nil {
		return nil
	}
	apart, err := s.memory.Apart(id, found.Known.Story)
	if err != nil || !apart {
		return err
	}
	return s.review.Knew(brief, id, nil)
}

// toldAs is story as its brief would tell it, and one with no draft yet by what
// it starts from: its headline and what its first items say.
func toldAs(brief string, story *istore.Story, items []istore.Item) istore.Told {
	t := istore.ToldAs(brief, story)
	if t.Headline == "" {
		t.Headline, t.Blurb = story.Headline, stories.Begins(*story, items)
	}
	return t
}

// sameEvent has the memory settle the posts in doubt of e, see
// memory.SameEvent, and says in the log what became of them: counts and what the
// weights had learned by then, no word of a post. nil without a memory.
func (s *EtherTimes) sameEvent(e *stories.Editor) stories.Same {
	m := s.memory
	if m == nil {
		return nil
	}
	return func(ctx context.Context, brief string, pairs []stories.Pair) (map[[2]string]bool, error) {
		said, did, err := m.SameEvent(ctx, e.Model, s.modelSlots(), brief, pairs, time.Now)
		level := zerolog.InfoLevel
		if err != nil && ctx.Err() == nil {
			level = zerolog.WarnLevel
		}
		theLog.line(level, "memory").Str("brief", brief).Interface("pairs", did).Err(err).Msg("the posts in doubt are settled")
		return said, err
	}
}
