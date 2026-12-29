package stories

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/engine"
	"ethertimes/engine/runes"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// letters is a text of n letters, words of ten, each its own, so no two
// texts share a phrase.
func letters(mark string, n int) string {
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "%s%05d ", mark, i)
	}
	return b.String()[:n]
}

// distinctWords is a blurb of n words, each its own.
func distinctWords(mark string, n int) string {
	w := make([]string, n)
	for i := range w {
		w[i] = fmt.Sprintf("%s%03d", mark, i)
	}
	return strings.Join(w, " ")
}

// The largest Write there is: eight long items that each link to a
// long page, or research at its caps in their place, Tim's twenty
// blurbs at their longest, eight drafts before and his own, a long
// editorial brief and house style, a note of noteMost letters, and four
// long pages it links to, at the most words and drafts Settings allows.
// It measured about 17,800 tokens on 13 December 2026, more than the
// 16,384 the model is kept loaded with, so it loaded the model again
// with twice the room, issue 72. Every ask of its round fits now, the
// ask again with the drafts kept and the fact check too, and so does a
// data story's with eight long findings beside research at its caps.
// The pages give way first, then the blurbs, then a researched story's
// findings, the first last and only from its end, and the note, the items, the research and the
// drafts before never do.
func TestTheLargestDraftingFitsTheModelAsLoaded(t *testing.T) {
	t.Parallel()
	words := BlurbWords(1000)
	items := map[string]store.Item{}
	base := store.Story{Round: 1}
	for i := range judgeItems {
		id := fmt.Sprint("i", i)
		items[id] = store.Item{ID: id, URL: "https://a.example/" + id, Kind: "post", Text: letters("item"+id, sources.MaxText),
			Linked: []store.Linked{{URL: "https://b.example/" + id, Title: "A page", Text: letters("link"+id, sources.MaxLinked), Followed: true}}}
		base.Items = append(base.Items, id)
	}
	for i := range len(Angles) {
		base.Drafts = append(base.Drafts, store.Draft{Round: 1, Headline: letters(fmt.Sprint("head", i), headlineMost), Blurb: distinctWords(fmt.Sprint("b", i), words)})
	}
	base.HandEdit = &store.Draft{Headline: letters("own", headlineMost), Blurb: distinctWords("own", words)}
	// Research at the caps internal/research holds it to: 30 facts, each
	// the page's own words, and more than its 1,200 words in all.
	researched := base
	researched.Research = &store.Research{Core: letters("core", 600)}
	for i := range 30 {
		researched.Research.Facts = append(researched.Research.Facts, store.Fact{ID: i + 1,
			Quote: letters(fmt.Sprint("quote", i), 400), Page: fmt.Sprint("https://d.example/research/page/", i), Kind: "primary"})
	}
	// The first is why it happened, on a page known to name whom it is of.
	researched.Research.Facts[0].Unnamed = []string{}
	researched.Research.Bridges = []store.Bridge{{Reason: true, Fact: 1, Page: researched.Research.Facts[0].Page}}

	// The same with a note all its facts answer, whose drafts tell those.
	noted := researched
	asked := *researched.Research
	for _, f := range asked.Facts {
		asked.Questions = append(asked.Questions, store.Question{ID: f.ID, Text: letters(fmt.Sprint("asked", f.ID), 200), Note: true, State: store.QuestionAnswered, Answer: []int{f.ID}})
	}
	asked.Questions = asked.Questions[:4]
	asked.Questions[0].Answer = make([]int, len(asked.Facts))
	for i, f := range asked.Facts {
		asked.Questions[0].Answer[i] = f.ID
	}
	asked.Note, noted.Note = "Its numbers", "Its numbers"
	noted.Research = &asked

	// A data story researched at the same caps, its items eight long
	// findings, each linking to a long page. The findings give way
	// after the pages and the blurbs, the first only from its end.
	data := researched
	data.Items = nil
	data.Headline = letters("titlef0", 200)
	for i := range judgeItems {
		id := fmt.Sprint("f", i)
		items[id] = store.Item{ID: id, URL: "https://a.example/" + id, Kind: "finding", Place: "fees//" + id, Title: letters("title"+id, 200), Text: letters("finding"+id, sources.MaxText),
			Linked: []store.Linked{{URL: "https://b.example/" + id, Title: "A page", Text: letters("flink"+id, sources.MaxLinked), Followed: true}}}
		data.Items = append(data.Items, id)
	}
	// A story read from as many whole pages as it can be, each as long as research
	// keeps one: the last pages give way first, and the first of its own and what
	// its items say never do.
	var kept []store.ResearchPage
	for i := range base.Items {
		kept = append(kept, store.ResearchPage{Link: fmt.Sprint("https://a.example/i", i), Text: letters(fmt.Sprint("own", i), pageRunes)})
	}
	var closest []string
	for i := range nearPages {
		closest = append(closest, fmt.Sprint("https://near.example/", i))
		kept = append(kept, store.ResearchPage{Link: closest[i], Text: letters(fmt.Sprint("near", i), pageRunes)})
	}
	type read struct {
		s     store.Story
		items map[string]store.Item
	}
	paged := func(s store.Story) read {
		found := *s.Research
		found.NewsPages, found.NewsPicked = closest, true
		s.Research = &found
		s, items := whole(s, items, kept, nil)
		return read{s, items}
	}

	var briefs []store.Brief
	for i := range ExampleBlurbs {
		briefs = append(briefs, store.Brief{Stories: []store.Story{{HandEdit: &store.Draft{
			Headline: letters(fmt.Sprint("past", i), headlineMost), Blurb: letters(fmt.Sprint("pastblurb", i), blurbsShown)}}}})
	}
	blurbs := Blurbs(briefs)
	var pages []store.Linked
	for i := range noteLinks {
		pages = append(pages, store.Linked{URL: fmt.Sprint("https://c.example/", i), Title: "A long page", Text: letters(fmt.Sprint("page", i), noteMost)})
	}
	note := letters("note", noteMost)
	brief, style := letters("brief", 2000), letters("style", 1000)
	day := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

	// Seven drafts that keep, and one left out, so the ask again names
	// the seven kept.
	var good []string
	for i := range len(Angles) - 1 {
		good = append(good, fmt.Sprintf(`{"angle":%q,"headline":"Kept %c","blurb":%q}`, Angles[i].Key, 'a'+i, distinctWords(fmt.Sprint("k", i), words)))
	}
	answers := []string{
		`{"drafts":[` + strings.Join(good, ",") + `,{"angle":"fact","headline":"Short","blurb":"Too short."}]}`,
		`{"drafts":[{"angle":"fact","headline":"Last one","blurb":` + fmt.Sprintf("%q", distinctWords("last", words)) + `}]}`,
	}
	itemsWhole := []string{items["i0"].Text[:drafted(judgeItems).item-1], items["i7"].Text[:drafted(judgeItems).item-1]}
	last := researched.Research.Facts[len(researched.Research.Facts)-1].Quote
	first := researched.Research.Facts[0].Quote
	for _, c := range []struct {
		name string
		read
		// whole is what every drafting and the fact check read whole.
		whole []string
	}{
		{"from its items", read{base, items}, itemsWhole},
		{"researched with no page kept", read{researched, items}, append([]string{first}, itemsWhole...)},
		{"from its pages", paged(researched), []string{kept[0].Text[:pageRunes-1], itemsWhole[1], first}},
		{"from its pages with a note", paged(noted), []string{kept[0].Text[:pageRunes-1], itemsWhole[1], first, last}},
		{"from its findings", paged(data), []string{items["f0"].Text[:judgeItemWords/2], first}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s, items := c.s, c.items
			var asks, checks []Ask
			e := backing(t, func(_ context.Context, a Ask) (string, error) {
				if a.System == backedSystem {
					checks = append(checks, a)
					return ruled(a, nil), nil
				}
				asks = append(asks, a)
				return answers[min(len(asks), len(answers))-1], nil
			})
			drafts, err := e.round(context.Background(), "s", settings{words: words}, len(Angles), &Result{}, s.Drafts, func(angles []Angle) Ask {
				return DraftAsk(s, brief, style, blurbs, angles, words, day, items, nil, note, pages)
			})
			drafts = e.checked(context.Background(), &Result{}, drafts, func(drafts []store.Draft) factCheck {
				return BackedCheck(s, drafts, items, nil, note, pages)
			})
			if err != nil || len(drafts) != len(Angles) {
				t.Fatalf("%d drafts, err %v, want %d", len(drafts), err, len(Angles))
			}
			if len(asks) != 2 || !strings.Contains(asks[1].User, "These drafts are written already") || len(checks) != 1 {
				t.Fatalf("%d asks and %d fact checks, want the first, one again with the drafts kept, and the check", len(asks), len(checks))
			}
			for i, a := range append(asks, checks...) {
				size := runes.Len(a.System) + runes.Len(a.User)
				if room := engine.PromptRoom(a.MaxTokens, a.Think); size > room {
					t.Errorf("ask %d has %d letters, more than the %d the model as loaded has room for", i+1, size, room)
				}
				if !strings.Contains(a.User, cut(note, noteMost)+"\n") {
					t.Errorf("ask %d cut Tim's note", i+1)
				}
				for _, w := range c.whole {
					if !strings.Contains(a.User, w) {
						t.Errorf("ask %d cut the story's sources", i+1)
					}
				}
			}
			for i, a := range asks {
				for _, d := range s.Drafts {
					if !strings.Contains(a.User, cut(d.Blurb, blurbsShown)) {
						t.Errorf("ask %d left out a draft before", i+1)
					}
				}
				// The pages give way before a blurb does.
				if !strings.Contains(a.User, blurbs) && strings.Contains(a.User, "The pages Tim's note links to") {
					t.Errorf("ask %d cut Tim's blurbs while the pages still had room to give", i+1)
				}
			}
			if strings.Contains(asks[0].User, pages[noteLinks-1].Text) {
				t.Error("the last page the note links to was read whole")
			}
		})
	}
}

