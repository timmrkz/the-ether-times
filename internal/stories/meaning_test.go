package stories

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// embedder is an embedding model that puts a text on the axis of the
// first word it knows in it, and counts the texts it was asked about.
type embedder struct {
	mu    sync.Mutex
	asked int
	fail  error
}

func (m *embedder) embed(_ context.Context, texts []string) ([][]float32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return nil, m.fail
	}
	m.asked += len(texts)
	axes := []string{"devnet", "lido", "rollup"}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		p := make([]float32, len(axes)+1)
		k := slices.IndexFunc(axes, func(a string) bool { return strings.Contains(strings.ToLower(t), a) })
		if k < 0 {
			k = len(axes)
		}
		p[k] = 1
		out[i] = p
	}
	return out, nil
}

// Two items that tell one piece of news in words they do not share are
// one story when the embedding model puts them together, and a second
// grouping asks it only about the items new since.
func TestItemsOfOneMeaningAreOneStory(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	a := store.Item{ID: "a", URL: "https://a.example/1", Title: "Devnet 3 for the next fork starts today", At: now, Kind: "post"}
	b := store.Item{ID: "b", URL: "https://b.example/2", Text: "Client teams opened a new devnet with every change of Glamsterdam", At: now.Add(time.Minute), Kind: "post"}
	c := store.Item{ID: "c", URL: "https://c.example/3", Title: "Lido changes how it pays node operators", At: now.Add(2 * time.Minute), Kind: "post"}
	id := withItems(t, st, now, a, b, c)
	m := &embedder{}
	e := &Editor{Store: st, Embed: m.embed, Points: &Points{}}
	res, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := st.Brief(id)
	if len(got.Stories) != 2 || !slices.Equal(got.Stories[0].Items, []string{"a", "b"}) {
		t.Errorf("stories %+v, want a and b one story by their meaning, c its own", got.Stories)
	}
	if m.asked != 3 || len(res.Near) != len(nearSteps) || res.Near[len(nearSteps)-1] != 1 {
		t.Errorf("asked about %d texts, near %v, want 3 and the one pair at every step", m.asked, res.Near)
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Items = append(b.Items, store.Item{ID: "d", URL: "https://d.example/4", Title: "A rollup turns on proofs", At: now.Add(3 * time.Minute), Kind: "post"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if m.asked != 4 {
		t.Errorf("asked about %d texts in all, want 1 more for the new item", m.asked)
	}
}

// When the embedding model fails, the items are grouped by their keys
// and words, and the run says why meaning was left out.
func TestAFailingEmbeddingModelLeavesGroupingByWords(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now,
		store.Item{ID: "a", URL: "https://a.example/1", Title: "Devnet 3 for the next fork starts today", At: now, Kind: "post"},
		store.Item{ID: "b", URL: "https://b.example/2", Text: "Client teams opened a new devnet with every change of Glamsterdam", At: now, Kind: "post"})
	m := &embedder{fail: errors.New("the embedding model did not answer")}
	res, err := (&Editor{Store: st, Embed: m.embed, Points: &Points{}}).Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Brief(id); len(got.Stories) != 2 || res.NoMeaning == "" || res.Near != nil {
		t.Errorf("stories %+v, no meaning %q, near %v", got.Stories, res.NoMeaning, res.Near)
	}
}
