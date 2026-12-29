package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/runlog"
	"ethertimes/engine/trace"
	"ethertimes/engine/trace/tracetest"
)

// standIn replaces llama-server for a test: it counts the servers started
// and stopped and the ones running, and loads at once unless it is held.
type standIn struct {
	started, stopped atomic.Int32
	running          atomic.Int32
	// peak is the most servers ever running at once, loading included.
	peak atomic.Int32
	up   atomic.Int32
	fail atomic.Bool
	// began has a value for every server that starts loading, so a test
	// knows a load is under way rather than sleeping until it may be.
	began chan struct{}
	// holding keeps the next load loading until hold is closed or the
	// load is called off. A nil hold keeps it loading until it is called
	// off.
	holding atomic.Bool
	hold    chan struct{}
	// crash ends the server started last as a crash does, with nobody
	// stopping it.
	crash atomic.Pointer[func()]
	// machine is the test's own, whose host loads the stand-in.
	machine *Machine
	// loading is how long a load takes on the clock of a test's bubble.
	// Zero, a load only lets the others have their turn, for a test that
	// runs outside a bubble.
	loading time.Duration
}

// engine is a quiet engine on the stand-in's machine, so every engine of
// a test shares its one host, the way every job of the app does.
func (s *standIn) engine() *Engine {
	return NewEngine(runlog.New(io.Discard, false, false), s.machine)
}

// rise counts a server that starts loading, and keeps the peak.
func (s *standIn) rise() {
	n := s.up.Add(1)
	for {
		p := s.peak.Load()
		if n <= p || s.peak.CompareAndSwap(p, n) {
			return
		}
	}
}

func useStandIn(t *testing.T) *standIn {
	t.Helper()
	s := &standIn{began: make(chan struct{}, 64), machine: NewMachine(afero.NewMemMapFs())}
	s.machine.host.launch = func(_ *Engine, ctx context.Context, m LocalModel, size int) (llamaServer, error) {
		// A llama-server is in memory from the moment it starts loading.
		s.rise()
		select {
		case s.began <- struct{}{}:
		default:
		}
		if s.holding.CompareAndSwap(true, false) {
			select {
			case <-s.hold:
			case <-ctx.Done():
				s.up.Add(-1)
				return llamaServer{}, ctx.Err()
			}
		} else if s.loading > 0 {
			time.Sleep(s.loading) //nolint:forbidigo // synctest bubble
		} else {
			// Others get their turn while this one loads.
			runtime.Gosched()
		}
		if s.fail.Load() {
			s.up.Add(-1)
			return llamaServer{}, errors.New("the model would not load")
		}
		s.started.Add(1)
		s.running.Add(1)
		gone := make(chan struct{})
		ended := sync.OnceFunc(func() {
			s.running.Add(-1)
			s.up.Add(-1)
			close(gone)
		})
		s.crash.Store(&ended)
		return llamaServer{url: "http://" + m.Model + "/" + itoa(size), stop: sync.OnceFunc(func() {
			s.stopped.Add(1)
			ended()
		}), gone: gone}, nil
	}
	t.Cleanup(s.machine.StopModels)
	return s
}

var gemma = LocalModel{Model: "gemma"}

// warmKeep is a few minutes a test lets a model stay once it lets go of
// it. No test spends them, see idleInHand.
const warmKeep = 5 * time.Minute

// holdModel is hold the way Ask takes the model: it waits for one in use
// and takes the place of one that is free.
func (e *Engine) holdModel(ctx context.Context, m LocalModel, size int) (string, func(keep time.Duration), error) {
	return e.hold(ctx, m, size, false)
}

// modelReady says whether this model is loaded already, big enough for an
// ask of size, so the ask has nothing to wait for.
func (host *modelHost) modelReady(model string, size int) bool {
	host.mu.Lock()
	defer host.mu.Unlock()
	h := host.model
	if h == nil || h.model != model || h.size < size || !loaded(h) {
		return false
	}
	return h.err == nil
}

