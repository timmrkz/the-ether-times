package stories

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A story grows after its research. Every item is drafted from in its own words,
// dated, and one told beside another's news never is.
func TestAnItemTheResearchNeverMetIsDraftedFrom(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	items := map[string]store.Item{
		"read":  {ID: "read", URL: "https://www.news.example/read/?utm_source=x", At: day, Kind: "article", Text: "The operator leaves the pool."},
		"other": {ID: "other", URL: "https://news.example/other", At: day, Kind: "article", Text: "A bridge opened elsewhere."},
		"late":  {ID: "late", At: day.Add(24 * time.Hour), Kind: "post", Text: "1,200 validators are out."},
	}
	s := store.Story{ID: "s", Items: []string{"read", "other", "late"}, Beside: []string{"other"},
		Research: &store.Research{Facts: []store.Fact{{ID: 1, Says: "The operator is leaving", Page: "https://news.example/read", Kind: "news"}}}}
	for _, note := range []string{"", "Say how many."} {
		got := DraftAsk(s, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, note, nil)
		for text, want := range map[string]bool{"The operator leaves the pool.": true, "a post of 27 December 2026: 1,200 validators are out.": true, "A bridge opened elsewhere.": false, "The operator is leaving": false} {
			if strings.Contains(got.User, text) != want {
				t.Errorf("with the note %q the drafts read %q %v, want %v", note, text, !want, want)
			}
		}
		// A number only such an item has is one a source states.
		if marks := got.unstated(store.Draft{Headline: "Validators leave", Blurb: "1,200 validators are out."}); marks != "" {
			t.Errorf("%q is marked, though an item says it", marks)
		}
	}
}

// A story of the brief whose items new to its research are three at least and
// as many as the ones it came across has moved on.
func TestAStoryOutgrowsItsResearch(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{}
	var ids []string
	for i := range 7 {
		id := fmt.Sprint("i", i)
		ids = append(ids, id)
		items[id] = store.Item{ID: id, URL: "https://news.example/" + id, Kind: "article", Text: "News."}
	}
	base := func(n int) store.Story {
		return store.Story{ID: "s", Items: ids[:n], State: store.StateBrief, Drafts: []store.Draft{{Headline: "h", Blurb: "b"}}, Research: &store.Research{
			Facts:    []store.Fact{{ID: 1, Says: "It happened", Page: "https://news.example/i0", Kind: "news"}},
			Trail:    []store.Read{{Link: "https://news.example/i0"}, {Link: "https://news.example/i1"}},
			Frontier: []store.Lead{{Link: "https://news.example/i2"}}}}
	}
	for name, c := range map[string]struct {
		items  int
		change func(s *store.Story)
		want   bool
	}{
		"three new beside three met": {6, nil, true},
		"two new":                    {5, nil, false},
		"more met than new": {6, func(s *store.Story) {
			s.Research.Frontier = append(s.Research.Frontier, store.Lead{Link: "https://news.example/i3"})
		}, false},
		"two new, none met":          {2, func(s *store.Story) { s.Research.Trail, s.Research.Frontier = nil, nil }, false},
		"one new tells other news":   {6, func(s *store.Story) { s.Beside = []string{"i5"} }, false},
		"out of the brief":           {7, func(s *store.Story) { s.State = store.StateQueued }, false},
		"done":                       {7, func(s *store.Story) { s.Done = true }, false},
		"typed into":                 {7, func(s *store.Story) { s.HandEdit = &store.Draft{Headline: "Mine"} }, false},
		"typed into on another card": {7, func(s *store.Story) { s.Edits = []store.Edit{{Of: 0, Draft: store.Draft{Headline: "Mine"}}} }, false},
		"another draft picked":       {7, func(s *store.Story) { s.Drafts, s.Picked = append(s.Drafts, store.Draft{Headline: "i"}), 1 }, false},
		"no drafts yet":              {7, func(s *store.Story) { s.Drafts = nil }, false},
		"no fact found":              {7, func(s *store.Story) { s.Research.Facts = nil }, false},
		"never researched":           {7, func(s *store.Story) { s.Research = nil }, false},
	} {
		s := base(c.items)
		if c.change != nil {
			c.change(&s)
		}
		got := Outgrown(&s, func(id string) *store.Item {
			it, ok := items[id]
			if !ok {
				return nil
			}
			return &it
		})
		if got != c.want {
			t.Errorf("%s: outgrown %v, want %v", name, got, c.want)
		}
	}
}

// Research saved before its facts were kept free of fact ids is read without
// them: the facts are listed with no numbers, so "[2, 8]" points
// to nothing and the drafts copied it as footnotes, report of 16 December 2026.
func TestTheResearchFileHasNoFactIDs(t *testing.T) {
	t.Parallel()
	file := ResearchFile(&store.Research{
		Facts: []store.Fact{{ID: 6, Says: "$157,000 was stolen (15)", Quote: "about $157,000 stolen (2)", Page: "https://defillama.com/hacks", Kind: "dashboard"}},
	})
	for _, want := range []string{
		"- (dashboard) $157,000 was stolen\n",
		// A quote is the page's own words, never changed.
		`The page: "about $157,000 stolen (2)"`,
	} {
		if !strings.Contains(file, want) {
			t.Errorf("file %q, want %q in it", file, want)
		}
	}
}

// A fact noted since 20 December 2026 is only the page's own words, as
// the user chose on 19 December 2026: the draft reads them as a quote.
func TestAFactOfOnlyThePagesWordsIsDraftedAsAQuote(t *testing.T) {
	t.Parallel()
	file := ResearchFile(&store.Research{Facts: []store.Fact{{ID: 1, Quote: "about $157,000 stolen", Page: "https://defillama.com/hacks", Kind: "dashboard"}}})
	if want := "- (dashboard) \"about $157,000 stolen\"\n"; !strings.Contains(file, want) {
		t.Errorf("file %q, want %q in it", file, want)
	}
	if strings.Contains(file, "The page:") {
		t.Errorf("file %q tells the quote twice", file)
	}
}

