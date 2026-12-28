package main

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"

	"github.com/rs/zerolog"

	"ethertimes/internal/memory"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Memory is what the app learned of how its stories belong together, as the
// Laboratory shows it, and whether it reads the briefs now, see
// internal/memory.
type Memory struct {
	memory.Picture
	Running bool `json:"running"`
	// Error is why the briefs could not be read last.
	Error string `json:"error"`
}

func (m Memory) running() bool { return m.Running }

func (m Memory) stopping() Memory { return m }

// remembering reads the briefs as its page is opened, one reading at a time.
// It asks the embedding model alone, and only for stories it does not know yet.
type remembering struct {
	runner[Memory]
	memory *memory.Memory
	// embedder gives the points of texts, or why there are none yet.
	embedder func() (stories.Embed, error)
	// closed says the app is on its way out, so nothing starts. Under mu.
	closed bool
	// points are those of the stories read so far.
	points stories.Memo
}

// read is st with the memory as it stands.
func (r *remembering) read(st Memory) Memory {
	if r.memory == nil {
		return st
	}
	p, err := r.memory.Shows()
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "memory").Err(err).Msg("the memory could not be read")
		st.Error = err.Error()
	}
	st.Picture = p
	return st
}

// refresh tells the window the memory as it stands.
func (r *remembering) refresh() Memory {
	r.mu.Lock()
	r.state = r.read(r.state)
	st := r.state
	r.unlockTell()
	return st
}

// open reads the briefs told since the last time, unless a reading goes.
func (r *remembering) open() Memory {
	r.mu.Lock()
	if r.state.Running || r.closed || r.embedder == nil {
		st := r.state
		r.mu.Unlock()
		return st
	}
	embed, err := r.embedder()
	if err != nil {
		r.state = r.read(Memory{Error: err.Error()})
		st := r.state
		r.unlockTell()
		return st
	}
	return r.launch(r.read(Memory{Running: true}), func(ctx context.Context, cancel context.CancelFunc) { r.run(ctx, cancel, embed) })
}

// close ends the reading going on the way out.
func (r *remembering) close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.stop()
}

// run is one reading, behind a recover.
func (r *remembering) run(ctx context.Context, cancel context.CancelFunc, embed stories.Embed) {
	defer r.runs.Done()
	ctx, timing := startTimed(ctx, "memory", true)
	why := ""
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "memory").Str("stack", string(debug.Stack())).Msgf("the memory stopped unexpectedly: %v", v)
			why = fmt.Sprintf("It stopped unexpectedly: %v", v)
		}
		timing.End(failedWith(why))
		cancel()
		r.mu.Lock()
		r.cancel = nil
		r.state = r.read(Memory{Error: why})
		p := r.state.Picture
		r.unlockTell()
		theLog.line(zerolog.InfoLevel, "memory").Int("lines", p.Lines).Int("stories", p.Stories).Int("own_links", p.Own).Int("your_links", p.Yours).
			Int("said", p.Score.Said).Int("differ", p.Score.Differ).Int("won", p.Score.Won).Msg("the memory read the briefs")
	}()
	if err := r.memory.Place(ctx, embed); err != nil && ctx.Err() == nil {
		theLog.line(zerolog.ErrorLevel, "memory").Err(err).Msg("the memory could not read the briefs")
		why = err.Error()
	}
}

// memoryEmbedder is the app's embedding model for the memory, let go after
// every ask.
func (s *EtherTimes) memoryEmbedder() (stories.Embed, error) {
	e := s.editor()
	if embed, _ := e.Asking(); embed == nil {
		return nil, errors.New("It needs the embedding model, which Settings fetches.") //nolint:staticcheck // shown as it is.
	}
	return s.remembering.points.Embed(func(ctx context.Context, texts []string) ([][]float32, error) {
		embed, stop := e.Asking()
		defer stop()
		return embed(ctx, texts)
	}, e.Embedder), nil
}

// Memory is what the app learned so far. Reading it starts nothing.
func (s *EtherTimes) Memory() Memory { return s.remembering.refresh() }

// OpenMemory has the app read the briefs told since, as the page is opened.
func (s *EtherTimes) OpenMemory() Memory { return s.remembering.open() }

// AnswerMemory keeps what the user says of the two stories key names, 0 for
// nothing any more. It shows on Today too where it says the same there, see
// review.Judge.
func (s *EtherTimes) AnswerMemory(key string, said int) (Memory, error) {
	if err := s.remembering.memory.Say(key, said, func(c memory.Case) error {
		is := map[int]istore.Said{memory.Yes: istore.SaidOne, memory.No: istore.SaidApart}[said]
		return s.review.Judge(c.Later.Brief, c.Later.Story, c.Earlier.Brief, c.Earlier.Story, is)
	}); err != nil {
		return Memory{}, err
	}
	s.storiesChanged()
	return s.remembering.refresh(), nil
}
