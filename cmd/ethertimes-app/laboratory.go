package main

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/engine"
	"ethertimes/engine/trace"
	"ethertimes/internal/discover"
	"ethertimes/internal/lab"
	"ethertimes/internal/memory"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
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
		for i := range came {
			// The page is not to say which drafts are the new ones, and no page shows any.
			came[i].Sides = nil
		}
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
	if blocks := s.lookAtSetup().blocks(); len(blocks) > 0 {
		return nil, errors.New("Set this up in Settings first: " + strings.Join(blocks, ", ") + ".") //nolint:staticcheck // shown as it is.
	}
	e := s.editor()
	if e.Model == nil {
		return nil, errors.New("The tests need the language model, which Settings fetches.") //nolint:staticcheck // shown as it is.
	}
	if e.HoldReader == nil || e.Embed == nil && e.Hold == nil {
		return nil, errors.New("The tests need the reading model and the embedding model, which Settings fetches.") //nolint:staticcheck // shown as it is.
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

// placing is the finder of a copy: it knows the page that would know, a dashboard's or a
// maker's own, and searches the web for nothing, which costs.
type placing struct{ *discover.Finder }

func (placing) Seek(context.Context, stories.Model, discover.Seeking) (discover.Sought, error) {
	return discover.Sought{}, nil
}

// beside is the app on a copy of its data as it stood in brief, see istore.Store.Beside:
// the same models and the same reader of pages, with nobody it tells and nothing it pays.
func (s *EtherTimes) beside(brief string) (*EtherTimes, error) {
	data, err := s.store.data.Beside(brief)
	if err != nil {
		return nil, err
	}
	on := &EtherTimes{
		store:    &store{dir: s.store.dir, files: s.store.files, data: data, keys: s.store.keys, machine: s.store.machine, standIns: s.store.standIns},
		kinds:    s.kinds,
		pages:    s.pages,
		askModel: s.askModel, embed: s.embed, holdEmbed: s.holdEmbed, marks: s.marks,
		memory: &memory.Memory{Store: data},
	}
	if f, ok := s.seeker.(*discover.Finder); ok {
		on.seeker = placing{&discover.Finder{Store: data, Kinds: s.kinds, Client: f.Client}}
	}
	on.review = &review.Review{Store: data, OnX: s.xOn, Said: on.graded}
	on.index.Client = s.index.Client
	on.researchTurn.room = on.modelSlots
	// The copy starts no research by itself: every story of it counts as asked for, as
	// after a restart, see researchAtStart. A story stands without drafts there between
	// the two ways, and was researched a second time beside the test.
	t, err := on.review.Today(brief)
	if err != nil {
		return nil, err
	}
	on.arrived(t)
	for _, row := range t.InBrief {
		on.researchAsked.first(t.Brief + "/" + row.ID)
	}
	return on, nil
}

// draftedBothWays writes the drafts of the story of c from the research its brief has and
// from one made anew, on a copy of the app. The research is the very one a press of
// Research starts, but for the search of the web. A new side with no drafts says why in
// Without, and the old one is kept all the same.
func (s *EtherTimes) draftedBothWays(ctx context.Context, c lab.Case) (lab.Pair, error) {
	var p lab.Pair
	id := c.Story
	on, err := s.beside(s.store.data.Home(c.Brief, id))
	if err != nil {
		return p, err
	}
	data := on.store.data
	brief := data.Home(c.Brief, id)
	e := on.editor()
	model, asks := e.Model, askedFor{of: stories.DraftsAsk}
	e.Model = func(ctx context.Context, a stories.Ask) (string, error) {
		asks.heard(a)
		return model(ctx, a)
	}
	// side takes the drafts the story has now, and leaves it with none, nor with words of
	// the user's own, which Write would be shown and which came of the drafts before.
	side := func() (of lab.Side, err error) {
		of.Asks = asks.taken()
		err = data.UpdateBrief(brief, func(b *istore.Brief) error {
			for i := range b.Stories {
				st := &b.Stories[i]
				if st.ID != id {
					continue
				}
				for _, at := range st.Shown() {
					of.Drafts = append(of.Drafts, lab.Wording{Headline: st.Drafts[at].Headline, Blurb: st.Drafts[at].Blurb})
				}
				st.Drafts, st.Round, st.Picked = nil, 0, 0
				st.HandEdit, st.EditOf, st.Edits, st.Mine = nil, nil, nil, false
			}
			return nil
		})
		return of, err
	}
	if _, err := side(); err != nil {
		return p, err
	}
	story, _, err := on.storyOf(brief, id)
	if err != nil {
		return p, err
	}
	p.NoteSince = story.Found() != nil && story.Found().Note != stories.NoteKey(story.Note) && strings.TrimSpace(story.Note) != ""
	on.before(ctx, brief, id, e)
	if _, _, _, err := e.Redraft(ctx, brief, id, ""); err != nil {
		return p, fmt.Errorf("the drafts from the research there was: %w", err)
	}
	if p.Had, err = side(); err != nil {
		return p, err
	}
	// The new research starts with nothing the one before found for this story, in any
	// brief, or it would answer from memory what the other had to look for.
	if err := forgetResearch(data, id); err != nil {
		return p, err
	}
	_, failed := on.research(ctx, brief, id, e, workAs{research: true, trial: true})
	if ctx.Err() != nil {
		return p, ctx.Err()
	}
	if story, _, err = on.storyOf(brief, id); err != nil {
		return p, err
	}
	if found := story.Found(); found != nil {
		p.Pages = len(found.Trail)
		if p.Pages > 0 && !found.TookIn() {
			return p, errors.New("the new research read its pages the way there was, so there is nothing to compare")
		}
	}
	if p.New, err = side(); err != nil {
		return p, err
	}
	if len(p.New.Drafts) == 0 {
		p.Without = "The new research found nothing to write from"
		if failed != nil {
			p.Without = "The new research gave no drafts. " + failed.Error()
		}
	}
	theLog.line(zerolog.InfoLevel, "laboratory").Err(failed).Str("story", id).Int("drafts_before", len(p.Had.Drafts)).Int("drafts_new", len(p.New.Drafts)).Int("pages", p.Pages).Bool("note_since", p.NoteSince).Msg("the drafts of a story were written both ways, on a copy")
	return p, nil
}

// askedFor is what the language model was asked under the name of, from however many
// goroutines.
type askedFor struct {
	of  string
	mu  sync.Mutex
	all []string
}

func (f *askedFor) heard(a stories.Ask) {
	if a.Name != f.of {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.all = append(f.all, a.User)
}

// taken is what was asked since the last call.
func (f *askedFor) taken() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	all := f.all
	f.all = nil
	return all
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
