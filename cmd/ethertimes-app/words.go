package main

import (
	"context"
	"runtime/debug"
	"slices"
	"sync"

	"github.com/rs/zerolog"

	"ethertimes/engine/trace"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// wordChecks are the checks of the user's own wording against the
// sources of its story, see stories.Editor.Words: one at a time for each
// story, by its ID, and none twice of the same words and sources.
type wordChecks struct {
	mu sync.Mutex
	// now is the check that runs of each story, and found what each check
	// that answered found, by its key, so words that come back with Redo
	// get their marks back without another ask.
	now   map[string]wordCheck
	found map[string][]stories.Checked
}

// wordCheck is a check that runs: the key of what it reads and what ends
// it.
type wordCheck struct {
	key string
	end context.CancelFunc
}

// begin reads the check there is to make of the story now, with read, and
// gives the context it runs in, nil when none is to run: there is nothing
// to check, the same runs already, or it was made before, and then found
// is what it found. The check before it of the same story, of words that
// are gone, ends. It reads under the lock, so of two at once the later
// one has the words as they stand.
func (c *wordChecks) begin(story string, read func() (stories.WordsCheck, bool, error)) (ctx context.Context, w stories.WordsCheck, found []stories.Checked, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	w, ok, err := read()
	if err != nil {
		return nil, w, nil, err
	}
	runs, on := c.now[story]
	if on && ok && runs.key == w.Key {
		return nil, w, nil, nil
	}
	if on {
		runs.end()
		delete(c.now, story)
	}
	if !ok {
		return nil, w, nil, nil
	}
	if found, ok := c.found[w.Key]; ok {
		return nil, w, found, nil
	}
	if c.now == nil {
		c.now = map[string]wordCheck{}
	}
	ctx, end := context.WithCancel(context.Background())
	c.now[story] = wordCheck{w.Key, end}
	return ctx, w, nil, nil
}

// ended says the check of story in ctx ended with what it found, nil when
// it did not answer: then it is made again the next time it is asked for.
func (c *wordChecks) ended(ctx context.Context, story, key string, found []stories.Checked) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil {
		// One begun since has its own say.
		return
	}
	c.now[story].end()
	delete(c.now, story)
	if found != nil {
		if c.found == nil {
			c.found = map[string][]stories.Checked{}
		}
		c.found[key] = found
	}
}

// checkWords checks the user's wording of the story id of brief against
// its sources in the background, as they asked on 23 December 2026, and
// tells the window the marks: once they left the field of the words or of
// the note, a polish landed, research ended, or Undo or Redo changed the
// words. Nothing waits on it, and the ring of Today in the sidebar says it
// runs, see working.go. Research's asks wait while it runs, as they do for
// Write, since the user looks at the words it reads.
func (s *EtherTimes) checkWords(brief, id string) {
	b, err := s.store.data.Brief(s.store.data.Home(brief, id))
	if err != nil || !slices.ContainsFunc(b.Stories, func(st istore.Story) bool { return st.ID == id && st.HandEdit != nil }) {
		return
	}
	s.background(func() {
		defer func() {
			if v := recover(); v != nil {
				theLog.line(zerolog.ErrorLevel, "today").Str("stack", string(debug.Stack())).Msgf("the check of the user's words stopped unexpectedly: %v", v)
			}
		}()
		e := s.editor()
		ctx, w, found, err := s.wordChecks.begin(id, func() (stories.WordsCheck, bool, error) { return e.Words(brief, id) })
		if ctx != nil {
			defer func() { s.wordChecks.ended(ctx, id, w.Key, found) }()
			at, run := startTimed(ctx, jobWords, false, trace.Word("story", id))
			found, err = s.askWords(at, e, w, id)
			run.End(err)
			if ctx.Err() != nil {
				// The words changed again, and a check of them runs.
				return
			}
		}
		marked := false
		if err == nil && found != nil {
			marked, err = s.review.WordsChecked(brief, id, found)
		}
		if err != nil {
			theLog.line(zerolog.WarnLevel, "today").Str("story", id).Err(err).Msg("the user's words were not checked")
			return
		}
		if marked {
			s.storiesChanged()
		}
	})
}

// askWords asks the model the check w of the story id, and logs how it
// went.
func (s *EtherTimes) askWords(ctx context.Context, e *stories.Editor, w stories.WordsCheck, id string) ([]stories.Checked, error) {
	if s.holdBehind != nil {
		defer s.holdBehind()()
	}
	found, took, err := e.CheckWords(ctx, w)
	if err == nil {
		theLog.line(zerolog.InfoLevel, "today").Str("story", id).EmbedObject(factCheckOf(took)).Msg("the user's words were checked")
	}
	return found, err
}

// factCheckOf is how the fact checks of a run went, for its line of the
// log.
type factCheckOf stories.Result

func (r factCheckOf) MarshalZerologObject(e *zerolog.Event) {
	e.Int("fact_checks", r.FactChecks).Int("fact_check_fails", r.FactCheckFails).Int64("fact_check_ms", r.FactCheckMS).
		Int("sentences", r.Sentences).Int("doubted", r.Doubted).Int("mended", r.Mended).Int("differs", r.Differs).Int("undated", r.Undated).Int("lent", r.Lent).Int("unkept_pages", r.Unkept)
}
