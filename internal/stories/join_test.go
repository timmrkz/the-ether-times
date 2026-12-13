package stories

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// joinsBy answers the question which stories tell the same news with
// the stories whose headlines start with each of prefixes, one group a
// list, by the numbers the question gave them.
func joinsBy(prefixes ...[]string) func(user string) string {
	line := regexp.MustCompile(`(?m)^(\d+)\. (.*)$`)
	return func(user string) string {
		var groups []string
		for _, ps := range prefixes {
			var nums []string
			for _, m := range line.FindAllStringSubmatch(user, -1) {
				for _, p := range ps {
					if strings.HasPrefix(m[2], p) {
						nums = append(nums, m[1])
					}
				}
			}
			groups = append(groups, "["+strings.Join(nums, ",")+"]")
		}
		return `{"groups": [` + strings.Join(groups, ",") + `]}`
	}
}

// headlines are the headlines of b's stories and how many items each
// holds.
func headlines(b store.Brief) map[string]int {
	out := map[string]int{}
	for _, s := range b.Stories {
		out[s.Headline] = len(s.Items)
	}
	return out
}

// Two sources telling one piece of news in their own words, with no
// link and few words in common, are one story once the model says so
// of the list and again of the pair, as Tim asked on 13 December 2026
// when one piece of news ran twice in a brief. The story judged again
// with both items is the one the editors read, once. A second run asks
// nothing.
func TestTheSameNewsInOtherWordsBecomesOneStory(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	launch := item("a", "https://x.com/fluid/status/1", "", "Fluid DEX v2 is live on Arbitrum: smart collateral and smart debt, 40M in liquidity on day one")
	retold := item("b", "https://news.example/fluid-arbitrum", "Instadapp brings its new exchange to Arbitrum", "")
	retold.At = day.Add(time.Hour)
	id := withItems(t, st, now, launch, retold, item("c", "https://c.example/3", "Clients ship the fork", ""))
	if s := similarity(itemWords(launch), itemWords(retold)); s >= askedWords {
		t.Fatalf("the pair shares %.2f of its words, which grouping asks about already", s)
	}
	var read [][]string
	m := &model{
		judge: func(string) string { return judgement("defi", 4, false) },
		joins: joinsBy([]string{"Fluid", "Instadapp"}),
		same: func(user string) bool {
			return strings.Contains(user, "Fluid DEX") && strings.Contains(user, "Instadapp")
		},
		picks: func(_ string, stories []string) []string {
			read = append(read, stories)
			return stories
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	if got := headlines(b); len(got) != 2 || got["Clients ship the fork"] != 1 {
		t.Fatalf("stories %v, want the news of Fluid in one story and the fork", got)
	}
	fluid := b.Stories[slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.Headline != "Clients ship the fork" })]
	if !slices.Equal(fluid.Items, []string{"a", "b"}) {
		t.Errorf("the story of Fluid holds %v, want both items, the first first", fluid.Items)
	}
	if fluid.Judged != Judged(fluid, store.DefaultEditorialBrief, "") {
		t.Error("the story that took the other in was not judged again with both items")
	}
	if r.Joined != 1 || r.Judged != 4 || m.asked["join"] != 1 || m.asked["same"] != 1 {
		t.Errorf("joined %d, judged %d, asked %v, want 1 joined, 3 judged and then 1 again, one question each", r.Joined, r.Judged, m.asked)
	}
	if len(read) == 0 {
		t.Fatal("no editor read the stories")
	}
	for _, stories := range read {
		if len(stories) != 2 {
			t.Errorf("an editor read %v, want the two stories", stories)
		}
	}
	if len(b.Order) != 2 || !slices.Contains(b.Order, fluid.ID) {
		t.Errorf("the brief runs %v", b.Order)
	}
	before := fmt.Sprint(m.asked)
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if after := fmt.Sprint(m.asked); after != before {
		t.Errorf("a run with nothing new asked %s, was %s", after, before)
	}
}

