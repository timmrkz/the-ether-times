package engine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ethertimes/engine/num"
	"ethertimes/engine/runes"
	"ethertimes/engine/trace"
)

// ---------------------------------------------------------------------------
// Asking the local model for an answer in JSON
//
// The judge and the drafting ask the model on this Mac one thing at a
// time and want JSON back that fits a schema. llama-server turns the schema into a grammar the model cannot
// write outside of, see response_format in its README. Whoever asked
// still checks what comes back, because the grammar may leave out a limit
// of the schema, and an answer may stop at its most tokens.
//
// The answer is streamed, so a server that hangs is seen: it speaks all
// the time while it works, and two minutes of nothing is a server that
// stopped. Frame Fairy's askLocal and Speaker Trail's AskFor, for an
// answer in JSON, with no thinking before it unless the question asks
// for some, Question.Think.
// ---------------------------------------------------------------------------

// Message is one turn of a conversation with the model.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Question is one ask of the model.
type Question struct {
	Messages []Message
	// Schema is the JSON Schema the answer is held to.
	Schema json.RawMessage
	// MaxTokens is the most the answer may take, after the thinking.
	MaxTokens int
	// Think is the most tokens the model may think for before it
	// answers, 0 for no thinking. The server ends the thinking there, and
	// the answer's grammar starts after it, so the schema still holds.
	Think int
	// Seed and Temperature sample the answer, the server's own when Seed
	// is 0 and Temperature nil.
	Seed        int64
	Temperature *float64
	// Choices are the words, or the whole numbers, to say how sure the
	// model was of, wherever the answer holds one of them, see
	// Answer.Odds, nil for none.
	Choices []string
	// Learned has the model answer with the layer it wears, see
	// Machine.Learned, where there is one. Every other question is answered without it.
	Learned bool
	// layer is how much of that layer the answer is made with, nil where the
	// server has none, see askLocal.
	layer *int
}

// Answer is what the model wrote and what it took.
type Answer struct {
	Text string
	// PromptTokens is what it read, Written what it wrote. Kept is how
	// much of what it read it had read before and kept, so did not read
	// again: what the slot still held of the ask before, and what a copy
	// of an earlier prompt brought back, see --cache-ram in startServer.
	PromptTokens, Written, Kept int
	// Finish is why it stopped: stop, or length when it ran into
	// MaxTokens.
	Finish string
	Took   time.Duration
	// Learned is the file name of the layer it was answered with, "" for none.
	Learned string
	// Guessed is how many of the tokens the model's helper guessed, Right
	// how many of those the model kept, both 0 without one, see helper.go.
	Guessed, Right int
	// reading and writing are how long the server says it read the prompt
	// and wrote the answer, see timed.
	reading, writing time.Duration
	// Odds is, for each place of the answer that holds one of the
	// question's Choices, how likely each of them was, see odds.
	Odds [][]float64

	written []token
}

// ErrStalled is a server that stopped answering in the middle of an ask.
var ErrStalled = errors.New("the language model stopped answering")

// askStall is how long the server may send nothing before an ask is
// given up on, Frame Fairy's localStall.
const askStall = 2 * time.Minute

// charsPerToken is about how many characters of English one token of
// Gemma holds, to size the context a question needs.
const charsPerToken = 3.5

// contextCeiling is the largest context a question is given.
const contextCeiling = 65536

// askSpare is the room a question is given beyond its messages and its
// answer, for the chat template's own tokens and for a count of tokens
// that is only an estimate.
const askSpare = 512

// PromptRoom is how many letters the messages of a question may have,
// all together, beside an answer of maxTokens tokens and think tokens of
// thinking, for it to fit the context the model is kept loaded with, so
// it finds the model as it is rather than loading it again with twice
// the room. It measures the way askContext does.
func PromptRoom(maxTokens, think int) int {
	return max(int(float64(warmContext-askSpare-maxTokens-think)*charsPerToken), 0)
}

// askContext is the context a question needs: its messages and the room
// for its answer, in steps of the context the model is kept loaded with,
// so a question that fits it finds the model as it is.
func askContext(q Question) int {
	chars := 0
	for _, m := range q.Messages {
		chars += runes.Len(m.Content)
	}
	need := int(float64(chars)/charsPerToken) + q.MaxTokens + q.Think + askSpare
	size := warmContext
	for size < need && size < contextCeiling {
		size *= 2
	}
	return size
}

// Ask asks the local model opts name for an answer to q. A model that is
// not loaded is loaded first, and the one kept loaded is used as it is
// when it has room. The ask ends with ctx.
func (e *Engine) Ask(ctx context.Context, opts Options, q Question) (Answer, error) {
	url := strings.TrimRight(opts.LLMURL, "/")
	if url == "" {
		local, err := e.resolveLocal(opts)
		if err != nil {
			return Answer{}, err
		}
		return e.askLocal(ctx, *local, q)
	}
	return e.askAt(ctx, url, q)
}

