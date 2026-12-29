package research

import (
	"context"
	"fmt"
	"math/rand/v2"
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
	})), nil)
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
	)), nil)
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
	})), nil)
	got := links(a.Search("Quicknode nodes", 2, func(p Page) bool { return p.Link == "https://a.example/1" }))
	if want := []string{"https://a.example/2", "https://a.example/3"}; !slices.Equal(got, want) {
		t.Errorf("found %v, want %v", got, want)
	}
	if got := (*Archive)(nil).Search("Quicknode", 2, nil); got != nil {
		t.Errorf("no archive found %v", links(got))
	}
}

// The stories earlier briefs ran are in the archive in the draft each
// ran in, with their research files, whether the brief went out or not:
// Tim's note on bopAMM of 19 December 2026 asked whether it is a prop
// AMM, and the line he wrote about prop AMMs the day before was in a
// brief Kit refused, so research could not reach it. The same story told
// the day before, a data finding whose ID stays the same, is given too,
// since it is what readers were told. A story the brief did not run is
// not in it.
func TestTheArchiveHoldsTheStoriesEarlierBriefsRan(t *testing.T) {
	t.Parallel()
	s, items := story()
	unsent := store.Brief{ID: "2026-12-18", Order: []string{"g", s.ID}, Stories: []store.Story{
		{ID: "g", Picked: 0, Drafts: []store.Draft{{Headline: "Goliath goes live",
			Blurb: "Prop AMMs quote their own prices onchain, moving price discovery to Ethereum."}}},
		{ID: s.ID, Picked: 0, Drafts: []store.Draft{{Headline: "Devnet 2 starts", Blurb: "Prop AMMs are tested on devnet 2."}}},
		{ID: "out", Picked: 0, Drafts: []store.Draft{{Headline: "Prop AMMs everywhere", Blurb: "Not run."}}},
	}}
	a := ArchiveFrom(slices.Values([]store.Brief{unsent}), EarlierFrom(slices.Values([]store.Brief{unsent})))
	if a.Len() != 2 {
		t.Fatalf("%d pages, want the two stories the brief ran", a.Len())
	}
	s.Note = "Is it a prop AMM?"
	res := store.Research{}
	st := newState(&res, s, items, nil, nil)
	st.setNote(s.Note, []noteQuestion{{Question: s.Note}})
	st.search(a)
	for _, want := range []string{"brief:2026-12-18/g", "brief:2026-12-18/" + s.ID} {
		if !st.onFrontier(want) {
			t.Errorf("frontier %+v, want %s", res.Frontier, want)
		}
	}
	if p := st.items["brief:2026-12-18/g"]; !strings.Contains(p.Text, "price discovery") {
		t.Errorf("page %+v, want the words the brief ran", p)
	}
}

