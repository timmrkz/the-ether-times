package research

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// What a story is about is read from its headline, whatever way that is
// written, and a story whose headline names nothing has no subject.
func TestAStoryIsAboutTheNamesOfItsHeadline(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		headline, text string
		finding        bool
		want           []string
	}{
		{headline: "57.76%: Kleros to put half its work into AI from 2027",
			text: "The vote of the Kleros cooperative passed.", want: []string{"Kleros"}},
		// Names side by side are one name, and general ones none alone.
		{headline: "Ethereum Foundation Warning Spurs $118M Tornado Cash Outflow",
			text: "A warning sent users of Tornado Cash running. The Ethereum Foundation spoke of a flaw.",
			want: []string{"Tornado Cash", "Tornado", "Cash"}},
		// The first word is a name unless the items write it small.
		{headline: "Panoptic V2 hacked: $404,500 lost on Ethereum",
			text: "Lost to a flaw in its accounting.", finding: true, want: []string{"Panoptic V2", "Panoptic"}},
		{headline: "Suspected flaw found in the vaults of Morpho",
			text: "A suspected flaw in Morpho was found.", want: []string{"Morpho"}},
		{headline: "X Layer enters the top 10 of value secured by layer 2s",
			text: "The value secured by X Layer passed that of Ink.", finding: true, want: []string{"X Layer"}},
		// A small letter first, and capitals inside.
		{headline: "bopAMM up 289 % in a week", text: "Volume of bopAMM rose.", finding: true, want: []string{"bopAMM"}},
		{headline: "Sky\u2019s vault lost $2.66B", text: "The vault of Sky lost deposits.", want: []string{"Sky"}},
		// News of a thing with no name is about what it opens with.
		{headline: "Tokenized money market funds cross $3 billion in SEC-tracked data",
			text: "The tokenized money market funds grew. Such money market funds file with the SEC.",
			want: []string{"SEC", "money market", "market funds"}},
		// What a dashboard counts is counted of every chain.
		{headline: "Weekly transactions on Ink up 30 % in a week",
			text: "The weekly transactions on Ink rose. No other weekly transactions did.", finding: true, want: []string{"Ink"}},
		{headline: "UK stablecoin rules cap issuance", text: "The stablecoin rules of the UK are out.", want: nil},
		// A first word is a guess, so it is never the only name.
		{headline: "Paying the validators costs more than it brings", text: "The validators are paid more.", want: nil},
		{headline: "", text: "", want: nil},
	} {
		if got := subjectOf(c.headline, c.text, c.finding); !slices.Equal(got.names, c.want) || got.none() != (c.want == nil) {
			t.Errorf("%q is about %q, want %q", c.headline, got.names, c.want)
		}
	}
}

// about is a run on a story about Kleros over pages, the model finding
// one fact on every page it is given. It gives what the run found and
// the links the model was given.
func about(t *testing.T, s store.Story, items []store.Item, read pages, split func(string) string) (store.Research, []string) {
	t.Helper()
	return aboutLinks(t, s, items, read, split, 4)
}

// aboutLinks is about with the model picking the first links of every
// page.
func aboutLinks(t *testing.T, s store.Story, items []store.Item, read pages, split func(string) string, links int) (store.Research, []string) {
	t.Helper()
	var picked []string
	for n := range links {
		picked = append(picked, fmt.Sprintf(`{"n":%d,"for":[1]}`, n+1))
	}
	var given []string
	m := &model{narrow: keepAll, plan: noPlan, split: split, note: func(user string) string {
		_, rest, _ := strings.Cut(user, "\nPage: ")
		link, _, _ := strings.Cut(rest, "\n")
		given = append(given, link)
		_, text, _ := strings.Cut(user, "Text:\n")
		text, _, _ = strings.Cut(text, "\n")
		return `{"facts":[{"quote":"` + text + `","answers":[]}],"links":[` + strings.Join(picked, ",") + `],"note":"a page"}`
	}}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?", "Why this way?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	return res, given
}

func kleros() (store.Story, []store.Item) {
	it := store.Item{ID: "a", URL: "https://news.example/kleros", Title: "Kleros votes on its budget",
		Text: "The cooperative of Kleros voted to put half its work into AI."}
	return store.Story{ID: "s", Items: []string{"a"}, Headline: "Kleros to put half its work into AI"}, []store.Item{it}
}

