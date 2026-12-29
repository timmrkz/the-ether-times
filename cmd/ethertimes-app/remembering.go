package main

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine"
	"ethertimes/internal/memory"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Memory is what the app learned of how its stories belong together, as the
// Laboratory shows it, whether it reads the briefs now, and whether it grows,
// see internal/memory.
type Memory struct {
	memory.Picture
	Running bool `json:"running"`
	// Growing is a run started with Grow, Stopping one asked to stop, and
	// Waiting one whose next story waits behind research. Seconds is about how
	// long the stories not read yet take.
	Growing  bool `json:"growing"`
	Stopping bool `json:"stopping"`
	Waiting  bool `json:"waiting"`
	Seconds  int  `json:"seconds"`
	// Error is why the briefs could not be read last, or why it stopped
	// growing.
	Error string `json:"error"`
}

func (m Memory) running() bool { return m.Running }

func (m Memory) stopping() Memory {
	m.Stopping = m.Growing
	return m
}

// growSeconds is about how long one story takes: 78 took 60 s on the user's Mac
// on 29 December 2026.
const growSeconds = 1

// remembering reads the briefs as its page is opened, which asks the embedding
// model alone, and only for stories it does not know yet. Grow then has the
// language model read them, behind research. One of the two goes at a time.
type remembering struct {
	runner[Memory]
	memory *memory.Memory
	// embedder gives the points of texts, or why there are none yet.
	embedder func() (stories.Embed, error)
	// model gives the language model, or why there is none yet, and turn the
	// turn of one ask behind research.
	model func() (stories.Model, error)
	turn  func(context.Context) (func(), error)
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
	st.Picture, st.Seconds = p, p.Left*growSeconds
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
	return r.launch(r.read(Memory{Running: true}), func(ctx context.Context, cancel context.CancelFunc) {
		r.run(ctx, cancel, func(ctx context.Context) error { return r.memory.Place(ctx, embed) })
	})
}

// grow has the language model read the stories it has not read yet, once the
// briefs were read, unless a run goes.
func (r *remembering) grow() Memory {
	r.mu.Lock()
	if r.state.Running || r.closed || r.model == nil || !r.state.Read {
		st := r.state
		r.mu.Unlock()
		return st
	}
	model, err := r.model()
	if err != nil {
		r.state = r.read(Memory{Error: err.Error()})
		st := r.state
		r.unlockTell()
		return st
	}
	return r.launch(r.read(Memory{Running: true, Growing: true}), func(ctx context.Context, cancel context.CancelFunc) {
		r.run(ctx, cancel, func(ctx context.Context) error {
			return r.memory.Grow(engine.Behind(ctx), model, r.waited, func() { r.refresh() })
		})
	})
}

// waited is turn, with Waiting said while it lasts.
func (r *remembering) waited(ctx context.Context) (func(), error) {
	waits := func(on bool) {
		r.mu.Lock()
		r.state.Waiting = on
		r.unlockTell()
	}
	waits(true)
	defer waits(false)
	return r.turn(ctx)
}

// close ends the reading going on the way out.
func (r *remembering) close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.stop()
}

// run is one run of work, behind a recover.
func (r *remembering) run(ctx context.Context, cancel context.CancelFunc, work func(context.Context) error) {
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
		theLog.line(zerolog.InfoLevel, "memory").Int("lines", p.Lines).Int("stories", p.Stories).Int("own_links", p.Own).Int("your_links", p.Yours).Int("left", p.Left).
			Int("said", p.Score.Said).Int("differ", p.Score.Differ).Int("won", p.Score.Won).Msg("the memory stands")
	}()
	if err := work(ctx); err != nil && ctx.Err() == nil {
		theLog.line(zerolog.ErrorLevel, "memory").Err(err).Msg("the memory could not go on")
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

// GrowMemory has the app link the stories it told by itself, or go on with that.
func (s *EtherTimes) GrowMemory() Memory { return s.remembering.grow() }

// StopMemory stops that. What was read is kept.
func (s *EtherTimes) StopMemory() Memory { return s.remembering.stop() }

// memoryModel is the app's language model for the memory.
func (s *EtherTimes) memoryModel() (stories.Model, error) {
	if m := s.editor().Model; m != nil {
		return m, nil
	}
	return nil, errors.New("It needs the language model, which Settings fetches.") //nolint:staticcheck // shown as it is.
}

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

// sameEvent has the memory settle the posts in doubt of e, see
// memory.SameEvent, and says in the log what became of them: counts and what the
// weights had learned by then, no word of a post. nil without a memory.
func (s *EtherTimes) sameEvent(e *stories.Editor) stories.Same {
	m := s.remembering.memory
	if m == nil {
		return nil
	}
	return func(ctx context.Context, brief string, pairs []stories.Pair) (map[[2]string]bool, error) {
		said, did, err := m.SameEvent(ctx, e.Model, brief, pairs, time.Now)
		level := zerolog.InfoLevel
		if err != nil && ctx.Err() == nil {
			level = zerolog.WarnLevel
		}
		theLog.line(level, "memory").Str("brief", brief).Interface("pairs", did).Err(err).Msg("the posts in doubt are settled")
		return said, err
	}
}
