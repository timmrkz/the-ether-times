package stories

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// Every story is written one way: from what it starts from, a post, a number of
// a dashboard or the user's own note, and from the pages that tell of it, whole.
// None of it is a sentence the model wrote. Until 28 December 2026 Write read
// what research had made of a story in place of its posts: facts out of many
// pages side by side, and the core, the background and the bridges, the model's
// own sentences over them. On eight stories 17 of 32 drafts so written said
// something false, 12 of them what one of those sentences had wrong already.
// Written from the story's own pages and the three closest to them it was 3 of
// 32. That was news. The user asked for one way for all the same day, since a
// number and a post are only where a story starts. See
// docs/decisions/2026-12-28-a-story-is-written-from-its-pages.md.

// pageKind is the kind of an item that is a whole page research read, beside
// what a source gave. See whole.
const pageKind = "page"

const (
	// pageRunes is the most of a page that is read, all research keeps of one.
	pageRunes = 3000
	// ownPages is how many pages of the story's own are read whole, and nearPages
	// how many others beside them.
	ownPages, nearPages = 5, 3
	// pageWords is how many words a page needs to tell anything.
	pageWords = 15
)

// pagesOwn is the links of the pages that are the story's own, as research
// writes them, those of its items first: the page an item is, and the one that
// it shows, which a post says little without. A hack DefiLlama lists and a
// number have a dashboard for a page, which tells no news.
func pagesOwn(s store.Story, items map[string]store.Item) []string {
	var is, shows []string
	for _, id := range s.Told() {
		it, ok := items[id]
		if !ok || it.Kind == "finding" || it.Kind == "event" {
			continue
		}
		is = append(is, store.PageLink(it.URL))
		for _, l := range it.Linked {
			if l.Followed {
				shows = append(shows, store.PageLink(l.URL))
			}
		}
		if len(it.Links) == 1 {
			shows = append(shows, store.PageLink(it.Links[0]))
		}
	}
	var out []string
	for _, link := range append(is, shows...) {
		if link != "" && !slices.Contains(out, link) {
			out = append(out, link)
		}
	}
	return out
}

// startOf is what the story s starts from where none of its items says anything:
// the numbers it is told from, or the user's own headline and note.
func startOf(items []store.Item, s store.Story) []string {
	var out []string
	for _, it := range items {
		if slices.Contains(s.Told(), it.ID) && it.Kind == "finding" && len(out) < ownItems {
			out = append(out, runes.Prefix(strings.TrimSpace(it.Title+"\n"+it.Text), ownRunes))
		}
	}
	if said := strings.TrimSpace(s.Headline + "\n" + s.Note); s.Own() && said != "" {
		out = append(out, runes.Prefix(said, ownRunes))
	}
	return out
}

// Begins is what s, a story of items, starts from, for one not told yet: what its
// first items say, or its numbers, or the user's own note.
func Begins(s store.Story, items []store.Item) string {
	starts := saidOf(items, s)
	if len(starts) == 0 {
		starts = startOf(items, s)
	}
	return runes.Prefix(strings.Join(starts[:min(len(starts), 2)], " "), knownRead)
}

