package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/trace/tracetest"
)

// streamed writes text as llama-server streams an answer, a few letters
// an event, with the usage and the end marker.
func streamed(w io.Writer, text string) {
	for len(text) > 0 {
		n := min(len(text), 7)
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": text[:n]}}}})
		fmt.Fprintf(w, "data: %s\n\n", chunk)
		text = text[n:]
	}
	fmt.Fprint(w, `data: {"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":120,"completion_tokens":9,"prompt_tokens_details":{"cached_tokens":96}}}`+"\n\n")
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func askEngine() *Engine {
	return NewEngine(nil, NewMachine(afero.NewMemMapFs()))
}

func TestAskSendsTheSchemaAndReadsTheStreamedAnswer(t *testing.T) {
	t.Parallel()
	var asked map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&asked)
		streamed(w, `{"score": 4}`)
	}))
	defer server.Close()
	temp := 0.8
	a, err := askEngine().Ask(context.Background(), Options{LLMURL: server.URL}, Question{
		Messages:  []Message{{"system", "Judge."}, {"user", "A story."}},
		Schema:    json.RawMessage(`{"type":"object"}`),
		MaxTokens: 300, Seed: 42, Temperature: &temp,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Kept says how much of the prompt the server had read before, what
	// its slot still held and what its copies of earlier prompts brought
	// back, so the log shows what reading is saved, issue 194.
	if a.Text != `{"score": 4}` || a.PromptTokens != 120 || a.Written != 9 || a.Kept != 96 || a.Finish != "stop" {
		t.Errorf("answer %+v", a)
	}
	format, _ := asked["response_format"].(map[string]any)
	if format["type"] != "json_schema" {
		t.Errorf("response_format %v, want the schema", asked["response_format"])
	}
	if asked["seed"] != 42.0 || asked["temperature"] != 0.8 || asked["max_tokens"] != 300.0 || asked["reasoning_budget_tokens"] != 0.0 {
		t.Errorf("asked %v", asked)
	}
}

// A model that thinks until its tokens are spent writes nothing. The error
// comes with how the answer ended, or the log could not tell it from a
// server that gave nothing at all.
func TestAnAnswerWithNoWordsSaysHowItEnded(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `data: {"choices":[{"delta":{},"finish_reason":"length"}],"usage":{"prompt_tokens":120,"completion_tokens":300}}`+"\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	a, err := askEngine().Ask(context.Background(), Options{LLMURL: server.URL}, Question{Messages: []Message{{"user", "A story."}}, MaxTokens: 300})
	if err == nil || a.Finish != "length" || a.Written != 300 || a.PromptTokens != 120 {
		t.Errorf("answer %+v, error %v, want how it ended with the error", a, err)
	}
}

// What the model's helper guessed, and how much of it the model kept, come
// with the answer beside what it wrote, for the app's log, so a report shows
// what the helper brings. A model with none guesses nothing.
func TestAskSaysWhatTheHelperGuessed(t *testing.T) {
	t.Parallel()
	for timings, want := range map[string][2]int{
		`{"predicted_n":353,"draft_n":309,"draft_n_accepted":249}`: {309, 249},
		`{"predicted_n":353}`: {0, 0},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"yes"}}]}`+"\n\n")
			fmt.Fprint(w, `data: {"choices":[],"usage":{"prompt_tokens":900,"completion_tokens":353},"timings":`+timings+"}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		}))
		a, err := askEngine().Ask(context.Background(), Options{LLMURL: server.URL}, Question{Messages: []Message{{"user", "Is it?"}}, MaxTokens: 400})
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got := [2]int{a.Guessed, a.Right}; got != want || a.Written != 353 {
			t.Errorf("with %s it wrote %d tokens, guessed and right %v, want 353 and %v", timings, a.Written, got, want)
		}
	}
}

// stepClock is a clock that moves on by step at every look.
type stepClock struct {
	heldClock
	step time.Duration
	at   atomic.Int64
}

func (c *stepClock) Now() time.Time { return time.Unix(0, c.at.Add(int64(c.step))) }

// llama-server times its reading and its writing itself. What it says is
// held to the time the ask took, so no part is longer than the whole.
func TestAskTellsReadingFromWriting(t *testing.T) {
	t.Parallel()
	for timings, want := range map[string]string{
		`{"prompt_ms":1500.5,"predicted_ms":6000}`: "read the prompt 1.5005s tokens=24 kept=96\nwrite the answer 6s tokens=9\n",
		`{"prompt_ms":-3,"predicted_ms":9e30}`:     "read the prompt tokens=24 kept=96\nwrite the answer 20s tokens=9\n",
		`{}`:                                       "read the prompt tokens=24 kept=96\nwrite the answer tokens=9\n",
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"yes"},"finish_reason":"stop"}]}`+"\n\n")
			fmt.Fprint(w, `data: {"choices":[],"usage":{"prompt_tokens":120,"completion_tokens":9,"prompt_tokens_details":{"cached_tokens":96}},"timings":`+timings+"}\n\ndata: [DONE]\n\n")
		}))
		e := askEngine()
		e.Clock = &stepClock{heldClock: heldClock{armed: make(chan struct{}, 1)}, step: 10 * time.Second}
		ctx, spans := tracetest.On(context.Background(), e.Clock.Now)
		_, err := e.Ask(ctx, Options{LLMURL: server.URL}, Question{Messages: []Message{{"user", "Is it?"}}, MaxTokens: 400})
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got := spans.Tree(); got != want {
			t.Errorf("with %s the spans are\n%s\nwant\n%s", timings, got, want)
		}
		// Asked at 10 s, its first word at 20 s and answered at 30 s, and the
		// writing ends with it.
		if last := spans.All()[1]; !last.Began.Add(last.Took).Equal(time.Unix(30, 0)) {
			t.Errorf("with %s the writing ended at %v, want with the answer", timings, last.Began.Add(last.Took))
		}
	}
}

