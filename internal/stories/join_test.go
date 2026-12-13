package stories

import (
	"context"
	"fmt"
	"reflect"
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
	if len(r.Joins) != 1 || r.Joins[0].Into != fluid.ID || r.Judged != 4 || m.asked["join"] != 1 || m.asked["same"] != 1 {
		t.Errorf("joins %v, judged %d, asked %v, want 1 joined, 3 judged and then 1 again, one question each", r.Joins, r.Judged, m.asked)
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
		if len(b.Stories) != 2 || len(r.Joins) != 0 {
			t.Errorf("%s: %d stories, joins %v, want two apart", name, len(b.Stories), r.Joins)
		}
		if name == "no fit" && (r.Unfit != 1 || m.asked["join"] != 2) {
			t.Errorf("%s: unfit %d, asked %v, want it asked twice and counted once", name, r.Unfit, m.asked)
		}
		if name == "the pair says no" && (r.Paired != 1 || r.Apart != 1 || r.Held != 0) {
			t.Errorf("%s: paired %d, apart %d, held %d, want the pair counted as kept apart", name, r.Paired, r.Apart, r.Held)
		}
	}
}

// Two stories Tim acted on both stay apart without the second question,
// and the run counts the pair as held, so a report says why the two
// still stand, as Tim asked of two stories on proof speed on 13
// December 2026.
func TestTwoStoriesTimActedOnAreHeldApart(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now,
		item("a", "https://a.example/1", "Hoodi checks proof speed", ""),
		item("b", "https://b.example/2", "Ethereum checks proof delivery speed", ""))
	m := &model{judge: func(string) string { return judgement("protocol", 4, false) },
		same:  func(string) bool { return true },
		picks: func(_ string, stories []string) []string { return stories }}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	// Tim writes a note on each, and the list is asked again, reading
	// the stories by their own headlines.
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		for i := range b.Stories {
			b.Stories[i].Note, b.Stories[i].Drafts = "mine", nil
		}
		b.Joined = ""
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.joins, m.asked = joinsBy([]string{"Hoodi", "Ethereum checks"}), nil
	m.mu.Unlock()
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	if len(b.Stories) != 2 || len(r.Joins) != 0 || r.Paired != 1 || r.Held != 1 || r.Apart != 0 || m.asked["same"] != 0 {
		t.Errorf("%d stories, joins %v, paired %d, held %d, apart %d, asked %v, want both kept and the pair held", len(b.Stories), r.Joins, r.Paired, r.Held, r.Apart, m.asked)
	}
}

// The second question reads each story as Tim reads it on Today: the
// headline of its draft once there is one, and the start of each of its
// first items with the page it links to, one a line, so two sources
// that tell one change in their own words can be seen to be one. The
// list reads the drafted headline too.
func TestTheSecondQuestionReadsBothStoriesWhole(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{
		"a": item("a", "https://a.example/1", "", "We measured how fast proofs reach the network on Hoodi."),
		"b": item("b", "https://b.example/2", "", "Thread on proof delivery"),
		"c": {ID: "c", URL: "https://c.example/3", Text: "Numbers are in", Linked: []store.Linked{{URL: "https://d.example", Title: "Proof delivery times on a test network", Followed: true}}},
		"d": item("d", "https://e.example/4", "", strings.Repeat("long words ", 200)),
	}
	drafted := store.Story{ID: "x", Headline: "We measured how fast", Items: []string{"a", "b"}, Drafts: []store.Draft{{Headline: "Test network checks proof speed"}}}
	other := store.Story{ID: "y", Headline: "Numbers are in", Items: []string{"c", "d"}}
	ask := AlikeAsk(drafted, other, items)
	for _, want := range []string{
		"First story:\nTest network checks proof speed\n- We measured how fast proofs reach the network on Hoodi.\n- Thread on proof delivery",
		"Second story:\nNumbers are in\n- Numbers are in (links to: Proof delivery times on a test network)\n- long words",
	} {
		if !strings.Contains(ask.User, want) {
			t.Errorf("the second question reads\n%s\nwant in it\n%s", ask.User, want)
		}
	}
	if n := len([]rune(ask.User)); n > 2*alikeMost+40 {
		t.Errorf("the second question is %d letters long", n)
	}
	if !strings.Contains(ask.Schema, `"first"`) || strings.Index(ask.Schema, `"same"`) < strings.Index(ask.Schema, `"second"`) {
		t.Errorf("the answer says whether it is the same before what each story tells: %s", ask.Schema)
	}
	if list := JoinAsk([]store.Story{drafted, other}, items); !strings.Contains(list.User, "1. Test network checks proof speed") {
		t.Errorf("the list reads\n%s", list.User)
	}
}