// A data story is drafted and checked from all its findings, each with
// the day of its numbers, those of the place its headline names first,
// each the one that stands out most first, and from no core and no fact of
// research, whose pages it is given instead. Which change tells the story is the model's to choose, as Tim
// asked on 19 December 2026. Weighted Pool AMM's research had the whole
// chain's fall of 48 % as its core, and 3 of its 4 drafts led with
// Uniswap, Frax or the chain, report of 18 December 2026, issue 264. Its
// story held Hook-based AMM's finding of the same day too.
func TestADataStoryIsDraftedFromAllItsFindings(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 18, 21, 0, 0, 0, time.UTC)
	const told = "Weighted Pool AMM up 235 % in a week in DEX volume on Ethereum"
	const place = "dexs-kinds//Weighted Pool AMM"
	items := map[string]store.Item{
		"h":   {ID: "h", Kind: "finding", Place: "dexs-kinds//Hook-based AMM", Stands: 4, URL: "https://defillama.com/dexs/chain/ethereum", At: day.Add(time.Hour), Title: "Hook-based AMM passes CLMM to lead DEX volume on Ethereum", Text: "Hook-based AMM: $2.9 billion over the last week, -53 %."},
		"w":   {ID: "w", Kind: "finding", Place: place, Stands: 3, URL: "https://defillama.com/dexs/chain/ethereum", At: day.AddDate(0, 0, -1), Title: told, Text: "Weighted Pool AMM: $9.18 million over the last week, +235 %."},
		"new": {ID: "new", Kind: "finding", Place: place, Stands: 1, URL: "https://defillama.com/dexs/chain/ethereum", At: day, Title: "Weighted Pool AMM up 40 % in a week in DEX volume on Ethereum", Text: "Weighted Pool AMM: $3.1 million over the last week, +40 %."},
	}
	research := &store.Research{Core: "Ethereum's DEX volume dropped nearly 48 % in a week.", Facts: []store.Fact{
		{ID: 6, Says: "Uniswap was a top loser with a 55.46 % decrease in 7d volume.", Page: "https://defillama.com/dexs/chain/ethereum", Kind: "dashboard"},
	}}
	s := store.Story{ID: "d", Items: []string{"new", "h", "w"}, Headline: told, Research: research}
	inOrder := func(a Ask) bool {
		at := -1
		for _, want := range []string{
			"1. defillama.com, a finding of 17 December 2026: ", "+235 %",
			"2. defillama.com, a finding of 18 December 2026: ", "+40 %",
			"3. defillama.com, a finding of 18 December 2026: ", "-53 %",
		} {
			i := strings.Index(a.User, want)
			if i <= at {
				return false
			}
			at = i
		}
		return !strings.Contains(a.User, "Core:") && !strings.Contains(a.User, "48 %") && !strings.Contains(a.User, "top loser")
	}
	if a := DraftAsk(s, "Brief.", "Style.", "", Angles[:4], 60, day, items, nil, "", nil); !inOrder(a) || !strings.Contains(a.User, numbersRule) {
		t.Errorf("the drafting was not given every finding, the headline's place and the one that stands out most first, with nothing research wrote:\n%s", a.User)
	}
	if b := BackedCheck(s, nil, items, nil, "", nil).lookAsk(); !inOrder(b) || strings.Contains(b.User, numbersRule) {
		t.Errorf("the fact check was not given every finding in the drafting's order:\n%s", b.User)
	}
	if research.Core != "Ethereum's DEX volume dropped nearly 48 % in a week." {
		t.Errorf("the story's research was changed: core %q", research.Core)
	}
}

// The finding a data story is told from is the newest of the place
// its headline names: the headline stays on the first finding of its
// place, Goliath AMM's "3rd" of 17 December, while the newer one said
// 4th, report of 18 December 2026. A tie keeps the one the headline
// names, a title is named as the headline made from it, trimmed, and a
// story whose headline names none is told from its newest.
func TestADataStoryIsToldFromTheNewestFindingOfItsHeadlinesPlace(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	const place = "dexs-kinds/Prop AMM/Goliath AMM"
	items := map[string]store.Item{
		"third":  {ID: "third", Kind: "finding", Place: place, At: day.AddDate(0, 0, -1), Title: "Goliath AMM climbs to 3rd in Prop AMM volume on Ethereum, from 7th"},
		"fourth": {ID: "fourth", Kind: "finding", Place: place, At: day, Title: "Goliath AMM climbs to 4th in Prop AMM volume on Ethereum, from 7th"},
		"other":  {ID: "other", Kind: "finding", Place: "dexs-kinds//Hook-based AMM", At: day.AddDate(0, 0, 1), Title: "Hook-based AMM passes CLMM to lead DEX volume on Ethereum"},
		"same":   {ID: "same", Kind: "finding", Place: place, At: day, Title: "Goliath AMM climbs to 4th in Prop AMM volume on Ethereum, from 7th "},
	}
	for _, c := range []struct {
		name     string
		ids      []string
		headline string
		want     string
	}{
		{"the newest of the headline's place", []string{"third", "other", "fourth"}, items["third"].Title, "fourth"},
		{"a tie keeps the first the headline names", []string{"fourth", "same"}, items["fourth"].Title, "fourth"},
		{"a title is named as its headline, trimmed", []string{"same", "fourth"}, items["fourth"].Title, "same"},
		{"the newest when the headline names none", []string{"third", "other", "fourth"}, "Goliath AMM", "other"},
	} {
		s := store.Story{Items: c.ids, Headline: c.headline}
		if got := Finding(s, items); got.ID != c.want {
			t.Errorf("%s: told from %q, want %q", c.name, got.ID, c.want)
		}
	}
}

// A story with a dashboard's number is drafted and checked from it and from the
// pages that tell of it, whole, whether it is a data story, which is told to say
// the change one of its findings states, or news with a finding in it.
// Research reads the dashboard as it stands and keeps no change of a week: from
// what it wrote alone, none of BOB's 8 drafts had its 83 % fall, report of 17
// December 2026.
func TestAStoryWithANumberIsDraftedFromItAndItsPages(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	older := "Weekly operations on BOB was 21,040 on 12 December 2026. A week before: 79,300, -73 %."
	finding := "Weekly operations on BOB was 13,656 on 13 December 2026. A week before: 78,599, -83 %."
	items := map[string]store.Item{
		"o": {ID: "o", URL: "https://ethbeat.org/scaling/projects/bob", Kind: "finding", At: day.Add(-24 * time.Hour), Text: older},
		"f": {ID: "f", URL: "https://ethbeat.org/scaling/projects/bob", Kind: "finding", At: day, Title: "Weekly operations on BOB down 83 % in a week", Text: finding},
		"n": {ID: "n", URL: "https://news.example/bob", Kind: "article", Text: "A retelling of BOB's gateway."},
	}
	const docs, says = "https://docs.bob.example/", "BOB is an OP Stack rollup."
	pages := []store.ResearchPage{keptPage(store.PageLink(docs), "What BOB is", says)}
	research := &store.Research{NewsPicked: true, NewsPages: []string{store.PageLink(docs)}, Facts: []store.Fact{{ID: 1, Says: "BOB has a gateway.", Page: "https://news.example/bob", Kind: "news"}}}
	for name, c := range map[string]struct {
		ids      []string
		research *store.Research
		inOrder  []string
		data     bool
	}{
		"a data story":              {[]string{"o", "f"}, research, []string{finding, older, says}, true},
		"a data story not research": {[]string{"f"}, nil, []string{"1. ethbeat.org, a finding of 17 December 2026: ", finding}, true},
		"news with a finding":       {[]string{"n", "f"}, research, []string{"A retelling of BOB's gateway.", finding, says}, false},
	} {
		s, read := whole(store.Story{ID: "d", Items: c.ids, Research: c.research}, items, pages, nil)
		draft := DraftAsk(s, "Brief.", "Style.", "", Angles[:2], 40, day, read, nil, "", nil).User
		check := BackedCheck(s, nil, read, nil, "", nil).lookAsk().User
		for reader, text := range map[string]string{"drafting": draft, "check": check} {
			at := -1
			for _, want := range c.inOrder {
				i := strings.Index(text, want)
				if i <= at {
					t.Errorf("%s: the %s does not read %q in its place:\n%s", name, reader, want, text)
				}
				at = i
			}
			if strings.Contains(text, "BOB has a gateway.") {
				t.Errorf("%s: the %s reads what research wrote", name, reader)
			}
		}
		if strings.Contains(draft, numbersRule) != c.data || strings.Contains(check, numbersRule) {
			t.Errorf("%s: told to say its change %v, want %v, and the check never", name, strings.Contains(draft, numbersRule), c.data)
		}
	}
}

