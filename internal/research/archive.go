package research

import (
	"cmp"
	"iter"
	"math"
	"slices"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Archive is the words of every item the app still keeps, in every
// brief, and of the stories earlier briefs ran, sent or not, see
// EarlierFrom, in the draft each ran in with its research file,
// searched by research for pages
// no link leads to: the same news told in another brief, what came
// before, a number or a name an item of another story gave, and what
// Tim wrote about a thing before. It searches by words, BM25, since news retells
// a thing in its own names, and words found the answer more often than
// the embedding model on 28 questions of the user's, see
// docs/decisions/2026-12-16-research-searches-the-archive.md. It is
// built for one run and kept nowhere.
type Archive struct {
	pages []Page
	// terms holds, for each word, the pages it is in and how often.
	terms map[string][]posting
	// lens are the words of each page, avg their mean.
	lens []int
	avg  float64
}

// posting is one page a word is in, and how often it is there.
type posting struct {
	page, count int
}

// BM25's two numbers, as its authors give them: how soon a word said
// again stops adding, and how much a long page is held to its length.
const (
	bm25K1 = 1.2
	bm25B  = 0.75
)

// ArchiveFrom is the archive of the items of briefs, given newest
// first, and of the earlier briefs' stories: each link once, as the
// newest brief that has it kept it. An item whose words Forget took out
// has no link, so it is not in it. A story is read as research reads an
// earlier brief's, see Earlier.page. Only earlier briefs give stories,
// as EarlierFrom bounds them, so the brief being worked on, its drafts
// not yet read by Tim, never tells research what readers were told.
func ArchiveFrom(briefs iter.Seq[store.Brief], earlier []Earlier) *Archive {
	a := &Archive{terms: map[string][]posting{}}
	seen := map[string]bool{}
	// counts is one page's words, emptied for the next, so a build of
	// 15,000 items makes one map rather than one each.
	counts := map[string]int{}
	total := 0
	add := func(p Page) {
		if p.Link == "" || seen[p.Link] {
			return
		}
		seen[p.Link] = true
		clear(counts)
		n := 0
		for _, part := range [...]string{p.Title, p.Text} {
			for _, w := range stories.Terms(part) {
				counts[w]++
				n++
			}
		}
		if n == 0 {
			return
		}
		at := len(a.pages)
		a.pages = append(a.pages, p)
		a.lens = append(a.lens, n)
		total += n
		for w, c := range counts {
			a.terms[w] = append(a.terms[w], posting{page: at, count: c})
		}
	}
	for _, e := range earlier {
		add(e.page())
	}
	for b := range briefs {
		for _, it := range b.Items {
			add(Page{Link: clean(it.URL), Title: it.Title, Text: itemText(it), Links: it.Links})
		}
	}
	if len(a.pages) > 0 {
		a.avg = float64(total) / float64(len(a.pages))
	}
	return a
}

// Len is how many pages the archive holds.
func (a *Archive) Len() int {
	if a == nil {
		return 0
	}
	return len(a.pages)
}

// Search gives the n pages whose words best meet query's, the best
// first, leaving out those skip says. A page that shares no word with
// the query is never given, so a question in words no item has finds
// nothing rather than the nearest of nothing.
func (a *Archive) Search(query string, n int, skip func(link string) bool) []Page {
	if a.Len() == 0 || n <= 0 {
		return nil
	}
	all := float64(len(a.pages))
	score := map[int]float64{}
	asked := map[string]bool{}
	for _, w := range stories.Terms(query) {
		if asked[w] {
			continue
		}
		asked[w] = true
		in := a.terms[w]
		if len(in) == 0 {
			continue
		}
		idf := math.Log(1 + (all-float64(len(in))+0.5)/(float64(len(in))+0.5))
		for _, p := range in {
			f := float64(p.count)
			score[p.page] += idf * f * (bm25K1 + 1) / (f + bm25K1*(1-bm25B+bm25B*float64(a.lens[p.page])/a.avg))
		}
	}
	found := make([]int, 0, len(score))
	for at := range score {
		found = append(found, at)
	}
	// The page found first in the archive, the newest, wins a tie, so
	// the order never depends on the map's.
	slices.SortFunc(found, func(x, y int) int {
		if c := cmp.Compare(score[y], score[x]); c != 0 {
			return c
		}
		return cmp.Compare(x, y)
	})
	var out []Page
	for _, at := range found {
		if len(out) == n {
			break
		}
		if skip != nil && skip(a.pages[at].Link) {
			continue
		}
		out = append(out, a.pages[at])
	}
	return out
}
