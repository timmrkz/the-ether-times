package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"ethertimes/engine/runes"
	"ethertimes/engine/trace"
)

// The embedding model, which says what a text means as a point in a
// space of numbers, so two items that tell one piece of news in other
// words land close together. Grouping asks it, and after the drafts
// whether each story could wait, see stories.Editor.Embed, and the
// language model never does: llama-server gives embeddings only
// when it is started for them, and then gives nothing else, so the same
// model cannot chat and embed in one server. It is small, about 0.6 GB,
// and runs in a llama-server of its own for as long as one call of
// Embed takes, or while a Collect reads its sources, see Embedding,
// beside the language model, the one exception to one model at a time,
// see modelHost. The host starts it and knows each one running, so
// quitting stops it with the language model, see modelHost.embed.

// EmbeddingModel is the model grouping asks what items mean.
func EmbeddingModel() LanguageModel {
	return LanguageModel{
		Name:  "Qwen3-Embedding-0.6B-Q8_0.gguf",
		Title: "Qwen3 Embedding 0.6B",
		Maker: "Alibaba",
		About: "Says which items tell the same news in other words, so they are grouped into one story, and which are not about crypto, so they are set aside.",
		// Read off the file through the Hugging Face API, at the commit
		// the address names.
		Download: 639150592,
		URL:      "https://huggingface.co/Qwen/Qwen3-Embedding-0.6B-GGUF/resolve/370f27d7550e0def9b39c1f16d3fbaa13aa67728/Qwen3-Embedding-0.6B-Q8_0.gguf",
		SHA256:   "06507c7b42688469c4e7298b0a1e16deff06caf291cf0a5b278c308249c3e439",
	}
}

// EmbeddingDir is the embedding model's folder, in the models folder.
// It is a folder of its own, so the language model is still the only
// model file in the models folder, which is how the app finds it when
// none is named, see DefaultLocalModel.
func EmbeddingDir() string { return filepath.Join(ModelsDir(), "embedding") }

// embedContext is the context the embedding server is started with, and
// its batch: a text is embedded whole, in one batch.
const embedContext = 8192

// embedRunes is the most of a text that is embedded, its instruction
// with it: a guard, since the one who asks cuts its text to what is
// worth reading, see stories.Meant.
const embedRunes = 3000

// embedBatch is how many texts one request carries.
const embedBatch = 16

// embedSlots is how many texts the server may read at once: all of one
// request, as many as fit in one batch of embedContext tokens, and the
// rest in the next. With one slot it read them one after another, about
// 44 ms a text on the Mac in a report of 15 December 2026, see issue 141.
const embedSlots = embedBatch

// embedWay is the way the engine asks the embedding model, beyond its
// weights: the server's flags, its pooling, and what embedAt does to a
// text. It is counted up whenever one of them changes, so the points
// kept from before are asked again, see Embedder. Way 2 reads the
// texts of a request together, see embedSlots.
const embedWay = 2

// Embedder names what makes the points: the embedding model's weights,
// by the hash of its file, and the way the engine asks it. Points kept
// on the disk are read again only by the same, see stories.Editor.
func Embedder() string {
	return fmt.Sprintf("%s way %d runes %d", EmbeddingModel().SHA256, embedWay, embedRunes)
}

// The model reads a text's meaning off its last token, the end of text.
// llama-server adds that token itself, as the model's file asks: a text
// ended with it too reached the model ending twice, which the server's
// warning in a report of 15 December 2026 showed.

// Embed gives each text its point, of unit length, in the order given.
// Each text comes with its instruction, as the model's maker asks:
// Instruct, the task, then Query and the text. What is asked is the
// asker's, so one start of the server answers texts of several tasks,
// see stories.Meant. It starts the embedding model's server, asks it,
// and stops it.
func (e *Engine) Embed(ctx context.Context, server string, texts []string) ([][]float32, error) {
	m, err := e.StartEmbedding(ctx, server)
	if err != nil {
		return nil, err
	}
	defer m.Stop()
	return m.Embed(ctx, texts)
}

// Embedding is the embedding model's server, started once and asked
// as often as its holder wants until Stop: a Collect asks it about each
// source's new items while the others are still read, see
// stories.Ahead, and a start, about 0.7 s on the Mac, is paid once
// rather than for every source.
type Embedding struct {
	e    *Engine
	url  string
	stop func()
}

// StartEmbedding starts the embedding model's server, which runs until
// Stop is called: ctx bounds only the start, so whoever starts it stops
// it. The model host starts it, under the guard that quitting holds, so
// the app stops it with the language model, see modelHost.embed.
func (e *Engine) StartEmbedding(ctx context.Context, server string) (*Embedding, error) {
	path := filepath.Join(EmbeddingDir(), EmbeddingModel().Name)
	ctx, s := trace.Start(ctx, "start the embedding model")
	url, stop, err := e.host.embed(e, ctx, LocalModel{Server: server, Model: path, Embeddings: true})
	s.End(err)
	if err != nil {
		return nil, err
	}
	return &Embedding{e: e, url: url, stop: stop}, nil
}

// launchEmbedding starts the embedding model's server at m, once its
// file is there and is the file its checksum says, see launchFor.
func (e *Engine) launchEmbedding(ctx context.Context, m LocalModel, size int) (llamaServer, error) {
	model := EmbeddingModel()
	if !model.Installed(EmbeddingDir()) {
		return llamaServer{}, ErrNoEmbeddingModel
	}
	if err := e.checkModel(m.Model, EmbeddingDir(), model); err != nil {
		return llamaServer{}, err
	}
	return e.startServer(ctx, m, size)
}

