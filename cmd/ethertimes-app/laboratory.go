package main

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine"
	"ethertimes/engine/trace"
	"ethertimes/internal/lab"
	"ethertimes/internal/memory"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
)

// Laboratory is the page of the same name: the tests of this build, what came
// of each, and the run going. The page is in the app only while a build has
// tests, see internal/lab.
type Laboratory struct {
	Tests    []LabTest `json:"tests"`
	Running  bool      `json:"running"`
	Stopping bool      `json:"stopping"`
	// Waiting is a run whose next case waits behind research.
	Waiting bool `json:"waiting"`
	// Done of Total cases are tried, and Seconds is about how long the rest
	// takes, or a new run once the last one ended.
	Done    int `json:"done"`
	Total   int `json:"total"`
	Seconds int `json:"seconds"`
	// Ended is when the last run ended, null before it did.
	Ended *time.Time `json:"ended"`
	// Error is why the last run did not go on.
	Error string `json:"error"`
}

// LabTest is a test, how many cases it has and what came of those tried.
type LabTest struct {
	lab.Test
	Cases int           `json:"cases"`
	Came  []lab.Outcome `json:"came"`
}

func (l Laboratory) running() bool { return l.Running }

func (l Laboratory) stopping() Laboratory {
	l.Stopping = true
	return l
}

// filled is l with its tests a list, also before the last run was read, see
// atStart, since the window reads how many there are.
func (l Laboratory) filled() Laboratory {
	if l.Tests == nil {
		l.Tests = []LabTest{}
	}
	return l
}

// laboratory runs the tests, one run at a time, beside everything else and
// behind research, see lab.Lab.Turn.
type laboratory struct {
	runner[Laboratory]
	tests []lab.Test
	// make is the Lab of a run, or why there can be none yet.
	make func() (*lab.Lab, error)
	// kept is the last run, under mu.
	kept lab.Kept
}

// view is what the page shows of kept, with the rest of st as it is.
func (l *laboratory) view(st Laboratory, kept lab.Kept) Laboratory {
	st.Tests, st.Done, st.Total, st.Seconds, st.Ended = []LabTest{}, 0, 0, 0, nil
	all := 0
	for _, t := range l.tests {
		came := append([]lab.Outcome{}, kept.Came[t.Key]...)
		st.Tests = append(st.Tests, LabTest{Test: t, Cases: len(t.Cases), Came: came})
		st.Total += len(t.Cases)
		st.Done += len(came)
		st.Seconds += (len(t.Cases) - len(came)) * t.Seconds
		all += len(t.Cases) * t.Seconds
	}
	if !kept.Ended.IsZero() {
		st.Ended = &kept.Ended
	}
	// With every case tried, the next press runs them all anew.
	if st.Seconds == 0 && !st.Running {
		st.Seconds = all
	}
	return st
}

// atStart shows the last run as the app starts, and starts nothing.
func (l *laboratory) atStart(kept lab.Kept) {
	l.mu.Lock()
	l.kept = kept
	l.state = l.view(Laboratory{}, kept)
	l.mu.Unlock()
}

// start runs the tests, or goes on with a run that was stopped, unless one
// goes.
func (l *laboratory) start() Laboratory {
	l.mu.Lock()
	if l.state.Running || len(l.tests) == 0 || l.make == nil {
		st := l.state
		l.mu.Unlock()
		return st
	}
	on, err := l.make()
	if err != nil {
		l.state.Error = err.Error()
		st := l.state
		l.unlockTell()
		return st
	}
	from := l.kept.Next(l.tests)
	return l.launch(l.view(Laboratory{Running: true}, from), func(ctx context.Context, cancel context.CancelFunc) {
		l.run(ctx, cancel, on, from)
	})
}

// run is one run, behind a recover.
func (l *laboratory) run(ctx context.Context, cancel context.CancelFunc, on *lab.Lab, from lab.Kept) {
	defer l.runs.Done()
	ctx, timing := startTimed(ctx, jobLaboratory, true, trace.Int("left", from.Left(l.tests)))
	why := ""
	defer func() {
		if v := recover(); v != nil {
			theLog.line(zerolog.ErrorLevel, "laboratory").Str("stack", string(debug.Stack())).Msgf("the tests stopped unexpectedly: %v", v)
			why = fmt.Sprintf("The tests stopped unexpectedly: %v", v)
		}
		timing.End(failedWith(why))
		cancel()
		l.mu.Lock()
		l.state = l.view(Laboratory{Error: why}, l.kept)
		l.cancel = nil
		l.unlockTell()
	}()
	if on.Close != nil {
		defer on.Close()
	}
	turn := on.Turn
	on.Turn = func(ctx context.Context) (func(), error) {
		l.waits(true)
		defer l.waits(false)
		return turn(ctx)
	}
	theLog.line(zerolog.InfoLevel, "laboratory").Int("left", from.Left(l.tests)).Msg("the tests start")
	err := on.Run(engine.Behind(ctx), l.tests, from, func(k lab.Kept) {
		l.mu.Lock()
		l.kept = k
		l.state = l.view(l.state, k)
		l.unlockTell()
	})
	if err != nil && ctx.Err() == nil {
		theLog.line(zerolog.ErrorLevel, "laboratory").Err(err).Msg("the tests failed")
		why = "The tests failed. " + err.Error()
	}
	theLog.line(zerolog.InfoLevel, "laboratory").Bool("stopped", ctx.Err() != nil).Msg("the tests ended")
}

