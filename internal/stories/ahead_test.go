package stories

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ethertimes/engine/reader"
	"ethertimes/internal/store"
)

// heldModel is the embedding model started once for a Collect: it
// counts its starts and stops, and tells asking each time it is asked,
// so a test knows the model was asked before the collection ended.
type heldModel struct {
	m      *embedder
	mu     sync.Mutex
	starts int
	stops  int
	asking chan int
}

func (h *heldModel) hold(context.Context) (Embed, func(), error) {
	h.mu.Lock()
	h.starts++
	h.mu.Unlock()
	return func(ctx context.Context, texts []string) ([][]float32, error) {
			if h.asking != nil {
				h.asking <- len(texts)
			}
			return h.m.embed(ctx, texts)
		}, func() {
			h.mu.Lock()
			h.stops++
			h.mu.Unlock()
		}, nil
}

// The embedding model is asked about a source's new items while the
// others are still read, and grouping then finds their points kept and
// asks it nothing more. It is started once for the whole collection,
// and stopped once the last text is answered, issue 191.
func TestItemsAreAskedAboutWhileTheSourcesAreRead(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	first := []store.Item{
		{ID: "a", URL: "https://a.example/1", Title: "Devnet 3 for the next fork starts today", At: now, Kind: "post"},
		{ID: "x", URL: "https://x.example/2", Title: "Bread prices rise in the bakeries of Berlin", At: now, Kind: "post"},
	}
	second := []store.Item{
		{ID: "b", URL: "https://b.example/3", Text: "Client teams opened a new devnet with every change of Glamsterdam", At: now, Kind: "post"},
		{ID: "f", URL: "https://f.example/4", Title: "Gas used", Text: "12 %", At: now, Kind: "finding"},
	}
	id := withItems(t, st, now)
	h := &heldModel{m: &embedder{}, asking: make(chan int, 2)}
	grouping := &embedder{}
	e := &Editor{Store: st, Embed: grouping.embed, Hold: h.hold, Embedder: "qwen3"}

	ahead := e.Ahead(context.Background())
	ahead.Add(first)
	// The collection has not ended, and the first source's texts are
	// asked: its two items, the topic of the one about bread, and the
	// examples that topic is held against.
	examples := len(topicExamples.texts())
	if n := <-h.asking; n != 3+examples {
		t.Errorf("the first request asked %d texts, want %d", n, 3+examples)
	}
	ahead.Add(second)
	writeItems(t, st, id, append(first, second...)...)
	made := ahead.Keep(id)
	close(h.asking)
	if made.Asked != 4+examples || made.After != 0 || made.Failed != "" {
		t.Errorf("made %+v, want every text asked while reading, the finding asked nothing", made)
	}
	if h.starts != 1 || h.stops != 1 {
		t.Errorf("the model started %d times and stopped %d, want once each for the collection", h.starts, h.stops)
	}

	res, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if grouping.asked != 0 || res.PointsKept != 4+examples {
		t.Errorf("grouping asked about %d texts and found %d kept, want none asked and all %d kept", grouping.asked, res.PointsKept, 4+examples)
	}
	got, _ := st.Brief(id)
	if len(got.Stories) == 0 || !storyOf(got, "a", "b") {
		t.Errorf("stories %+v, want a and b one story by the points made ahead", got.Stories)
	}
}

