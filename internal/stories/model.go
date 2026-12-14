package stories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Ask is one question to the model: the system turn, the user's turn,
// the JSON Schema the answer is held to, and how it samples.
type Ask struct {
	System, User string
	Schema       string
	MaxTokens    int
	// Think is the most tokens the model may think for before its
	// answer, 0 for none. Only the few asks that decide what Tim reads
	// think: thinking costs about a second for every 60 tokens on his
	// Mac, too much for a question asked of every story.
	Think int
	// Seed and Temperature sample the answer, the model's own when Seed
	// is 0 and Temperature nil.
	Seed        int64
	Temperature *float64
}

// Model asks the local model and gives what it wrote, engine.Ask in the
// app. What it gives is untrusted text.
type Model func(ctx context.Context, a Ask) (string, error)

// tries is how often the model is asked for an answer that fits, as
// Speaker Trail's judge asks.
const tries = 2

// ErrNoFit is an answer that did not fit as often as it was asked for:
// twice for a judgement, draftAsks times for a round of drafts.
var ErrNoFit = errors.New("the language model's answer did not fit")

// askFor asks m until parse takes its answer, at most times times.
func askFor[T any](ctx context.Context, m Model, a Ask, parse func(string) (T, error), times int) (T, error) {
	var zero T
	var last error
	for range times {
		text, err := m(ctx, a)
		if err != nil {
			return zero, err
		}
		v, err := parse(text)
		if err == nil {
			return v, nil
		}
		last = err
	}
	return zero, fmt.Errorf("%w: %w", ErrNoFit, last)
}

// decode reads answer as the one JSON value into v, with no field v does
// not have and nothing after it.
func decode(answer string, v any) error {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(answer)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.New("it is not the JSON the schema asks for")
	}
	if dec.More() {
		return errors.New("it wrote more after the JSON")
	}
	return nil
}

// oneLine is text on one line: every run of white space one space, and
// no characters that cannot be written.
func oneLine(s string) string {
	var b strings.Builder
	for _, f := range strings.Fields(s) {
		f = strings.Map(func(r rune) rune {
			if r < ' ' || r == 0x7f || r == utf8.RuneError || (r >= 0x200b && r <= 0x200f) || (r >= 0x2028 && r <= 0x202e) || r == 0xfeff {
				return -1
			}
			return r
		}, f)
		if f == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(f)
	}
	return b.String()
}

// cut is text on one line, cut at most letters.
func cut(s string, most int) string {
	s = oneLine(s)
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	return string([]rune(s)[:most-1]) + "…"
}

// fingerprint is a short hash of parts, to tell whether what a step read
// changed since.
func fingerprint(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// sameSchema is the answer to whether two texts are the same news.
const sameSchema = `{"type":"object","additionalProperties":false,"required":["same"],"properties":{"same":{"type":"boolean"}}}`

// sameSystem says what the same-news question asks.
const sameSystem = `You read two short texts from Ethereum news sources and say whether they report the same news: the same event, release, proposal, incident or decision. Two texts on the same topic that report different news are not the same. Answer with JSON.`

// Same asks m whether the texts a and b are the same news.
func Same(m Model) func(ctx context.Context, a, b string) (bool, error) {
	return func(ctx context.Context, a, b string) (bool, error) {
		user := "First text:\n" + cut(a, 800) + "\n\nSecond text:\n" + cut(b, 800)
		return askFor(ctx, m, Ask{System: sameSystem, User: user, Schema: sameSchema, MaxTokens: 20}, parseSame, tries)
	}
}

func parseSame(answer string) (bool, error) {
	var v struct {
		Same *bool `json:"same"`
	}
	if err := decode(answer, &v); err != nil {
		return false, err
	}
	if v.Same == nil {
		return false, errors.New("it left out whether they are the same")
	}
	return *v.Same, nil
}