// An ask that is stopped or fails while the server reads or writes says
// which of the two it was at and for how long, though the server never says
// its own times: those are the slow asks worth looking at. The clock moves
// on 10 s at every look: asked, at the first word, and at the end.
func TestAnAskCutShortTellsHowFarItCame(t *testing.T) {
	t.Parallel()
	for says, want := range map[string]string{
		"": "read the prompt 10s failed\n",
		`data: {"choices":[{"delta":{"role":"assistant","content":null}}]}` + "\n\n":                              "read the prompt 10s failed\n",
		`data: {"choices":[{"delta":{"content":"ye"}}]}` + "\n\n":                                                 "read the prompt 10s\nwrite the answer 10s failed\n",
		`data: {"choices":[{"delta":{"content":"","reasoning_content":"Is"}}]}` + "\n\n":                          "read the prompt 10s\nwrite the answer 10s failed\n",
		`data: {"choices":[{"delta":{"content":"ye"}}]}` + "\n\n" + `data: {"error":{"message":"gone"}}` + "\n\n": "read the prompt 10s\nwrite the answer 10s failed\n",
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, says) }))
		e := askEngine()
		e.Clock = &stepClock{heldClock: heldClock{armed: make(chan struct{}, 1)}, step: 10 * time.Second}
		ctx, spans := tracetest.On(context.Background(), e.Clock.Now)
		_, err := e.Ask(ctx, Options{LLMURL: server.URL}, Question{Messages: []Message{{"user", "Is it?"}}, MaxTokens: 400})
		server.Close()
		if err == nil {
			t.Fatalf("an answer of %q is whole", says)
		}
		if got := spans.Tree(); got != want {
			t.Errorf("after %q the spans are\n%s\nwant\n%s", says, got, want)
		}
	}
}

