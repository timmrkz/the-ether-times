package main

import (
	"context"
	"net/http"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/research"
	"ethertimes/internal/sources/data"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// toolbox is what research may look up for a question left open, with what the
// briefs before taught of which tool answers what. Where the names of the chains
// and the apps cannot be read it knows nobody to ask about, and research goes on
// without.
func (s *EtherTimes) toolbox(ctx context.Context, client *http.Client, embed stories.Embed) *research.Toolbox {
	names, err := s.index.Names(ctx)
	if err != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(err).Msg("the names of the chains and the apps could not be read")
	}
	learned, lost := research.AsksFrom(s.store.data)
	if lost != nil {
		theLog.line(zerolog.WarnLevel, "research").Err(lost).Msg("what was learned of the tools could not be read")
	}
	return &research.Toolbox{
		Tools: data.Tools(client, names, s.store.data.Now), Names: names, Embed: embed, Learned: learned,
		Told: func(tool string, gave data.Answer, took time.Duration) {
			theLog.line(zerolog.InfoLevel, "research").Str("tool", tool).Str("outcome", gave.Outcome).Str("why", gave.Why).Int("sentences", len(gave.Says)).Int64("ms", took.Milliseconds()).Msg("a tool was asked for a question left open")
		},
	}
}

// chose keeps which tools a run asked for each question, and whose sentence was
// the answer, for the runs after it to learn from.
func (s *EtherTimes) chose(brief string, chosen []istore.Choice) {
	if len(chosen) == 0 {
		return
	}
	answered := 0
	for _, c := range chosen {
		if c.Best > 0 {
			answered++
		}
	}
	line := theLog.line(zerolog.InfoLevel, "research")
	if err := s.store.data.AddChoices(brief, chosen); err != nil {
		line = theLog.line(zerolog.WarnLevel, "research").Err(err)
	}
	line.Int("questions", len(chosen)).Int("answered", answered).Msg("the questions the tools were asked for were kept")
}