// A page that names nothing the story is about is left out before the model
// reads it: none of its facts can reach a draft, and none of its links
// is followed. Research read 16 pages of other AI news for one story of
// Kleros, and its drafts told them.
func TestAPageAboutOtherNewsIsNeverNoted(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	read := pages{
		"https://news.example/kleros": {Text: "The cooperative of Kleros voted to put half its work into AI.",
			Links: []string{"https://news.example/coinbase", "https://news.example/court", "https://kleros.example/about", "https://news.example/title"}},
		"https://news.example/coinbase": {Title: "Coinbase bets on AI", Text: "Coinbase lets AI agents trade.", Links: []string{"https://news.example/more"}},
		"https://news.example/court":    {Text: "A juror of Kleros earns PNK for a ruling."},
		"https://kleros.example/about":  {Text: "We rule on disputes."},
		"https://news.example/title":    {Title: "What Kleros does", Text: "Jurors stake a token."},
	}
	res, given := about(t, s, items, read, nil)
	want := []string{"https://news.example/kleros", "https://news.example/court", "https://kleros.example/about", "https://news.example/title"}
	if slices.Sort(given); !slices.Equal(given, slices.Sorted(slices.Values(want))) {
		t.Errorf("the model read %q, want the pages that name Kleros in their text, link or title, %q", given, want)
	}
	if len(res.Facts) != 4 || slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return strings.Contains(f.Quote, "Coinbase") }) {
		t.Errorf("facts %+v, want one of each page about Kleros and none of Coinbase", res.Facts)
	}
	i := slices.IndexFunc(res.Trail, func(r store.Read) bool { return r.Link == "https://news.example/coinbase" })
	if i < 0 || !res.Trail[i].Other || res.Trail[i].Dead || res.Trail[i].Note == "" {
		t.Errorf("trail %+v, want the page on it, left out with why", res.Trail)
	}
	if slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == "https://news.example/more" }) {
		t.Error("a link of a page about other news was followed")
	}
}

// Pages left out as other news say nothing of the question they were
// read for, nor of their site: two dead pages close a question, and two
// turns that add nothing end a run.
func TestPagesOfOtherNewsCloseNoQuestion(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	read := pages{"https://news.example/kleros": {Text: "The cooperative of Kleros voted to put half its work into AI."}}
	first := read["https://news.example/kleros"]
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		first.Links = append(first.Links, "https://news.example/"+n)
		read["https://news.example/"+n] = Page{Text: "Coinbase lets agent " + n + " trade."}
	}
	first.Links = append(first.Links, "https://news.example/court")
	read["https://news.example/kleros"] = first
	read["https://news.example/court"] = Page{Text: "A juror of Kleros earns PNK for a ruling."}
	res, given := aboutLinks(t, s, items, read, nil, 9)
	if !slices.Contains(given, "https://news.example/court") {
		t.Errorf("the model read %q, want the page about Kleros after two turns of other news", given)
	}
	other := 0
	for _, r := range res.Trail {
		if r.Other {
			other++
		}
	}
	if other != 8 {
		t.Errorf("%d pages left out, want 8", other)
	}
	for _, q := range res.Questions {
		if q.Dead != 0 {
			t.Errorf("%q counts %d dead pages, want none", q.Text, q.Dead)
		}
	}
}

// A question of the note that names no subject says not what it is
// about, so the pages read for it are kept.
func TestANoteQuestionWithNoSubjectKeepsItsPages(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	st := newState(&store.Research{Questions: []store.Question{
		{ID: 1, Text: "How do others do it?", Note: true, State: store.QuestionOpen},
		{ID: 2, Text: "And before?", Note: true, State: store.QuestionAside},
		{ID: 3, Text: "Compared to what?", State: store.QuestionOpen},
	}}, s, items, []string{"Compared to what?"})
	page := Page{Text: "Coinbase lets AI agents trade."}
	for _, c := range []struct {
		asked []int
		want  bool
	}{{[]int{1}, true}, {[]int{2}, false}, {[]int{3}, false}, {nil, false}} {
		if got := st.aboutStory(store.Lead{Link: "https://news.example/coinbase", For: c.asked}, page); got != c.want {
			t.Errorf("a page read for %v is the story's: %v, want %v", c.asked, got, c.want)
		}
	}
	// So the archive may give one for that question.
	for _, l := range slices.Clone(st.res.Frontier) {
		st.drop(l.Link)
	}
	a := ArchiveFrom(slices.Values(briefs([]store.Item{{URL: "https://news.example/aragon", Title: "How others do it", Text: "Aragon settles disputes in a court."}})), nil)
	if n := st.search(a); n != 1 {
		t.Errorf("%d leads from the archive for the note's question, want 1", n)
	}
}