// How the number of a data story moved day by day is read by the drafting
// and by the fact check, also when research found no fact: ZKsync Era's
// 78 % was one day, and all 4 drafts told it as growth, story of 21
// December 2026. Only a story whose days are known is told to say them,
// and one of news with a finding in it is told nothing.
func TestADataStoryIsDraftedWithTheDaysOfItsNumber(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	items := map[string]store.Item{
		"f": {ID: "f", Kind: "finding", Place: "daa/zksync-era", URL: "https://www.growthepie.com/fundamentals/daily-active-addresses", At: day, Title: "Daily active addresses on ZKsync Era up 78 % in a week"},
		"n": {ID: "n", Kind: "feed", URL: "https://example.org/a", At: day, Title: "News"},
	}
	const course = "One day, 18 December 2026, made most of the rise: 10,212 that day, against 2,282 on a usual day."
	facts := []store.Fact{{ID: 1, Says: "ZKsync Era is a rollup.", Page: "https://docs.zksync.io", Kind: "docs"}}
	story := func(res *store.Research, ids ...string) store.Story {
		return store.Story{ID: "d", Items: ids, Headline: items["f"].Title, Research: res}
	}
	for _, c := range []struct {
		name        string
		s           store.Story
		told, ruled bool
	}{
		{"researched", story(&store.Research{Course: course, Facts: facts}, "f"), true, true},
		{"no fact found", story(&store.Research{Course: course}, "f"), true, true},
		{"days not read", story(&store.Research{Facts: facts}, "f"), false, false},
		{"set aside", story(&store.Research{Course: course, Facts: facts, Aside: true}, "f"), false, false},
		{"grouped into news", story(&store.Research{Course: course, Facts: facts}, "f", "n"), true, false},
	} {
		draft := DraftAsk(c.s, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil).User
		check := BackedCheck(c.s, nil, items, nil, "", nil).lookAsk().User
		if strings.Contains(draft, course) != c.told || strings.Contains(check, course) != c.told {
			t.Errorf("%s: the drafting read the days %v and the check %v, want %v", c.name, strings.Contains(draft, course), strings.Contains(check, course), c.told)
		}
		if strings.Contains(draft, courseRule) != c.ruled || strings.Contains(check, courseRule) {
			t.Errorf("%s: told to say the days %v, want %v, and the check never", c.name, strings.Contains(draft, courseRule), c.ruled)
		}
	}
}

// Who moved a number reaches the drafts and the fact check as the app wrote
// it, past the facts research sorts, and only the drafting is told to name
// it: in the brief of 27 December 2026 the chain's page named two accounts of
// ZKsync Era and one of four drafts said "One account".
func TestADraftIsWrittenFromWhoMovedTheNumber(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	items := map[string]store.Item{
		"f": {ID: "f", Kind: "finding", Place: "txcount/zksync_era", URL: "https://www.growthepie.com/fundamentals/transaction-count", At: day, Title: "Weekly transactions on ZKsync Era up 77 % in a week"},
		"n": {ID: "n", Kind: "feed", URL: "https://example.org/a", At: day, Title: "News"},
	}
	const who = "The account 0xde36…e537 sent about 12,000 transactions."
	for _, c := range []struct {
		name        string
		research    store.Research
		items       []string
		told, ruled bool
	}{
		{"known", store.Research{Who: who}, []string{"f"}, true, true},
		{"known beside news", store.Research{Who: who, Facts: []store.Fact{{ID: 1, Says: "ZKsync Era is a rollup.", Page: "https://docs.zksync.io", Kind: "docs"}}}, []string{"f", "n"}, true, false},
		{"not known", store.Research{Nobody: "Many small ones did."}, []string{"f"}, false, false},
	} {
		s := store.Story{ID: "d", Items: c.items, Headline: items["f"].Title, Research: &c.research}
		draft := DraftAsk(s, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil).User
		check := BackedCheck(s, nil, items, nil, "", nil).lookAsk().User
		if strings.Contains(draft, who) != c.told || strings.Contains(check, who) != c.told {
			t.Errorf("%s: the drafting read who %v and the check %v, want %v", c.name, strings.Contains(draft, who), strings.Contains(check, who), c.told)
		}
		if strings.Contains(draft, whoRule) != c.ruled || strings.Contains(check, whoRule) {
			t.Errorf("%s: told to name them %v, want %v, and the check never", c.name, strings.Contains(draft, whoRule), c.ruled)
		}
	}
}

