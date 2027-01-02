package main

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/engine"
	"ethertimes/engine/trace"
	"ethertimes/internal/stories"
	"ethertimes/internal/timings"
)

// noTime is a clock for runs whose times nobody reads.
func noTime() time.Time { return time.Time{} }

// jobNames are the names of the jobs working.go lists.
//
// On the real disk: what is read is the app's own source.
func jobNames(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "working.go", nil, 0)
	if err != nil {
		t.Fatalf("reading working.go: %v", err)
	}
	var names []string
	ast.Inspect(file, func(n ast.Node) bool {
		made, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if kind, ok := made.Type.(*ast.Ident); !ok || kind.Name != "job" {
			return true
		}
		name, err := strconv.Unquote(made.Elts[0].(*ast.BasicLit).Value)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
		return true
	})
	if len(names) == 0 {
		t.Fatal("working.go lists no job")
	}
	return names
}

// The app never works unseen, the user's hard rule of 29 December 2026: a
// run has its words on the screen, or this fails. The runs the engine and
// the opening start by themselves, which are no job, are named here.
//
// On the real disk: what is read is the interface's own source.
func TestEveryRunIsSaidOnTheScreen(t *testing.T) {
	const path = "../../frontend/src/lib/working.ts"
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var said []string
	for _, m := range regexp.MustCompile(`(?m)^  (?:"([^"]+)"|([a-z]+)): \{ page: "[a-z]+", says: "[^"]+", why: "[^"]+"(?:, stop: "[a-z]+")? \},$`).FindAllStringSubmatch(string(body), -1) {
		said = append(said, m[1]+m[2])
	}
	runs := append(jobNames(t), "load the language model", "load the speech model", "open the app", "ask")
	for _, name := range runs {
		if !slices.Contains(said, name) {
			t.Errorf("the app works on %q and runsSaid in %s has no words for it, so nobody sees what it is", name, path)
		}
	}
	for _, name := range said {
		if !slices.Contains(runs, name) {
			t.Errorf("%s has words for %q, which is no run", path, name)
		}
	}
}

// Why a story is researched is said for each way its research begins. After a
// Relaunch it was not: Go said "again" and the window knew "relaunch".
//
// On the real disk: what is read is the interface's own source.
func TestWhyAStoryIsResearchedIsSaid(t *testing.T) {
	const path = "../../frontend/src/lib/working.ts"
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	_, why, found := strings.Cut(string(body), "const researchedBy")
	why, _, ended := strings.Cut(why, "};")
	if !found || !ended {
		t.Fatalf("%s has no researchedBy", path)
	}
	for _, as := range []workAs{{research: true}, {taken: true}, {taken: true, byApp: true}, {taken: true, byApp: true, bookmarked: true}, {taken: true, byApp: true, grown: true}, {resumed: true}} {
		if !regexp.MustCompile(`(?m)^  "?` + as.by() + `"?: "`).MatchString(why) {
			t.Errorf("researchedBy in %s has no words for %q", path, as.by())
		}
	}
}

// The window is told what the app works on as each run begins and ends,
// the story it is on too, and never of a step.
func TestTheWindowIsToldWhatTheAppWorksOn(t *testing.T) {
	t.Parallel()
	var a atWork
	var told [][]string
	a.tell(func(works Works) {
		names := []string{}
		for _, w := range works.Now {
			names = append(names, w.Name+w.Story)
		}
		told = append(told, names)
	})
	ctx := trace.NewRecorder(noTime, a.heard).On(context.Background())
	find, finding := trace.Start(ctx, "find sources")
	_, step := trace.Start(find, "read a page")
	_, research := trace.Start(ctx, "research", trace.Word("story", " s1"), trace.Word("by", "a press"))
	step.End(nil)
	finding.End(nil)
	research.End(errors.New("no answer"))
	want := [][]string{{"find sources"}, {"find sources", "research s1"}, {"research s1"}, {}}
	if !slices.EqualFunc(told, want, slices.Equal[[]string]) {
		t.Errorf("the window was told %q, want %q", told, want)
	}
	if now := a.now().Now; now == nil || len(now) != 0 {
		t.Errorf("at rest the app works on %#v, want an empty list and no null", now)
	}
	var before []string
	for _, w := range a.now().Before {
		before = append(before, w.Name+w.Story+" "+string(w.Outcome))
	}
	if want := []string{"research s1 failed", "find sources done"}; !slices.Equal(before, want) {
		t.Errorf("the app says it worked on %q, want %q", before, want)
	}
}