// A model loaded ahead of an ask is the one the ask uses, and the
// search lets go of it when it is done.
func TestAnAskFindsTheModelLoaded(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	host := &s.machine.host
	e := s.engine()
	ctx := context.Background()

	_, release, err := e.holdModel(ctx, gemma, 65536)
	if err != nil {
		t.Fatal(err)
	}
	release(warmKeep)
	if !host.modelReady("gemma", 32768) {
		t.Fatal("the model loaded ahead is not ready for an ask that fits it")
	}
	if host.modelReady("gemma", 131072) || host.modelReady("other", 32768) {
		t.Error("a model too small, or another one, reads as ready")
	}
	url, release, err := e.holdModel(ctx, gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	if url != "http://gemma/65536" || s.started.Load() != 1 {
		t.Errorf("the ask got %s after %d starts", url, s.started.Load())
	}
	release(0)
	if s.running.Load() != 0 {
		t.Error("the model stayed loaded after the ask")
	}
}

// The model with what a training made over it takes the place of the one
// without, and gives it back, so an ask is never answered by the other.
func TestAModelWithALayerIsAnotherModel(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	e := s.engine()
	taught := LocalModel{Model: "gemma", Learned: "/learned.gguf"}
	for i, m := range []LocalModel{gemma, taught, taught, gemma} {
		_, release, err := e.holdModel(t.Context(), m, 32768)
		if err != nil {
			t.Fatal(err)
		}
		release(warmKeep)
		if want := []int32{1, 2, 2, 3}[i]; s.started.Load() != want || s.running.Load() != 1 {
			t.Errorf("after ask %d the model was started %d times and %d run, want %d and 1", i+1, s.started.Load(), s.running.Load(), want)
		}
	}
}

// always lends the memory whatever else goes on.
func always() bool { return true }

// lendInHand is work that borrows the memory of e once its quiet, which the test
// ends, is over. It gives how the work ended.
func lendInHand(t *testing.T, e *Engine, idle *idleWait, need int64, work func(ctx context.Context) error) <-chan error {
	t.Helper()
	host := &e.host
	host.mu.Lock()
	waits := host.news.WaitLocked()
	host.mu.Unlock()
	ended := make(chan error, 1)
	go func() { ended <- e.Borrow(t.Context(), need, time.Minute, always, work) }()
	<-waits
	idle.up()
	return ended
}

// The memory is lent with no model in it, and an ask gets it back at once: it
// ends the work, waits for its end and only then loads the model.
func TestAnAskGetsTheMemoryBack(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	e, idle := s.engine(), idleInHand(s.machine)
	_, release, err := e.holdModel(t.Context(), gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	release(warmKeep)
	asked := make(chan error, 1)
	err = <-lendInHand(t, e, idle, 0, func(ctx context.Context) error {
		if s.running.Load() != 0 {
			t.Error("a model runs beside the work")
		}
		if _, _, err := e.warmModel(t.Context(), gemma, 32768); !errors.Is(err, errModelBusy) {
			t.Errorf("a warm-up took the memory: %v", err)
		}
		if ctx.Err() != nil {
			t.Error("a warm-up ended the work")
		}
		go func() {
			_, release, err := e.holdModel(t.Context(), gemma, 32768)
			if err == nil {
				release(warmKeep)
			}
			asked <- err
		}()
		<-ctx.Done()
		if s.running.Load() != 0 {
			t.Error("the ask did not wait for the end of the work")
		}
		return ctx.Err()
	})
	if !errors.Is(err, ErrGaveBack) {
		t.Errorf("the work ended with %v", err)
	}
	if err := <-asked; err != nil || s.running.Load() != 1 {
		t.Errorf("the ask: %v, %d models run", err, s.running.Load())
	}
}

// Nothing is lent while a model is in use, and an ask begins the quiet anew.
func TestTheMemoryIsLentOnlyAfterAQuiet(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	e, idle := s.engine(), idleInHand(s.machine)
	news := func() <-chan struct{} {
		e.host.mu.Lock()
		defer e.host.mu.Unlock()
		return e.host.news.WaitLocked()
	}
	_, release, err := e.holdModel(t.Context(), gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	release(warmKeep)
	begins := news()
	began, ended := make(chan struct{}), make(chan error, 1)
	go func() {
		ended <- e.Borrow(t.Context(), 0, time.Minute, always, func(context.Context) error { close(began); return nil })
	}()
	<-begins
	first := idle.last()
	_, release, err = e.holdModel(t.Context(), gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	// The minutes are over in the middle of an ask.
	first()
	select {
	case <-began:
		t.Fatal("the memory was lent in the middle of an ask")
	default:
	}
	release(warmKeep)
	for {
		anew := news()
		if idle.kept() == time.Minute {
			break
		}
		<-anew
	}
	idle.up()
	if err := <-ended; err != nil {
		t.Errorf("the work ended with %v", err)
	}
}

// While the app is at work that asks no model the memory stays with the model, and
// the quiet begins anew.
func TestTheMemoryIsLentOnlyWhereItMayBe(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	e, idle := s.engine(), idleInHand(s.machine)
	_, release, err := e.holdModel(t.Context(), gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	release(warmKeep)
	asked, ended := make(chan int32), make(chan error, 1)
	var busy atomic.Bool
	busy.Store(true)
	e.host.mu.Lock()
	begins := e.host.news.WaitLocked()
	e.host.mu.Unlock()
	go func() {
		ended <- e.Borrow(t.Context(), 0, time.Minute, func() bool {
			asked <- s.running.Load()
			return !busy.Load()
		}, func(context.Context) error { return nil })
	}()
	<-begins
	e.host.mu.Lock()
	begins = e.host.news.WaitLocked()
	e.host.mu.Unlock()
	idle.up()
	if n := <-asked; n != 1 {
		t.Errorf("it is asked with %d models running", n)
	}
	<-begins
	if n := s.running.Load(); n != 1 {
		t.Errorf("while the app is at work %d models run", n)
	}
	busy.Store(false)
	idle.up()
	<-asked
	if err := <-ended; err != nil || s.running.Load() != 0 {
		t.Errorf("then it ended with %v, and %d models run", err, s.running.Load())
	}
}

// The layer is looked up as the model is loaded and worn until the next load, so a
// new one never has two asks throw each other's model out. One the server cannot
// start with is left out, and not tried again.
func TestALayerIsWornFromOneLoadToTheNext(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	var started []string
	launch := s.machine.host.launch
	s.machine.host.launch = func(e *Engine, ctx context.Context, m LocalModel, size int) (llamaServer, error) {
		started = append(started, m.Learned)
		if m.Learned == "/torn.gguf" {
			return llamaServer{}, errors.New("the server ended")
		}
		return launch(e, ctx, m, size)
	}
	layer := "/write-1.gguf"
	s.machine.Learned = func(string) string { return layer }
	e := s.engine()
	wears := func() string {
		t.Helper()
		url, release, err := e.holdModel(t.Context(), gemma, 32768)
		if err != nil {
			t.Fatal(err)
		}
		defer release(warmKeep)
		return e.host.wears(url)
	}
	if got := wears(); got != "/write-1.gguf" {
		t.Errorf("it wears %q", got)
	}
	layer = "/torn.gguf"
	if got := wears(); got != "/write-1.gguf" || len(started) != 1 {
		t.Errorf("with a new layer it wears %q after %d starts", got, len(started))
	}
	for range 2 {
		e.host.renew(gemma.Model)
		if got := wears(); got != "" {
			t.Errorf("with a layer that cannot be read it wears %q", got)
		}
	}
	layer = "/write-3.gguf"
	e.host.renew(gemma.Model)
	if got := wears(); got != "/write-3.gguf" {
		t.Errorf("then it wears %q", got)
	}
	if want := []string{"/write-1.gguf", "/torn.gguf", "", "", "/write-3.gguf"}; !slices.Equal(started, want) {
		t.Errorf("the model was started with %q", started)
	}
}

// Work ends as it ended by itself, one too big for the memory never begins, and
// the app's end ends it.
func TestWhatEndsBorrowedMemory(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	e, idle := s.engine(), idleInHand(s.machine)
	wrong := errors.New("wrong")
	if err := <-lendInHand(t, e, idle, 0, func(context.Context) error { return wrong }); !errors.Is(err, wrong) {
		t.Errorf("work that failed: %v", err)
	}
	s.machine.free = func() int64 { return 10 }
	if err := <-lendInHand(t, e, idle, 11, func(context.Context) error { t.Error("it began"); return nil }); !errors.Is(err, ErrNoRoom) {
		t.Errorf("too little memory: %v", err)
	}
	// Then the model there stays, since the work would only cost its load.
	_, release, err := e.holdModel(t.Context(), gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	release(warmKeep)
	needs := 11 + modelNeedsWith(gemma.Model, 32768, e.Slots(gemma.Model))
	if err := <-lendInHand(t, e, idle, needs, func(context.Context) error { t.Error("it began"); return nil }); !errors.Is(err, ErrNoRoom) || s.running.Load() != 1 {
		t.Errorf("too little memory beside a model: %v, %d models run", err, s.running.Load())
	}
	closed := make(chan struct{})
	err = <-lendInHand(t, e, idle, 10, func(ctx context.Context) error {
		go func() { s.machine.CloseModels(); close(closed) }()
		<-ctx.Done()
		return ctx.Err()
	})
	if !errors.Is(err, ErrCancelled) {
		t.Errorf("the app closed: %v", err)
	}
	<-closed
	if err := e.Borrow(t.Context(), 0, time.Minute, always, func(context.Context) error { return nil }); !errors.Is(err, ErrCancelled) {
		t.Errorf("after the app closed: %v", err)
	}
}

// An ask that needs more room than the model was loaded with starts it
// again, and one model runs at a time.
func TestABiggerAskStartsTheModelAgain(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	e := s.engine()
	ctx := context.Background()
	_, release, _ := e.holdModel(ctx, gemma, 32768)
	release(warmKeep)
	url, release, err := e.holdModel(ctx, gemma, 131072)
	if err != nil {
		t.Fatal(err)
	}
	if url != "http://gemma/131072" || s.started.Load() != 2 || s.running.Load() != 1 {
		t.Errorf("%s, %d started, %d running", url, s.started.Load(), s.running.Load())
	}
	release(0)
}

// idleWait is the wait a model nobody holds is kept for, in a test's
// hand: it hears how long the wait is, and ends it with up.
type idleWait struct {
	mu   sync.Mutex
	keep time.Duration
	gone func()
}

// idleInHand puts in an idle wait on m's host that the test ends.
func idleInHand(m *Machine) *idleWait {
	w := &idleWait{}
	m.host.idle = func(keep time.Duration, gone func()) func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.keep, w.gone = keep, gone
		return func() bool { return true }
	}
	return w
}

func (w *idleWait) kept() time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.keep
}

// last is what ends the last wait begun so far.
func (w *idleWait) last() func() {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.gone
}

// up ends the last wait as its minutes would, with host.mu not held.
func (w *idleWait) up() {
	w.mu.Lock()
	gone := w.gone
	w.mu.Unlock()
	gone()
}

// A model loaded ahead and never asked for stays for warmKeep and then
// goes by itself.
func TestAWarmModelNobodyUsesGoes(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	host := &s.machine.host
	idle := idleInHand(s.machine)
	_, release, err := s.engine().holdModel(context.Background(), gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	release(warmKeep)
	if kept := idle.kept(); kept != warmKeep || s.running.Load() != 1 {
		t.Fatalf("a model nobody uses is kept for %s, and %d run until then, want %s and one", kept, s.running.Load(), warmKeep)
	}
	// The minutes are up now.
	idle.up()
	// Should it stay, the test hangs here until go test's -timeout.
	untilHost(host, func() bool { return s.running.Load() == 0 })
}

// An ask that arrives while the model is still loading waits for it
// rather than loading a second one. If the load it waited on fails, it
// loads the model itself.
func TestASearchWaitsForTheModelBeingLoaded(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	host := &s.machine.host
	// The warm-up loads until it is called off, so the ask finds it
	// loading however slow the machine.
	s.holding.Store(true)
	e := s.engine()
	warm, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, release, err := e.holdModel(warm, gemma, 65536); err == nil {
			release(warmKeep)
		}
	}()
	<-s.began
	type answer struct {
		url     string
		release func(time.Duration)
		err     error
	}
	answered := make(chan answer, 1)
	go func() {
		url, release, err := e.holdModel(context.Background(), gemma, 32768)
		answered <- answer{url, release, err}
	}()
	// The ask waits on the load before the load is called off.
	untilHost(host, func() bool { return host.model != nil && host.model.users == 2 })
	cancel()
	a := <-answered
	url, release, err := a.url, a.release, a.err
	<-done
	if err != nil {
		t.Fatalf("the ask failed with the warm-up it waited on: %v", err)
	}
	if url == "" || s.running.Load() != 1 {
		t.Errorf("%q, %d running", url, s.running.Load())
	}
	release(0)
}

// The time an ask spends on the model being loaded is told by what it
// waited for: the one that loads it, one that waits that load out, and one
// that needs another model than the one in use. A load that fails says so.
func TestTheLoadingOfAModelIsTimed(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := useStandIn(t)
		s.loading = 9 * time.Second
		e := s.engine()
		ctx, spans := tracetest.On(context.Background(), time.Now) //nolint:forbidigo // synctest bubble
		var asks sync.WaitGroup
		ask := func(name string, m LocalModel, size int) {
			asks.Go(func() {
				ctx, one := trace.Start(ctx, name)
				_, release, err := e.holdModel(ctx, m, size)
				if err == nil {
					time.Sleep(time.Minute) //nolint:forbidigo // synctest bubble
					release(0)
				}
				one.End(err)
			})
			synctest.Wait()
		}
		ask("first", LocalModel{Model: "/models/gemma.gguf"}, 32768)
		time.Sleep(4 * time.Second) //nolint:forbidigo // synctest bubble
		ask("second", LocalModel{Model: "/models/gemma.gguf"}, 32768)
		time.Sleep(10 * time.Second) //nolint:forbidigo // synctest bubble
		s.fail.Store(true)
		ask("third", LocalModel{Model: "/models/qwen.gguf"}, 65536)
		asks.Wait()
		want := `first 1m9s
  load the language model 9s model=gemma.gguf context=32768
second 1m5s
  wait for the language model to load 5s
third 1m4s failed
  wait for another language model 55s
  load the language model 9s failed model=qwen.gguf context=65536
`
		if got := spans.Tree(); got != want {
			t.Errorf("the spans are\n%s\nwant\n%s", got, want)
		}
	})
}

// A load the app closes on is stopped and not failed: Relaunch pressed five
// seconds after the app opened was a failure on Performance, as the user
// reported on 26 December 2026.
func TestALoadTheAppClosesOnIsStopped(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := useStandIn(t)
		s.holding.Store(true)
		e := s.engine()
		ctx, spans := tracetest.On(context.Background(), time.Now) //nolint:forbidigo // synctest bubble
		var asks sync.WaitGroup
		asks.Go(func() {
			if _, _, err := e.holdModel(ctx, LocalModel{Model: "/models/gemma.gguf"}, 32768); err == nil {
				t.Error("the model was given out while the app closed")
			}
		})
		synctest.Wait()
		time.Sleep(5 * time.Second) //nolint:forbidigo // synctest bubble
		e.CloseModels()
		asks.Wait()
		if got, want := spans.Tree(), "load the language model 5s stopped model=gemma.gguf context=32768\n"; got != want {
			t.Errorf("the spans are\n%s\nwant\n%s", got, want)
		}
	})
}

