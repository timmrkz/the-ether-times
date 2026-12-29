package stories

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/engine"
	"ethertimes/internal/store"
)

// leadOf is the judge's answer for a story of many items: the lead by
// the numbers of its items, headed by title, then the events beside it.
func leadOf(title int, items []int, score int, others ...Event) string {
	raw := []map[string]any{}
	for _, o := range others {
		raw = append(raw, map[string]any{"headline": "Another event", "items": o.Items, "score": o.Score})
	}
	b, _ := json.Marshal(map[string]any{
		"lead":   map[string]any{"headline": "The event", "items": items, "title": title},
		"others": raw, "chain": "", "section": "protocol", "score": score, "event": true, "reach": 5,
	})
	return string(b)
}

// mixed is a day of post-quantum news that a chain of links ties into one story,
// each item to the one before:
// Circle's deadline first, and the developers' cut last, the one of the
// day, as on 18 December 2026.
func mixed() []store.Item {
	its := []store.Item{
		item("circle", "https://a.example/1", "Circle sets March 2027 deadline to harden USDC keys", "Circle published its schedule."),
		item("reply", "https://a.example/2", "", "Good to see an issuer move first on this.", "https://a.example/1"),
		item("rating", "https://a.example/3", "S&P rates Ethereum lowest risk of all networks", "The agency looked at twelve categories.", "https://a.example/2"),
		item("call", "https://a.example/4", "", "Notes from the call are up.", "https://a.example/3"),
		item("cut", "https://a.example/5", "Developers cut Hegota to put quantum safety first", "Nine proposals were taken out.", "https://a.example/4"),
	}
	for i := range its {
		its[i].At = day.Add(time.Duration(i) * time.Minute)
	}
	return its
}

func storyBy(t *testing.T, b store.Brief, item string) store.Story {
	t.Helper()
	for _, s := range b.Stories {
		if slices.Contains(s.Items, item) {
			return s
		}
	}
	t.Fatalf("no story holds %s", item)
	return store.Story{}
}

