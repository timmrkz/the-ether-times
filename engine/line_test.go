package engine

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/engine/trace/tracetest"
)

// lineState is how many asks answer and wait, and the channel told
// when that changes.
func lineState(l *askLine) (held, waiting int, changed <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.asking), len(l.waiting), l.news.WaitLocked()
}

// has says whether the ask t has its slot.
func has(t *askTurn) bool {
	select {
	case <-t.granted:
		return true
	default:
		return false
	}
}

// joined puts an ask in the line, one whose time nobody keeps.
func joined(l *askLine, behind bool, slots int) *askTurn {
	t, _ := l.join("", behind, slots)
	return t
}

// freed gives back the slot of the ask that had one the longest.
func freed(l *askLine) { l.leave(l.asking[0]) }

// On 21 December 2026 two runs of research held both slots and each ask
// of a Collect's judging waited for one of theirs to end, issue 393. Now
// an ask of a run Tim waits on takes the next slot that frees, and the
// slot after it too: research waits until the run is over.
func TestJudgingGoesBeforeResearch(t *testing.T) {
	t.Parallel()
	m := NewMachine(nil)
	l := &m.line
	if !has(joined(l, true, 2)) || !has(joined(l, true, 2)) {
		t.Fatal("two asks of research did not both have a slot of two")
	}
	done := m.HoldBehind()
	research := joined(l, true, 2)
	judge := joined(l, false, 2)
	if has(judge) || has(research) {
		t.Fatal("an ask had a slot while both were held")
	}
	// An ask answering is never cut short: the judge waits for one.
	freed(l)
	if !has(judge) {
		t.Fatal("the judge did not have the slot research gave back")
	}
	if has(research) {
		t.Fatal("research had a slot while the judge waited")
	}
	// Between two asks of the judging the slot is not research's.
	freed(l)
	if has(research) {
		t.Fatal("research had the slot freed between two asks of the judging")
	}
	if !has(joined(l, false, 2)) {
		t.Fatal("the judging's next ask did not have the free slot")
	}
	freed(l)
	done()
	if !has(research) {
		t.Fatal("research did not go on once the judging was over")
	}
	// Done twice holds nothing back twice.
	done()
	freed(l)
	freed(l)
	if h, w, _ := lineState(l); h != 0 || w != 0 {
		t.Errorf("%d asks held and %d waiting at the end, want none", h, w)
	}
}

// With no run Tim waits on, research takes every free slot, two runs at
// once as Tim chose on 19 December 2026, and asks go in the order they
// came. A server started with one slot answers one at a time.
func TestResearchTakesEverySlotWhenNothingElseRuns(t *testing.T) {
	t.Parallel()
	l := &NewMachine(nil).line
	if !has(joined(l, true, 2)) || !has(joined(l, true, 2)) {
		t.Fatal("two asks of research did not both have a slot")
	}
	third, fourth := joined(l, true, 2), joined(l, true, 2)
	freed(l)
	if !has(third) || has(fourth) {
		t.Fatal("the slot freed did not go to the ask that came first")
	}
	freed(l)
	freed(l)
	if !has(fourth) {
		t.Fatal("the last ask had no slot once two were free")
	}
	freed(l)
	if !has(joined(l, true, 1)) || has(joined(l, false, 1)) {
		t.Fatal("a server of one slot did not answer one ask at a time")
	}
}

// An ask whose context ends while it waits leaves the line, and the ask
// behind it takes its place.
func TestAnAskThatGivesUpLeavesTheLine(t *testing.T) {
	t.Parallel()
	l := &NewMachine(nil).line
	if !has(joined(l, false, 1)) {
		t.Fatal("the first ask had no slot")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.wait(ctx, joined(l, false, 1)); !errors.Is(err, context.Canceled) {
		t.Fatalf("an ask that gave up said %v, want it cancelled", err)
	}
	next := joined(l, false, 1)
	freed(l)
	if !has(next) {
		t.Fatal("the ask behind the one that gave up had no slot")
	}
	freed(l)
	if h, w, _ := lineState(l); h != 0 || w != 0 {
		t.Errorf("%d asks held and %d waiting at the end, want none", h, w)
	}
}

// Everything the app does to the line at once, from many goroutines:
// asks of research and of the judging, runs Tim waits on starting and
// ending, asks that give up. No more asks ever answer at once than the
// server has slots, and none is left waiting.
func TestTheLineFromManyGoroutinesAtOnce(t *testing.T) {
	t.Parallel()
	m := NewMachine(nil)
	l := &m.line
	const slots = 2
	var answering, most, asked atomic.Int64
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(uint64(g), 393))
			for range 200 {
				if r.IntN(10) == 0 {
					m.HoldBehind()()
					continue
				}
				ctx, cancel := context.WithCancel(context.Background())
				if r.IntN(8) == 0 {
					cancel()
				}
				free, err := l.take(ctx, r.IntN(2) == 0, slots)
				cancel()
				if err != nil {
					continue
				}
				asked.Add(1)
				n := answering.Add(1)
				for {
					old := most.Load()
					if n <= old || most.CompareAndSwap(old, n) {
						break
					}
				}
				answering.Add(-1)
				free()
			}
		})
	}
	wg.Wait()
	if asked.Load() == 0 {
		t.Fatal("no ask had a slot")
	}
	if most.Load() > slots {
		t.Errorf("%d asks answered at once, want at most %d", most.Load(), slots)
	}
	if h, w, _ := lineState(l); h != 0 || w != 0 {
		t.Errorf("%d asks held and %d waiting at the end, want none", h, w)
	}
}

