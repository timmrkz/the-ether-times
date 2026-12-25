package trace_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/engine/trace/tracetest"
)

// steps is a clock that moves only as the test moves it.
type steps struct{ at time.Time }

func (c *steps) now() time.Time       { return c.at }
func (c *steps) pass(d time.Duration) { c.at = c.at.Add(d) }

// A run is put together from its spans alone: each says what it is part of
// and which run it belongs to, how long it took and how it ended.
func TestSpansTellWhereARunsTimeWent(t *testing.T) {
	t.Parallel()
	clock := &steps{at: time.Date(2026, 12, 25, 19, 25, 0, 0, time.UTC)}
	ctx, spans := tracetest.On(context.Background(), clock.now)

	run, collect := trace.Start(ctx, "collect", trace.Word("act", "a41"))
	reading, read := trace.Start(run, "read the sources")
	clock.pass(2 * time.Second)
	trace.Took(reading, "reading of one", clock.at.Add(-time.Second), time.Second, trace.Int("source", int64(7)))
	read.Know(trace.Int("found", 12))
	read.End(errors.New("the network went"))
	read.End(nil)
	clock.pass(time.Second)
	collect.End(nil)
	_, other := trace.Start(ctx, "write")
	other.End(nil)

	want := `collect 3s act=a41
  read the sources 2s failed found=12
    reading of one 1s source=7
write
`
	if got := spans.Tree(); got != want {
		t.Errorf("the spans are\n%s\nwant\n%s", got, want)
	}
	all := spans.All()
	if all[0].Run != all[0].ID || all[1].Run != all[0].ID || all[2].Run != all[0].ID || all[3].Run != all[3].ID {
		t.Errorf("the runs are %q %q %q %q, want the first of each", all[0].Run, all[1].Run, all[2].Run, all[3].Run)
	}
	if !all[1].Began.Equal(time.Date(2026, 12, 25, 19, 25, 0, 0, time.UTC)) {
		t.Errorf("the reading began at %v", all[1].Began)
	}
}

// Work called off is no failure. The context it was started on says so,
// whatever error it came back with. A part given up on by itself, like a
// source that hangs, is a failure of that part.
func TestWorkCalledOffIsStoppedNotFailed(t *testing.T) {
	t.Parallel()
	ctx, spans := tracetest.On(context.Background(), (&steps{}).now)
	run, stop := context.WithCancelCause(ctx)
	inner, whole := trace.Start(run, "research")
	_, part := trace.Start(inner, "read a page")
	stop(errors.New("the taking in was undone"))
	part.End(errors.New("the page did not answer"))
	whole.End(context.Cause(run))
	_, hung := trace.Start(ctx, "read a source")
	hung.End(context.DeadlineExceeded)
	want := "research stopped\n  read a page stopped\nread a source failed\n"
	if got := spans.Tree(); got != want {
		t.Errorf("the spans are\n%s\nwant\n%s", got, want)
	}
}

// Code that is timed runs the same where nothing hears of it.
func TestNothingIsTimedWithNoRecorder(t *testing.T) {
	t.Parallel()
	var none *trace.Recorder
	ctx, s := trace.Start(none.On(context.Background()), "collect")
	s.Know(trace.Yes("again", true))
	trace.Took(ctx, "read", time.Time{}, time.Second)
	s.End(nil)
	if s != nil || trace.ID(ctx) != "" {
		t.Errorf("a span %v with ID %q on a context with no recorder", s, trace.ID(ctx))
	}
}

// Pages are noted and stories judged side by side, each on a goroutine of
// its own, under one span.
func TestSpansSideBySideEachKeepTheirOwn(t *testing.T) {
	t.Parallel()
	ctx, spans := tracetest.On(context.Background(), (&steps{}).now)
	run, whole := trace.Start(ctx, "judge")
	var all sync.WaitGroup
	for i := range 50 {
		all.Go(func() {
			one, s := trace.Start(run, "story", trace.Int("n", i))
			_, ask := trace.Start(one, "ask", trace.Int("n", i))
			whole.Know(trace.Int("heard", i))
			ask.End(nil)
			s.End(nil)
		})
	}
	all.Wait()
	whole.End(nil)
	got := spans.All()
	if len(got) != 101 {
		t.Fatalf("%d spans, want 101", len(got))
	}
	of := map[string]trace.Ended{}
	for _, e := range got {
		of[e.ID] = e
	}
	if len(of) != 101 || len(got[0].Fields) != 50 {
		t.Fatalf("%d IDs and %d fields of the whole, want 101 and 50", len(of), len(got[0].Fields))
	}
	for _, e := range got {
		if e.Name == "ask" && (of[e.In].Name != "story" || of[e.In].Fields[0] != e.Fields[0]) {
			t.Errorf("ask %v is part of %v", e, of[e.In])
		}
	}
}

func BenchmarkSpan(b *testing.B) {
	ctx := trace.NewRecorder(func() time.Time { return time.Time{} }, func(trace.Ended) {}).On(context.Background())
	run, _ := trace.Start(ctx, "collect")
	b.ReportAllocs()
	for b.Loop() {
		_, s := trace.Start(run, "ask", trace.Word("ask", "the drafts of a story"))
		s.End(nil)
	}
}
