package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/discover"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// findingWith is the app with f as its finder, and the states Find
// sources is told once a run is over.
func findingWith(t *testing.T, f interface {
	Find(context.Context, func(discover.Progress)) (discover.Result, error)
}) (*EtherTimes, chan SourceFinding) {
	t.Helper()
	s := &EtherTimes{store: memoryStore()}
	s.finding.finder = f
	idle := make(chan SourceFinding, 256)
	s.finding.told = func(st SourceFinding) {
		if !st.Running {
			sayTo(idle, st)
		}
	}
	return s, idle
}

// sayTo tells the test v without ever waiting on it: a channel that is
// full is one the test does not read. A finder that waited to say its
// 17th run began hung the tests that press Find sources from many
// goroutines, for good. The channel needs room, or what is said before the
// test reads is lost.
func sayTo[T any](to chan T, v T) {
	select {
	case to <- v:
	default:
	}
}

// over is the run heard ending.
func over(t *testing.T, s *EtherTimes, idle chan SourceFinding) SourceFinding {
	t.Helper()
	s.finding.runs.Wait()
	for {
		select {
		case st := <-idle:
			if st.Last != nil {
				return st
			}
		default:
			t.Fatal("the run ended without saying how")
			return SourceFinding{}
		}
	}
}

// waiting is a finder that tells a step, says it began, and finds two
// sources once let goes, or stops when its run is stopped, and says so.
// Any number of its runs may begin with nobody reading, see sayTo.
type waiting struct {
	began chan struct{}
	let   chan struct{}
	cut   chan error
}

func newWaiting() waiting {
	return waiting{began: make(chan struct{}, 16), let: make(chan struct{}), cut: make(chan error, 16)}
}

func (w waiting) Find(ctx context.Context, told func(discover.Progress)) (discover.Result, error) {
	// The step is told before the run says it began, so a test that hears
	// it begin reads the step: the other order raced, and failed on CI
	// on 13 December 2026 with the step not yet told.
	told(discover.Progress{Step: discover.StepSites, Done: 0, Total: 2})
	sayTo(w.began, struct{}{})
	select {
	case <-w.let:
		return discover.Result{Suggested: []istore.Source{{ID: 1}, {ID: 2}}, Asked: 2, Spent: 14_000}, nil
	case <-ctx.Done():
		sayTo(w.cut, ctx.Err())
		return discover.Result{Suggested: []istore.Source{{ID: 1}}, Asked: 1}, nil
	}
}

// Find sources shows at once that it runs, a second press while it runs
// starts nothing, and once it ends Suggested hears how many it found and
// what it spent.
func TestFindSourcesSaysAtOnceThatItRunsAndHowItEnded(t *testing.T) {
	w := newWaiting()
	s, idle := findingWith(t, w)
	if st := s.FindSources(); !st.Running || st.Stopping {
		t.Fatalf("pressed, Find sources says %+v, want running", st)
	}
	<-w.began
	if st := s.FindSources(); !st.Running || st.Step != discover.StepSites || st.Total != 2 {
		t.Errorf("pressed again, it says %+v, want the run going at its step", st)
	}
	close(w.let)
	end := over(t, s, idle)
	// What it spent is said as it ends, not only after a restart.
	if end.Last.Suggested != 2 || end.Last.Spent != 14_000 || end.Last.Stopped || end.Last.Error != "" {
		t.Errorf("it ended %+v, want two found for 1.4 cents", end.Last)
	}
	if len(w.began) != 0 {
		t.Error("the second press started a second run")
	}
}

// Pressed again while it runs, it says Stopping in that frame, and ends
// Stopped with what it found kept.
func TestStopFindingSaysStoppingAtOnce(t *testing.T) {
	w := newWaiting()
	s, idle := findingWith(t, w)
	s.FindSources()
	<-w.began
	if st := s.StopFinding(); !st.Running || !st.Stopping {
		t.Fatalf("stopped, it says %+v, want stopping", st)
	}
	end := over(t, s, idle)
	if !end.Last.Stopped || end.Last.Suggested != 1 {
		t.Errorf("it ended %+v, want stopped with the one it found", end.Last)
	}
}

// A draft asked for on Today while sources are found neither waits for
// the search nor stops it: the two runs are apart.
func TestDraftsAskedForWhileFindingNeitherWaitNorStopIt(t *testing.T) {
	w := newWaiting()
	s, idle := findingWith(t, w)
	s.collecting.editor = func() *stories.Editor { return &stories.Editor{Store: s.store.data} }
	s.FindSources()
	<-w.began
	s.collecting.redo()
	s.collecting.runs.Wait()
	if !s.SourceFinding().Running || len(w.cut) != 0 {
		t.Fatal("the drafts stopped the search for sources")
	}
	close(w.let)
	if end := over(t, s, idle); end.Last.Stopped {
		t.Errorf("it ended %+v, want done", end.Last)
	}
}

