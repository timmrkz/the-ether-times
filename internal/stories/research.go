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
// newest finding, the numbers a dashboard shows, is read beside the
// research too, see numbersText.
func sourcesText(s store.Story, items map[string]store.Item, names map[int64]Source) string {
	if file := ResearchFile(s.Found()); file != "" {
		return numbersText(s, items, names) + "The story's research, each fact with the kind of page that states it and its link. Write only what it states, and never the kind or the link. " +
			"A fact from an earlier brief is what readers were told already: lead with what is new, and use it only as background:\n\n" + file
	}
	return "The story's items:\n\n" + storyText(s, items, names, drafted(len(s.Items)))
}

// numbersRule is what the drafting of a data story, every item a
// finding, is told: its drafts say the change the finding states, with
// the finding's numbers. Told to say the dashboard's numbers, the drafts
// could take another number of the same page, BOB's fall of 7.47 % in a
// day, for the finding's 83 % in a week. A story of news with a finding
// grouped into it is told nothing, so the news leads. Only the drafting
// reads it: the fact check says nothing of what a draft leaves out.
const numbersRule = "\nThis is a data story. Every draft says early on the change the finding states, with the finding's own numbers, before any other number of the same dashboard.\n"

// numbersText is the newest finding of s, the numbers a dashboard shows,
// as a researched story is drafted and checked from it beside its
// research file. Empty for a story with none. The newest finding of a
// place holds the others' days, see newestSeries, so one is read.
// Research once read the dashboard only as it stood that day, so from
// the research file alone none of BOB's 8 drafts had its 83 % fall in
// a week and none of Convex's 12 its 48 % rise, report of 17 December
// 2026.
func numbersText(s store.Story, items map[string]store.Item, names map[int64]Source) string {
	var newest store.Item
	for _, id := range s.Items {
		if it, ok := items[id]; ok && it.Kind == "finding" && (newest.ID == "" || it.At.After(newest.At)) {
			newest = it
		}
	}
	if newest.ID == "" {
		return ""
	}
	return "The story's numbers, the finding of a dashboard:\n\n" + storyText(store.Story{Items: []string{newest.ID}}, items, names, drafted(1)) + "\n"
}