// Each draft of a number has one who moved it to tell, once, in a blurb of one
// piece, beside what answers the note. What the thing is leaves it the
// place, and no angle asks for a record. Told
// in words alone, half the drafts of the user's test of 28 December 2026 named
// nobody.
func TestEachDraftIsGivenOneWhoMovedTheNumber(t *testing.T) {
	t.Parallel()
	const first, second = "The account 0xde36…e537 sent about 12,000 transactions.", "The account 0xacc8…2a0e sent about 10,000 transactions."
	reason := store.Bridge{Words: "A campaign began, so more was sent.", Page: "https://a.example", Reason: true, Fact: 1}
	facts := []store.Fact{{ID: 1, Quote: "A campaign began on Monday.", Page: "https://a.example"}}
	is := &store.Is{Name: "ZKsync Era", Words: "A rollup of Ethereum.", Page: "https://a.example"}
	const note = "What began?"
	asked := []store.Question{{ID: 1, Text: note, Note: true, State: store.QuestionAnswered, Answer: []int{1}}}
	items := map[string]store.Item{"f": {ID: "f", Kind: "finding", Title: "Weekly transactions on ZKsync Era up 77 % in a week"}}
	for name, c := range map[string]struct {
		research store.Research
		note     string
		tells    []string
		called   string
	}{
		"two":                    {store.Research{}, "", []string{first, second}, aMover},
		"in place of what it is": {store.Research{Is: is}, "", []string{first, second}, aMover},
		"beside the reason":      {store.Research{Bridges: []store.Bridge{reason}}, "", []string{first, second}, aMover},
		"beside an answer":       {store.Research{Note: note, Questions: asked}, note, []string{facts[0].Quote, first, second}, anAnswer},
	} {
		c.research.Who, c.research.Facts = first+"\n"+second, facts
		s := store.Story{ID: "d", Items: []string{"f"}, Headline: items["f"].Title, Note: c.note, Research: &c.research}
		ask := DraftAsk(s, "Brief.", "Style.", "", Angles[:4], 50, time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), items, nil, c.note, nil)
		angles := forNumbers(Angles[:4], movers(s))
		for _, a := range angles {
			if strings.Contains(a.Says, "record") || strings.Contains(a.Says, "rare") {
				t.Errorf("%s asks for the number against itself: %s", a.Key, a.Says)
			}
		}
		if want := anglesAsked(angles, c.tells, c.called, nil, ""); !strings.Contains(ask.User, want) || strings.Count(ask.User, whoRule) != 1 {
			t.Errorf("%s: the drafts are asked\n%s\nwant\n%s", name, ask.User, want)
		}
	}
}

// Only who made at least half of a change is asked for in a headline: one that
// made 12 % of it was said to drive it.
func TestOnlyWhoMadeMostOfAChangeIsAskedForInAHeadline(t *testing.T) {
	t.Parallel()
	const all, half, part = "Balancer V2 made nearly all of the rise.", "The account 0xaa…aa sent more, about 50 % of the fall.", "The account 0xde36…e537 sent about 12,000 transactions, about 12 % of the rise."
	for who, want := range map[string]bool{all: true, half: true, part: false, half + "\n" + part: false} {
		s := store.Story{Research: &store.Research{Who: who, Facts: []store.Fact{{ID: 1}}}}
		angles := forNumbers(Angles[:4], movers(s))
		if asked := slices.ContainsFunc(angles, func(a Angle) bool { return strings.Contains(a.Says, "headline") }); asked != want {
			t.Errorf("%q: asked to name them in the headline %v, want %v", who, asked, want)
		}
		for _, a := range angles {
			if strings.Contains(a.Says, "record") || strings.Contains(a.Says, "rare") {
				t.Errorf("%q: %s asks for the number against itself: %s", who, a.Key, a.Says)
			}
		}
	}
}

// A number nobody worth naming moved has no story yet, unless a page says why
// it moved or the user's note brings one. Only a story of numbers alone is
// held to it.
func TestANumberNobodyMovedHasNoStoryYet(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{"f": {ID: "f", Kind: "finding"}, "n": {ID: "n", Kind: "feed"}}
	asked := func(answer ...int) []store.Question {
		return []store.Question{{ID: 1, Text: "Why?", Note: true, State: store.QuestionUnfound, Answer: answer}}
	}
	fact := []store.Fact{{ID: 1, Quote: "A campaign began.", Page: "https://a.example", Unnamed: []string{}}}
	reason := []store.Bridge{{Reason: true, Fact: 1}}
	apart := []store.Fact{{ID: 1, Quote: "A campaign began.", Page: "https://a.example", Unnamed: []string{}, Apart: true}}
	unnamed := []store.Fact{{ID: 1, Quote: "A campaign began.", Page: "https://a.example", Unnamed: []string{"Ink"}}}
	for _, c := range []struct {
		name     string
		research *store.Research
		note     string
		items    []string
		want     bool
	}{
		{"nobody", &store.Research{Nobody: "Many small ones did.", Facts: fact}, "", []string{"f"}, true},
		{"never researched", nil, "", []string{"f"}, false},
		{"not looked for", &store.Research{Facts: fact}, "", []string{"f"}, false},
		{"with a reason", &store.Research{Nobody: "Many small ones did.", Facts: fact, Bridges: reason}, "", []string{"f"}, false},
		{"with a reason of another matter", &store.Research{Nobody: "Many small ones did.", Facts: apart, Bridges: reason}, "", []string{"f"}, true},
		{"with a reason that never names it", &store.Research{Nobody: "Many small ones did.", Facts: unnamed, Bridges: reason}, "", []string{"f"}, true},
		{"a look for the reason that failed", &store.Research{Nobody: "Many small ones did.", Ran: []store.Ran{{}, {Steps: []store.Step{{What: store.StepReason, Failed: true}}}}}, "", []string{"f"}, false},
		{"a look of a run before that failed", &store.Research{Nobody: "Many small ones did.", Ran: []store.Ran{{Steps: []store.Step{{What: store.StepReason, Failed: true}}}, {}}}, "", []string{"f"}, true},
		{"a note no page answers", &store.Research{Nobody: "Many small ones did.", Facts: fact, Note: "why?", Questions: asked()}, "why?", []string{"f"}, true},
		{"a note a page answers", &store.Research{Nobody: "Many small ones did.", Facts: fact, Note: "why?", Questions: asked(1)}, "why?", []string{"f"}, false},
		{"a note that tells the story", &store.Research{Nobody: "Many small ones did.", Facts: fact}, "A campaign of a wallet began.", []string{"f"}, false},
		{"news with a number", &store.Research{Nobody: "Many small ones did.", Facts: fact}, "", []string{"f", "n"}, false},
	} {
		if got := NoStoryYet(store.Story{ID: "s", Items: c.items, Note: c.note, Research: c.research}, items); got != c.want {
			t.Errorf("%s: no story yet is %v, want %v", c.name, got, c.want)
		}
	}
}