// An embedServer is an embedding model's server the host started, see
// modelHost.embed.
type embedServer struct {
	// stop stops it, nil while it loads.
	stop func()
	// loaded is closed when its start has ended, up or not.
	loaded chan struct{}
}

// embed starts the embedding model's server m beside the language
// model, with what stops it. It is no model of the host's one at a time,
// but it starts under the host's guard: none starts once the app quits,
// host.closed, a start under way ends when the app stops the models,
// host.down, and StopModels stops every one running and waits for every
// start. Grouping, research and drafting start it on contexts quitting
// never ends, and one left running held its memory until the app
// started again, issue 235.
func (host *modelHost) embed(e *Engine, ctx context.Context, m LocalModel) (string, func(), error) {
	host.mu.Lock()
	if host.closed {
		host.mu.Unlock()
		return "", nil, ErrCancelled
	}
	s := &embedServer{loaded: make(chan struct{})}
	if host.embeds == nil {
		host.embeds = map[*embedServer]struct{}{}
	}
	host.embeds[s] = struct{}{}
	down := host.downLocked()
	host.mu.Unlock()

	loading, cancel := context.WithCancel(ctx)
	unwatch := context.AfterFunc(down, cancel)
	up, err := host.launchFor(e, loading, m, embedContext)
	unwatch()
	cancel()

	host.mu.Lock()
	defer host.mu.Unlock()
	defer close(s.loaded)
	if err == nil && down.Err() != nil {
		// Up only once the app stopped the models, as it quits.
		up.stop()
		err = ErrCancelled
	}
	if err != nil {
		delete(host.embeds, s)
		return "", nil, err
	}
	s.stop = sync.OnceFunc(up.stop)
	return up.url, func() {
		host.mu.Lock()
		delete(host.embeds, s)
		host.mu.Unlock()
		s.stop()
	}, nil
}

// Embed gives each text its point, as Engine.Embed does, from the
// server m started.
func (m *Embedding) Embed(ctx context.Context, texts []string) (points [][]float32, err error) {
	ctx, s := trace.Start(ctx, "ask the embedding model", trace.Int("texts", len(texts)))
	defer func() { s.End(err) }()
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += embedBatch {
		batch := texts[start:min(start+embedBatch, len(texts))]
		points, err := m.e.embedAt(ctx, m.url, batch)
		if err != nil {
			return nil, err
		}
		out = append(out, points...)
	}
	return out, nil
}

// Stop stops the server.
func (m *Embedding) Stop() { m.stop() }

// ErrNoEmbeddingModel is an embedding model that is not on this Mac.
var ErrNoEmbeddingModel = fmt.Errorf("the embedding model is not on this computer: %w", os.ErrNotExist)

// embedAt asks the server at url for the points of texts.
func (e *Engine) embedAt(ctx context.Context, url string, texts []string) ([][]float32, error) {
	input := make([]string, len(texts))
	for i, t := range texts {
		// A text that spells a special token, <|endoftext|> or the
		// like, would be read as one: the server parses them.
		input[i] = strings.ReplaceAll(runes.Prefix(t, embedRunes), "<|", "< |")
	}
	body, err := json.Marshal(map[string]any{"input": input})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	e.authorize(request, url)
	response, err := e.localClient().Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, renderErr("the embedding model did not answer: %s", runes.Scrub(err.Error(), 200))
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, embedAnswerMost))
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		return nil, renderErr("the embedding model reported an error: %s", runes.Scrub(refusal(response.StatusCode, raw), 400))
	}
	return readPoints(raw, len(texts))
}

// embedAnswerMost is the most an answer may be: 16 points of a few
// thousand numbers, written out, are a few megabytes.
const embedAnswerMost = 64 << 20

// readPoints reads the answer of llama-server's /v1/embeddings for want
// texts: one point a text, by its index, all of one length, each made of
// unit length. Anything else is no answer.
func readPoints(raw []byte, want int) ([][]float32, error) {
	var answer struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return nil, renderErr("the embedding model's answer could not be read: %s", runes.Scrub(err.Error(), 200))
	}
	if len(answer.Data) != want {
		return nil, renderErr("the embedding model gave %d points for %d texts", len(answer.Data), want)
	}
	out := make([][]float32, want)
	size := -1
	for _, d := range answer.Data {
		if d.Index < 0 || d.Index >= want || out[d.Index] != nil {
			return nil, renderErr("the embedding model gave a point for no text it was asked about")
		}
		if size < 0 {
			size = len(d.Embedding)
		}
		if len(d.Embedding) == 0 || len(d.Embedding) != size {
			return nil, renderErr("the embedding model gave points of different lengths")
		}
		sum := 0.0
		for _, x := range d.Embedding {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return nil, renderErr("the embedding model gave a point that is no number")
			}
			sum += x * x
		}
		if sum == 0 || math.IsInf(sum, 0) {
			return nil, renderErr("the embedding model gave a point of no length it can measure")
		}
		norm := math.Sqrt(sum)
		p := make([]float32, size)
		for i, x := range d.Embedding {
			p[i] = float32(x / norm)
		}
		out[d.Index] = p
	}
	return out, nil
}
