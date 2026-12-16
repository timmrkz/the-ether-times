package research

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// briefs is an archive's briefs, newest first, each with its items.
func briefs(items ...[]store.Item) []store.Brief {
	var out []store.Brief
	for _, its := range items {
		out = append(out, store.Brief{Items: its})
	}
	return out
}

func links(ps []Page) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Link)
	}
	return out
}

// The page whose words the question uses most comes first, a page that
// says them once and in passing after it, and a page that shares no
// word with the question never comes at all.
func TestTheArchiveFindsThePagesInTheQuestionsWords(t *testing.T) {
	t.Parallel()
	a := ArchiveFrom(slices.Values(briefs([]store.Item{
		{URL: "https://nodes.example/quicknode", Title: "Quicknode takes over managed nodes",
			Text: "Quicknode said customers of the managed node service can move their Ethereum nodes to Quicknode."},
		{URL: "https://fees.example/blobs", Title: "Blob fees fall", Text: "Blob fees fell to a year low on Ethereum."},
		{URL: "https://news.example/google", Title: "Google ends a service",
			Text: "Google Cloud ends its blockchain node engine, a managed node service, next year."},
	})))
	if a.Len() != 3 {
		t.Fatalf("%d pages, want 3", a.Len())
	}
	got := links(a.Search("Which managed node providers gain customers? Quicknode", 5, nil))
	want := []string{"https://nodes.example/quicknode", "https://news.example/google"}
	if !slices.Equal(got, want) {
		t.Errorf("found %v, want %v: the page with the question's words first, none that shares no word", got, want)
	}
	if got := a.Search("staking withdrawals", 5, nil); len(got) != 0 {
		t.Errorf("found %v for words no item has, want nothing", links(got))
	}
}

// A link is in the archive once, as the newest brief kept it, and an
// item whose words Forget took out, or that has no words at all, is not
// in it.
func TestTheArchiveHoldsEachLinkOnceAsTheNewestBriefKeptIt(t *testing.T) {
	t.Parallel()
	a := ArchiveFrom(slices.Values(briefs(
		[]store.Item{{URL: "https://nodes.example/quicknode", Title: "Quicknode adds Google customers", Text: "new words"}},
		[]store.Item{
			{URL: "https://nodes.example/quicknode/", Title: "Quicknode old title", Text: "old words"},
			{ID: "forgotten"},
			{URL: "https://empty.example/a", Title: "a"},
		},
	)))
	if a.Len() != 1 {
		t.Fatalf("%d pages, want the one link once", a.Len())
	}
	got := a.Search("Quicknode", 5, nil)
	if len(got) != 1 || got[0].Title != "Quicknode adds Google customers" {
		t.Errorf("found %+v, want the newest brief's copy", got)
	}
}

// What skip says is left out, and the next best page takes its place,
// up to n.
func TestTheArchiveLeavesOutWhatSkipSays(t *testing.T) {
	t.Parallel()
	a := ArchiveFrom(slices.Values(briefs([]store.Item{
		{URL: "https://a.example/1", Title: "Quicknode nodes nodes"},
		{URL: "https://a.example/2", Title: "Quicknode nodes"},
		{URL: "https://a.example/3", Title: "Quicknode"},
	})))
	got := links(a.Search("Quicknode nodes", 2, func(link string) bool { return link == "https://a.example/1" }))
	if want := []string{"https://a.example/2", "https://a.example/3"}; !slices.Equal(got, want) {
		t.Errorf("found %v, want %v", got, want)
	}
	if got := (*Archive)(nil).Search("Quicknode", 2, nil); got != nil {
		t.Errorf("no archive found %v", links(got))
	}
}

// Research asks the archive for each open question and reads what it
// finds like an item: a page no link of the story leads to gives the
// answer. The story's own items are never what the archive gives, and a
// question is searched once a run.
func TestResearchFindsAnAnswerInTheArchive(t *testing.T) {
	t.Parallel()
	s, items := story()
	archive := ArchiveFrom(slices.Values(briefs(
		items,
		[]store.Item{{URL: "https://nodes.example/quicknode", Title: "Quicknode runs Ethereum nodes",
			Text: "Quicknode, Alchemy and Infura run Ethereum nodes for teams that do not run their own."}},
	)))
	var read []string
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		page := strings.SplitN(strings.SplitN(user, "Page: ", 2)[1], "\n", 2)[0]
		read = append(read, page)
		if page == "https://nodes.example/quicknode" {
			return `{"facts":[{"says":"Quicknode, Alchemy and Infura run nodes for others","quote":"Quicknode, Alchemy and Infura run Ethereum nodes","answers":[1]}],"links":[],"note":"a provider's page"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	var turns []Turn
	run := Run{Model: m.ask, Read: pages{}.read, Archive: archive, Now: func() time.Time { return day },
		Questions: []string{"Which providers run Ethereum nodes for others?"}, Told: func(t Turn) { turns = append(turns, t) }}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Facts) != 1 || res.Facts[0].Page != "https://nodes.example/quicknode" {
		t.Fatalf("facts %+v, want the one the archive's page states", res.Facts)
	}
	if n := countOf(read, "https://news.example/devnet"); n != 1 {
		t.Errorf("the story's own item was read %d times, want once, as an item and not from the archive", n)
	}
	if len(turns) == 0 || turns[0].Archive != 1 {
		t.Fatalf("turns %+v, want the first to say the archive gave one lead", turns)
	}
	for _, tn := range turns[1:] {
		if tn.Archive != 0 {
			t.Errorf("turn %d asked the archive again: %+v", tn.Turn, tn)
		}
	}
}

func countOf(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

// sixtyDays is the archive at its largest: 60 days of about 250 items,
// each a title and 600 characters of text, in 60 briefs.
func sixtyDays() []store.Brief {
	words := strings.Fields("client devnet fork blob fee staking validator rollup bridge exploit audit node provider stablecoin treasury vote proposal upgrade testnet mainnet withdrawal restaking oracle lending market liquidity governance grant release patch")
	var out []store.Brief
	for d := range 60 {
		var items []store.Item
		for i := range 250 {
			var text []string
			for k := range 90 {
				text = append(text, words[(d*7+i*13+k*k)%len(words)])
			}
			items = append(items, store.Item{URL: fmt.Sprintf("https://site%d.example/%d/%d", i%40, d, i),
				Title: fmt.Sprintf("%s %s team %d", words[i%len(words)], words[d%len(words)], i), Text: strings.Join(text, " ")})
		}
		out = append(out, store.Brief{Items: items})
	}
	return out
}

// Building the archive of 15,000 items, once a research run.
func BenchmarkArchiveFrom(b *testing.B) {
	all := sixtyDays()
	for b.Loop() {
		ArchiveFrom(slices.Values(all))
	}
}

// One question searched in it, as each open question is once a run.
func BenchmarkArchiveSearch(b *testing.B) {
	a := ArchiveFrom(slices.Values(sixtyDays()))
	for b.Loop() {
		a.Search("Which node providers gain from the upgrade?\nQuicknode and Alchemy\nGoogle ends its managed node service", 2, nil)
	}
}
