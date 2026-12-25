package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/engine/trace/tracetest"
	"ethertimes/internal/discover"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// timesOf reads the timings beside the log at path: the lines as they were
// written, and the runs in them as trees, a span a line, its name indented
// under the one it is part of, in the order they began, with the ask it is
// and how it ended unless it is done.
//
// On the real disk: lumberjack wrote them and knows only the disk.
func timesOf(t *testing.T, path string) (raw []byte, trees string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), "timings.log"))
	if err != nil {
		t.Fatal(err)
	}
	type line struct{ Span, In, Of, Name, Ask, End string }
	var all []line
	for scan := bufio.NewScanner(bytes.NewReader(raw)); scan.Scan(); {
		var l line
		if err := json.Unmarshal(scan.Bytes(), &l); err != nil {
			t.Fatalf("a line of the timings is not whole JSON: %v\n%s", err, scan.Text())
		}
		all = append(all, l)
	}
	began := func(l line) int64 {
		n, err := strconv.ParseInt(l.Span, 36, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	slices.SortFunc(all, func(a, b line) int { return int(began(a) - began(b)) })
	var w strings.Builder
	var under func(in, indent string)
	under = func(in, indent string) {
		for _, l := range all {
			if l.In != in {
				continue
			}
			w.WriteString(indent + l.Name)
			if l.Ask != "" {
				w.WriteString(": " + l.Ask)
			}
			if l.End != "done" {
				w.WriteString(", " + l.End)
			}
			w.WriteString("\n")
			under(l.Span, indent+"  ")
		}
	}
	under("", "")
	return raw, w.String()
}

// A Collect and the research of the story taken in after it are told step
// by step, every ask of the language model under the work it was for, and
// no word of an item, a story or an address gets into the file.
//
// On the real disk: lumberjack writes the timings and knows only the disk.
func TestEveryRunIsTimedInItsSteps(t *testing.T) {
	path, _ := testLog(t)
	press := "a7"
	theLog.act.Store(&press)
	s, idle, _ := todayWith(t)
	s.pages = func(context.Context, string) (istore.Linked, error) {
		return istore.Linked{Title: "Devnet", Text: "The devnet of the next fork goes live on Tuesday with every client team."}, nil
	}
	collected(t, s, idle)
	raw, got := timesOf(t, path)
	want := `collect
  read the sources
    read the briefs before
    read a source
    save what was read
    save what was read
  finish asking the embedding model
  work on the stories
    group
    take in the bookmarked
    judge
      judge a story
        ask: the judgement of a story
      judge a story
        ask: the judgement of a story
    draft
    mark what can wait
    queue and take in
research
  read the earlier briefs
  read the numbers
  a turn
    read a page
    note a page
      ask: the notes of a page
      ask: why the story happened
    ask: the plan of the next pages
  search for an open question
  join the facts
  draft
    write the drafts
      ask: the drafts of a story
      ask: the drafts of a story
      ask: the drafts of a story
      ask: the drafts of a story
    check the facts
      ask: the fact check
`
	if got != want {
		t.Errorf("the timings are\n%s\nwant\n%s", got, want)
	}
	for _, said := range []string{"Devnet", "devnet", "Rollup", "example.org", "client team", "http"} {
		if bytes.Contains(raw, []byte(said)) {
			t.Errorf("the timings hold %q, a word of an item, a story or an address", said)
		}
	}
	// What is part of none says which build it was and which press began it.
	for line := range bytes.Lines(raw) {
		whole := !bytes.Contains(line, []byte(`"in":`))
		if whole != bytes.Contains(line, []byte(`"build":"`+runningVersion()+`"`)) {
			t.Errorf("a run says its build and no step does, not so in %s", line)
		}
		if bytes.Contains(line, []byte(`"name":"collect"`)) && !bytes.Contains(line, []byte(`"act":"a7"`)) {
			t.Errorf("the Collect does not say the press that began it: %s", line)
		}
	}
}

// Write stopped by hand answers without an error, and its line still says
// it was stopped, as each step of it does. A polish with no card to polish
// failed.
//
// On the real disk: lumberjack writes the timings and knows only the disk.
func TestAStoppedWriteIsTimedAsStopped(t *testing.T) {
	path, _ := testLog(t)
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	if _, err := theLog.remove(); err != nil {
		t.Fatal(err)
	}
	story := mustToday(t, s).LeftOut[0].ID
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if err := s.StopStory(story); err != nil {
			t.Error(err)
		}
		return "", ctx.Err()
	}
	if _, err := s.Redraft(story, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Polish(story); err == nil {
		t.Fatal("a story with no card was polished")
	}
	want := `write, stopped
  write the drafts, stopped
    ask: the drafts of a story, stopped
polish, failed
`
	if _, got := timesOf(t, path); got != want {
		t.Errorf("the timings are\n%s\nwant\n%s", got, want)
	}
}

// Find sources says how it ended: found, stopped by hand, or failed.
//
// On the real disk: lumberjack writes the timings and knows only the disk.
func TestFindSourcesIsTimedToHowItEnded(t *testing.T) {
	path, _ := testLog(t)
	fails := findingFunc(func(context.Context) error { return errors.New("https://example.org/feed did not answer") })
	s, idle := findingWith(t, fails)
	s.FindSources()
	over(t, s, idle)
	s.finding.finder = findingFunc(func(context.Context) error { panic("no such place") })
	s.FindSources()
	over(t, s, idle)
	s.finding.finder = findingFunc(func(context.Context) error { s.StopFinding(); return nil })
	s.FindSources()
	over(t, s, idle)
	s.finding.finder = findingFunc(func(context.Context) error { return nil })
	s.FindSources()
	over(t, s, idle)
	raw, got := timesOf(t, path)
	if want := "find sources, failed\nfind sources, failed\nfind sources, stopped\nfind sources\n"; got != want {
		t.Errorf("the timings are\n%s\nwant\n%s", got, want)
	}
	if bytes.Contains(raw, []byte("example.org")) {
		t.Errorf("the timings say why it failed, which only the app's log may: %s", raw)
	}
}

// findingFunc is a finder that finds nothing and ends as it says.
type findingFunc func(ctx context.Context) error

func (f findingFunc) Find(ctx context.Context, _ func(discover.Progress)) (discover.Result, error) {
	return discover.Result{}, f(ctx)
}

// A research that finds the turn taken says how long it stood in line and
// at which place, and one that gets it at once waited for nothing.
func TestAWaitInLineIsTimed(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, spans := tracetest.On(context.Background(), time.Now) //nolint:forbidigo // synctest bubble
		var tr turn
		give, err := tr.take(ctx, func(int) {})
		if err != nil {
			t.Fatal(err)
		}
		waits := func(ctx context.Context) func() {
			done := make(chan struct{})
			go func() {
				defer close(done)
				if give, err := tr.take(ctx, func(int) {}); err == nil {
					give()
				}
			}()
			synctest.Wait()
			return func() { <-done }
		}
		first := waits(ctx)
		cut, stop := context.WithCancel(ctx)
		second := waits(cut)
		time.Sleep(40 * time.Second) //nolint:forbidigo // synctest bubble
		stop()
		second()
		time.Sleep(20 * time.Second) //nolint:forbidigo // synctest bubble
		give()
		first()
		if got, want := spans.Tree(), "wait in line 1m0s place=1\nwait in line 40s stopped place=2\n"; got != want {
			t.Errorf("the spans are\n%s\nwant\n%s", got, want)
		}
	})
}

