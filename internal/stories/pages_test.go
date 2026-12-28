package stories

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// keptPage is a page research kept, long enough to tell the news.
func keptPage(link, title, text string) store.ResearchPage {
	return store.ResearchPage{Link: link, Title: title, Text: text + strings.Repeat(" and so on", pageWords)}
}

// A page that tells the news is read whole beside the story's own, one about
// something else is not, however much research took from it, and neither is one
// that says next to nothing, one of the story's own or our own earlier brief.
func TestThePagesThatTellTheNewsArePicked(t *testing.T) {
	t.Parallel()
	items, s := swarm()
	pages := []store.ResearchPage{
		keptPage("https://agents.example", "A framework of agents", "How agents work."),
		keptPage("https://second.example", "Who pays for the storage", "The storage is paid for in summer."),
		keptPage("https://post.example", "The storage network comes home", "It comes home."),
		keptPage("brief:2026-12-20/x", "The storage network", "Told on Sunday."),
		{Link: "https://stub.example", Title: "The storage network", Text: "Sign in."},
	}
	got, err := Nearest(t.Context(), swarmed, items, s, pages)
	if err != nil || !slices.Equal(got, []string{"https://second.example"}) {
		t.Errorf("the pages read beside the story's own are %q, %v", got, err)
	}
	for i := range nearPages {
		pages = append(pages, keptPage("https://more.example/"+string(rune('a'+i)), "More on the storage", "It moves."))
	}
	if got, _ := Nearest(t.Context(), swarmed, items, s, pages); len(got) != nearPages {
		t.Errorf("%d pages are read beside the story's own, want at most %d", len(got), nearPages)
	}
	for name, c := range map[string]struct {
		embed Embed
		items []store.Item
	}{"no embedding model": {nil, items}, "a brief of too few items": {swarmed, items[len(items)-2:]}} {
		if got, err := Nearest(t.Context(), c.embed, c.items, s, pages); !errors.Is(err, ErrUnmeasured) {
			t.Errorf("with %s it gave %q, %v", name, got, err)
		}
	}
}

// whale is news of one whale, whose research read a page about another and
// wrote of both as one, and wrote a core and a bridge that say so.
func whale() (store.Story, map[string]store.Item, []store.ResearchPage) {
	const far = "https://far.example/other"
	items := map[string]store.Item{
		"old":  {ID: "old", Kind: "post", URL: "https://posts.example/old", Text: "A second post.", At: day},
		"main": {ID: "main", Kind: "article", URL: "https://www.news.example/whale/", Title: "A whale buys", Text: "A whale bought ether.", At: day},
		"new":  {ID: "new", Kind: "post", URL: "https://posts.example/new", Text: "The newest post.", At: day.Add(time.Hour)},
	}
	s := store.Story{ID: "s", Headline: "A whale buys", Items: []string{"main", "old", "new"}, Note: "Who sold to it?", Research: &store.Research{
		Note: "Who sold to it?", Core: "One whale made both trades.", Background: "Whales trade together.", Near: []string{"https://second.example/whale"},
		Sides:   []store.Side{{Who: "Traders", Says: "It is one investor."}},
		Bridges: []store.Bridge{{Words: "The whale also sold bitcoin.", Page: far}},
		Facts: []store.Fact{
			{ID: 1, Quote: "A whale swapped 77 bitcoin.", Page: far},
			{ID: 2, Before: "The desk is in Zug.", Quote: "Kestrel sold it the ether.", Page: far},
		},
		Questions: []store.Question{{ID: 1, Text: "Who sold the ether to the whale?", Note: true, State: store.QuestionAnswered, Answer: []int{2}}},
	}}
	return s, items, []store.ResearchPage{
		keptPage("https://news.example/whale", "A whale buys 11 ether", "The wallet had sold them on Monday."),
		keptPage("https://second.example/whale", "What the whale holds", "It holds 40 ether."),
		keptPage(far, "Another whale sells", "A whale swapped 77 bitcoin."),
	}
}

// News is drafted from the pages that tell it, whole: its own article and the
// page closest to it. Nothing the model wrote of them reaches a draft, no
// sentence of a page about something else does but the one that answers the
// user's note, and the fact check reads the same.
func TestNewsIsDraftedFromItsPages(t *testing.T) {
	t.Parallel()
	was, had, pages := whale()
	s, items := whole(was, had, pages)
	draft := DraftAsk(s, "Brief.", "", "", Angles[:4], 40, day, items, nil, "", nil).User
	check := BackedCheck(s, nil, items, nil, "", nil).sources
	for name, text := range map[string]string{"drafting": draft, "fact check": check} {
		for _, want := range []string{"The wallet had sold them on Monday.", "It holds 40 ether.", "The newest post.", "Kestrel sold it the ether."} {
			if !strings.Contains(text, want) {
				t.Errorf("the %s did not read %q", name, want)
			}
		}
		for _, not := range []string{"One whale made both", "Whales trade together", "one investor", "also sold bitcoin", "77 bitcoin"} {
			if strings.Contains(text, not) {
				t.Errorf("the %s read %q", name, not)
			}
		}
	}
	if q := was.Research.Questions[0].Text; !strings.Contains(draft, q) || strings.Contains(check, q) {
		t.Error("the question of the note, which the model wrote, is for the drafting and never for the check")
	}
	if !strings.Contains(draft, "Its answer: The desk is in Zug. Kestrel sold it the ether.") {
		t.Errorf("no draft is given the answer to the note:\n%s", draft)
	}
	if strings.Index(draft, "The newest post.") > strings.Index(draft, "A second post.") {
		t.Error("an older post stands before the newest")
	}
	if had["main"].Kind != "article" || len(was.Items) != 3 || was.Beside != nil {
		t.Error("reading the pages changed the story or its items")
	}
}

