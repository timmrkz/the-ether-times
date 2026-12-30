package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ethertimes/engine/reader"
	"ethertimes/engine/runes"
	"ethertimes/engine/trace"
)

// The reading model, which marks the words of a sentence that answer a question, see the
// package reader. It is a server beside the language model as the embedding model is, held,
// shared and stopped the same way, see modelHost.embed, and it is up in well under a second.

// ReadingModel is the model that marks the words of a sentence that answer a question.
func ReadingModel() LanguageModel {
	return LanguageModel{
		Name:     "minilm-uncased-squad2-f16.gguf",
		Title:    "MiniLM SQuAD2",
		Maker:    "deepset",
		About:    "Marks the words of a sentence that answer a question of research. It can't write.",
		Download: reader.SourceBytes,
		URL:      reader.Source,
		MadeFrom: reader.SourceSHA256,
		Make:     reader.Make,
		SHA256:   "c4b6ab73cecc98c27771e0bd80e08b02819697759f029d0f0fbc5f574dae79e6",
	}
}

// ReadingDir is the reading model's folder, in the models folder, of its own as
// EmbeddingDir is.
func ReadingDir() string { return filepath.Join(ModelsDir(), "reading") }

// ErrNoReadingModel is a reading model that is not on this Mac.
var ErrNoReadingModel = fmt.Errorf("the reading model is not on this computer: %w", os.ErrNotExist)

// makeModel turns the file at path, which is what the maker of m publishes, into the one
// llama-server reads, once that is the one its SHA-256 says.
func makeModel(path string, m LanguageModel) error {
	made := path + ".made"
	defer os.Remove(made)
	if err := func() error {
		from, err := os.Open(path)
		if err != nil {
			return err
		}
		defer from.Close()
		info, err := from.Stat()
		if err != nil {
			return err
		}
		to, err := os.Create(made)
		if err != nil {
			return err
		}
		sum := sha256.New()
		if err := m.Make(from, info.Size(), io.MultiWriter(to, sum)); err != nil {
			to.Close()
			return err
		}
		if got := hex.EncodeToString(sum.Sum(nil)); !strings.EqualFold(got, m.SHA256) {
			to.Close()
			return fmt.Errorf("it should be %s and came to %s", m.SHA256, got)
		}
		return to.Close()
	}(); err != nil {
		return renderErr("%s could not be made ready: %s", m.Title, err)
	}
	return os.Rename(made, path)
}

// Reading is a hold on the reading model's server, asked as often as its holder wants
// until Stop, see Embedding.
type Reading struct{ on *Embedding }

// StartReading holds the reading model's server, started if none runs, until Stop is
// called, as StartEmbedding does.
func (e *Engine) StartReading(ctx context.Context, server string) (*Reading, error) {
	path := filepath.Join(ReadingDir(), ReadingModel().Name)
	on, err := e.holdSmall(ctx, "start the reading model", LocalModel{Server: server, Model: path, Embeddings: true, Reads: true})
	if err != nil {
		return nil, err
	}
	return &Reading{on}, nil
}

// Stop lets the server go, which stops it once nobody else holds it.
func (r *Reading) Stop() { r.on.Stop() }

// Read marks in each of sentences the words that fit question best, and says how sure it
// is that they answer it, in the order given. The bytes are always of the very sentence.
// by is the last step the user's marks taught, nil for the maker's.
func (r *Reading) Read(ctx context.Context, by *reader.Layer, question string, sentences []string) (marks []reader.Mark, err error) {
	ctx, step := trace.Start(ctx, "ask the reading model", trace.Int("sentences", len(sentences)))
	defer step.EndWith(&err)
	asks, out := make([]reader.Ask, len(sentences)), make([]reader.Mark, len(sentences))
	for i, s := range sentences {
		asks[i] = reader.NewAsk(question, s)
	}
	err = r.states(ctx, asks, func(i int, states [][]float64) (err error) {
		out[i], err = asks[i].Mark(states, by)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Lessons are the answers of asked as the last step learns from them, see reader.Learn.
// One whose words no piece of its sentence has is left out.
func (r *Reading) Lessons(ctx context.Context, asked []reader.Asked) (lessons []reader.Lesson, err error) {
	ctx, step := trace.Start(ctx, "read the marks", trace.Int("marks", len(asked)))
	defer step.EndWith(&err)
	asks := make([]reader.Ask, len(asked))
	for i, a := range asked {
		asks[i] = reader.NewAsk(a.Question, a.Sentence)
	}
	all, had := make([]reader.Lesson, len(asked)), make([]bool, len(asked))
	err = r.states(ctx, asks, func(i int, states [][]float64) (err error) {
		all[i], had[i], err = asks[i].Lesson(states, asked[i].From, asked[i].To)
		return err
	})
	if err != nil {
		return nil, err
	}
	for i, l := range all {
		if had[i] {
			lessons = append(lessons, l)
		}
	}
	return lessons, nil
}

// states asks the server about each of asks, a batch at a time, and hands take the states
// of each by its place in asks.
func (r *Reading) states(ctx context.Context, asks []reader.Ask, take func(i int, states [][]float64) error) error {
	s, err := r.on.held(ctx)
	if err != nil {
		return err
	}
	for start := 0; start < len(asks); start += embedBatch {
		some := asks[start:min(start+embedBatch, len(asks))]
		raw, err := r.on.e.statesAt(ctx, s.url, some)
		if err == nil {
			err = eachState(raw, len(some), func(i int, states [][]float64) error { return take(start+i, states) })
		}
		if err != nil {
			if ctx.Err() == nil {
				r.on.e.host.failed(s)
			}
			return err
		}
	}
	return nil
}

// statesAt asks the server at url about asks. The pieces go by their numbers, so nothing in
// a page's sentence is read as a sign to the model, and the states come as they are, which
// the last step was made for.
func (e *Engine) statesAt(ctx context.Context, url string, asks []reader.Ask) ([]byte, error) {
	pieces := make([][]int, len(asks))
	for i, a := range asks {
		pieces[i] = a.Pieces
	}
	return e.askSmall(ctx, "the reading model", url, "/embeddings", map[string]any{"content": pieces, "embd_normalize": -1})
}

// eachState reads the answer of llama-server's /embeddings for so many asks and hands take
// each: by its index, a state for each of its pieces. Anything else is no answer.
func eachState(raw []byte, asks int, take func(i int, states [][]float64) error) error {
	var answer []struct {
		Index  int         `json:"index"`
		States [][]float64 `json:"embedding"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return renderErr("the reading model's answer could not be read: %s", runes.Scrub(err.Error(), 200))
	}
	if len(answer) != asks {
		return renderErr("the reading model gave %d answers for %d sentences", len(answer), asks)
	}
	had := make([]bool, asks)
	for _, a := range answer {
		if a.Index < 0 || a.Index >= asks || had[a.Index] {
			return renderErr("the reading model answered about no sentence it was asked about")
		}
		had[a.Index] = true
		if err := take(a.Index, a.States); err != nil {
			return err
		}
	}
	return nil
}
