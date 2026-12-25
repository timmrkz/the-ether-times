package research

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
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
	_, _, l, err := sh.For(s, brief)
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
// left alone until those are 20 briefs old, whatever leads to it: 34 of the
// 36 asked again until 24 December 2026 failed again. One page of it read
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
	for d := range store.ProbationBriefs + 2 {
		at := day.AddDate(0, 0, d)
		b := store.Brief{ID: at.Format("2006-01-02")}
		var trail []store.Read
		switch d {
		case 0:
			trail = []store.Read{refused("https://wall.example/1", at), refused("https://wall.example/2", at.Add(time.Minute)),
				old("https://older.example/1", at), old("https://older.example/2", at.Add(time.Minute)),
				refused("https://moody.example/1", at), {Link: "https://moody.example/2", At: at.Add(time.Minute), Facts: 1}, refused("https://moody.example/3", at.Add(2*time.Minute)),
				{Link: "https://gone.example/1", At: at, Failed: "the site has no such page"}, {Link: "https://gone.example/2", At: at, Failed: "the site has no such page"},
				refused("https://queued.example/1", at)}
		case 1:
			trail = []store.Read{refused("https://queued.example/1", day)}
		}
		b.Stories = []store.Story{{ID: "s", Research: &store.Research{Trail: trail}}}
		bs = append(bs, b)
	}
	var sh Shelf
	s := shelfOf(bs...)
	want := []string{"older.example", "wall.example"}
	// The brief researched teaches it too, and the 20 after it.
	for _, at := range []int{0, 1, store.ProbationBriefs} {
		if l := learnedFrom(t, &sh, s, bs[at].ID); !slices.Equal(l.Left, want) {
			t.Errorf("%d briefs on it leaves %v alone, want %v", at, l.Left, want)
		}
	}
	if l := learnedFrom(t, &sh, s, bs[store.ProbationBriefs+1].ID); len(l.Left) != 0 {
		t.Errorf("with the refusals over 20 briefs old it leaves %v alone, want none", l.Left)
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

// meaningOf is an embedding model that gives a text the point of the first
// of near it holds, close to the news, and any other one far from it. It
// keeps what it was asked.
func meaningOf(asked *[][]string, near ...string) stories.Embed {
	return func(_ context.Context, texts []string) ([][]float32, error) {
		*asked = append(*asked, slices.Clone(texts))
		out := make([][]float32, len(texts))
		for i, text := range texts {
			out[i] = []float32{0.3, 0.95}
			if strings.HasPrefix(text, stories.PagesOn("")) || slices.ContainsFunc(near, func(n string) bool { return strings.Contains(text, n) }) {
				out[i] = []float32{1, 0}
			}
		}
		return out, nil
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
	kept := "https://kept.example/9"
	items := []store.Item{{ID: "a", URL: "https://news.example/devnet", Title: "Gas limit rises", Links: []string{repo, about}}}
	s := store.Story{Headline: "Ethereum doubles its gas limit"}
	var asked [][]string
	embed := meaningOf(&asked, "why the gas limit", "agreed to double", "Gas limit")
	st := newState(&store.Research{}, s, items, nil, nil)
	st.lead(store.Lead{Link: post, Step: 1, Said: "The developers [agreed to double it]"})
	st.lead(store.Lead{Link: other, Step: 1, Said: "Follow us [here]"})
	st.lookUp(ArchiveFrom(slices.Values(briefs([]store.Item{{URL: kept, Title: "Gas limit of Ethereum doubles"}})), nil), s.Headline, nil)
	st.drop("https://news.example/devnet")
	n, err := st.compare(context.Background(), embed)
	if err != nil || n != 5 {
		t.Fatalf("compared %d leads, %v, want the 5 links", n, err)
	}
	var got []string
	for _, l := range st.ranked(nil)[:3] {
		got = append(got, l.Link)
	}
	slices.Sort(got)
	if want := []string{kept, about, post}; !slices.Equal(got, want) {
		t.Errorf("read first %q, want what tells of the gas limit, %q", got, want)
	}
	if want := []string{stories.PagesOn(s.Headline), "github.com some tool for wallets", "site.example why the gas limit rises", "x.com dev status 1 The developers [agreed to double it]", "x.com dev status 2 Follow us [here]", "kept.example 9 Gas limit of Ethereum doubles"}; !slices.Equal(asked[0], want) {
		t.Errorf("asked about %q, want %q", asked[0], want)
	}
	// What was compared is not asked about again, only what came since.
	if n, _ := st.compare(context.Background(), embed); n != 0 || len(asked) != 1 {
		t.Errorf("asked again about %d leads", n)
	}
	st.lead(store.Lead{Link: "https://new.example/wallets-change-their-fees", Step: 1, Said: "left out, the address says it"})
	if n, _ := st.compare(context.Background(), embed); n != 1 || asked[1][1] != "new.example wallets change their fees" {
		t.Errorf("asked about %d leads, %q, want the new one by its address", n, asked[1:])
	}
}

// Without the embedding model, or once it fails, the words a link shares
// with the headline say how close it is, and research goes on.
func TestWithoutTheEmbeddingModelTheWordsSayHowCloseALinkIs(t *testing.T) {
	t.Parallel()
	about, repo := "https://site.example/why-the-gas-limit-of-ethereum-rises", "https://github.com/some/tool-for-wallets"
	s := store.Story{ID: "s", Headline: "Ethereum doubles its gas limit", Items: []string{"a"}}
	items := []store.Item{{ID: "a", URL: "https://news.example/a", Title: "Ethereum doubles its gas limit", Links: []string{repo, about}}}
	run := Run{Model: (&model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` }}).ask,
		Read: func(_ context.Context, link string) (Page, error) {
			return Page{Link: link, Text: "Ethereum's gas limit, " + link}, nil
		},
		Embed: func(context.Context, []string) ([][]float32, error) { return nil, errors.New("the model is gone") }}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	var read []string
	for _, r := range res.Trail {
		read = append(read, r.Link)
	}
	if want := []string{"https://news.example/a", about}; len(read) < 2 || !slices.Equal(read[:2], want) {
		t.Errorf("read %q, want the item and then the page on the gas limit", read)
	}
	if c.Compared != 0 || c.CompareFailed == 0 {
		t.Errorf("compared %d, failed %d, want the failure counted", c.Compared, c.CompareFailed)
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
				return Page{Text: "Devnet 3 starts.", Links: []string{"https://x.com/dev/status/7"}, Said: []string{"The client teams [said on Monday]"}}, nil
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