// A note that asks why is answered by the page's own sentence, and not by the
// bridge the model made of it.
func TestAReasonIsToldInThePagesWords(t *testing.T) {
	t.Parallel()
	s, items, pages := whale()
	s.Note, s.Research.Note = "Why?", "Why?"
	s.Research.Bridges = []store.Bridge{{Reason: true, Fact: 2, Words: "The whale fled a hack.", Page: "https://far.example/other"}}
	s.Research.Questions = []store.Question{{ID: 1, Text: "Why?", Note: true, Reason: true, State: store.QuestionAnswered}}
	s, items = whole(s, items, pages)
	if got := DraftAsk(s, "Brief.", "", "", Angles[:4], 40, day, items, nil, "", nil).User; strings.Contains(got, "fled a hack") || !strings.Contains(got, "Its answer: The desk is in Zug. Kestrel sold it the ether.") {
		t.Errorf("the reason is told from:\n%s", got)
	}
}

// A page the user's note links to is read however far from the news it lies,
// since Write reads no link of a note again that research read.
func TestAPageTheNoteLinksToIsRead(t *testing.T) {
	t.Parallel()
	s, items, pages := whale()
	s.Note = "See https://www.far.example/other/"
	s, items = whole(s, items, pages)
	if want := []string{"page:https://far.example/other", "page:https://second.example/whale"}; !slices.Equal(s.Beside, want) {
		t.Errorf("the pages beside the story's own are %q, want %q", s.Beside, want)
	}
	if text, _ := sourcesText(s, items, nil); !strings.Contains(text, "77 bitcoin") {
		t.Error("the page of the note is not read")
	}
}

// Where there is no page to read, for a story told from a dashboard's numbers
// and for one of the user's own, a story is drafted from its research as before.
func TestAStoryWithNoPageIsDraftedFromItsResearch(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(s *store.Story, items map[string]store.Item, pages *[]store.ResearchPage){
		"no page kept": func(_ *store.Story, _ map[string]store.Item, pages *[]store.ResearchPage) { *pages = nil },
		"a page that says nothing": func(_ *store.Story, _ map[string]store.Item, pages *[]store.ResearchPage) {
			*pages = []store.ResearchPage{{Link: "https://news.example/whale", Text: "Sign in to read on."}}
		},
		"numbers": func(s *store.Story, items map[string]store.Item, _ *[]store.ResearchPage) {
			items["n"] = store.Item{ID: "n", Kind: "finding", URL: "https://news.example/whale", Text: "Fees rose."}
			s.Items = []string{"n"}
		},
		"the user's own": func(s *store.Story, _ map[string]store.Item, _ *[]store.ResearchPage) {
			s.ID, s.Items = store.OwnPrefix+"1", nil
		},
	} {
		s, items, pages := whale()
		change(&s, items, &pages)
		s, items = whole(s, items, pages)
		if text, _ := sourcesText(s, items, nil); onPages(s, items) || !strings.Contains(text, "A whale swapped 77 bitcoin.") {
			t.Errorf("%s: it is drafted from %q", name, text)
		}
	}
}

// Write reads the pages from the app's folder, also those a story's research
// read on an earlier day, and says that it did.
func TestWriteReadsThePagesKept(t *testing.T) {
	t.Parallel()
	st := openStore(t, day)
	s, items, pages := whale()
	if err := st.AddPages(withItems(t, st, day.AddDate(0, 0, -1)), s.ID, pages[:1]); err != nil {
		t.Fatal(err)
	}
	id := withItems(t, st, day, items["main"], items["old"], items["new"])
	if err := st.UpdateBrief(id, func(b *store.Brief) error { b.Stories = []store.Story{s}; return nil }); err != nil {
		t.Fatal(err)
	}
	var asked string
	e := &Editor{Store: st, Model: func(_ context.Context, a Ask) (string, error) {
		if looks(a) {
			return ruled(a, nil), nil
		}
		asked = cmp.Or(asked, a.User)
		return draftsOf(4, "A whale buys", aBlurb), nil
	}}
	_, _, r, err := e.Redraft(t.Context(), id, s.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "The wallet had sold them on Monday.") || r.Paged != 1 {
		t.Errorf("%d stories were read from pages, the drafting read:\n%s", r.Paged, asked)
	}
}
