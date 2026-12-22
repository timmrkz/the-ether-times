package stories

import (
	"context"
	"errors"
	"math"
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
	e := &Editor{Store: st, Embed: m.embed}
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
	if !slices.Equal(res.Pairs, []string{"a b 1.00"}) {
		t.Errorf("pairs %q, want the one pair named by its items' IDs", res.Pairs)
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

// A Collect after a restart asks the embedding model only about the
// items new since: the points of the others were kept in the brief's
// folder, the point for what it is about of an item that names nothing
// of crypto and the examples with them. Points another embedder said are
// asked again.
func TestPointsOutliveARestart(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now,
		store.Item{ID: "a", URL: "https://a.example/1", Title: "Devnet 3 for the next fork starts today", At: now, Kind: "post"},
		store.Item{ID: "x", URL: "https://x.example/2", Title: "Bread prices rise in the bakeries of Berlin", At: now, Kind: "post"})
	examples := len(topicExamples.texts())
	m := &embedder{}
	// Each run is the app opened again: nothing is kept but the files.
	run := func(embedder string) Result {
		t.Helper()
		res, err := (&Editor{Store: st, Embed: m.embed, Embedder: embedder}).Run(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	run("qwen3")
	if want := 3 + examples; m.asked != want {
		t.Fatalf("asked about %d texts, want %d: two items, the topic of the one about bread, and the examples", m.asked, want)
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Items = append(b.Items, store.Item{ID: "c", URL: "https://c.example/3", Title: "A rollup turns on proofs", At: now, Kind: "post"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	res := run("qwen3")
	if want := 4 + examples; m.asked != want || res.PointsKept != 3+examples || res.PointsUnkept != "" {
		t.Errorf("asked about %d texts in all, %d kept, unkept %q, want %d and every point from before", m.asked, res.PointsKept, res.PointsUnkept, want)
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Items = append(b.Items, store.Item{ID: "d", URL: "https://d.example/4", Title: "Lido adds a module", At: now, Kind: "post"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if res := run("another"); m.asked != 4+examples+5+examples || res.PointsKept != 0 {
		t.Errorf("asked about %d texts in all, %d kept, want every text of the brief asked of another embedder", m.asked, res.PointsKept)
	}
}

// The points of texts the brief no longer has are not kept, so the file
// holds the brief's texts and no more.
func TestPointsOfTextsGoneAreNotKept(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	a := store.Item{ID: "a", URL: "https://a.example/1", Title: "Devnet 3 for the next fork starts today", At: now, Kind: "post"}
	b := store.Item{ID: "b", URL: "https://b.example/2", Title: "Lido changes how it pays node operators", At: now, Kind: "post"}
	id := withItems(t, st, now, a, b)
	m := &embedder{}
	brief, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := meaningsOf(context.Background(), st, &brief, nil, m.embed, "qwen3"); err != nil {
		t.Fatal(err)
	}
	b.Title = "Lido changes how it pays node operators, and when"
	brief.Items = []store.Item{a, b}
	if _, err := meaningsOf(context.Background(), st, &brief, nil, m.embed, "qwen3"); err != nil {
		t.Fatal(err)
	}
	kept, err := st.Points(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept.Of) != 2 || m.asked != 3 {
		t.Errorf("%d points kept after asking about %d texts, want the 2 of the texts the brief has now, the changed one asked again", len(kept.Of), m.asked)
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
	res, err := (&Editor{Store: st, Embed: m.embed}).Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Brief(id); len(got.Stories) != 2 || res.NoMeaning == "" || res.Near != nil {
		t.Errorf("stories %+v, no meaning %q, near %v", got.Stories, res.NoMeaning, res.Near)
	}
}

// Two items whose points are a little under the tie of meaning stay
// apart, and a little over it are tied, and the log names the pairs at
// the tie or closer, the closest first.
func TestTheTieOfMeaningStartsAtItsCosine(t *testing.T) {
	t.Parallel()
	at := func(c float64) []float32 { return []float32{float32(c), float32(math.Sqrt(1 - c*c))} }
	b := &store.Brief{Items: []store.Item{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	points := map[string][]float32{"a": {1, 0}, "b": at(meaningTie + 0.01), "c": at(meaningTie - 0.04)}
	meant := meantFor(b, points)
	if meant(0, 1) < meaningTie || meant(0, 2) >= meaningTie {
		t.Errorf("a and b at %.2f, a and c at %.2f, want only a and b tied", meant(0, 1), meant(0, 2))
	}
	_, pairs := nearCounts(b, points)
	if want := []string{"b c 1.00", "a b 0.71"}; !slices.Equal(pairs, want) {
		t.Errorf("pairs %q, want %q, the closest first", pairs, want)
	}
}