// Everything the app and its jobs can do to the model at once: warm-ups,
// asks, the app keeping a model and giving it up, the app closing. Whatever order they come in, no more than one model is ever in
// memory, none is left running once everybody has let go, and none loads
// after the app has closed them. Each seed picks how long each hand holds
// the model and whether it lets go with a moment to stay, on the clock of
// a bubble, so a seed that fails holds them the same way again and no
// moment to stay is spent. Hands that wake at the same moment still run
// in the order Go's scheduler picks.
func TestTheModelHeldFromEverywhereAtOnce(t *testing.T) {
	t.Parallel()
	for seed := range uint64(8) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { holdFromEverywhere(t, seed) })
		})
	}
}

func holdFromEverywhere(t *testing.T, seed uint64) {
	s := useStandIn(t)
	s.loading = time.Millisecond
	host := &s.machine.host
	e := s.engine()
	var hands sync.WaitGroup
	for i := range 48 {
		r := rand.New(rand.NewPCG(seed, uint64(i)))
		size := 32768 << (i % 2)
		m := gemma
		if i%5 == 0 {
			m = LocalModel{Model: "qwen"}
		}
		hands.Go(func() {
			// Comes in a moment of the bubble's clock its seed picks.
			time.Sleep(time.Duration(r.IntN(4)) * time.Millisecond) //nolint:forbidigo // synctest bubble
			switch i % 8 {
			case 1:
				_, _ = e.keep(context.Background(), m, 0)
				return
			case 3:
				host.keepOnly("")
				return
			}
			hold := e.holdModel
			if i%4 == 0 {
				hold = e.warmModel
			}
			_, release, err := hold(context.Background(), m, size)
			if err != nil {
				return
			}
			time.Sleep(time.Duration(r.IntN(4)) * time.Millisecond) //nolint:forbidigo // synctest bubble
			release(time.Duration(r.IntN(2)) * time.Millisecond)
			host.modelReady("gemma", size)
		})
	}
	hands.Wait()
	s.machine.CloseModels()
	if loaded, _ := e.keep(context.Background(), gemma, 0); loaded {
		t.Error("the model was kept after the app had closed them")
	}
	host.mu.Lock()
	kept := host.kept
	host.mu.Unlock()
	if kept != "" {
		t.Errorf("seed %d: %s is still kept after the app closed the models", seed, kept)
	}
	// Closing them stops them before it returns, whatever was still let
	// go of with a moment to stay.
	if s.running.Load() != 0 {
		t.Errorf("seed %d: %d models left running", seed, s.running.Load())
	}
	if s.peak.Load() > 1 {
		t.Errorf("seed %d: %d models were in memory at once, there is room for one", seed, s.peak.Load())
	}
}

