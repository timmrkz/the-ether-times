package stories

import (
	"cmp"
	"fmt"
	"iter"
	"slices"
	"strings"

	"ethertimes/internal/store"
)

// ResearchFile is the research file of res, see internal/research, as
// drafting, the fact check and research itself read it: the core, the
// background, why it happened, the facts each with the kind of page behind
// it, and the sides. Empty when it has no fact. The model's own words in it are read
// without the fact ids research once wrote into them, which the drafts
// copied as footnotes, report of 16 December 2026, and without the links
// of the facts, which they copied too, into a core cut off within one. The
// kind stands before a fact, where a draft no longer takes it along. A
// quote is the page's and stays as it is.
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
	// Why it happened stands before the rest, as its pages say it, and
	// what led up to it after that: among 20 facts a draft passed it over.
	facts := given(res)
	for _, why := range []struct{ joins, head string }{
		{store.JoinsReason, whyHead},
		{store.JoinsLed, "What led up to it, as its pages say it"},
	} {
		var joined, rest []store.Fact
		for _, f := range facts {
			if f.Joins == why.joins {
				joined = append(joined, f)
			} else {
				rest = append(rest, f)
			}
		}
		if len(joined) > 0 {
			fmt.Fprintf(&w, "%s:\n", why.head)
			writeFacts(&w, joined)
		}
		facts = rest
	}
	w.WriteString("Facts:\n")
	for beside, facts := range ByBeside(facts) {
		if beside != "" {
			fmt.Fprintf(&w, "Of other news, joined to the story by this: %q\n", beside)
		}
		writeFacts(&w, facts)
	}
	for _, s := range res.Sides {
		fmt.Fprintf(&w, "Side of %s: %s\n", s.Who, Uncited(s.Says))
	}
	for _, q := range res.Questions {
		// That no page says why it happened is not said here: the drafts
		// told it to the readers.
		if !q.Reason && (q.State == store.QuestionUnfound || q.State == store.QuestionDead) {
			fmt.Fprintf(&w, "Not found: %s\n", q.Text)
		}
	}
	return w.String()
}

// whyHead heads the facts that say why the news happened in a research
// file. The drafts tell it by the first of the story's bridges, see
// store.Research.Bridges.
const whyHead = "Why it happened, as its pages say it"

// writeFacts writes facts one a line. Each carries the page's own words
// that state it, so a draft and the fact check hold to what the page said,
// not to the model's retelling of it. A fact noted since the user's choice
// of 19 December 2026 is only those words.
func writeFacts(w *strings.Builder, facts []store.Fact) {
	for _, f := range facts {
		if f.Says == "" {
			fmt.Fprintf(w, "- (%s) %q\n", f.Kind, f.Quote)
		} else {
			fmt.Fprintf(w, "- (%s) %s\n", f.Kind, Uncited(f.Says))
			if f.Quote != "" {
				fmt.Fprintf(w, "  The page: %q\n", f.Quote)
			}
		}
		if f.Before != "" {
			fmt.Fprintf(w, "  Right before it the page says: %q\n", f.Before)
		}
	}
}

// given is the facts of res its readers get: the story's own, and of those of
// other news the ones on a page a bridge between facts goes to and the ones that answer a
// question. The rest stay in the file for the next run, which may find what
// joins them: a sentence that names the story, like "Read next", joins
// nothing by itself.
func given(res *store.Research) []store.Fact {
	return slices.DeleteFunc(slices.Clone(res.Facts), func(f store.Fact) bool {
		return f.Beside != "" &&
			!slices.ContainsFunc(res.Bridges, func(b store.Bridge) bool { return !b.Reason && b.Page == f.Page }) &&
			!slices.ContainsFunc(res.Questions, func(q store.Question) bool { return slices.Contains(q.Answer, f.ID) })
	})
}

// ByBeside is facts in groups, the story's own first, then those of other
// news, each under the sentence of its page that names the story, see
// store.Fact.Beside. Every reader of a file reads them so:
// a fact of HINC alone says nothing of Securitize, and a draft set the two
// side by side.
func ByBeside(facts []store.Fact) iter.Seq2[string, []store.Fact] {
	sentences, by := []string{""}, map[string][]store.Fact{}
	for _, f := range facts {
		if !slices.Contains(sentences, f.Beside) {
			sentences = append(sentences, f.Beside)
		}
		by[f.Beside] = append(by[f.Beside], f)
	}
	return func(yield func(string, []store.Fact) bool) {
		for _, s := range sentences {
			if len(by[s]) > 0 && !yield(s, by[s]) {
				return
			}
		}
	}
}

// ownText is what a story of Tim's own is written from and checked
// against: said, that it has no items, and the story's research file
// once research found a fact, as Tim asked on 17 December 2026, when
// Research on a story of his own drafted nothing from it.
func ownText(s store.Story, items map[string]store.Item, names map[int64]Source, said string) string {
	if ResearchFile(s.Found()) == "" {
		return said
	}
	text, _ := sourcesText(s, items, names)
	return said + "\n" + text
}

// sourcesText is what a draft is written from and checked against: the
// story's research file once research found a fact, which holds what
// its items say and the pages behind them, or else its items. A story's
// findings, the numbers a dashboard shows, are read before the research,
// and in place of the items of a data story, see numbersText, which
// says what of them gives way beside a research file so the ask fits. A
// hack's end on the chains its items name, see hackText, and those of news
// of a part of the industry on Ethereum's share of it, see shareText.
func sourcesText(s store.Story, items map[string]store.Item, names map[int64]Source) (string, []yield) {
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
		numbers, rest := numbersText(s, items, names, true)
		return numbers + "The story's research, each fact with the kind of page that states it. Write only what it states, and never the kind. " +
			"A fact from an earlier brief is what readers were told already: lead with what is new, and use it only as background:\n\n" + file + hackText(s, items) + shareText(s), rest
	}
	if data {
		numbers, _ := numbersText(s, items, names, false)
		return numbers, nil
	}
	return "The story's items:\n\n" + storyText(s, items, names, drafted(len(s.Told()))) + hackText(s, items) + shareText(s), nil
}

