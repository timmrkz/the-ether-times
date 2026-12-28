package stories

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// News is written from the pages that tell it, whole, and not from what the
// model wrote of them. Until 28 December 2026 Write read what research had made
// of a story in place of its posts: facts out of many pages side by side, and
// the core, the background and the bridges, the model's own sentences over them.
// On eight stories 17 of 32 drafts so written said something false, 12 of them
// what one of those sentences had wrong already. Written from the story's own
// pages and the three closest to them it was 3 of 32. See
// docs/decisions/2026-12-28-news-is-written-from-its-pages.md.

// pageKind is the kind of an item that is a whole page research read, beside
// what a source gave. See whole.
const pageKind = "page"

const (
	// pageRunes is the most of a page that is read, all research keeps of one.
	pageRunes = 3000
	// ownPages is how many pages of the story's own are read whole, and nearPages
	// how many others beside them.
	ownPages, nearPages = 5, 3
	// pageWords is how many words a page needs to tell the news, and wholeWords
	// how many all of them do to be read in place of what research found: four
	// drafts written from fewer have to make something up.
	pageWords, wholeWords = 15, 150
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

// Nearest is the links of the pages that tell the news of s, a story of a brief
// of items, the closest first and at most nearPages: those of pages, what
// research read for it, that are not the story's own. A page is as close as its
// start is in meaning to what the items of the story say, by the measure and the
// line of MarkApart. That line was set on the facts of pages, and on whole ones
// it was tried on the eight stories of the test alone, where each page it let in
// was about the story. Our own earlier briefs are none: what they say is told
// already.
func Nearest(ctx context.Context, embed Embed, items []store.Item, s store.Story, pages []store.ResearchPage) ([]string, error) {
	byID := make(map[string]store.Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	own := pagesOwn(s, byID)
	pages = slices.DeleteFunc(slices.Clone(pages), func(p store.ResearchPage) bool {
		return slices.Contains(own, p.Link) || !strings.HasPrefix(p.Link, "https://") || len(strings.Fields(p.Text)) < pageWords
	})
	texts := make([]string, len(pages))
	for i, p := range pages {
		texts[i] = runes.Prefix(p.Title+"\n"+p.Text, ownRunes)
	}
	story, at, err := measured(ctx, embed, items, s, texts)
	if err != nil {
		return nil, err
	}
	type near struct {
		link string
		is   float64
	}
	var found []near
	for i, p := range pages {
		if is := dot(story, at[i]); is >= ownFrom {
			found = append(found, near{p.Link, is})
		}
	}
	slices.SortStableFunc(found, func(a, b near) int { return cmp.Compare(b.is, a.is) })
	var links []string
	for _, n := range found[:min(len(found), nearPages)] {
		links = append(links, n.link)
	}
	return links, nil
}

// whole is s and items as the drafting and the fact check read news: beside the
// items it tells the pages of its own, those the user's note links to and those
// closest to it, see store.Research.NewsPages, whole, out of pages, what research
// kept for s. given are pages of the note the ask holds already. The first item
// stays first, then come the newest, since a model reads only the first of many.
//
// s and items are as they were, and Write reads what research found, for a story
// told from numbers, for one of the user's own, where no run picked its pages,
// and where they say too little.
func whole(s store.Story, items map[string]store.Item, pages []store.ResearchPage, given []store.Linked) (store.Story, map[string]store.Item) {
	found := s.Found()
	if found == nil || !found.NewsPicked || s.Own() || DataStory(s, items) {
		return s, items
	}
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
	words := 0
	// take reads the pages at links, at most most of them, each once.
	take := func(links []string, most int) {
		for _, link := range links {
			p, ok := kept[link]
			if !ok || most == 0 {
				continue
			}
			delete(kept, link)
			most--
			words += len(strings.Fields(p.Text))
			id := "page:" + link
			read[id] = store.Item{ID: id, Kind: pageKind, URL: link, Title: p.Title, Text: p.Text}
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
	// A page known to leave out whom the story is of is no page of it, however
	// close: what it tells of another would count as the story's own, see LentOf.
	take(slices.DeleteFunc(slices.Clone(found.NewsPages), func(link string) bool {
		return slices.ContainsFunc(found.Facts, func(f store.Fact) bool { return f.Page == link && len(f.Unnamed) > 0 })
	}), nearPages)
	told := slices.Clone(s.Told())
	for _, id := range told {
		it := read[id]
		if p, ok := read["page:"+store.PageLink(it.URL)]; !ok || !tellsAll(p.Text, it.Text) {
			words += wordCount(it)
		}
	}
	if len(beside) == 0 || words < wholeWords {
		return s, items
	}
	if len(told) > 1 {
		slices.SortStableFunc(told[1:], func(a, b string) int { return read[b].At.Compare(read[a].At) })
	}
	// Beside keeps the pages out of what the items say, like that it is a hack
	// and on which chains.
	s.Main, s.Items, s.Beside = "", slices.Concat(told, beside), beside
	return s, read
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

// pagesText is what news read from whole pages is drafted from and checked
// against, and what of it gives way so the ask fits: the pages, the last first,
// but never the first, which is the story's own. Nothing in it is a sentence the
// model wrote but the questions of the user's note, which asks says to write.
// What answers them may stand on a page about something else, and that page gives
// those sentences alone.
func pagesText(s store.Story, items map[string]store.Item, names map[int64]Source, asks bool) (string, []yield) {
	short := make(map[string]store.Item, len(items))
	for id, it := range items {
		short[id] = it
	}
	var pages strings.Builder
	first := 0
	for i, id := range s.Beside {
		p := items[id]
		host, _, _ := strings.Cut(strings.TrimPrefix(p.URL, "https://"), "/")
		// The words of a page stand once, and its item keeps its day, which says
		// which of two numbers is the newer.
		whose := ""
		for n, told := range s.Told() {
			it := short[told]
			if store.PageLink(it.URL) == p.URL && it.Kind != "event" {
				whose = fmt.Sprintf(", the page of item %d", n+1)
				if tellsAll(p.Text, it.Text) {
					it.Text = ""
				}
			}
			it.Linked = slices.Clone(it.Linked)
			for j, l := range it.Linked {
				if store.PageLink(l.URL) == p.URL {
					it.Linked[j].Text = ""
				}
			}
			short[told] = it
		}
		fmt.Fprintf(&pages, "%d. %s%s: %s. %s\n", i+1, cut(host, 80), whose, cut(p.Title, 200), cut(p.Text, pageRunes))
		if i == 0 {
			first = pages.Len()
		}
	}
	n := len(s.Told())
	r := drafted(n)
	r.dated = true
	var w strings.Builder
	w.WriteString("The story's items, the newest news by its day:\n\n" + storyText(s, short, names, r))
	w.WriteString("\nThe pages that tell of it, whole, whose words are as good:\n\n" + pages.String())
	give := []yield{{text: pages.String()[first:], lines: true}}
	// News with a dashboard's number among its items has what the app itself
	// worked out of that number.
	w.WriteString("\n" + courseText(s) + whoText(s))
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
		// Why it happened, as its page says it, from a page about the story known
		// to name whom it is of. The bridge the model made of it stays out.
		if why, ok := found.Why(); ok && !taken[why.ID] && !why.Apart && why.Unnamed != nil && len(why.Unnamed) == 0 {
			w.WriteString("\n" + whyHead + ":\n")
			writeFacts(&w, []store.Fact{why})
		}
	}
	return w.String(), give
}
