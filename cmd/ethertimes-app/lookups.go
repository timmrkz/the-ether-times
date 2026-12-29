package main

import (
	"context"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/memory"
	"ethertimes/internal/research"
	"ethertimes/internal/sources/data"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// toolbox is what research may look up for a question left open, with what the
// briefs before taught of which tool answers what. Where the names of the chains
// and the apps cannot be read it knows nobody to ask about, and research goes on
// without.
func (s *EtherTimes) toolbox(ctx context.Context, embed stories.Embed) *research.Toolbox {
	names, err := s.index.Names(ctx)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("the names of the chains and the apps could not be read")
	}
	var learned research.Asks
	chosen, lost := (&memory.Memory{Store: s.store.data}).Settled()
	if lost == nil {
		learned, lost = research.AsksFrom(chosen)
	}
	if lost != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(lost).Msg("what was learned of the tools could not be read")
	}
	if learned.Tried > 0 {
		theLog.line(zerolog.InfoLevel, "research").Int("answers", learned.Tried).Int("right", learned.Right).Int("by_nearness", learned.Near).Bool("used", learned.Learned).Msg("what was learned of the tools was tried on answers it had not seen")
	}
	return &research.Toolbox{
		Tools: s.lookups.Tools(names, s.store.data.Now), Names: names, Embed: embed, Learned: learned,
		Told: func(tool string, gave data.Answer, took time.Duration) {
			theLog.line(zerolog.InfoLevel, "research").Str("tool", tool).Str("outcome", gave.Outcome).Str("why", gave.Why).Int("sentences", len(gave.Says)).Int64("ms", took.Milliseconds()).Msg("a tool was asked for a question left open")
		},
	}
}

// chose keeps what was chosen while a story of brief was researched: which
// sentence was said to answer each question, which tools were asked, and whose
// sentence it was, for the runs after it to learn from and the user to guide.
// Research is as good without it, so what goes wrong is said in the log alone.
func (s *EtherTimes) chose(brief string, chosen []istore.Choice) {
	if len(chosen) == 0 {
		return
	}
	held, answered, asked, told := 0, 0, 0, 0
	for _, c := range chosen {
		switch {
		case c.Kind == istore.ChoiceAsks && c.Best > 0:
			told++
			fallthrough
		case c.Kind == istore.ChoiceAsks:
			asked++
		case c.Best > 0:
			answered++
			fallthrough
		default:
			held++
		}
	}
	line := theLog.line(zerolog.InfoLevel, "research")
	if err := s.store.data.AddChoices(brief, chosen); err != nil {
		line = theLog.line(zerolog.WarnLevel, "research").Err(err)
	}
	line.Int("held", held).Int("answered", answered).Int("asked_of_tools", asked).Int("told_by_tools", told).Msg("what was chosen for the story's questions is kept")
}