// A story that mixes several events tells the biggest: it is headed by
// that event's own item, scored by it, and drafted and checked from its
// items alone, however late they came. The judge reads every item for
// it, the last too, which it never saw when it read the first eight.
func TestAMixedStoryTellsItsBiggestEvent(t *testing.T) {
	t.Parallel()
	st := openStore(t, day)
	id := withItems(t, st, day, mixed()...)
	var asked []string
	m := &model{judge: func(user string) string {
		asked = append(asked, user)
		return leadOf(5, []int{4, 5}, 5, Event{Items: []int{1, 2}, Score: 3})
	}}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || !strings.Contains(asked[0], "5. a.example, a post: Developers cut Hegota") {
		t.Fatalf("asked %d times, want once, with the last item in it:\n%s", len(asked), strings.Join(asked, "\n---\n"))
	}
	if r.Led != 1 || r.Mixed != 1 || r.Judged != 1 || len(r.Parted) != 0 {
		t.Errorf("result %+v, want one story led, mixed and judged, and none parted", r)
	}
	b, _ := st.Brief(id)
	if len(b.Stories) != 1 {
		t.Fatalf("%d stories, want the one", len(b.Stories))
	}
	s := b.Stories[0]
	if want := "Developers cut Hegota to put quantum safety first"; s.Headline != want || s.Score != 5 || s.Reach != 5 || s.NoEvent {
		t.Errorf("headline %q, score %d, reach %d, want %q, 5 and 5", s.Headline, s.Score, s.Reach, want)
	}
	if want := []string{"call", "cut"}; !slices.Equal(s.Told(), want) || len(s.Items) != 5 {
		t.Errorf("told from %v of %d items, want %v of all 5", s.Told(), len(s.Items), want)
	}
	items := Items(&b)
	draft := DraftAsk(s, "", "", "", Angles[:1], 60, day, items, nil, "", nil).User
	for _, text := range []string{draft, BackedCheck(s, []store.Draft{{Headline: "h", Blurb: "b"}}, items, nil, "", nil).lookAsk().User} {
		if !strings.Contains(text, "Nine proposals were taken out.") || strings.Contains(text, "Circle") || strings.Contains(text, "S&P") {
			t.Errorf("the lead's items alone were to be read:\n%s", text)
		}
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 {
		t.Errorf("a run with nothing new asked %d more times", len(asked)-1)
	}
}

// A further event that is one of the day's stories gets a story of its
// own, which the judge reads like any other. An item that ties to both
// joins one and never puts them together again.
func TestAFurtherBigEventGetsAStoryOfItsOwn(t *testing.T) {
	t.Parallel()
	st := openStore(t, day)
	id := withItems(t, st, day, mixed()...)
	m := &model{judge: func(user string) string {
		if !strings.Contains(user, leadAsk) {
			return judgement("governance", 4)
		}
		if strings.Contains(user, "Quantum plans, compared") {
			return leadOf(4, []int{4}, 5)
		}
		return leadOf(5, []int{5}, 5, Event{Items: []int{3}, Score: 4}, Event{Items: []int{1, 2}, Score: 3})
	}}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	cut, rating := storyBy(t, b, "cut"), storyBy(t, b, "rating")
	if len(b.Stories) != 2 || cut.ID == rating.ID || len(r.Parted) != 1 || r.Parted[0] != (Joined{Story: rating.ID, Into: cut.ID}) {
		t.Fatalf("%d stories, parted %+v, want S&P's rating in a story of its own", len(b.Stories), r.Parted)
	}
	if rating.Headline != "S&P rates Ethereum lowest risk of all networks" || rating.Score != 4 || rating.Section != "governance" {
		t.Errorf("the rating reads %q, scored %d in %q, want it judged by itself", rating.Headline, rating.Score, rating.Section)
	}
	if b.Touched(cut.ID) || b.Touched(rating.ID) {
		t.Error("a story the app parted counts as touched by Tim, so the app would never take it in")
	}
	next := item("both", "https://a.example/6", "Quantum plans, compared", "", "https://a.example/5", "https://a.example/3")
	next.At = day.Add(time.Hour)
	if err := st.UpdateBrief(id, func(b *store.Brief) error { b.Items = append(b.Items, next); return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if b, _ = st.Brief(id); len(b.Stories) != 2 || storyBy(t, b, "cut").ID == storyBy(t, b, "rating").ID {
		t.Errorf("%d stories after an item that ties to both, want the same two", len(b.Stories))
	}
}

// An event another story tells already gets no second story: that would
// be the duplicate Tim does not want.
func TestAnEventToldElsewhereGetsNoSecondStory(t *testing.T) {
	t.Parallel()
	again := "S&P rates Ethereum lowest risk of all networks after looking at twelve categories"
	b := store.Brief{Items: append(mixed(), item("own", "https://b.example/1", again, "")), Stories: []store.Story{
		{ID: "mix", Items: []string{"circle", "reply", "rating", "call", "cut"}, Beside: []string{"circle", "reply", "rating", "call"}},
		{ID: "other", Items: []string{"own"}},
	}}
	st := openStore(t, day)
	id := withItems(t, st, day, b.Items...)
	e := &Editor{Store: st}
	rated := Lead{Others: []Event{{Items: []int{2}, Score: 4}, {Items: []int{0}, Score: 3}}}
	further := func() [][]string {
		t.Helper()
		if err := st.UpdateBrief(id, func(kept *store.Brief) error { kept.Stories = b.Stories; return nil }); err != nil {
			t.Fatal(err)
		}
		got, err := e.further(id, b.Stories[0], rated, b.Stories[0].Items, nil)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := further(); len(got) != 0 {
		t.Errorf("%v would get a story beside the one that tells it", got)
	}
	// The same event with no other story of it does get one, and an event
	// that scores 3 none.
	b.Stories = b.Stories[:1]
	if got := further(); len(got) != 1 || !slices.Equal(got[0], []string{"rating"}) {
		t.Errorf("%v would get a story, want the rating alone", got)
	}
	// An item the story tells is never taken out of it.
	if got := part(&b, "mix", []string{"rating", "cut"}); got != "" || len(b.Stories[0].Items) != 5 {
		t.Errorf("parted %q with an item the story tells", got)
	}
	if got := part(&b, "mix", []string{"rating"}); got == "" || len(b.Stories) != 2 || slices.Contains(b.Stories[0].Items, "rating") {
		t.Errorf("parted %q, want a story of its own for the rating, and its item gone from the mix", got)
	}
}

// A story in the brief is never asked for its event again, so an item
// that ties to the other news in it goes beside too, and the next
// Collects of the day do not mix it again.
func TestOtherNewsStaysOutOfAStoryInTheBrief(t *testing.T) {
	t.Parallel()
	st := openStore(t, day)
	id := withItems(t, st, day, mixed()...)
	m := &model{judge: func(user string) string {
		if strings.Contains(user, leadAsk) {
			return leadOf(5, []int{5}, 5)
		}
		return judgement("protocol", 5)
	}}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	reply := item("circle2", "https://a.example/6", "Circle answers questions on its deadline", "", "https://a.example/1")
	link := item("more", "https://a.example/7", "Which nine proposals left", "", "https://a.example/5")
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].State = store.StateBrief
		b.Items = append(b.Items, reply, link)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	if s := storyBy(t, b, "circle2"); s.ID != b.Stories[0].ID || !slices.Equal(s.Told(), []string{"cut", "more"}) {
		t.Errorf("told from %v, want the event and the item that links to it", s.Told())
	}
}

// A story taken up while the judge reads it for its event keeps the one it
// was taken up for: the answer lands minutes later and changes nothing.
func TestAStoryTakenUpWhileTheJudgeReadsItKeepsItsEvent(t *testing.T) {
	t.Parallel()
	st := openStore(t, day)
	id := withItems(t, st, day, mixed()...)
	var was store.Story
	m := &model{judge: func(string) string {
		if err := st.UpdateBrief(id, func(b *store.Brief) error {
			b.Stories[0].State, b.Stories[0].Main = store.StateBrief, "circle"
			was = b.Stories[0]
			return nil
		}); err != nil {
			t.Error(err)
		}
		return leadOf(5, []int{5}, 5, Event{Items: []int{3}, Score: 4})
	}}
	if _, err := (&Editor{Store: st, Model: m.ask}).Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	if s := b.Stories[0]; len(b.Stories) != 1 || s.Headline != was.Headline || len(s.Beside) != 0 || len(s.Items) != 5 || s.Judged != "" {
		t.Errorf("%d stories, %+v, want it as Tim took it in, for the next run to judge", len(b.Stories), s)
	}
}

// What the judge did not name is told when it tells the event: an event
// names twelve items at most, and a hack has thirty, and of seven items on
// one fund it once named a single one. An item it named for another event,
// or of other news, stays beside, and every post Tim bookmarked is told.
func TestAnEventOfManyItemsTellsAllOfThem(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{}
	var s store.Story
	var read []string
	add := func(id, title string) {
		items[id] = item(id, "https://a.example/"+id, title, "")
		s.Items, read = append(s.Items, id), append(read, id)
	}
	var named []int
	for i := range 20 {
		if i < leadNamed {
			named = append(named, i)
		}
		add(fmt.Sprintf("hack%02d", i), "Bridge Alpha drained of nine million dollars in vault exploit")
	}
	add("other", "Bridge Alpha drained of nine million dollars, vault exploit follows a second one")
	add("aside", "Circle sets a deadline for its keys")
	add("mine", "Wallets agree on a new signing screen")
	picks := items["mine"]
	picks.ByBookmark = true
	items["mine"] = picks
	l := Lead{Items: named, Title: 0, Others: []Event{{Items: []int{20}, Score: 4}}}
	tell(&s, l, read, items, nil)
	if want := []string{"other", "aside"}; !slices.Equal(s.Beside, want) {
		t.Errorf("%v stand beside the hack, want %v", s.Beside, want)
	}
	l.Items = named[:3]
	if tell(&s, l, read, items, nil); len(s.Told()) != 21 {
		t.Errorf("told from %v, want every item on the hack and the bookmark, also with three named", s.Told())
	}
}

// A story of posts and articles is headed by an article's title, also
// when the judge chose the start of a post, unless the event has none.
func TestATitleHeadsAStoryBeforeTheStartOfAPost(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{
		"post":  item("post", "https://a.example/1", "", "The Ether, December 21. Tom Lee says it is done"),
		"title": item("title", "https://a.example/2", "Bitmine halts its purchases", ""),
	}
	s := store.Story{Items: []string{"post", "title"}}
	tell(&s, Lead{Items: []int{0, 1}, Title: 0}, s.Items, items, nil)
	if s.Headline != "Bitmine halts its purchases" {
		t.Errorf("headed %q, want the title", s.Headline)
	}
	if tell(&s, Lead{Items: []int{0}, Title: 0}, s.Items, items, nil); !strings.HasPrefix(s.Headline, "The Ether") {
		t.Errorf("headed %q, want the post's own words when the event has no title", s.Headline)
	}
}

// A story Tim acted on keeps the event he took it up for: a new item
// has it judged again, never asked for another lead or headed anew.
func TestAStoryTimActedOnKeepsItsEvent(t *testing.T) {
	t.Parallel()
	st := openStore(t, day)
	id := withItems(t, st, day, mixed()...)
	m := &model{judge: func(user string) string {
		if strings.Contains(user, leadAsk) {
			return leadOf(5, []int{5}, 5)
		}
		if strings.Contains(user, "Circle") {
			t.Errorf("the story was judged by news it does not tell:\n%s", user)
		}
		return judgement("protocol", 4)
	}}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	next := item("more", "https://a.example/7", "Which nine proposals left Hegota", "", "https://a.example/5")
	next.At = day.Add(time.Hour)
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].Note = "What does it mean for wallets?"
		b.Items = append(b.Items, next)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	s := b.Stories[0]
	if r.Led != 0 || r.Judged != 1 || s.Headline != "Developers cut Hegota to put quantum safety first" {
		t.Errorf("result %+v, headline %q, want it judged by its own event", r, s.Headline)
	}
	if want := []string{"cut", "more"}; !slices.Equal(s.Told(), want) {
		t.Errorf("told from %v, want the event and the item that came since, %v", s.Told(), want)
	}
}

// The story a bookmarked post brought into the brief tells the event of
// that post, whatever else is in it and whatever the judge names.
func TestABookmarkedPostsEventIsTheLead(t *testing.T) {
	t.Parallel()
	st := openStore(t, day)
	its := mixed()
	its[2].Bookmarked = true
	id := withItems(t, st, day, its...)
	m := &model{judge: func(user string) string {
		if !strings.Contains(user, "The editor picked item 3 by hand") {
			t.Errorf("the judge was not told what Tim picked:\n%s", user)
		}
		return leadOf(5, []int{5}, 5)
	}}
	e := &Editor{Store: st, Model: m.ask, Grouped: func(brief string) {
		if err := st.UpdateBrief(brief, func(b *store.Brief) error {
			b.Stories[0].State = store.StateBrief
			b.Items[2].Bookmarked, b.Items[2].ByBookmark = false, true
			return nil
		}); err != nil {
			t.Error(err)
		}
	}}
	if _, err := e.group(context.Background(), id, &Result{}); err != nil {
		t.Fatal(err)
	}
	e.Grouped(id)
	if err := e.judge(context.Background(), id, settings{}, groupWork{}, &Result{}, func(Progress) {}); err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	if told := b.Stories[0].Told(); !slices.Contains(told, "rating") {
		t.Errorf("told from %v, want the post Tim picked among them", told)
	}
}

// Where Tim bookmarked a reply, the event is that of the post it answers,
// and the two stay one story though they link two pages between them. The
// post is no bookmark by itself.
func TestThePostABookmarkAnswersIsTheLead(t *testing.T) {
	t.Parallel()
	post := item("post", "https://x.com/dev/status/1", "", "Signing with frame transactions can lose you every token you own.", "https://a.example/frames")
	post.Answered = true
	reply := continued(item("reply", "https://x.com/other/status/2", "", "That is why wallets should show it.", "https://b.example/wallets"), post.URL)
	reply.Bookmarked, reply.At = true, day.Add(time.Hour)
	b := &store.Brief{Items: []store.Item{post, reply}}
	Apply(b, Plan(b, nil, nil).Joinings)
	if len(b.Stories) != 1 || b.Stories[0].Headline != Headline(post) {
		t.Fatalf("the stories are %+v, want one headed by the post answered", b.Stories)
	}
	items := map[string]store.Item{"post": post, "reply": reply}
	if got := pickedIn(store.Story{Items: []string{"reply", "post"}}, items); got != "post" {
		t.Errorf("the item the event is taken from is %q, want the post answered", got)
	}
	// X gave the post a Collect later: it joins the story of its reply.
	late := reply
	late.Continues = "https://x.com/i/status/1"
	b = &store.Brief{Items: []store.Item{late}}
	Apply(b, Plan(b, nil, nil).Joinings)
	b.Items = append(b.Items, post)
	Apply(b, Plan(b, nil, nil).Joinings)
	if len(b.Stories) != 1 || len(b.Stories[0].Items) != 2 {
		t.Errorf("with the post read later the stories are %+v, want one of both", b.Stories)
	}
	marks := func(int64) bool { return true }
	if one, both := KindOf(&b.Stories[0], []*store.Item{&post}, marks), KindOf(&b.Stories[0], []*store.Item{&post, &reply}, marks); one != KindNews || both != KindBookmark {
		t.Errorf("the post alone is %s and with its reply %s, want news and a bookmark", one, both)
	}
}

// What the model writes of a lead is never trusted: an item it made up
// or named twice is left out, and a lead with none left leaves the story
// whole.
func TestALeadIsHeldToTheItemsRead(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, answer string
		items        []int
		title        int
		others       []Event
	}{
		{"as asked", leadOf(2, []int{1, 2}, 4, Event{[]int{3}, 4}), []int{0, 1}, 1, []Event{{[]int{2}, 4}}},
		{"an item that is not there, one twice", leadOf(9, []int{3, 9, 3, -1}, 4), []int{2}, -1, nil},
		{"the lead's item again in another event", leadOf(1, []int{1}, 4, Event{[]int{1}, 5}, Event{[]int{1, 2}, 4}), []int{0}, 0, []Event{{[]int{1}, 4}}},
		{"no item of the story at all", leadOf(-1, []int{-1, -1}, 5, Event{[]int{1}, 5}), nil, -1, nil},
	} {
		l, err := ParseLead(c.answer, 4)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !slices.Equal(l.Items, c.items) || l.Title != c.title || !slices.EqualFunc(l.Others, c.others, func(a, b Event) bool { return a.Score == b.Score && slices.Equal(a.Items, b.Items) }) {
			t.Errorf("%s: %+v, want items %v, title %d, others %v", c.name, l, c.items, c.title, c.others)
		}
	}
	for _, bad := range []string{judgement("protocol", 4), `{"lead":{"headline":"x","items":[1],"title":1},"others":[]}`, leadOf(1, []int{1}, 9)} {
		if _, err := ParseLead(bad, 4); err == nil {
			t.Errorf("%s was taken for a lead", bad)
		}
	}
}

func FuzzParseLead(f *testing.F) {
	f.Add(leadOf(2, []int{1, 2}, 4, Event{[]int{3}, 4}), 4)
	f.Add(leadOf(-1, []int{-1, 200}, 5), 1)
	f.Add(judgement("protocol", 4), 4)
	f.Fuzz(func(t *testing.T, answer string, n int) {
		l, err := ParseLead(answer, n)
		if err != nil {
			return
		}
		seen := map[int]bool{}
		for _, at := range slices.Concat(append([][]int{l.Items}, func() (o [][]int) {
			for _, e := range l.Others {
				o = append(o, e.Items)
			}
			return o
		}()...)...) {
			if at < 0 || at >= n || seen[at] {
				t.Fatalf("item %d of %d, in more than one event or not there: %+v", at, n, l)
			}
			seen[at] = true
		}
		if l.Title >= 0 && !slices.Contains(l.Items, l.Title) || len(l.Items) == 0 && len(l.Others) > 0 {
			t.Fatalf("a lead that does not hold together: %+v", l)
		}
	})
}

// The largest story fits the model as it is kept loaded, or llama-server
// would load it again with twice the room.
func TestTheLargestLeadFitsTheModelAsLoaded(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{}
	var s store.Story
	for i := range 400 {
		id := strings.Repeat("x", i+1)
		items[id] = store.Item{ID: id, Kind: "article", URL: "https://a.example/", Title: strings.Repeat("quantum ", 40), Text: strings.Repeat("safety ", 400)}
		s.Items = append(s.Items, id)
	}
	a := LeadAsk(s, strings.Repeat("b", 4000), strings.Repeat("d", 2*Examples*2*exampleMost), nil, day, items, nil, -1)
	if got := fit(a); got.User != a.User {
		t.Error("the largest lead was cut to fit")
	}
	if room := engine.PromptRoom(a.MaxTokens, a.Think); len([]rune(a.System))+len([]rune(a.User)) > room {
		t.Errorf("the largest lead asks %d letters, want at most %d", len([]rune(a.System))+len([]rune(a.User)), room)
	}
}

// News that happened stands before talk, and of what happened the one
// that touches most people first, as Tim asked on 23 December 2026: get
// the biggest events to the top of each list. A hack still stands before
// both, and a story scored lower under both.
func TestWhatHappenedStandsFirstByHowManyItTouches(t *testing.T) {
	t.Parallel()
	hack := store.Item{ID: "h", Kind: "post", Title: "Bridge on Ethereum exploited, pool drained"}
	items := map[string]store.Item{"h": hack}
	ss := []*store.Story{
		{ID: "small", Score: 3, Items: []string{"1", "2", "3"}},
		{ID: "talk", Score: 5, Reach: 5, NoEvent: true, Items: []string{"4", "5", "6"}},
		{ID: "number", Score: 4},
		{ID: "app", Score: 5, Reach: 2},
		{ID: "everyone", Score: 4, Reach: 5},
		{ID: "told by two", Score: 4, Reach: 4, Items: []string{"7", "8"}},
		{ID: "told by one", Score: 4, Reach: 4, Items: []string{"9", "10", "11"}, Beside: []string{"10", "11"}},
		{ID: "hack", Score: 4, Reach: 1, Items: []string{"h"}},
	}
	slices.SortStableFunc(ss, Better(items))
	want := []string{"hack", "everyone", "told by two", "told by one", "app", "number", "talk", "small"}
	if got := idsOf(ss); !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

// Whether something happened and how many it touches is asked of the
// day's stories alone, and an answer that names them for another is not
// taken for one.
func TestReachIsOfTheDaysStoriesAlone(t *testing.T) {
	t.Parallel()
	j, err := ParseJudgement(`{"chain":"","section":"defi","score":4,"event":false,"reach":3}`)
	if err != nil || j.Event || j.Reach != 3 {
		t.Errorf("%+v, %v, want talk that touches 3", j, err)
	}
	if j, err = ParseJudgement(`{"chain":"","section":"defi","score":2,"event":true,"reach":3}`); err != nil || j.Event || j.Reach != 0 {
		t.Errorf("%+v, %v, want neither for a score of 2", j, err)
	}
	if _, err = ParseJudgement(`{"chain":"","section":"defi","score":4,"event":true,"reach":6}`); err == nil {
		t.Error("a reach of 6 was taken")
	}
}
