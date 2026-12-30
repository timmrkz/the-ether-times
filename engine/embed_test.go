package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/runlog"
	"ethertimes/engine/trace/tracetest"
)

// The embedding server is asked each text as it was given, its
// instruction in it and not ended, and its points come back of unit length, in
// the order of the texts, whatever order it gave them in.
func TestEmbeddingsComeBackInOrderAndOfUnitLength(t *testing.T) {
	t.Parallel()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" || r.Header.Get("Authorization") != "Bearer of its own" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		asked = body.Input
		w.Write([]byte(`{"data":[{"index":1,"embedding":[0,3,4]},{"index":0,"embedding":[2,0,0]}]}`))
	}))
	defer srv.Close()
	e := NewEngine(nil, NewMachine(afero.NewMemMapFs()))
	e.llama.keys.Store(srv.URL, "of its own")
	points, err := e.embedAt(context.Background(), srv.URL, []string{"Instruct: Group\nQuery:Devnet live", "Fees cut <|endoftext|>"})
	if err != nil {
		t.Fatal(err)
	}
	// The server ends each text itself: one ended here too would reach
	// the model ending twice.
	if len(asked) != 2 || asked[0] != "Instruct: Group\nQuery:Devnet live" {
		t.Errorf("asked %q, want each text as given and not ended", asked)
	}
	if strings.Contains(asked[1], "<|endoftext|>") {
		t.Errorf("asked %q: a text that spells the end of text kept it", asked[1])
	}
	want := [][]float32{{1, 0, 0}, {0, 0.6, 0.8}}
	for i := range want {
		for j := range want[i] {
			if math.Abs(float64(points[i][j]-want[i][j])) > 1e-6 {
				t.Fatalf("points %v, want %v", points, want)
			}
		}
	}
}

// Asking the embedding model is told by its start and its asks, each with
// how many texts, and an ask it did not answer failed.
func TestTheEmbeddingModelIsTimed(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"data":[{"index":0,"embedding":[1,0]},{"index":1,"embedding":[0,1]}]}`)
	}))
	defer srv.Close()
	m := NewMachine(afero.NewMemMapFs())
	m.host.launch = func(*Engine, context.Context, LocalModel, int) (llamaServer, error) {
		return llamaServer{url: srv.URL, stop: func() {}}, nil
	}
	e := NewEngine(runlog.New(io.Discard, false, false), m)
	ctx, spans := tracetest.On(context.Background(), func() time.Time { return time.Time{} })
	if _, err := e.Embed(ctx, "llama-server", []string{"Devnet live", "Fees cut"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Embed(ctx, "llama-server", []string{"Devnet live"}); err == nil {
		t.Fatal("two points for one text were taken")
	}
	want := `start the embedding model
