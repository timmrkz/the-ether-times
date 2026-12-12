package main

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/discover"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// held is a source that reads only once let: it says when it is asked,
// then waits for its answer or for the collection to stop.
type held struct {
	asked chan struct{}
	let   chan struct{}
}

func (h held) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	h.asked <- struct{}{}
	select {
	case <-h.let:
		return sources.Result{Items: []istore.Item{{ID: "feed:1", Title: "A post", Links: []string{"https://example.org/1"}, At: req.Since}}}, nil
	case <-ctx.Done():
		return sources.Result{}, ctx.Err()
	}
}

// collectingWith is the app with one feed and a collection that reads
// it through r, every state the window was told, and each state told
// with nothing running, which is how a test hears a collection end.
func collectingWith(t *testing.T, r sources.Reader) (*EtherTimes, *[]Collecting, *sync.Mutex, chan Collecting) {
	t.Helper()
	s := &EtherTimes{store: memoryStore()}
	err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources, &istore.Source{ID: d.NewID(), Kind: istore.KindFeed, Address: "https://example.org/feed", State: istore.Active})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.collecting.collector = &collect.Collector{Store: s.store.data, Keys: s.store.keys, Kinds: collect.Kinds{istore.KindFeed: {Reader: r}}}
	var mu sync.Mutex
	var heard []Collecting
	// Large enough that telling never waits on the test.
	idle := make(chan Collecting, 256)
	s.collecting.told = func(c Collecting) {
		mu.Lock()
		heard = append(heard, c)
		mu.Unlock()
		if !c.Running {
			idle <- c
		}
	}
	return s, &heard, &mu, idle
}

// ended is the collection running now heard ending.
func ended(t *testing.T, s *EtherTimes, idle chan Collecting) Collecting {
	t.Helper()
	for c := range idle {
		if now := s.Collection(); !now.Running {
			return c
		}
	}
	return Collecting{}
}

// Collect shows at once that it runs, a second press while it runs starts
// nothing, and once it ends Today and Sources hear how it ended.
func TestCollectSaysAtOnceThatItRunsAndHowItEnded(t *testing.T) {
	h := held{asked: make(chan struct{}), let: make(chan struct{})}
	s, heard, mu, idle := collectingWith(t, h)
	if got := s.Collect(); !got.Running {
		t.Fatalf("Collect said %+v, want running", got)
	}
	<-h.asked
	if got := s.Collect(); !got.Running {
		t.Fatalf("Collect pressed again said %+v", got)
	}
	close(h.let)
	ended(t, s, idle)
	got := s.Collection()
	if got.Running || got.Last == nil || got.Last.Found != 1 || got.Last.Sources != 1 || got.Last.Stopped || got.Last.Error != "" {
		t.Fatalf("after the collection it says %+v, last %+v", got, got.Last)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*heard) < 2 || !(*heard)[0].Running || (*heard)[len(*heard)-1].Running {
		t.Fatalf("the window was told %+v", *heard)
	}
	starts := slices.IndexFunc((*heard)[1:], func(c Collecting) bool { return c.Running && c.Done == 0 && c.Total == 0 })
	if starts >= 0 {
		t.Fatalf("a second collection was started: %+v", *heard)
	}
}

// Stop says Stopping the moment it is pressed, and the collection ends as
// stopped, which Today offers to carry on.
func TestStopSaysStoppingAtOnce(t *testing.T) {
	h := held{asked: make(chan struct{}), let: make(chan struct{})}
	s, _, _, idle := collectingWith(t, h)
	s.Collect()
	<-h.asked
	if got := s.StopCollecting(); !got.Running || !got.Stopping {
		t.Fatalf("Stop said %+v, want stopping", got)
	}
	ended(t, s, idle)
	if got := s.Collection(); got.Running || got.Last == nil || !got.Last.Stopped {
		t.Fatalf("after Stop it says %+v", got)
	}
	if got := s.StopCollecting(); got.Running || got.Stopping {
		t.Fatalf("Stop with nothing running said %+v", got)
	}
}