func (l *laboratory) waits(on bool) {
	l.mu.Lock()
	l.state.Waiting = on
	l.unlockTell()
}

// newLab is the app's own parts for a run, its models.
func (s *EtherTimes) newLab() (*lab.Lab, error) {
	e := s.editor()
	if e.Model == nil {
		return nil, errors.New("The tests need the language model, which Settings fetches.") //nolint:staticcheck // shown as it is.
	}
	embed, stop := e.Asking()
	return &lab.Lab{
		Store: s.store.data, Build: runningVersion(), Model: e.Model,
		Embed: embed, Close: stop, Drafts: s.draftedBothWays,
		Turn: func(ctx context.Context) (func(), error) {
			return s.researchTurn.takeBehind(ctx, func(int) {})
		},
	}, nil
}

// draftedBothWays writes the drafts of the story of c from the research its brief has and
// from one made anew, on a copy of the app's data, see istore.Store.Beside. The research is
// the very one a press of Research starts, but for the search of the web, which costs.
func (s *EtherTimes) draftedBothWays(ctx context.Context, c lab.Case) (lab.Pair, error) {
	var p lab.Pair
	id := c.Story
	data, err := s.store.data.Beside(s.store.data.Home(c.Brief, id))
	if err != nil {
		return p, err
	}
	brief := data.Home(c.Brief, id)
	on := &EtherTimes{
		store:    &store{dir: s.store.dir, files: s.store.files, data: data, keys: s.store.keys, machine: s.store.machine, standIns: s.store.standIns},
		review:   &review.Review{Store: data, OnX: s.xOn},
		kinds:    s.kinds,
		pages:    s.pages,
		askModel: s.askModel, embed: s.embed, holdEmbed: s.holdEmbed, marks: s.marks,
	}
	on.index.Client = s.index.Client
	on.researchTurn.room = on.modelSlots
	on.memory = &memory.Memory{Store: data}
	on.review.Said = on.graded
	// drafts takes those the story has now, and leaves it with none.
	drafts := func() (of []lab.Wording, err error) {
		err = data.UpdateBrief(brief, func(b *istore.Brief) error {
			for i := range b.Stories {
				if b.Stories[i].ID != id {
					continue
				}
				for _, at := range b.Stories[i].Shown() {
					d := b.Stories[i].Drafts[at]
					of = append(of, lab.Wording{Headline: d.Headline, Blurb: d.Blurb})
				}
				b.Stories[i].Drafts, b.Stories[i].Round, b.Stories[i].Picked = nil, 0, 0
			}
			return nil
		})
		return of, err
	}
	if _, err := drafts(); err != nil {
		return p, err
	}
	e := on.editor()
	on.before(ctx, brief, id, e)
	if _, _, _, err := e.Redraft(ctx, brief, id, ""); err != nil {
		return p, fmt.Errorf("the drafts from the research there was: %w", err)
	}
	if p.Had, err = drafts(); err != nil {
		return p, err
	}
	// The new research starts with nothing the one before found for this story, in any
	// brief, or it would answer from memory what the other had to look for.
	if err := forgetResearch(data, id); err != nil {
		return p, err
	}
	if _, err := on.research(ctx, brief, id, e, workAs{research: true, trial: true}); err != nil {
		return p, fmt.Errorf("the new research: %w", err)
	}
	story, _, err := on.storyOf(brief, id)
	if err != nil {
		return p, err
	}
	if found := story.Found(); found != nil {
		p.Pages = len(found.Trail)
	}
	if p.New, err = drafts(); err == nil && len(p.New) == 0 {
		p.Without = "The new research found nothing to write from"
	}
	theLog.line(zerolog.InfoLevel, "laboratory").Err(err).Str("story", id).Int("drafts_before", len(p.Had)).Int("drafts_new", len(p.New)).Int("pages", p.Pages).Msg("the drafts of a story were written both ways, on a copy")
	return p, err
}

// forgetResearch takes what research found and read for the story id out of every brief of
// data.
func forgetResearch(data *istore.Store, id string) error {
	ids, err := data.Briefs()
	if err != nil {
		return err
	}
	for _, brief := range ids {
		b, err := data.Brief(brief)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(b.Stories, func(s istore.Story) bool { return s.ID == id }) {
			continue
		}
		if err := data.UpdateBrief(brief, func(b *istore.Brief) error {
			for i := range b.Stories {
				if b.Stories[i].ID == id {
					b.Stories[i].Research = nil
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return data.DropPages(id)
}

// Laboratory says which tests this build has, what came of them and whether
// they run.
func (s *EtherTimes) Laboratory() Laboratory { return s.laboratory.now().filled() }

// StartLaboratory runs the tests, or goes on with a run that was stopped.
func (s *EtherTimes) StartLaboratory() Laboratory { return s.laboratory.start().filled() }

// StopLaboratory stops the run going. What came of the cases tried is kept.
func (s *EtherTimes) StopLaboratory() Laboratory { return s.laboratory.stop().filled() }
