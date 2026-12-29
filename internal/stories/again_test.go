package stories

import (
	"context"
	"errors"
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

// What a brief told of a story is news told, though the story's post said something
// else: a story on how much is bet in prediction markets told that Congress had
// banned some of those bets, and a post on that alone was in the next brief by the
// app itself, report of 29 December 2026. It goes by the draft the brief had, not by
// one passed over, and another hack is another event, however alike it is told.
func TestNewsABriefToldInItsOwnWordsIsMarked(t *testing.T) {
	t.Parallel()
	bets := post("bets", "Thirty billion dollars were bet in prediction markets in November", day)
	hack := store.Item{ID: "hack", Kind: "event", At: day, URL: "https://hacks.example/1", Text: "Acme lost funds on Ethereum"}
	law := store.Draft{Headline: "Congress bans war and death contracts", Blurb: "The act stops registered platforms from listing them."}
	other := store.Draft{Headline: "Volume of bets reaches a record", Blurb: "It is five times what it was a year ago."}
	thief := store.Draft{Headline: "Thief drains the vault of lending protocol Acme", Blurb: "The attacker minted shares for nothing."}
	for _, c := range []struct {
		name   string
		of     store.Item
		drafts []store.Draft
		picked int
		now    store.Item
		want   bool
		state  string
	}{
		{"what its brief told", bets, []store.Draft{other, law}, 1, post("n", "Congress bans war and death contracts as the fight over sports goes on", day), true, store.StateAccept},
		{"a draft passed over", bets, []store.Draft{other, law}, 0, post("n", "Congress bans war and death contracts as the fight over sports goes on", day), false, store.StateAccept},
		{"another ruling on the same markets", bets, []store.Draft{other, law}, 1, post("n", "A court in Massachusetts rules that sports contracts are no swaps", day), false, store.StateAccept},
		{"a post on the hack told", hack, []store.Draft{thief}, 0, post("n", "Thief drains the vault of lending protocol Acme by minting shares", day), true, store.StateAccept},
		{"a post on another hack", hack, []store.Draft{thief}, 0, post("n", "Thief drains the vault of lending protocol Beta by minting shares", day), false, store.StateAccept},
		{"a post on a hack that names nobody", hack, []store.Draft{thief}, 0, post("n", "Thief drains the vault of a lending protocol by minting shares", day), false, store.StateAccept},
		{"another hack", hack, []store.Draft{thief}, 0, store.Item{ID: "n", Kind: "event", At: day, URL: "https://hacks.example/2", Text: "Thief drains the vault of lending protocol Acme by minting shares"}, false, store.StateAccept},
		{"a story in the brief and not done", bets, []store.Draft{other, law}, 1, post("n", "Congress bans war and death contracts as the fight over sports goes on", day), true, store.StateBrief},
		{"a draft no reader saw", bets, []store.Draft{other, law}, 1, post("n", "Congress bans war and death contracts as the fight over sports goes on", day), false, store.StateReject},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			now := day
			st := openClock(t, &now)
			first := tellBefore(t, st, day, map[string]string{c.of.ID: c.state}, c.of)
			if err := st.UpdateBrief(first, func(b *store.Brief) error {
				b.Stories[0].Drafts, b.Stories[0].Picked = c.drafts, c.picked
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			now = day.AddDate(0, 0, 1)
			id := withItems(t, st, now, c.now)
			res, err := (&Editor{Store: st}).Run(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			want, marked := "", []Retold(nil)
			if c.want {
				want, marked = first+" "+c.of.ID, []Retold{{Story: "n", Again: store.Again{Brief: first, Story: c.of.ID}, Told: true}}
			}
			if got := againIn(t, st, id)["n"]; got != want {
				t.Errorf("the story tells %q again, want %q", got, want)
			}
			if len(res.Again) == 1 && len(marked) == 1 {
				marked[0].Story = res.Again[0].Story
			}
			if !slices.Equal(res.Again, marked) {
				t.Errorf("the run says %+v, want %+v", res.Again, marked)
			}
		})
	}
}

// The next post of a series is written as the last was, so it ties to it,
// but it is never old news: the call after the one Tim rejected, or the
// day's liquidations. A story one of them is in is not old news either.
// The same post told once more is, and so is a number in the title of
// another source, or in one that begins in other words.
func TestTheNextPostOfASeriesIsNews(t *testing.T) {
	t.Parallel()
	titled := func(id string, source int64, title, text string) store.Item {
		it := post(id, text, day)
		it.Source, it.Title = source, title
		return it
	}
	const (
		call  = "Developers of Ethereum met on the call and agreed the scope of the next fork"
		money = "Traders lost money on positions closed by force, by data of Coinglass"
	)
	before := []earlier{{by: store.Again{Brief: "b", Story: "s"}, items: []store.Item{
		titled("w250", 1, "Ethereum Protocol Update: ACDE #250", call),
		titled("w251", 1, "Ethereum Protocol Update: ACDE #251", call),
		titled("w473", 2, "Crypto liquidations total $473 million in 24 hours, split evenly", money),
		titled("plain", 3, "Gala Games bridge is drained by an attacker", money),
		titled("w12", 5, "DeFi Markets Update 2026-12-12", money),
		titled("bip", 6, "Bitcoin developers weigh BIP 363 for signatures", call),
	}}}
	for _, c := range []struct {
		name  string
		items []store.Item
		old   bool
	}{
		{"the next call", []store.Item{titled("n", 1, "Ethereum Protocol Update: ACDC #194", call)}, false},
		{"the next day's number", []store.Item{titled("n", 2, "Crypto liquidations total $265 million in 24 hours, most of them longs", money)}, false},
		{"the next call among posts on the last", []store.Item{titled("n", 1, "Ethereum Protocol Update: ACDC #194", call), titled("o", 4, "", call), titled("p", 5, "", call)}, false},
		{"a day whose number is the month's too", []store.Item{titled("n", 5, "DeFi Markets Update 2026-12-17", money)}, false},
		{"a title with two words alike", []store.Item{titled("n", 6, "Bitcoin developers drop BIP 360 for signatures", call)}, true},
		{"the last call once more", []store.Item{titled("n", 1, "Ethereum Protocol Update: ACDE #251", call)}, true},
		{"the last call in more words", []store.Item{titled("n", 1, "Ethereum Protocol Update: ACDE #251, 90 minutes long", call)}, true},
		{"the last number in fewer words", []store.Item{titled("n", 2, "Crypto liquidations total $473 million", money)}, true},
		{"another source's number", []store.Item{titled("n", 4, "Crypto liquidations total $480 million in 24 hours", money)}, true},
		{"a title that begins in other words", []store.Item{titled("n", 2, "Crypto traders lose $480 million in 24 hours", money)}, true},
		{"a title with no number", []store.Item{titled("n", 3, "Gala Games bridge is drained", money)}, true},
	} {
		b := &store.Brief{Items: c.items, Stories: []store.Story{{ID: "new"}}}
		// Every item means the same, so each ties to every story before.
		points := map[string][]float32{"w250": {1}, "w251": {1}, "w473": {1}, "plain": {1}, "w12": {1}, "bip": {1}}
		for _, it := range c.items {
			b.Stories[0].Items = append(b.Stories[0].Items, it.ID)
			points[it.ID] = []float32{1}
		}
		back := retold(b, before, points)
		markAgain(b, before, back, nil, true)
		if got := b.Stories[0].Again != nil; got != c.old {
			t.Errorf("%s is old news: %v, want %v", c.name, got, c.old)
		}
		// A mark a run before left goes too, the model there or not.
		b.Stories[0].Again = &store.Again{Brief: "b", Story: "s"}
		markAgain(b, before, back, nil, false)
		if got := b.Stories[0].Again != nil; got != c.old {
			t.Errorf("%s stays old news: %v, want %v", c.name, got, c.old)
		}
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
		if got := len(retold(b, before, points).by["n"]) == 1; got != c.want {
			v := weighed([]store.Item{was, b.Items[0]})
			t.Errorf("%q at %.2f in meaning and %.2f in words is the same news: %v, want %v", c.text, c.meaning, cosine(v[0], v[1]), got, c.want)
		}
	}
}

// Only news is held against news. Numbers of a dashboard, changes to
// code and items whose words are gone tell nothing again and are told
// by nothing, two events are two things that happened, and a story set
// aside as not about crypto takes no mark.
func TestOnlyNewsIsToldAgain(t *testing.T) {
	t.Parallel()
	const words = "The bridge of Gala Games lost billions of tokens"
	of := func(id, kind string, code bool) store.Item {
		it := post(id, words, day)
		it.Kind, it.Code = kind, code
		return it
	}
	now := day
	st := openClock(t, &now)
	gone := store.Item{ID: "gone", At: day, Kind: "post"}
	all := []store.Item{of("news", "post", false), of("number", "finding", false), of("code", "merged", true), gone}
	states := map[string]string{}
	for _, it := range all {
		states[it.ID] = store.StateReject
	}
	tellBefore(t, st, day, states, all...)
	now = day.AddDate(0, 0, 1)
	b, err := st.Brief(withItems(t, st, now))
	if err != nil {
		t.Fatal(err)
	}
	before, err := earlierNews(st, &b)
	if err != nil || len(before) != 1 || len(before[0].items) != 1 || before[0].items[0].ID != "news" {
		t.Errorf("the news before is %+v, %v, want the post alone", before, err)
	}

	event := []earlier{{items: []store.Item{of("w", "event", false)}}}
	b.Items = []store.Item{of("n", "post", false), of("f", "finding", false), of("c", "merged", true), of("e", "event", false)}
	by := retold(&b, event, nil)
	if len(by.by) != 1 || len(by.by["n"]) != 1 {
		t.Errorf("told again are %v, want the post alone", by.by)
	}
	b.Stories = []store.Story{{ID: "aside", Items: []string{"n"}, Aside: true}, {ID: "news", Items: []string{"n"}}}
	markAgain(&b, event, by, nil, true)
	if b.Stories[0].Again != nil || b.Stories[1].Again == nil {
		t.Errorf("stories %+v, want the one not set aside marked", b.Stories)
	}
}

// A run that measured no meaning, its model failed or gone, finds fewer
// ties, so it takes no mark away that an earlier run found by meaning:
// the app would take the old story into the brief.
func TestARunWithoutTheModelKeepsTheMarks(t *testing.T) {
	t.Parallel()
	now := day
	st := openClock(t, &now)
	first := tellBefore(t, st, day, map[string]string{"was": store.StateAccept}, post("was", "Devnet 3 for the next Ethereum fork starts today", day))
	now = day.AddDate(0, 0, 1)
	id := withItems(t, st, now, post("n", "Client teams of Ethereum opened a devnet", now))
	e := &Editor{Store: st, Embed: ownMeaning()}
	want := first + " was"
	for _, embed := range []Embed{ownMeaning(), func(context.Context, []string) ([][]float32, error) {
		return nil, errors.New("the model did not start")
	}, nil} {
		e.Embed = embed
		if _, err := e.Run(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		if got := againIn(t, st, id)["n"]; got != want {
			t.Errorf("the story tells again %q, want %q", got, want)
		}
		// A new item each time, so the next run groups.
		writeItems(t, st, id, post(fmt.Sprint("more", now.Unix()), "Something else entirely", now))
		now = now.Add(time.Hour)
	}
}

// A story marked is news of its own again once new items outweigh what
// was told, one Tim acted on too, which is never marked anew.
func TestAStoryThatGainsNewsIsNoLongerToldAgain(t *testing.T) {
	t.Parallel()
	before := []earlier{{by: store.Again{Brief: "b", Story: "s"}}}
	by := lookBack{by: map[string][]int{"a": {0}}}
	b := &store.Brief{Stories: []store.Story{{ID: "one", Items: []string{"a"}}, {ID: "noted", Items: []string{"a"}, Note: "mine"}, {ID: "named", Items: []string{"a"}}}}
	markAgain(b, before, by, map[string]bool{"named": true}, true)
	if b.Stories[0].Again == nil || b.Stories[1].Again != nil || b.Stories[2].Again != nil {
		t.Fatalf("stories %+v, want only the one nobody touched marked", b.Stories)
	}
	for _, note := range []string{"", "mine"} {
		s := &b.Stories[0]
		s.Items, s.Note, s.Again = []string{"a", "new"}, note, &before[0].by
		if got := markAgain(b, before, by, nil, true); s.Again != nil || slices.ContainsFunc(got, func(r Retold) bool { return r.Story == "one" }) {
			t.Errorf("story %+v, want no mark once half of it is new", *s)
		}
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
			out[i].Title = fmt.Sprintf("Client team news %d", i)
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
