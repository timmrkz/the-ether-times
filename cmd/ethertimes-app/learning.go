package main

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"

	"ethertimes/engine"
	"ethertimes/engine/tool"
	"ethertimes/engine/trace"
	"ethertimes/internal/learning"
	"ethertimes/internal/learning/training"
	istore "ethertimes/internal/store"
)

// quiet is how long nobody has to have asked the language model before a training
// takes its memory. The model takes 10 to 20 seconds to come back, so it is not
// taken from a user in the middle of the brief.
const quiet = 5 * time.Minute

// learner has the language model learn from the briefs that went out, see
// internal/learning. It is the last thing a Collect and a Publish start, works only
// while nobody needs the model and ends with the app, as the user chose on 29
// December 2026 over a training that goes on once they quit it.
type learner struct {
	mu sync.Mutex
	// going says it works, again that something came up since it began.
	going, again bool
	ctx          context.Context
	end          context.CancelFunc
	runs         sync.WaitGroup
	// trainer, quiet and room stand in for the real ones in a test.
	trainer trainer
	quiet   time.Duration
	room    int64
}

// trainer runs the programs that teach the model, see training.Trainer.
type trainer interface {
	Ready(ctx context.Context) error
	Do(ctx context.Context, program, model string, args ...string) ([]byte, error)
}

// begin runs work on a goroutine of its own, and once more after it for each call
// that came while it ran, however many.
func (l *learner) begin(work func(ctx context.Context)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ctx == nil {
		l.ctx, l.end = context.WithCancel(context.Background())
	}
	if l.ctx.Err() != nil {
		return
	}
	l.again = true
	if l.going {
		return
	}
	l.going = true
	l.runs.Add(1)
	// No recover: each piece of work is behind one.
	go func() {
		defer l.runs.Done()
		for l.next() {
			behind("learning", "learning from the briefs", func() { work(l.ctx) })
		}
	}()
}

// next says whether to work once more.
func (l *learner) next() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.going = l.again && l.ctx.Err() == nil
	l.again = false
	return l.going
}

// close ends the work for good and waits until it has ended, a moment, since what
// it runs is ended with it.
func (l *learner) close() {
	l.mu.Lock()
	if l.ctx == nil {
		l.ctx, l.end = context.WithCancel(context.Background())
	}
	l.end()
	l.mu.Unlock()
	l.runs.Wait()
}

// layers is where what the language model learned lies.
func (s *store) layers() learning.Folder {
	model := s.Settings().LLMModel
	if model == "" {
		model, _ = engine.DefaultLocalModel()
	}
	return learning.Folder{Store: s.data, Files: s.files, Dir: filepath.Join(s.dir, istore.LearnedDir), Model: model}
}

// options is what the settings ask of the engine, with what the language model
// learned, which only the drafts of a story are written with, see stories.Ask. All
// that load the model go through here, so it is loaded one way.
func (s *store) options() engine.Options {
	opts := s.Settings().options()
	opts.LLMLearned = s.layers().Layer()
	return opts
}

// learnSoon has the language model learn from the briefs that went out, once
// nobody needs it.
func (s *EtherTimes) learnSoon() {
	if s.askModel != nil || !s.hasModel(s.store.Settings().options()) {
		return
	}
	s.learner.begin(s.learn)
}

// errBusy is a training not begun, since something else works.
var errBusy = errors.New("the app is at work")

// learn makes the lessons of the last brief and trains on them, for as long as
// there is something to learn and the memory is free now and then.
func (s *EtherTimes) learn(ctx context.Context) {
	say := func(err error, msg string) {
		if ctx.Err() == nil {
			theLog.line(zerolog.WarnLevel, "learning").Err(err).Msg(msg)
		}
	}
	t := s.learner.trainer
	if t == nil {
		folder, err := trainingFolder()
		if err != nil {
			say(err, "there is no folder to learn in")
			return
		}
		t = training.Trainer{Fs: afero.NewOsFs(), Dir: folder, Run: tool.Runner{Group: true}.Run}
	}
	p := learning.Preparer{Folder: s.store.layers(), Editor: s.editor(), Turn: func(ctx context.Context) (func(), error) {
		return s.researchTurn.takeBehind(ctx, func(int) {})
	}}
	for {
		left, err := p.Left()
		if err != nil {
			say(err, "the briefs to learn from could not be read")
			return
		}
		if left {
			if err := s.prepare(ctx, t, p); err != nil {
				say(err, "the lessons could not be made")
				return
			}
		}
		if !p.Waits() {
			return
		}
		err = s.train(ctx, t, p)
		look, unsettled := p.Settle()
		if look != nil {
			said := theLog.line(zerolog.InfoLevel, "learning").Str("brief", look.Brief).Int("lessons", look.Lessons).Int("stories", look.Stories).
				Floats64("off", look.On).Str("uses", look.Uses).Bool("begins_anew", look.Again).Float64("lesson_seconds", look.Seconds).Float64("gb", look.GB)
			for which, off := range look.Off {
				said = said.Float64("off_"+which, off)
			}
			said.Msg("how close the language model comes to the last brief was measured")
		}
		switch {
		case ctx.Err() != nil:
			return
		case unsettled != nil:
			say(unsettled, "what the language model learned could not be taken in")
			return
		case errors.Is(err, engine.ErrGaveBack), errors.Is(err, errBusy):
			continue
		case err != nil:
			say(err, "the language model could not learn")
			return
		}
		// The training is through with what it was asked, or something is wrong
		// with it that trying again would not mend.
		s.keeping.ask()
		if p.Waits() {
			say(errors.New("the training ended before its end"), "the language model could not learn")
			return
		}
	}
}

// prepare makes the lessons, behind research, and has all the training needs, so
// nothing is fetched while it holds the memory.
func (s *EtherTimes) prepare(ctx context.Context, t trainer, p learning.Preparer) (err error) {
	at, run := startTimed(engine.Behind(ctx), "make the lessons", false)
	defer run.EndWith(&err)
	if err := t.Ready(ctx); err != nil {
		return err
	}
	n, err := p.Prepare(at)
	run.Know(trace.Int("lessons", n))
	return err
}

// train is one stretch of a training, from the end of a quiet to the next ask of a
// model.
func (s *EtherTimes) train(ctx context.Context, t trainer, p learning.Preparer) error {
	return s.store.machine.Borrow(ctx, cmp.Or(s.learner.room, learning.Room), cmp.Or(s.learner.quiet, quiet), func(ctx context.Context) (err error) {
		if s.working() || s.laboratory.now().Running {
			return errBusy
		}
		ctx, run := startTimed(ctx, "learn", false)
		defer run.EndWith(&err)
		_, err = t.Do(ctx, "evening.py", p.Model, p.Dir)
		return err
	})
}