func TestStopModelsStopsTheModel(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	_, release, _ := s.engine().holdModel(context.Background(), gemma, 32768)
	release(warmKeep)
	s.machine.StopModels()
	if s.running.Load() != 0 {
		t.Error("the model outlived the app")
	}
}

// An ask that needs more room while a warm-up is still loading waits for
// the warm-up and then takes its place. It used to see the model in use,
// start a second one beside it, and hold two in memory.
func TestABiggerAskDuringAWarmUpNeverLoadsTwo(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	host := &s.machine.host
	// The warm-up loads until the ask waits for it, so the ask
	// comes while it loads however slow the machine.
	s.hold = make(chan struct{})
	s.holding.Store(true)
	e := s.engine()
	warming := make(chan struct{})
	go func() {
		defer close(warming)
		if _, release, err := e.warmModel(context.Background(), gemma, 32768); err == nil {
			release(warmKeep)
		}
	}()
	<-s.began
	// The load goes on once the ask waits for it.
	go func() {
		defer close(s.hold)
		untilHost(host, func() bool { return host.waiting == 1 })
	}()
	url, release, err := e.holdModel(context.Background(), gemma, 131072)
	<-warming
	if err != nil {
		t.Fatal(err)
	}
	if url != "http://gemma/131072" || s.peak.Load() != 1 {
		t.Errorf("%s, %d in memory at once", url, s.peak.Load())
	}
	release(0)
}

