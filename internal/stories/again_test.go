package stories

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// post is an item of news with a page of its own.
func post(id, text string, at time.Time, links ...string) store.Item {
	return store.Item{ID: id, URL: "https://" + id + ".example/post/" + id, Text: text, At: at, Kind: "post", Links: links}
}

// tellBefore starts a brief at now that holds a story for each of its,
// named as its item, in the state states gives it, and sends it.
func tellBefore(t *testing.T, st *store.Store, now time.Time, states map[string]string, its ...store.Item) string {
	t.Helper()
	id := withItems(t, st, now, its...)
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		for _, it := range its {
			b.Stories = append(b.Stories, store.Story{ID: it.ID, Items: []string{it.ID}, State: states[it.ID]})
		}
		Order(b)
		b.Step = store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// againIn is the story each item's story of the brief id tells again,
// "" for news of its own, by the ID of the story's first item.
func againIn(t *testing.T, st *store.Store, id string) map[string]string {
	t.Helper()
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, s := range b.Stories {
		out[s.Items[0]] = ""
		if s.Again != nil {
			out[s.Items[0]] = s.Again.Brief + " " + s.Again.Story
		}
	}
	return out
}

// ownMeaning is embedder, but a text with none of its words has a
// meaning of its own rather than the one of every other such text.
func ownMeaning() Embed {
	m, others := &embedder{}, 0
	return func(ctx context.Context, texts []string) ([][]float32, error) {
		points, err := m.embed(ctx, texts)
		for i, p := range points {
			last := len(p) - 1
			points[i] = append(p, make([]float32, 100)...)
			if p[last] == 1 {
				others++
				points[i][last], points[i][last+others] = 0, 1
			}
		}
		return points, err
	}
}

// News a brief of the last days ran, or that Tim rejected in one, is
// marked when it comes back as a new story, whoever tells it and in
// whatever words. News he only passed over is not, nor is a post that
// shares no more than an EIP with an old story, a story that is half
// new, or news as old as store.FreshDays.
func TestNewsOfARecentBriefIsMarkedWhenItComesBack(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	const (
		gala    = "An attacker minted billions of GALA tokens on the bridge of Gala Games and sold them"
		vote    = "Holders vote on the emissions schedule of a lending market until Friday evening"
		eip     = "EIP-8141 gains a frame that proves a signature"
		reports = "https://wire.example/reports/7"
	)
	for _, c := range []struct {
		name  string
		after int
		items []store.Item
		want  map[string]string
	}{
		{"what the brief ran, in the same words", 1, []store.Item{post("n", gala+" again", day)}, map[string]string{"n": "ran"}},
		{"what the brief ran, in other words", 1, []store.Item{post("n", "Client teams opened a devnet", day)}, map[string]string{"n": "devnet"}},
		{"what Tim rejected", 1, []store.Item{post("n", "Lido pays its operators in another way", day)}, map[string]string{"n": "rejected"}},
		{"what Tim passed over", 1, []store.Item{post("n", vote, day)}, map[string]string{"n": ""}},
		{"an EIP an old story named", 1, []store.Item{post("n", "EIP-8141 drops the hash of the whole transaction from its opcode list", day)}, map[string]string{"n": ""}},
		{"a story half of it new", 1, []store.Item{post("n", gala, day, reports), post("o", "A rollup turns on proofs for withdrawals of every size", day.Add(time.Hour), reports)}, map[string]string{"n": ""}},
		{"four days later", 4, []store.Item{post("n", gala, day.AddDate(0, 0, 3))}, map[string]string{"n": "ran"}},
		{"five days later", 5, []store.Item{post("n", gala, day.AddDate(0, 0, 4))}, map[string]string{"n": ""}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			now := day
			st := openClock(t, &now)
			first := tellBefore(t, st, day, map[string]string{"ran": store.StateAccept, "devnet": store.StateBrief, "eip": store.StateAccept, "rejected": store.StateReject},
				post("ran", gala, day), post("devnet", "Devnet 3 for the next fork starts today", day), post("eip", eip, day),
				post("rejected", "Lido changes how it rewards those who run its nodes", day), post("passed", vote, day))
			now = day.AddDate(0, 0, c.after)
			id := withItems(t, st, now, c.items...)
			res, err := (&Editor{Store: st, Embed: ownMeaning()}).Run(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			marked := 0
			for it, s := range c.want {
				if s != "" {
					c.want[it] = first + " " + s
					marked++
				}
			}
			if got := againIn(t, st, id); fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("the stories tell again %v, want %v", got, c.want)
			}
			if len(res.Again) != marked {
				t.Errorf("the run says %+v, want %d", res.Again, marked)
			}
		})
	}
}

