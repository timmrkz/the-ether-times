package stories

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
)

// asked is an embedding model that gives each text a point of its
// length and keeps every text it was asked, call by call.
type asked struct {
	mu    sync.Mutex
	calls [][]string
	fail  error
}

func (a *asked) embed(_ context.Context, texts []string) ([][]float32, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.fail != nil {
		return nil, a.fail
	}
	a.calls = append(a.calls, slices.Clone(texts))
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = []float32{float32(len(t)), 1}
	}
	return out, nil
}

// The second research asks the model only about its own story, the
// earlier stories known from the first, and Research again on the same
// story asks nothing at all, so the model is not started, issue 234.
func TestAMemoAsksOnlyWhatIsNew(t *testing.T) {
	model := &asked{}
	var m Memo
	embed := m.Embed(model.embed, "qwen way 2")
	ctx := context.Background()
	first := []string{"story one", "earlier a", "earlier bb", "earlier a"}
	points, err := embed(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 4 || points[1][0] != 9 || points[2][0] != 10 || points[3][0] != 9 {
		t.Errorf("the points are %v, want each text's own, in order", points)
	}
	if _, err := embed(ctx, []string{"story two", "earlier a", "earlier bb"}); err != nil {
		t.Fatal(err)
	}
	if _, err := embed(ctx, []string{"story two", "earlier a", "earlier bb"}); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"story one", "earlier a", "earlier bb"}, {"story two"}}
	if !slices.EqualFunc(model.calls, want, slices.Equal) {
		t.Errorf("the model was asked %q, want %q", model.calls, want)
	}
	// Points of another embedder mean nothing to this one.
	if _, err := m.Embed(model.embed, "another")(ctx, []string{"earlier a"}); err != nil {
		t.Fatal(err)
	}
	if got := model.calls[len(model.calls)-1]; !slices.Equal(got, []string{"earlier a"}) {
		t.Errorf("another embedder asked %q, want the text again", got)
	}
}

// A memo keeps the last call's texts and no others, and an answer that
// failed leaves what it knew.
func TestAMemoKeepsOneCall(t *testing.T) {
	model := &asked{}
	var m Memo
	embed := m.Embed(model.embed, "e")
	ctx := context.Background()
	for _, texts := range [][]string{{"a", "b"}, {"b", "c"}} {
		if _, err := embed(ctx, texts); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.of) != 2 {
		t.Errorf("the memo holds %d points, want the 2 of the last call", len(m.of))
	}
	model.fail = errors.New("the model stopped")
	if _, err := embed(ctx, []string{"b", "d"}); err == nil {
		t.Error("a failed answer gave points")
	}
	model.fail = nil
	if _, err := embed(ctx, []string{"b", "c"}); err != nil {
		t.Fatal(err)
	}
	if n := len(model.calls); n != 2 {
		t.Errorf("the model was asked %d times, want 2: b and c were still known", n)
	}
	if m.Embed(nil, "e") != nil {
		t.Error("a memo over no model gave one")
	}
}

// Researches started at once share one memo, under -race.
func TestAMemoTakesSeveralAtOnce(t *testing.T) {
	model := &asked{}
	var m Memo
	embed := m.Embed(model.embed, "e")
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 20 {
				texts := []string{"earlier", string(rune('a' + g)), string(rune('a' + i))}
				points, err := embed(context.Background(), texts)
				if err != nil {
					t.Error(err)
					return
				}
				for j, p := range points {
					if p[0] != float32(len(texts[j])) {
						t.Errorf("%q got the point %v", texts[j], p)
					}
				}
			}
		})
	}
	wg.Wait()
}
