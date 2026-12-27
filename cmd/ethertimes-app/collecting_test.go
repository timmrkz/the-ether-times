package main

import (
	"context"
	"errors"
	"fmt"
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
	"sync/atomic"
	"testing"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/discover"
	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	xsource "ethertimes/internal/sources/x"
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
	// No page is on the web in a test, so research reads the items as
	// they were kept.
	s.pages = func(context.Context, string) (istore.Linked, error) {
		return istore.Linked{}, errors.New("no web in a test")
	}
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
	// Its end is dated by the clock its store goes by, as the end kept
	// there is.
	if !got.Last.At.Equal(testNow) {
		t.Errorf("the collection ended at %s, want %s, its store's time", got.Last.At, testNow)
	}
	// How long the reading took is said and kept, for the next run's rule.
	var kept istore.Took
	s.store.data.Read(func(d *istore.Data) { kept = d.Collected.Took })
	if _, ok := got.Last.Took[stepRead]; !ok {
		t.Errorf("the collection ended with the times %v, want the reading among them", got.Last.Took)
	}
	if _, ok := kept[stepRead]; !ok {
		t.Errorf("the times kept are %v, want the reading among them", kept)
	}
	// So is how many sources it read, for the next run to share its
	// rule by.
	var units istore.Units
	s.store.data.Read(func(d *istore.Data) { units = d.Collected.Units })
	if got.Last.Units[stepRead] != 1 || units[stepRead] != 1 {
		t.Errorf("the collection ended with the units %v and kept %v, want the 1 source read", got.Last.Units, units)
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

// The work after a collection, run again without one, is asked for
// while collections start and stop from several goroutines at once, and it all ends idle, once every run and every run it started
// again has ended.
func TestTheWorkRunAgainWhileCollectingFromSeveralAtOnce(t *testing.T) {
	s, _, _ := todayWith(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s.Collect()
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

// Each story a run joined to another, or found to tell the news of a
// recent brief again, is a line of the log, with the
// brief and both stories, and nothing of their words, so a wrong join
// can be traced in a report. The log is the app's one log, so this test
// runs alone.
func TestTheLogSaysWhichStoriesWereJoined(t *testing.T) {
	_, read := testLog(t)
	logJoins(stories.Result{Brief: "2026-12-13", Joins: []stories.Joined{{Story: "b2", Into: "a1"}},
		Again: []stories.Retold{{Story: "c3", Again: istore.Again{Brief: "2026-12-12", Story: "z9"}}}})
	var got []string
	for _, l := range read() {
		if l["msg"] == "a story was joined to another that tells the same news" {
			got = append(got, fmt.Sprint(l["brief"], " ", l["story"], " ", l["into"]))
		}
		if l["msg"] == "a story tells the news of a recent brief again" {
			got = append(got, fmt.Sprint(l["brief"], " ", l["story"], " ", l["told_in"], " ", l["told_as"]))
		}
	}
	if want := []string{"2026-12-13 b2 a1", "2026-12-13 c3 2026-12-12 z9"}; !slices.Equal(got, want) {
		t.Errorf("the log says %q, want %q", got, want)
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

// After a collection the sources move on by their yield, and nothing
// looks for new sources: a forum on probation for a month that reached
// no brief is retired, and the finder is never asked. The work an act on
// Today asks for again moves nothing, so a key on Today changes no
// source's life.
func TestACollectionMovesSourcesOnAndFindsNone(t *testing.T) {
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	close(h.let)
	s, _, _, idle := collectingWith(t, h)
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
	finder := &countingFinder{Finder: discover.Finder{Store: s.store.data, Kinds: s.collecting.collector.Kinds}}
	s.collecting.ager = finder
	s.finding.finder = finder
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
	if n := finder.finds.Load(); n != 0 {
		t.Errorf("Collect looked for sources %d times, want none", n)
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

// fieldStandIn is the field, which says when it is looked at and
// answers only once let, or panics when told to.
type fieldStandIn struct {
	looks  atomic.Int32
	asked  chan struct{}
	let    chan struct{}
	panics bool
}

func (f *fieldStandIn) Field(ctx context.Context) (discover.FieldResult, error) {
	f.looks.Add(1)
	f.asked <- struct{}{}
	if f.panics {
		panic("a field stand-in that panics")
	}
	select {
	case <-f.let:
	case <-ctx.Done():
	}
	return discover.FieldResult{Looked: true, Added: []istore.Source{{ID: 9, Kind: istore.KindFeed, Address: "https://maker.example.org/feed.xml", By: discover.ByField}}}, nil
}

// A collection looks at the field beside the work on the stories, and
// ends only once the look is through, so Sources lists what it added
// when Collect stops running. The work an act on Today asks for again
// looks at nothing.
func TestACollectionLooksAtTheFieldAndEndsWithIt(t *testing.T) {
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	close(h.let)
	s, _, _, idle := collectingWith(t, h)
	field := &fieldStandIn{asked: make(chan struct{}, 1), let: make(chan struct{})}
	s.collecting.fielder = field
	s.Collect()
	<-field.asked
	if !s.Collection().Running {
		t.Fatal("the collection ended while the field was looked at")
	}
	close(field.let)
	ended(t, s, idle)
	s.collecting.editor = func() *stories.Editor { return &stories.Editor{Store: s.store.data} }
	s.collecting.redo()
	ended(t, s, idle)
	if n := field.looks.Load(); n != 1 {
		t.Errorf("the field was looked at %d times, want once, for the collection alone", n)
	}
}

// A look at the field that panics ends with its reason in the log, and
// the collection ends as it would have.
func TestAFieldThatPanicsLeavesTheCollectionWhole(t *testing.T) {
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	close(h.let)
	s, _, _, idle := collectingWith(t, h)
	field := &fieldStandIn{asked: make(chan struct{}, 1), panics: true}
	s.collecting.fielder = field
	s.Collect()
	if got := ended(t, s, idle); got.Last == nil || got.Last.Error != "" {
		t.Errorf("the collection ended with %+v, want no error", got.Last)
	}
}

// A collection ends by starting Find sources' batch once, after the work
// on the stories, and the work an act on Today asks for again starts
// none.
func TestACollectionStartsFindSourcesBatchOnce(t *testing.T) {
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	close(h.let)
	s, _, _, idle := collectingWith(t, h)
	var finds atomic.Int32
	s.collecting.find = func() {
		if !s.Collection().Running {
			t.Error("Find sources started after the collection ended, want it started as the work on the stories ends")
		}
		finds.Add(1)
	}
	s.Collect()
	ended(t, s, idle)
	s.collecting.editor = func() *stories.Editor { return &stories.Editor{Store: s.store.data} }
	s.collecting.redo()
	ended(t, s, idle)
	if n := finds.Load(); n != 1 {
		t.Errorf("Find sources was started %d times, want once, for the collection alone", n)
	}
}

// A collection stopped by hand starts no batch of Find sources: the
// stories it would search from were never judged.
func TestAStoppedCollectionStartsNoBatch(t *testing.T) {
	h := held{asked: make(chan struct{}), let: make(chan struct{})}
	s, _, _, idle := collectingWith(t, h)
	var finds atomic.Int32
	s.collecting.find = func() { finds.Add(1) }
	s.Collect()
	<-h.asked
	s.StopCollecting()
	ended(t, s, idle)
	if n := finds.Load(); n != 0 {
		t.Errorf("a stopped collection started Find sources %d times, want none", n)
	}
}

// countingFinder is the app's finder, counting the times it was asked to
// find.
type countingFinder struct {
	discover.Finder
	finds atomic.Int32
}

func (c *countingFinder) Find(ctx context.Context, told func(discover.Progress)) (discover.Result, error) {
	c.finds.Add(1)
	return c.Finder.Find(ctx, told)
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
	if len(out) < 3 {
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

// A dashboard's walk puts in the log what each source gave and had seen
// before, and every place it visited with what it gave or why it gave
// nothing, so a collection with no new data story says where it looked.
// It uses the app's one log, so this test runs alone.
func TestTheLogSaysWhereAWalkLooked(t *testing.T) {
	_, read := testLog(t)
	logRead(collect.Outcome{Source: 7, Kind: istore.KindData, Address: "https://ethbeat.org", Given: 2, Seen: 2, By: "feed",
		Collection: istore.Collection{Visited: 2, Calls: 5, More: true},
		Walk: []sources.Visit{
			{Place: "project-tvs/starknet", Name: "Starknet", Findings: 2, Unnamed: "429 Too Many Requests"},
			{Place: "project-tvs/zora", Name: "Zora", Failed: "502 Bad Gateway"},
			{Place: "project-activity/doma", Name: "Doma", Gone: true},
		}})
	got := map[string]map[string]any{}
	for _, l := range read() {
		got[l["msg"].(string)] = l
	}
	if l := got["a source was read"]; l == nil || l["given"] != 2.0 || l["seen_before"] != 2.0 || l["found"] != 0.0 || l["calls"] != 5.0 || l["places"] != 2.0 || l["left_more"] != true || l["by"] != "feed" {
		t.Errorf("the source read says %v", l)
	}
	if l := got["a place of a dashboard was visited"]; l == nil || l["place"] != "project-tvs/starknet" || l["name"] != "Starknet" || l["findings"] != 2.0 || l["source"] != 7.0 || l["unnamed"] != "429 Too Many Requests" {
		t.Errorf("the place visited says %v", l)
	}
	if l := got["a place of a dashboard could not be read"]; l == nil || l["why"] != "502 Bad Gateway" {
		t.Errorf("the place that failed says %v", l)
	}
	if l := got["a place of a dashboard is not there any more"]; l == nil || l["place"] != "project-activity/doma" {
		t.Errorf("the place gone says %v", l)
	}
}

// A Collect queues its stories once, after they are judged, and the
// work an act asks for again queues none, so at most one data story and
// the stories that can wait that fill Queued go into it by themselves
// for each Collect, as Tim chose on 16 December 2026. A Collect whose queueing failed, or whose work on the
// stories was stopped before it, queues on the next run that gets
// through, a Continue or the work after an act.
func TestACollectQueuesItsStoriesOnce(t *testing.T) {
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	close(h.let)
	s, _, _, idle := collectingWith(t, h)
	s.collecting.editor = func() *stories.Editor { return &stories.Editor{Store: s.store.data} }
	var asked []string
	var fail error
	s.collecting.queue = func(brief string) (review.Queued, error) {
		asked = append(asked, brief)
		return review.Queued{}, fail
	}
	s.Collect()
	ended(t, s, idle)
	ids, err := s.store.data.Briefs()
	if err != nil || len(ids) != 1 || !slices.Equal(asked, ids) {
		t.Fatalf("the queue was asked of %q, want the open brief once", asked)
	}
	s.collecting.redo()
	ended(t, s, idle)
	if len(asked) != 1 {
		t.Errorf("the work after an act asked the queue again, %q", asked)
	}

	fail = errors.New("the log cannot be read")
	<-h.asked
	s.Collect()
	ended(t, s, idle)
	fail = nil
	s.collecting.redo()
	ended(t, s, idle)
	s.collecting.redo()
	ended(t, s, idle)
	if len(asked) != 3 {
		t.Errorf("after a queueing that failed the queue was asked %d times in all, want 3: once more, then never", len(asked))
	}
}

// Whatever the queueing moved, a data story, a story that can wait or
// one back to Rejected, Today is told the stories changed, so it shows
// at once. Nothing moved tells nothing.
func TestQueueingTellsTodayWhatMoved(t *testing.T) {
	for _, c := range []struct {
		name string
		q    review.Queued
		want int
	}{
		{"a data story", review.Queued{Numbers: "pancake"}, 1},
		{"a story that can wait", review.Queued{Waits: []string{"roadmap"}}, 1},
		{"a hack the brief had no room for", review.Queued{Hacks: []string{"panoptic"}}, 1},
		{"one back to Rejected", review.Queued{Out: []string{"plan"}}, 1},
		{"nothing", review.Queued{}, 0},
	} {
		s, _, _, _ := collectingWith(t, nil)
		err := s.store.data.Update(func(d *istore.Data) error {
			d.Collected = &istore.CollectionEnd{Queue: true}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		s.collecting.queue = func(string) (review.Queued, error) { return c.q, nil }
		told := 0
		s.collecting.changed = func() { told++ }
		s.collecting.autoQueue("brief")
		if told != c.want {
			t.Errorf("%s: Today was told %d times, want %d", c.name, told, c.want)
		}
	}
}

// A run puts the time and the units of each step it went through over
// those of the run before. A step it timed and counted nothing for loses
// the old count, since the count no longer goes with the time, and a
// step it did not go through keeps both, like the reading after an act
// on Today.
func TestKeepEndPutsEachStepsTimeWithItsUnits(t *testing.T) {
	var c collecting
	end := CollectionEnd{
		Took:  istore.Took{stepRead: 9000, "group": 6000, "judge": 91000},
		Units: istore.Units{stepRead: 40, "judge": 65},
	}
	c.keepEnd(&end, istore.Took{"group": 5000, "judge": 3000, "draft": 70000}, istore.Units{"draft": 2})
	wantTook := istore.Took{stepRead: 9000, "group": 5000, "judge": 3000, "draft": 70000}
	wantUnits := istore.Units{stepRead: 40, "draft": 2}
	if !maps.Equal(end.Took, wantTook) || !maps.Equal(end.Units, wantUnits) {
		t.Errorf("kept took %v and units %v, want %v and %v", end.Took, end.Units, wantTook, wantUnits)
	}
}

// pointsOf is an embedding model that gives every text the same point,
// and counts the texts it was asked about.
type pointsOf struct {
	mu    sync.Mutex
	asked int
}

func (p *pointsOf) embed(_ context.Context, texts []string) ([][]float32, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked += len(texts)
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{1, 0}
	}
	return out, nil
}

// slowAndFast is two feeds: the one whose address ends in /slow answers
// only once let, the other at once.
type slowAndFast struct{ let chan struct{} }

func (r slowAndFast) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	id := "feed:fast"
	if strings.HasSuffix(req.Source.Address, "/slow") {
		select {
		case <-r.let:
		case <-ctx.Done():
			return sources.Result{}, ctx.Err()
		}
		id = "feed:slow"
	}
	return sources.Result{Items: []istore.Item{{ID: id, Title: "A post from " + id, At: req.Since}}}, nil
}

// A collection asks the embedding model about each source's new items
// while the other sources are still read, on one start of the model,
// stopped once they are answered, and grouping then asks it nothing
// more. Collect says Grouping while the last of them are answered,
// since that wait was grouping's, issue 191.
func TestTheEmbeddingModelIsAskedWhileTheSourcesAreRead(t *testing.T) {
	slow := slowAndFast{let: make(chan struct{})}
	s, _, _, idle := collectingWith(t, slow)
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources, &istore.Source{ID: d.NewID(), Kind: istore.KindFeed, Address: "https://example.org/slow", State: istore.Active})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	grouped := make(chan struct{}, 1)
	told := s.collecting.told
	s.collecting.told = func(c Collecting) {
		told(c)
		if c.Running && c.Stage == stories.StageGroup {
			select {
			case grouped <- struct{}{}:
			default:
			}
		}
	}
	ahead, grouping := &pointsOf{}, &pointsOf{}
	asking, answer := make(chan int, 16), make(chan struct{})
	starts, stops := 0, 0
	s.collecting.editor = func() *stories.Editor {
		return &stories.Editor{Store: s.store.data, Embed: grouping.embed, Embedder: "qwen3",
			Hold: func(context.Context) (stories.Embed, func(), error) {
				starts++
				return func(ctx context.Context, texts []string) ([][]float32, error) {
					asking <- len(texts)
					<-answer
					return ahead.embed(ctx, texts)
				}, func() { stops++ }, nil
			}}
	}
	s.Collect()
	// The fast feed's item is asked about while the slow feed still reads.
	<-asking
	close(slow.let)
	// The reading is done, and the model has not answered: Collect says
	// Grouping while it waits.
	<-grouped
	close(answer)
	ended(t, s, idle)
	if ahead.asked == 0 || grouping.asked != 0 {
		t.Errorf("asked %d texts while reading and %d while grouping, want them all while reading", ahead.asked, grouping.asked)
	}
	if starts != 1 || stops != 1 {
		t.Errorf("the model started %d times and stopped %d, want once each", starts, stops)
	}
}

// Quit in the middle of a Collect keeps what the sources read before
// it: the collection writes its items once a round is read, issue 230,
// so Quit waits for the stop to write them, and not for a source still
// reading.
func TestQuitDuringACollectKeepsWhatWasRead(t *testing.T) {
	fast := make(chan struct{})
	slow := make(chan struct{})
	s, _, _, _ := collectingWith(t, readFunc(func(ctx context.Context, req sources.Request) (sources.Result, error) {
		if req.Source.Address == "https://example.org/slow" {
			close(slow)
			<-ctx.Done()
			return sources.Result{}, ctx.Err()
		}
		defer close(fast)
		return sources.Result{Cursor: "c", Items: []istore.Item{{ID: "feed:1", Title: "A post", URL: "https://example.org/1", At: req.Since}}}, nil
	}))
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources, &istore.Source{ID: d.NewID(), Kind: istore.KindFeed, Address: "https://example.org/slow", State: istore.Active})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.collecting.collector.Parallel = 2
	s.Collect()
	<-fast
	<-slow
	s.closeDown()
	ids, err := s.store.data.Briefs()
	if err != nil || len(ids) == 0 {
		t.Fatalf("no brief, %v", err)
	}
	b, err := s.store.data.Brief(ids[len(ids)-1])
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Items) != 1 || b.Items[0].ID != "feed:1" {
		t.Errorf("after Quit the brief holds %+v, want the post read before it", b.Items)
	}
	s.store.data.Read(func(d *istore.Data) {
		if d.Sources[0].Cursor != "c" || d.Sources[1].Cursor != "" {
			t.Errorf("the cursors are %q and %q, want c for the source read and none for the one cut short", d.Sources[0].Cursor, d.Sources[1].Cursor)
		}
	})
	s.collecting.runs.Wait()
}

// readFunc is a reader made of a function.
type readFunc func(ctx context.Context, req sources.Request) (sources.Result, error)

func (f readFunc) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	return f(ctx, req)
}

// answer is a source that gives nothing but its error.
type answer struct{ err error }

func (a answer) Read(context.Context, sources.Request) (sources.Result, error) {
	return sources.Result{}, a.err
}

// Bookmarks that could not be read are told while the collection runs,
// with why, and whether the read failed or waits for Tim, so Today says
// it where Collect was pressed. Which reason is told is the table of
// kinds' to say, see TestOnlyPicksThatWereNotReadAreTold in
// internal/collect.
func TestBookmarksThatWereNotReadAreTold(t *testing.T) {
	const again = "Press Connect on X account in Settings once more"
	for name, c := range map[string]struct {
		err  error
		want *UnreadPicks
	}{
		"to be connected again": {sources.NotAsked(again), &UnreadPicks{Why: "Your bookmarks on X were not read. " + again}},
		"signed out":            {errors.New("X did not take the sign-in"), &UnreadPicks{Why: "Your bookmarks on X were not read. X did not take the sign-in", Failed: true}},
		"read":                  {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			s, heard, mu, idle := collectingWith(t, answer{errors.New("the feed is gone")})
			kind := collect.Readers(nil)[istore.KindBookmarks]
			kind.Reader, kind.Paid = answer{c.err}, ""
			s.collecting.collector.Kinds[istore.KindBookmarks] = kind
			err := s.store.data.Update(func(d *istore.Data) error {
				d.Sources = append(d.Sources, &istore.Source{ID: d.NewID(), Kind: istore.KindBookmarks, Address: xsource.BookmarksPage, State: istore.Active})
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			s.Collect()
			end := <-idle
			if end.Last.Sources != 2 || end.Last.Failed == 0 {
				t.Fatalf("the collection ended as %+v, want both sources read and the feed failed", end.Last)
			}
			mu.Lock()
			defer mu.Unlock()
			var got *UnreadPicks
			for _, st := range *heard {
				if st.Picks != nil {
					got = st.Picks
				}
			}
			if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
				t.Errorf("the window was told %+v, want %+v", got, c.want)
			}
		})
	}
}

// bookmarkedPost is the two posts, the rollup's one Tim bookmarked.
type bookmarkedPost struct{ twoPosts }

func (p bookmarkedPost) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	res, err := p.twoPosts.Read(ctx, req)
	res.Items[1].Bookmarked = true
	return res, err
}

// A story with a post Tim bookmarked on X is in the brief before the
// judge is asked anything, and Today is told it, since the bookmark is
// his pick and needs no judgement: on his Mac it came a minute and three
// quarters after the sources were read, his words of 22 December 2026.
// Stopped while it judges, the Collect leaves it there.
func TestABookmarkedStoryIsInTheBriefBeforeTheJudgeStarts(t *testing.T) {
	s, idle, told := todayWith(t)
	s.collecting.collector.Kinds[istore.KindFeed] = collect.Kind{Reader: bookmarkedPost{}}
	s.collecting.picks = s.bookmarked
	var once sync.Once
	var before []review.Today
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"score"`) {
			once.Do(func() {
				before = told()
				s.StopCollecting()
			})
			return "", context.Canceled
		}
		return standInModel(ctx, a)
	}
	s.Collect()
	if end := ended(t, s, idle); end.Last == nil || !end.Last.Stopped {
		t.Fatalf("ended %+v, want stopped while it judged", end.Last)
	}
	// By its post, since its drafts, written beside, give it a headline.
	b, err := s.store.data.Brief(mustToday(t, s).Brief)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return slices.Contains(st.Items, "feed:2") })
	if i < 0 {
		t.Fatalf("the bookmarked post is in no story of %+v", b.Stories)
	}
	rollup := func(td review.Today) bool { return len(td.InBrief) == 1 && td.InBrief[0].ID == b.Stories[i].ID }
	if len(before) == 0 || !rollup(before[len(before)-1]) {
		t.Errorf("as the judge started Today was told %+v, want the bookmarked story in the brief", before)
	}
	if now := mustToday(t, s); !rollup(now) {
		t.Errorf("the stopped Collect left %+v in the brief", now.InBrief)
	}
}