// A number the app read off a dashboard keeps whose it is and of which days on
// every way into a fact: from the story's own finding, one of an earlier brief,
// and an earlier story, by its own finding or by what research found for it.
// BlackRock BUIDL's fees of the month before were told as Invesco USTB's, 29
// December 2026.
func TestANumberKeepsItsPartsOnEveryWayIntoAFact(t *testing.T) {
	t.Parallel()
	const quote, plain = "Omega Trust in the 30 days before: $1.28 million, 11th.", "The devnet fund climbed."
	n := store.Number{Of: "Omega Trust", What: "fees on Ethereum", Much: "$1.28 million", To: day, Days: 30}
	finding := store.Item{ID: "f", Kind: "finding", URL: "https://defillama.example/fees", Title: "Omega Trust climbs", Text: quote + " " + plain, Numbers: []store.Number{n}}
	ran := func(st store.Story, items ...store.Item) store.Brief {
		st.ID, st.Headline = "g", "Omega Trust climbs"
		return store.Brief{ID: "2026-12-18", Order: []string{"g"}, Items: items, Stories: []store.Story{st}}
	}
	drafts := []store.Draft{{Headline: "Omega Trust climbs", Blurb: quote + " " + plain}}
	found := &store.Research{Facts: []store.Fact{{ID: 1, Quote: quote, Page: "https://news.example/omega", Numbers: []store.Number{n}}}}
	for name, c := range map[string]struct {
		own   bool
		brief store.Brief
		link  string
	}{
		"its own finding":                    {own: true, link: finding.URL},
		"a finding of an earlier brief":      {brief: ran(store.Story{}, finding), link: finding.URL},
		"a fact of an earlier brief":         {brief: ran(store.Story{Research: found}), link: "https://news.example/omega"},
		"an earlier story of a finding":      {brief: ran(store.Story{Items: []string{"f"}, Drafts: drafts}, store.Item{ID: "f", Numbers: finding.Numbers}), link: "brief:2026-12-18/g"},
		"an earlier story research read for": {brief: ran(store.Story{Drafts: []store.Draft{{Headline: "Omega Trust climbs", Blurb: plain}}, Research: found}), link: "brief:2026-12-18/g"},
	} {
		s, items := story()
		s.Note = "Did Omega Trust climb on the devnet?"
		if c.own {
			s.Items, items = append(s.Items, "f"), append(items, finding)
		}
		m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
			if strings.Contains(user, "Page: "+c.link+"\n") {
				return `{"facts":[{"quote":"` + quote + `","answers":[1]},{"quote":"` + plain + `","answers":[1]}],"links":[],"note":"told before"}`
			}
			return `{"facts":[],"links":[],"note":"nothing"}`
		}}
		briefs := slices.Values([]store.Brief{c.brief})
		run := Run{Model: m.ask, Read: pages{}.read, Archive: ArchiveFrom(briefs, EarlierFrom(briefs)), Now: func() time.Time { return day }}
		res, _, err := run.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		with := 0
		for _, f := range res.Facts {
			want := []store.Number(nil)
			if strings.Contains(f.Quote, "$1.28 million") {
				want, with = []store.Number{n}, with+1
			}
			if !slices.Equal(f.Numbers, want) {
				t.Errorf("%s: the fact %q has %+v, want %+v", name, f.Quote, f.Numbers, want)
			}
		}
		if with != 1 {
			t.Errorf("%s: %d facts of %+v tell the number, want 1", name, with, res.Facts)
		}
	}
}

// The brief being worked on gives the archive its items but never its
// stories: their drafts are the model's, not yet read by Tim, and a fact
// from one would read as what readers were told already.
func TestTheOpenBriefGivesNoStories(t *testing.T) {
	t.Parallel()
	open := store.Brief{ID: "2026-12-20", Order: []string{"g"}, Stories: []store.Story{
		{ID: "g", Picked: 0, Drafts: []store.Draft{{Headline: "Goliath goes live", Blurb: "Prop AMMs quote their own prices."}}},
	}, Items: []store.Item{{URL: "https://goliath.example/launch", Title: "Goliath launches", Text: "Goliath is live."}}}
	a := ArchiveFrom(slices.Values([]store.Brief{open}), nil)
	if got := links(a.Search("Goliath prop AMM", 5, nil)); !slices.Equal(got, []string{"https://goliath.example/launch"}) {
		t.Errorf("found %v, want the open brief's item and none of its stories", got)
	}
}

// A question of the user's note is answered from a page of another
// brief that no link of the story leads to. The story's own items are
// read first and never given by the archive.
func TestResearchAnswersTheNoteFromTheArchive(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Note = "Which providers run Ethereum nodes for others?"
	archive := ArchiveFrom(slices.Values(briefs(
		items,
		[]store.Item{{URL: "https://nodes.example/quicknode", Title: "Quicknode runs Ethereum nodes",
			Text: "Quicknode, Alchemy and Infura run Ethereum nodes for teams that do not run their own."}},
	)), nil)
	var read []string
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		page := strings.SplitN(strings.SplitN(user, "Page: ", 2)[1], "\n", 2)[0]
		read = append(read, page)
		switch page {
		case "https://news.example/devnet":
			return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[2]}],"links":[],"note":"the item"}`
		case "https://nodes.example/quicknode":
			return `{"facts":[{"quote":"Quicknode, Alchemy and Infura run Ethereum nodes","answers":[1]}],"links":[],"note":"a provider's page"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	var turns []Turn
	run := Run{Model: m.ask, Read: pages{}.read, Archive: archive, Now: func() time.Time { return day },
		Questions: []string{"What exactly happened?"}, Told: func(t Turn) { turns = append(turns, t) }}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://news.example/devnet", "https://nodes.example/quicknode"}; !slices.Equal(read, want) {
		t.Errorf("read %v, want the story's item first and once, then the archive's page", read)
	}
	if !slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return f.Page == "https://nodes.example/quicknode" }) {
		t.Errorf("facts %+v, want the one the archive's page states", res.Facts)
	}
	if len(turns) < 2 || turns[0].Archive != 1 || turns[1].Archive != 0 {
		t.Errorf("turns %+v, want the archive's one lead counted in the first turn and in no other", turns)
	}
}