// panicking is a finder whose fault is a panic.
type panicking struct{}

func (panicking) Find(context.Context, func(discover.Progress)) (discover.Result, error) {
	panic("a site answered nonsense")
}

// A search that panics ends with its reason, and the app carries on.
func TestASearchThatPanicsEndsWithItsReason(t *testing.T) {
	s, idle := findingWith(t, panicking{})
	s.FindSources()
	end := over(t, s, idle)
	if end.Last.Error == "" {
		t.Errorf("it ended %+v, want its reason", end.Last)
	}
	if s.SourceFinding().Running {
		t.Error("it still says it runs")
	}
}

// Everything the window can do to Find sources, done at once from many
// goroutines while a search runs and reports: press, stop, ask.
func TestFindingFromSeveralAtOnce(t *testing.T) {
	w := newWaiting()
	s, idle := findingWith(t, w)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				s.FindSources()
				s.SourceFinding()
				s.StopFinding()
			}
		})
	}
	wg.Wait()
	s.finding.runs.Wait()
	close(w.let)
	s.FindSources()
	s.finding.runs.Wait()
	if st := s.SourceFinding(); st.Running || st.Last == nil {
		t.Errorf("after it all it says %+v, want a run over", st)
	}
	_ = idle
}

// The app starts saying how the last search ended before the restart,
// and starts none.
func TestTheAppStartsSayingHowTheLastSearchEnded(t *testing.T) {
	w := newWaiting()
	s, _ := findingWith(t, w)
	at := time.Date(2026, 12, 12, 14, 2, 0, 0, time.UTC)
	_ = s.store.data.Update(func(d *istore.Data) error {
		d.Found = &istore.FindEnd{At: at, Suggested: 6, Spent: 60_000}
		return nil
	})
	s.finding.atStart(s.store.data)
	st := s.SourceFinding()
	if st.Running || st.Last == nil || !st.Last.At.Equal(at) || st.Last.Suggested != 6 || st.Last.Spent != 60_000 {
		t.Errorf("as the app starts it says %+v", st)
	}
	if len(w.began) != 0 {
		t.Error("the app looked for sources as it started")
	}
}

// kept is a finder whose run ends as discover keeps it: Exa not asked
// for want of a key, and GitHub failed.
type kept struct{}

func (kept) Find(context.Context, func(discover.Progress)) (discover.Result, error) {
	end := istore.FindEnd{Suggested: 1, Unasked: istore.NoSearchKey, Failed: []string{discover.ByExa}, Why: "Exa did not answer"}
	return discover.Result{Suggested: []istore.Source{{ID: 1}}, Failed: end.Failed, Errors: []error{errors.New(end.Why)}, End: &end}, nil
}

// The end of a run is said as discover kept it, the same as after a
// restart: Exa not asked, and a way in that failed with why.
func TestARunEndsAsItWasKept(t *testing.T) {
	s, idle := findingWith(t, kept{})
	s.FindSources()
	end := over(t, s, idle)
	if l := end.Last; l.Unasked != istore.NoSearchKey || len(l.Failed) != 1 || l.Failed[0] != discover.ByExa || l.Why != "Exa did not answer" {
		t.Errorf("it ended %+v, want Exa not asked and GitHub failed, as kept", end.Last)
	}
}

// suggesting is a finder that suggests a source found in a brief and
// one found in a note.
type suggesting struct{}

func (suggesting) Find(context.Context, func(discover.Progress)) (discover.Result, error) {
	return discover.Result{Suggested: []istore.Source{
		{ID: 1, Kind: istore.KindFeed, Address: "https://briefs.example.org/feed.xml", Why: "“Out” started here", By: discover.ByBriefs},
		{ID: 2, Kind: istore.KindForum, Address: "https://forum.noted.example", Why: "Your note on “Mine” links here", By: discover.ByNote},
	}, LeftOut: []discover.LeftOut{
		{Source: istore.Source{Kind: istore.KindFeed, Address: "https://notes.example.org/index.xml", By: discover.ByExa}, Failed: []string{"ethereum", "news"}},
		{Source: istore.Source{Kind: istore.KindFeed, Address: "https://noted.example.org/feed.xml", By: discover.ByNote}, Failed: []string{discover.Quiet}},
	}}, nil
}

