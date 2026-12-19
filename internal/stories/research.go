package stories

import (
	"fmt"
	"slices"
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
// its items say and the pages behind them, or else its items. A story's
// findings, the numbers a dashboard shows, are read before the research,
// and in place of the items of a data story, see numbersText.
func sourcesText(s store.Story, items map[string]store.Item, names map[int64]Source) string {
	found := s.Found()
	data := DataStory(s, items)
	if found != nil && data {
		// A data story is told from its findings, not from the core
		// research wrote: the core research wrote for Weighted Pool
		// AMM's rise of 235 % was the whole chain's fall of 48 %, and 3
		// of its 4 drafts told other numbers, report of 18 December
		// 2026, issue 264. Which of its findings tells it is the
		// model's to choose, see numbersRule, so no core names one.
		told := *found
		told.Core = ""
		found = &told
	}
	if file := ResearchFile(found); file != "" {
		return numbersText(s, items, names) + "The story's research, each fact with the kind of page that states it and its link. Write only what it states, and never the kind or the link. " +
			"A fact from an earlier brief is what readers were told already: lead with what is new, and use it only as background:\n\n" + file
	}
	if data {
		return numbersText(s, items, names)
	}
	return "The story's items:\n\n" + storyText(s, items, names, drafted(len(s.Items)))
}

// numbersRule is what the drafting of a data story, every item a
// finding, is told: its drafts tell the change one of its findings
// states, with that finding's numbers. Told to say the dashboard's
// numbers, the drafts could take another number of the same page, BOB's
// fall of 7.47 % in a day, for the finding's 83 % in a week. Told only
// to say the change first, 3 of Weighted Pool AMM's 4 drafts headed with
// Uniswap, Frax or the whole chain from its research, report of 18
// December 2026, issue 264, so a number about something else comes
// after it, named. Which finding's change tells the story, the most
// noteworthy or a newer one, the model chooses case by case, as Tim
// asked on 19 December 2026. Each draft still opens on what its angle
// puts first, see draftFormat. A story of news with a finding grouped
// into it is told nothing, so the news leads. Only the drafting reads
// it: the fact check says nothing of what a draft leaves out.
const numbersRule = "\nThis is a data story, told from its findings above. Every draft is about the thing the first finding is about. " +
	"Choose the change that tells the story best, the most noteworthy, or a newer one where it changes the picture, and say it with that finding's own numbers and day before any other number, in words of its own. " +
	"A number of the research about something else, another protocol or the whole chain, comes only after that, named for what it counts, never in the finding's place or in the headline.\n"

// numbersText is the findings of s, the numbers a dashboard shows, as a
// story is drafted and checked from them: those of the place its
// headline names first, see Finding, then the rest, each the newest
// first with the day it was read. Empty for a story with none. Given
// only the newest, a draft could not weigh the move that ranked the
// story against the days since, and the fact check could not back an
// older one a draft told, so the model chooses among them all, as Tim
// asked on 19 December 2026. Research once read the dashboard only as
// it stood that day, so from the research file alone none of BOB's 8
// drafts had its 83 % fall in a week and none of Convex's 12 its 48 %
// rise, report of 17 December 2026.
func numbersText(s store.Story, items map[string]store.Item, names map[int64]Source) string {
	place := Finding(s, items).Place
	var found []store.Item
	for _, id := range s.Items {
		if it, ok := items[id]; ok && it.Kind == "finding" {
			found = append(found, it)
		}
	}
	if len(found) == 0 {
		return ""
	}
	slices.SortStableFunc(found, func(a, b store.Item) int {
		if (a.Place == place) != (b.Place == place) {
			if a.Place == place {
				return -1
			}
			return 1
		}
		return b.At.Compare(a.At)
	})
	r := drafted(len(found))
	var w strings.Builder
	w.WriteString("The story's numbers, its findings of a dashboard, each with the day it was read:\n\n")
	for i, it := range found {
		if i == judgeItems {
			fmt.Fprintf(&w, "and %d more findings\n", len(found)-judgeItems)
			break
		}
		one := strings.TrimPrefix(storyText(store.Story{Items: []string{it.ID}}, items, names, r), "1. ")
		fmt.Fprintf(&w, "%d. Read on %s, %s", i+1, it.At.UTC().Format("2 January 2006"), one)
	}
	return w.String() + "\n"
}