// Why a story happened stands before its other facts in the file, each fact
// once, and the drafts are given it as its page says it: 22 of the 39 stories of
// 19 to 23 December 2026 went out without it, and told among 20 facts it was
// passed over. What led up to it is a fact like any other, since nothing checked
// it.
func TestTheReasonOfAStoryIsReadBeforeItsFacts(t *testing.T) {
	t.Parallel()
	fact := func(id int, quote, joins, beside string) store.Fact {
		return store.Fact{ID: id, Quote: quote, Page: "https://a.example", Kind: "news", Joins: joins, Beside: beside}
	}
	res := &store.Research{Core: "Devnet 3 started", Facts: []store.Fact{
		fact(1, "It holds nine EIPs", "", ""),
		fact(2, "Another devnet runs", "", "Devnet 3 follows it"),
		fact(3, "Devnet 2 split on Friday", store.JoinsLed, ""),
		fact(4, "It tests the fix of the split", store.JoinsReason, ""),
	}}
	res.Facts[3].Before = "Devnet 3 changes one client."
	res.Bridges = []store.Bridge{{Words: "Devnet 3 starts because Devnet 2 split.", Page: "https://a.example", Reason: true, Fact: 4}}
	res.Questions = []store.Question{{ID: 1, Text: "What follows it?", State: store.QuestionAnswered, Answer: []int{2}}}
	line := func(quote string) string { return "- (news) \"" + quote + "\"\n" }
	want := "Why it happened, as its pages say it:\n" + line("It tests the fix of the split") + "  Right before it the page says: \"Devnet 3 changes one client.\"\n" +
		"Facts:\n" + line("It holds nine EIPs") + line("Devnet 2 split on Friday") + "Of other news, joined to the story by this: \"Devnet 3 follows it\"\n" + line("Another devnet runs")
	if got := ResearchFile(res); got != want {
		t.Errorf("the file reads\n%s\nwant\n%s", got, want)
	}
	// Where none was found nothing asks for one, which the model would make up.
	res.Facts[3].Unnamed = []string{}
	for _, bridges := range [][]store.Bridge{res.Bridges, nil} {
		for _, kind := range []string{"feed", "finding"} {
			s := store.Story{ID: "s", Items: []string{"n"}, Headline: "Devnet 3 starts", Research: &store.Research{Facts: res.Facts, Bridges: bridges}}
			ask := DraftAsk(s, "Brief.", "Style.", "", Angles[:4], 50, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), map[string]store.Item{"n": {ID: "n", Kind: kind, Title: "Devnet 3 starts"}}, nil, "", nil)
			why := len(bridges) > 0
			if strings.Contains(ask.User, whyHead+":\n"+line("It tests the fix of the split")) != why || !strings.Contains(ask.User, plainRule) || strings.Contains(ask.User, "because Devnet 2 split") {
				t.Errorf("%s with %d bridges was asked\n%s", kind, len(bridges), ask.User)
			}
		}
	}
	if got := ResearchFile(&store.Research{Facts: res.Facts[:1]}); got != "Facts:\n"+line("It holds nine EIPs") {
		t.Errorf("with no reason found the file reads\n%s", got)
	}
}

// A data story read for many days gives drafting the findings that
// stand out most, as many as the judge reads of a story's items, and
// counts the rest.
func TestADataStoryKeepsTheFindingsThatStandOutMost(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	items := map[string]store.Item{}
	var s store.Story
	for i := range judgeItems + 2 {
		id := fmt.Sprintf("f%d", i)
		items[id] = store.Item{ID: id, Kind: "finding", Place: "fees//Aave", URL: "https://defillama.com/protocol/aave", Stands: float64(judgeItems + 2 - i), At: day.AddDate(0, 0, i), Title: fmt.Sprintf("Aave finding %d", i)}
		s.Items = append(s.Items, id)
	}
	text, _ := numbersText(s, items, nil, true)
	if !strings.Contains(text, "1. defillama.com, a finding of 18 December 2026: Aave finding 0.") || strings.Contains(text, "Aave finding 9.") || !strings.Contains(text, "and 2 more items\n") {
		t.Errorf("the findings that stand out most were not kept first and the rest counted:\n%s", text)
	}
}

// A fact of other news stands under the page's sentence that joins it to the
// story, after the story's own, so nobody takes it for the story's: in the
// research file, and in what the drafts and the fact check are given where it
// answers the user's note. An earlier build kept none, and its file reads as
// before.
func TestAFactOfOtherNewsIsReadUnderWhatNamesTheStory(t *testing.T) {
	t.Parallel()
	const joins = "Securitize's tokenized HINC fund is now collateral on Aave Horizon."
	const page, news = "https://news.example/hinc", "https://news.example/record"
	s := store.Story{ID: "s", Items: []string{"a"}, Research: &store.Research{Facts: []store.Fact{
		{ID: 1, Quote: "HINC went live after a vote.", Page: page, Kind: "news", Beside: joins},
		{ID: 2, Quote: "Securitize added $16.6 billion.", Page: news, Kind: "news"},
		{ID: 3, Quote: "It began in August.", Page: page, Kind: "news", Beside: joins},
		{ID: 4, Quote: "A rival fund closed.", Page: "https://news.example/rival", Kind: "news", Beside: "Read next: Securitize has a record year."},
		{ID: 5, Quote: "Ethereum holds 65 % of all funds.", Page: "https://news.example/share", Kind: "news", Beside: "Securitize runs four of the funds."},
	}, Note: "HINC?", Questions: []store.Question{{ID: 1, Text: "What is Ethereum's share?", Answer: []int{5}}, {ID: 2, Text: "What is HINC?", Note: true, State: store.QuestionAnswered, Answer: []int{1, 3}}}}}
	s.Note = s.Research.Note
	answer := `Of other news, joined to the story by this: "` + joins + `"
- (news) "HINC went live after a vote."
- (news) "It began in August."
`
	want := answer + `Facts:
- (news) "Securitize added $16.6 billion."
Of other news, joined to the story by this: "Securitize runs four of the funds."
- (news) "Ethereum holds 65 % of all funds."
`
	items := map[string]store.Item{"a": {ID: "a", Kind: "article", Text: "A record year."}}
	day := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	for name, asked := range map[string]string{
		"the file":       ResearchFile(s.Research),
		"the drafts":     DraftAsk(s, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil).User,
		"the fact check": BackedCheck(s, nil, items, nil, "", nil).lookAsk().User,
	} {
		want := want
		if name != "the file" {
			want = answer
		}
		if !strings.Contains(asked, want) {
			t.Errorf("%s read\n%s\nwant\n%s", name, asked, want)
		}
		// A sentence that names the story joins nothing by itself, so with no
		// question answered a fact stays out.
		if strings.Contains(asked, "rival") {
			t.Errorf("%s read a fact nothing joins to the story:\n%s", name, asked)
		}
	}
	own := s.Research.OwnNews()
	if file := ResearchFile(&own); strings.Contains(file, "HINC") || !strings.Contains(file, "$16.6 billion") || len(s.Research.Facts) != 5 {
		t.Errorf("the story's own news reads %q, and the file keeps %d facts, want 5", file, len(s.Research.Facts))
	}
}

