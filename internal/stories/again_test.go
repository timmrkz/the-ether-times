package stories

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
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
		back := retold(b, before, points, nil)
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

// Whether a new post tells what an earlier brief told is settled as two posts of
// one day are, with what that brief said of its story as one more post. Nobody is
// asked of a story the user touched, and what the user is told once is asked once.
func TestAPostIsSettledBesideWhatWasTold(t *testing.T) {
	t.Parallel()
	now := day
	st := openClock(t, &now)
	first := tellBefore(t, st, day, map[string]string{"act": store.StateAccept, "bridge": store.StateReject},
		post("act", "Lawmakers want a rule for markets on elections", day), post("bridge", "A bridge between two rollups halts", day))
	if err := st.UpdateBrief(first, func(b *store.Brief) error {
		b.Stories[0].Drafts = []store.Draft{{Headline: "Congress bans bets on war", Blurb: "The act passed both chambers."}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = day.AddDate(0, 0, 1)
	id := withItems(t, st, now, post("ban", "Bets on war are now against the law", now), post("fund", "A treasury buys coins", now), post("kept", "The user wrote of this one", now))
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories = append(b.Stories, store.Story{ID: "kept", Items: []string{"kept"}, Note: "mine"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	said := store.Again{Brief: first, Story: "act"}.ID()
	var asked []string
	same := func(_ context.Context, _ string, pairs []Pair) (map[[2]string]bool, error) {
		out := map[[2]string]bool{}
		for _, p := range pairs {
			if p.Told {
				asked = append(asked, p.A.ID+" "+p.B.ID)
			}
			out[p.Key()] = p.A.ID == said && p.B.ID == "ban"
		}
		return out, nil
	}
	if _, err := (&Editor{Store: st, Embed: near70(), Same: same}).Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	slices.Sort(asked)
	// The ban is asked about once more as what marks its story, which the memory knows
	// the answer to by then.
	want := []string{said + " ban", said + " ban", said + " fund", "act ban", "act fund", "bridge ban", "bridge fund"}
	slices.Sort(want)
	if !slices.Equal(asked, want) {
		t.Errorf("asked of %q, want %q", asked, want)
	}
	got := againIn(t, st, id)
	if got["ban"] != first+" act" || got["fund"] != "" || got["kept"] != "" {
		t.Errorf("the stories tell again %v, want the ban alone", got)
	}
}

// What a brief told of the user's own story, or of a number of a dashboard, is held
// against the next posts though no post of news told it, and what it did not run told
// nobody anything. A post two briefs told is one pair, what was told stands first in it,
// though its post is the later one, and the days between are known of it.
func TestAStoryWithoutAPostWasToldToo(t *testing.T) {
	t.Parallel()
	now := day
	st := openClock(t, &now)
	number := post("number", "Bets on war", day)
	number.Kind = "finding"
	first := tellBefore(t, st, day, map[string]string{"number": store.StateAccept, "passed": store.StateReject}, number, post("passed", "A bridge halts", day.AddDate(0, 0, 4)))
	if err := st.UpdateBrief(first, func(b *store.Brief) error {
		for i := range b.Stories {
			b.Stories[i].Drafts = []store.Draft{{Headline: "Congress bans bets on war"}}
		}
		b.Stories = append(b.Stories, store.Story{ID: "own", State: store.StateAccept, Drafts: []store.Draft{{Headline: "The user's own words"}}})
		b.Order = append(b.Order, "own")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = day.AddDate(0, 0, 2)
	b, err := st.Brief(withItems(t, st, now, post("ban", "Bets on war are now against the law", now)))
	if err != nil {
		t.Fatal(err)
	}
	before, err := earlierNews(st, &b)
	if err != nil {
		t.Fatal(err)
	}
	points := map[string][]float32{"ban": {1, 0}}
	for _, e := range before {
		for _, it := range e.items {
			points[it.ID] = []float32{0.75, 0.66}
		}
	}
	got := map[string]bool{}
	for _, p := range toldPairs(&b, append(before, before...), points, func(string) bool { return true }) {
		if got[p.A.ID] {
			t.Errorf("%s is asked of twice", p.A.ID)
		}
		got[p.A.ID] = true
		if p.B.ID != "ban" {
			t.Errorf("%s stands before what was told", p.B.ID)
		}
		if h := p.Hints; len(h) != len(PairHints) || h[hintTold] != 1 || h[hintTold-1] < 0.3 || h[hintTold-1] > 0.5 {
			t.Errorf("what is known of it and %s is %v", p.A.ID, h)
		}
	}
	want := map[string]bool{first + "/number": true, first + "/own": true, "passed": true}
	if !maps.Equal(got, want) {
		t.Errorf("held against %v, want %v", got, want)
	}
}

// What was settled stands over the closeness of two posts, and past surelySame
// there is nothing to settle.
func TestWhatIsSettledStandsOverCloseness(t *testing.T) {
	t.Parallel()
	before := []earlier{{by: store.Again{Brief: "b", Story: "s"}, items: []store.Item{post("w", "Validators choose a date", day)}}}
	b := &store.Brief{Items: []store.Item{post("n", "The fork gets its hour", day)}}
	for _, c := range []struct {
		name string
		near float32
		said map[[2]string]bool
		want bool
	}{
		{"one event", 0.72, map[[2]string]bool{{"w", "n"}: true}, true},
		{"the later one named first", 0.72, map[[2]string]bool{{"n", "w"}: true}, true},
		{"two events", 0.82, map[[2]string]bool{{"w", "n"}: false}, false},
		{"nobody settles", 0.82, nil, true},
		{"left out of what was settled", 0.82, map[[2]string]bool{}, false},
		{"surely the same", 0.86, map[[2]string]bool{}, true},
	} {
		points := map[string][]float32{"w": {1, 0}, "n": {c.near, 0.6}}
		if got := len(retold(b, before, points, c.said).by["n"]) == 1; got != c.want {
			t.Errorf("%s, told again: %v, want %v", c.name, got, c.want)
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
	by := retold(&b, event, nil, nil)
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
		retold(br, before, points, nil)
	}
}

// Closeness and what the memory settled by its weights only propose a mark. A story is
// marked where the language model says so of the nearest pair, whatever the others
// say, and its no brings the story back. With nobody there to answer, a mark made
// before stays and none is new.
func TestAStoryIsMarkedOnlyOnAWord(t *testing.T) {
	t.Parallel()
	now := day
	st := openClock(t, &now)
	first := tellBefore(t, st, day, map[string]string{"passed": store.StateReject}, post("passed", "Congress bans bets on war", day))
	now = day.AddDate(0, 0, 1)
	id := withItems(t, st, now, post("signed", "The president signs the ban on bets on war", now))
	var word func(p Pair) (one, there bool)
	marks := 0
	same := func(_ context.Context, _ string, pairs []Pair) (map[[2]string]bool, error) {
		out := map[[2]string]bool{}
		for _, p := range pairs {
			if !p.Marks {
				out[p.Key()] = true
				continue
			}
			marks++
			if one, there := word(p); there {
				out[p.Key()] = one
			}
		}
		return out, nil
	}
	for i, step := range []struct {
		what       string
		one, there bool
		want       string
	}{
		{"nobody answers and nothing is marked", false, false, ""},
		{"the model says it was told", true, true, first + " passed"},
		{"nobody answers and it is marked", false, false, first + " passed"},
		{"the model says it is news", false, true, ""},
	} {
		word = func(p Pair) (bool, bool) {
			if !p.Told || p.A.ID != "passed" || p.B.ID != "signed" {
				t.Errorf("%s: asked of %s and %s, told %v", step.what, p.A.ID, p.B.ID, p.Told)
			}
			return step.one, step.there
		}
		if _, err := (&Editor{Store: st, Embed: near70(), Same: same}).Run(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		if got := againIn(t, st, id)["signed"]; got != step.want {
			t.Errorf("%s: the story tells again %q, want %q", step.what, got, step.want)
		}
		if marks != i+1 {
			t.Errorf("%s: asked %d times in all, want once a Collect", step.what, marks)
		}
		// A new item each time, so the next run groups.
		now = now.Add(time.Hour)
		writeItems(t, st, id, store.Item{ID: fmt.Sprint("number", i), Kind: "finding", Title: "A number", At: now})
	}
}

// A post on a matter earlier briefs told in many stories asks one question and not one
// for each: of the nearest story, whose answer says whether it was told. Unanswered, a
// mark on another of them stays.
func TestAStoryIsAskedAboutOnceHoweverOftenItWasTold(t *testing.T) {
	t.Parallel()
	now := day
	st := openClock(t, &now)
	told, states := []store.Item{}, map[string]string{}
	near := map[string]float64{}
	for i := range 20 {
		id := fmt.Sprint("t", i)
		told, states[id] = append(told, post(id, "Matter told as number "+id, day)), store.StateReject
		near[id] = 0.90 + float64(i%13)/1000
	}
	first := tellBefore(t, st, day, states, told...)
	now = day.AddDate(0, 0, 1)
	id := withItems(t, st, now, post("new", "The matter again", now))
	// The new post lies as near to each told one as near says, t12 the nearest.
	embed := func(_ context.Context, texts []string) ([][]float32, error) {
		out := make([][]float32, len(texts))
		for i, text := range texts {
			out[i] = make([]float32, 22)
			out[i][21] = 1
			if strings.Contains(text, "The matter again") {
				out[i][21], out[i][20] = 0, 1
			}
			for j := range 20 {
				if words := strings.Fields(text); slices.Contains(words, fmt.Sprint("t", j)) {
					c := near[fmt.Sprint("t", j)]
					out[i][21], out[i][20], out[i][j] = 0, float32(c), float32(math.Sqrt(1-c*c))
				}
			}
		}
		return out, nil
	}
	var asked []string
	one, there := true, true
	same := func(_ context.Context, _ string, pairs []Pair) (map[[2]string]bool, error) {
		out := map[[2]string]bool{}
		for _, p := range pairs {
			if p.Marks {
				if asked = append(asked, p.A.ID+" "+p.B.ID); !there {
					continue
				}
			}
			out[p.Key()] = one
		}
		return out, nil
	}
	run := func(step, want string) {
		t.Helper()
		asked = nil
		if _, err := (&Editor{Store: st, Embed: embed, Same: same}).Run(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(asked, []string{"t12 new"}) {
			t.Errorf("%s: asked of %q, want the nearest alone", step, asked)
		}
		if got := againIn(t, st, id)["new"]; got != want {
			t.Errorf("%s: the story tells again %q, want %q", step, got, want)
		}
		// A new item each time, so the next run groups.
		now = now.Add(time.Hour)
		writeItems(t, st, id, store.Item{ID: fmt.Sprint("number", now.Unix()), Kind: "finding", Title: "A number", At: now})
	}
	run("told", first+" t12")
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return slices.Contains(s.Items, "new") })
		b.Stories[i].Again = &store.Again{Brief: first, Story: "t3"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	there = false
	run("nobody answers", first+" t3")
	one, there = false, true
	run("news", "")
}
