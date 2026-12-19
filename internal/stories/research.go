package stories

import (
	"fmt"
	"strings"

	"ethertimes/internal/store"
)

// ResearchFile is the research file of res, see internal/research, as
// drafting, the fact check and research itself read it: the core, the
// background, the facts each with the kind of page behind it, and the
// sides. Empty when it has no fact. The model's own words in it are read
// without the fact ids research once wrote into them, which the drafts
// copied as footnotes, report of 16 December 2026. A quote is the page's
// and stays as it is.
func ResearchFile(res *store.Research) string {
	if res == nil || len(res.Facts) == 0 {
		return ""
	}
	var w strings.Builder
	if res.Core != "" {
		fmt.Fprintf(&w, "Core: %s\n", Uncited(res.Core))
	}
	if res.Background != "" {
		fmt.Fprintf(&w, "Background: %s\n", Uncited(res.Background))
	}
	w.WriteString("Facts:\n")
	// Each fact carries the page's own words that state it, so a draft
	// and the fact check hold to what the page said, not to the model's
	// retelling of it.
	for _, f := range res.Facts {
		fmt.Fprintf(&w, "- %s (%s, %s)\n", Uncited(f.Says), f.Kind, f.Page)
		if f.Quote != "" {
			fmt.Fprintf(&w, "  The page: %q\n", f.Quote)
		}
	}
	for _, s := range res.Sides {
		fmt.Fprintf(&w, "Side of %s: %s\n", s.Who, Uncited(s.Says))
	}
	for _, q := range res.Questions {
		if q.State == store.QuestionUnfound || q.State == store.QuestionDead {
			fmt.Fprintf(&w, "Not found: %s\n", q.Text)
		}
	}
	return w.String()
}

// ownText is what a story of Tim's own is written from and checked
// against: said, that it has no items, and the story's research file
// once research found a fact, as Tim asked on 17 December 2026, when
// Research on a story of his own drafted nothing from it.
func ownText(s store.Story, items map[string]store.Item, names map[int64]Source, said string) string {
	if ResearchFile(s.Found()) == "" {
		return said
	}
	return said + "\n" + sourcesText(s, items, names)
}

// sourcesText is what a draft is written from and checked against: the
// story's research file once research found a fact, which holds what
// its items say and the pages behind them, or else its items. The
// finding the story is told from, the numbers a dashboard shows, is
// read beside the research too, see Finding and numbersText.
func sourcesText(s store.Story, items map[string]store.Item, names map[int64]Source) string {
	found := s.Found()
	if found != nil && DataStory(s, items) {
		// A data story's core is its finding, whatever research
		// wrote: the core research wrote for Weighted Pool AMM's rise
		// of 235 % was the whole chain's fall of 48 %, and 3 of its 4
		// drafts told other numbers, report of 18 December 2026, issue
		// 264. Research keeps it so since, see internal/research, and
		// this holds a story researched before.
		told := *found
		told.Core = Finding(s, items).Title
		found = &told
	}
	if file := ResearchFile(found); file != "" {
		return numbersText(s, items, names) + "The story's research, each fact with the kind of page that states it and its link. Write only what it states, and never the kind or the link. " +
			"A fact from an earlier brief is what readers were told already: lead with what is new, and use it only as background:\n\n" + file
	}
	return "The story's items:\n\n" + storyText(s, items, names, drafted(len(s.Items)))
}

// numbersRule is what the drafting of a data story, every item a
// finding, is told: its drafts say the change the finding states, with
// the finding's numbers. Told to say the dashboard's numbers, the drafts
// could take another number of the same page, BOB's fall of 7.47 % in a
// day, for the finding's 83 % in a week. Told only to say the change
// first, 3 of Weighted Pool AMM's 4 drafts headed with Uniswap, Frax or
// the whole chain from its research, report of 18 December 2026, issue
// 264, so a number about something else comes after it, named. Each
// draft still opens on what its angle puts first, see draftFormat. A story
// of news with a finding grouped into it is told nothing, so the news
// leads. Only the drafting reads it: the fact check says nothing of what
// a draft leaves out.
const numbersRule = "\nThis is a data story, told from its finding, the core. Every draft is about what the finding is about, " +
	"and says the change the finding states, with the finding's own numbers, before any other number, in words of its own. " +
	"A number of the research about something else, another protocol or the whole chain, comes only after that, named for what it counts, never in the finding's place or in the headline.\n"

// numbersText is the finding s is told from, see Finding, the numbers a
// dashboard shows, as a researched story is drafted and checked from
// it beside its research file. Empty for a story with none. The newest
// finding of a place holds the others' days, see newestSeries, so one
// is read.
// Research once read the dashboard only as it stood that day, so from
// the research file alone none of BOB's 8 drafts had its 83 % fall in
// a week and none of Convex's 12 its 48 % rise, report of 17 December
// 2026.
func numbersText(s store.Story, items map[string]store.Item, names map[int64]Source) string {
	finding := Finding(s, items)
	if finding.ID == "" {
		return ""
	}
	return "The story's numbers, the finding of a dashboard:\n\n" + storyText(store.Story{Items: []string{finding.ID}}, items, names, drafted(1)) + "\n"
}