// What answers the note stands first in the file, under the question it
// answers, each fact once, and every draft is asked to tell it: of the four
// drafts of a story with a note, one followed it. What only the note's old
// wording asked, or no fact answers, changes nothing.
func TestWhatAnswersTheNoteIsReadFirstAndToldByEveryDraft(t *testing.T) {
	t.Parallel()
	facts := []store.Fact{
		{ID: 1, Quote: "It holds nine EIPs", Kind: "news"},
		{ID: 2, Quote: "Stakers earn 4 % more", Kind: "news"},
		{ID: 3, Quote: "Pools pay it out weekly", Kind: "news", Beside: "Pools run devnet 3"},
		{ID: 4, Quote: "It tests the fix of the split", Kind: "news", Joins: store.JoinsReason, Unnamed: []string{}},
		{ID: 5, Quote: "Devnet 3 starts", Kind: "news"},
	}
	asks := store.Question{ID: 1, Text: "What do stakers get?", Note: true, State: store.QuestionAnswered, Answer: []int{2, 3}}
	line := func(quote string) string { return "- (news) \"" + quote + "\"\n" }
	want := "What answers Tim's note. It asks: What do stakers get?\n" + line("Stakers earn 4 % more") +
		"Of other news, joined to the story by this: \"Pools run devnet 3\"\n" + line("Pools pay it out weekly") +
		"Why it happened, as its pages say it:\n" + line("It tests the fix of the split") +
		"Facts:\n" + line("It holds nine EIPs") + line("Devnet 3 starts")
	if got := ResearchFile(&store.Research{Facts: facts, Questions: []store.Question{asks}, Bridges: []store.Bridge{{Words: "Devnet 3 starts because Devnet 2 split.", Reason: true, Fact: 4}}}); got != want {
		t.Errorf("the file reads\n%s\nwant\n%s", got, want)
	}
	with := func(change func(*store.Question)) store.Question {
		q := asks
		change(&q)
		return q
	}
	// A research of before 28 December 2026 had bridges between its facts too.
	bridges := []store.Bridge{{Words: "Devnet 3 starts because Devnet 2 split.", Reason: true, Fact: 4}, {Words: "Devnet 3 runs what Devnet 2 could not."}}
	stake, why := []string{"Stakers earn 4 % more", "Pools pay it out weekly"}, "It tests the fix of the split"
	share := store.Share{Subject: store.ShareStablecoins, Ethereum: 46.7, Next: "Tron", NextShare: 32.6, By: "DefiLlama"}
	asksWhy := store.Question{ID: 2, Text: "Why now?", Note: true, Reason: true, State: store.QuestionAnswered, Answer: []int{4}}
	for name, c := range map[string]struct {
		q      store.Question
		tells  []string
		note   string
		beside []store.Question
		none   bool // no reason was held
	}{
		"answered":                    {q: asks, tells: stake},
		"of the note before":          {q: with(func(q *store.Question) { q.State = store.QuestionAside })},
		"with no answer":              {q: with(func(q *store.Question) { q.State, q.Answer = store.QuestionUnfound, nil })},
		"its facts gone":              {q: with(func(q *store.Question) { q.Answer = []int{9} })},
		"for the reason":              {q: asksWhy, tells: []string{why}},
		"for a reason nobody checked": {q: asksWhy, none: true},
		"the story's own":             {q: with(func(q *store.Question) { q.Note, q.Own = false, true })},
		"a share answers it":          {q: with(func(q *store.Question) { q.Answer, q.Share = nil, &share }), tells: []string{"Of the value held in stablecoins, Ethereum has 47 %, against 33 % on Tron, as DefiLlama counts it."}},
		"with the headline alone":     {q: with(func(q *store.Question) { q.Answer = []int{5} })},
		"on something else":           {q: with(func(q *store.Question) { q.Beside = q.Answer })},
		"another note now":            {q: asks, note: "Drop the stakers, tell the nine EIPs"},
		"and the reason":              {q: asks, tells: []string{stake[0], why, stake[1]}, beside: []store.Question{asksWhy}},
		"a share and a fact":          {q: with(func(q *store.Question) { q.Share = &share }), tells: stake},
	} {
		if c.note == "" {
			c.note = "Say what stakers get"
		}
		s := store.Story{ID: "s", Items: []string{"n"}, Headline: "Devnet 3 starts", Note: c.note, Research: &store.Research{Note: "Say what stakers get", Facts: facts, Questions: append([]store.Question{c.q}, c.beside...)}}
		if !c.none {
			s.Research.Bridges = bridges
		}
		for _, kind := range []string{"feed", "finding"} {
			ask := DraftAsk(s, "Brief.", "Style.", "", Angles[:4], 50, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), map[string]store.Item{"n": {ID: "n", Kind: kind, Title: "Devnet 3 starts"}}, nil, s.Note, nil)
			angles := Angles[:4]
			if kind == "finding" {
				angles = forNumbers(angles, nil)
			}
			called := ""
			if len(c.tells) > 0 {
				called = anAnswer
			}
			if want := anglesAsked(angles, c.tells, called, nil, ""); !strings.Contains(ask.User, want) || strings.Contains(ask.User, bridges[0].Words) || strings.Contains(ask.User, bridges[1].Words) {
				t.Errorf("%s, %s: the drafts are asked\n%s\nwant them to be asked for\n%s", name, kind, ask.User, want)
			}
			if strings.Contains(ask.User, "Not found") {
				t.Errorf("%s, %s: the drafts are told a question of the note has no answer, which they tell the readers", name, kind)
			}
		}
	}
}

// A note that asks what the news means for Ethereum is answered with
// Ethereum's share of what the news is about, in the drafting and for the
// fact check, which had taken a guess at it out of all four drafts on
// South Korea's banks.
func TestANoteOnEthereumIsAnsweredWithItsShare(t *testing.T) {
	t.Parallel()
	share := &store.Share{Subject: store.ShareStablecoins, Ethereum: 46.7, Layer2: 4.2, Next: "Tron", NextShare: 32.6, By: "DefiLlama", At: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)}
	const says = "What answers Tim's note, as of 24 December 2026: Of the value held in stablecoins, Ethereum has 47 % and its layer 2s 4 %, against 33 % on Tron, as DefiLlama counts it."
	items := map[string]store.Item{"n": {ID: "n", Kind: "feed", Title: "Banks plan stablecoins"}}
	s := store.Story{ID: "s", Items: []string{"n"}, Headline: "Banks plan stablecoins", Note: "What does it mean for Ethereum?", Research: &store.Research{
		Note:      "What does it mean for Ethereum?",
		Facts:     []store.Fact{{ID: 1, Quote: "71 % of banks plan to enter", Kind: "news"}},
		Questions: []store.Question{{ID: 1, Text: "What does it mean for Ethereum?", Note: true, State: store.QuestionOpen, Share: share}},
	}}
	ask := DraftAsk(s, "Brief.", "Style.", "", Angles[:4], 50, share.At, items, nil, s.Note, nil)
	check := BackedCheck(s, []store.Draft{{Headline: "Banks", Blurb: "Ethereum holds 47 % of all stablecoins."}}, items, nil, s.Note, nil)
	if s.Share = share; shareRule(s) != "" {
		t.Error("the share the note asks for is told by the rule for news of a subject too")
	}
	s.Share = nil
	for name, read := range map[string]string{"drafting": ask.User, "fact check": check.lookAsk().User} {
		if strings.Count(read, says) != 1 {
			t.Errorf("the %s reads\n%s\nwant it to hold once\n%s", name, read, says)
		}
	}
	s.Research.Questions[0].State = store.QuestionAside
	if ask := DraftAsk(s, "Brief.", "Style.", "", Angles[:4], 50, share.At, items, nil, "Keep it short", nil); strings.Contains(ask.User, "Ethereum has 47 %") {
		t.Errorf("a note that no longer asks it still has the share told:\n%s", ask.User)
	}
}

