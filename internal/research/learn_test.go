package research

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// shelfOf holds the briefs given, oldest first.
func shelfOf(bs ...store.Brief) *shelfBriefs {
	s := &shelfBriefs{briefs: map[string]store.Brief{}, writes: map[string]uint64{}, read: map[string]int{}}
	for _, b := range bs {
		s.write(b)
	}
	return s
}

// learnedFrom is what the briefs of s teach a run on brief.
func learnedFrom(t *testing.T, sh *Shelf, s *shelfBriefs, brief string) *Learned {
	t.Helper()
	return learnedAt(t, sh, s, brief, day)
}

// learnedAt is learnedFrom for a run that starts at now.
func learnedAt(t *testing.T, sh *Shelf, s *shelfBriefs, brief string, now time.Time) *Learned {
	t.Helper()
	_, _, l, err := sh.For(s, brief, now)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// followed is a page research chose among the links of another.
func followed(link string, at time.Time) store.Read {
	return store.Read{Link: link, At: at, Lead: &store.Lead{Step: 1, From: "https://news.example/a"}}
}

// ranStory is a story a brief ran, in one wording, whose research read
// trail and kept facts.
func ranStory(id, blurb string, trail []store.Read, facts ...store.Fact) store.Story {
	return store.Story{ID: id, Headline: "Validators may exit faster", Items: []string{"i"}, Drafts: []store.Draft{{Headline: "Validators may exit faster", Blurb: blurb}},
		Research: &store.Research{Trail: trail, Facts: facts}}
}

// Research learns which forms of page pay off from what the briefs went out
// with, and learns it again once a brief was written: a page pays off when
// the wording that ran tells a fact of it that the story's own items do not
// state. A page the story brought itself, one of a story the user never
// took in, and a wording still open teach nothing.
func TestWhatPaysOffIsLearnedFromTheWordingThatRan(t *testing.T) {
	t.Parallel()
	docs, article, second := "https://docs.example/exits", "https://news.example/how-exits-work", "https://wire.example/exits-may-get-faster"
	trail := []store.Read{
		{Link: "https://news.example/a", At: day, Lead: &store.Lead{Why: whyItem}},
		{Link: "https://note.example/read-me", At: day, Lead: &store.Lead{Why: whyNote}},
		{Link: "https://found.example/by-the-search", At: day, Lead: &store.Lead{Step: 1, Why: "found by the search for a question left open"}},
		followed(docs, day), followed(article, day), followed(second, day),
		// A page nobody could read says nothing of the others like it.
		{Link: "https://docs.example/for-members", At: day, Failed: paywall, Lead: &store.Lead{Step: 1}},
	}
	facts := []store.Fact{
		{ID: 1, Quote: "The exit queue shrinks from 45 days to 9 days.", Page: docs},
		{ID: 2, Quote: "Some 1,200,000 validators are active.", Page: article},
		{ID: 3, Quote: "The queue holds 88,000 validators today.", Page: "https://news.example/a", Also: []string{second}},
	}
	items := []store.Item{{ID: "i", URL: "https://news.example/a", Title: "Validators may exit faster", Text: "Some 1,200,000 validators are active."}}
	// The wording tells the docs' 45 days, the items' own number and the
	// fact two pages state.
	blurb := "The queue of 88,000 falls from 45 days to nine for 1,200,000 validators."
	brief := store.Brief{ID: "2026-12-10", Items: items, Order: []string{"a"}, Step: store.StepSent, Stories: []store.Story{
		ranStory("a", blurb, trail, facts...),
		ranStory("rejected", blurb, trail, facts...),
	}}
	open := store.Brief{ID: "2026-12-12", Items: items, Order: []string{"b"}, Stories: []store.Story{ranStory("b", blurb, trail, facts...)}}
	open.Stories[0].State = store.StateAccept
	// One of the open brief the user has not marked done may still change.
	open.Order = append(open.Order, "c")
	open.Stories = append(open.Stories, ranStory("c", blurb, trail, facts...))
	var sh Shelf
	s := shelfOf(brief, open)
	l := learnedFrom(t, &sh, s, open.ID)
	if want := []Paid{{formArticle, 2, 1}, {formDocs, 1, 1}}; !slices.Equal(l.Forms, want) {
		t.Fatalf("learned %+v, want %+v", l.Forms, want)
	}
	if want := []Paid{{brief.ID, 3, 2}}; !slices.Equal(l.Briefs, want) {
		t.Errorf("the briefs taught %+v, want %+v", l.Briefs, want)
	}
	if l.rate(formDocs) <= l.rate(formArticle) || l.rate(formArticle) <= l.rate("a form never seen")-0.2 || l.rate(formHome) <= 0 {
		t.Errorf("rates %v, %v and %v for docs, articles and homes", l.rate(formDocs), l.rate(formArticle), l.rate(formHome))
	}
	var none *Learned
	if none.rate(formArticle) != none.rate(formDocs) || none.rate(formDocs) <= 0 || none.leaves(docs) {
		t.Error("a run nobody taught holds one form over another, or leaves a site alone")
	}

	// The user words the brief over: the docs' fact is no longer told.
	brief.Stories = slices.Clone(brief.Stories)
	brief.Stories[0].Drafts = []store.Draft{{Headline: "Validators may exit faster", Blurb: "The queue holds 88,000."}}
	s.write(brief)
	if l := learnedFrom(t, &sh, s, open.ID); !slices.Contains(l.Forms, Paid{formDocs, 1, 0}) {
		t.Errorf("after the brief was written again it learned %+v, want the docs to have paid nothing", l.Forms)
	}
	// And the brief that was open teaches the next one.
	s.write(store.Brief{ID: "2026-12-13"})
	if l := learnedFrom(t, &sh, s, "2026-12-13"); len(l.Briefs) != 2 || l.Briefs[0] != (Paid{open.ID, 3, 2}) {
		t.Errorf("the next brief learned %+v, want both before it, the newest first", l.Briefs)
	}
}

// Only the last 20 briefs teach, the newest first, and what a page was
// weighed by comes with how many links away it lay.
func TestTheLastTwentyBriefsTeach(t *testing.T) {
	t.Parallel()
	var bs []store.Brief
	for d := range store.ProbationBriefs + 2 {
		at := day.AddDate(0, 0, d)
		read := followed("https://docs.example/exits", at)
		read.Lead.Step, read.Weighed = 2, &store.Weighed{Way: weighedWay, News: 0.5, Asked: 0.6, Words: 1, Form: -2}
		other := read
		other.Link, other.Weighed = "https://docs.example/entries", &store.Weighed{Way: weighedWay + 1}
		bs = append(bs, store.Brief{ID: at.Format("2006-01-02"), Order: []string{"a"}, Step: store.StepSent,
			Stories: []store.Story{ranStory("a", "The queue falls.", []store.Read{read, other})}})
	}
	var sh Shelf
	l := learnedFrom(t, &sh, shelfOf(bs...), bs[len(bs)-1].ID)
	if len(l.Briefs) != store.ProbationBriefs || l.Briefs[0].Of != bs[len(bs)-2].ID || l.Briefs[len(l.Briefs)-1].Of != bs[1].ID {
		t.Errorf("the briefs that teach are %+v, want the %d before this one", l.Briefs, store.ProbationBriefs)
	}
	// How often any page pays comes with them, or no link would ever look
	// unlikely, and no run would end for it.
	if w, usual, _ := taught([]lesson{lessonOf(bs[1])}); l.Usual >= 0 || w == (Weights{}) || usual >= 0 {
		t.Errorf("a page is said to pay off %v beside %+v, want it less often than not", l.Usual, l.Weights)
	}
	// Numbers made another way teach nothing.
	if got := lessonOf(bs[0]).chosen; len(got) != 1 || !slices.Equal(got[0], []example{{known: known{0.5, 0.6, 1, -2, 2}}}) {
		t.Errorf("the pages teach %+v, want the one weighed this way, two links away", got)
	}
}

// A page read before 25 December 2026 does not say how it was found, so
// what the story brought is told by its links.
func TestAPageOfAnEarlierBuildTeachesToo(t *testing.T) {
	t.Parallel()
	s := store.Story{Note: "See https://note.example/read-me for more"}
	items := []store.Item{{URL: "https://www.news.example/a?utm_source=x"}}
	for link, want := range map[string]bool{
		"https://news.example/a": false, "https://note.example/read-me": false, earlierScheme + "2026-12-10/a": false,
		"https://news.example/another-story": true,
	} {
		if got := wasChosen(store.Read{Link: link}, s, items); got != want {
			t.Errorf("%s was chosen by research: %v, want %v", link, got, want)
		}
	}
}

// A site that let research in to nothing the last two times it was asked is
// left alone for five days, whatever leads to it: 21 of the 22 such asks
// until 24 December 2026 failed again. Then one more no is enough again. One page of it read
// in between, or a refusal told of twice, since a queued story takes its
// research along, leaves nothing alone.
func TestASiteThatRefusedTwiceIsLeftAlone(t *testing.T) {
	t.Parallel()
	refused := func(link string, at time.Time) store.Read {
		return store.Read{Link: link, At: at, Refused: true, Failed: "the site answered 403 Forbidden"}
	}
	old := func(link string, at time.Time) store.Read {
		return store.Read{Link: link, At: at, Failed: "the site answered 403 Forbidden"}
	}
	var bs []store.Brief
	for d := range 4 {
		at := day.AddDate(0, 0, d)
		b := store.Brief{ID: at.Format("2006-01-02")}
		var trail []store.Read
		switch d {
		case 0:
			trail = []store.Read{refused("https://wall.example/1", at), refused("https://wall.example/2", at.Add(time.Minute)),
				old("https://older.example/1", at), old("https://older.example/2", at.Add(time.Minute)),
				refused("https://moody.example/1", at), {Link: "https://moody.example/2", At: at.Add(time.Minute), Facts: 1}, refused("https://moody.example/3", at.Add(2*time.Minute)),
				{Link: "https://gone.example/1", At: at, Failed: "the site has no such page"}, {Link: "https://gone.example/2", At: at, Failed: "the site has no such page"},
				refused("https://queued.example/1", at),
				// A paywall is one article's, the site may have others free.
				{Link: "https://paper.example/1", At: at, Failed: paywall}, {Link: "https://paper.example/2", At: at, Failed: paywall},
				// An older build kept the words alone, and an API's no is
				// about a key.
				old("https://github.com/a/b", at), old("https://github.com/a/c", at.Add(time.Minute)),
				old("https://x.com/a/status/1", at), old("https://x.com/a/status/2", at.Add(time.Minute))}
		case 1:
			trail = []store.Read{refused("https://queued.example/1", day)}
		}
		b.Stories = []store.Story{{ID: "s", Research: &store.Research{Trail: trail}}}
		bs = append(bs, b)
	}
	var sh Shelf
	s := shelfOf(bs...)
	want := []string{"older.example", "wall.example"}
	// The brief researched teaches it too, and every one after it until the
	// five days are over, to the minute.
	over := day.Add(time.Minute + leftFor)
	for _, at := range []time.Time{day.Add(time.Minute), over.Add(-time.Second)} {
		for _, b := range bs[:3] {
			if l := learnedAt(t, &sh, s, b.ID, at); !slices.Equal(l.Left, want) {
				t.Errorf("researching %s at %v leaves %v alone, want %v", b.ID, at, l.Left, want)
			}
		}
	}
	if l := learnedAt(t, &sh, s, bs[2].ID, over); len(l.Left) != 0 {
		t.Errorf("five days after the refusals it leaves %v alone, want none", l.Left)
	}
	again := store.Brief{ID: over.Format("2006-01-02") + "-2", Stories: []store.Story{{ID: "s", Research: &store.Research{Trail: []store.Read{refused("https://wall.example/3", over)}}}}}
	s.write(again)
	if l := learnedAt(t, &sh, s, again.ID, over.Add(time.Hour)); !slices.Equal(l.Left, []string{"wall.example"}) {
		t.Errorf("asked again and refused, it leaves %v alone, want the site once more", l.Left)
	}
}

// A run follows no link to a site left alone, and takes none along from the
// run before, but it reads the story's own item there, what the user's note
// names, and a page of it the app has.
func TestLinksToASiteLeftAloneAreNotFollowed(t *testing.T) {
	t.Parallel()
	wall := "https://wall.example/"
	items := []store.Item{{ID: "a", URL: wall + "item", Title: "Devnet 3 starts", Links: []string{wall + "linked", "https://open.example/linked"}}}
	res := &store.Research{Frontier: []store.Lead{{Link: wall + "before", Step: 2}}}
	st := newState(res, store.Story{Headline: "Devnet 3 starts"}, items, []string{"What exactly happened?"}, nil)
	st.learn(&Learned{Left: []string{"wall.example"}})
	st.setNote("See "+wall+"note", nil)
	st.lead(store.Lead{Link: wall + "from-a-page", Step: 2})
	st.search(ArchiveFrom(slices.Values(briefs([]store.Item{{URL: wall + "kept", Title: "Devnet 3 starts in Berlin"}})), nil))
	var got []string
	for _, l := range res.Frontier {
		got = append(got, l.Link)
	}
	slices.Sort(got)
	if want := []string{"https://open.example/linked", wall + "item", wall + "kept", wall + "note"}; !slices.Equal(got, want) {
		t.Errorf("the frontier is %q, want %q", got, want)
	}
}

// Before a page is opened what is known of it is compared with the story's
// news by its address, and where that says little by what the page says
// around the link, or by its title when the app has the page, so what
// tells of the news is read before what only stands nearer or closer to the
// source. Until 25 December 2026 a turn chose by the kind of site alone,
// which was right half the time, a coin's toss.
func TestTheLinkCloserToTheNewsIsReadFirst(t *testing.T) {
	t.Parallel()
	repo, about, post, other := "https://github.com/some/tool-for-wallets", "https://site.example/why-the-gas-limit-rises", "https://x.com/dev/status/1", "https://x.com/dev/status/2"
	kept, far := "https://kept.example/9", "https://site.example/wallets-change-their-fees-again"
	items := []store.Item{{ID: "a", URL: "https://news.example/devnet", Title: "Gas limit rises", Links: []string{repo}}}
	s := store.Story{Headline: "Ethereum doubles its gas limit"}
	st := newState(&store.Research{}, s, items, nil, nil)
	st.lead(store.Lead{Link: other, Step: 1, Said: "Follow us [here]"})
	st.lead(store.Lead{Link: far, Step: 2, Said: "The gas limit doubles, left out since the address says what it is"})
	st.lead(store.Lead{Link: far + "-and-again", Step: 1})
	st.lead(store.Lead{Link: about, Step: 1})
	st.lead(store.Lead{Link: post, Step: 1, Said: "The developers agreed on the gas limit [on Monday]"})
	st.lookUp(ArchiveFrom(slices.Values(briefs([]store.Item{{URL: kept, Title: "Gas limit of Ethereum doubles"}})), nil), s.Headline, nil)
	st.drop("https://news.example/devnet")
	var got []string
	for _, l := range st.ranked(nil) {
		got = append(got, l.Link)
	}
	if len(got) != 7 {
		t.Fatalf("ranked %q, want the 7 links", got)
	}
	first := slices.Sorted(slices.Values(got[:3]))
	if want := []string{kept, about, post}; !slices.Equal(first, want) {
		t.Errorf("read first %q, want what tells of the gas limit, %q", got, want)
	}
	// Of two as close to the news, the one fewer links away.
	if got[6] != far {
		t.Errorf("read %q, want the page two links away last", got)
	}
}

// What the briefs taught decides between two pages as close to the news,
// whichever form it is that paid.
func TestAFormOfPageThatPaidIsReadBeforeOneThatDidNot(t *testing.T) {
	t.Parallel()
	article, docs := "https://news.example/how-the-exits-work-now", "https://docs.example/how-the-exits-work-now"
	for _, pays := range []string{article, docs} {
		// A brief whose stories read both, and told the facts of one.
		b := store.Brief{ID: "2026-12-10", Step: store.StepSent, Items: []store.Item{{ID: "i", URL: "https://news.example/a", Title: "Validators may exit faster"}}}
		for i := range 10 {
			id, page := fmt.Sprint("s", i), fmt.Sprintf("%s/%d", pays, i)
			b.Order = append(b.Order, id)
			b.Stories = append(b.Stories, ranStory(id, "The queue falls to 9 days.",
				[]store.Read{followed(fmt.Sprintf("%s/%d", article, i), day), followed(fmt.Sprintf("%s/%d", docs, i), day)},
				store.Fact{ID: 1, Quote: "The exit queue shrinks to 9 days.", Page: page}))
		}
		var sh Shelf
		s := shelfOf(b, store.Brief{ID: "2026-12-11"})
		story, items := story()
		items[0].Links = []string{article, docs}
		run := Run{Model: (&model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` }}).ask,
			Learned: learnedFrom(t, &sh, s, "2026-12-11"),
			Read:    func(_ context.Context, link string) (Page, error) { return Page{Text: "Devnet 3 starts, " + link}, nil }}
		res, _, err := run.Research(context.Background(), story, items)
		if err != nil {
			t.Fatal(err)
		}
		var read []string
		for _, r := range res.Trail {
			read = append(read, r.Link)
		}
		if len(read) < 2 || read[1] != pays {
			t.Errorf("read %q, want %s, the form that paid, right after the item", read, pays)
		}
	}
}

// A story of many items reads them first, but goes on to other pages: each
// turn after the first takes one item more at most while links wait that
// may answer a question.
func TestAStoryOfManyItemsStillFollowsLinks(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "s", Headline: "Devnet 3 starts"}
	var items []store.Item
	for i := range 12 {
		id := fmt.Sprint("i", i)
		s.Items = append(s.Items, id)
		items = append(items, store.Item{ID: id, URL: fmt.Sprintf("https://news.example/devnet-3-starts-%d", i), Title: "Devnet 3 starts"})
	}
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		// Every page gives a fact, so no question is given up.
		_, link, _ := strings.Cut(user, "Page: ")
		link, _, _ = strings.Cut(link, "\n")
		return `{"facts":[{"quote":"Devnet 3 starts on Monday morning, ` + link + `"}],"links":[{"n":1,"for":[1,2]},{"n":2,"for":[1,2]}],"note":"x"}`
	}}
	run := Run{Model: m.ask, Questions: []string{"What exactly happened?", "Who is behind it?", "What comes next?", "What was before?", "Who pays?", "What does it cost?", "Who says so?", "Where?"},
		Read: func(_ context.Context, link string) (Page, error) {
			return Page{Text: "Devnet 3 starts on Monday morning, " + link, Links: []string{link + "/more-on-devnet-3", link + "/other-side"}}, nil
		}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	turns := map[int]int{}
	for _, r := range res.Trail {
		if r.Lead.Step == 0 {
			turns[r.Turn]++
		}
	}
	if turns[1] != perTurn {
		t.Errorf("the first turn read %d items, want all %d of its pages", turns[1], perTurn)
	}
	followed := len(res.Trail)
	for _, n := range turns {
		followed -= n
	}
	if turns[2] > 1 || followed == 0 {
		t.Errorf("items by turn %v and %d links followed, want one item at most in the second turn", turns, followed)
	}
}

// The web is searched for a question left open, and a site left alone is no
// answer to it.
func TestTheSearchGivesNoPageOfASiteLeftAlone(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Headline = "The team started devnet 3"
	items[0].Links = nil
	m := &model{narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` },
		plan: func(string) string { return `{"answered":[],"leads":[],"own":[]}` }}
	asked := false
	run := Run{Model: m.ask, Learned: &Learned{Left: []string{"wall.example"}},
		Read: func(_ context.Context, link string) (Page, error) { return Page{Text: "Devnet 3 starts, " + link}, nil },
		Seek: func(_ context.Context, _ store.Research, _ []store.Question, fresh func(string) bool) []store.Lead {
			asked = true
			if fresh("https://wall.example/devnet") || !fresh("https://open.example/devnet") || fresh(items[0].URL) {
				t.Error("a site left alone or a page read is fresh, or one to be read is not")
			}
			return nil
		}}
	if _, _, err := run.Research(context.Background(), s, items); err != nil || !asked {
		t.Fatalf("searched %v, %v", asked, err)
	}
}

// A page the app has is read from its own copy when the site refuses it, and
// the trail says that the site did, so a story's own item there does not
// open the site again for every link.
func TestAPageReadFromTheAppsCopyStillSaysTheSiteRefused(t *testing.T) {
	t.Parallel()
	s, items := story()
	items[0].Links = nil
	run := Run{Model: (&model{narrow: keepAll, plan: noPlan, note: func(string) string {
		return `{"facts":[{"quote":"Client teams started devnet 3 on Monday with every change of the fork."}],"links":[],"note":"x"}`
	}}).ask, Now: func() time.Time { return day },
		Read: func(context.Context, string) (Page, error) {
			return Page{}, fmt.Errorf("%w, 403 Forbidden", sources.ErrRefused)
		}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if r := res.Trail[0]; !r.Refused || r.Failed != "" || r.Facts != 1 {
		t.Errorf("the item is kept as %+v, want its fact and that the site refused", r)
	}
}

// The trail keeps how each page was found and what for, and that a site
// refused it, so the next brief learns from it and a report shows it.
func TestTheTrailKeepsHowAPageWasFound(t *testing.T) {
	t.Parallel()
	s, items := story()
	items[0].Links = []string{"https://wall.example/devnet-3-starts"}
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		if strings.Contains(user, "Page: https://news.example/devnet\n") {
			return `{"facts":[],"links":[{"n":1,"for":[1]}],"note":"the item"}`
		}
		return `{"facts":[],"links":[],"note":"x"}`
	}}
	run := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day },
		Read: func(_ context.Context, link string) (Page, error) {
			switch link {
			case "https://news.example/devnet":
				return Page{Text: "Devnet 3 starts on Monday morning.", Links: []string{"https://x.com/dev/status/7"}, Said: []string{"The client teams [said on Monday]"}}, nil
			case "https://wall.example/devnet-3-starts":
				return Page{}, fmt.Errorf("wall.example: %w, 403 Forbidden", sources.ErrRefused)
			}
			return Page{Text: "Devnet 3 starts on Monday, " + link}, nil
		}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	trail := map[string]store.Read{}
	for _, r := range res.Trail {
		trail[r.Link] = r
	}
	for link, want := range map[string]store.Lead{
		"https://news.example/devnet":          {Why: whyItem},
		"https://wall.example/devnet-3-starts": {Why: whyLinked, From: "https://news.example/devnet", Step: 1},
		"https://x.com/dev/status/7":           {From: "https://news.example/devnet", Said: "The client teams [said on Monday]", Step: 1, For: []int{1}},
	} {
		r, ok := trail[link]
		if !ok || r.Lead == nil {
			t.Errorf("%s: kept %+v, want how it was found", link, r)
			continue
		}
		got := *r.Lead
		if got.Link != "" || got.Why != want.Why || got.From != want.From || got.Said != want.Said || got.Step != want.Step || !slices.Equal(got.For, want.For) || r.Question == 0 || len(want.For) > 0 && r.Question != want.For[0] {
			t.Errorf("%s: kept %+v for question %d, want %+v for a question it serves", link, got, r.Question, want)
		}
		if r.Refused != strings.Contains(link, "wall") {
			t.Errorf("%s: refused %v", link, r.Refused)
		}
	}
}

