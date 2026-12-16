package stories

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// The words of a story lean toward the day when it says what happened,
// and toward later when it says what is planned, each word once for
// every time it is said and twice more in the headline, a date of the
// day or two either side toward the day, one further ahead toward
// later, and a release toward the day.
func TestTheWordsOfAStoryLeanTowardTheDayOrLater(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 16, 0, 22, 0, 0, time.FixedZone("Berlin", 3600))
	cases := []struct {
		name     string
		headline string
		item     store.Item
		want     int
	}{
		// today, drained and exploit, each once and twice more.
		{"an exploit of the day", "Exchange drained in an exploit today", store.Item{}, 9},
		// plans to once and twice more, and Q3 2027 a date ahead.
		{"a plan for next year", "Foundation plans to ship post-quantum keys by Q3 2027", store.Item{}, -5},
		// The version in the headline and the title, twice more in the
		// headline, and 3 for a release.
		{"a release", "geth v1.17.0", store.Item{Kind: "release", Title: "geth v1.17.0"}, 7},
		// 18 December is two days on, the day's.
		{"a date two days on", "The call on 18 December", store.Item{}, 2},
		// 19 December is three days on, ahead.
		{"a date three days on", "The call on 19 December", store.Item{}, -2},
		// A forum topic leans 3 toward later, research once and twice more.
		{"a forum topic", "Research on hash signatures", store.Item{Kind: "topic", Text: "nothing else"}, -6},
	}
	for _, c := range cases {
		s := store.Story{Headline: c.headline}
		items := map[string]store.Item{}
		if c.item.Kind != "" {
			c.item.ID = "a"
			items["a"] = c.item
			s.Items = []string{"a"}
		}
		if got := wordsLean(s, items, day); got != c.want {
			t.Errorf("%s: lean %d, want %d", c.name, got, c.want)
		}
	}
}

// A headline's point nearer the examples that can wait leans toward
// later by the difference of its cosines with the two centres.
func TestTheMeaningLeansByTheDifferenceOfTheTwoCosines(t *testing.T) {
	t.Parallel()
	c := centre([][]float32{{1, 0}, {0, 1}})
	if math.Abs(float64(c[0])-0.7071) > 1e-3 || math.Abs(float64(c[1])-0.7071) > 1e-3 {
		t.Errorf("centre %v, want both 0.7071", c)
	}
	if got := meaningLean([]float32{0.6, 0.8}, []float32{1, 0}, []float32{0, 1}); math.Abs(float64(got)-0.2) > 1e-6 {
		t.Errorf("lean %v, want 0.2", got)
	}
}

// waitEmbedder is an embedding model for the two tasks: for grouping
// every text its own axis, so nothing joins by meaning, and for whether
// a story can wait the examples of the day on one axis, those that can
// wait on another, and a headline on the second when it plans.
type waitEmbedder struct {
	mu    sync.Mutex
	asked map[string]int
	fail  error
}

func (m *waitEmbedder) embed(_ context.Context, task string, texts []string) ([][]float32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asked == nil {
		m.asked = map[string]int{}
	}
	m.asked[task] += len(texts)
	if task == canWaitTask && m.fail != nil {
		return nil, m.fail
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		p := make([]float32, 64)
		switch {
		case task != canWaitTask:
			p[2+i%62] = 1
		case slices.Contains(laterExamples, t) || strings.Contains(t, "plans"):
			p[1] = 1
		default:
			p[0] = 1
		}
		out[i] = p
	}
	return out, nil
}