// A collection that panics ends with its reason, and the next one runs.
func TestACollectionThatPanicsEndsWithItsReason(t *testing.T) {
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	close(h.let)
	s, _, _, idle := collectingWith(t, h)
	good := s.collecting.collector
	s.collecting.collector = &collect.Collector{}
	s.Collect()
	ended(t, s, idle)
	if got := s.Collection(); got.Running || got.Last == nil || got.Last.Error == "" {
		t.Fatalf("after a panic it says %+v", got)
	}
	s.collecting.collector = good
	s.Collect()
	ended(t, s, idle)
	if got := s.Collection(); got.Last == nil || got.Last.Error != "" || got.Last.Found != 1 {
		t.Fatalf("the collection after a panic says %+v", got.Last)
	}
}

// Collect, Stop and Collection pressed from several places at once, while
// a collection runs and reports, leave one collection that ends.
func TestCollectingFromSeveralAtOnce(t *testing.T) {
	h := held{asked: make(chan struct{}, 64), let: make(chan struct{})}
	close(h.let)
	s, _, _, idle := collectingWith(t, h)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s.Collect()
			s.Collection()
			s.StopCollecting()
			s.Collect()
		})
	}
	wg.Wait()
	ended(t, s, idle)
	if got := s.Collection(); got.Running || got.Stopping || got.Last == nil {
		t.Fatalf("after it all it says %+v", got)
	}
}

// The work after a collection, run again for stories an act took in, is
// asked for while collections start and stop from several goroutines at
// once, and it all ends idle, once every run and every run it started
// again has ended.
func TestDraftsAskedForWhileCollectingFromSeveralAtOnce(t *testing.T) {
	s, _, _ := todayWith(t)
	var wg sync.WaitGroup
	for n := range 8 {
		wg.Go(func() {
			s.Collect()
			s.collecting.draftsFor("brief", []string{"story " + strconv.Itoa(n)})
			s.collecting.redo()
			s.StopCollecting()
			s.collecting.modelHere()
			s.Collect()
			s.collecting.redo()
		})
	}
	wg.Wait()
	s.collecting.runs.Wait()
	if got := s.Collection(); got.Running || got.Stopping || got.Last == nil {
		t.Fatalf("after it all it says %+v", got)
	}
	s.collecting.mu.Lock()
	again := s.collecting.again
	s.collecting.mu.Unlock()
	if again {
		t.Error("a run is still asked for once every run ended")
	}
}

// failing is a source that always fails, with the reason given.
type failing string

func (f failing) Read(context.Context, sources.Request) (sources.Result, error) {
	return sources.Result{}, errors.New(string(f))
}

// The log says how each source's reading went, as the report of a
// collection that seemed to do nothing needs: which source, what it
// found, why it failed. It never holds an item's text. The log is the
// app's one log, so this test runs alone.
func TestTheLogSaysHowEachSourceWent(t *testing.T) {
	_, read := testLog(t)
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	close(h.let)
	s, _, _, idle := collectingWith(t, h)
	err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources, &istore.Source{ID: d.NewID(), Kind: istore.KindForum, Address: "https://forum.example.org", State: istore.Active})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.collecting.collector.Kinds[istore.KindForum] = collect.Kind{Reader: failing("the forum answered 503")}
	s.Collect()
	ended(t, s, idle)

	lines := read()
	var starts, ends int
	read1, failed := map[string]any(nil), map[string]any(nil)
	for _, l := range lines {
		switch l["msg"] {
		case "a collection starts":
			starts++
		case "the collection ended":
			ends++
			if l["sources"] != 2.0 || l["found"] != 1.0 || l["failed"] != 1.0 {
				t.Errorf("the end says %v", l)
			}
		case "a source was read":
			read1 = l
		case "a source failed":
			failed = l
		}
		for k, v := range l {
			if v == "A post" {
				t.Errorf("an item's text is in the log, at %s: %v", k, l)
			}
		}
	}
	if starts != 1 || ends != 1 {
		t.Errorf("%d starts and %d ends in the log: %v", starts, ends, lines)
	}
	if read1 == nil || read1["address"] != "https://example.org/feed" || read1["kind"] != "feed" || read1["found"] != 1.0 {
		t.Errorf("the source read says %v", read1)
	}
	if failed == nil || failed["level"] != "warn" || failed["why"] != "the forum answered 503" || failed["address"] != "https://forum.example.org" {
		t.Errorf("the source that failed says %v", failed)
	}
}