// askKeep is how long a model asked stays loaded after its answer when
// it is not the one kept loaded, so the next question of a run, the next
// story judged or the next drafted, finds it as it is rather than
// loading it again.
const askKeep = time.Minute

// askLocal asks the model m on this Mac, loading it when it is not. It
// waits its turn for one of the server's slots first, see line.go.
func (e *Engine) askLocal(ctx context.Context, m LocalModel, q Question) (Answer, error) {
	free, err := e.line.take(ctx, IsBehind(ctx), e.Slots(m.Model))
	if err != nil {
		return Answer{}, err
	}
	defer free()
	url, release, err := e.hold(ctx, m, askContext(q), false)
	if err != nil {
		return Answer{}, err
	}
	defer release(askKeep)
	worn := e.host.wears(url)
	if worn != "" {
		layer := 0
		if q.Learned {
			layer = 1
		}
		q.layer = &layer
	}
	a, err := e.askAt(ctx, url, q)
	if worn != "" && q.Learned {
		a.Learned = filepath.Base(worn)
	}
	if errors.Is(err, ErrStalled) {
		e.host.stalled(url)
	}
	return a, err
}

// askAt asks the server at url.
func (e *Engine) askAt(ctx context.Context, url string, q Question) (Answer, error) {
	ask := map[string]any{
		"messages": q.Messages,
		// What it thinks counts against the most it may write, so the
		// answer keeps its own room.
		"max_tokens": max(q.MaxTokens, 1) + max(q.Think, 0),
		// Thinking only as long as the question allows, none by default.
		// Gemma 4 thinks for minutes when it is let, and a verdict on one
		// story needs none. A model whose template cannot think ignores
		// it.
		"reasoning_budget_tokens": max(q.Think, 0),
		"stream":                  true,
		"stream_options":          map[string]any{"include_usage": true},
	}
	if q.Schema != nil {
		ask["response_format"] = map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": "answer", "strict": true, "schema": q.Schema},
		}
	}
	if q.Seed != 0 {
		ask["seed"] = q.Seed
	}
	if q.Temperature != nil {
		ask["temperature"] = *q.Temperature
	}
	if q.layer != nil {
		// llama-server takes the layer question by question, so one model in
		// the memory answers with it and without.
		ask["lora"] = []map[string]int{{"id": 0, "scale": *q.layer}}
	}
	if q.Choices != nil {
		ask["logprobs"], ask["top_logprobs"] = true, oddsRead
	}
	body, err := json.Marshal(ask)
	if err != nil {
		return Answer{}, err
	}
	asking, stop := context.WithCancel(ctx)
	defer stop()
	// The wait for a server that stopped starts again with every word
	// it sends, on the engine's clock.
	var stalled atomic.Bool
	var watching sync.Mutex
	stopWatch := func() bool { return false }
	watch := func() {
		watching.Lock()
		defer watching.Unlock()
		stopWatch()
		// No recover: it sets a flag and calls the ask off.
		stopWatch = e.Clock.AfterFunc(askStall, func() {
			stalled.Store(true)
			stop()
		})
	}
	watch()
	defer func() {
		watching.Lock()
		stopWatch()
		watching.Unlock()
	}()
	gaveUp := func(err error) error {
		if stalled.Load() {
			return fmt.Errorf("%w: nothing came from it for %s seconds", ErrStalled, num.Fixed(askStall.Seconds(), 0))
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	request, err := http.NewRequestWithContext(asking, http.MethodPost, url+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Answer{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	e.authorize(request, url)
	started := e.Clock.Now()
	response, err := e.localClient().Do(request)
	if err != nil {
		err = gaveUp(renderErr("the local model did not answer: %s", runes.Scrub(err.Error(), 200)))
		cutShort(ctx, started, time.Time{}, e.Clock.Now(), err)
		return Answer{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		return Answer{}, renderErr("the local model reported an error: %s", runes.Scrub(refusal(response.StatusCode, raw), 400))
	}
	var began time.Time
	a, err := readAnswer(response.Body, watch, func() { began = e.Clock.Now() })
	if err != nil {
		err = gaveUp(err)
		cutShort(ctx, started, began, e.Clock.Now(), err)
		return Answer{}, err
	}
	a.Took = e.Clock.Now().Sub(started)
	a.timed(ctx, started)
	a.Odds, a.written = odds(a.written, q.Choices), nil
	if strings.TrimSpace(a.Text) == "" {
		// How it ended goes along: one that thought until its tokens were
		// spent is told by that alone.
		return a, renderErr("the local model wrote nothing")
	}
	return a, nil
}

// timed records the two parts of an answer asked for at started, as the
// server timed them: reading the prompt, then writing. The writing ends
// with the answer, so what is left of it, before the reading, is what the
// server took to get to it, like turning the schema into a grammar. The
// server's word is held to the time the ask took.
func (a Answer) timed(ctx context.Context, started time.Time) {
	writing := min(max(a.writing, 0), a.Took)
	reading := min(max(a.reading, 0), a.Took-writing)
	wrote := started.Add(a.Took - writing)
	trace.Took(ctx, "read the prompt", wrote.Add(-reading), reading, nil, trace.Int("tokens", a.PromptTokens-a.Kept), trace.Int("kept", a.Kept))
	trace.Took(ctx, "write the answer", wrote, writing, nil, trace.Int("tokens", a.Written))
}

// cutShort records the parts of an answer asked for at started that ended
// with err at ended, before the server said its own times. Its first word
// came at began, zero for none, so the reading holds what the server took
// to get to it too.
func cutShort(ctx context.Context, started, began, ended time.Time, err error) {
	if began.IsZero() {
		trace.Took(ctx, "read the prompt", started, ended.Sub(started), err)
		return
	}
	trace.Took(ctx, "read the prompt", started, began.Sub(started), nil)
	trace.Took(ctx, "write the answer", began, ended.Sub(began), err)
}

// refusal is what llama-server said when it answered status with raw.
func refusal(status int, raw []byte) string {
	var said struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &said) == nil && said.Error != nil {
		return said.Error.Message
	}
	return fmt.Sprintf("status %d", status)
}

// piece is one event of a streamed answer.
type piece struct {
	Choices []struct {
		Delta struct {
			Content *string `json:"content"`
			// Thinking is what it writes before its answer, read only to
			// know that it writes.
			Thinking *string `json:"reasoning_content"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
		Logprobs     *struct {
			Content []token `json:"content"`
		} `json:"logprobs"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		Details          *struct {
			Cached int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
	// Timings comes with the last piece, llama-server's own.
	Timings *struct {
		Guessed int `json:"draft_n"`
		Right   int `json:"draft_n_accepted"`
		// How long it read and wrote, in milliseconds.
		Reading float64 `json:"prompt_ms"`
		Writing float64 `json:"predicted_ms"`
	} `json:"timings"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// milliseconds is ms as the server said it, 0 for less than none and an
// hour at most, more than any ask takes.
func milliseconds(ms float64) time.Duration {
	return time.Duration(min(max(ms, 0), 3.6e6) * float64(time.Millisecond))
}

// said tells whether a piece brings any of the words at s.
func said(s *string) bool { return s != nil && *s != "" }

// maxAnswer is the most of an answer that is read, in bytes. A round of
// drafts writes a few kilobytes.
const maxAnswer = 1 << 20

// readAnswer reads the server's events, a line "data: {...}" each, until
// "data: [DONE]". came is told whenever anything arrives, and wrote once,
// with the first word the model writes. What it writes is untrusted: it is
// kept as text, for whoever asked to read with a parser made for it.
func readAnswer(r io.Reader, came, wrote func()) (Answer, error) {
	wrote = sync.OnceFunc(wrote)
	var a Answer
	var text strings.Builder
	finished := false
	lines := bufio.NewScanner(r)
	lines.Buffer(make([]byte, 64<<10), 1<<20)
	for lines.Scan() {
		came()
		data, ok := strings.CutPrefix(lines.Text(), "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			finished = true
			break
		}
		var p piece
		if err := json.Unmarshal([]byte(data), &p); err != nil {
			return Answer{}, renderErr("the local model sent a piece of its answer that is not JSON")
		}
		if p.Error != nil {
			return Answer{}, renderErr("the local model reported an error: %s", runes.Scrub(p.Error.Message, 400))
		}
		for _, choice := range p.Choices {
			if said(choice.Delta.Content) || said(choice.Delta.Thinking) {
				wrote()
			}
			if choice.Delta.Content != nil {
				text.WriteString(*choice.Delta.Content)
			}
			if choice.Logprobs != nil {
				a.written = append(a.written, choice.Logprobs.Content...)
			}
			if choice.FinishReason != nil && *choice.FinishReason != "" {
				a.Finish = *choice.FinishReason
			}
		}
		if text.Len() > maxAnswer {
			return Answer{}, renderErr("the local model wrote more than %s bytes", num.Thousands(maxAnswer))
		}
		if p.Usage != nil {
			a.PromptTokens, a.Written = p.Usage.PromptTokens, p.Usage.CompletionTokens
			if p.Usage.Details != nil {
				a.Kept = min(max(p.Usage.Details.Cached, 0), a.PromptTokens)
			}
		}
		if p.Timings != nil {
			a.Guessed = max(p.Timings.Guessed, 0)
			a.Right = min(max(p.Timings.Right, 0), a.Guessed)
			a.reading, a.writing = milliseconds(p.Timings.Reading), milliseconds(p.Timings.Writing)
		}
	}
	if err := lines.Err(); err != nil {
		return Answer{}, err
	}
	// The last word is the end marker or a reason to stop. Neither means
	// the connection went before the answer was done.
	if !finished && a.Finish == "" {
		return Answer{}, renderErr("the local model's answer stopped before it was finished")
	}
	a.Text = text.String()
	return a, nil
}
