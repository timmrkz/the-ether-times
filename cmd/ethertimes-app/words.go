package main

import (
	"context"
	"runtime/debug"
	"sync"

	"github.com/rs/zerolog"

	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// wordChecks are the checks of the user's own wording against the
// sources of its story, see stories.Editor.CheckWords: one at a time for
// each story, by its ID, and none twice of the same words.
type wordChecks struct {
	mu sync.Mutex
	// now ends the check that runs, and last is what each story's check
	// was last begun for, both by the story.
	now  map[string]context.CancelFunc
	last map[string]checkedWords
}

// checkedWords is what a check of the user's wording reads of them.
type checkedWords struct {
	words istore.Words
	note  string
}

// begin gives the context a check of words runs in, and the func that
// says how it ended, or false when words were checked last already. The
// check before it of the same story, of words that are gone, ends.
func (c *wordChecks) begin(story string, words checkedWords) (context.Context, func(done bool), bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if last, ok := c.last[story]; ok && last == words {
		return nil, nil, false
	}
	if c.now == nil {
		c.now, c.last = map[string]context.CancelFunc{}, map[string]checkedWords{}
	}
	if end := c.now[story]; end != nil {
		end()
	}
	ctx, end := context.WithCancel(context.Background())
	c.now[story], c.last[story] = end, words
	return ctx, func(done bool) {
		c.mu.Lock()
		defer c.mu.Unlock()
		// One begun since has its own say.
		if ctx.Err() == nil {
			delete(c.now, story)
			if !done {
				delete(c.last, story)
			}
		}
		end()
	}, true
}

// checkWords checks the user's wording of the story id of brief against
// its sources in the background, once they left the field or a polish of
// it landed, as they asked on 23 December 2026, and tells the window the
// marks. Nothing waits on it and nothing says it runs: a sentence turns
// red or it does not. Research's asks wait while it runs, as they do for
// Write, since the user looks at the words it reads. A check that did
// not answer is made again the next time the field is left.
func (s *EtherTimes) checkWords(brief, id string) {
	b, err := s.store.data.Brief(s.store.data.Home(brief, id))
	if err != nil {
		return
	}
	var words checkedWords
	for _, st := range b.Stories {
		if st.ID == id && st.Mine && st.HandEdit != nil {
			words = checkedWords{istore.Words{Headline: st.HandEdit.Headline, Blurb: st.HandEdit.Blurb}, st.Note}
		}
	}
	if words.words == (istore.Words{}) {
		return
	}
	ctx, ended, ok := s.wordChecks.begin(id, words)
	if !ok {
		return
	}
	s.background(func() {
		done := false
		defer func() {
			if v := recover(); v != nil {
				theLog.line(zerolog.ErrorLevel, "today").Str("stack", string(debug.Stack())).Msgf("the check of the user's words stopped unexpectedly: %v", v)
			}
			ended(done)
		}()
		if s.holdBehind != nil {
			defer s.holdBehind()()
		}
		took, err := s.editor().CheckWords(ctx, brief, id)
		if ctx.Err() != nil {
			// The words changed again, and a check of them runs.
			return
		}
		if err != nil {
			theLog.line(zerolog.WarnLevel, "today").Str("story", id).Err(err).Msg("the user's words were not checked")
			return
		}
		if took.FactChecks == 0 {
			// All of them are the model's, or there is no model.
			return
		}
		done = took.FactCheckFails == 0
		theLog.line(zerolog.InfoLevel, "today").Str("story", id).EmbedObject(factCheckOf(took)).Msg("the user's words were checked")
		if done {
			s.storiesChanged()
		}
	})
}

// factCheckOf is how the fact checks of a run went, for its line of the
// log.
type factCheckOf stories.Result

func (r factCheckOf) MarshalZerologObject(e *zerolog.Event) {
	e.Int("fact_checks", r.FactChecks).Int("fact_check_fails", r.FactCheckFails).Int64("fact_check_ms", r.FactCheckMS).
		Int("sentences", r.Sentences).Int("unbacked", r.Unbacked).Int("differs", r.Differs)
}
