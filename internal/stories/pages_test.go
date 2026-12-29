package stories

import (
	"cmp"
	"context"
	"errors"
	"fmt"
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
	got, err := Nearest(t.Context(), oneEvent, items, s, pages)
	if err != nil || !slices.Equal(got, []string{"https://second.example"}) {
		t.Errorf("the pages read beside the story's own are %q, %v", got, err)
	}
	for i := range nearPages {
		pages = append(pages, keptPage("https://more.example/"+string(rune('a'+i)), "More on the storage", "It moves."))
	}
	if got, _ := Nearest(t.Context(), oneEvent, items, s, pages); len(got) != nearPages {
		t.Errorf("%d pages are read beside the story's own, want at most %d", len(got), nearPages)
	}
	if got, err := Nearest(t.Context(), nil, items, s, pages); !errors.Is(err, ErrUnmeasured) {
		t.Errorf("with no embedding model it gave %q, %v", got, err)
	}
}

// A page written before the news was tells another event of the same project, or
// a plan, however close its words are: Metis' new token was told as the one it
// minted two weeks before, 28 December 2026. One of the days around it is read,
// and so is one that says no day.
func TestAPageOlderThanTheNewsIsNotPicked(t *testing.T) {
	t.Parallel()
	items, s := swarm()
	items[len(items)-2].At = day
	var pages []store.ResearchPage
	for link, at := range map[string]time.Time{"https://plan.example": day.AddDate(0, 0, -store.ToldDays-1), "https://eve.example": day.AddDate(0, 0, -1), "https://dayless.example": {}} {
		p := keptPage(link, "The storage network", "It moves.")
		p.Day = at
		pages = append(pages, p)
	}
	got, err := Nearest(t.Context(), oneEvent, items, s, pages)
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"https://dayless.example", "https://eve.example"}) {
		t.Errorf("the pages picked are %q, %v, want none of before the news", got, err)
	}
}