// What a page is, is read off its address, more closely than its kind.
func TestTheFormOfAPage(t *testing.T) {
	t.Parallel()
	for link, want := range map[string]string{
		"https://github.com/ethereum/pm":                       formRepository,
		"https://github.com/ethereum/pm/issues/1":              formIssue,
		"https://github.com/ethereum/pm/blob/master/README.md": formFile,
		"https://x.com/VitalikButerin/status/1":                formPost,
		"https://x.com/VitalikButerin":                         formProfile,
		"https://x.com/i/lists/1":                              formProfile,
		"https://farcaster.xyz/dwr/0x12ab":                     formPost,
		"https://farcaster.xyz/dwr":                            formProfile,
		"https://defillama.com/protocol/aave":                  formThing,
		"https://defillama.com/dexs":                           formDashboard,
		"https://docs.lido.fi/contracts/exits":                 formDocs,
		"https://ethereum.org/developers/tutorials":            formDocs,
		"https://site.example":                                 formHome,
		"https://wire.example/tags/uniswap":                    formList,
		"https://wire.example/price/ethereum":                  formList,
		"https://site.example/about":                           formSite,
		"https://site.example/validators-may-exit-faster":      formArticle,
		"https://site.example/2026/12/exits":                   formArticle,
		"https://blog.example/exits":                           KindBlog,
		"https://ethresear.ch/t/faster-exits/123":              KindForum,
		"https://eips.ethereum.org/EIPS/eip-7002":              KindSpec,
		earlierScheme + "2026-12-10/a":                         KindBrief,
	} {
		if got := formOf(link); got != want {
			t.Errorf("%s is a %s, want a %s", link, got, want)
		}
	}
}
