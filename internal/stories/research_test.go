package stories

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A story research found facts for is drafted and checked from its
// research file, not from its items: the file holds what they say and
// the pages behind them.
func TestAResearchedStoryIsDraftedFromItsFile(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{"a": {ID: "a", URL: "https://news.example/1", Kind: "article", Text: "A retelling of the fork."}}
	s := store.Story{ID: "s", Items: []string{"a"}}
	day := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	if a := DraftAsk(s, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil); !strings.Contains(a.User, "A retelling of the fork.") {
		t.Fatalf("a story with no research is not drafted from its items: %q", a.User)
	}
	s.Research = &store.Research{Core: "The fork is set", Facts: []store.Fact{{ID: 1, Says: "The fork lands on 26 January", Page: "https://github.com/ethereum/pm/issues/1", Kind: "repository"}}}
	for _, a := range []Ask{
		DraftAsk(s, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil),
		BackedAsk(s, nil, items, nil, "", nil),
	} {
		if !strings.Contains(a.User, "- The fork lands on 26 January (repository, https://github.com/ethereum/pm/issues/1)") || strings.Contains(a.User, "A retelling") {
			t.Errorf("asked %q, want the research file in place of the items", a.User)
		}
	}
}

// Research saved before its background and sides were kept free of fact
// ids is drafted without them: the facts are listed with no numbers, so
// "[2, 8]" points to nothing and the drafts copied it as footnotes,
// report of 16 December 2026.
func TestTheResearchFileHasNoFactIDs(t *testing.T) {
	t.Parallel()
	file := ResearchFile(&store.Research{
		Core:       "Old PoolTogether Pods were drained (1, 7, 16).",
		Background: "PoolTogether runs prize games [2, 8, 10].",
		Facts:      []store.Fact{{ID: 6, Says: "$157,000 was stolen (15)", Quote: "about $157,000 stolen (2)", Page: "https://defillama.com/hacks", Kind: "dashboard"}},
		Sides:      []store.Side{{Who: "The protocol", Says: "Only old Pods were hit [7, 16].", Facts: []int{7, 16}}},
	})
	for _, want := range []string{
		"Core: Old PoolTogether Pods were drained.\n",
		"Background: PoolTogether runs prize games.\n",
		"- $157,000 was stolen (dashboard, https://defillama.com/hacks)\n",
		// A quote is the page's own words, never changed.
		`The page: "about $157,000 stolen (2)"`,
		"Side of The protocol: Only old Pods were hit.\n",
	} {
		if !strings.Contains(file, want) {
			t.Errorf("file %q, want %q in it", file, want)
		}
	}
}