// The app starts without collecting and without any work on the
// stories, however old the last collection, and Collect says how that
// one ended. A collection, and what it costs, comes only from Collect,
// as Tim asked on 11 December 2026.
func TestTheAppStartsWithoutCollecting(t *testing.T) {
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	s, _, _, _ := collectingWith(t, h)
	s.askModel = standInModel
	s.collecting.editor = s.editor
	for _, ago := range []time.Duration{time.Minute, 48 * time.Hour} {
		if err := s.store.data.Update(func(d *istore.Data) error {
			d.Collected = &istore.CollectionEnd{At: s.store.data.Now().Add(-ago), Sources: 1, Found: 5, Failed: 1}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		s.collecting.atStart(s.store.data)
		if got := s.Collection(); got.Running || got.Last == nil || got.Last.Found != 5 || got.Last.Failed != 1 {
			t.Fatalf("started %v after a collection, it says %+v, last %+v", ago, got, got.Last)
		}
	}
	select {
	case <-h.asked:
		t.Fatal("a source was read as the app started")
	default:
	}
	close(h.let)
}

// After a collection the app looks for new sources and moves the sources
// on by their yield, and Collect says so while it does: a forum on
// probation for a month that reached no brief is retired. The work an act
// on Today asks for again finds nothing, so a key on Today never asks a
// site anything.
func TestACollectionEndsByFindingSources(t *testing.T) {
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	close(h.let)
	s, heard, mu, idle := collectingWith(t, h)
	month := 31 * 24 * time.Hour
	err := s.store.data.Update(func(d *istore.Data) error {
		// A forum, which the collection here has no reader for.
		d.Sources = append(d.Sources, &istore.Source{ID: d.NewID(), Kind: istore.KindForum, Address: "https://quiet.example.org",
			State: istore.Probation, Added: s.store.data.Now().Add(-month), Since: s.store.data.Now().Add(-month)})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Twenty briefs went out in that month, with no story of it.
	for n := 2; n <= 21; n++ {
		to := s.store.data.Now().Add(-time.Duration(n) * 24 * time.Hour)
		b, err := s.store.data.NewBrief(to, to.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error { b.Step = istore.StepSent; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	s.collecting.finder = &discover.Finder{Store: s.store.data, Kinds: s.collecting.collector.Kinds}
	s.Collect()
	ended(t, s, idle)
	state := func() istore.SourceState {
		var st istore.SourceState
		s.store.data.Read(func(d *istore.Data) { st = d.Sources[1].State })
		return st
	}
	if got := state(); got != istore.Retired {
		t.Fatalf("the quiet forum is %s, want retired", got)
	}
	mu.Lock()
	found := slices.ContainsFunc(*heard, func(c Collecting) bool { return c.Running && c.Stage == StageFind })
	mu.Unlock()
	if !found {
		t.Error("Collect never said it was finding sources")
	}

	// Brought back by hand, the work after an act leaves it as it is.
	_ = s.store.data.Update(func(d *istore.Data) error {
		d.Sources[1].State, d.Sources[1].Since = istore.Probation, s.store.data.Now().Add(-month)
		return nil
	})
	s.collecting.editor = func() *stories.Editor { return &stories.Editor{Store: s.store.data} }
	s.collecting.redo()
	ended(t, s, idle)
	if got := state(); got != istore.Probation {
		t.Errorf("the work after an act moved the forum to %s", got)
	}
}

// asking is a finder that asks a site that never answers, until the run
// stops it, and says when it began and what it was told.
type asking struct {
	began chan struct{}
	cut   chan error
}

func (a asking) Find(ctx context.Context, _ func(discover.Progress)) (discover.Result, error) {
	a.began <- struct{}{}
	<-ctx.Done()
	a.cut <- ctx.Err()
	return discover.Result{}, nil
}

// Drafts asked for on Today while new sources are found wait for no site
// still asked: the sites are left for the next collection, and the drafts
// run at once.
func TestDraftsAskedForWhileFindingSourcesWaitForNoSite(t *testing.T) {
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	close(h.let)
	s, heard, mu, idle := collectingWith(t, h)
	a := asking{began: make(chan struct{}, 1), cut: make(chan error, 1)}
	s.collecting.finder = a
	s.collecting.editor = func() *stories.Editor { return &stories.Editor{Store: s.store.data} }
	s.Collect()
	<-a.began
	s.collecting.draftsFor("brief", []string{"story"})
	if err := <-a.cut; err == nil {
		t.Fatal("finding sources was not stopped")
	}
	if end := ended(t, s, idle); end.Last == nil || end.Last.Stopped {
		t.Errorf("the collection says it was stopped: %+v", end)
	}
	s.collecting.runs.Wait()
	mu.Lock()
	defer mu.Unlock()
	last := (*heard)[len(*heard)-1]
	if last.Running || last.Last == nil || last.Last.Stopped {
		t.Errorf("after the drafts it says %+v", last)
	}
	// Two runs ended: the collection, and the drafts' own run after it.
	runs := 0
	for _, c := range *heard {
		if !c.Running {
			runs++
		}
	}
	if runs != 2 {
		t.Errorf("%d runs ended, want the collection and the drafts' run", runs)
	}
}

// Collect says in words every stage of the work after a collection, and
// the stages are names both sides write: Go in the Stage constants it
// tells the window, the interface in Collecting's stage in api.ts, whose
// words collecting.ts must have for each, or the interface does not
// build. Nothing else checks that the two agree. Drafting was named in
// Go and not in api.ts, so Collect showed its rule with no words for
// minutes on every run.
//
// On the real disk: what is read is the app's own source and the
// interface's.
func TestEveryStageCollectTellsIsOneTheInterfaceNames(t *testing.T) {
	told := stageConstants(t, ".", "../../internal/stories")
	named := apiStages(t)
	for constant, stage := range told {
		if !slices.Contains(named, stage) {
			t.Errorf("Go tells the window the stage %q, %s, which Collecting's stage in api.ts does not name", stage, constant)
		}
	}
	for _, stage := range named {
		if !slices.Contains(slices.Collect(maps.Values(told)), stage) {
			t.Errorf("Collecting's stage in api.ts names %q, which Go never tells the window", stage)
		}
	}
}

// stageConstants is every string constant named Stage something in the
// Go files of dirs that are not tests, by its name.
//
// On the real disk: what is read is the app's own source.
func stageConstants(t *testing.T, dirs ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("reading %s: %v", dir, err)
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatalf("reading %s: %v", e.Name(), err)
			}
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.CONST {
					continue
				}
				for _, spec := range gen.Specs {
					v := spec.(*ast.ValueSpec)
					for i, n := range v.Names {
						if !strings.HasPrefix(n.Name, "Stage") || i >= len(v.Values) {
							continue
						}
						if lit, ok := v.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							out[n.Name], _ = strconv.Unquote(lit.Value)
						}
					}
				}
			}
		}
	}
	if len(out) < 5 {
		t.Fatalf("found only %d stages in Go, the parsing is wrong: %v", len(out), out)
	}
	return out
}

// apiStages is every stage Collecting's stage in api.ts names, but the
// empty one, which is the sources being read.
func apiStages(t *testing.T) []string {
	t.Helper()
	text := apiText(t)
	at := strings.Index(text, "export interface Collecting {")
	if at < 0 {
		t.Fatal("api.ts has no interface Collecting")
	}
	i := strings.Index(text[at:], "\n  stage: ")
	if i < 0 {
		t.Fatal("Collecting in api.ts has no stage")
	}
	line := text[at+i+len("\n  stage: "):]
	line = line[:strings.Index(line, ";")]
	var out []string
	for _, part := range strings.Split(line, "|") {
		stage, err := strconv.Unquote(strings.TrimSpace(part))
		if err != nil {
			t.Fatalf("Collecting's stage in api.ts is %q, not a union of names written out", line)
		}
		if stage != "" {
			out = append(out, stage)
		}
	}
	return out
}
