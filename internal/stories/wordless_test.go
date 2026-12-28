package stories

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A story is wordless when nothing its items say, nor what their links
// lead to, is a word: a link alone, an emoji alone. Uniswap's post of 24
// December 2026 was one.
func TestAStoryIsWordlessWhenItsItemsHoldNoWord(t *testing.T) {
	t.Parallel()
	post := func(title, text string) store.Item { return item("a", "https://x.example/1", title, text) }
	linked := post("", "https://t.co/x")
	linked.Linked = []store.Linked{{URL: "https://uni.example/v5", Title: "Uniswap v5 is live", Followed: true}}
	untitled := post("", "https://t.co/x")
	untitled.Linked = []store.Linked{{URL: "https://uni.example/v5"}}
	other := item("b", "https://x.example/2", "The fork has a date", "")
	cases := []struct {
		name  string
		story store.Story
		items []store.Item
		want  bool
	}{
		{"a link alone", store.Story{Items: []string{"a"}}, []store.Item{post("", "https://t.co/x")}, true},
		{"an emoji and a link", store.Story{Items: []string{"a"}}, []store.Item{post("", "🦄 https://t.co/x")}, true},
		{"nothing at all", store.Story{Items: []string{"a"}}, []store.Item{post("", "")}, true},
		{"a link that led to a page with no title", store.Story{Items: []string{"a"}}, []store.Item{untitled}, true},
		{"a title", store.Story{Items: []string{"a"}}, []store.Item{post("Uniswap v5 is live", "")}, false},
		{"a word beside the link", store.Story{Items: []string{"a"}}, []store.Item{post("", "Live https://t.co/x")}, false},
		{"a link that led to a page", store.Story{Items: []string{"a"}}, []store.Item{linked}, false},
		{"another item with words", store.Story{Items: []string{"a", "b"}}, []store.Item{post("", "https://t.co/x"), other}, false},
		{"another item that tells other news", store.Story{Items: []string{"a", "b"}, Main: "a", Beside: []string{"b"}}, []store.Item{post("", "https://t.co/x"), other}, true},
		{"items nobody knows", store.Story{Items: []string{"gone"}}, nil, false},
		{"a story of the user's own", store.Story{ID: store.OwnPrefix + "1", Items: []string{"a"}}, []store.Item{post("", "https://t.co/x")}, false},
	}
	for _, c := range cases {
		if got := Wordless(c.story, Items(&store.Brief{Items: c.items})); got != c.want {
			t.Errorf("%s: wordless %t, want %t", c.name, got, c.want)
		}
	}
}

// The app takes no wordless story into the brief by itself, however high
// the judge scored it: it scored Uniswap's bare link 4.
func TestTheAppTakesInNoWordlessStory(t *testing.T) {
	t.Parallel()
	news := func(id string) store.Story {
		return store.Story{ID: id, Headline: id, Score: 5, Judged: "j", Items: []string{"n-" + id}}
	}
	b := newsBrief(news("bare"), news("fork"))
	b.Items[slices.IndexFunc(b.Items, func(it store.Item) bool { return it.ID == "n-bare" })].Title = ""
	if in, queue := ToTakeIn(b, nil, nil, 5); !slices.Equal(in, []string{"fork"}) || len(queue) != 0 {
		t.Errorf("took in %q and queued %q, want the fork alone", in, queue)
	}
}

// A wordless story is drafted only from a page research read or a note. With neither, the model made up four drafts, and nothing marked
// one, since the fact check had no source to hold them to.
func TestNoDraftsAreWrittenFromNothing(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	bare := store.Story{ID: "a", Items: []string{"a"}, State: store.StateBrief, Judged: "j", Share: &store.Share{}}
	cases := []struct {
		name  string
		story func(s store.Story) store.Story
		asked string
		want  error
	}{
		{"nothing", func(s store.Story) store.Story { return s }, "", ErrNothingSaid},
		{"research that found nothing", func(s store.Story) store.Story { s.Research = &store.Research{Runs: 1}; return s }, "", ErrNothingSaid},
		{"a page research read", func(s store.Story) store.Story {
			s.Research = &store.Research{Runs: 1, NewsPicked: true, NewsPages: []string{"https://uni.example"}}
			return s
		}, "", nil},
		{"a page that is of nothing here", func(s store.Story) store.Story {
			s.Research = &store.Research{Runs: 1, NewsPicked: true, Facts: []store.Fact{{ID: 1, Quote: "Uniswap v5 is live on mainnet.", Page: "https://uni.example"}}}
			return s
		}, "", ErrNothingSaid},
		{"a note", func(s store.Story) store.Story { s.Note = "Uniswap v5 is live"; return s }, "", nil},
		{"what Write was asked", func(s store.Story) store.Story { return s }, "Uniswap v5 is live", nil},
	}
	for _, c := range cases {
		st := openStore(t, now)
		id := withItems(t, st, now, item("a", "https://x.example/1", "", "https://t.co/x"))
		if err := st.UpdateBrief(id, func(b *store.Brief) error {
			b.Stories = []store.Story{c.story(bare)}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := st.AddPages(id, "a", []store.ResearchPage{keptPage("https://uni.example", "Uniswap v5", "Uniswap v5 is live on mainnet.")}); err != nil {
			t.Fatal(err)
		}
		m := &model{}
		e := &Editor{Store: st, Model: m.ask}
		_, _, _, err := e.Redraft(context.Background(), id, "a", c.asked)
		if !errors.Is(err, c.want) || (m.asked["draft"] == 0) != (c.want != nil) {
			t.Errorf("%s: %v after %d asks for drafts, want %v", c.name, err, m.asked["draft"], c.want)
		}
	}
}

// The drafting after a collection passes over a wordless story in the
// brief, and one of a number research found nobody behind, and counts each
// for the log.
func TestADraftingPassesOverAWordlessStory(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://x.example/1", "", "https://t.co/x"), item("b", "https://b.example/1", "The fork has a date", ""), item("c", "https://c.example/1", "Fees up 40 % in a week", ""))
	var drafted []string
	m := &model{
		judge: func(string) string { return judgement("protocol", 4) },
		drafts: func(a Ask) string {
			drafted = append(drafted, a.User)
			return draftsOf(4, "The fork has a date", aBlurb)
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	// Both are taken into the brief by hand, as the user may.
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		for i := range b.Stories {
			b.Stories[i].State = store.StateBrief
			// Research found nobody who moved the number of the third.
			if b.Stories[i].Headline == "Fees up 40 % in a week" {
				b.Stories[i].Research = &store.Research{Runs: 1, Nobody: "Many small ones did."}
				k := slices.IndexFunc(b.Items, func(it store.Item) bool { return it.ID == b.Stories[i].Items[0] })
				b.Items[k].Kind = "finding"
			}
		}
		Order(b)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r, err := e.Run(context.Background(), nil)
	if err != nil || r.Wordless != 1 || r.NoStory != 1 || r.Drafted != 1 || len(drafted) == 0 || !strings.Contains(drafted[0], "The fork has a date") {
		t.Errorf("%d wordless, %d with no story and %d drafted, %v, want one of each", r.Wordless, r.NoStory, r.Drafted, err)
	}
}