// The timings are a file of their own beside the log, which Settings
// counts and removes with it and a report takes along. Each line is what
// the page over them reads.
//
// On the real disk: lumberjack writes the timings and knows only the disk.
func TestTheTimingsAreAFileOfTheirOwn(t *testing.T) {
	path, _ := testLog(t)
	began := time.Date(2026, 12, 25, 19, 25, 1, 100_000_000, time.UTC)
	theLog.took(trace.Ended{ID: "2f", In: "2e", Run: "1", Name: "ask", Began: began, Took: 6412 * time.Millisecond, Outcome: trace.Failed,
		Fields: []trace.Field{trace.Word("ask", "the notes of a page"), trace.Int("try", 2), trace.Yes("fits", false)}})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the log has a line of the timings: %v", err)
	}
	raw, _ := timesOf(t, path)
	want := `{"time":"2026-12-25T19:25:07.512Z","run":"` + theLog.run + `","span":"2f","in":"2e","of":"1","name":"ask","began":"2026-12-25T19:25:01.100Z","ms":6412,"end":"failed","ask":"the notes of a page","try":2,"fits":false}` + "\n"
	if string(raw) != want {
		t.Errorf("the line is\n%s\nwant\n%s", raw, want)
	}
	beside := filepath.Join(filepath.Dir(path), "timings.log")
	if !slices.Contains(theLog.files(), beside) {
		t.Errorf("a report takes %v, not the timings", theLog.files())
	}
	if _, err := theLog.remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(beside); !os.IsNotExist(err) {
		t.Errorf("the timings are still there after the log was removed: %v", err)
	}
}

// BenchmarkTook is what one span costs the app: heard, written as a line
// and put in the file.
//
// On the real disk: that is most of what it costs.
func BenchmarkTook(b *testing.B) {
	l := &appLog{run: "9f3a01", grew: make(chan struct{}, 1)}
	l.open(filepath.Join(b.TempDir(), "app.log"))
	b.Cleanup(l.close)
	ctx := trace.NewRecorder(func() time.Time { return testNow }, l.took).On(context.Background())
	run, _ := trace.Start(ctx, "collect")
	b.ReportAllocs()
	for b.Loop() {
		_, s := trace.Start(run, "ask", trace.Word("ask", "the drafts of a story"), trace.Word("prompt", "ccb27887"), trace.Int("try", 1))
		s.End(nil)
	}
}
