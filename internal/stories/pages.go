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

// PageKind is the kind of an item whose words are the whole page it links to, as
// research read it, or that is such a page itself, in place of what a source
// gave of it. See whole.
const PageKind = "page"

const (
	// pageRunes is the most of a page that is read, all research keeps of one.
	pageRunes = 3000
	// ownPages is how many items of a story are read as their whole page, and
	// nearPages how many other pages are read beside them.
	ownPages, nearPages = 5, 3
	// pageWords is how many words a page needs to tell the news.
	pageWords = 15
)

// Nearest is the links of the pages that tell the news of s, a story of a brief
// of items, the closest first and at most nearPages: those of pages, what
// research read for it, that no item of the story links to itself. A page is as
// close as its start is in meaning to what the items of the story say, by the
// points and the line of MarkApart. That line was set on the facts of pages, and
// on whole ones it was tried on the eight stories of the test alone, where each
// page it let in was about the story. Our own earlier briefs are none: what they
// say is told already.
func Nearest(ctx context.Context, embed Embed, items []store.Item, s store.Story, pages []store.ResearchPage) ([]string, error) {
	var say, own, texts []string
	linked := map[string]bool{}
	for _, it := range items {
		told := slices.Contains(s.Told(), it.ID)
		if told {
			linked[store.PageLink(it.URL)] = true
		}
		if it.Kind == "finding" || strings.TrimSpace(meaningText(it)) == "" {
			continue
		}
		say = append(say, runes.Prefix(meaningText(it), middleRunes))
		if told && wordCount(it) > 0 && len(own) < ownItems {
			own = append(own, runes.Prefix(meaningText(it), ownRunes))
		}
	}
	if embed == nil || len(own) == 0 || len(say) < middleLeast+len(own) {
		return nil, ErrUnmeasured
	}
	pages = slices.DeleteFunc(slices.Clone(pages), func(p store.ResearchPage) bool {
		return linked[p.Link] || !strings.HasPrefix(p.Link, "https://") || len(strings.Fields(p.Text)) < pageWords
	})
	if len(pages) == 0 {
		return nil, nil
	}
	middle := min(middleOf, len(say))
	for i := range middle {
		texts = append(texts, say[i*len(say)/middle])
	}
	texts = append(texts, own...)
	at := len(texts)
	for _, p := range pages {
		texts = append(texts, runes.Prefix(p.Title+"\n"+p.Text, ownRunes))
	}
	points, err := embed(ctx, texts)
	if err != nil {
		return nil, err
	}
	if len(points) != len(texts) {
		return nil, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	centre := sumOf(points[:middle], nil, 1/float64(middle))
	story := unit(sumOf(points[middle:at], centre, 1))
	type near struct {
		link string
		is   float64
	}
	var found []near
	for i, p := range pages {
		if is := dot(story, unit(sumOf(points[at+i:at+i+1], centre, 1))); is >= ownFrom {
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

// whole is s and items as the drafting and the fact check read news: the items
// it tells with their whole pages where pages, what research kept for s, has
// them, and beside them the pages Tim's note links to and those closest to it,
// see store.Research.Near. The first item stays first, then come those with a
// page and then the newest, since a model reads only the first of many. s and
// items are as they were for a story told from numbers, for one of Tim's own,
// and where no page is kept.
func whole(s store.Story, items map[string]store.Item, pages []store.ResearchPage) (store.Story, map[string]store.Item) {
	found := s.Found()
	if found == nil || s.Own() || DataStory(s, items) {
		return s, items
	}
	kept := map[string]store.ResearchPage{}
	for _, p := range pages {
		if len(strings.Fields(p.Text)) >= pageWords {
			kept[p.Link] = p
		}
	}
	read := make(map[string]store.Item, len(items))
	for id, it := range items {
		read[id] = it
	}
	told := slices.Clone(s.Told())
	paged := map[string]bool{}
	for _, id := range told {
		it, ok := read[id]
		p, had := kept[store.PageLink(it.URL)]
		if !ok || !had || it.Kind == "finding" || len(paged) == ownPages {
			continue
		}
		// An item says more than its page where the page is a stub.
		if len(p.Text) > len(it.Text) {
			it.Kind, it.Title, it.Text, it.Linked = PageKind, p.Title, p.Text, nil
			read[id], paged[id] = it, true
		}
	}
	own := map[string]bool{}
	for _, id := range told {
		own[store.PageLink(read[id].URL)] = true
	}
	// A page Tim's note links to is the story's however far it lies, as it is
	// for MarkApart. Once research read it Write does not read it again.
	links := found.Near
	noted := NoteLinks(s.Note)
	for _, link := range slices.Backward(noted[:min(len(noted), noteLinks)]) {
		links = append([]string{store.PageLink(link)}, links...)
	}
	var near []string
	for _, link := range links {
		if p, ok := kept[link]; ok && !own[link] {
			own[link] = true
			id := "page:" + link
			read[id] = store.Item{ID: id, Kind: PageKind, URL: link, Title: p.Title, Text: p.Text}
			near = append(near, id)
		}
	}
	if len(paged)+len(near) == 0 {
		return s, items
	}
	if len(told) > 1 {
		slices.SortStableFunc(told[1:], func(a, b string) int {
			if paged[a] != paged[b] {
				if paged[a] {
					return -1
				}
				return 1
			}
			if paged[a] {
				return 0
			}
			return read[b].At.Compare(read[a].At)
		})
	}
	// Beside keeps the closest pages out of what the story itself says, like
	// the chains a hack happened on.
	s.Main, s.Items, s.Beside = "", slices.Concat(told, near), near
	return s, read
}

// onPages says s is read from whole pages, see whole.
func onPages(s store.Story, items map[string]store.Item) bool {
	return slices.ContainsFunc(s.Items, func(id string) bool { return items[id].Kind == PageKind })
}

// pagesText is what news read from whole pages is drafted from and checked
// against, and what of it gives way so the ask fits, the pages closest to it,
// the last first. Nothing in it is a sentence the model wrote but the questions
// of Tim's note, which asks says to write. What answers them may stand on a page
// about something else, and that page gives those sentences alone.
func pagesText(s store.Story, items map[string]store.Item, names map[int64]Source, asks bool) (string, []yield) {
	var w strings.Builder
	w.WriteString("The story's items:\n\n" + storyText(s, items, names, drafted(len(s.Told()))))
	var give []yield
	if len(s.Beside) > 0 {
		near := "\nOther pages that tell of it, whose words are as good:\n" + storyText(store.Story{Items: s.Beside}, items, names, judged)
		give = []yield{{text: near[1:], lines: true}}
		w.WriteString(near)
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
	}
	return w.String(), give
}
