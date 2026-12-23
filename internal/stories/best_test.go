package stories

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/engine"
	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// naming answers the comparing with the stories whose headlines are
// named, in that order.
func naming(headlines ...string) func(Ask) string {
	return func(a Ask) string {
		var order []string
		for _, h := range headlines {
			for line := range strings.Lines(a.User) {
				if n, rest, ok := strings.Cut(line, ". "); ok && strings.HasPrefix(rest, h) {
					order = append(order, n)
				}
			}
		}
		return `{"order":[` + strings.Join(order, ",") + `]}`
	}
}

// news is an item of the hour before now.
func news(now time.Time, id, link, title string) store.Item {
	it := item(id, link, title, "")
	it.At = now.Add(-time.Hour)
	return it
}

// headlines is the headlines of the stories ids of b.
func headlines(b store.Brief, ids []string) []string {
	var out []string
	for _, id := range ids {
		for _, s := range b.Stories {
			if s.ID == id {
				out = append(out, s.Headline)
			}
		}
	}
	return out
}

// The stories the judge gave the same score are compared once, and what
// the app takes into the brief starts with the story of the day. A run
// with nothing new asks nothing, and news worth a brief is compared with
// what is left.
func TestTheStoryOfTheDayIsTakenInFirst(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now,
		news(now, "a", "https://a.example/1", "Wallet adds a theme"),
		news(now, "b", "https://b.example/2", "Mainnet doubles its gas limit"),
		news(now, "c", "https://c.example/3", "Lender opens in Spain"),
		news(now, "d", "https://d.example/4", "Podcast on rollups"))
	m := &model{
		judge: func(user string) string {
			if strings.Contains(user, "Podcast") {
				return judgement("defi", 1)
			}
			return judgement("protocol", 4)
		},
		best: naming("Mainnet", "Lender"),
	}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(context.Background(), nil)
	if err != nil || r.Compared != 3 {
		t.Fatalf("result %+v, err %v, want the three stories proposed compared", r, err)
	}
	taken := func() []string {
		t.Helper()
		b, err := st.Brief(id)
		if err != nil {
			t.Fatal(err)
		}
		in, _ := ToTakeIn(&b, nil, nil, 8)
		return headlines(b, in)
	}
	if got, want := taken(), []string{"Mainnet doubles its gas limit", "Lender opens in Spain", "Wallet adds a theme"}; !slices.Equal(got, want) {
		t.Errorf("the app takes in %q, want %q", got, want)
	}

	if r, err = e.Run(context.Background(), nil); err != nil || r.Compared != 0 || m.asked["best"] != 1 {
		t.Errorf("result %+v, err %v, asked %d times, want nothing compared again", r, err, m.asked["best"])
	}

	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Items = append(b.Items, news(now, "e", "https://e.example/5", "Court clears the largest exchange"))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m.best = naming("Court", "Mainnet")
	if r, err = e.Run(context.Background(), nil); err != nil || r.Compared != 4 {
		t.Fatalf("result %+v, err %v, want the new story compared with the three", r, err)
	}
	if got := taken(); !slices.Equal(got[:2], []string{"Court clears the largest exchange", "Mainnet doubles its gas limit"}) {
		t.Errorf("the app takes in %q, want the new story first", got)
	}
}

// An answer that does not fit keeps the order there was, ends nothing
// and is asked for again by the next run.
func TestAComparingThatDoesNotFitIsAskedAgain(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now,
		news(now, "a", "https://a.example/1", "Wallet adds a theme"),
		news(now, "b", "https://b.example/2", "Mainnet doubles its gas limit"))
	m := &model{
		judge: func(string) string { return judgement("protocol", 4) },
		best:  func(Ask) string { return `{"order":[9]}` },
	}
	e := &Editor{Store: st, Model: m.ask}
	if r, err := e.Run(context.Background(), nil); err != nil || r.Unfit != 1 || r.Compared != 0 || r.Judged != 2 {
		t.Fatalf("result %+v, err %v, want both judged and one answer that did not fit", r, err)
	}
	m.best = naming("Mainnet")
	if r, err := e.Run(context.Background(), nil); err != nil || r.Compared != 2 {
		t.Fatalf("result %+v, err %v, want them compared by the next run", r, err)
	}
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if got := headlines(b, b.Best.Order); !slices.Equal(got, []string{"Mainnet doubles its gas limit"}) {
		t.Errorf("the stories of the day are %q", got)
	}
}