// A run says what became of each question of the note, with the words that
// answer it, of the page closest to the source, or Ethereum's share. One
// whose facts are about something else or give no reason is not found. One
// a stopped run left open, one of the note before and one not of the note
// are not in it.
func TestARunSaysWhatBecameOfTheNote(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 25, 13, 0, 0, 0, time.UTC)
	r := &store.Research{Facts: []store.Fact{
		{ID: 1, Quote: "Traders pay them, we hear.", Page: "https://news.example/1", Kind: "news"},
		{ID: 2, Quote: "Fees doubled.", Page: "https://news.example/2", Kind: "news", Unnamed: []string{}},
		{ID: 3, Quote: "Traders pay the fees.", Page: "https://forum.example/3", Kind: "forum"},
	}, Questions: []store.Question{
		{ID: 1, Text: "Who pays the fees?", Note: true, State: store.QuestionAnswered, Answer: []int{1, 3}},
		{ID: 2, Text: "What does it mean for Ethereum?", Note: true, State: store.QuestionOpen, Share: &store.Share{Subject: store.ShareStablecoins, Ethereum: 46.7, Next: "Tron", NextShare: 28, By: "DefiLlama", Page: "https://defillama.example"}},
		{ID: 3, Text: "Why did fees double?", Note: true, Reason: true, State: store.QuestionUnfound, Answer: []int{2}},
		{ID: 4, Text: "Who earns them?", Note: true, State: store.QuestionDead, Answer: []int{2}, Beside: []int{2}},
		{ID: 5, Text: "Who set them?", Note: true, State: store.QuestionOpen},
		{ID: 6, Text: "What did the note ask before?", Note: true, State: store.QuestionAside},
		{ID: 7, Text: "Who runs it?", Own: true, State: store.QuestionDead},
	}}
	want := []store.Step{
		{What: store.StepAnswer, Words: "Who pays the fees?", Found: true, Answer: "Traders pay the fees.", Link: "https://forum.example/3", At: at},
		{What: store.StepAnswer, Words: "What does it mean for Ethereum?", Found: true, Answer: "Of the value held in stablecoins, Ethereum has 47 %, against 28 % on Tron, as DefiLlama counts it.", Short: "Ethereum 47 %, Tron 28 % of stablecoins", Link: "https://defillama.example", At: at},
		{What: store.StepAnswer, Words: "Why did fees double?", At: at},
		{What: store.StepAnswer, Words: "Who earns them?", At: at},
	}
	near := func(kind string) int { return map[string]int{"news": 1, "forum": 4}[kind] }
	if got := NoteSteps(r, at, near, false); !slices.Equal(got, want) {
		t.Errorf("the run says %+v, want %+v", got, want)
	}
	// A reason a page gave that nobody checked is not said, one the look
	// went wrong for says so, and one held is the answer.
	why := store.Question{ID: 3, Text: "Why did fees double?", Note: true, Reason: true, State: store.QuestionAnswered, Answer: []int{2}}
	held := []store.Bridge{{Words: "Fees doubled because of it.", Reason: true, Fact: 2}}
	for _, c := range []struct {
		bridges []store.Bridge
		failed  bool
		want    []store.Step
	}{
		{nil, false, nil},
		{nil, true, []store.Step{{What: store.StepAnswer, Words: why.Text, Failed: true, At: at}}},
		{held, false, []store.Step{{What: store.StepAnswer, Words: why.Text, Found: true, Answer: "Fees doubled.", Link: "https://news.example/2", At: at}}},
	} {
		if got := NoteSteps(&store.Research{Facts: r.Facts, Questions: []store.Question{why}, Bridges: c.bridges}, at, near, c.failed); !slices.Equal(got, c.want) {
			t.Errorf("with the bridges %+v, failed %v, the run says %+v, want %+v", c.bridges, c.failed, got, c.want)
		}
	}
}

// The drafts are told that a question has no answer only when no fact was
// attached to it: beside one that may state it, Not found could be wrong,
// and the drafts told it to the readers.
func TestNotFoundIsSaidOnlyWhereNothingWas(t *testing.T) {
	t.Parallel()
	file := ResearchFile(&store.Research{
		Facts: []store.Fact{{ID: 1, Quote: "Launchnodes ran 6,900 validators.", Page: "https://a.example/1", Kind: "news"}},
		Questions: []store.Question{
			{ID: 1, Text: "How many validators did Launchnodes run?", State: store.QuestionUnfound, Answer: []int{1}},
			{ID: 2, Text: "Who got in?", State: store.QuestionUnfound},
		},
	})
	if strings.Contains(file, "Not found: How many") || !strings.Contains(file, "Not found: Who got in?") {
		t.Errorf("the drafts read\n%s\nwant Not found for who got in alone", file)
	}
}