// numbersRule is what the drafting of a data story, every item a
// finding, is told: its drafts tell the change one of its findings
// about the thing the story is about states, with that finding's
// numbers. Told to say the dashboard's numbers, the drafts could take
// another number of the same page, BOB's fall of 7.47 % in a day, for
// the finding's 83 % in a week. Told only to say the change first, 3 of
// Weighted Pool AMM's 4 drafts headed with Uniswap, Frax or the whole
// chain from its research, report of 18 December 2026, issue 264, so a
// number about something else, a finding of another place or the
// research's, comes after it, named. Which of its findings tells the
// story, the most noteworthy or a newer one, the model chooses case by
// case, as Tim asked on 19 December 2026. Each draft still opens on what
// its angle puts first, see draftFormat, after it said what the thing is.
// Of the 71 drafts of ten such stories on the briefs of 16 to 21 December
// 2026 only 7 did, and he wrote of Goliath AMM's that all of them
// should lead with it being a prop AMM, issue 381. The finding's list
// names the kind, "Prop AMM volume on Ethereum", so it is there to be
// said, and the words that say it are the one thing drafts may share, see
// echoed. A draft that leaves it out is kept, never asked for again. A
// story of news with a finding grouped into it is told nothing, so the
// news leads. Only the drafting
// reads it: the fact check says nothing of what a draft leaves out.
const numbersRule = "\nThis is a data story, told from its findings above. Every draft is about the thing the first finding is about. " +
	"Each blurb's first sentence says what that thing is before any number: its name, kind and chain, as the finding's list or the research has them. " +
	"Then the change of it that tells the story best, the most noteworthy or a newer one, with that finding's numbers and day. " +
	"Say plainly what such a kind does. " +
	"A number about anything else comes after, named for what it counts, never in the headline.\n"

// numbersText is the findings of s, the numbers a dashboard shows, as a
// story is drafted and checked from them, each with its day: those of
// the place its headline names first, see Finding, then the rest, each
// the one that stands out most first, see store.Item.Stands, and the
// newest of two that stand out alike. The judge reads at most judgeItems
// of them, so a finding cut is one that stood out less. Empty for a
// story with none. Given only the newest, a draft could not weigh the
// move that ranked the story against the days since, and the fact check
// could not back an older one a draft told, so the model chooses among
// them all, as Tim asked on 19 December 2026. Research once read the
// dashboard only as it stood that day, so from the research file alone
// none of BOB's 8 drafts had its 83 % fall in a week and none of
// Convex's 12 its 48 % rise, report of 17 December 2026. Beside a
// research file each finding is read as the judge reads it, and what
// gives way, so research at its caps still fits, is the findings but the
// first, the last first, and then the first from its end, the page it
// links to before the change it states. Alone they are read as a story's
// items are, see drafted, and nothing gives way.
func numbersText(s store.Story, items map[string]store.Item, names map[int64]Source, researched bool) (string, []yield) {
	place := Finding(s, items).Place
	var found []store.Item
	for _, id := range s.Told() {
		if it, ok := items[id]; ok && it.Kind == "finding" {
			found = append(found, it)
		}
	}
	if len(found) == 0 {
		return "", nil
	}
	slices.SortStableFunc(found, func(a, b store.Item) int {
		if (a.Place == place) != (b.Place == place) {
			if a.Place == place {
				return -1
			}
			return 1
		}
		if a.Stands != b.Stands {
			return cmp.Compare(b.Stands, a.Stands)
		}
		return b.At.Compare(a.At)
	})
	told := store.Story{Items: make([]string, len(found))}
	for i, it := range found {
		told.Items[i] = it.ID
	}
	r := drafted(len(found))
	if researched {
		r = judged
	}
	r.dated = true
	lines := storyText(told, items, names, r)
	var give []yield
	if first, rest, ok := strings.Cut(lines, "\n"); ok && researched {
		give = []yield{{text: rest, lines: true}, {text: first}}
	}
	return "The story's numbers, its findings of dashboards, each with its day:\n\n" + lines + "\n" + courseText(s), give
}

// courseText is how the number of s moved day by day, worked out by the
// app from the dashboard's own days, see store.Research.Course, empty when
// research did not read them. The drafting and the fact check both read
// it. Of the 62 moves of the briefs of 9 to 23 December 2026 with days to
// read, 21 were made by one day, 11 were a step and 10 a return to usual,
// and no draft could say so: ZKsync Era's 78 % more active addresses in a
// week was told as growth, and was one day.
func courseText(s store.Story) string {
	if found := s.Found(); found != nil && found.Course != "" {
		return "How the number moved, worked out from its daily values, so it is as sure as the number itself:\n" + found.Course + "\n\n"
	}
	return ""
}

// courseRule is what the drafting of a data story whose course is known
// is told beside numbersRule. No reason is made of what only happened at
// the same time: news of the same days was not the reason more often than
// it was, ZKsync's upgrade vote and Starknet's unlock among them.
const courseRule = "Every draft tells how the number moved, right after the change itself: the day or the days that made it, and what moved with it. " +
	"One day's jump is told as one day's jump, never as growth or a trend. " +
	"A draft tells a reason only where a source's own words say it is one: never put news or a number beside the move as if it explained it.\n"