// The page farthest from the news gives way when an ask is too big, after the
// user's blurbs and before anything the story itself says.
func TestTheFarthestPageGivesWayFirst(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	s := store.Story{ID: "s", Items: []string{"post"}, Research: &store.Research{NewsPicked: true, NewsPages: []string{"https://close.example", "https://far.example"}}}
	s, items := whole(s, map[string]store.Item{"post": {ID: "post", URL: "https://news.example/post", At: day, Kind: "post", Text: "1,200 validators are out."}},
		[]store.ResearchPage{keptPage("https://close.example", "Close", "The operator is leaving"), keptPage("https://far.example", "Far", "It runs others")}, nil)
	ask := func(style string) Ask {
		return DraftAsk(s, "Brief.", style, "- Head: a blurb of his.\n", Angles[:2], 40, day, items, nil, "", nil)
	}
	size := func(a Ask) int { return runes.Len(a.System) + runes.Len(a.User) }
	whole := ask("")
	room := engine.PromptRoom(whole.MaxTokens, whole.Think)
	for _, c := range []struct {
		over             int
		blurb, far, post bool
	}{{0, true, true, true}, {5, false, true, true}, {60, false, false, true}} {
		got := fit(ask(letters("x", room-size(whole)+c.over)))
		if size(got) > room {
			t.Errorf("%d over: %d letters, more than the %d there is room for", c.over, size(got), room)
		}
		for text, want := range map[string]bool{"a blurb of his": c.blurb, "It runs others": c.far, "1,200 validators are out.": c.post, "The operator is leaving": c.post} {
			if strings.Contains(got.User, text) != want {
				t.Errorf("%d over: %q is read: %v, want %v", c.over, text, !want, want)
			}
		}
	}
}

