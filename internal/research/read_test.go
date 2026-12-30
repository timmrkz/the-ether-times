package research

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/engine/reader"
	"ethertimes/internal/store"
)

// The reading model puts first the sentence that has the answer, though another lies as
// close, and its words are kept with the sentence. Where it can't be asked, or gives what
// was not asked for, all stays as it is without it.
func TestTheSentenceTheReadingModelIsSureOfComesFirst(t *testing.T) {
	t.Parallel()
	const beside, says = "Coinbase paid for Deribit after months of talks.", "Coinbase paid $2.93 billion for Deribit."
	const answer = "$2.93 billion"
	for name, c := range map[string]struct {
		mark  func(sentences []string) ([]reader.Mark, error)
		first string
	}{
		"none": {nil, beside},
		"sure": {func(sentences []string) ([]reader.Mark, error) {
			out := make([]reader.Mark, len(sentences))
			for i, s := range sentences {
				if at := strings.Index(s, answer); at >= 0 {
					out[i] = reader.Mark{From: at, To: at + len(answer), Sure: 0.9}
				} else {
					out[i] = reader.Mark{From: 0, To: 8, Sure: 0.01}
				}
			}
			return out, nil
		}, says},
		"fails":   {func([]string) ([]reader.Mark, error) { return nil, errors.New("gone") }, beside},
		"too few": {func([]string) ([]reader.Mark, error) { return []reader.Mark{{To: 3, Sure: 1}}, nil }, beside},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := Run{Now: func() time.Time { return time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC) }}
			if c.mark != nil {
				run.Mark = func(_ context.Context, _ string, sentences []string) ([]reader.Mark, error) { return c.mark(sentences) }
			}
			q := store.Question{ID: 1, Text: "How much did Coinbase pay for Deribit?"}
			best := []found{foundOf(again{page: "https://a.example", words: beside}, 0.6), foundOf(again{page: "https://b.example", words: says}, 0.5)}
			got := run.theNearest(t.Context(), "Coinbase bought Deribit", "", q, best, func(_ context.Context, texts []string) ([][]float32, error) {
				return slices.Repeat([][]float32{{1}}, len(texts)), nil
			})
			if got[0].words != c.first {
				t.Fatalf("first is %q, want %q", got[0].words, c.first)
			}
			_, held := newState(&store.Research{}, store.Story{ID: "s"}, nil, nil, nil).choiceOf(q, got, 0, 0.9, run.now())
			want := ""
			if name == "sure" {
				want = answer
			}
			from, to, _ := held[0].Answer.In(held[0].Words)
			if words := held[0].Words[from:to]; words != want {
				t.Errorf("kept as the answer is %q, want %q", words, want)
			}
			if held[1].Answer != (store.Letters{}) {
				t.Errorf("%q has the answer %+v, which nobody is sure of", held[1].Words, held[1].Answer)
			}
		})
	}
}
