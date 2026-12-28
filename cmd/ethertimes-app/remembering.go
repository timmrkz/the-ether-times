package main

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"

	"github.com/rs/zerolog"

	"ethertimes/engine"
	"ethertimes/internal/memory"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Memory is what the app learns in the Laboratory, as the page shows it, and
// whether it answers the next ones now, see internal/memory.
type Memory struct {
	memory.Picture
	Running bool `json:"running"`
	// Waiting is a growth that waits behind research.
	Waiting bool `json:"waiting"`
	// Error is why the last growth ended early.
	Error string `json:"error"`
}

func (m Memory) running() bool { return m.Running }

func (m Memory) stopping() Memory { return m }

// remembering has the next cases answered, one growth at a time, and only
// while no research runs.
type remembering struct {
	runner[Memory]
	memory *memory.Memory
	// make is the Grower of a growth, or why there can be none yet.
	make func() (*memory.Grower, error)
	// line waits until no research runs, see turn.takeIdle, place hearing that
	// it does.
	line func(ctx context.Context, place func(int)) (func(), error)
	// closed says the app is on its way out, so an answer given now starts
	// nothing, and again that something was said during the growth going, which
	// is followed by another. Under mu.
	closed, again bool
	// points are those of the texts compared so far, so the whole history is
	// not embedded again after every answer.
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

// grow has the next cases answered, unless a growth goes, which another then
// follows.
func (r *remembering) grow() Memory {
	r.mu.Lock()
	if r.state.Running || r.closed || r.make == nil {
		r.again = r.state.Running
		r.state = r.read(r.state)
		st := r.state
		r.unlockTell()
		return st
	}
	g, err := r.make()
	if err != nil {
		r.state = r.read(Memory{Error: err.Error()})
		st := r.state
		r.unlockTell()
		return st
	}
	st := r.read(Memory{})
	st.Running, r.again = true, false
	return r.launch(st, func(ctx context.Context, cancel context.CancelFunc) { r.run(ctx, cancel, g) })
}

// close ends the growth going on the way out.
func (r *remembering) close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.stop()
}

// run is one growth, behind a recover.
func (r *remembering) run(ctx context.Context, cancel context.CancelFunc, g *memory.Grower) {
	defer r.runs.Done()
	ctx, timing := startTimed(ctx, "memory", true)
	why, made := "", 0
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
		s, again := r.state.Score, r.again && why == ""
		r.unlockTell()
		line := theLog.line(zerolog.InfoLevel, "memory").Int("made", made).Int("differ", s.Differ).Int("won", s.Won)
		for _, d := range s.Tasks {
			line = line.Int(string(d.Task), d.Said)
		}
		line.Msg("the memory answered the next ones")
		if again {
			r.grow()
		}
	}()
	g.Turn = func(ctx context.Context) (func(), error) {
		waited := false
		defer func() {
			if waited {
				r.waits(false)
			}
		}()
		// place is told under the line's lock, once at the start of the wait.
		return r.line(ctx, func(int) {
			if !waited {
				waited = true
				r.waits(true)
			}
		})
	}
	if err := g.Grow(engine.Behind(ctx), func() { made++; r.refresh() }); err != nil && ctx.Err() == nil {
		theLog.line(zerolog.ErrorLevel, "memory").Err(err).Msg("the memory could not answer the next ones")
		why = err.Error()
	}
}

func (r *remembering) waits(on bool) {
	r.mu.Lock()
	r.state.Waiting = on
	r.unlockTell()
}

// newGrower is the app's own parts for a growth, its models. The embedding
// model is let go after every ask, since a growth may wait for hours.
func (s *EtherTimes) newGrower() (*memory.Grower, error) {
	e := s.editor()
	if e.Model == nil {
		return nil, errors.New("It needs the language model, which Settings fetches.") //nolint:staticcheck // shown as it is.
	}
	if embed, _ := e.Asking(); embed == nil {
		return nil, errors.New("It needs the embedding model, which Settings fetches.") //nolint:staticcheck // shown as it is.
	}
	embed := s.remembering.points.Embed(func(ctx context.Context, texts []string) ([][]float32, error) {
		embed, stop := e.Asking()
		defer stop()
		return embed(ctx, texts)
	}, e.Embedder)
	return &memory.Grower{Memory: s.remembering.memory, Model: e.Model, Embed: embed}, nil
}

// filled is m with its lists lists, also before the memory was read.
func (m Memory) filled() Memory {
	if m.Ready == nil {
		m.Ready = map[memory.Task][]memory.Asked{}
	}
	if m.Last == nil {
		m.Last = map[memory.Task]*memory.Said{}
	}
	if m.Score.Tasks == nil {
		m.Score.Tasks = []memory.Doing{}
	}
	return m
}

// Memory is what the app learned so far. Reading it starts nothing.
func (s *EtherTimes) Memory() Memory { return s.remembering.refresh().filled() }

// GrowMemory has the app answer the next ones, as their page is opened.
func (s *EtherTimes) GrowMemory() Memory { return s.remembering.grow().filled() }

// AnswerMemory keeps what the user says of the case key, 0 for nothing any
// more, and has the app answer the next one knowing it. What they say of two
// stories shows on Today too where it says the same there, see review.Judge.
func (s *EtherTimes) AnswerMemory(key string, said int) (Memory, error) {
	if err := s.remembering.memory.Say(key, said, func(c memory.Case) error {
		if c.Task != memory.Storyline {
			return s.review.Teach(c.Stories[0].Brief, c.Stories[0].Story, c)
		}
		is := map[int]istore.Said{memory.Yes: istore.SaidOne, memory.No: istore.SaidApart}[said]
		return s.review.Judge(c.Stories[1].Brief, c.Stories[1].Story, c.Stories[0].Brief, c.Stories[0].Story, is)
	}); err != nil {
		return Memory{}, err
	}
	s.storiesChanged()
	return s.remembering.grow().filled(), nil
}