// A question the model asks in a later turn is searched before the turn
// ends, so the archive's page is read for it rather than the question
// closed as not found for want of a lead.
func TestAQuestionAskedLateIsSearchedBeforeItIsClosed(t *testing.T) {
	t.Parallel()
	s, items := story()
	read := pages{}
	items[0].Links = nil
	for i := range 5 {
		link := fmt.Sprintf("https://site%d.example/p", i)
		read[link] = Page{Text: fmt.Sprintf("page %d says nothing of use", i)}
		items[0].Links = append(items[0].Links, link)
	}
	archive := ArchiveFrom(slices.Values(briefs([]store.Item{{URL: "https://nodes.example/quicknode", Title: "Quicknode adds a service",
		Text: "Quicknode and Alchemy run Ethereum nodes for teams."}})), nil)
	plans := 0
	m := &model{narrow: keepAll, plan: func(string) string {
		plans++
		if plans == 2 {
			return `{"open":[],"own":[{"text":"Which providers run nodes for the client teams?","serves":1,"from":1,"guess":"Quicknode and Alchemy","links":[]}]}`
		}
		return `{"open":[],"own":[]}`
	}, note: func(user string) string {
		switch {
		case strings.Contains(user, "Page: https://news.example/devnet"):
			return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[1]}],"links":[],"note":"the item"}`
		case strings.Contains(user, "Page: https://nodes.example/quicknode"):
			return `{"facts":[{"quote":"Quicknode and Alchemy run Ethereum nodes","answers":[6]}],"links":[],"note":"a provider"}`
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	run := Run{Model: m.ask, Read: read.read, Archive: archive, Now: func() time.Time { return day },
		Questions: []string{"What exactly happened?", "Compared to what?", "Why this way?", "For whom?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Own })
	if i < 0 || res.Questions[i].ID != 6 {
		t.Fatalf("questions %+v, want the model's own as question 6, after the one for the story's reason", res.Questions)
	}
	if q := res.Questions[i]; len(q.Answer) != 1 || !slices.ContainsFunc(res.Facts, func(f store.Fact) bool {
		return f.ID == q.Answer[0] && f.Page == "https://nodes.example/quicknode"
	}) {
		t.Errorf("the late question %+v, facts %+v, want the archive's page read for it", q, res.Facts)
	}
}

// The questions of Settings name nothing of their own, so they share one
// search in the headline's words, and a question is searched once a run:
// asked again, the archive gives nothing more.
func TestSettingsQuestionsSearchByTheHeadlineOnceARun(t *testing.T) {
	t.Parallel()
	s, items := story()
	a := ArchiveFrom(slices.Values(briefs([]store.Item{
		{URL: "https://other.example/1", Title: "Devnet 3 starts in Berlin"},
		{URL: "https://other.example/2", Title: "Devnet 3 starts, teams say"},
		{URL: "https://other.example/3", Title: "Devnet 3 starts late"},
		{URL: "https://other.example/4", Title: "Validators exit"},
	})), nil)
	res := store.Research{}
	st := newState(&res, s, items, []string{"What exactly happened?", "Compared to what?"}, nil)
	if n := st.search(a); n != 2 {
		t.Fatalf("%d leads, want the best 2 for the headline", n)
	}
	for _, l := range res.Frontier {
		if l.Why == FromArchive && !slices.Equal(l.For, []int{1, 2}) {
			t.Errorf("lead %+v, want it for both questions of Settings", l)
		}
	}
	st.drop("https://other.example/1")
	st.drop("https://other.example/2")
	if n := st.search(a); n != 0 {
		t.Errorf("searched again in the same run, %d more leads", n)
	}
}

// A question of the model's own is searched with its guess, which
// names what the question only asks about.
func TestAnOwnQuestionIsSearchedWithItsGuess(t *testing.T) {
	t.Parallel()
	s, items := story()
	a := ArchiveFrom(slices.Values(briefs([]store.Item{{URL: "https://nodes.example/quicknode", Title: "Quicknode adds a service"}})), nil)
	for _, c := range []struct {
		guess string
		want  int
	}{{"", 0}, {"Quicknode", 1}} {
		res := store.Research{Questions: []store.Question{{ID: 1, Text: "Who gains customers?", Own: true, Guess: c.guess, State: store.QuestionOpen}}}
		st := newState(&res, s, items, nil, nil)
		if n := st.search(a); n != c.want {
			t.Errorf("guess %q: %d leads, want %d", c.guess, n, c.want)
		}
	}
}

// The archive gives a page only when it names what the story is about,
// an item as an earlier brief's story, and the next best that does takes
// its place. Of the 141 pages it gave the stories researched from 18 to 21
// December 2026, 68 named nothing of them: Fraxtal's read four briefs on
// Convex, Derive, Goliath and bopAMM, issue 396.
func TestTheArchiveGivesOnlyPagesAboutTheStory(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "a", Items: []string{"i"}, Headline: "Weekly transactions on Fraxtal up 124 % in 30 days"}
	items := []store.Item{{ID: "i", URL: "https://defillama.com/chain/fraxtal", Kind: "finding", Text: "The weekly transactions on Fraxtal rose 124 % in 30 days."}}
	a := ArchiveFrom(slices.Values(briefs([]store.Item{
		{URL: "https://other.example/base", Title: "Weekly transactions on Base up 30 % in 30 days"},
		{URL: "https://other.example/fraxtal", Title: "Frax moves its treasury to Fraxtal and rebuilds its bridge there"},
	})), []Earlier{{Brief: "2026-12-16", Story: "b", Headline: "Convex revenue up 48 % in 30 days", Blurb: "Weekly revenue of Convex is up 48 % in 30 days."}})
	res := store.Research{}
	st := newState(&res, s, items, []string{"What exactly happened?"}, nil)
	st.drop("https://defillama.com/chain/fraxtal")
	if n := st.search(a); n != 1 || !st.onFrontier("https://other.example/fraxtal") {
		t.Errorf("%d leads, %+v, want only the page that names Fraxtal", n, res.Frontier)
	}
}

// The archive takes its turn beside the links: a question of Settings one is
// still for is searched too, one of the story is left to askArchive, whose
// model picks among the pages, until no link is left for it, and what the app has on the news is read in the first
// turn, beside the story's items and before a link that says little of it.
// Until 25 December 2026 it was asked once no link was left, though a page
// of it paid off about twice as often as a link followed.
func TestWhatTheArchiveHasIsReadBesideTheLinks(t *testing.T) {
	t.Parallel()
	s, items := story()
	a := ArchiveFrom(slices.Values(briefs([]store.Item{{URL: "https://other.example/1", Title: "Devnet 3 starts in Berlin"}})), nil)
	res := store.Research{}
	st := newState(&res, s, items, []string{"What exactly happened?"}, nil)
	st.forLead("https://github.com/ethereum/pm/issues/1", 1)
	if n := st.search(a); n != 1 {
		t.Fatalf("%d leads from the archive for a question a link is still for, want its one", n)
	}
	own := store.Research{Questions: []store.Question{{ID: 1, Text: "Who runs devnet 3 in Berlin?", Own: true, State: store.QuestionOpen}}}
	st = newState(&own, s, items, nil, nil)
	st.forLead("https://github.com/ethereum/pm/issues/1", 1)
	if n := st.search(a); n != 0 {
		t.Errorf("%d leads for a question of the story a link is still for, want it left to askArchive", n)
	}
	st.drop("https://github.com/ethereum/pm/issues/1")
	if n := st.search(a); n != 1 {
		t.Errorf("%d leads for it once no link is left, want the archive's one", n)
	}

	items[0].Links = []string{"https://site.example/a-wallet-for-everyone", "https://site.example/about-us-and-more", "https://site.example/how-to-buy-coins", "https://site.example/our-privacy-rules"}
	run := Run{Model: (&model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` }}).ask, Archive: a,
		Questions: []string{"What exactly happened?"}, Read: func(_ context.Context, link string) (Page, error) {
			return Page{Text: "Devnet 3, " + link}, nil
		}}
	first := Turn{}
	run.Told = func(t Turn) {
		if t.Turn == 1 {
			first = t
		}
	}
	got, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	var read []string
	for _, r := range got.Trail {
		read = append(read, r.Link)
	}
	if want := []string{clean(items[0].URL), "https://other.example/1"}; len(read) < 2 || !slices.Equal(read[:2], want) || first.Archive != 1 {
		t.Errorf("read %q, %d leads of the archive in the first turn, want %q first", read, first.Archive, want)
	}
}

