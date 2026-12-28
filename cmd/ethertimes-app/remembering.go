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

// Memory is the Laboratory's memory of the stories told, as the page shows it,
// and the growth going, see internal/memory.
type Memory struct {
	memory.Picture
	// Begun says the user pressed for it once: from then on every story
	// researched is held against the earlier ones by itself, as the user asked
	// on 28 December 2026: "the mechanism includes all of the interactions that
	// are happening".
	Begun    bool `json:"begun"`
	Running  bool `json:"running"`
	Stopping bool `json:"stopping"`
	// Waiting is a growth whose next story waits behind research.
	Waiting bool `json:"waiting"`
	// Done of Total stories of the growth going are read, and Seconds is about
	// how long the rest takes.
	Done    int `json:"done"`
	Total   int `json:"total"`
	Seconds int `json:"seconds"`
	// Error is why the last growth ended early.
	Error string `json:"error"`
}

func (m Memory) running() bool { return m.Running }

func (m Memory) stopping() Memory {
	m.Stopping = true
	return m
}

// storySeconds is about how long a story takes on the user's Mac: a dozen short
// asks of the language model.
const storySeconds = 35

// remembering grows the memory, one growth at a time, beside everything else
// and behind research.
type remembering struct {
	runner[Memory]
	store *istore.Store
	// make is the Grower of a growth and what ends it, or why there can be none
	// yet.
	make func() (*memory.Grower, func(), error)
}

// read is the memory as it stands with the rest of st as it is.
func (r *remembering) read(st Memory) Memory {
	if r.store == nil {
		return st
	}
	p, err := memory.Shows(r.store)
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "memory").Err(err).Msg("the memory could not be read")
		st.Error = err.Error()
	}
	st.Picture, st.Begun = p, st.Begun || p.Stories > 0
	if st.Running {
		st.Done = max(0, st.Total-p.Left)
	} else {
		st.Done, st.Total = 0, p.Left
	}
	st.Seconds = p.Left * storySeconds
	return st
}

// refresh tells the window the memory as it stands, once something the page
// shows changed.
func (r *remembering) refresh() Memory {
	r.mu.Lock()
	r.state = r.read(r.state)
	st := r.state
	r.unlockTell()
	return st
}

// grow holds the stories waiting against earlier ones, unless a growth goes,
// which finds a story that came meanwhile by itself.
func (r *remembering) grow() Memory {
	r.mu.Lock()
	if r.state.Running || r.make == nil {
		st := r.state
		r.mu.Unlock()
		return st
	}
	g, end, err := r.make()
	if err != nil {
		r.state = r.read(Memory{Error: err.Error()})
		st := r.state
		r.unlockTell()
		return st
	}
	st := r.read(Memory{})
	st.Begun, st.Running = true, true
	return r.launch(st, func(ctx context.Context, cancel context.CancelFunc) { r.run(ctx, cancel, g, end) })
}

// after grows it after a story was researched, once the user began it.
func (r *remembering) after() {
	r.mu.Lock()
	begun := r.state.Begun
	r.mu.Unlock()
	if begun {
		r.grow()
	}
}

// run is one growth, behind a recover.
func (r *remembering) run(ctx context.Context, cancel context.CancelFunc, g *memory.Grower, end func()) {
	defer r.runs.Done()
	ctx, timing := startTimed(ctx, "memory", true)
	why := ""
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "memory").Str("stack", string(debug.Stack())).Msgf("the memory stopped growing unexpectedly: %v", v)
			why = fmt.Sprintf("It stopped unexpectedly: %v", v)
		}
		timing.End(failedWith(why))
		cancel()
		r.mu.Lock()
		r.cancel = nil
		r.state = r.read(Memory{Begun: true, Error: why})
		p := r.state.Picture
		r.unlockTell()
		theLog.line(zerolog.InfoLevel, "memory").Int("stories", p.Stories).Int("left", p.Left).Int("links", len(p.Links)).Int("open", len(p.Open)).
			Int("said", p.Score.Said).Int("right", p.Score.Right).Int("differ", p.Score.Differ).Int("won", p.Score.Won).Bool("stopped", why == "" && p.Left > 0).Msg("the memory grew")
	}()
	defer end()
	turn := g.Turn
	g.Turn = func(ctx context.Context) (func(), error) {
		r.waits(true)
		defer r.waits(false)
		return turn(ctx)
	}
	err := g.Grow(engine.Behind(ctx), func() { r.refresh() })
	if err != nil && ctx.Err() == nil {
		theLog.line(zerolog.ErrorLevel, "memory").Err(err).Msg("the memory could not grow")
		why = "Not every story could be read. " + err.Error()
	}
}

func (r *remembering) waits(on bool) {
	r.mu.Lock()
	r.state.Waiting = on
	r.unlockTell()
}

// newGrower is the app's own parts for a growth, its models.
func (s *EtherTimes) newGrower() (*memory.Grower, func(), error) {
	e := s.editor()
	if e.Model == nil {
		return nil, nil, errors.New("The memory needs the language model, which Settings fetches.") //nolint:staticcheck // shown as it is.
	}
	embed, stop := e.Asking()
	if embed == nil {
		return nil, nil, errors.New("The memory needs the embedding model, which Settings fetches.") //nolint:staticcheck // shown as it is.
	}
	return &memory.Grower{
		Store: s.store.data, Model: e.Model, Embed: new(stories.Memo).Embed(embed, e.Embedder),
		Turn: func(ctx context.Context) (func(), error) {
			return s.researchTurn.takeBehind(ctx, func(int) {})
		},
	}, stop, nil
}

// filled is m with its lists lists, also before the memory was read.
func (m Memory) filled() Memory {
	if m.Ask == nil {
		m.Ask = []memory.Link{}
	}
	if m.Links == nil {
		m.Links = []memory.Link{}
	}
	if m.Open == nil {
		m.Open = []memory.Left{}
	}
	if m.Score.Found == nil {
		m.Score.Found = map[string]memory.Tally{}
	}
	return m
}

// Memory is what the Laboratory remembers of the stories told.
func (s *EtherTimes) Memory() Memory { return s.remembering.refresh().filled() }

// GrowMemory holds the stories not held yet against earlier ones.
func (s *EtherTimes) GrowMemory() Memory { return s.remembering.grow().filled() }

// StopMemory stops the growth going. What it read is kept.
func (s *EtherTimes) StopMemory() Memory { return s.remembering.stop().filled() }

// JudgeMemory says whether the story id of brief goes on from the story other of
// the brief in: one, apart, or nothing any more, see review.Judge. It is the
// same act as Connect on Today, so Today shows it too.
func (s *EtherTimes) JudgeMemory(brief, id, in, other, said string) (Memory, error) {
	if err := s.review.Judge(brief, id, in, other, istore.Said(said)); err != nil {
		return Memory{}, err
	}
	s.storiesChanged()
	return s.remembering.refresh().filled(), nil
}