// A warm-up while an ask holds another model gives up rather than load a
// second one. The ask it was for
// loads the model when its turn comes.
func TestAWarmUpGivesWayToAModelInUse(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	e := s.engine()
	_, release, err := e.holdModel(context.Background(), gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	// A warm-up that waited would wait for the release below, and hang
	// until go test's -timeout.
	if _, _, err := e.warmModel(context.Background(), gemma, 131072); !errors.Is(err, errModelBusy) {
		t.Errorf("a warm-up beside a model in use: %v", err)
	}
	if s.started.Load() != 1 {
		t.Errorf("the warm-up started a server, %d started", s.started.Load())
	}
	release(0)
}

// Stopping the models while one is still loading stops it too, before
// StopModels returns. It was left to its loader, which never ran again
// once the app had quit.
func TestStopModelsStopsAModelStillLoading(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	// The load goes on until it is called off.
	s.holding.Store(true)
	e := s.engine()
	failed := make(chan error, 1)
	go func() {
		_, _, err := e.warmModel(context.Background(), gemma, 32768)
		failed <- err
	}()
	<-s.began
	s.machine.StopModels()
	if s.up.Load() != 0 {
		t.Errorf("%d servers still in memory after the app stopped them", s.up.Load())
	}
	// A loader that never heard it was stopped hangs here until go
	// test's -timeout.
	if err := <-failed; err == nil {
		t.Error("a load stopped by the app said it loaded")
	}
}

// An ask waiting for the model in use gives up when it is stopped.
func TestASearchWaitingForAnotherModelCanBeStopped(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	host := &s.machine.host
	e := s.engine()
	_, release, err := e.holdModel(context.Background(), gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	defer release(0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan error, 1)
	go func() {
		_, release, err := e.holdModel(ctx, LocalModel{Model: "qwen"}, 32768)
		if err == nil {
			release(0)
		}
		got <- err
	}()
	// Stopped while it waits, not before it asks.
	untilHost(host, func() bool { return host.waiting == 1 })
	cancel()
	if err := <-got; !errors.Is(err, context.Canceled) {
		t.Errorf("an ask stopped while it waited for the model in use gave %v", err)
	}
}

// Once the app has closed the models, an ask that was waiting for the model
// in use loads none of its own. With StopModels alone it woke, found no
// model and started a llama-server after the app had stopped the last one,
// and nothing was left to stop it.
func TestNoModelIsLoadedAfterTheAppClosesThem(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	host := &s.machine.host
	e := s.engine()
	_, release, err := e.holdModel(context.Background(), gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	defer release(0)
	waited := make(chan error, 1)
	go func() {
		_, release, err := e.holdModel(context.Background(), LocalModel{Model: "qwen"}, 32768)
		if err == nil {
			release(0)
		}
		waited <- err
	}()
	// The ask is waiting when the app closes the models, or this would
	// test an ask that came after.
	untilHost(host, func() bool { return host.waiting == 1 })
	s.machine.CloseModels()
	// An ask that never heard the app closed the models hangs here until
	// go test's -timeout.
	if err := <-waited; err == nil {
		t.Error("an ask loaded a model after the app had closed them")
	}
	if s.started.Load() != 1 || s.running.Load() != 0 {
		t.Errorf("%d started, %d still running after the app closed them",
			s.started.Load(), s.running.Load())
	}
}

// untilHost goes on once ok says yes, and asks it again each time the
// host has news, never on the clock. ok is asked with host.mu held. What
// never comes is go test's -timeout to end, which shows where it hangs.
func untilHost(host *modelHost, ok func() bool) {
	host.mu.Lock()
	defer host.mu.Unlock()
	for !ok() {
		news := host.news.WaitLocked()
		host.mu.Unlock()
		<-news
		host.mu.Lock()
	}
}

// The app makes an engine for every job and one to keep the model, all
// on the program's one machine. So a kept model is the one every ask
// finds, however many engines ask, and closing the machine's models as
// the app quits stops the model an ask still holds.
func TestEveryJobOfAProgramSharesItsModel(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	ctx := context.Background()
	if _, err := s.engine().keep(ctx, gemma, 0); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		_, release, err := s.engine().holdModel(ctx, gemma, warmContext)
		if err != nil {
			t.Fatal(err)
		}
		release(0)
	}
	if s.started.Load() != 1 {
		t.Errorf("two asks of a kept model, each with its own engine, loaded it %d times", s.started.Load())
	}
	// An ask holds the model when the app quits.
	_, release, err := s.engine().holdModel(ctx, gemma, warmContext)
	if err != nil {
		t.Fatal(err)
	}
	defer release(0)
	s.machine.CloseModels()
	if s.running.Load() != 0 {
		t.Errorf("%d models still running after the app closed them during an ask", s.running.Load())
	}
}

// A model kept is held by nobody, so an ask that needs more room replaces
// it with one that is kept in turn.
func TestABiggerAskReplacesTheModelKept(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	host := &s.machine.host
	e := s.engine()
	ctx := context.Background()
	if _, err := e.keep(ctx, gemma, 0); err != nil {
		t.Fatal(err)
	}
	size := s.machine.warmSize("gemma", 0, 0) * 2
	_, release, err := e.holdModel(ctx, gemma, size)
	if err != nil {
		t.Fatal(err)
	}
	release(0)
	if s.started.Load() != 2 || s.running.Load() != 1 || !host.modelReady("gemma", size) {
		t.Errorf("after a bigger ask: %d loads, %d running", s.started.Load(), s.running.Load())
	}
}

// The model kept is left as it is when the settings change, at any size,
// so a change of another setting does not load it again.
func TestKeepingTheModelLoadedSmallerLoadsNothing(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	e := s.engine()
	ctx := context.Background()
	_, release, err := e.warmModel(ctx, gemma, s.machine.warmSize("gemma", 0, 0)/2)
	if err != nil {
		t.Fatal(err)
	}
	release(warmKeep)
	if loaded, err := e.keep(ctx, gemma, 0); err != nil || loaded {
		t.Errorf("keeping it loaded it again: %v, %v", loaded, err)
	}
	if s.started.Load() != 1 || s.running.Load() != 1 {
		t.Errorf("%d loads and %d running, want 1 and 1", s.started.Load(), s.running.Load())
	}
}

// A model let go of with a few minutes to stay, and then kept by the app,
// stays when those minutes are up. It used to be stopped by its timer.
func TestAModelKeptAfterItWasLetGoOfStays(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	host := &s.machine.host
	idle := idleInHand(s.machine)
	e := s.engine()
	ctx := context.Background()
	_, release, err := e.warmModel(ctx, gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	release(warmKeep)
	host.keepOnly("gemma")
	decided := make(chan struct{})
	host.mu.Lock()
	host.idled = func() { close(decided) }
	host.mu.Unlock()
	// The minutes are up now.
	idle.up()
	<-decided
	if s.running.Load() != 1 || !host.modelReady("gemma", 32768) {
		t.Error("the model kept was stopped when its minutes were up")
	}
}

// Stopping the models gives up the model kept as well, so the next ask
// stops what it loads when it is done.
func TestStopModelsGivesUpTheModelKept(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	e := s.engine()
	ctx := context.Background()
	if _, err := e.keep(ctx, gemma, 0); err != nil {
		t.Fatal(err)
	}
	s.machine.StopModels()
	_, release, err := e.holdModel(ctx, gemma, 32768)
	if err != nil {
		t.Fatal(err)
	}
	release(0)
	if s.running.Load() != 0 {
		t.Error("the model stayed loaded after the models were stopped and an ask was done with it")
	}
}

// A server that ends by itself, as one that crashed or that the system
// killed for its memory does, is started again by the next ask, and by
// the app keeping its model. Judging, drafting and research all failed
// until the app was started again, issue 493.
func TestAServerThatEndedByItselfIsStartedAgain(t *testing.T) {
	t.Parallel()
	hold := func(s *standIn) (func(time.Duration), error) {
		_, release, err := s.engine().holdModel(context.Background(), gemma, 4096)
		return release, err
	}
	for _, c := range []struct {
		name string
		// during is an ask still holding the model as its server ends.
		during bool
		again  func(s *standIn) error
	}{
		{"by the next ask", false, func(s *standIn) error {
			release, err := hold(s)
			if err == nil {
				release(0)
			}
			return err
		}},
		{"while an ask still holds it", true, func(s *standIn) error {
			release, err := hold(s)
			if err == nil {
				release(0)
			}
			return err
		}},
		{"for an ask of another model", true, func(s *standIn) error {
			_, release, err := s.engine().holdModel(context.Background(), LocalModel{Model: "qwen"}, 4096)
			if err == nil {
				release(warmKeep)
			}
			return err
		}},
		{"by keeping it", false, func(s *standIn) error {
			loaded, err := s.engine().keep(context.Background(), gemma, 100)
			if err == nil && !loaded {
				return errors.New("it was taken for loaded")
			}
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := useStandIn(t)
			idleInHand(s.machine)
			memoryUnasked(s.machine)
			s.machine.host.keepOnly(gemma.Model)
			release, err := hold(s)
			if err != nil {
				t.Fatal(err)
			}
			if !c.during {
				release(0)
			}
			(*s.crash.Load())()
			if err := c.again(s); err != nil {
				t.Fatal(err)
			}
			if c.during {
				// The ask that failed lets go only now, of a model that is
				// not there any more, and takes nothing from the new one.
				release(0)
			}
			if s.started.Load() != 2 || s.running.Load() != 1 || s.peak.Load() != 1 {
				t.Errorf("%d started, %d running, %d at once: want a second one, running alone", s.started.Load(), s.running.Load(), s.peak.Load())
			}
		})
	}
}

// A model whose helper arrived is started anew: at once when nobody holds
// it, and once the ask it is answering is done otherwise, though the app
// keeps it. Another model is left as it is.
func TestAModelIsStartedAnewForItsHelper(t *testing.T) {
	t.Parallel()
	for _, held := range []bool{false, true} {
		s := useStandIn(t)
		host := &s.machine.host
		host.keepOnly(gemma.Model)
		ctx := context.Background()
		_, release, err := s.engine().holdModel(ctx, gemma, 4096)
		if err != nil {
			t.Fatal(err)
		}
		if !held {
			release(askKeep)
		}
		host.renew("qwen")
		if s.running.Load() != 1 {
			t.Fatal("another model's helper stopped this one")
		}
		host.renew(gemma.Model)
		if held {
			if s.running.Load() != 1 {
				t.Fatal("the server was stopped under the ask it was answering")
			}
			release(askKeep)
		}
		if s.running.Load() != 0 {
			t.Errorf("held %v: the server without the helper still runs", held)
		}
		_, release, err = s.engine().holdModel(ctx, gemma, 4096)
		if err != nil {
			t.Fatal(err)
		}
		release(askKeep)
		if s.started.Load() != 2 || s.running.Load() != 1 {
			t.Errorf("held %v: %d started, %d running, want a second one, running", held, s.started.Load(), s.running.Load())
		}
	}
}

// A server that stops answering in the middle of an ask is replaced once
// nobody holds it: no ask joins it, though the app keeps its model.
func TestAServerThatStoppedAnsweringIsReplaced(t *testing.T) {
	t.Parallel()
	s := useStandIn(t)
	host := &s.machine.host
	host.keepOnly(gemma.Model)
	ctx := context.Background()
	url, stuck, err := s.engine().holdModel(ctx, gemma, 4096)
	if err != nil {
		t.Fatal(err)
	}
	_, beside, err := s.engine().holdModel(ctx, gemma, 4096)
	if err != nil {
		t.Fatal(err)
	}
	host.stalled(url)
	stuck(askKeep)
	if s.running.Load() != 1 {
		t.Fatal("the server was stopped under the ask beside")
	}
	next := make(chan error, 1)
	go func() {
		_, release, err := s.engine().holdModel(ctx, gemma, 4096)
		if err == nil {
			release(askKeep)
		}
		next <- err
	}()
	untilHost(host, func() bool { return host.waiting == 1 })
	beside(askKeep)
	if err := <-next; err != nil {
		t.Fatal(err)
	}
	if s.started.Load() != 2 || s.stopped.Load() != 1 || s.running.Load() != 1 {
		t.Errorf("%d started, %d stopped, %d running: want the stuck one stopped and one new", s.started.Load(), s.stopped.Load(), s.running.Load())
	}
}
