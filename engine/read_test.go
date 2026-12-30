package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/reader"
	"ethertimes/engine/runlog"
	"ethertimes/engine/trace/tracetest"
)

// readStates is how many numbers the reading model gives for a piece.
const readStates = 384

// statesAnswer is an answer of the reading model's server about asks of so many pieces, the
// last first, as the server may give them.
func statesAnswer(t testing.TB, pieces ...int) []byte {
	type one struct {
		Index  int         `json:"index"`
		States [][]float64 `json:"embedding"`
	}
	var out []one
	for i := len(pieces) - 1; i >= 0; i-- {
		states := make([][]float64, pieces[i])
		for j := range states {
			states[j] = make([]float64, readStates)
		}
		out = append(out, one{i, states})
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// The reading model is started once for as many questions as its holder has, is asked by
// the numbers of the pieces with the key of its server, a batch at a time, and is stopped once. The mark of each
// sentence is of its very own bytes.
func TestTheReadingModelIsAskedInBatches(t *testing.T) {
	t.Parallel()
	var asked []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Content [][]int `json:"content"`
			As      int     `json:"embd_normalize"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || r.URL.Path != "/embeddings" || body.As != -1 {
			t.Errorf("asked %s for %+v, %v", r.URL.Path, body, err)
		}
		if r.Header.Get("Authorization") != "Bearer of its own" {
			t.Error("asked without the key of its server")
		}
		asked = append(asked, len(body.Content))
		pieces := make([]int, len(body.Content))
		for i, c := range body.Content {
			pieces[i] = len(c)
		}
		w.Write(statesAnswer(t, pieces...))
	}))
	defer srv.Close()
	m := NewMachine(afero.NewMemMapFs())
	m.llama.keys.Store(srv.URL, "of its own")
	starts, stops := 0, 0
	m.host.launch = func(_ *Engine, _ context.Context, on LocalModel, _ int) (llamaServer, error) {
		if !on.Embeddings || !on.Reads {
			t.Errorf("started %+v", on)
		}
		starts++
		return llamaServer{url: srv.URL, stop: func() { stops++ }}, nil
	}
	e := NewEngine(runlog.New(io.Discard, false, false), m)
	ctx, spans := tracetest.On(context.Background(), func() time.Time { return time.Time{} })
	held, err := e.StartReading(ctx, "llama-server")
	if err != nil {
		t.Fatal(err)
	}
	sentences := make([]string, embedBatch+1)
	for i := range sentences {
		sentences[i] = strings.Repeat("Aave ", i) + "paid."
	}
	marks, err := held.Read(ctx, nil, "Who paid?", sentences)
	if err != nil || len(marks) != len(sentences) {
		t.Fatalf("%d marks for %d sentences, %v", len(marks), len(sentences), err)
	}
	for i, m := range marks {
		if m.Words(sentences[i]) == "" {
			t.Errorf("%+v marks nothing in %q", m, sentences[i])
		}
	}
	if marks, err := held.Read(ctx, nil, "Who paid?", nil); err != nil || len(marks) != 0 {
		t.Errorf("no sentence gave %v, %v", marks, err)
	}
	held.Stop()
	held.Stop()
	if starts != 1 || stops != 1 || fmt.Sprint(asked) != fmt.Sprint([]int{embedBatch, 1}) {
		t.Errorf("started %d times, stopped %d times and asked %v at once", starts, stops, asked)
	}
	want := fmt.Sprintf("start the reading model\nask the reading model sentences=%d\nask the reading model sentences=0\n", len(sentences))
	if got := spans.Tree(); got != want {
		t.Errorf("the spans are\n%s\nwant\n%s", got, want)
	}
}

// marksOf is what the maker's step makes of an answer for asks.
func marksOf(raw []byte, asks []reader.Ask) ([]reader.Mark, error) {
	out := make([]reader.Mark, len(asks))
	return out, eachState(raw, len(asks), func(i int, states [][]float64) (err error) {
		out[i], err = asks[i].Mark(states, nil)
		return err
	})
}

// An answer that isn't a state for each piece of each sentence is no answer.
func TestAReadingAnswerOfTheWrongShapeIsRefused(t *testing.T) {
	t.Parallel()
	asks := []reader.Ask{reader.NewAsk("Who?", "Aave."), reader.NewAsk("Who?", "Aave did.")}
	one, two := len(asks[0].Pieces), len(asks[1].Pieces)
	if _, err := marksOf(statesAnswer(t, one, two), asks); err != nil {
		t.Fatal(err)
	}
	whole := string(statesAnswer(t, one, two))
	for name, raw := range map[string]string{
		"one answer":     string(statesAnswer(t, one)),
		"three":          string(statesAnswer(t, one, two, two)),
		"a piece short":  string(statesAnswer(t, one, two-1)),
		"twice the same": strings.Replace(whole, `"index":1`, `"index":0`, 1),
		"none it asked":  strings.Replace(whole, `"index":1`, `"index":2`, 1),
		"before it":      strings.Replace(whole, `"index":1`, `"index":-1`, 1),
		"no JSON":        "not json",
		"nothing":        "null",
	} {
		if m, err := marksOf([]byte(raw), asks); err == nil {
			t.Errorf("%s was read as %v", name, m)
		}
	}
}

// FuzzReadMarks reads what the reading model's server answers, which is untrusted: it
// never panics, and what it marks is of the sentence.
func FuzzReadMarks(f *testing.F) {
	const sentence = "Zürich pays."
	ask := reader.NewAsk("Who pays?", sentence)
	f.Add(string(statesAnswer(f, len(ask.Pieces))))
	f.Add(`[{"index":0,"embedding":[[1e308,1e308]]}]`)
	f.Add(`[{"index":-1}]`)
	f.Fuzz(func(t *testing.T, raw string) {
		marks, err := marksOf([]byte(raw), []reader.Ask{ask})
		if err == nil && (len(marks) != 1 || marks[0].Words(sentence) == "") {
			t.Errorf("%v came out of %q", marks, raw)
		}
	})
}

// The reading model is pinned: its address names a commit, and the file fetched and the
// file made of it a checksum each.
func TestTheReadingModelIsPinned(t *testing.T) {
	t.Parallel()
	m := ReadingModel()
	if !strings.Contains(m.URL, "/resolve/934656cdda79824eabf503ed56e15c01ddbdbe3f/") || len(m.SHA256) != 64 || len(m.MadeFrom) != 64 || m.Make == nil || m.Download <= 0 {
		t.Errorf("the reading model is %+v, want a commit, two checksums and a size", m)
	}
	if _, ok := LanguageModelByName(m.Name); ok || ReadingDir() == EmbeddingDir() {
		t.Error("the reading model is offered as another")
	}
}

// Its server gives a state for every piece, which the embedding model's does not.
//
// On the real disk: the stand-in llama-server is a program that is run, and its log is a file.
func TestTheReadingServerGivesAStateForEveryPiece(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for llama-server is a shell script")
	}
	dir := t.TempDir()
	if out := launchStandInWith(t, dir, LocalModel{Model: "model.gguf", Embeddings: true, Reads: true}, nil); !strings.Contains(out, " --pooling none ") {
		t.Errorf("the reading model's server was started with %q", out)
	}
	if out := launchStandInFor(t, dir, true); !strings.Contains(out, " --pooling last ") {
		t.Errorf("the embedding model's server was started with %q", out)
	}
}

// What the maker publishes is fetched, checked and made into the model. Only the model is
// left, and nothing is where either is another file than expected.
//
// On the real disk: a model is downloaded to the folder llama-server loads it from.
func TestAModelIsMadeOfWhatItsMakerPublishes(t *testing.T) {
	published, made := []byte("what the maker publishes"), ggufBytes(64)
	sum := func(b []byte) string {
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:])
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(published)
	}))
	defer srv.Close()
	right := LanguageModel{Name: "reads.gguf", Title: "Reads", URL: srv.URL, Download: int64(len(published)),
		MadeFrom: sum(published), SHA256: sum(made),
		Make: func(from io.ReaderAt, size int64, to io.Writer) error {
			b, err := io.ReadAll(io.NewSectionReader(from, 0, size))
			if err != nil || !bytes.Equal(b, published) {
				t.Errorf("made of %q, %v", b, err)
			}
			_, err = to.Write(made)
			return err
		}}
	for name, c := range map[string]struct {
		change func(*LanguageModel)
		here   int // the model, and the record of what it was checked for
	}{
		"as published":       {func(*LanguageModel) {}, 2},
		"another published":  {func(m *LanguageModel) { m.MadeFrom = sum(made) }, 0},
		"another made":       {func(m *LanguageModel) { m.SHA256 = sum(published) }, 0},
		"it can not be made": {func(m *LanguageModel) { m.Make = func(io.ReaderAt, int64, io.Writer) error { return errors.New("no") } }, 0},
	} {
		t.Run(name, func(t *testing.T) {
			dir, m := t.TempDir(), right
			c.change(&m)
			err := online().InstallLanguageModel(context.Background(), runlog.New(io.Discard, false, false), m, dir)
			left, _ := os.ReadDir(dir)
			if (err == nil) != (c.here > 0) || len(left) != c.here || m.Installed(dir) != (c.here > 0) {
				t.Errorf("%v, and %d files are left", err, len(left))
			}
		})
	}
}