// Stopped while it writes, the writing is what was stopped.
func TestAnAskStoppedWhileItWritesSaysSo(t *testing.T) {
	t.Parallel()
	wrote, let := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"ye"}}]}`+"\n\n")
		w.(http.Flusher).Flush()
		<-let
	}))
	defer server.Close()
	defer close(let)
	e := askEngine()
	clock := &stepClock{heldClock: heldClock{armed: make(chan struct{}, 1)}, step: 10 * time.Second}
	e.Clock = &toldClock{stepClock: clock, looks: 2, told: wrote}
	ctx, stop := context.WithCancel(context.Background())
	go func() {
		<-wrote
		stop()
	}()
	ctx, spans := tracetest.On(ctx, clock.Now)
	if _, err := e.Ask(ctx, Options{LLMURL: server.URL}, Question{Messages: []Message{{"user", "Is it?"}}, MaxTokens: 400}); !errors.Is(err, context.Canceled) {
		t.Fatalf("the ask stopped said %v", err)
	}
	if got, want := spans.Tree(), "read the prompt 10s\nwrite the answer 10s stopped\n"; got != want {
		t.Errorf("the spans are\n%s\nwant\n%s", got, want)
	}
}

// toldClock is a clock that says when it was looked at looks times.
type toldClock struct {
	*stepClock
	looks int32
	seen  atomic.Int32
	told  chan struct{}
}

func (c *toldClock) Now() time.Time {
	if c.seen.Add(1) == c.looks {
		defer close(c.told)
	}
	return c.stepClock.Now()
}

func TestAskSaysWhatTheServerRefused(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"message":"the context is full"}}`)
	}))
	defer server.Close()
	_, err := askEngine().Ask(context.Background(), Options{LLMURL: server.URL}, Question{MaxTokens: 10})
	if err == nil || !strings.Contains(err.Error(), "the context is full") {
		t.Errorf("err %v, want what the server said", err)
	}
}

