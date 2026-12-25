package main

import (
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ethertimes/engine/trace"
	istore "ethertimes/internal/store"
	"ethertimes/internal/timings"
)

// What the app timed of a Collect and of the research after it is what the
// Performance page shows: the names the steps are written under are the
// ones the page reads, and it names the source and the story.
//
// On the real disk: lumberjack writes the timings and knows only the disk.
func TestThePageReadsWhatTheAppTimed(t *testing.T) {
	testLog(t)
	s, idle, _ := todayWith(t)
	s.pages = func(context.Context, string) (istore.Linked, error) {
		return istore.Linked{Title: "Devnet", Text: "The devnet of the next fork goes live on Tuesday with every client team."}, nil
	}
	collected(t, s, idle)
	page, err := s.Performance(7)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Runs) != 2 || page.Runs[0].Name != "research" || page.Runs[1].Name != "collect" {
		t.Fatalf("the runs are %+v, want the research and the Collect before it", page.Runs)
	}
	research, collect := page.Runs[0], page.Runs[1]
	if page.Stories[research.Story] == "" {
		t.Errorf("the story %s of the research has no name in %v", research.Story, page.Stories)
	}
	if collect.Sources != 1 || collect.Judged != 2 || collect.End != trace.Done {
		t.Errorf("the Collect is %+v, want one source read and two stories judged", collect)
	}
	points := map[string]int{}
	for _, m := range page.Measures {
		points[m.Key] = len(m.Points)
	}
	for _, key := range []string{"read", "group", "research"} {
		if points[key] != 1 {
			t.Errorf("%s has %d points, want one", key, points[key])
		}
	}
	at := slices.IndexFunc(page.Steps, func(s timings.Sum) bool { return s.Name == "read a source" })
	if at < 0 || len(page.Steps[at].Parts) != 1 || page.Sources[page.Steps[at].Parts[0].Source] == "" {
		t.Errorf("the source read is not named in %+v", page.Steps)
	}
	if len(page.Asks) == 0 {
		t.Error("no ask of the language model is counted")
	}

	run, err := s.TimedRun(research.Key, research.Began)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, step := range run.Steps {
		if step.At < 0 {
			t.Errorf("%s began %d ms before its run", step.Name, -step.At)
		}
		names = append(names, step.Name)
	}
	for _, want := range []string{"a turn", "note a page", "ask", "write the drafts", "research"} {
		if !slices.Contains(names, want) {
			t.Errorf("the research has no step %q in %q", want, names)
		}
	}
}

// The window hears of a run once its line can be read, as it begins and as
// it ends, whatever run it is, and of none of its steps, so the page never
// says that a run still goes that is over.
//
// On the real disk: lumberjack writes the timings and knows only the disk.
func TestTheWindowHearsOfEveryRunOnceItsLineIsThere(t *testing.T) {
	testLog(t)
	s := bridgeService(t)
	var ends []trace.Outcome
	s.tellWindow(emitterFunc(func(name string, _ ...any) bool {
		if name != string(timedEvent) {
			return true
		}
		page, err := s.Performance(7)
		if err != nil || len(page.Runs) != 1 {
			t.Errorf("as the window hears, the page has the runs %+v, %v", page.Runs, err)
			return true
		}
		ends = append(ends, page.Runs[0].End)
		return true
	}))
	t.Cleanup(func() { theLog.hearRuns(func() {}) })
	ctx, run := startTimed(t.Context(), "check the user's words", false)
	_, step := trace.Start(ctx, "ask")
	step.End(nil)
	run.End(nil)
	if want := []trace.Outcome{trace.Running, trace.Done}; !slices.Equal(ends, want) {
		t.Errorf("the page said %q as the window heard, want %q", ends, want)
	}
}

// An older file of the timings is read packed, and one that is there both
// packed and not, as a crash while packing leaves it, is read once.
//
// On the real disk: lumberjack keeps the older files and knows only the
// disk.
func TestOlderTimingsAreReadPackedAndOnce(t *testing.T) {
	path, _ := testLog(t)
	s := &EtherTimes{store: memoryStore()}
	began := s.store.data.Now().Format("2006-01-02T15:04:05.000Z07:00")
	write := func(name, span string, pack bool) {
		t.Helper()
		f, err := os.Create(filepath.Join(filepath.Dir(path), name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		line := []byte(`{"run":"a","span":"` + span + `","name":"write","began":"` + began + `","ms":4,"end":"done"}` + "\n")
		if !pack {
			_, err = f.Write(line)
		} else {
			z := gzip.NewWriter(f)
			if _, err = z.Write(line); err == nil {
				err = z.Close()
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	write("timings-2026-12-01T10-00-00.000.log.gz", "1", true)
	write("timings-2026-12-02T10-00-00.000.log", "2", false)
	write("timings-2026-12-02T10-00-00.000.log.gz", "2", true)
	page, err := s.Performance(7)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Runs) != 2 {
		t.Errorf("the runs are %+v, want the two there are, each once", page.Runs)
	}
}