// whale is news of one whale, whose research read a page about another and
// wrote a core that has both as one, and of before 28 December 2026 a bridge
// that says so.
func whale() (store.Story, map[string]store.Item, []store.ResearchPage) {
	const far = "https://far.example/other"
	items := map[string]store.Item{
		"old":  {ID: "old", Kind: "post", URL: "https://posts.example/old", Text: "A second post.", At: day},
		"main": {ID: "main", Kind: "article", URL: "https://www.news.example/whale/", Title: "A whale buys", Text: "A whale bought ether.", At: day},
		"new":  {ID: "new", Kind: "post", URL: "https://posts.example/new", Text: "The newest post.", At: day.Add(24 * time.Hour)},
	}
	s := store.Story{ID: "s", Headline: "A whale buys", Items: []string{"main", "old", "new"}, Note: "Who sold to it?", Research: &store.Research{
		Note: "Who sold to it?", Core: "One whale made both trades.", NewsPages: []string{"https://second.example/whale"}, NewsPicked: true,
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
	s, items := whole(was, had, pages, nil)
	draft := DraftAsk(s, "Brief.", "", "", Angles[:4], 40, day, items, nil, "", nil).User
	check := BackedCheck(s, nil, items, nil, "", nil).sources
	for name, text := range map[string]string{"drafting": draft, "fact check": check} {
		for _, want := range []string{"The wallet had sold them on Monday.", "It holds 40 ether.", "The newest post.", "Kestrel sold it the ether."} {
			if !strings.Contains(text, want) {
				t.Errorf("the %s did not read %q", name, want)
			}
		}
		for _, not := range []string{"One whale made both", "also sold bitcoin", "77 bitcoin"} {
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
	if strings.Index(draft, "The newest post.") > strings.Index(draft, "A second post.") || !strings.Contains(draft, "a post of 11 December 2026: The newest post.") || !strings.Contains(draft, "news.example, the page of item 1: ") {
		t.Errorf("nothing says which item is the newest and which the page is of:\n%s", draft)
	}
	if had["main"].Kind != "article" || len(was.Items) != 3 || was.Beside != nil {
		t.Error("reading the pages changed the story or its items")
	}
}

// The posts of one day are read in the order they were written, those of a newer
// day before them, since what a post calls "these" is in the one before it. A
// page says its day where it has one.
func TestAThreadIsReadFromItsStartAndAPageSaysItsDay(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{}
	var ids []string
	for i, text := range []string{"1/ A thief boasted.", "2/ He stole 16 million.", "3/ He moved these funds.", "4/ His group took 100 million."} {
		id := text[:1]
		items[id] = store.Item{ID: id, Kind: "post", URL: "https://posts.example/" + id, Text: text, At: day.Add(time.Duration(i) * time.Second)}
		ids = append(ids, id)
	}
	items["next"] = store.Item{ID: "next", Kind: "post", URL: "https://posts.example/next", Text: "He was caught.", At: day.Add(24 * time.Hour)}
	old := keptPage("https://old.example/thief", "A thief of last year", "He stole then too.")
	old.Day = time.Date(2025, 3, 31, 0, 0, 0, 0, time.UTC)
	s := store.Story{ID: "s", Items: append(ids, "next"), Research: &store.Research{NewsPages: []string{old.Link}, NewsPicked: true}}
	s, items = whole(s, items, []store.ResearchPage{old}, nil)
	text, _ := sourcesText(s, items, nil, false)
	at := -1
	for _, want := range []string{"1/ A thief", "He was caught.", "2/ He stole", "3/ He moved these", "4/ His group", "old.example, published 31 March 2025: A thief of last year"} {
		next := strings.Index(text, want)
		if next <= at {
			t.Fatalf("%q is not read where it belongs:\n%s", want, text)
		}
		at = next
	}
}

// Of a story with more posts than a model reads the newest are read, and only
// then those of one day in the order they were written.
func TestTheNewestPostsOfALongDayAreRead(t *testing.T) {
	t.Parallel()
	page := keptPage("https://news.example/hack", "A bridge is robbed", "It lost 40 million.")
	items := map[string]store.Item{}
	s := store.Story{ID: "s", Research: &store.Research{NewsPages: []string{page.Link}, NewsPicked: true}}
	for i := range 12 {
		id := fmt.Sprintf("post%02d", i)
		items[id] = store.Item{ID: id, Kind: "post", URL: "https://posts.example/" + id, Text: "This is " + id + ".", At: day.Add(time.Duration(i) * time.Minute)}
		s.Items = append(s.Items, id)
	}
	s, items = whole(s, items, []store.ResearchPage{page}, nil)
	text, _ := sourcesText(s, items, nil, false)
	if newest, older := strings.Index(text, "This is post11."), strings.Index(text, "This is post05."); older < 0 || newest < older || strings.Contains(text, "This is post04.") {
		t.Errorf("of twelve posts of a day the newest are not read, in their order:\n%s", text)
	}
}

// A note that asks why is answered by the page's own sentence, and not by the
// bridge the model made of it.
func TestAReasonIsToldInThePagesWords(t *testing.T) {
	t.Parallel()
	s, items, pages := whale()
	s.Note, s.Research.Note = "Why?", "Why?"
	s.Research.Facts[1].Unnamed = []string{}
	s.Research.Bridges = []store.Bridge{{Reason: true, Fact: 2, Words: "The whale fled a hack.", Page: "https://far.example/other"}}
	s.Research.Questions = []store.Question{{ID: 1, Text: "Why?", Note: true, Reason: true, State: store.QuestionAnswered}}
	s, items = whole(s, items, pages, nil)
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
	s, items = whole(s, items, pages, nil)
	if want := []string{"page:https://news.example/whale", "page:https://far.example/other", "page:https://second.example/whale"}; !slices.Equal(s.Beside, want) {
		t.Errorf("the pages beside the story's own are %q, want %q", s.Beside, want)
	}
	if text, _ := sourcesText(s, items, nil, false); !strings.Contains(text, "77 bitcoin") {
		t.Error("the page of the note is not read")
	}
}

// A story is where the news starts, a post, a dashboard's number or the user's
// own note, and nothing more: each is drafted and checked from that and from
// the pages that tell of it, by the same rules, never from what research wrote
// of them.
func TestEveryStoryIsDraftedFromItsStartAndItsPages(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(s *store.Story, items map[string]store.Item)
		start  string
		pages  []string
	}{
		"news": {func(*store.Story, map[string]store.Item) {}, "The newest post.", []string{"The wallet had sold them on Monday.", "It holds 40 ether."}},
		"a dashboard's number": {func(s *store.Story, items map[string]store.Item) {
			items["n"] = store.Item{ID: "n", Kind: "finding", URL: "https://defillama.com/dex", Text: "Fees rose 40 %."}
			s.Items = []string{"n"}
		}, "Fees rose 40 %.", []string{"It holds 40 ether."}},
		"the user's own": {func(s *store.Story, _ map[string]store.Item) {
			s.ID, s.Items, s.Note = store.OwnPrefix+"1", nil, "The whale is a fund. https://news.example/whale"
			s.Research.Note = s.Note
		}, "The whale is a fund.", []string{"The wallet had sold them on Monday.", "It holds 40 ether."}},
	} {
		for _, read := range []bool{true, false} {
			s, items, pages := whale()
			c.change(&s, items)
			if !read {
				pages = nil
			}
			s, items = whole(s, items, pages, nil)
			for reader, text := range map[string]string{
				"drafting": DraftAsk(s, "Brief.", "", "", Angles[:4], 40, day, items, nil, s.Note, nil).User,
				"check":    BackedCheck(s, nil, items, nil, s.Note, nil).sources,
			} {
				if !strings.Contains(text, c.start) || strings.Contains(text, "77 bitcoin") || strings.Contains(text, "One whale made both") {
					t.Errorf("%s, with pages %v: the %s reads\n%s", name, read, reader, text)
				}
				for _, says := range c.pages {
					if strings.Contains(text, says) != read {
						t.Errorf("%s, with pages %v: the %s reads %q %v", name, read, reader, says, !read)
					}
				}
			}
		}
	}
}

// The pages about a number are found by what the number says, and those about a
// story of the user's own by their words: neither has an item to measure by.
func TestThePagesOfANumberAndOfTheUsersOwnStoryArePicked(t *testing.T) {
	t.Parallel()
	items, _ := swarm()
	items = append(items, store.Item{ID: "f", Kind: "finding", Title: "Fees of the storage network up 40 %", Text: "The storage network took $4 million."})
	pages := []store.ResearchPage{
		keptPage("https://agents.example", "A framework of agents", "How agents work."),
		keptPage("https://second.example", "Who pays for the storage", "The storage is paid for in summer."),
	}
	for name, s := range map[string]store.Story{
		"a number":       {ID: "d", Items: []string{"f"}},
		"the user's own": {ID: store.OwnPrefix + "1", Headline: "The storage network", Note: "Who pays for the storage?"},
	} {
		if got, err := Nearest(t.Context(), oneEvent, items, s, pages); err != nil || !slices.Equal(got, []string{"https://second.example"}) {
			t.Errorf("%s: the pages picked are %q, %v", name, got, err)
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
		if picksNews(a) {
			return `{"news":1}`, nil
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

// DefiLlama's page of a hack is the dashboard of the protocol and tells nothing
// of the hack. What its list says was stolen, and on which chains, stays.
func TestAHackKeepsWhatItsListSays(t *testing.T) {
	t.Parallel()
	s, items, pages := whale()
	items["main"] = store.Item{ID: "main", Kind: "event", URL: "https://defillama.com/protocol/vault", Title: "Vault hacked: $1,200,000 lost on Base and Arbitrum", Text: "The technique was a flash loan. It happened on Base, Arbitrum.", At: day}
	pages = append(pages, keptPage("https://defillama.com/protocol/vault", "Vault TVL and fees", "Its fees are $30."))
	before := hackText(s, items)
	s, items = whole(s, items, pages, nil)
	draft := DraftAsk(s, "Brief.", "", "", Angles[:4], 40, day, items, nil, "", nil).User
	if !onPages(s, items) || !Hack(s, items) || before == "" || hackText(s, items) != before {
		t.Errorf("read from its pages the hack says %q, before %q", hackText(s, items), before)
	}
	if !strings.Contains(draft, "$1,200,000 lost on Base and Arbitrum") || !strings.Contains(draft, "Every draft says on which chain it happened") || strings.Contains(draft, "Its fees are $30.") {
		t.Errorf("the hack is drafted from:\n%s", draft)
	}
}

// What a page about another tells does not become the story's own by being
// close to it, see LentOf.
func TestAPageOnAnotherIsNoPageOfTheStory(t *testing.T) {
	t.Parallel()
	const other, taken = "https://news.example/other", "Facehawk used malicious coding assignments."
	s, items := theft()
	s.Research.NewsPicked, s.Research.NewsPages = true, []string{other, "https://news.example/second"}
	for i := range s.Research.Facts {
		if len(s.Research.Facts[i].Unnamed) > 0 {
			s.Research.Facts[i].Page = other
		}
	}
	s, items = whole(s, items, []store.ResearchPage{
		keptPage(other, "A theft", "It used malicious coding assignments."),
		keptPage("https://news.example/second", "Facehawk", "Facehawk robbed 1,400 people."),
	}, nil)
	check := BackedCheck(s, nil, items, nil, "", nil)
	if !onPages(s, items) || strings.Contains(check.sources, "malicious coding") || !check.lent.In(taken) {
		t.Errorf("a sentence of a page on another passes, read from %q", check.sources)
	}
}

// The article a post links to is the story's own however far it lies, as it is
// for MarkApart, so it is read first and takes no place of the closest ones. Its
// summary on the post goes, since the page says it.
func TestTheArticleAPostLinksToIsItsOwn(t *testing.T) {
	t.Parallel()
	s, items, pages := whale()
	const article, bench = "https://article.example/agents", "https://bench.example"
	post := items["new"]
	post.Linked = []store.Linked{{URL: article + "/", Title: "What the whale said", Text: "Agents did it.", Followed: true}}
	items["new"] = post
	old := items["old"]
	old.Links = []string{bench}
	items["old"] = old
	pages = append(pages, keptPage(article, "What the whale said", "Agents did it."), keptPage(store.PageLink(bench), "Ethbench", "Agents are measured."))
	read, held := whole(s, items, pages, nil)
	if want := []string{"page:https://news.example/whale", "page:" + store.PageLink(bench), "page:" + article, "page:https://second.example/whale"}; !slices.Equal(read.Beside, want) {
		t.Errorf("the pages read are %q, want %q", read.Beside, want)
	}
	if text, _ := sourcesText(read, held, nil, false); strings.Count(text, "Agents did it.") != 1 || !strings.Contains(text, "The page it links to: What the whale said") {
		t.Errorf("the page and its summary are both read:\n%s", text)
	}
	// Words the page kept does not say, like one that shows a wall now, stay.
	wall := slices.Clone(pages)
	wall[len(wall)-2] = keptPage(article, "What the whale said", "Accept our cookies.")
	walled, behind := whole(s, items, wall, nil)
	if text, _ := sourcesText(walled, behind, nil, false); !strings.Contains(text, "Agents did it.") {
		t.Errorf("the page kept says nothing of what the post says of it, and that is gone:\n%s", text)
	}
	if items["new"].Linked[0].Text == "" {
		t.Error("reading the pages emptied the item's link")
	}
	// Nearest measures none of them.
	all, story := swarm()
	got, err := Nearest(t.Context(), oneEvent, all, story, []store.ResearchPage{keptPage(store.PageLink("https://linked.example/"), "Storage", "The storage.")})
	if err != nil || len(got) != 0 {
		t.Errorf("a page of the story's own takes a place of the closest: %q, %v", got, err)
	}
}

// A page Write read for the note is in its ask already.
func TestAPageOfTheNoteIsReadOnce(t *testing.T) {
	t.Parallel()
	s, items, pages := whale()
	s.Note = "See https://www.far.example/other/"
	s, items = whole(s, items, pages, []store.Linked{{URL: "https://www.far.example/other/"}})
	if slices.Contains(s.Beside, "page:https://far.example/other") {
		t.Error("the page of the note is read again")
	}
}

// The reason research found is told in its page's own words, where the page is
// known to name whom the story is of and tells of nothing else. That holds where
// the note asks why too, and the list of what research did then says not found.
func TestTheReasonIsOfferedAsItsPageSaysIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		apart   bool
		unnamed []string
		want    bool
	}{
		"its page names the whale": {false, []string{}, true},
		"not known whom it names":  {false, nil, false},
		"its page leaves it out":   {false, []string{"Whale"}, false},
		"a page on something else": {true, []string{}, false},
	} {
		s, items, pages := whale()
		s.Research.Questions = nil
		s.Research.Facts[1].Apart, s.Research.Facts[1].Unnamed = c.apart, c.unnamed
		s.Research.Bridges = []store.Bridge{{Reason: true, Fact: 2, Words: "The whale fled a hack.", Page: "https://far.example/other"}}
		s, items = whole(s, items, pages, nil)
		text, _ := sourcesText(s, items, nil, false)
		if !onPages(s, items) || strings.Contains(text, "Kestrel sold it the ether.") != c.want || strings.Contains(text, whyHead) != c.want || strings.Contains(text, "fled a hack") {
			t.Errorf("%s: it is drafted from:\n%s", name, text)
		}
		s.Note, s.Research.Note = "Why?", "Why?"
		s.Research.Questions = []store.Question{{ID: 1, Text: "Why?", Note: true, Reason: true, State: store.QuestionUnfound}}
		if ask := DraftAsk(s, "Brief.", "", "", Angles[:4], 40, day, items, nil, s.Note, nil).User; strings.Contains(ask, "Kestrel sold it the ether.") != c.want || strings.Contains(ask, "Its answer:") != c.want {
			t.Errorf("%s: asked why, it is drafted from:\n%s", name, ask)
		}
		if got := NoteSteps(s.Research, day, func(string) int { return 1 }, false); len(got) != 1 || got[0].Found != c.want {
			t.Errorf("%s: asked why, research says %+v", name, got)
		}
	}
}

// News with a dashboard's number among its items keeps what the app worked out
// of that number, which no page says.
func TestNewsWithANumberKeepsWhoMovedIt(t *testing.T) {
	t.Parallel()
	s, items, pages := whale()
	items["n"] = store.Item{ID: "n", Kind: "finding", URL: "https://defillama.com/dex", Text: "The volume rose 40 %.", At: day}
	s.Items = append(s.Items, "n")
	s.Research.Course, s.Research.Who = "It was one day.", "0x12ab…34cd traded $4 million, half of the change."
	s, items = whole(s, items, pages, nil)
	check := BackedCheck(s, nil, items, nil, "", nil).sources
	draft, _ := sourcesText(s, items, nil, false)
	for _, want := range []string{"The volume rose 40 %.", "It was one day.", "0x12ab…34cd traded $4 million"} {
		if !onPages(s, items) || !strings.Contains(draft, want) || !strings.Contains(check, want) {
			t.Errorf("%q is not in what the drafts or the check read:\n%s", want, draft)
		}
	}
}