// A data story is drafted from the finding its headline names, as its
// core, whatever research wrote. Weighted
// Pool AMM's research had the whole chain's fall of 48 % as its core,
// and 3 of its 4 drafts led with Uniswap, Frax or the chain, report of
// 18 December 2026, issue 264. Its story held Hook-based AMM's finding
// of the same day too.
func TestADataStoryIsDraftedFromTheFindingItsHeadlineNames(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 18, 21, 0, 0, 0, time.UTC)
	const told = "Weighted Pool AMM up 235 % in a week in DEX volume on Ethereum"
	items := map[string]store.Item{
		"h": {ID: "h", Kind: "finding", URL: "https://defillama.com/dexs/chain/ethereum", At: day, Title: "Hook-based AMM passes CLMM to lead DEX volume on Ethereum", Text: "Hook-based AMM: $2.9 billion over the last week, -53 %."},
		"w": {ID: "w", Kind: "finding", URL: "https://defillama.com/dexs/chain/ethereum", At: day, Title: told, Text: "Weighted Pool AMM: $9.18 million over the last week, +235 %."},
	}
	research := &store.Research{Core: "Ethereum's DEX volume dropped nearly 48 % in a week.", Facts: []store.Fact{
		{ID: 6, Says: "Uniswap was a top loser with a 55.46 % decrease in 7d volume.", Page: "https://defillama.com/dexs/chain/ethereum", Kind: "dashboard"},
	}}
	s := store.Story{ID: "d", Items: []string{"h", "w"}, Headline: told, Research: research}
	a := DraftAsk(s, "Brief.", "Style.", "", Angles[:4], 60, day, items, nil, "", nil)
	if !strings.Contains(a.User, "Core: "+told+"\n") || strings.Contains(a.User, "48 %") {
		t.Errorf("the drafting was not told the finding as the core:\n%s", a.User)
	}
	if !strings.Contains(a.User, "+235 %") || strings.Contains(a.User, "-53 %") {
		t.Errorf("the drafting was not given the numbers of the finding the headline names alone:\n%s", a.User)
	}
	if research.Core != "Ethereum's DEX volume dropped nearly 48 % in a week." {
		t.Errorf("the story's research was changed: core %q", research.Core)
	}
	if b := BackedAsk(s, nil, items, nil, "", nil); !strings.Contains(b.User, "Core: "+told+"\n") {
		t.Errorf("the fact check was not given the finding as the core:\n%s", b.User)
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

// A researched story with a finding is drafted and checked from the
// finding's numbers beside its research file, and its drafts are told
// to say the change they show. Research reads the dashboard as it stands
// and keeps no change of a week: from the research file alone, none of
// BOB's 8 drafts had its 83 % fall, report of 17 December 2026. A
// researched story of news alone still reads only its file.
func TestADataStoryIsDraftedFromItsNumbersBesideItsResearch(t *testing.T) {
	t.Parallel()
	const saysTheChange = "the change the finding states"
	day := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	older := "Weekly operations on BOB was 21,040 on 12 December 2026. A week before: 79,300, -73 %."
	finding := "Weekly operations on BOB was 13,656 on 13 December 2026. A week before: 78,599, -83 %."
	items := map[string]store.Item{
		"o": {ID: "o", URL: "https://ethbeat.org/scaling/projects/bob", Kind: "finding", At: day.Add(-24 * time.Hour), Text: older},
		"f": {ID: "f", URL: "https://ethbeat.org/scaling/projects/bob", Kind: "finding", At: day, Title: "Weekly operations on BOB down 83 % in a week", Text: finding},
		"n": {ID: "n", URL: "https://news.example/bob", Kind: "article", Text: "A retelling of BOB's gateway."},
	}
	research := &store.Research{Facts: []store.Fact{{ID: 1, Says: "BOB is an OP Stack rollup.", Page: "https://l2beat.com/scaling/projects/bob", Kind: "dashboard"}}}
	fromNumbersThenFile := func(a Ask) bool {
		numbers, file := strings.Index(a.User, finding), strings.Index(a.User, "- BOB is an OP Stack rollup.")
		return numbers >= 0 && file > numbers && !strings.Contains(a.User, older) && !strings.Contains(a.User, "A retelling")
	}

	data := store.Story{ID: "d", Items: []string{"o", "f"}, Research: research}
	if a := DraftAsk(data, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil); !fromNumbersThenFile(a) || !strings.Contains(a.User, saysTheChange) {
		t.Errorf("a researched data story was not drafted from its newest finding, then its research file, told to say the change:\n%s", a.User)
	}
	if a := BackedAsk(data, nil, items, nil, "", nil); !fromNumbersThenFile(a) || strings.Contains(a.User, saysTheChange) {
		t.Errorf("a researched data story was not checked against its newest finding and research file alone:\n%s", a.User)
	}

	unresearched := store.Story{ID: "u", Items: []string{"f"}}
	if a := DraftAsk(unresearched, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil); !strings.Contains(a.User, finding) || !strings.Contains(a.User, saysTheChange) {
		t.Errorf("a data story with no research was not told to say its numbers:\n%s", a.User)
	}

	grouped := store.Story{ID: "g", Items: []string{"f", "n"}, Research: research}
	if a := DraftAsk(grouped, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil); !fromNumbersThenFile(a) || strings.Contains(a.User, saysTheChange) {
		t.Errorf("a researched story of news with a finding in it was not drafted from the finding beside its research, untold to lead with it:\n%s", a.User)
	}

	news := store.Story{ID: "n", Items: []string{"n"}, Research: research}
	if a := DraftAsk(news, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil); strings.Contains(a.User, saysTheChange) || strings.Contains(a.User, "A retelling") || strings.Contains(a.User, "The story's numbers") {
		t.Errorf("a researched story of news alone read more than its research file:\n%s", a.User)
	}
}