// Only news the judge proposed and nobody acted on is compared.
func TestWhatIsCompared(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	story := func(id string, change func(*store.Story)) store.Story {
		s := store.Story{ID: id, Headline: id, Items: []string{"i " + id}, Score: 4, Judged: "of " + id}
		change(&s)
		return s
	}
	b := store.Brief{ID: "2026-12-23", Window: store.Window{From: at.Add(-24 * time.Hour), To: at}, Stories: []store.Story{
		story("b", func(*store.Story) {}),
		story("a", func(s *store.Story) { s.Score = 5 }),
		story("small", func(s *store.Story) { s.Score = 3 }),
		story("unjudged", func(s *store.Story) { s.Judged = "" }),
		story("elsewhere", func(s *store.Story) { s.Elsewhere = true }),
		story("again", func(s *store.Story) { s.Again = &store.Again{} }),
		story("in the brief", func(s *store.Story) { s.State = store.StateBrief }),
		story("rejected", func(s *store.Story) { s.State = store.StateReject }),
		story("noted", func(s *store.Story) { s.Note = "Later." }),
		story("code", func(*store.Story) {}),
		story("old", func(*store.Story) {}),
	}}
	for _, s := range b.Stories {
		it := store.Item{ID: s.Items[0], Title: s.Headline, At: at.Add(-time.Hour), Code: s.ID == "code"}
		if s.ID == "old" {
			it.At = at.Add(-10 * 24 * time.Hour)
		}
		b.Items = append(b.Items, it)
	}
	var got []string
	for _, s := range toCompare(&b) {
		got = append(got, s.ID)
	}
	if want := []string{"a", "b"}; !slices.Equal(got, want) {
		t.Errorf("compared %q, want %q", got, want)
	}
}

// A hack stands before the story of the day, and a story the judge
// proposes no more is none, however it was compared.
func TestTheStoriesOfTheDayStandUnderTheHacks(t *testing.T) {
	t.Parallel()
	b := &store.Brief{
		Best: store.Best{Order: []string{"fell", "best", "next"}},
		Stories: []store.Story{
			{ID: "large", Items: []string{"l1", "l2"}, Score: 5},
			{ID: "next", Items: []string{"n"}, Score: 4},
			{ID: "best", Items: []string{"b"}, Score: 4},
			{ID: "fell", Items: []string{"f"}, Score: 2},
			{ID: "hack", Items: []string{"h"}, Score: 4},
		},
		Items: []store.Item{
			{ID: "h", Title: "Exploit drains Black Check", Text: "The contract and its pool on Base."},
			{ID: "l1", Title: "One"}, {ID: "l2", Title: "One, told again"}, {ID: "n", Title: "Two"}, {ID: "b", Title: "Three"}, {ID: "f", Title: "Four"},
		},
	}
	var ss []*store.Story
	for i := range b.Stories {
		ss = append(ss, &b.Stories[i])
	}
	slices.SortStableFunc(ss, Better(b, itemsOf(b)))
	if got, want := idsOf(ss), []string{"hack", "best", "next", "large", "fell"}; !slices.Equal(got, want) {
		t.Errorf("the order is %q, want %q", got, want)
	}
}

// The largest day is compared by the model as it is kept loaded: an ask
// bigger than that loads it again with twice the room, see fit.
func TestTheLargestComparingFitsTheModelAsLoaded(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{}
	var ss []*store.Story
	for i := range compareMost {
		id := fmt.Sprint(i)
		items[id] = store.Item{ID: id, Title: strings.Repeat("title ", 100), Text: strings.Repeat("text ", 400)}
		ss = append(ss, &store.Story{ID: id, Headline: strings.Repeat("headline ", 60), Items: []string{id}})
	}
	a := CompareAsk(ss, items)
	if size, room := runes.Len(a.System)+runes.Len(a.User), engine.PromptRoom(a.MaxTokens, a.Think); size > room {
		t.Errorf("the comparing has %d letters, and the model as loaded takes %d", size, room)
	}
}

func TestParseBest(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		answer string
		want   []int
	}{
		{`{"order":[3,1]}`, []int{2, 0}},
		{`{"order":[2,2,1]}`, []int{1, 0}},
		{`{"order":[]}`, nil},
		{`{"order":[4]}`, nil},
		{`{"order":[0]}`, nil},
		{`{"order":[1,2,3,1,2,3]}`, nil},
		{`{"order":[1],"why":"it is large"}`, nil},
		{`{}`, nil},
		{`the third`, nil},
	} {
		got, err := ParseBest(c.answer, 3)
		if !slices.Equal(got, c.want) || (err != nil) != (c.want == nil) {
			t.Errorf("%s gives %v, %v, want %v", c.answer, got, err, c.want)
		}
	}
}

func FuzzParseBest(f *testing.F) {
	f.Add(`{"order":[3,1]}`, 3)
	f.Add(`{"order":[0,-1,99999999999999999999]}`, 2)
	f.Fuzz(func(t *testing.T, answer string, n int) {
		got, err := ParseBest(answer, n)
		if err != nil {
			return
		}
		if len(got) == 0 || len(got) > bestMost {
			t.Fatalf("%d stories from %q", len(got), answer)
		}
		for i, at := range got {
			if at < 0 || at >= n || slices.Contains(got[:i], at) {
				t.Fatalf("%v of %d stories from %q", got, n, answer)
			}
		}
	})
}
