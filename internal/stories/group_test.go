package stories

import (
	"context"
	"errors"
	"testing"
	"time"

	"ethertimes/internal/store"
)

var day = time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)

func item(id, url, title, text string, links ...string) store.Item {
	return store.Item{ID: id, URL: url, Title: title, Text: text, Links: links, At: day, Kind: "post"}
}

// grouped puts a and b into a brief and says whether they became one
// story, with same answering the model's question.
func grouped(t *testing.T, a, b store.Item, same func(ctx context.Context, a, b string) (bool, error)) bool {
	t.Helper()
	b.At = a.At.Add(time.Minute)
	br := &store.Brief{Items: []store.Item{a, b}}
	plan, err := Plan(context.Background(), br, same)
	if err != nil {
		t.Fatal(err)
	}
	Apply(br, plan)
	return len(br.Stories) == 1
}

// Item pairs group as expected, see the spec's Build batches.
func TestItemPairsGroupAsExpected(t *testing.T) {
	t.Parallel()
	release := "https://github.com/ethereum/go-ethereum/releases/tag/v1.17.0"
	cases := []struct {
		name string
		a, b store.Item
		one  bool
	}{
		{"the same page", item("a", "https://blog.ethereum.org/2026/12/10/fusaka", "Fusaka", ""),
			item("b", "https://blog.ethereum.org/2026/12/10/fusaka/", "", "Read this"), true},
		{"a post that links the page", item("a", release, "Geth v1.17.0", ""),
			item("b", "https://x.com/alice/status/1", "", "Geth shipped", release), true},
		{"a quote of a post", item("a", "https://x.com/alice/status/77", "", "The devnet is live"),
			item("b", "https://x.com/bob/status/78", "", "Big", "https://x.com/i/status/77"), true},
		{"two posts of one forum thread", item("a", "https://ethresear.ch/t/shorter-slots/23001", "Shorter slots", ""),
			item("b", "https://ethresear.ch/t/shorter-slots/23001/4", "", "A reply"), true},
		{"an EIP's title and its page", item("a", "https://x.com/alice/status/1", "", "EIP-7702 moves to final"),
			item("b", "https://github.com/ethereum/EIPs/pull/9", "Move EIP-7702 to Final", "", "https://eips.ethereum.org/EIPS/eip-7702"), true},
		{"nearly the same words", item("a", "https://a.example/1", "", "Lending market pauses after an oracle misprices collateral on mainnet today"),
			item("b", "https://b.example/2", "", "Lending market pauses after the oracle misprices collateral on mainnet"), true},
		{"two pages of one site's front page", item("a", "https://a.example/one", "", "One", "https://ethereum.org/"),
			item("b", "https://b.example/two", "", "Two", "https://ethereum.org"), false},
		{"two posts of one account", item("a", "https://x.com/alice/status/1", "", "One", "https://x.com/alice"),
			item("b", "https://x.com/alice/status/2", "", "Two", "https://x.com/alice"), false},
		{"a text that names several EIPs", item("a", "https://a.example/1", "", "EIP-1 and EIP-2 compared"),
			item("b", "https://b.example/2", "", "EIP-1 again"), false},
		{"unrelated", item("a", "https://a.example/1", "", "Rollup turns on fault proofs on its testnet for everyone this week"),
			item("b", "https://b.example/2", "", "DAO votes to hold part of its treasury in stablecoins from next month"), false},
	}
	for _, c := range cases {
		if got := grouped(t, c.a, c.b, nil); got != c.one {
			t.Errorf("%s: one story %v, want %v", c.name, got, c.one)
		}
	}
}

