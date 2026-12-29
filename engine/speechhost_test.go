package engine

import (
	"context"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/runlog"
	"ethertimes/engine/trace/tracetest"
)

// countedSpeech is a speech model that counts how often it is loaded and
// closed, and how many of it are loaded now.
type countedSpeech struct {
	loads, closes atomic.Int32
}

func (c *countedSpeech) open(string) (Recognizer, error) {
	c.loads.Add(1)
	return &countedRecognizer{c: c}, nil
}

type countedRecognizer struct {
	c      *countedSpeech
	closed atomic.Bool
}

func (r *countedRecognizer) Recognize([]float32, int) []Token { return nil }

func (r *countedRecognizer) Close() {
	if r.closed.Swap(true) {
		panic("a speech model was closed twice")
	}
	r.c.closes.Add(1)
}

func speechEngine(m *Machine, c *countedSpeech) *Engine {
	e := NewEngine(runlog.New(io.Discard, false, false), m)
	e.OpenRecognizer = c.open
	return e
}

// hearOnce takes the speech model, as a hearing does, and lets it go.
func hearOnce(t *testing.T, e *Engine, dir string) {
	t.Helper()
	rec, release, err := e.speech(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	rec.Recognize(nil, SampleRate)
	release()
}

// A model given up while a hearing holds it stays until that hearing is
// done, and another model kept goes in its place once nobody hears.
func TestTheSpeechModelGivenUpWaitsForTheHearing(t *testing.T) {
	t.Parallel()
	var c countedSpeech
	m := NewMachine(afero.NewMemMapFs())
	e := speechEngine(m, &c)
	if _, err := e.keepSpeech(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}
	rec, release, err := e.speech(context.Background(), "one")
	if err != nil {
		t.Fatal(err)
	}
	m.KeepNoSpeech()
	if c.closes.Load() != 0 {
		t.Fatal("the model was closed under a hearing")
	}
	rec.Recognize(nil, SampleRate)
	release()
	release()
	if got := c.closes.Load(); got != 1 {
		t.Fatalf("closed %d times after the hearing, want 1", got)
	}
	if _, err := e.keepSpeech(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.keepSpeech(context.Background(), "two"); err != nil {
		t.Fatal(err)
	}
	if loads, closes := c.loads.Load(), c.closes.Load(); loads != 3 || closes != 2 {
		t.Errorf("another model kept: %d loads and %d closes, want 3 and 2", loads, closes)
	}
}

// The speech model loaded ahead of a dictation is a run of its own, so the
// app can say that it works, and keeping one that is loaded is none.
func TestLoadingTheSpeechModelIsSeen(t *testing.T) {
	t.Parallel()
	var c countedSpeech
	e := speechEngine(NewMachine(afero.NewMemMapFs()), &c)
	ctx, spans := tracetest.On(context.Background(), func() time.Time { return time.Time{} })
	for range 2 {
		if _, err := e.keepSpeech(ctx, "speech"); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := spans.Tree(), "load the speech model\n"; got != want {
		t.Errorf("keeping the speech model twice left the runs\n%swant\n%s", got, want)
	}
}

// The model a dictation heard with is closed and loaded again the next time
// it is kept, once, and never under a dictation: the memory its passes took
// is only given back with it, issue 631. The dictation that lets go of it
// waits for neither.
func TestADictationLeavesAFreshSpeechModel(t *testing.T) {
	t.Parallel()
	var c countedSpeech
	e := speechEngine(NewMachine(afero.NewMemMapFs()), &c)
	keep := func(when string, wantLoaded bool, loads, closes int32) {
		t.Helper()
		loaded, err := e.keepSpeech(context.Background(), "speech")
		if err != nil {
			t.Fatal(err)
		}
		if loaded != wantLoaded || c.loads.Load() != loads || c.closes.Load() != closes {
			t.Errorf("%s: loaded %v, %d loads and %d closes, want %v, %d and %d", when, loaded, c.loads.Load(), c.closes.Load(), wantLoaded, loads, closes)
		}
	}
	keep("at the start", true, 1, 0)
	keep("asked again with nothing heard", false, 1, 0)
	rec, release, err := e.Speech(context.Background(), "speech")
	if err != nil {
		t.Fatal(err)
	}
	keep("while a dictation holds it", false, 1, 0)
	rec.Recognize(nil, SampleRate)
	release()
	if got := c.closes.Load(); got != 0 {
		t.Errorf("the dictation closed the model itself, %d times", got)
	}
	keep("after the dictation", true, 2, 1)
	keep("asked again after that", false, 2, 1)
}

// Hearings, keeps and gives up from several goroutines at once, the way
// the jobs, the keeper and the settings reach it, leave every model
// loaded closed once nobody holds one and none is kept, and none closed
// under a hearing, which the stand-in panics on.
func TestTheSpeechModelIsSharedByHearingsAtOnce(t *testing.T) {
	t.Parallel()
	var c countedSpeech
	m := NewMachine(afero.NewMemMapFs())
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			e := speechEngine(m, &c)
			switch i % 5 {
			case 0:
				_, _ = e.keepSpeech(context.Background(), "speech")
			case 1:
				m.KeepNoSpeech()
			case 2:
				hearOnce(t, e, "other")
			case 3:
				if _, release, err := e.Speech(context.Background(), "speech"); err != nil {
					t.Error(err)
				} else {
					release()
				}
			default:
				hearOnce(t, e, "speech")
			}
		})
	}
	wg.Wait()
	m.CloseModels()
	if loads, closes := c.loads.Load(), c.closes.Load(); loads != closes {
		t.Errorf("%d loads and %d closes once nobody hears and the app quit", loads, closes)
	}
}