// Nearest is the links of the pages that tell the news of s, a story of a brief
// of items, the closest first and at most nearPages: those of pages, what
// research read for it, that are not the story's own. A page tells it when it
// answers grouping's question, whether two texts report the same event, see
// newsCloseness, so one about something else at the same project does not, however much of
// its words are the story's. Neither does one written before the news was,
// store.ToldDays before the first the story has of it: it can only tell of a
// plan, or of another event. What came before reaches the drafts as the pages of
// the news tell it, and the app joins no two events by itself. Our own earlier
// briefs are none: what they say is told already.
func Nearest(ctx context.Context, embed Embed, items []store.Item, s store.Story, pages []store.ResearchPage) ([]string, error) {
	byID := make(map[string]store.Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	own := pagesOwn(s, byID)
	// A post that is a link alone starts from the page it links to.
	var linked []string
	for _, p := range pages {
		if slices.Contains(own, p.Link) && len(strings.Fields(p.Text)) >= pageWords && len(linked) < ownItems {
			linked = append(linked, p.Title+"\n"+p.Text)
		}
	}
	began := beganOn(s, byID)
	pages = slices.DeleteFunc(slices.Clone(pages), func(p store.ResearchPage) bool {
		before := !p.Day.IsZero() && !began.IsZero() && p.Day.Before(began.AddDate(0, 0, -store.ToldDays))
		return before || slices.Contains(own, p.Link) || !strings.HasPrefix(p.Link, "https://") || len(strings.Fields(p.Text)) < pageWords
	})
	texts := make([]string, len(pages))
	for i, p := range pages {
		texts[i] = p.Title + "\n" + p.Text
	}
	at, err := newsCloseness(ctx, embed, items, s, linked, texts)
	if err != nil {
		return nil, err
	}
	type near struct {
		link string
		is   float32
	}
	var found []near
	for i, p := range pages {
		if at[i] >= tellsFrom {
			found = append(found, near{p.Link, at[i]})
		}
	}
	slices.SortStableFunc(found, func(a, b near) int { return cmp.Compare(b.is, a.is) })
	var links []string
	for _, n := range found[:min(len(found), nearPages)] {
		links = append(links, n.link)
	}
	return links, nil
}

// beganOn is when the first item of s that says its time came, zero for none.
func beganOn(s store.Story, items map[string]store.Item) time.Time {
	var began time.Time
	for _, id := range s.Told() {
		if at := items[id].At; !at.IsZero() && (began.IsZero() || at.Before(began)) {
			began = at
		}
	}
	return began
}

// whole is s and items as the drafting and the fact check read them: beside the
// items it tells the pages of its own, those the user's note links to and those
// closest to it, see store.Research.NewsPages, whole, out of pages, what research
// kept for s. given are pages of the note the ask holds already. The first item
// of news stays first, then come those of the newest day, since a model reads
// only the first of many, see newestDay. The findings of a story told from numbers have an order of their own,
// see numbersText. A story with no page is read from what it starts from.
func whole(s store.Story, items map[string]store.Item, pages []store.ResearchPage, given []store.Linked) (store.Story, map[string]store.Item) {
	kept := map[string]store.ResearchPage{}
	for _, p := range pages {
		if len(strings.Fields(p.Text)) >= pageWords {
			kept[p.Link] = p
		}
	}
	for _, l := range given {
		delete(kept, store.PageLink(l.URL))
	}
	read := make(map[string]store.Item, len(items))
	for id, it := range items {
		read[id] = it
	}
	var beside []string
	// take reads the pages at links, at most most of them, each once.
	take := func(links []string, most int) {
		for _, link := range links {
			p, ok := kept[link]
			if !ok || most == 0 {
				continue
			}
			delete(kept, link)
			most--
			id := "page:" + link
			read[id] = store.Item{ID: id, Kind: pageKind, URL: link, Title: p.Title, Text: p.Text, At: p.Day}
			beside = append(beside, id)
		}
	}
	take(pagesOwn(s, items), ownPages)
	// A page the note links to is the story's however far it lies, as it is for
	// MarkApart. Research read it, and what follows a research does not again.
	var noted []string
	for _, link := range NoteLinks(s.Note) {
		noted = append(noted, store.PageLink(link))
	}
	take(noted, noteLinks)
	if found := s.Found(); found != nil {
		// A page known to leave out whom the story is of is no page of it, however
		// close: what it tells of another would count as the story's own, see LentOf.
		take(slices.DeleteFunc(slices.Clone(found.NewsPages), func(link string) bool {
			return slices.ContainsFunc(found.Facts, func(f store.Fact) bool { return f.Page == link && len(f.Unnamed) > 0 })
		}), nearPages)
	}
	if len(beside) == 0 {
		return s, items
	}
	told := slices.Clone(s.Told())
	if !DataStory(s, items) {
		if len(told) > 1 {
			// The newest are picked first, since a model reads only the first of
			// many, and then those of one day are put in the order they were written.
			slices.SortStableFunc(told[1:], func(a, b string) int { return read[b].At.Compare(read[a].At) })
			slices.SortStableFunc(told[1:min(len(told), judgeItems)], func(a, b string) int { return newestDay(read[a].At, read[b].At) })
		}
		s.Main = ""
	}
	// Beside keeps the pages out of what the items say, like that it is a hack
	// and on which chains.
	s.Items, s.Beside = slices.Concat(told, beside), beside
	return s, read
}

// newestDay puts the later day first and what is of one day in the order it was
// written: a thread of posts read from its end told another story, since "these
// funds" in its fourth post then followed the sum of the fifth, report of 28
// December 2026.
func newestDay(a, b time.Time) int {
	const day = 24 * time.Hour
	return cmp.Or(b.UTC().Truncate(day).Compare(a.UTC().Truncate(day)), a.Compare(b))
}

// onPages says s is read from whole pages, see whole.
func onPages(s store.Story, items map[string]store.Item) bool {
	return slices.ContainsFunc(s.Beside, func(id string) bool { return items[id].Kind == pageKind })
}

// tellsAll says text has nearly every word of part: an article as its feed gave
// it, cut short, beside its page.
func tellsAll(text, part string) bool {
	has := map[string]bool{}
	for _, w := range Words(text) {
		has[w] = true
	}
	n, all := 0, Words(part)
	for _, w := range all {
		if has[w] {
			n++
		}
	}
	return n*10 >= len(all)*9
}

// ownSaid is what stands in place of the items of a story of the user's own.
const ownSaid = "Tim wrote this story himself. It has no items: what it is about is his note below, and the pages that tell of it.\n"

// knownText is what was known before the news of s, one sentence of an earlier
// part of its storyline as its page has it, "" for none, see store.Known.
func knownText(s store.Story) string {
	found := s.Found()
	if found == nil || found.Known == nil {
		return ""
	}
	k := found.Known
	before := ""
	if k.Before != "" {
		before = fmt.Sprintf("  Right before it the page says: %q\n", k.Before)
	}
	return "\n" + knownHead + "\n" + saidBy(k.Page, "", k.Day, k.Quote) + before
}

// knownHead is what stands over it.
const knownHead = "What was known before, which is not the news. Where it helps the reader, say it in one clause, as what came before:"

// sourcesText is what a story is drafted from and checked against, one way for
// every story, and what of it gives way so the ask fits: what the story starts
// from, its items, its numbers, see numbersText, or the user's note, then the
// pages that tell of it, the last of which gives way first, but never one of the
// story's own if it is the first. Nothing in it is a sentence the
// model wrote but the questions of the user's note, which asks says to write.
// What answers them may stand on a page about something else, and that page gives
// those sentences alone. After them stands what the app itself worked out: a
// hack's end on the chains its items name, see hackText, Ethereum's share of a
// part of the industry, see shareText, and that old news is old.
func sourcesText(s store.Story, items map[string]store.Item, names map[int64]Source, asks bool) (string, []yield) {
	short := make(map[string]store.Item, len(items))
	for id, it := range items {
		short[id] = it
	}
	own := pagesOwn(s, items)
	var pages strings.Builder
	first, n := 0, 0
	for _, id := range s.Beside {
		p := items[id]
		if p.Kind != pageKind {
			continue
		}
		n++
		host, _, _ := strings.Cut(strings.TrimPrefix(p.URL, "https://"), "/")
		// The words of a page stand once, and its item keeps its day, which says
		// which of two numbers is the newer.
		whose := ""
		for i, told := range s.Told() {
			if s.Own() {
				break
			}
			it := short[told]
			if store.PageLink(it.URL) == p.URL && it.Kind != "event" {
				whose = fmt.Sprintf(", the page of item %d", i+1)
				if tellsAll(p.Text, it.Text) {
					it.Text = ""
				}
			}
			it.Linked = slices.Clone(it.Linked)
			for j, l := range it.Linked {
				if store.PageLink(l.URL) == p.URL && tellsAll(p.Text, l.Text) {
					it.Linked[j].Text = ""
				}
			}
			short[told] = it
		}
		// Its day, where it says one: a page of 2025 was told as today's news,
		// report of 28 December 2026.
		of := ""
		if !p.At.IsZero() {
			of = ", published " + p.At.UTC().Format("2 January 2006")
		}
		fmt.Fprintf(&pages, "%d. %s%s%s: %s. %s\n", n, cut(host, 80), of, whose, cut(p.Title, 200), cut(p.Text, pageRunes))
		if n == 1 && slices.Contains(own, p.URL) {
			first = pages.Len()
		}
	}
	var w strings.Builder
	var give, numbers []yield
	switch {
	case s.Own():
		w.WriteString(ownSaid)
	case DataStory(s, items):
		var text string
		text, numbers = numbersText(s, items, names, n > 0)
		w.WriteString(text)
	default:
		r := drafted(len(s.Told()))
		r.dated = true
		w.WriteString("The story's items, the newest news by its day:\n\n" + storyText(s, short, names, r))
		// News with a dashboard's number among its items has what the app itself
		// worked out of that number.
		w.WriteString("\n" + courseText(s) + whoText(s))
	}
	if n > 0 {
		const head = "The pages that tell of it, whole, whose words are as good:\n"
		w.WriteString("\n" + head + pages.String())
		// The first line of what gives way goes last, see yield: the head, or the
		// end of the line of the first page where that never goes.
		if first == 0 {
			give = append(give, yield{text: head + pages.String(), lines: true})
		} else {
			give = append(give, yield{text: pages.String()[first-1:], lines: true})
		}
	}
	if found := s.Found(); found != nil {
		if is := isOf(s); is != nil {
			fmt.Fprintf(&w, "\nWhat %s is, as %s: %q\n", is.Name, isFrom(is), is.Words)
		}
		taken := map[int]bool{}
		for _, q := range found.Questions {
			var answer []store.Fact
			for _, f := range Answering(found, q) {
				if q.Asked() && !taken[f.ID] {
					answer, taken[f.ID] = append(answer, f), true
				}
			}
			if len(answer) == 0 {
				continue
			}
			w.WriteString("\n" + noteHead)
			if asks {
				w.WriteString(". It asks: " + q.Text)
			}
			w.WriteString("\n")
			writeByBeside(&w, answer)
		}
		// Why it happened, as its page says it. The sentence the model made of it
		// stays out.
		if why, ok := ReasonToTell(found); ok && !taken[why.ID] {
			w.WriteString("\n" + whyHead + ":\n")
			writeFacts(&w, []store.Fact{why})
		}
	}
	// Before is the first to give way, then what answers a question the news
	// leaves open: the news stands without them.
	before, answers := knownText(s), answersText(s, w.String())
	w.WriteString(answers + before + hackText(s, items) + shareText(s) + latestText(s))
	if answers != "" {
		give = append([]yield{{text: strings.TrimPrefix(answers, "\n"), lines: true}}, give...)
	}
	if before != "" {
		give = append([]yield{{text: before}}, give...)
	}
	return w.String(), append(give, numbers...)
}