// Every source a run read and left out is logged with the tests it
// failed, so a report shows whether the tests leave out a good source,
// as the user asked on 16 December 2026. One found in a note keeps where
// the note linked out of the log.
//
// On the real disk: lumberjack writes the log and knows only the disk.
// Not parallel: the app's log is one for the whole process.
func TestASourceLeftOutIsLoggedWithTheTestsItFailed(t *testing.T) {
	_, read := testLog(t)
	s, idle := findingWith(t, suggesting{})
	s.FindSources()
	over(t, s, idle)
	var said []map[string]any
	for _, l := range read() {
		if l["msg"] == "a source was left out" {
			said = append(said, l)
		}
	}
	if len(said) != 2 {
		t.Fatalf("left out lines %v, want two", said)
	}
	has(t, said[0], map[string]any{"by": discover.ByExa, "kind": "feed", "address": "https://notes.example.org/index.xml"})
	if failed, _ := said[0]["failed"].([]any); len(failed) != 2 || failed[0] != "ethereum" || failed[1] != "news" {
		t.Errorf("failed %v, want ethereum and news", said[0]["failed"])
	}
	if _, ok := said[1]["address"]; ok {
		t.Errorf("the note's link is logged: %v", said[1])
	}
}

// A source found in a note is logged by its kind and how it was found,
// never where the note linked or the story it is on: a report carries
// the log, and it never carries a note. One found otherwise says both.
//
// On the real disk: lumberjack writes the log and knows only the disk.
// Not parallel: the app's log is one for the whole process.
func TestASourceFoundInANoteKeepsTheNoteOutOfTheLog(t *testing.T) {
	_, read := testLog(t)
	s, idle := findingWith(t, suggesting{})
	s.FindSources()
	over(t, s, idle)
	var said []map[string]any
	for _, l := range read() {
		if l["msg"] == "a source was suggested" {
			said = append(said, l)
		}
	}
	if len(said) != 2 {
		t.Fatalf("suggested lines %v, want two", said)
	}
	has(t, said[0], map[string]any{"by": discover.ByBriefs, "address": "https://briefs.example.org/feed.xml", "why": "“Out” started here"})
	has(t, said[1], map[string]any{"by": discover.ByNote, "kind": "forum"})
	if _, ok := said[1]["address"]; ok {
		t.Errorf("the note's link is logged: %v", said[1])
	}
	if _, ok := said[1]["why"]; ok {
		t.Errorf("the note's story is logged: %v", said[1])
	}
}

// writing is a finder that, stopped, writes how its run ended into the
// store, as discover.Finder does at its end, and never ends unstopped.
type writing struct {
	began chan struct{}
	store *istore.Store
}

func (w writing) Find(ctx context.Context, _ func(discover.Progress)) (discover.Result, error) {
	close(w.began)
	<-ctx.Done()
	err := w.store.Update(func(d *istore.Data) error {
		d.Found = &istore.FindEnd{At: time.Date(2026, 12, 19, 23, 0, 0, 0, time.UTC), Stopped: true, Suggested: 1}
		return nil
	})
	return discover.Result{}, err
}

// Quit in the middle of Find sources stops the run and waits for it to
// write what it found, before the models go, issue 304. It went on
// against stopped models until the app was gone, and wrote nothing.
func TestQuitDuringFindSourcesKeepsWhatItFound(t *testing.T) {
	s, idle := findingWith(t, nil)
	w := writing{began: make(chan struct{}), store: s.store.data}
	s.finding.finder = w
	s.FindSources()
	<-w.began
	s.closeDown()
	s.store.data.Read(func(d *istore.Data) {
		if d.Found == nil || !d.Found.Stopped {
			t.Errorf("after Quit the store keeps %+v of the run, want it stopped and written", d.Found)
		}
	})
	// Stopped here too, so a Quit that neither stops nor waits for it,
	// as on main, fails rather than hangs.
	s.StopFinding()
	if end := over(t, s, idle); !end.Last.Stopped {
		t.Errorf("it ended %+v, want stopped", end.Last)
	}
}

// Quit closes Find sources while presses, stops and asks come from many
// goroutines at once: its wait ends, since a press after it starts no
// run, and no run goes after it. A run pressed for during the quit was
// one Quit would wait on for good.
func TestQuitWhileFindSourcesIsPressedFromSeveralAtOnce(t *testing.T) {
	w := newWaiting()
	s, _ := findingWith(t, w)
	s.finding.batch = w.Find
	s.finding.line = func(ctx context.Context) (func(), error) { return s.researchTurn.takeBehind(ctx, func(int) {}) }
	s.FindSources()
	<-w.began
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				s.FindSources()
				s.SourceFinding()
				s.StopFinding()
				s.finding.after()
			}
		})
	}
	wg.Go(func() {
		s.finding.close()
		s.finding.ended()
	})
	wg.Wait()
	s.finding.runs.Wait()
	s.finding.after()
	if st := s.FindSources(); st.Running {
		t.Errorf("pressed after Quit, Find sources says %+v, want no run", st)
	}
}