// A research behind others says how long it worked, not since when it stood
// in line, while it runs and once it ended.
func TestAWaitInLineIsNoWork(t *testing.T) {
	t.Parallel()
	var a atWork
	began := time.Date(2026, 12, 29, 17, 0, 0, 0, time.UTC)
	now := began
	ctx := trace.NewRecorder(func() time.Time { return now }, a.heard).On(context.Background())
	at, run := trace.Start(ctx, "research", trace.Word("story", "s1"), trace.Word("by", "app"))
	_, line := trace.Start(at, inLine)
	now = began.Add(26 * time.Minute)
	line.End(nil)
	if got := a.now().Now; len(got) != 1 || !got[0].Began.Equal(now) || got[0].By != "app" {
		t.Errorf("as its turn comes the research is %+v, want it begun at %s by the app", got, now)
	}
	now = began.Add(30 * time.Minute)
	run.End(nil)
	if got := a.now().Before; len(got) != 1 || got[0].Took != (4*time.Minute).Milliseconds() {
		t.Errorf("the research that ended is %+v, want 4 minutes of work", got)
	}
}

// How long the work usually takes is the window's from before the first run
// of this start, and each run that is done counts from then on, without its
// wait in line. One that failed says nothing.
func TestTheWindowIsToldHowLongTheWorkUsuallyTakes(t *testing.T) {
	t.Parallel()
	var a atWork
	var told map[string]int64
	a.tell(func(w Works) { told = w.Usual })
	now := time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC)
	ctx := trace.NewRecorder(func() time.Time { return now }, a.heard).On(context.Background())
	ran := func(took time.Duration, err error) {
		at, run := trace.Start(ctx, "research")
		_, line := trace.Start(at, inLine)
		now = now.Add(20 * time.Minute)
		line.End(nil)
		now = now.Add(took)
		run.End(err)
	}
	ran(2*time.Minute, nil)
	ran(9*time.Minute, errors.New("no answer"))
	if want := (2 * time.Minute).Milliseconds(); told["research"] != want {
		t.Errorf("after a research of 2 minutes one is said to take %d ms, want %d", told["research"], want)
	}
	var before timings.Usual
	before.Took("research", 4*time.Minute)
	before.Took("research", 5*time.Minute)
	before.Took("find sources", time.Minute)
	a.learns(before)
	if want := map[string]int64{"research": 240_000, "find sources": 60_000}; !maps.Equal(told, want) {
		t.Errorf("with the runs of before the window was told %v, want %v", told, want)
	}
}

// What the app worked on before is kept by its name, so a morning of
// research leaves the one Collect before it.
func TestManyRunsOfOneKindLeaveTheOthers(t *testing.T) {
	t.Parallel()
	var a atWork
	ctx := trace.NewRecorder(noTime, a.heard).On(context.Background())
	for _, name := range append([]string{"collect"}, slices.Repeat([]string{"research"}, 3*worksKept)...) {
		_, run := trace.Start(ctx, name)
		run.End(nil)
	}
	before := a.now().Before
	if len(before) != worksKept+1 || before[worksKept].Name != "collect" {
		t.Errorf("after a Collect and %d researches %+v is kept, want %d researches and the Collect", 3*worksKept, before, worksKept)
	}
}

// Runs begin and end on many goroutines at once. The last the window is
// told is that nothing runs, or work long over would show for good.
func TestWorkThatEndedNeverStaysOnTheScreen(t *testing.T) {
	t.Parallel()
	var a atWork
	var last []Working
	a.tell(func(works Works) { last = works.Now })
	ctx := trace.NewRecorder(noTime, a.heard).On(context.Background())
	var all sync.WaitGroup
	for range 50 {
		all.Go(func() {
			_, run := trace.Start(ctx, "research")
			a.now()
			run.End(nil)
		})
	}
	all.Wait()
	if len(last) != 0 {
		t.Errorf("the window was last told that %d runs work, and none does", len(last))
	}
}

// An ask of the language model that belongs to no run is one itself, and
// one within a run is a step of it.
//
// Not parallel: it reads what the whole program works on.
func TestTheLanguageModelNeverWorksUnseen(t *testing.T) {
	var seen []string
	model := asksTimed(func(context.Context, stories.Ask) (string, engine.Answer, error) {
		for _, w := range theWork.now().Now {
			seen = append(seen, w.Name)
		}
		return "", engine.Answer{}, nil
	})
	if _, err := model(t.Context(), stories.Ask{Name: "a test"}); err != nil {
		t.Fatal(err)
	}
	ctx, run := startTimed(t.Context(), jobCollect, false)
	if _, err := model(ctx, stories.Ask{Name: "a test"}); err != nil {
		t.Fatal(err)
	}
	run.End(nil)
	if want := []string{"ask", "collect"}; !slices.Equal(seen, want) {
		t.Errorf("while the model answered the app said it works on %q, want %q", seen, want)
	}
}