// What the chain says of what a story names is read by the fact check whole, and
// the draft that tells it, asked for alone, is given the first line of it that
// tells more than the story does. A post of 28 December 2026 had $16 million go
// to an address that got $2.6 million, and nothing said so. A line that only
// repeated the news ended all four drafts of a story word for word, in the user's
// test of that evening.
func TestADraftIsGivenWhatOnlyTheChainSays(t *testing.T) {
	t.Parallel()
	const (
		less  = "On Ethereum the address 0xa507…86b1 received 2.62 million DAI on 27 December 2026."
		same  = "On Ethereum the address 0xa507…86b1 received 8,426 ETH (worth $12 million then) on 27 December 2026, in the transaction 0x50c6…61e1."
		old   = "On Ethereum the address 0xa507…86b1 received 8,426 ETH on 9 January 2026, in the transaction 0x50c6…61e1."
		worth = "On Ethereum the address 0xa507…86b1 received 700 WETH (worth $16.1 million then) on 27 December 2026."
		note  = "Whose key was it?"
	)
	items := map[string]store.Item{"n": {ID: "n", Kind: "post", Title: "$16M moved to one address", Text: "It got 8,426 ETH.", At: time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)}}
	facts := []store.Fact{{ID: 1, Quote: "The key was an intern's.", Page: "https://a.example", Unnamed: []string{}}}
	answered := []store.Question{{Text: note, Note: true, State: store.QuestionAnswered, Answer: []int{1}}}
	for name, c := range map[string]struct {
		lines []string
		found store.Research
		note  string
		told  string
	}{
		"an amount the story does not have": {[]string{less, old}, store.Research{}, "", less},
		"after one that only repeats it":    {[]string{same, less}, store.Research{Facts: facts}, "", less},
		"only what the story says":          {[]string{same}, store.Research{Facts: facts}, "", ""},
		"what it does not say is long past": {[]string{same, old}, store.Research{}, "", old},
		"coins whose worth it says":         {[]string{worth}, store.Research{}, "", ""},
		"beside an answer to the note":      {[]string{less}, store.Research{Facts: facts, Questions: answered, Note: note}, note, ""},
	} {
		c.found.OnChain = strings.Join(c.lines, "\n")
		s := store.Story{ID: "n", Items: []string{"n"}, Headline: items["n"].Title, Note: c.note, Research: &c.found}
		of := func(angles []Angle) Ask {
			return DraftAsk(s, "Brief.", "Style.", "", angles, 50, time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), items, nil, "", nil)
		}
		ask := of(Angles[3:4])
		if all := of(Angles[:4]); all.apart != (c.told != "") || c.told != "" && strings.Contains(all.User, c.told) {
			t.Errorf("%s: four drafts asked for at once are given it, or none is asked for apart:\n%s", name, all.User)
		}
		if check := BackedCheck(s, nil, items, nil, "", nil).lookAsk().User; !strings.Contains(check, onChainText(s)) {
			t.Errorf("%s: the check reads:\n%s", name, check)
		}
		for _, line := range c.lines {
			if got := strings.Count(ask.User, line); got != map[bool]int{true: 1}[line == c.told] {
				t.Errorf("%s: the drafts are given %q %d times", name, line, got)
			}
		}
		if c.told == less && ask.unstated(store.Draft{Blurb: "It got 2.62 million DAI."}) != "" {
			t.Errorf("%s: a draft may not say what it was given", name)
		}
		if c.told == less && ask.core([]string{"0xa507…86b1 received 2.62 million DAI"}) == "" {
			t.Errorf("%s: what the chain says beside the news may be the core of it", name)
		}
	}
}

// A round asks for the draft that tells what the chain says by itself, once it
// has the others, so none of them reads it. In one ask for all four the model
// named it the core, and all four ended with it. Where the model tells only the
// news in it, as it did in three asks on 29 December 2026, the app adds the line.
func TestTheDraftOfTheChainIsAskedForApart(t *testing.T) {
	t.Parallel()
	const line = "On Ethereum the address 0xa507…86b1 received 2.62 million DAI on 27 December 2026."
	const whole = "0xa507acb70a78c5cf7acf3367ccd0c121ec3886b1"
	items := map[string]store.Item{"n": {ID: "n", Kind: "post", Title: "$16M moved to one address", Text: "It is " + whole, At: time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)}}
	s := store.Story{ID: "n", Items: []string{"n"}, Headline: items["n"].Title, Research: &store.Research{OnChain: line}}
	blurbs := map[string]string{
		"change": "A post says sixteen million dollars went to one address today.",
		"how":    "The money was swapped from bitcoin and then sent across to Ethereum.",
		"why":    "Investigators traced it back from a wallet where payments met.",
		"":       "Payments of sixteen million met at one wallet, a post says.",
		"fact":   "Only " + whole + " holds a part, since 2.62 million DAI came there.",
	}
	// lost is a draft the first answer leaves out, "" for none, and fact is the
	// blurb of the draft that is to tell the line.
	for _, tc := range []struct {
		lost, fact string
		want       int
		ends       string
	}{{"", "fact", 2, "came there."}, {"how", "fact", 3, "came there."}, {"", "", 2, "a post says. " + line}} {
		lost, want := tc.lost, tc.want
		var asks []string
		e := &Editor{Model: func(_ context.Context, a Ask) (string, error) {
			asks = append(asks, a.User)
			var out []string
			for _, angle := range Angles[:4] {
				if strings.Contains(a.User, ". "+angle.Key+": ") && (angle.Key != lost || len(asks) > 1) {
					blurb := blurbs[angle.Key]
					if angle.Key == "fact" {
						blurb = blurbs[tc.fact]
					}
					out = append(out, fmt.Sprintf(`{"angle":%q,"headline":%q,"blurb":%q}`, angle.Key, "Of the "+angle.Key, blurb))
				}
			}
			return `{"drafts":[` + strings.Join(out, ",") + `]}`, nil
		}}
		drafts, err := e.round(t.Context(), settings{words: 40}, 4, &Result{}, nil, func(angles []Angle) Ask {
			return DraftAsk(s, "Brief.", "Style.", "", angles, 40, time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), items, nil, "", nil)
		})
		if err != nil || len(drafts) != 4 || len(asks) != want {
			t.Fatalf("with %q lost, %d drafts after %d asks, want 4 after %d: %v", lost, len(drafts), len(asks), want, err)
		}
		for i, ask := range asks {
			if got := strings.Contains(ask, line); got != (i == len(asks)-1) {
				t.Errorf("with %q lost, ask %d of %d has the chain's line: %v", lost, i+1, len(asks), got)
			}
		}
		if last := drafts[3]; last.Angle != "fact" || last.Unstated != "" || !strings.Contains(last.Blurb, "0xa507…86b1") || !strings.HasSuffix(last.Blurb, tc.ends) {
			t.Errorf("with %q lost, the last draft is %+v", lost, last)
		}
	}
}

// Where the app read what a hack's story names says nothing of where the hack
// was: it reads Ethereum where nothing says another chain.
func TestWhatTheChainSaysPutsNoHackOnEthereum(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{"n": {ID: "n", Kind: "post", Title: "A protocol was hacked for $5 million"}}
	s := store.Story{ID: "n", Items: []string{"n"}, Headline: items["n"].Title, Research: &store.Research{OnChain: "On Ethereum 0xa507…86b1 received 5 million DAI."}}
	if namesChain(s, items) {
		t.Error("the app's own reading named the chain of a hack")
	}
}
