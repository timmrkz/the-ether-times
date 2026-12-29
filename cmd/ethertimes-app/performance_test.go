package main

import (
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/engine/trace"
	istore "ethertimes/internal/store"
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
	if len(page.Asks) == 0 {
		t.Error("no ask of the language model is counted")
	}

	// Reading pages alone may take no time at all here, since the page is in
	// memory, and the parts are then few. None is of a step nobody named.
	for _, run := range page.Runs {
		whole := int64(0)
		for _, p := range run.Parts {
			whole += p.MS
		}
		if whole != run.MS {
			t.Errorf("the parts of %s are %+v, want its %d ms", run.Name, run.Parts, run.MS)
		}
	}
	if research.Pages == 0 || research.Turns == 0 {
		t.Errorf("the research took notes of %d pages in %d turns, want some", research.Pages, research.Turns)
	}
}

// Overview names a source only once it failed in several Collects in a row and
// its news is old, and not while the user paused it.
func TestThePageNamesTheSourcesThatAreLost(t *testing.T) {
	testLog(t)
	s := &EtherTimes{store: memoryStore()}
	now := s.store.data.Now()
	source := func(name string, state istore.SourceState, failed, days int) int64 {
		var id int64
		if err := s.store.data.Update(func(d *istore.Data) error {
			id = d.NewID()
			d.Sources = append(d.Sources, &istore.Source{ID: id, Kind: istore.KindFeed, Name: name, State: state, Added: now.AddDate(0, 0, -40), Errors: failed, ReadTo: now.AddDate(0, 0, -days),
				Health: []istore.Collection{{At: now, Error: "no answer"}}})
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	source("Failed since yesterday", istore.Active, 5, 1)
	source("Failed twice", istore.Active, 2, 6)
	source("Paused", istore.Paused, 9, 9)
	week := source("A week", istore.Active, 9, 7)
	month := source("A month", istore.Wire, 20, 30)
	// Never read whole, or paused since: its failures say for how long.
	never := func(name string, failing ...int) int64 {
		id := source(name, istore.Active, 9, 0)
		if err := s.store.data.Update(func(d *istore.Data) error {
			src := d.Source(id)
			src.ReadTo, src.Health = time.Time{}, []istore.Collection{{At: now.AddDate(0, 0, -20), Found: 1}}
			for _, days := range failing {
				src.Health = append(src.Health, istore.Collection{At: now.AddDate(0, 0, -days), Error: "HTTP 404"})
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mistyped := never("Never", 5, 4, 1)
	never("New", 2, 1, 0)
	page, err := s.Performance(7)
	if err != nil {
		t.Fatal(err)
	}
	want := []LostSource{{mistyped, "Never", 0, 9, "HTTP 404"}, {month, "A month", now.AddDate(0, 0, -30).UnixMilli(), 20, "no answer"}, {week, "A week", now.AddDate(0, 0, -7).UnixMilli(), 9, "no answer"}}
	if !slices.Equal(page.Lost, want) {
		t.Errorf("lost are %+v, want %+v", page.Lost, want)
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

// The tab Briefs shows the briefs of the days picked that went out, named
// by their sources as they are called now, and what is usual and told of
// before over those before them too.
func TestTheTabBriefsCountsWhatWentOut(t *testing.T) {
	t.Parallel()
	s := &EtherTimes{store: memoryStore()}
	now := s.store.data.Now()
	var source int64
	if err := s.store.data.Update(func(d *istore.Data) error {
		source = d.NewID()
		d.Sources = append(d.Sources, &istore.Source{ID: source, Kind: istore.KindFeed, Name: "The Block", State: istore.Active})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sent := func(ago int, headline, step string) string {
		t.Helper()
		at := now.AddDate(0, 0, -ago)
		b, err := s.store.data.NewBrief(at, at.AddDate(0, 0, -1))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
			b.Items = []istore.Item{{ID: "i", Source: source, Kind: "article", URL: "https://block.example/" + b.ID}}
			b.Stories = []istore.Story{{ID: "s", Items: []string{"i"}, Headline: headline, Drafts: []istore.Draft{{Headline: headline, Blurb: "It works now."}}}}
			b.Order, b.Step = []string{"s"}, step
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	sent(40, "Deposits at Aave double", istore.StepSent)
	sent(9, "Users of Metis are paid back", istore.StepSent)
	sent(8, "Borrowing at Morpho doubles", istore.StepSent)
	sent(3, "The bridge of Aave opens", "")
	was := sent(2, "The bridge of Metis opens", istore.StepSent)
	page, err := s.BriefQuality(7)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Briefs) != 1 || page.Briefs[0].ID != was {
		t.Fatalf("the briefs are %+v, want the one of the week that went out", page.Briefs)
	}
	story := page.Briefs[0].Stories[0]
	if story.From != "The Block" || story.Told == nil || story.Told.Name != "Metis" {
		t.Errorf("the story is %+v, want one from The Block about Metis, told of before", story)
	}
	if usual := page.Measures[0].Usual; usual.Of == 0 {
		t.Error("nothing is usual, though three briefs went out before")
	}
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources[len(d.Sources)-1].Name = "Block"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if page, err = s.BriefQuality(30); err != nil || len(page.Briefs) != 3 || page.Briefs[2].Stories[0].From != "Block" {
		t.Errorf("30 days are %+v, %v, want three briefs from Block", page.Briefs, err)
	}
}

// Every run the app times has its words on Performance, since the page leaves out one
// it has none for: what a build of before did and none does any more.
//
// On the real disk: it is the source of the app that it reads.
func TestEveryRunTheAppTimesHasItsWordsOnPerformance(t *testing.T) {
	words, err := os.ReadFile("../../frontend/src/lib/timedruns.ts")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	// Those begun by another call, and those whose name is put into a variable first.
	names := []string{"open the app", "load the language model"}
	begun, put := regexp.MustCompile(`startTimed\(\S+, "([^"]+)"`), regexp.MustCompile(`(?m)^\t+name :?= "([^"]+)"$`)
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(file, "_test.go") || !strings.Contains(string(src), "startTimed(") {
			continue
		}
		for _, m := range slices.Concat(begun.FindAllStringSubmatch(string(src), -1), put.FindAllStringSubmatch(string(src), -1)) {
			names = append(names, m[1])
		}
	}
	if len(names) < 11 {
		t.Errorf("found only the runs %q", names)
	}
	for _, name := range names {
		if !strings.Contains(string(words), fmt.Sprintf("\n  [%q, ", name)) {
			t.Errorf("timedruns.ts has no words for the run %q", name)
		}
	}
}