// A pair in between asks the model, and its answer decides.
func TestAPairInBetweenAsksTheModel(t *testing.T) {
	t.Parallel()
	a := item("a", "https://a.example/1", "", "Client teams propose an earlier date for the next fork devnet launch")
	b := item("b", "https://b.example/2", "", "Teams want the fork devnet earlier than planned, says a client lead")
	if s := similarity(wordsOf(textOf(a)), wordsOf(textOf(b))); s < askedWords || s >= sameWords {
		t.Fatalf("the pair shares %.2f of its words, want it in between", s)
	}
	asked := 0
	yes := func(context.Context, string, string) (bool, error) { asked++; return true, nil }
	no := func(context.Context, string, string) (bool, error) { asked++; return false, nil }
	if !grouped(t, a, b, yes) {
		t.Error("the model said same news, and the pair is two stories")
	}
	if grouped(t, a, b, no) {
		t.Error("the model said not the same news, and the pair is one story")
	}
	if asked != 2 {
		t.Errorf("asked %d times, want once each", asked)
	}
	failed := errors.New("no model")
	br := &store.Brief{Items: []store.Item{a, b}}
	if _, err := Plan(context.Background(), br, func(context.Context, string, string) (bool, error) { return false, failed }); !errors.Is(err, failed) {
		t.Errorf("err %v, want the model's", err)
	}
}

// A story keeps its ID and items: grouping again only adds, and an item
// of a later collection joins the story it belongs to.
func TestGroupingOnlyAdds(t *testing.T) {
	t.Parallel()
	br := &store.Brief{Items: []store.Item{item("a", "https://a.example/1", "One", "")}}
	plan, _ := Plan(context.Background(), br, nil)
	Apply(br, plan)
	first := br.Stories[0]
	if first.ID != StoryID(br.Items[0]) || first.Headline != "One" {
		t.Fatalf("story %+v", first)
	}
	br.Stories[0].State = store.StateAccept
	br.Items = append(br.Items, item("b", "https://x.com/c/status/9", "", "Look", "https://a.example/1"),
		item("c", "https://c.example/3", "Three", ""))
	plan, _ = Plan(context.Background(), br, nil)
	changed := Apply(br, plan)
	if len(br.Stories) != 2 || br.Stories[0].ID != first.ID || br.Stories[0].State != store.StateAccept ||
		len(br.Stories[0].Items) != 2 || len(changed) != 2 {
		t.Errorf("stories %+v, changed %v", br.Stories, changed)
	}
	plan, _ = Plan(context.Background(), br, nil)
	if len(plan) != 0 {
		t.Errorf("grouping again gave %v, want nothing", plan)
	}
}

// sentBrief is a brief that went out with the story of it.
func sentBrief(id string, it store.Item) store.Brief {
	b := store.Brief{ID: id, Items: []store.Item{it}, Link: "https://paragraph.com/p/1"}
	b.Stories = []store.Story{{ID: StoryID(it), Items: []string{it.ID}}}
	b.Order = []string{b.Stories[0].ID}
	return b
}

// covered marks what recent covers of br.
func covered(t *testing.T, br *store.Brief, recent []store.Brief, same func(ctx context.Context, a, b string) (bool, error)) {
	t.Helper()
	covers, err := Covers(context.Background(), br, recent, same)
	if err != nil {
		t.Fatal(err)
	}
	MarkCovered(br, covers)
}

// The same news told in other words, with no link in common, is covered
// too: by its words when they are nearly the same, and by the model's
// answer for a pair in between.
func TestTheSameNewsInOtherWordsIsCovered(t *testing.T) {
	t.Parallel()
	told := item("y", "https://blog.example/devnet", "Devnet launches", "The new devnet for the coming fork launched today with all client teams running nodes")
	yesterday := sentBrief("2026-12-09", told)
	for _, c := range []struct {
		name, text string
		same       bool
		want       bool
		by         string
	}{
		{"nearly the same words", "The new devnet for the coming fork launched today with all client teams running nodes again", false, true, store.CoveredWords},
		{"in between, the model says same", "Developers say client teams run nodes on the devnet launched for the fork", true, true, store.CoveredModel},
		{"in between, the model says other", "Developers say client teams run nodes on the devnet launched for the fork", false, false, ""},
		{"other news", "A lending protocol lost funds to an exploit in its price oracle this morning, auditors say", true, false, ""},
	} {
		br := &store.Brief{Items: []store.Item{item("a", "https://x.com/z/status/9", "", c.text)}}
		plan, _ := Plan(context.Background(), br, nil)
		Apply(br, plan)
		covered(t, br, []store.Brief{yesterday}, func(context.Context, string, string) (bool, error) { return c.same, nil })
		if br.Stories[0].Covered != c.want {
			t.Errorf("%s: covered %v, want %v", c.name, br.Stories[0].Covered, c.want)
		}
		// How it was found is kept, so a repeat can be understood later.
		if br.Stories[0].CoveredBy != c.by {
			t.Errorf("%s: found by %q, want %q", c.name, br.Stories[0].CoveredBy, c.by)
		}
	}
}