// The news of the briefs before that nobody asked about yet, as after an
// update, is asked about while the sources are read too, so grouping
// holds the new stories against it and asks nothing.
func TestTheNewsBeforeIsAskedOnTheSameStart(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	st := openClock(t, &now)
	tellBefore(t, st, now, map[string]string{"was": store.StateAccept}, post("was", "Devnet 3 for the next fork of Ethereum starts today", now))
	now = now.AddDate(0, 0, 1)
	id := withItems(t, st, now)
	h, grouping := &heldModel{m: &embedder{}}, &embedder{}
	e := &Editor{Store: st, Embed: grouping.embed, Hold: h.hold, Embedder: "qwen3"}
	fresh := post("a", "Client teams of Ethereum opened a devnet", now)
	ahead := e.Ahead(context.Background())
	ahead.Add([]store.Item{fresh})
	writeItems(t, st, id, fresh)
	if made := ahead.Keep(id); made.Asked != 1 || made.After != 1 || made.Failed != "" || h.starts != 1 {
		t.Errorf("made %+v in %d starts, want the news before asked after the new item, on one start", made, h.starts)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if got := againIn(t, st, id)["a"]; got == "" || grouping.asked != 0 {
		t.Errorf("the story tells again %q and grouping asked about %d texts, want it marked and none asked", got, grouping.asked)
	}
}

// A new brief starts with the items of the stories queued in the one
// before, which no source brought. Keep asks about them too, on the
// start of the model the new items were asked on, so grouping still
// asks nothing.
func TestItemsTheBriefHadAreAskedOnTheSameStart(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	carried := store.Item{ID: "q", URL: "https://q.example/1", Title: "Lido adds a module", At: now, Kind: "post"}
	fresh := store.Item{ID: "a", URL: "https://a.example/2", Title: "Devnet 3 for the next fork starts today", At: now, Kind: "post"}
	id := withItems(t, st, now, carried)
	h := &heldModel{m: &embedder{}}
	grouping := &embedder{}
	e := &Editor{Store: st, Embed: grouping.embed, Hold: h.hold, Embedder: "qwen3"}
	ahead := e.Ahead(context.Background())
	ahead.Add([]store.Item{fresh})
	writeItems(t, st, id, fresh)
	if made := ahead.Keep(id); made.Asked != 1 || made.After != 1 || made.Failed != "" {
		t.Errorf("made %+v, want the new item asked while reading and the carried one after", made)
	}
	if h.starts != 1 || h.stops != 1 {
		t.Errorf("the model started %d times and stopped %d, want once each", h.starts, h.stops)
	}
	res, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if grouping.asked != 0 || res.PointsKept != 2 {
		t.Errorf("grouping asked about %d texts and found %d kept, want none asked and both kept", grouping.asked, res.PointsKept)
	}
}

// A collection that stopped or failed drops what was asked ahead at
// once, and stops the model, even while it answers.
func TestDropStopsTheModelAtOnce(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	asked := make(chan struct{})
	stops := 0
	hold := func(context.Context) (Embed, func(), error) {
		return func(ctx context.Context, texts []string) ([][]float32, error) {
			close(asked)
			<-ctx.Done()
			return nil, ctx.Err()
		}, func() { stops++ }, nil
	}
	ahead := (&Editor{Store: st, Hold: hold, Embedder: "qwen3"}).Ahead(context.Background())
	ahead.Add([]store.Item{{ID: "a", Title: "Devnet 3 starts", Kind: "post"}})
	<-asked
	ahead.Drop()
	if stops != 1 {
		t.Errorf("the model was stopped %d times, want once", stops)
	}
}

// A Collect that found nothing new starts no model.
func TestNothingNewStartsNoModel(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now)
	h := &heldModel{m: &embedder{}}
	ahead := (&Editor{Store: st, Hold: h.hold, Embedder: "qwen3"}).Ahead(context.Background())
	ahead.Add(nil)
	if made := ahead.Keep(id); made != (Made{}) || h.starts != 0 {
		t.Errorf("made %+v with %d starts, want nothing", made, h.starts)
	}
	if (&Editor{Store: st}).Ahead(context.Background()) != nil {
		t.Error("asking ahead with no embedding model")
	}
	var none *Ahead
	none.Add([]store.Item{{ID: "a", Title: "Devnet", Kind: "post"}})
	if none.Keep(id) != (Made{}) {
		t.Error("a nil Ahead did something")
	}
}

// A model that fails ahead costs only the head start: grouping asks
// about every text again, and the reason is said for the log.
func TestAModelThatFailsAheadLeavesTheTextsToGrouping(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	items := []store.Item{
		{ID: "a", URL: "https://a.example/1", Title: "Devnet 3 for the next fork starts today", At: now, Kind: "post"},
		{ID: "b", URL: "https://b.example/2", Title: "Lido adds a module", At: now, Kind: "post"},
	}
	for name, hold := range map[string]Hold{
		"no start": func(context.Context) (Embed, func(), error) { return nil, nil, errors.New("no room") },
		"no answer": func(context.Context) (Embed, func(), error) {
			return (&embedder{fail: errors.New("broken")}).embed, func() {}, nil
		},
		"a fault": func(context.Context) (Embed, func(), error) {
			return func(context.Context, []string) ([][]float32, error) { panic("out of range") }, func() {}, nil
		},
		"too few points": func(context.Context) (Embed, func(), error) {
			return func(context.Context, []string) ([][]float32, error) { return nil, nil }, func() {}, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := openStore(t, now)
			id := withItems(t, st, now, items...)
			grouping := &embedder{}
			e := &Editor{Store: st, Embed: grouping.embed, Hold: hold, Embedder: "qwen3"}
			ahead := e.Ahead(context.Background())
			ahead.Add(items)
			made := ahead.Keep(id)
			if made.Asked != 0 || made.Failed == "" {
				t.Errorf("made %+v, want nothing made and why", made)
			}
			if _, err := e.Run(context.Background(), nil); err != nil {
				t.Fatal(err)
			}
			if grouping.asked != 2 {
				t.Errorf("grouping asked about %d texts, want both items", grouping.asked)
			}
		})
	}
}