// openClock is openStore on a clock that stands at now, which the test
// moves.
func openClock(t *testing.T, now *time.Time) *store.Store {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// Two items near in meaning and in words are the same news though
// neither reaches its own bar. Near in one of them alone, they are not.
func TestNearInMeaningAndWordsIsTheSameNews(t *testing.T) {
	t.Parallel()
	was := post("w", "The staff of the SEC says pools that lend onchain need no registration as securities", day)
	before := []earlier{{by: store.Again{Brief: "b", Story: "s"}, items: []store.Item{was}}}
	near, far := "Pools that lend onchain stay out of the securities rules, a notice of the regulator reads this morning", "A notice of the regulator reads this morning that nobody has to ask for a licence before lending"
	for _, c := range []struct {
		text    string
		meaning float32
		want    bool
	}{{near, 0.78, true}, {near, 0.70, false}, {far, 0.78, false}, {far, 0.80, true}} {
		b := &store.Brief{Items: []store.Item{post("n", c.text, day)}}
		points := map[string][]float32{"w": {1, 0}, "n": {c.meaning, 0.6}}
		if got := len(retold(b, before, points)["n"]) == 1; got != c.want {
			v := weighed([]store.Item{was, b.Items[0]})
			t.Errorf("%q at %.2f in meaning and %.2f in words is the same news: %v, want %v", c.text, c.meaning, cosine(v[0], v[1]), got, c.want)
		}
	}
}

// A story marked is news of its own again once new items outweigh what
// was told, and one Tim acted on is left as it is.
func TestAStoryThatGainsNewsIsNoLongerToldAgain(t *testing.T) {
	t.Parallel()
	before := []earlier{{by: store.Again{Brief: "b", Story: "s"}}}
	by := map[string][]int{"a": {0}}
	b := &store.Brief{Stories: []store.Story{{ID: "one", Items: []string{"a"}}, {ID: "noted", Items: []string{"a"}, Note: "mine"}, {ID: "named", Items: []string{"a"}}}}
	markAgain(b, before, by, map[string]bool{"named": true})
	if b.Stories[0].Again == nil || b.Stories[1].Again != nil || b.Stories[2].Again != nil {
		t.Fatalf("stories %+v, want only the one nobody touched marked", b.Stories)
	}
	b.Stories[0].Items = append(b.Stories[0].Items, "new")
	if got := markAgain(b, before, by, nil); b.Stories[0].Again != nil || slices.ContainsFunc(got, func(r Retold) bool { return r.Story == "one" }) {
		t.Errorf("story %+v, want no mark once half of it is new", b.Stories[0])
	}
}

// A brief starts with the points of the one before, so the model is
// asked nothing about the news told there, only about what is new.
func TestTheNewsOfTheBriefBeforeIsNotAskedAgain(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	st := openClock(t, &now)
	m := &embedder{}
	e := &Editor{Store: st, Embed: m.embed, Embedder: "qwen3"}
	run := func() {
		t.Helper()
		if _, err := e.Run(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
	}
	first := withItems(t, st, now, post("a", "Devnet 3 for the next Ethereum fork starts today", now), post("b", "A rollup on Ethereum turns on proofs", now))
	run()
	if err := st.UpdateBrief(first, func(b *store.Brief) error {
		b.Stories[0].State = store.StateAccept
		Order(b)
		b.Step = store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 1)
	id := withItems(t, st, now, post("c", "Client teams of Ethereum opened a devnet", now))
	run()
	if m.asked != 3 {
		t.Errorf("asked about %d texts in all, want 3, each item once", m.asked)
	}
	if got := againIn(t, st, id); got["c"] == "" {
		t.Errorf("the stories tell again %v, want c's marked by the point kept", got)
	}
}

// The items of a full day held against five briefs of news told, their
// points of the embedding model's 1,024 numbers.
func BenchmarkRetold(b *testing.B) {
	points := map[string][]float32{}
	news := func(kind string, n int) []store.Item {
		out := make([]store.Item, n)
		for i := range out {
			out[i] = post(fmt.Sprint(kind, i), fmt.Sprintf("Client team %d ships release %d of the node with faster sync, lower memory and a fix for peers %d", i%30, i, i%7), day)
			p := make([]float32, 1024)
			p[i%25], p[25+i] = 0.85, 0.53
			points[out[i].ID] = p
		}
		return out
	}
	var before []earlier
	for i, it := range news("told", 300) {
		if i%6 == 0 {
			before = append(before, earlier{})
		}
		before[len(before)-1].items = append(before[len(before)-1].items, it)
	}
	br := &store.Brief{Items: news("new", 500)}
	for b.Loop() {
		retold(br, before, points)
	}
}