// A story of a brief that went out is covered, with the story it covers
// named, and a story only left out of one is not.
func TestAStoryOfARecentBriefIsCovered(t *testing.T) {
	t.Parallel()
	page := "https://blog.ethereum.org/2026/12/09/devnet"
	yesterday := sentBrief("2026-12-09", item("y", page, "Devnet", ""))
	br := &store.Brief{Items: []store.Item{item("a", "https://x.com/z/status/5", "", "Still talking about it", page),
		item("b", "https://other.example/news", "Other", "")}}
	plan, _ := Plan(context.Background(), br, nil)
	Apply(br, plan)
	covered(t, br, []store.Brief{yesterday}, nil)
	if !br.Stories[0].Covered || br.Stories[0].Covers != "2026-12-09/"+yesterday.Order[0] || br.Stories[0].CoveredBy != store.CoveredLink {
		t.Errorf("story %+v, want it covered by yesterday's, found by the link both share", br.Stories[0])
	}
	if br.Stories[1].Covered {
		t.Errorf("story %+v is covered, and no brief had it", br.Stories[1])
	}
	leftOut := yesterday
	leftOut.Order = nil
	br.Stories[0].Covered, br.Stories[0].Covers = false, ""
	covered(t, br, []store.Brief{leftOut}, nil)
	if br.Stories[0].Covered {
		t.Error("a story left out of yesterday's brief counts as covered")
	}
}

func TestHeadline(t *testing.T) {
	t.Parallel()
	if h := Headline(item("a", "u", "  A title ", "text")); h != "A title" {
		t.Errorf("headline %q", h)
	}
	if h := Headline(item("a", "u", "", "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen")); h != "one two three four five six seven eight nine ten eleven twelve thirteen fourteen …" {
		t.Errorf("headline %q", h)
	}
}

func FuzzKeys(f *testing.F) {
	f.Add("https://x.com/a/status/1", "EIP-1 title", "text EIP-2")
	f.Add("https://ethresear.ch/t/x/1/2", "", "")
	f.Add("::", "", "")
	f.Fuzz(func(t *testing.T, url, title, text string) {
		for _, k := range keys(store.Item{URL: url, Title: title, Text: text, Links: []string{url}}) {
			if k == "" {
				t.Error("an empty key")
			}
		}
	})
}

// Findings join only the findings of their own place: two chains of one
// chart, a list and its chart, read the same words with other numbers and
// link one page, and are each a story of their own. Two findings of one
// place are one story.
func TestFindingsJoinOnlyByTheirPlace(t *testing.T) {
	t.Parallel()
	finding := func(id, place, title string) store.Item {
		return store.Item{ID: id, Source: 7, Kind: "finding", Place: place, At: day,
			URL: "https://www.growthepie.com/fundamentals/transaction-count", Title: title,
			Text: title + ". A week before it was lower, the highest in a year, the series below the items says how it went over the year."}
	}
	base := finding("a", "txcount/base", "Weekly transactions on Base at a record 12 million")
	arb := finding("b", "txcount/arbitrum", "Weekly transactions on Arbitrum One at a record 13 million")
	if grouped(t, base, arb, func(context.Context, string, string) (bool, error) { return true, nil }) {
		t.Error("findings of two chains became one story")
	}
	again := finding("c", "txcount/base", "Weekly transactions on Base passes 10 million")
	if !grouped(t, base, again, nil) {
		t.Error("two findings of one place are two stories")
	}
}