// A collection stopped stops asking ahead, and keeps what was answered.
func TestAStoppedCollectionStopsAskingAhead(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now)
	ctx, cancel := context.WithCancel(context.Background())
	asked := make(chan struct{})
	hold := func(context.Context) (Embed, func(), error) {
		return func(ctx context.Context, texts []string) ([][]float32, error) {
			close(asked)
			<-ctx.Done()
			return nil, ctx.Err()
		}, func() {}, nil
	}
	ahead := (&Editor{Store: st, Hold: hold, Embedder: "qwen3"}).Ahead(ctx)
	ahead.Add([]store.Item{{ID: "a", Title: "Devnet 3 starts", Kind: "post"}})
	<-asked
	cancel()
	if made := ahead.Keep(id); made.Asked != 0 || made.Failed != "" {
		t.Errorf("made %+v, want nothing made and no failure: Stop is no fault", made)
	}
}

// Sources are read on goroutines of their own, so items come in from
// several at once while the model is asked: every text is asked exactly
// once, and kept.
func TestItemsFromSeveralSourcesAtOnceAreEachAskedOnce(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now)
	m := &embedder{}
	ahead := (&Editor{Store: st, Embed: m.embed, Embedder: "qwen3"}).Ahead(context.Background())
	const sources, each = 8, 20
	var all []store.Item
	var wg sync.WaitGroup
	for s := range sources {
		var items []store.Item
		for i := range each {
			// The same item from two sources is one text.
			items = append(items, store.Item{ID: fmt.Sprintf("%d-%d", s, i), Title: fmt.Sprintf("Devnet %d starts on the rollup", i), Kind: "post"})
		}
		all = append(all, items...)
		wg.Go(func() { ahead.Add(items) })
	}
	wg.Wait()
	made := ahead.Keep(id)
	if made.Asked != each || made.After != 0 || m.asked != each {
		t.Errorf("made %+v and the model asked %d, want %d texts, each once", made, m.asked, each)
	}
	ahead.Add(all)
	if m.asked != each {
		t.Error("items added after Keep were asked")
	}
}

// storyOf says whether the items ids are one story of b.
func storyOf(b store.Brief, ids ...string) bool {
	for _, s := range b.Stories {
		n := 0
		for _, it := range s.Items {
			for _, id := range ids {
				if it == id {
					n++
				}
			}
		}
		if n == len(ids) {
			return true
		}
	}
	return false
}

// writeItems puts items in the brief id, as the collection writes them.
func writeItems(t *testing.T, st *store.Store, id string, items ...store.Item) {
	t.Helper()
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Items = append(b.Items, items...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// Add runs inside the collection's lock on what it writes, so it is
// timed: a first Collect's 790 items of about 2,200 characters that
// name nothing of crypto, each asked twice.
func BenchmarkAddingTheItemsOfACollect(b *testing.B) {
	text := strings.Repeat("Bread prices rise in the bakeries of Berlin as flour costs more. ", 34)
	items := make([]store.Item, 790)
	for i := range items {
		items[i] = store.Item{ID: fmt.Sprint(i), Title: fmt.Sprintf("Bakery %d", i), Text: text, Kind: "post"}
	}
	m := &embedder{}
	for b.Loop() {
		ahead := (&Editor{Embed: m.embed}).Ahead(context.Background())
		ahead.Add(items)
		ahead.Drop()
	}
}

// The reading model is started at the first question of a research and once for all of
// them, asked from several at once, and let go of once. Who asks nothing starts nothing.
func TestTheReadingModelIsHeldForAResearch(t *testing.T) {
	t.Parallel()
	var starts, stops, fails atomic.Int32
	fails.Store(1)
	e := &Editor{HoldReader: func(context.Context) (Read, func(), error) {
		if fails.Add(-1) >= 0 {
			return nil, nil, errors.New("no memory")
		}
		starts.Add(1)
		return func(_ context.Context, _ string, sentences []string) ([]reader.Mark, error) {
			return make([]reader.Mark, len(sentences)), nil
		}, func() { stops.Add(1) }, nil
	}}
	_, stop := e.Reading()
	stop()
	if starts.Load() != 0 || stops.Load() != 0 {
		t.Fatal("started for nobody")
	}
	read, stop := e.Reading()
	if _, err := read(context.Background(), "Who?", nil); err == nil {
		t.Fatal("a model that did not start answered")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if marks, err := read(context.Background(), "Who?", []string{"Aave.", "Lido."}); err != nil || len(marks) != 2 {
				t.Errorf("%v, %v", marks, err)
			}
		})
	}
	wg.Wait()
	stop()
	stop()
	if starts.Load() != 1 || stops.Load() != 1 {
		t.Errorf("started %d times and stopped %d times", starts.Load(), stops.Load())
	}
	if read, stop := (&Editor{}).Reading(); read != nil {
		t.Error("read without a model")
	} else {
		stop()
	}
}