// What gives way gives way only as far as it must: an ask that fits is
// asked as it is, and a part that has to give keeps what still fits, a
// part of lines whole lines and its head with them.
func TestAnAskGivesWayOnlyAsFarAsItMust(t *testing.T) {
	t.Parallel()
	lines := "Head:\n- one\n- two\n- three\n"
	small := Ask{User: "items " + lines, MaxTokens: 100, yields: []yield{{text: lines, lines: true}}}
	if got := fit(small); got.User != small.User {
		t.Errorf("an ask that fits changed: %q", got.User)
	}
	room := engine.PromptRoom(100, 0)
	for _, c := range []struct {
		over int
		want string
	}{
		{1, "Head:\n- one\n- two\n"},
		{len("- three\n"), "Head:\n- one\n- two\n"},
		// With none of its lines left, the head goes too.
		{len("- two\n- three\n") + 1, ""},
		{len(lines), ""},
	} {
		rest := letters("x", room-len(lines)+c.over)
		got := fit(Ask{User: rest + lines, MaxTokens: 100, yields: []yield{{text: lines, lines: true}}})
		if got.User != rest+c.want {
			t.Errorf("%d over kept %q of the lines, want %q", c.over, strings.TrimPrefix(got.User, rest), c.want)
		}
	}
	page := letters("p", 1000)
	user := letters("x", room-500) + page
	got := fit(Ask{User: user, MaxTokens: 100, yields: []yield{{text: page}}})
	if runes.Len(got.User) != room || !strings.HasSuffix(got.User, "…\n") {
		t.Errorf("a page gave way to %d letters of %d, want exactly the room", runes.Len(got.User), room)
	}
}

// A second question on a text comes as a turn of its own after it, the
// text as the first question had it, so the server keeps what it read. An
// ask without one is the two turns it always was. It takes its room too.
func TestASecondQuestionLeavesTheTextAsItWasRead(t *testing.T) {
	t.Parallel()
	first := Ask{System: "how", User: "the page\n"}
	then := first
	then.Then = "And why?"
	before, after := first.Messages(), then.Messages()
	if len(before) != 2 || len(after) != 4 || !slices.Equal(after[:2], before) {
		t.Fatalf("the second question changed what was read: %v, then %v", before, after)
	}
	if last := after[3]; last.Role != "user" || last.Content != "And why?" {
		t.Errorf("the second question came as %v", last)
	}
	page := letters("p", 1000)
	full := Ask{User: letters("x", engine.PromptRoom(100, 0)-1000) + page, Then: letters("t", 200), MaxTokens: 100, yields: []yield{{text: page}}}
	if got := fit(full); runes.Len(got.User)+runes.Len(got.Then) > engine.PromptRoom(100, 0) {
		t.Errorf("a second question took more than the room: %d letters", runes.Len(got.User)+runes.Len(got.Then))
	}
}
