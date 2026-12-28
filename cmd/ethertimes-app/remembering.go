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
	// Begun says the user pressed Grow and not Stop since, see
	// store.Data.Remembers: every story researched is then held against the
	// earlier ones by itself, as the user asked on 28 December 2026: "the
	// mechanism includes all of the interactions that are happening".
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

// storySeconds is about how long a story takes on the user's Mac, an estimate:
// up to 20 short asks of the language model, of about three seconds each.
const storySeconds = 55

// remembering grows the memory, one growth at a time, and only while no
// research runs.
type remembering struct {
	runner[Memory]
	store *istore.Store
	// make is the Grower of a growth, or why there can be none yet.
	make func() (*memory.Grower, error)
	// line waits until no research runs, see turn.takeIdle, place hearing that
	// it does.
	line func(ctx context.Context, place func(int)) (func(), error)
	// closed says the app is on its way out, so a research that ends now
	// starts nothing. Under mu.
	closed bool
	// points are those of the texts compared so far, so the whole history is
	// not embedded again after every research.
	points stories.Memo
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
	st.Picture, st.Begun = p, r.begun()
	if st.Running {
		st.Done = max(0, st.Total-p.Left)
	} else {
		st.Done, st.Total = 0, p.Left
	}
	st.Seconds = p.Left * storySeconds
	return st
}

func (r *remembering) begun() (on bool) {
	if r.store != nil {
		r.store.Read(func(d *istore.Data) { on = d.Remembers })
	}
	return on
}

// begin keeps whether it grows by itself from here on.
func (r *remembering) begin(on bool) {
	if r.store == nil || r.begun() == on {
		return
	}
	if err := r.store.Update(func(d *istore.Data) error { d.Remembers = on; return nil }); err != nil {
		theLog.line(zerolog.ErrorLevel, "memory").Err(err).Msg("whether the memory grows could not be kept")
	}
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

// atStart shows the memory as the app starts, and starts nothing.
func (r *remembering) atStart() {
	r.forget()
	r.refresh()
}

// forget takes the old words of other people out while no growth goes, which
// does it by itself.
func (r *remembering) forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.store == nil || r.state.Running {
		return
	}
	if err := memory.Forget(r.store); err != nil {
		theLog.line(zerolog.ErrorLevel, "memory").Err(err).Msg("the old words of the memory could not be taken out")
	}
}

// grow holds the stories waiting against earlier ones, unless a growth goes,
// which finds a story that came meanwhile by itself.
func (r *remembering) grow() Memory {
	r.mu.Lock()
	if r.state.Running || r.closed || r.make == nil {
		st := r.state
		r.mu.Unlock()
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
	st.Running = true
	return r.launch(st, func(ctx context.Context, cancel context.CancelFunc) { r.run(ctx, cancel, g) })
}

// pressed is Grow: from here on it grows by itself, until Stop.
func (r *remembering) pressed() Memory {
	r.begin(true)
	return r.grow()
}

// stopped is Stop: it ends the growth going, and no research starts another.
func (r *remembering) stopped() Memory {
	r.begin(false)
	r.stop()
	return r.refresh()
}

// close ends the growth going on the way out. The next start of the app does
// not begin it, and the next research does.
func (r *remembering) close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.stop()
}

// after grows it after a story was researched, once the user began it.
func (r *remembering) after() {
	if r.begun() {
		r.grow()
	} else {
		r.forget()
	}
}

// run is one growth, behind a recover.
func (r *remembering) run(ctx context.Context, cancel context.CancelFunc, g *memory.Grower) {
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
		r.state = r.read(Memory{Error: why})
		p := r.state.Picture
		r.unlockTell()
		theLog.line(zerolog.InfoLevel, "memory").Int("stories", p.Stories).Int("left", p.Left).Int("ask", len(p.Ask)).Int("links", len(p.Links)).Int("open", len(p.Open)).
			Int("said", p.Score.Said).Int("differ", p.Score.Differ).Int("won", p.Score.Won).Bool("stopped", why == "" && p.Left > 0).Msg("the memory grew")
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
	if err := g.Grow(engine.Behind(ctx), func() { r.refresh() }); err != nil && ctx.Err() == nil {
		theLog.line(zerolog.ErrorLevel, "memory").Err(err).Msg("the memory could not grow")
		why = "Not every story could be read. " + err.Error()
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
		return nil, errors.New("The memory needs the language model, which Settings fetches.") //nolint:staticcheck // shown as it is.
	}
	if embed, _ := e.Asking(); embed == nil {
		return nil, errors.New("The memory needs the embedding model, which Settings fetches.") //nolint:staticcheck // shown as it is.
	}
	embed := s.remembering.points.Embed(func(ctx context.Context, texts []string) ([][]float32, error) {
		embed, stop := e.Asking()
		defer stop()
		return embed(ctx, texts)
	}, e.Embedder)
	return &memory.Grower{Store: s.store.data, Model: e.Model, Embed: embed}, nil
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
func (s *EtherTimes) GrowMemory() Memory { return s.remembering.pressed().filled() }

// StopMemory stops the growth going. What it read is kept.
func (s *EtherTimes) StopMemory() Memory { return s.remembering.stopped().filled() }

// JudgeMemory says whether the story id of brief goes on from the story other of
// the brief in: one, apart, or nothing any more, see review.Judge, which says
// when Today shows it too.
func (s *EtherTimes) JudgeMemory(brief, id, in, other, said string) (Memory, error) {
	if err := s.review.Judge(brief, id, in, other, istore.Said(said)); err != nil {
		return Memory{}, err
	}
	s.storiesChanged()
	return s.remembering.refresh().filled(), nil
}
