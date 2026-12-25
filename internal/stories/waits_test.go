package stories

import (
	"context"
	"errors"
	"fmt"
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
		// 3 for a security advisory, which is news of the day as a
		// release is.
		{"an advisory", "Peers can crash geth", store.Item{Kind: "advisory", Title: "Peers can crash geth"}, 3},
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

// "In" and the year of the day leans toward later, a look over the
// year, in every year alike: the rule reads the year off the day, so it
// does not shift on 1 January. Last year's leans nowhere.
func TestTheYearOfTheDayLeansTheSameInEveryYear(t *testing.T) {
	t.Parallel()
	for _, year := range []int{2026, 2027, 2031} {
		day := time.Date(year, 12, 16, 9, 0, 0, 0, time.UTC)
		this := store.Story{Headline: fmt.Sprintf("Tokenized treasuries grew fivefold in %d", year)}
		if got := wordsLean(this, nil, day); got != -3 {
			t.Errorf("%d: the year's own lean %d, want -3, once and twice more", year, got)
		}
		last := store.Story{Headline: fmt.Sprintf("Tokenized treasuries grew fivefold in %d", year-1)}
		if got := wordsLean(last, nil, day); got != 0 {
			t.Errorf("%d: last year's lean %d, want 0", year, got)
		}
	}
}

// waitEmbedder is an embedding model for every task: for whether a
// story can wait, the examples of the day on one axis, those that can
// wait on another, and a headline on the second when it plans, and for
// any other task every text its own axis, so nothing joins by meaning.
// during, when set, runs once as it is first asked whether stories can
// wait, as if something happened while the model worked.
type waitEmbedder struct {
	mu     sync.Mutex
	asked  int
	fail   error
	during func()
}

func (m *waitEmbedder) embed(_ context.Context, texts []string) ([][]float32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([][]float32, len(texts))
	waits := false
	for i, t := range texts {
		p := make([]float32, 64)
		q, ok := strings.CutPrefix(t, canWaitTask)
		switch {
		case !ok:
			p[2+i%62] = 1
		case slices.Contains(laterExamples, q) || strings.Contains(q, "plans"):
			p[1], waits = 1, true
		default:
			p[0], waits = 1, true
		}
		out[i] = p
	}
	if !waits {
		return out, nil
	}
	m.asked += len(texts)
	if m.during != nil {
		m.during()
		m.during = nil
	}
	if m.fail != nil {
		return nil, m.fail
	}
	return out, nil
}

// After a run, a story judged worth a brief that plans something for
// later is marked as one that could wait, one that tells what happened
// is marked as one that could not, and neither moves: Tim's acts are
// measured against the marks first. Both checks must agree, so a
// headline that plans in words of the day does not wait. A story judged
// too low, one about another chain, one Tim touched and one of a
// dashboard's numbers get no mark. One judged again while the model
// worked is marked by the next run, which asks of nothing else.
func TestARunMarksTheStoriesThatCouldWaitAndMovesNone(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	finding := item("d", "https://d.example/4", "Fees on Base up 40 % in a week", "")
	finding.Kind = "finding"
	const (
		plan    = "Foundation plans to ship post-quantum keys by Q3 2027"
		exploit = "Exchange drained in an exploit today"
		mixed   = "Team plans to relaunch today after the exploit drained the pool"
		solana  = "Solana lender plans to open vaults next year"
		study   = "Rollup team plans a fee market study"
	)
	id := withItems(t, st, now,
		item("a", "https://a.example/1", plan, ""),
		item("b", "https://b.example/2", exploit, ""),
		item("c", "https://c.example/3", "Filler", ""),
		finding,
		item("e", "https://e.example/5", "Council plans a vote on fees next year", ""),
		item("f", "https://f.example/6", mixed, ""),
		item("g", "https://g.example/7", solana, ""),
		item("h", "https://h.example/8", study, ""))
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories = append(b.Stories, store.Story{ID: "rejected", Items: []string{"e"}, Headline: "Council plans a vote on fees next year", State: store.StateReject})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m := &model{judge: func(user string) string {
		switch {
		case strings.Contains(user, "Filler"):
			return judgement("defi", 2)
		case strings.Contains(user, "Solana"):
			return `{"chain": "Solana", "section": "defi", "score": 4}`
		}
		return judgement("protocol", 4)
	}}
	emb := &waitEmbedder{during: func() {
		// The story is judged again while the model works.
		if err := st.UpdateOpen(id, func(b *store.Brief) error {
			for i := range b.Stories {
				if b.Stories[i].Headline == study {
					b.Stories[i].Judged = "judged again"
				}
			}
			return nil
		}); err != nil {
			t.Error(err)
		}
	}}
	e := &Editor{Store: st, Model: m.ask, Embed: emb.embed}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Looked != 3 || r.Waits != 1 || r.NoWaits != "" {
		t.Errorf("looked at %d, %d could wait, no waits %q, want 3 looked at and 1", r.Looked, r.Waits, r.NoWaits)
	}
	marks := func() map[string]*store.Wait {
		b, _ := st.Brief(id)
		out := map[string]*store.Wait{}
		for _, s := range b.Stories {
			out[s.Headline] = s.Wait
			if s.ID != "rejected" && s.State != "" {
				t.Errorf("%s: state %q, want it left to Tim", s.Headline, s.State)
			}
		}
		if len(b.Order) != 0 {
			t.Errorf("order %v, want the brief left empty", b.Order)
		}
		return out
	}
	got := marks()
	if w := got[plan]; w == nil || !w.Would || w.Meaning != 1 || w.Words != -8 {
		t.Errorf("the plan's mark %+v, want it could wait, meaning 1 and words -8: plans to and Q3 2027 in the headline and the title", w)
	}
	if w := got[exploit]; w == nil || w.Would || w.Meaning != -1 {
		t.Errorf("the exploit's mark %+v, want it could not wait, meaning -1", w)
	}
	if w := got[mixed]; w == nil || w.Would || w.Meaning != 1 || w.Words != 8 {
		t.Errorf("the mixed story's mark %+v, want it could not wait: meaning 1 leans later, words 8 lean to the day", w)
	}
	for _, h := range []string{"Filler", "Fees on Base up 40 % in a week", "Council plans a vote on fees next year", solana, study} {
		if w := got[h]; w != nil {
			t.Errorf("%s: mark %+v, want none", h, w)
		}
	}
	asked := emb.asked
	if want := len(todayExamples) + len(laterExamples) + 4; asked != want {
		t.Errorf("asked about %d texts, want %d: the examples and four headlines", asked, want)
	}
	r, err = e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if again := emb.asked - asked; again != len(todayExamples)+len(laterExamples)+1 || r.Looked != 1 {
		t.Errorf("a second run asked about %d more texts and looked at %d, want the examples and the study's headline", again, r.Looked)
	}
	if w := marks()[study]; w == nil || !w.Would {
		t.Errorf("the study's mark %+v after the second run, want it could wait", w)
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
	r, err := (&Editor{Store: st, Model: m.ask, Embed: emb.embed}).Run(context.Background(), nil)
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

// Issue 567: a date with no year is the nearest one, across New Year too,
// and only the name of a month is one.
func TestADateWithNoYearIsTheNearest(t *testing.T) {
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		text        string
		on          time.Time
		same, ahead int
	}{
		{"the upgrade goes live on 14 january", day(2026, 12, 28), 0, 1},
		{"the upgrade goes live on jan. 14", day(2026, 12, 28), 0, 1},
		{"the bridge opens on january 1st", day(2026, 12, 31), 1, 0},
		{"the bridge was drained on 31 december", day(2027, 1, 1), 1, 0},
		{"the vote ended on 20 december", day(2027, 1, 4), 0, 0},
		{"the vote ended on 20 december 2026", day(2027, 1, 4), 0, 0},
		{"the vote ends on 20 december 2027", day(2027, 1, 4), 0, 1},
		{"the vote ended on 3 march", day(2027, 5, 10), 0, 0},
		{"the call on 9 sept, then on 24 oct.", day(2027, 9, 8), 1, 1},
		{"the fork is on 29 february", day(2027, 12, 20), 0, 1},
		{"the fork is on 29 february", day(2026, 12, 20), 0, 0},
		{"the call on 31 june", day(2027, 6, 30), 0, 0},
		{"the call on 0 june and on 45 june", day(2027, 6, 1), 0, 0},
		{"the fund trades on 30 decentralized exchanges", day(2026, 12, 24), 0, 0},
		{"it lists 10 markets", day(2027, 1, 4), 0, 0},
		{"it took 24 decisions", day(2026, 12, 24), 0, 0},
		{"it joined 5 novel and 3 separate chains", day(2026, 11, 1), 0, 0},
	} {
		if same, ahead := dates(c.text, c.on); same != c.same || ahead != c.ahead {
			t.Errorf("%s, read on %s: %d of the day and %d ahead, want %d and %d", c.text, c.on.Format("2 Jan 2006"), same, ahead, c.same, c.ahead)
		}
	}
}