ask the embedding model texts=2
start the embedding model
ask the embedding model failed texts=1
`
	if got := spans.Tree(); got != want {
		t.Errorf("the spans are\n%s\nwant\n%s", got, want)
	}
}

// An answer that is not one point of one length for each text asked
// about is no answer.
func TestAnEmbeddingAnswerOfTheWrongShapeIsRefused(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		`{"data":[{"index":0,"embedding":[1,0]}]}`,
		`{"data":[{"index":0,"embedding":[1,0]},{"index":0,"embedding":[0,1]}]}`,
		`{"data":[{"index":0,"embedding":[1,0]},{"index":1,"embedding":[0,1,0]}]}`,
		`{"data":[{"index":0,"embedding":[1,0]},{"index":2,"embedding":[0,1]}]}`,
		`{"data":[{"index":0,"embedding":[0,0]},{"index":1,"embedding":[0,1]}]}`,
		`{"data":[{"index":0,"embedding":[]},{"index":1,"embedding":[]}]}`,
		`{"data":[{"index":0,"embedding":[1e300,1e300]},{"index":1,"embedding":[0,1]}]}`,
		`not json`,
	} {
		if p, err := readPoints([]byte(raw), 2); err == nil {
			t.Errorf("%s read as %v", raw, p)
		}
	}
}

// FuzzReadPoints reads what the embedding server answers, which is
// untrusted: it never panics, and points it gives are of unit length.
func FuzzReadPoints(f *testing.F) {
	f.Add(`{"data":[{"index":0,"embedding":[0.5,0.5]},{"index":1,"embedding":[1,0]}]}`, 2)
	f.Add(`{"data":[{"index":-1,"embedding":[1e308,1e308]}]}`, 1)
	f.Add(`{"data":null}`, 0)
	f.Fuzz(func(t *testing.T, raw string, want int) {
		if want < 0 || want > 64 {
			return
		}
		points, err := readPoints([]byte(raw), want)
		if err != nil {
			return
		}
		for _, p := range points {
			sum := 0.0
			for _, x := range p {
				sum += float64(x) * float64(x)
			}
			if math.Abs(sum-1) > 1e-3 {
				t.Errorf("a point of length %v", math.Sqrt(sum))
			}
		}
	})
}

// The embedding model is pinned like the language models: its address
// names a commit, and its file a checksum.
func TestTheEmbeddingModelIsPinned(t *testing.T) {
	t.Parallel()
	m := EmbeddingModel()
	if !strings.Contains(m.URL, "/resolve/370f27d7550e0def9b39c1f16d3fbaa13aa67728/") || len(m.SHA256) != 64 || m.Download <= 0 {
		t.Errorf("the embedding model is %+v, want a commit, a checksum and a size", m)
	}
	if _, ok := LanguageModelByName(m.Name); ok {
		t.Error("the embedding model is offered as a language model")
	}
}

// The embedding server has a slot for each text of a request, so it
// reads as many together as fit in a batch rather than one after
// another, and the slots share one cache, so a text may still be as long
// as the whole context. Issue 141.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func TestTheEmbeddingServerHasASlotForEachTextOfARequest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for llama-server is a shell script")
	}
	out := launchStandInFor(t, t.TempDir(), true)
	if !strings.Contains(out, " -np "+itoa(embedBatch)+" ") {
		t.Errorf("the server has no slot for each of the %d texts of a request: %q", embedBatch, out)
	}
	if !strings.Contains(out, " --kv-unified ") {
		t.Errorf("the slots do not share one cache, so a long text finds no room: %q", out)
	}
	if !strings.Contains(out, " --embeddings ") {
		t.Errorf("not the embedding server: %q", out)
	}
}

// Quitting stops every embedding model's server, a Collect's and a
// research's that are up and one still loading, before CloseModels
// returns, and starts none after. Each is stopped once, though its
// holder stops it too. Issue 235: quitting during grouping or research
// left one running until the app started again. The servers are started
// through StartEmbedding, so a start that leaves the host out fails here.
func TestQuittingStopsTheEmbeddingServers(t *testing.T) {
	m := NewMachine(afero.NewMemMapFs())
	e := NewEngine(runlog.New(io.Discard, false, false), m)
	var mu sync.Mutex
	var launched []string
	stopped := map[string]int{}
	loading := make(chan struct{})
	// The stand-in names each server by the server it was asked for. The
	// one named loading is held in its load until the app stops the
	// models, and is up just then.
	m.host.launch = func(_ *Engine, ctx context.Context, lm LocalModel, size int) (llamaServer, error) {
		if !lm.Embeddings || size != embedContext {
			t.Errorf("started %+v with a context of %d, not the embedding model", lm, size)
		}
		mu.Lock()
		launched = append(launched, lm.Server)
		mu.Unlock()
		if lm.Server == "loading" {
			close(loading)
			<-ctx.Done()
		}
		return llamaServer{url: "http://" + lm.Server, stop: func() {
			mu.Lock()
			stopped[lm.Server]++
			mu.Unlock()
		}}, nil
	}
	ctx := context.Background()
	collect, err := e.StartEmbedding(ctx, "collect")
	if err != nil {
		t.Fatal(err)
	}
	research, err := e.StartEmbedding(ctx, "research")
	if err != nil {
		t.Fatal(err)
	}
	grouping, err := e.StartEmbedding(ctx, "grouping")
	if err != nil {
		t.Fatal(err)
	}
	if collect.server.url != "http://collect" || research.server.url != "http://research" {
		t.Errorf("the servers are at %q and %q", collect.server.url, research.server.url)
	}
	grouping.Stop()
	late := make(chan error, 1)
	go func() {
		_, err := e.StartEmbedding(ctx, "loading")
		late <- err
	}()
	<-loading
	mu.Lock()
	before := maps.Clone(stopped)
	mu.Unlock()
	if !maps.Equal(before, map[string]int{"grouping": 1}) {
		t.Fatalf("stopped %v before quitting, want only the grouping that was done", before)
	}

	m.CloseModels()
	mu.Lock()
	after := maps.Clone(stopped)
	mu.Unlock()
	if want := map[string]int{"collect": 1, "research": 1, "grouping": 1, "loading": 1}; !maps.Equal(after, want) {
		t.Errorf("stopped %v once quitting returned, want %v", after, want)
	}
	if err := <-late; !errors.Is(err, ErrCancelled) {
		t.Errorf("the server up only once the app quit gave %v", err)
	}
	collect.Stop()
	research.Stop()
	if _, err := e.StartEmbedding(ctx, "after"); !errors.Is(err, ErrCancelled) {
		t.Errorf("a server asked for after quitting gave %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if want := map[string]int{"collect": 1, "research": 1, "grouping": 1, "loading": 1}; !maps.Equal(stopped, want) {
		t.Errorf("stopped %v after their holders stopped them too, want %v", stopped, want)
	}
	if want := []string{"collect", "research", "grouping", "loading"}; !slices.Equal(launched, want) {
		t.Errorf("started %v, want %v", launched, want)
	}
}

// Servers started and stopped from many goroutines while the app quits
// are each stopped exactly once, and none is left running, whichever
// comes first, the holder's stop, the start or the quitting.
func TestEmbeddingServersStartedWhileQuittingAreEachStoppedOnce(t *testing.T) {
	m := NewMachine(afero.NewMemMapFs())
	e := NewEngine(runlog.New(io.Discard, false, false), m)
	var mu sync.Mutex
	stops := map[int]int{}
	m.host.launch = func(_ *Engine, ctx context.Context, _ LocalModel, _ int) (llamaServer, error) {
		// Others get their turn while this one loads.
		runtime.Gosched()
		mu.Lock()
		id := len(stops)
		stops[id] = 0
		mu.Unlock()
		return llamaServer{url: "http://127.0.0.1:1", stop: func() {
			mu.Lock()
			stops[id]++
			mu.Unlock()
		}}, nil
	}
	var held []*Embedding
	for i := range 16 {
		// Two hold each server.
		emb, err := e.StartEmbedding(context.Background(), fmt.Sprint(i/2))
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, emb)
	}
	var wg sync.WaitGroup
	for _, emb := range held {
		wg.Go(emb.Stop)
	}
	for i := range 16 {
		wg.Go(func() {
			emb, err := e.StartEmbedding(context.Background(), fmt.Sprint(i/2))
			if err == nil && i%2 == 0 {
				emb.Stop()
			}
		})
	}
	wg.Go(m.CloseModels)
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if len(stops) < 8 {
		t.Fatalf("%d servers started, want the 8 held at least", len(stops))
	}
	for id, c := range stops {
		if c != 1 {
			t.Errorf("server %d was stopped %d times", id, c)
		}
	}
}

// Whoever needs the embedding model at the same time shares one server: a
// research beside another, a grouping beside a Collect. It is started once,
// also for those who ask while it loads, and stopped after the last lets it
// go. One that does not answer is given to nobody again, and who held it is
// given another at the next text.
func TestWhoNeedsTheEmbeddingModelAtOnceSharesOneServer(t *testing.T) {
	var mu sync.Mutex
	starts, running, most, dead := 0, 0, 0, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if dead {
			http.Error(w, "gone", http.StatusInternalServerError)
			return
		}
		w.Write([]byte(`{"data":[{"index":0,"embedding":[1,0]}]}`))
	}))
	defer srv.Close()
	m := NewMachine(afero.NewMemMapFs())
	e := NewEngine(runlog.New(io.Discard, false, false), m)
	loading, up := make(chan struct{}), make(chan struct{})
	m.host.launch = func(_ *Engine, ctx context.Context, _ LocalModel, _ int) (llamaServer, error) {
		mu.Lock()
		starts++
		first := starts == 1
		mu.Unlock()
		if first {
			// The first is called off while others wait for it.
			close(loading)
			<-ctx.Done()
			return llamaServer{}, ctx.Err()
		}
		<-up
		mu.Lock()
		defer mu.Unlock()
		running++
		most = max(most, running)
		return llamaServer{url: srv.URL, stop: func() {
			mu.Lock()
			defer mu.Unlock()
			running--
		}}, nil
	}
	count := func() (int, int, int) {
		mu.Lock()
		defer mu.Unlock()
		return starts, running, most
	}
	ctx, off := context.WithCancel(context.Background())
	calledOff := make(chan error, 1)
	go func() {
		_, err := e.StartEmbedding(ctx, "")
		calledOff <- err
	}()
	<-loading
	held := make([]*Embedding, 8)
	var wg sync.WaitGroup
	for i := range held {
		wg.Go(func() {
			var err error
			if held[i], err = e.StartEmbedding(context.Background(), ""); err != nil {
				t.Error(err)
			}
		})
	}
	// All of them wait for the start under way before it is called off.
	for {
		m.host.mu.Lock()
		waiting := 0
		for s := range m.host.embeds {
			waiting += s.users - 1
		}
		news := m.host.news.WaitLocked()
		m.host.mu.Unlock()
		if waiting == len(held) {
			break
		}
		<-news
	}
	off()
	if err := <-calledOff; !errors.Is(err, context.Canceled) {
		t.Errorf("the start called off gave %v", err)
	}
	close(up)
	wg.Wait()
	if t.Failed() {
		return
	}
	if starts, running, most := count(); starts != 2 || running != 1 || most != 1 {
		t.Fatalf("%d starts, %d running and %d at most for 8 at once, want the one called off and one more", starts, running, most)
	}

	first, second := held[0], held[1]
	for _, h := range held[2:] {
		wg.Go(h.Stop)
	}
	wg.Wait()
	mu.Lock()
	dead = true
	mu.Unlock()
	if _, err := first.Embed(context.Background(), []string{"a"}); err == nil {
		t.Error("a server that does not answer gave points")
	}
	mu.Lock()
	dead = false
	mu.Unlock()
	for _, h := range []*Embedding{first, second} {
		if _, err := h.Embed(context.Background(), []string{"a"}); err != nil {
			t.Error(err)
		}
	}
	if starts, running, _ := count(); starts != 3 || running != 1 {
		t.Errorf("%d starts and %d running after one did not answer, want one more start, shared, and the other gone", starts, running)
	}
	first.Stop()
	first.Stop()
	if _, running, _ := count(); running != 1 {
		t.Errorf("%d run while one still holds it, want one", running)
	}
	second.Stop()
	if _, running, _ := count(); running != 0 {
		t.Errorf("%d run once nobody holds it, want none", running)
	}
	if _, err := first.Embed(context.Background(), []string{"a"}); !errors.Is(err, ErrCancelled) {
		t.Errorf("one let go of gave %v", err)
	}
}