// What an item's own page cites at the source is read whatever it names,
// and what it links to at a news site is not, nor are the other rows of
// a finding's dashboard.
func TestWhatTheStorysPageCitesIsRead(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	finding := store.Item{ID: "f", Kind: "finding", URL: "https://defillama.com/protocol/kleros", Title: "Kleros up 30 %"}
	s.Items = append(s.Items, "f")
	st := newState(&store.Research{}, s, append(items, finding), nil)
	for _, c := range []struct {
		from, link string
		want       bool
	}{
		{"https://news.example/kleros", "https://github.com/court/contracts", true},
		{"https://news.example/kleros", "https://eips.ethereum.org/EIPS/eip-7702", true},
		{"https://news.example/kleros", "https://news.example/coinbase", false},
		{"https://news.example/other", "https://github.com/court/contracts", false},
		{"https://defillama.com/protocol/kleros", "https://defillama.com/protocol/aero", false},
	} {
		if got := st.aboutStory(store.Lead{Link: c.link, From: c.from}, Page{Text: "A contract."}); got != c.want {
			t.Errorf("%s linked from %s is the story's: %v, want %v", c.link, c.from, got, c.want)
		}
	}
	// What the dashboard's own numbers say behind a finding.
	st.given["https://api.defillama.com/overview/dexs"] = true
	if !st.aboutStory(store.Lead{Link: "https://api.defillama.com/overview/dexs"}, Page{Text: "Fees rose 141 %."}) {
		t.Error("the numbers behind the finding are other news")
	}
	// The story's own pages, whatever they say.
	if !st.aboutStory(store.Lead{Link: "https://news.example/kleros"}, Page{Text: "Sign in to read."}) {
		t.Error("the story's own page is other news")
	}
}

// What the story's items and its note link to is read whatever it
// names: a source rarely names the story told of it.
func TestAPageTheItemsOrTheNoteLinkIsAlwaysNoted(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	items[0].Links = []string{"https://forum.example/t/12"}
	s.Note = "See https://court.example/case"
	read := pages{
		"https://news.example/kleros": {Text: "The cooperative of Kleros voted to put half its work into AI."},
		"https://forum.example/t/12":  {Text: "The budget passed with 57.76 % of the votes."},
		"https://court.example/case":  {Text: "The case was closed."},
	}
	_, given := about(t, s, items, read, nil)
	for link := range read {
		if !slices.Contains(given, link) {
			t.Errorf("the model read %q, want %s", given, link)
		}
	}
}

// A note that asks about something else brings its pages in.
func TestWhatTheNoteAsksAboutIsTheStorysToo(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	s.Note = "How does Aragon do it?"
	read := pages{
		"https://news.example/kleros": {Text: "The cooperative of Kleros voted to put half its work into AI.",
			Links: []string{"https://news.example/aragon", "https://news.example/coinbase"}},
		"https://news.example/aragon":   {Text: "Aragon settles disputes in a court of its own."},
		"https://news.example/coinbase": {Text: "Coinbase lets AI agents trade."},
	}
	_, given := about(t, s, items, read, func(string) string {
		return `{"questions":[{"question":"How does Aragon do it?","subject":["Aragon"]}]}`
	})
	if !slices.Contains(given, "https://news.example/aragon") || slices.Contains(given, "https://news.example/coinbase") {
		t.Errorf("the model read %q, want Aragon's page and not Coinbase's", given)
	}
}

// Two of the names the items write often make a text the story's, the
// coin of a story whose headline names only who spoke of it. One does
// not.
func TestTwoNamesTheItemsWriteOftenAreTheStorysToo(t *testing.T) {
	t.Parallel()
	s := subjectOf("Depeg was no reserve failure, OCC chief tells senators",
		"The OCC spoke. The peg of USD1 broke. Reserves of USD1 are held by BitGo. Holders of USD1 asked BitGo. It said BitGo is whole.", false)
	for text, want := range map[string]bool{
		"USD1 fell to $0.94 while BitGo held its reserves.": true,
		"BitGo opens in Dubai.":                             false,
		"The OCC grants a charter.":                         true,
	} {
		if got := s.in(text); got != want {
			t.Errorf("%q names the story: %v, want %v", text, got, want)
		}
	}
}