// A pair the model names in the list but not when it reads both stays
// two stories, and so does every story of an answer that does not fit.
func TestStoriesStayApartUnlessTheModelSaysSoTwice(t *testing.T) {
	t.Parallel()
	for name, joins := range map[string]func(string) string{
		"the pair says no": joinsBy([]string{"Fluid", "Instadapp"}),
		"no fit":           func(string) string { return `{"groups": [[1, 9]]}` },
	} {
		now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
		st := openStore(t, now)
		id := withItems(t, st, now,
			item("a", "https://a.example/1", "Fluid opens on Arbitrum", ""),
			item("b", "https://b.example/2", "Instadapp raises a round", ""))
		m := &model{judge: func(string) string { return judgement("defi", 4, false) }, joins: joins,
			picks: func(_ string, stories []string) []string { return stories }}
		r, err := (&Editor{Store: st, Model: m.ask}).Run(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := st.Brief(id)
		if len(b.Stories) != 2 || r.Joined != 0 {
			t.Errorf("%s: %d stories, %d joined, want two apart", name, len(b.Stories), r.Joined)
		}
		if name == "no fit" && (r.Unfit != 1 || m.asked["join"] != 2) {
			t.Errorf("%s: unfit %d, asked %v, want it asked twice and counted once", name, r.Unfit, m.asked)
		}
	}
}

// A story Tim touched keeps its ID, its items and what Tim did: one
// nobody touched joins it, and two Tim touched stay apart, whichever the
// list names first.
func TestAStoryTimTouchedTakesOthersIn(t *testing.T) {
	t.Parallel()
	b := store.Brief{
		Stories: []store.Story{
			{ID: "fresh", Items: []string{"a", "b"}},
			{ID: "noted", Items: []string{"c"}, Note: "keep this"},
			{ID: "accepted", Items: []string{"d"}, State: store.StateAccept},
			{ID: "rejected", Items: []string{"e"}, State: store.StateReject},
		},
		Order: []string{"accepted", "fresh"},
		Hand:  map[string][]string{"undecided": {"fresh", "noted"}},
	}
	if k := keeper(&b, []string{"fresh", "noted"}); b.Stories[k].ID != "noted" {
		t.Errorf("keeper %q, want the story with Tim's note", b.Stories[k].ID)
	}
	if !Join(&b, "noted", "fresh") {
		t.Fatal("the fresh story did not join the noted one")
	}
	if got := headlinesByID(b); !slices.Equal(got["noted"], []string{"c", "a", "b"}) || len(got) != 3 {
		t.Errorf("stories %v", got)
	}
	if !slices.Equal(b.Order, []string{"accepted"}) || !slices.Equal(b.Hand["undecided"], []string{"noted"}) {
		t.Errorf("order %v, hand %v, want the story gone from both", b.Order, b.Hand)
	}
	if Join(&b, "accepted", "rejected") || Join(&b, "rejected", "noted") || len(b.Stories) != 3 {
		t.Errorf("two stories Tim touched were joined: %v", headlinesByID(b))
	}
	if Join(&b, "noted", "noted") || Join(&b, "gone", "accepted") {
		t.Error("a join of a story with itself, or into none, was made")
	}
}

func headlinesByID(b store.Brief) map[string][]string {
	out := map[string][]string{}
	for _, s := range b.Stories {
		out[s.ID] = s.Items
	}
	return out
}

func TestParseJoins(t *testing.T) {
	t.Parallel()
	pool := []store.Story{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	got, err := ParseJoins(`{"groups":[[3,1]]}`, pool)
	if err != nil || len(got) != 1 || !slices.Equal(got[0], []string{"c", "a"}) {
		t.Errorf("groups %v, err %v", got, err)
	}
	if got, err := ParseJoins(`{"groups":[]}`, pool); err != nil || len(got) != 0 {
		t.Errorf("no groups: %v, err %v", got, err)
	}
	for _, bad := range []string{`{}`, `{"groups":[[1]]}`, `{"groups":[[1,4]]}`, `{"groups":[[1,2],[2,3]]}`, `{"groups":[[0,1]]}`, `{"groups":[[1,2]]} more`} {
		if _, err := ParseJoins(bad, pool); err == nil {
			t.Errorf("%s fit", bad)
		}
	}
}

func FuzzParseJoins(f *testing.F) {
	f.Add(`{"groups":[[1,2]]}`)
	f.Add(`{"groups":[[2,2]]}`)
	f.Add(`{"groups":[[1,2,3,1]]}`)
	pool := []store.Story{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	f.Fuzz(func(t *testing.T, s string) {
		groups, err := ParseJoins(s, pool)
		if err != nil {
			return
		}
		seen := map[string]bool{}
		for _, g := range groups {
			if len(g) < 2 {
				t.Errorf("a group of %d", len(g))
			}
			for _, id := range g {
				if (id != "a" && id != "b" && id != "c") || seen[id] {
					t.Errorf("groups %v", groups)
				}
				seen[id] = true
			}
		}
	})
}