// Judging a Collect, 73 asks of 0.7 s one after another, while two runs
// of research ask for 15 s at a time, as on Tim's Mac on 21 December
// 2026: it ends at most one research ask after it would with nothing
// else running, where llama-server's own order made it wait for one
// before each of its asks.
func TestJudgingTakesAsLongAsAloneButOneAskOfResearch(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := NewMachine(nil)
		l := &m.line
		const (
			slots    = 2
			judge    = 700 * time.Millisecond
			research = 15 * time.Second
			asks     = 73
		)
		ask := func(ctx context.Context, behind bool, d time.Duration) {
			free, err := l.take(ctx, behind, slots)
			if err != nil {
				return
			}
			time.Sleep(d) //nolint:forbidigo // synctest bubble
			free()
		}
		ctx, cancel := context.WithCancel(context.Background())
		var researching sync.WaitGroup
		for range 2 {
			researching.Go(func() {
				for ctx.Err() == nil {
					ask(ctx, true, research)
				}
			})
		}
		// The Collect's work starts while research holds both slots.
		time.Sleep(time.Second) //nolint:forbidigo // synctest bubble
		started := time.Now()   //nolint:forbidigo // synctest bubble
		done := m.HoldBehind()
		for range asks {
			ask(context.Background(), false, judge)
		}
		done()
		took := time.Since(started) //nolint:forbidigo // synctest bubble
		cancel()
		researching.Wait()
		if most := asks*judge + research; took > most {
			t.Errorf("the judging took %s, want at most %s", took, most)
		}
	})
}

// An ask of research waits in the line, before the model is held, while
// a run Tim waits on is under way, and goes once the run is over.
func TestAskOfResearchWaitsWhileARunTimWaitsOnGoes(t *testing.T) {
	t.Parallel()
	var came atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		came.Add(1)
		streamed(w, `{"facts":[]}`)
	}))
	defer srv.Close()
	s := useStandIn(t)
	launch := s.machine.host.launch
	s.machine.host.launch = func(e *Engine, ctx context.Context, m LocalModel, size int) (llamaServer, error) {
		up, err := launch(e, ctx, m, size)
		up.url = srv.URL
		return up, err
	}
	s.machine.slotsOf.Store(gemma.Model, 2)
	q := Question{Messages: []Message{{Role: "user", Content: "What is new?"}}, MaxTokens: 20}
	done := s.machine.HoldBehind()
	held, waiting, changed := lineState(&s.machine.line)
	answered := make(chan error, 1)
	go func() {
		_, err := s.engine().askLocal(Behind(context.Background()), gemma, q)
		answered <- err
	}()
	// The ask is in the line once it answers or waits.
	for held+waiting == 0 {
		<-changed
		held, waiting, changed = lineState(&s.machine.line)
	}
	if waiting != 1 || came.Load() != 0 || s.started.Load() != 0 {
		t.Fatal("the ask of research went on to the model while the run went on")
	}
	done()
	if err := <-answered; err != nil {
		t.Fatal(err)
	}
	if came.Load() != 1 {
		t.Errorf("%d asks reached the model, want 1", came.Load())
	}
}

// What an ask waited for is told as its wait ends: how many asks had a slot
// before it, of which runs, and whether a run the user waits on held it
// back. Here one of research comes while a Write has the slot for 2 s, then
// a Collect's judging starts and asks three times, 90 s each, before
// research has its turn. Told as it joined, the wait of 4m32s would have
// been the Write's alone.
func TestAWaitForASlotNamesAllItWaitedFor(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := NewMachine(nil)
		ctx, spans := tracetest.On(context.Background(), time.Now) //nolint:forbidigo // synctest bubble
		run := func(name string, asks int, each time.Duration, on func(context.Context) context.Context) func() {
			var over sync.WaitGroup
			over.Go(func() {
				ctx, whole := trace.Start(ctx, name)
				defer whole.End(nil)
				for range asks {
					free, err := m.line.take(on(ctx), IsBehind(on(ctx)), 1)
					if err != nil {
						t.Error(err)
						return
					}
					time.Sleep(each) //nolint:forbidigo // synctest bubble
					free()
				}
			})
			synctest.Wait()
			return over.Wait
		}
		same := func(ctx context.Context) context.Context { return ctx }
		run("write", 1, 2*time.Second, same)
		research := run("research", 1, 10*time.Second, Behind)
		time.Sleep(time.Second) //nolint:forbidigo // synctest bubble
		done := m.HoldBehind()
		run("collect", 3, 90*time.Second, same)()
		done()
		research()
		// The next finds nobody before it, and waits for nothing.
		run("polish", 1, time.Second, same)()
		// The spans are numbered as they start: 1 the write, 2 the research,
		// 3 its wait, 4 the collect.
		want := `write 2s
research 4m42s
  wait for a slot 4m32s after=4 behind=1 4 held_back=true
collect 4m31s
  wait for a slot 1s after=1 behind=1 held_back=false
polish 1s
`
		if got := spans.Tree(); got != want {
			t.Errorf("the spans are\n%s\nwant\n%s", got, want)
		}
	})
}