// After a run, a story judged worth a brief that plans something for
// later is marked as one that could wait, one that tells what happened
// is marked as one that could not, and neither moves: Tim's acts are
// measured against the marks first. A story judged too low, one Tim
// touched and one of a dashboard's numbers get no mark, and a second
// run asks nothing more.
func TestARunMarksTheStoriesThatCouldWaitAndMovesNone(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	finding := item("d", "https://d.example/4", "Fees on Base up 40 % in a week", "")
	finding.Kind = "finding"
	id := withItems(t, st, now,
		item("a", "https://a.example/1", "Foundation plans to ship post-quantum keys by Q3 2027", ""),
		item("b", "https://b.example/2", "Exchange drained in an exploit today", ""),
		item("c", "https://c.example/3", "Filler", ""),
		finding,
		item("e", "https://e.example/5", "Council plans a vote on fees next year", ""))
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories = append(b.Stories, store.Story{ID: "rejected", Items: []string{"e"}, Headline: "Council plans a vote on fees next year", State: store.StateReject})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m := &model{judge: func(user string) string {
		if strings.Contains(user, "Filler") {
			return judgement("defi", 2)
		}
		return judgement("protocol", 4)
	}}
	emb := &waitEmbedder{}
	e := &Editor{Store: st, Model: m.ask, Embed: emb.embed, Points: &Points{}}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Looked != 2 || r.Waits != 1 || r.NoWaits != "" {
		t.Errorf("looked at %d, %d could wait, no waits %q, want 2 looked at and 1", r.Looked, r.Waits, r.NoWaits)
	}
	b, _ := st.Brief(id)
	marks := map[string]*store.Wait{}
	for _, s := range b.Stories {
		marks[s.Headline] = s.Wait
		if s.ID != "rejected" && s.State != "" {
			t.Errorf("%s: state %q, want it left to Tim", s.Headline, s.State)
		}
	}
	if w := marks["Foundation plans to ship post-quantum keys by Q3 2027"]; w == nil || !w.Would || w.Meaning != 1 || w.Words != -8 {
		t.Errorf("the plan's mark %+v, want it could wait, meaning 1 and words -8: plans to and Q3 2027 in the headline and the title", w)
	}
	if w := marks["Exchange drained in an exploit today"]; w == nil || w.Would || w.Meaning != -1 {
		t.Errorf("the exploit's mark %+v, want it could not wait, meaning -1", w)
	}
	for _, h := range []string{"Filler", "Fees on Base up 40 % in a week", "Council plans a vote on fees next year"} {
		if w := marks[h]; w != nil {
			t.Errorf("%s: mark %+v, want none", h, w)
		}
	}
	if len(b.Order) != 0 {
		t.Errorf("order %v, want the brief left empty", b.Order)
	}
	asked := emb.asked[canWaitTask]
	if want := len(todayExamples) + len(laterExamples) + 2; asked != want {
		t.Errorf("asked about %d texts, want %d: the examples and the two headlines", asked, want)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if again := emb.asked[canWaitTask]; again != asked {
		t.Errorf("a second run asked about %d more texts, want none", again-asked)
	}
}

// When the embedding model fails, no story is marked, the run goes on,
// and it says why.
func TestAFailingEmbeddingModelMarksNoStory(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Foundation plans to ship post-quantum keys by Q3 2027", ""))
	m := &model{judge: func(string) string { return judgement("protocol", 4) }}
	emb := &waitEmbedder{fail: errors.New("the embedding model did not answer")}
	r, err := (&Editor{Store: st, Model: m.ask, Embed: emb.embed, Points: &Points{}}).Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	if len(b.Stories) != 1 || b.Stories[0].Wait != nil || r.NoWaits == "" || r.Looked != 0 {
		t.Errorf("stories %+v, looked %d, no waits %q, want no mark and the reason", b.Stories, r.Looked, r.NoWaits)
	}
}

// The words of a day of 50 stories, each of three items with a title
// and 600 characters of text, the most wordsLean reads of one.
func BenchmarkWordsLean(b *testing.B) {
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	text := strings.Repeat("Core developers agreed on the call to ship the upgrade by Q1 2027, after the devnet went live on 14 December. ", 6)
	items := map[string]store.Item{}
	var stories []store.Story
	for i := range 50 {
		s := store.Story{Headline: fmt.Sprintf("Client team %d plans release v1.%d.0 next week", i, i)}
		for k := range 3 {
			id := fmt.Sprintf("%d-%d", i, k)
			items[id] = store.Item{ID: id, Kind: "post", Title: s.Headline, Text: text}
			s.Items = append(s.Items, id)
		}
		stories = append(stories, s)
	}
	for b.Loop() {
		for _, s := range stories {
			wordsLean(s, items, day)
		}
	}
}