// One speech model is in memory at a time, never two, the same as the
// local model. A model kept while another hears gives way, and says it
// loaded nothing: it loaded a second copy and threw it away, found by the
// third review. A hearing of another model waits for the one in
// use to be let go of, and then takes its place.
func TestOneSpeechModelIsLoadedAtATime(t *testing.T) {
	t.Parallel()
	var c countedSpeech
	m := NewMachine(afero.NewMemMapFs())
	e := speechEngine(m, &c)
	_, release, err := e.speech(context.Background(), "old")
	if err != nil {
		t.Fatal(err)
	}
	if loaded, err := e.keepSpeech(context.Background(), "new"); loaded || err != nil {
		t.Errorf("keeping another model while one hears: loaded %v, %v", loaded, err)
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := e.speech(gone, "new"); err == nil {
		t.Error("a hearing of another model did not wait for the one in use")
	}
	if got := c.loads.Load(); got != 1 {
		t.Fatalf("%d models loaded while one hears, want 1", got)
	}
	release()
	if got := c.closes.Load(); got != 1 {
		t.Errorf("the model not kept was closed %d times once let go of, want 1", got)
	}
	if loaded, err := e.keepSpeech(context.Background(), "new"); !loaded || err != nil {
		t.Errorf("keeping the new model once nobody hears: loaded %v, %v", loaded, err)
	}
	hearOnce(t, e, "new")
	if loads, closes := c.loads.Load(), c.closes.Load(); loads != 2 || closes != 1 {
		t.Errorf("%d loads and %d closes, want 2 and 1", loads, closes)
	}
}

// A fault while the speech model loads is the error of the hearing that
// asked for it, and the next hearing loads it again. It left the host
// loading for good, so every dictation after it waited for ever.
func TestAFaultWhileTheSpeechModelLoadsIsItsError(t *testing.T) {
	t.Parallel()
	var c countedSpeech
	e := speechEngine(NewMachine(afero.NewMemMapFs()), &c)
	e.OpenRecognizer = func(string) (Recognizer, error) { panic("a load's fault") }
	if _, _, err := e.speech(context.Background(), "speech"); err == nil || !strings.Contains(err.Error(), "a load's fault") {
		t.Fatalf("the load that failed gave %v", err)
	}
	e.OpenRecognizer = c.open
	hearOnce(t, e, "speech")
	if got := c.loads.Load(); got != 1 {
		t.Errorf("loaded %d times after the fault, want 1", got)
	}
}