// Research of a hack whose items name no chain asks where it happened,
// and only a fact that names a chain answers it. One whose items name it
// is not asked.
func TestResearchOfAHackAsksForItsChain(t *testing.T) {
	t.Parallel()
	hack := func(text, more string) store.Question {
		s := store.Story{ID: "s", Items: []string{"a"}, Headline: "Exploit drains Black Check"}
		items := []store.Item{{ID: "a", URL: "https://news.example/check", Title: "Exploit drains Black Check", Text: text, Links: []string{"https://github.com/check/contract"}}}
		m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
			_, page, _ := strings.Cut(user, "Text:\n")
			page, _, _ = strings.Cut(page, "\n")
			return `{"facts":[{"quote":"` + page + `","answers":[1]}],"links":[],"note":"a page"}`
		}}
		read := pages{"https://github.com/check/contract": {Text: more}}
		res, _, err := Run{Model: m.ask, Read: read.read}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Questions) == 0 {
			return store.Question{}
		}
		return res.Questions[0]
	}
	if q := hack("The attacker emptied the contract and its pool.", "The contract is live on Base since May."); q.Text != stories.HackQuestion || q.State != store.QuestionAnswered {
		t.Errorf("%+v, want the chain asked for and found in the repository", q)
	}
	if q := hack("The attacker emptied the contract and its pool.", "The contract has no administrator."); q.Text != stories.HackQuestion || q.State == store.QuestionAnswered {
		t.Errorf("%+v, want the chain asked for and not found", q)
	}
	if q := hack("The attacker emptied the contract on Ethereum and its pool.", "The contract has no administrator."); q.Text != "" {
		t.Errorf("%+v, want no question, the item names the chain", q)
	}
}

// A headline and an item are anyone's words: whatever they are, no name
// found in them is empty, which every page would hold.
func FuzzSubject(f *testing.F) {
	f.Add("57.76%: Kleros to put half its work into AI from 2027", "The vote of Kleros passed.", false)
	f.Add("bopAMM up 289 % in a week", "Volume of bopAMM rose.", true)
	f.Add("Sky\u2019s vault lost $2.66B", "\xff\u0130 -- \u2019", false)
	f.Fuzz(func(t *testing.T, headline, text string, finding bool) {
		s := subjectOf(headline, text, finding)
		if slices.Contains(s.names, "") || slices.Contains(s.beside, "") {
			t.Errorf("%q is about nothing named, %q beside %q", headline, s.names, s.beside)
		}
		s.in(text)
	})
}

// Research of news of tokenized assets, whose share no dashboard counts,
// asks where Ethereum stands, and only a fact that names Ethereum
// answers it: the pages on the tokenized stocks of 17 December 2026 told
// of BNB Chain, and the fact that Ethereum held the most stood in the
// story's own article, where nothing asked for it, issue 451. One
// retelling leaves the question open, so research looks for the count
// itself. News whose share is counted, and any other story, asks nothing
// more.
func TestResearchOfTokenizedAssetsAsksForEthereumsShare(t *testing.T) {
	t.Parallel()
	ask := func(share *store.Share, text string) []store.Question {
		s := store.Story{ID: "s", Items: []string{"a"}, Headline: "Tokenized stocks grow", Share: share}
		items := []store.Item{{ID: "a", URL: "https://news.example/stocks", Title: "Tokenized stocks grow", Text: text}}
		m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
			return `{"facts":[{"quote":"` + text + `","answers":[1]}],"links":[],"note":"a page"}`
		}}
		res, _, err := Run{Model: m.ask, Read: pages{}.read}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		return res.Questions
	}
	tokenized := &store.Share{Subject: "tokenized"}
	if qs := ask(tokenized, "Ethereum still holds the most tokenized assets at $18.8 billion."); len(qs) != 1 || qs[0].Text != stories.ShareQuestion(store.Story{Share: tokenized}) || !slices.Equal(qs[0].Answer, []int{1}) {
		t.Errorf("%+v, want Ethereum's share asked for and the fact kept for it", qs)
	}
	if qs := ask(tokenized, "BNB Chain leads the trading of tokenized stocks."); len(qs) != 1 || len(qs[0].Answer) != 0 {
		t.Errorf("%+v, want Ethereum's share asked for and no fact kept for it", qs)
	}
	for _, share := range []*store.Share{nil, {Subject: store.ShareStablecoins, Ethereum: 47, By: "DefiLlama"}} {
		if qs := ask(share, "Ethereum still holds the most tokenized assets."); len(qs) != 0 {
			t.Errorf("a story with the share %+v asks %+v", share, qs)
		}
	}
}