// A lead from the archive is for an open question, so it stays when the
// frontier is full and the leads pick would read last go.
func TestAnArchiveLeadStaysOnAFullFrontier(t *testing.T) {
	t.Parallel()
	s, items := story()
	items[0].Links = nil
	for i := range maxFrontier + 20 {
		items[0].Links = append(items[0].Links, fmt.Sprintf("https://site%d.example/p", i))
	}
	a := ArchiveFrom(slices.Values(briefs([]store.Item{{URL: "https://other.example/1", Title: "Devnet 3 starts in Berlin"}})), nil)
	res := store.Research{}
	st := newState(&res, s, items, []string{"What exactly happened?"}, nil)
	if n := st.search(a); n != 1 || !st.onFrontier("https://other.example/1") || len(res.Frontier) != maxFrontier {
		t.Errorf("%d leads, on the frontier %v, frontier of %d, want the archive's lead kept on a full frontier",
			n, st.onFrontier("https://other.example/1"), len(res.Frontier))
	}
	if !st.onFrontier("https://news.example/devnet") {
		t.Error("the story's own item was cut")
	}
}

// sixtyDays is the archive at its largest: 60 days of about 250 items,
// each a title and about 90 words of text, the words drawn as news uses
// them, a few often and most rarely, from 30,000.
func sixtyDays() []store.Brief {
	r := rand.New(rand.NewPCG(1, 2))
	zipf := rand.NewZipf(r, 1.1, 1, 30_000-1)
	word := func() string { return fmt.Sprintf("w%d", zipf.Uint64()) }
	var out []store.Brief
	for d := range 60 {
		var items []store.Item
		for i := range 250 {
			var title, text []string
			for range 8 {
				title = append(title, word())
			}
			for range 90 {
				text = append(text, word())
			}
			items = append(items, store.Item{URL: fmt.Sprintf("https://site%d.example/%d/%d", i%40, d, i),
				Title: strings.Join(title, " "), Text: strings.Join(text, " ")})
		}
		out = append(out, store.Brief{Items: items})
	}
	return out
}