// A story Tim touched keeps its ID, its items and what Tim did, so Undo
// always finds it: one nobody touched joins it, two Tim touched stay
// apart, and a story only the log names, its act written a moment
// after the brief, counts as touched too. Every act on Today leaves its
// mark, the review found on 13 December 2026: a pick, a redraft and a
// place in a list ordered by hand among them.
func TestAStoryTimTouchedTakesOthersIn(t *testing.T) {
	t.Parallel()
	edit := 0
	for _, c := range []struct {
		name    string
		touched store.Story
		hand    bool
	}{
		{name: "noted", touched: store.Story{Note: "keep this"}},
		{name: "accepted", touched: store.Story{State: store.StateAccept}},
		{name: "rejected", touched: store.Story{State: store.StateReject}},
		{name: "a draft picked", touched: store.Story{Picked: 2}},
		{name: "a round picked", touched: store.Story{Round: 1}},
		{name: "worded by hand", touched: store.Story{Mine: true, HandEdit: &store.Draft{Headline: "Mine"}, EditOf: &edit}},
		{name: "a main item chosen", touched: store.Story{Main: "c"}},
		{name: "placed by hand", hand: true},
		{name: "named in the log"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			touched := c.touched
			touched.ID, touched.Items = "touched", []string{"c"}
			b := store.Brief{
				Stories: []store.Story{
					{ID: "fresh", Items: []string{"a", "b"}, Default: store.DefaultPicked, Drafts: []store.Draft{{Headline: "Half the news"}}},
					touched,
					{ID: "other", Items: []string{"d"}, State: store.StateAccept},
				},
				Order: []string{"other", "fresh"},
			}
			named := map[string]bool{"other": true}
			if c.hand {
				b.Hand = map[string][]string{"undecided": {"touched"}}
			}
			if c.name == "named in the log" {
				named["touched"] = true
			}
			if k := keeper(&b, []string{"fresh", "touched"}, named); b.Stories[k].ID != "touched" {
				t.Errorf("keeper %q, want the story Tim touched", b.Stories[k].ID)
			}
			if Join(&b, "fresh", "touched", named) || Join(&b, "other", "touched", named) || Join(&b, "touched", "other", named) {
				t.Fatalf("a story Tim touched was joined away: %v", headlinesByID(b))
			}
			if !Join(&b, "touched", "fresh", named) {
				t.Fatal("the story nobody touched did not join the one Tim touched")
			}
			got := headlinesByID(b)
			if len(got) != 2 || !slices.Equal(got["touched"], []string{"c", "a", "b"}) {
				t.Errorf("stories %v, want the fresh story's items in Tim's", got)
			}
			if !slices.Equal(b.Order, []string{"other"}) {
				t.Errorf("order %v, want the fresh story gone from it", b.Order)
			}
			if !reflect.DeepEqual(b.Stories[slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == "touched" })].Drafts, touched.Drafts) {
				t.Error("the drafts of a story Tim touched changed")
			}
		})
	}
}

// A story nobody touched that takes another in is drafted afresh from
// all its items, and a join of a story with itself, or into none, is
// none.
func TestAStoryNobodyTouchedIsDraftedAfreshOnceJoined(t *testing.T) {
	t.Parallel()
	b := store.Brief{Stories: []store.Story{
		{ID: "keep", Items: []string{"a"}, Default: store.DefaultPicked, Drafts: []store.Draft{{Headline: "Half the news"}}},
		{ID: "gone", Items: []string{"b"}},
	}}
	if Join(&b, "keep", "keep", nil) || Join(&b, "none", "gone", nil) {
		t.Error("a join of a story with itself, or into none, was made")
	}
	if !Join(&b, "keep", "gone", nil) {
		t.Fatal("not joined")
	}
	if s := b.Stories[0]; len(b.Stories) != 1 || !slices.Equal(s.Items, []string{"a", "b"}) || !ToDraft(s) {
		t.Errorf("stories %+v, want one with both items, to be drafted again", b.Stories)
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