func TestAskRefusesAnAnswerCutShort(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"{\"sc"}}]}`+"\n\n")
	}))
	defer server.Close()
	_, err := askEngine().Ask(context.Background(), Options{LLMURL: server.URL}, Question{MaxTokens: 10})
	if err == nil || !strings.Contains(err.Error(), "before it was finished") {
		t.Errorf("err %v, want an answer cut short", err)
	}
}

// heldClock is a clock whose waits run when the test says.
type heldClock struct {
	mu    sync.Mutex
	waits []func()
	armed chan struct{}
}

func (c *heldClock) Now() time.Time { return time.Unix(0, 0) }

func (c *heldClock) AfterFunc(_ time.Duration, f func()) func() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.waits = append(c.waits, f)
	select {
	case c.armed <- struct{}{}:
	default:
	}
	return func() bool { return true }
}

func (c *heldClock) last() func() {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.waits[len(c.waits)-1]
}

// An ask gives up on a server that says nothing, and the server goes,
// though the app keeps its model, so the next ask gets one that answers.
func TestAskGivesUpOnAServerThatSaysNothing(t *testing.T) {
	t.Parallel()
	arrived := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The server hears the ask called off only once it read the
		// whole request.
		_, _ = io.Copy(io.Discard, r.Body)
		close(arrived)
		<-r.Context().Done()
	}))
	defer server.Close()
	s := useStandIn(t)
	launch := s.machine.host.launch
	s.machine.host.launch = func(e *Engine, ctx context.Context, m LocalModel, size int) (llamaServer, error) {
		up, err := launch(e, ctx, m, size)
		up.url = server.URL
		return up, err
	}
	s.machine.host.keepOnly(gemma.Model)
	e := s.engine()
	clock := &heldClock{armed: make(chan struct{}, 1)}
	e.Clock = clock
	done := make(chan error, 1)
	go func() {
		_, err := e.askLocal(context.Background(), gemma, Question{MaxTokens: 10})
		done <- err
	}()
	<-arrived
	clock.last()()
	if err := <-done; !errors.Is(err, ErrStalled) {
		t.Errorf("err %v, want a stalled server", err)
	}
	if s.started.Load() != 1 || s.running.Load() != 0 {
		t.Errorf("%d started, %d running: want the one that says nothing stopped", s.started.Load(), s.running.Load())
	}
}

func TestAskContextGrowsWithThePrompt(t *testing.T) {
	t.Parallel()
	small := askContext(Question{Messages: []Message{{"user", "a story"}}, MaxTokens: 300})
	if small != warmContext {
		t.Errorf("a short question takes %d, want the context the model is kept with, %d", small, warmContext)
	}
	big := askContext(Question{Messages: []Message{{"user", strings.Repeat("word ", 20000)}}, MaxTokens: 2000})
	if big != 2*warmContext {
		t.Errorf("100,000 letters take %d, want %d", big, 2*warmContext)
	}
	huge := askContext(Question{Messages: []Message{{"user", strings.Repeat("word ", 200000)}}, MaxTokens: 2000})
	if huge != contextCeiling {
		t.Errorf("a million letters take %d, want the ceiling %d", huge, contextCeiling)
	}
}

// A question of PromptRoom's letters finds the model as it is loaded,
// and one letter more than that takes a context twice the size, so
// what holds an ask to PromptRoom holds it to the model as it is.
func TestPromptRoomIsTheMostThatFitsTheModelAsLoaded(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ answer, think int }{{300, 0}, {2000, 512}, {4000, 512}} {
		room := PromptRoom(c.answer, c.think)
		ask := func(letters int) int {
			half := letters / 2
			return askContext(Question{Messages: []Message{{"system", strings.Repeat("s", half)}, {"user", strings.Repeat("ü", letters-half)}},
				MaxTokens: c.answer, Think: c.think})
		}
		if got := ask(room); got != warmContext {
			t.Errorf("%d letters beside %d and %d take %d, want %d", room, c.answer, c.think, got, warmContext)
		}
		// A letter more is a token more only every few letters, so the
		// next whole token over is what must not fit.
		if got := ask(room + 4); got != 2*warmContext {
			t.Errorf("%d letters beside %d and %d take %d, want %d", room+4, c.answer, c.think, got, 2*warmContext)
		}
	}
	if PromptRoom(warmContext, 0) != 0 {
		t.Error("an answer as big as the context leaves room for letters")
	}
}

// FuzzReadAnswer reads what a server streams, which is untrusted: it
// never panics, and an answer it gives was finished.
func FuzzReadAnswer(f *testing.F) {
	var b strings.Builder
	streamed(&b, `{"picks":[1,2]}`)
	f.Add(b.String())
	f.Add("data: {\"choices\":[],\"timings\":{\"draft_n\":3,\"draft_n_accepted\":9}}\n")
	f.Add("data: {\"error\":{\"message\":\"no\"}}\n")
	f.Add("data: [DONE]\n")
	f.Add("data: {\"choices\":[{\"delta\":{\"content\":null},\"finish_reason\":\"length\"}]}\n")
	f.Add(sure("right", map[string]float64{"right": 0.6, "wrong": 0.4}) + "data: [DONE]\n")
	f.Fuzz(func(t *testing.T, s string) {
		a, err := readAnswer(strings.NewReader(s), func() {}, func() {})
		if err == nil && len(a.Text) > maxAnswer {
			t.Errorf("an answer of %d bytes", len(a.Text))
		}
		for _, of := range odds(a.written, []string{"right", "wrong", "unsaid"}) {
			sum := 0.0
			for _, p := range of {
				if !(p >= 0 && p <= 1) {
					t.Errorf("odds of %v", of)
				}
				sum += p
			}
			if !(sum > 0.999 && sum < 1.001) {
				t.Errorf("odds of %v add up to %v", of, sum)
			}
		}
	})
}

// A model asked and not kept loaded stays a while after its answer, so a
// run that asks one question after another loads it once.
func TestAModelAskedStaysForTheNextQuestion(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		streamed(w, `{"same":true}`)
	}))
	defer srv.Close()
	s := useStandIn(t)
	launch := s.machine.host.launch
	s.machine.host.launch = func(e *Engine, ctx context.Context, m LocalModel, size int) (llamaServer, error) {
		up, err := launch(e, ctx, m, size)
		up.url = srv.URL
		return up, err
	}
	idle := idleInHand(s.machine)
	q := Question{Messages: []Message{{Role: "user", Content: "Same news?"}}, MaxTokens: 20}
	for range 2 {
		if _, err := s.engine().askLocal(context.Background(), gemma, q); err != nil {
			t.Fatal(err)
		}
	}
	if kept := idle.kept(); kept != askKeep || s.started.Load() != 1 || s.running.Load() != 1 {
		t.Errorf("kept for %s, %d started, %d running, want %s, one and one", kept, s.started.Load(), s.running.Load(), askKeep)
	}
}

func TestAskLetsTheModelThinkAsLongAsTheQuestionAllows(t *testing.T) {
	t.Parallel()
	var asked map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&asked)
		// The thinking comes as its own part of the stream, and is no
		// part of the answer.
		chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"reasoning_content": "Tim's note asks for the date first."}}}})
		fmt.Fprintf(w, "data: %s\n\n", chunk)
		streamed(w, `{"drafts":[]}`)
	}))
	defer server.Close()
	a, err := askEngine().Ask(context.Background(), Options{LLMURL: server.URL}, Question{
		Messages: []Message{{"user", "Draft."}}, MaxTokens: 300, Think: 512,
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Text != `{"drafts":[]}` {
		t.Errorf("answer %q, want the JSON alone, without the thinking", a.Text)
	}
	if asked["reasoning_budget_tokens"] != 512.0 || asked["max_tokens"] != 812.0 {
		t.Errorf("asked to think %v and write %v, want 512 and 812, the answer's room after the thinking", asked["reasoning_budget_tokens"], asked["max_tokens"])
	}
	if askContext(Question{Messages: []Message{{"user", "a story"}}, MaxTokens: 300, Think: 512}) != warmContext {
		t.Error("a short question that thinks a little takes more than the context the model is kept with")
	}
	// A question that fits the context the model is kept with only
	// without its thinking is given more room: the thinking is written
	// into the context too.
	near := Question{Messages: []Message{{"user", strings.Repeat("word ", 9800)}}, MaxTokens: 1000}
	if askContext(near) != warmContext {
		t.Fatalf("the question takes %d without thinking, want %d", askContext(near), warmContext)
	}
	near.Think = 2048
	if askContext(near) != 2*warmContext {
		t.Errorf("the question that thinks takes %d, want %d", askContext(near), 2*warmContext)
	}
}

// One model in the memory answers with the layer a training made and without:
// each question says which it wants, and a model with no layer is told of none.
func TestAQuestionSaysWhetherItWantsTheLayer(t *testing.T) {
	t.Parallel()
	var asked struct {
		Lora []struct{ ID, Scale int }
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Lora = nil
		_ = json.NewDecoder(r.Body).Decode(&asked)
		streamed(w, `{}`)
	}))
	defer srv.Close()
	s := useStandIn(t)
	launch := s.machine.host.launch
	s.machine.host.launch = func(e *Engine, ctx context.Context, m LocalModel, size int) (llamaServer, error) {
		up, err := launch(e, ctx, m, size)
		up.url = srv.URL
		return up, err
	}
	taught := LocalModel{Model: "gemma", Learned: "/write-3.gguf"}
	for i, c := range []struct {
		model   LocalModel
		learned bool
		want    string
	}{
		{taught, true, "[{0 1}]"},
		{taught, false, "[{0 0}]"},
		{gemma, true, "[]"},
	} {
		q := Question{Messages: []Message{{Role: "user", Content: "Write."}}, MaxTokens: 20, Learned: c.learned}
		a, err := s.engine().askLocal(t.Context(), c.model, q)
		if err != nil {
			t.Fatal(err)
		}
		if by := map[bool]string{true: "write-3.gguf"}[c.learned && c.model == taught]; a.Learned != by {
			t.Errorf("%d: the answer is by %q, want %q", i, a.Learned, by)
		}
		if got := fmt.Sprint(asked.Lora); got != c.want {
			t.Errorf("%d: the server was told %s, want %s", i, got, c.want)
		}
	}
	if s.started.Load() != 2 {
		t.Errorf("the model was started %d times, want once for each layer", s.started.Load())
	}
}