// thirtyBriefs is the earlier stories at their most: EarlierBriefs
// briefs of 12 stories, each a headline, a blurb of 70 words and a
// research file of 1,200 words, the most a file holds, drawn as
// sixtyDays draws its words.
func thirtyBriefs() []Earlier {
	r := rand.New(rand.NewPCG(3, 4))
	zipf := rand.NewZipf(r, 1.1, 1, 30_000-1)
	words := func(n int) string {
		w := make([]string, n)
		for i := range w {
			w[i] = fmt.Sprintf("w%d", zipf.Uint64())
		}
		return strings.Join(w, " ")
	}
	var out []Earlier
	for d := range EarlierBriefs {
		for i := range 12 {
			out = append(out, Earlier{Brief: fmt.Sprintf("b%d", d), Story: fmt.Sprintf("s%d", i),
				Headline: words(6), Blurb: words(70), File: words(maxWords)})
		}
	}
	return out
}

// Building the archive of 15,000 items and the earlier briefs' 360
// stories, once a research run.
func BenchmarkArchiveFrom(b *testing.B) {
	all, earlier := sixtyDays(), thirtyBriefs()
	for b.Loop() {
		ArchiveFrom(slices.Values(all), earlier)
	}
}

// One question searched in it, as each open question is once a run.
func BenchmarkArchiveSearch(b *testing.B) {
	a := ArchiveFrom(slices.Values(sixtyDays()), thirtyBriefs())
	for b.Loop() {
		a.Search("Which w12 w311 gain from w4? w2051 and w980 w17 w26 w5003", 2, nil)
	}
}