// The batch a collection ends with runs as Find sources does, says it
// runs and how it ended, and starts nothing while a run the user pressed
// goes, which carries on.
func TestTheBatchAfterACollectionRunsAsFindSourcesDoes(t *testing.T) {
	w := newWaiting()
	s, idle := findingWith(t, w)
	batched := newWaiting()
	s.finding.batch = batched.Find
	s.finding.after()
	<-batched.began
	if st := s.finding.now(); !st.Running || st.Step != discover.StepSites {
		t.Errorf("the batch runs as %+v, want Find sources told it runs", st)
	}
	close(batched.let)
	if st := over(t, s, idle); st.Last.Suggested != 2 {
		t.Errorf("the batch ended as %+v, want its two sources", st.Last)
	}
	s.FindSources()
	<-w.began
	s.finding.after()
	close(w.let)
	over(t, s, idle)
	if n := len(batched.began); n != 0 {
		t.Errorf("the batch began %d more times while a press ran, want none", n)
	}
}

// The batch begins once its turn behind the research comes, and until then
// nothing runs: Sources says so, and Find sources pressed meanwhile is a run
// of its own, which the batch then leaves to it. A second collection has
// no second batch wait.
func TestTheBatchBeginsOnceItsTurnComes(t *testing.T) {
	queued := func(t *testing.T) (s *EtherTimes, press, batched waiting, idle chan SourceFinding, give func()) {
		press, batched = newWaiting(), newWaiting()
		s, idle = findingWith(t, press)
		s.finding.batch = batched.Find
		s.finding.line = func(ctx context.Context) (func(), error) { return s.researchTurn.takeBehind(ctx, func(int) {}) }
		waits := make(chan struct{}, 4)
		s.researchTurn.waits = func() { waits <- struct{}{} }
		give, err := s.researchTurn.take(context.Background(), func(int) {})
		if err != nil {
			t.Fatal(err)
		}
		s.finding.after()
		<-waits
		s.finding.after()
		if st := s.finding.now(); st.Running || !st.Waiting {
			t.Fatalf("while the research runs, Find says %+v, want no run and one waiting", st)
		}
		return s, press, batched, idle, give
	}
	t.Run("the research ends", func(t *testing.T) {
		s, _, batched, idle, give := queued(t)
		close(batched.let)
		give()
		if st := over(t, s, idle); st.Last.Suggested != 2 || st.Waiting || len(batched.began) != 1 {
			t.Errorf("%d batches ran and the last ended as %+v, want one", len(batched.began), st.Last)
		}
	})
	t.Run("a press covers it", func(t *testing.T) {
		s, press, batched, idle, give := queued(t)
		if st := s.FindSources(); !st.Running || st.After || st.Waiting {
			t.Errorf("pressed while the batch waits, Find says %+v, want a run of its own", st)
		}
		<-press.began
		close(press.let)
		over(t, s, idle)
		give()
		if len(batched.began) != 0 {
			t.Error("the batch ran after the press that covered it")
		}
	})
	t.Run("its line breaks", func(t *testing.T) {
		s, _ := findingWith(t, newWaiting())
		s.finding.batch = newWaiting().Find
		s.finding.line = func(context.Context) (func(), error) { panic("the line broke") }
		s.finding.after()
		s.finding.runs.Wait()
		if s.finding.waiting != nil || s.finding.now().Waiting {
			t.Error("a batch still waits, so none after a later collection would")
		}
	})
	t.Run("the app quits", func(t *testing.T) {
		s, _, batched, _, give := queued(t)
		s.finding.close()
		s.finding.runs.Wait()
		give()
		if len(batched.began) != 0 {
			t.Error("the batch ran though the app quit")
		}
	})
}

// Continue after a batch stopped by hand carries on the batch, not a
// whole press, and the running state says it is the batch.
func TestContinueAfterAStoppedBatchRunsTheBatch(t *testing.T) {
	press := newWaiting()
	s, idle := findingWith(t, press)
	batched := newWaiting()
	s.finding.batch = batched.Find
	s.finding.after()
	<-batched.began
	if st := s.finding.now(); !st.After {
		t.Errorf("the batch runs as %+v, want it said as after a collection", st)
	}
	s.StopFinding()
	<-batched.cut
	if st := over(t, s, idle); !st.Last.Stopped || !st.Last.After {
		t.Fatalf("the batch stopped as %+v, want stopped after a collection", st.Last)
	}
	if st := s.FindSources(); !st.After {
		t.Errorf("Continue started %+v, want the batch", st)
	}
	<-batched.began
	close(batched.let)
	over(t, s, idle)
	if n := len(press.began); n != 0 {
		t.Errorf("Continue began a press %d times, want the batch alone", n)
	}
}
