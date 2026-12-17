package engine

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/afero"
)

// The embedding server is asked each text as it was given, its
// instruction in it and not ended, and its points come back of unit length, in
// the order of the texts, whatever order it gave them in.
func TestEmbeddingsComeBackInOrderAndOfUnitLength(t *testing.T) {
	t.Parallel()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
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
