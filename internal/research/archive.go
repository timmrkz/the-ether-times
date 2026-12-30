package research

import (
	"cmp"
	"iter"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/graph"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Archive is the words of every item the app still keeps, in every
// brief, and of the stories earlier briefs ran, sent or not, see
// EarlierFrom, in the draft each ran in with its research file, and of the
// facts found for any story, searched by research for pages
// no link leads to: the same news told in another brief, what came
// before, a number or a name an item of another story gave, and what
// Tim wrote about a thing before. It searches by words, BM25, since news retells
// a thing in its own names, and words found the answer more often than
// the embedding model on 28 questions of the user's, see
// docs/decisions/2026-12-16-research-searches-the-archive.md. It is
// joined for one run from Parts, each of one brief, which the app keeps
// between runs, so a run reads and indexes no brief but its own, see
// docs/decisions/2026-12-21-the-archive-kept-a-brief-at-a-time.md.
type Archive struct {
	parts []*Part
	// notes are what the user's notes on any story say something is, the
	// newest brief's first, see NotesOf. They are no pages: Search never
	// gives them.
	notes []Noted
	// hidden says, for each part, which of its pages an earlier part
	// holds the link of, nil for none: each link is searched once, as
	// the first part that has it kept it.
	hidden [][]bool
	// first is the page each link was kept as first: what research found on the page
	// of an item has its sentences alone, and its title and day stand there.
	first map[string]Page
	// n is the pages searched, avg their mean words, and all with what was found on
	// the others.
	n   int
	avg float64
	all int
	// graph is the facts research found for every story, see Knows.
	graph func() *graph.Graph
	// asked is the questions each brief had answered, the newest brief's first, see
	// Run.nearest.
	asked [][]Answered
}

// A Part is the pages of one piece of the archive, the items of one
// brief or the stories it ran, indexed by their words.
type Part struct {
	pages []Page
	// terms holds, for each word, the pages it is in and how often.
	terms map[string][]posting
	// lens are the words of each page, total their sum.
	lens  []int
	total int
	// links is every link the part has, the first time each, a page of
	// no words too, so a later part's page of the same link is hidden.
	links []string
	// written is how the pages write each word, see usage.
	written map[string]ways
	// facts says it is what research found, see FactsOf: sentences of the page
	// itself, which the item of the same link need not have.
	facts bool
	// read says it is the pages research read, whole, see ReadOf: their sentences are
	// asked where they stand, so no page of it is one to open.
	read bool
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

// searchDeep is the most pages a search looks at for n that skip lets
// through. A page that names what the query names shares its rarest word,
// so it stands among the best, and to read all 3,912 pages of the
// archive of 21 December 2026 for a name none holds took up to 1.2 s.
const searchDeep = 100

// partOf indexes pages, each link once, as the first page that has it,
// and a page of no words not at all, though its link still hides a later
// part's.
func partOf(pages iter.Seq[Page]) *Part {
	p := &Part{terms: map[string][]posting{}, written: map[string]ways{}}
	seen := map[string]bool{}
	// counts is one page's words, and wrote how it writes them, emptied
	// for the next, so a build of 15,000 items makes two maps rather
	// than two each.
	counts, wrote := map[string]int{}, map[string][2]bool{}
	// named is in how many pages each word is a name, as they write it: put in
	// small letters each time it would be made again for every name. here is one
	// page's, emptied for the next.
	here, named := map[string]ways{}, map[string]ways{}
	for pg := range pages {
		if pg.Link == "" || seen[pg.Link] {
			continue
		}
		seen[pg.Link] = true
		p.links = append(p.links, pg.Link)
		clear(counts)
		n := 0
		for _, part := range [...]string{pg.Title, pg.Text} {
			for _, w := range stories.Terms(part) {
				counts[w]++
				n++
			}
		}
		if n == 0 {
			continue
		}
		at := len(p.pages)
		p.pages = append(p.pages, pg)
		p.lens = append(p.lens, n)
		p.total += n
		p.write(pg, wrote, here, named)
		for w, c := range counts {
			p.terms[w] = append(p.terms[w], posting{page: at, count: c})
		}
	}
	for name, n := range named {
		low := strings.ToLower(name)
		w := p.written[low]
		w.named, w.alone = w.named+n.named, w.alone+n.alone
		p.written[low] = w
	}
	return p
}

// write counts how pg writes its words. wrote is one page's, whether it
// writes a word small and whether with a capital, emptied for the next, and
// named is added to, see partOf.
func (p *Part) write(pg Page, wrote map[string][2]bool, here, named map[string]ways) {
	clear(wrote)
	for _, text := range [...]string{pg.Title, pg.Text} {
		for w := range strings.FieldsFuncSeq(text, notLetter) {
			low := strings.ToLower(w)
			way := wrote[low]
			if w == low {
				way[0] = true
			} else {
				way[1] = true
			}
			wrote[low] = way
		}
	}
	for w, way := range wrote {
		n := p.written[w]
		if way[0] {
			n.small++
		}
		if way[1] {
			n.capital++
		}
		p.written[w] = n
	}
	// A page counts once for each name, or a post that says "this ERC" twenty
	// times would outweigh all the others.
	clear(here)
	for name, byItself := range namesIn(pg.Text) {
		n := here[name]
		n.named++
		if byItself {
			n.alone++
		}
		here[name] = n
	}
	for name, n := range here {
		in := named[name]
		in.named++
		if n.alone*2 >= n.named {
			in.alone++
		}
		named[name] = in
	}
}

// usage is how the pages of the archive write word. A page two briefs
// have counts in both, which says the same of how it is written.
func (a *Archive) usage(word string) ways {
	var out ways
	if a == nil {
		return out
	}
	for _, p := range a.parts {
		n := p.written[strings.ToLower(word)]
		out.small, out.capital, out.named, out.alone = out.small+n.small, out.capital+n.capital, out.named+n.named, out.alone+n.alone
	}
	return out
}

// ItemsOf is the part of the items of b. An item whose words Forget took
// out has no link, so it is not in it.
func ItemsOf(b store.Brief) *Part {
	return partOf(func(yield func(Page) bool) {
		for _, it := range b.Items {
			p := itemKept(it)
			p.At, p.Code = published(it), it.Code
			if !yield(p) {
				return
			}
		}
	})
}

// FactsOf is the part of the facts research found for the stories of b, in
// the brief, queued or rejected. Each page has the sentences any of the
// stories kept from it, so what one story's research answered is there for
// the next, each a fact as it stands: a row of a table that names its columns
// reads like one that lost them.
func FactsOf(b store.Brief) *Part {
	var links []string
	said, numbers := map[string][]string{}, map[string][]store.Given{}
	for _, s := range b.Stories {
		found := s.Found()
		if found == nil {
			continue
		}
		for _, f := range found.Facts {
			// An earlier brief's story is in the archive itself.
			if f.Page == "" || strings.HasPrefix(f.Page, earlierScheme) || slices.Contains(said[f.Page], f.Quote) {
				continue
			}
			if said[f.Page] == nil {
				links = append(links, f.Page)
			}
			said[f.Page] = append(said[f.Page], f.Quote)
			numbers[f.Page] = append(numbers[f.Page], f.Given...)
		}
	}
	of := pagesOf(b)
	out := partOf(func(yield func(Page) bool) {
		for _, l := range links {
			if !yield(Page{Link: l, Title: of[l].Title, At: of[l].At, Code: of[l].Code, Text: store.FactMark + strings.Join(said[l], "\n"+store.FactMark), Given: numbers[l]}) {
				return
			}
		}
	})
	out.facts = true
	return out
}

// ReadOf is the part of every page research read for a story of b, whole. What one
// story had no use for answers the next: of 57 questions left open on 24 to 29 December
// 2026, the sentences the app noted held an answer or a part of one for 7, and with the
// whole pages 11, though there are four times as many. What no question ever meets does
// no harm, so nothing guesses which sentence is worth keeping.
func ReadOf(st Kept, b store.Brief) *Part {
	out := partOf(func(yield func(Page) bool) {
		for _, s := range b.Stories {
			for _, p := range st.Pages(b.ID, s.ID) {
				if strings.HasPrefix(p.Link, earlierScheme) {
					continue
				}
				if !yield(Page{Link: p.Link, Title: oneLine(p.Title, titleMost), At: p.Day, Text: cmp.Or(p.Whole, p.Text)}) {
					return
				}
			}
		}
	})
	out.read = true
	return out
}

// titleMost is how many letters of a page's title are kept with it.
const titleMost = 300

// pagesOf is what b says of the pages its facts are of, by their links: the title and
// the day of each page research read, and of an item its own.
func pagesOf(b store.Brief) map[string]Page {
	of := map[string]Page{}
	for _, s := range b.Stories {
		if found := s.Found(); found != nil {
			for _, r := range found.Trail {
				if had := of[r.Link]; r.Title != "" || had.Title == "" {
					of[r.Link] = Page{Title: r.Title, At: r.Day}
				}
			}
		}
	}
	for _, it := range b.Items {
		p := itemKept(it)
		of[p.Link] = Page{Title: p.Title, At: published(it), Code: it.Code}
	}
	return of
}

// withTitles is b with the titles of the pages its facts are of filled in from the
// pages the app kept, for those read before a brief kept them, see store.Read.Title.
func withTitles(st Kept, b store.Brief) store.Brief {
	b.Stories = slices.Clone(b.Stories)
	for i := range b.Stories {
		found := b.Stories[i].Found()
		if found == nil || !slices.ContainsFunc(found.Trail, untitled) {
			continue
		}
		res := *found
		res.Trail = slices.Clone(res.Trail)
		for _, p := range st.Pages(b.ID, b.Stories[i].ID) {
			for j, r := range res.Trail {
				if r.Link == p.Link && untitled(r) {
					res.Trail[j].Title, res.Trail[j].Day = oneLine(p.Title, titleMost), p.Day
				}
			}
		}
		b.Stories[i].Research = &res
	}
	return b
}

// untitled says that r gave facts and its title was not kept with it.
func untitled(r store.Read) bool { return r.Facts > 0 && r.Title == "" }

// published is when it was published, zero for a finding, which is a number
// a dashboard showed and no news.
func published(it store.Item) time.Time {
	if it.Kind == "finding" {
		return time.Time{}
	}
	return it.At
}

// StoriesOf is the part of earlier stories, each read as research reads
// an earlier brief's, see Earlier.page.
func StoriesOf(earlier []Earlier) *Part {
	return partOf(func(yield func(Page) bool) {
		for _, e := range earlier {
			if !yield(e.page()) {
				return
			}
		}
	})
}

// Join is the archive of parts, searched in their order, each link as
// the first part that has it kept it: the earlier briefs' stories, then
// the items of each brief, the newest first, and then the facts found for
// their stories, since an item has the whole of its page. The pages research read come
// last, for their sentences alone.
func Join(parts ...*Part) *Archive {
	a := &Archive{parts: parts, hidden: make([][]bool, len(parts)), first: map[string]Page{}}
	seen := map[string]bool{}
	total := 0
	for i, p := range parts {
		for j, pg := range p.pages {
			if !seen[pg.Link] && !p.read {
				a.first[pg.Link] = pg
				a.n++
				total += p.lens[j]
				continue
			}
			if a.hidden[i] == nil {
				a.hidden[i] = make([]bool, len(p.pages))
			}
			a.hidden[i][j] = true
			if _, had := a.first[pg.Link]; !had {
				a.first[pg.Link] = pg
			}
		}
		for _, l := range p.links {
			seen[l] = true
		}
		for j := range p.pages {
			if a.holds(i, j) {
				a.all++
			}
		}
	}
	if a.n > 0 {
		a.avg = float64(total) / float64(a.n)
	}
	return a
}

// ArchiveFrom is the archive of the items of briefs, given newest
// first, and of the earlier briefs' stories: each link once, as the
// newest brief that has it kept it. Only earlier briefs give stories,
// as EarlierFrom bounds them, so the brief being worked on, its drafts
// not yet read by Tim, never tells research what readers were told.
func ArchiveFrom(briefs iter.Seq[store.Brief], earlier []Earlier) *Archive {
	parts := []*Part{StoriesOf(earlier)}
	var facts []*Part
	var notes []Noted
	var known []func() []graph.Fact
	var asked [][]Answered
	for b := range briefs {
		asked = append(asked, AnsweredOf(b))
		parts = append(parts, ItemsOf(b))
		facts = append(facts, FactsOf(b))
		known = append(known, KnownOf(b))
		notes = append(notes, NotesOf(b)...)
	}
	a := Join(append(parts, facts...)...)
	a.notes, a.asked = notes, asked
	a.know(known)
	return a
}

// holds says that the sentences of page j of part i count: each link is read as the
// newest brief that has it kept it, but what research read and found on it counts beside that.
func (a *Archive) holds(i, j int) bool {
	return a.hidden[i] == nil || !a.hidden[i][j] || a.parts[i].facts || a.parts[i].read
}

// know has the archive's graph made of known, once it is first asked for.
func (a *Archive) know(known []func() []graph.Fact) {
	a.graph = sync.OnceValue(func() *graph.Graph {
		var all []graph.Fact
		had := map[string]bool{}
		for _, of := range known {
			for _, f := range of() {
				if !had[f.ID] {
					had[f.ID] = true
					all = append(all, f)
				}
			}
		}
		return graph.New(all)
	})
}

// Knows is the graph of every fact research found, for any story.
func (a *Archive) Knows() *graph.Graph {
	if a == nil || a.graph == nil {
		return graph.New(nil)
	}
	return a.graph()
}

// KnownOf is the facts research found for the stories of b, as FactsOf has them,
// each taken apart once somebody first asks. Of b it holds nothing else.
func KnownOf(b store.Brief) func() []graph.Fact {
	var out []graph.Fact
	had, of := map[string]bool{}, pagesOf(b)
	for _, s := range b.Stories {
		found := s.Found()
		if found == nil {
			continue
		}
		for _, f := range found.Facts {
			id := f.Sentence().ID()
			if f.Page == "" || strings.HasPrefix(f.Page, earlierScheme) || had[id] {
				continue
			}
			had[id] = true
			out = append(out, graph.Fact{ID: id, Words: f.Quote, Page: f.Page, Title: of[f.Page].Title, Day: of[f.Page].At, Given: f.Given})
		}
	}
	return sync.OnceValue(func() []graph.Fact { return graph.TakeAll(out) })
}

// Len is how many pages the archive holds.
func (a *Archive) Len() int {
	if a == nil {
		return 0
	}
	return a.n
}

// at is the place of page j of part i in the archive's order.
func at(i, j int) int64 { return int64(i)<<32 | int64(j) }

// Search gives the n pages whose words best meet query's, the best
// first, leaving out those skip says, and none past the best searchDeep.
// A page that shares no word with the query is never given, so a question
// in words no item has finds nothing rather than the nearest of nothing.
func (a *Archive) Search(query string, n int, skip func(Page) bool) []Page {
	if a.Len() == 0 || n <= 0 {
		return nil
	}
	all := float64(a.n)
	score := map[int64]float64{}
	asked := map[string]bool{}
	for _, w := range stories.Terms(query) {
		if asked[w] {
			continue
		}
		asked[w] = true
		in := 0
		for i, p := range a.parts {
			for _, ps := range p.terms[w] {
				if a.hidden[i] == nil || !a.hidden[i][ps.page] {
					in++
				}
			}
		}
		if in == 0 {
			continue
		}
		idf := math.Log(1 + (all-float64(in)+0.5)/(float64(in)+0.5))
		for i, p := range a.parts {
			for _, ps := range p.terms[w] {
				if a.hidden[i] != nil && a.hidden[i][ps.page] {
					continue
				}
				f := float64(ps.count)
				score[at(i, ps.page)] += idf * f * (bm25K1 + 1) / (f + bm25K1*(1-bm25B+bm25B*float64(p.lens[ps.page])/a.avg))
			}
		}
	}
	found := make([]int64, 0, len(score))
	for k := range score {
		found = append(found, k)
	}
	// The page found first in the archive, the newest, wins a tie, so
	// the order never depends on the map's.
	slices.SortFunc(found, func(x, y int64) int {
		if c := cmp.Compare(score[y], score[x]); c != 0 {
			return c
		}
		return cmp.Compare(x, y)
	})
	var out []Page
	for _, k := range found[:min(len(found), searchDeep)] {
		if len(out) == n {
			break
		}
		pg := a.parts[k>>32].pages[k&(1<<32-1)]
		if skip != nil && skip(pg) {
			continue
		}
		out = append(out, pg)
	}
	return out
}

// The news of a day is what was published from newsBefore days before it
// to newsAfter after: a day's trading is told the morning after, and what
// caused it may have been out a day or two. Nothing later: what came after
// caused nothing.
const (
	newsBefore = 2
	newsAfter  = 1
)

// NewsOf is the n pages published around day whose title or text names
// what about is, the ones whose title does first, then those out nearest
// to the day, before it rather than after. It is asked by name and day,
// not by words as Search is: the number of Fraxtal's token jumped on the
// day an article told of Frax's licence, which shares no word with the
// finding, and Titan Builder's fees on the day of a forum post that names
// it in its tenth line.
func (a *Archive) NewsOf(about func(p Page) (title, text bool), day time.Time, n int) []Page {
	if a.Len() == 0 || day.IsZero() {
		return nil
	}
	from, to := day.AddDate(0, 0, -newsBefore), day.AddDate(0, 0, newsAfter+1)
	type found struct {
		page  Page
		title bool
		off   time.Duration
	}
	var all []found
	for i, p := range a.parts {
		for j, pg := range p.pages {
			if pg.At.Before(from) || !pg.At.Before(to) || a.hidden[i] != nil && a.hidden[i][j] {
				continue
			}
			title, text := about(pg)
			if !title && !text {
				continue
			}
			// The middle of the day, so a page out in it counts as near.
			all = append(all, found{pg, title, pg.At.Sub(day.Add(12 * time.Hour)).Abs()})
		}
	}
	slices.SortStableFunc(all, func(x, y found) int {
		if x.title != y.title {
			if x.title {
				return -1
			}
			return 1
		}
		return cmp.Compare(x.off, y.off)
	})
	var out []Page
	for _, f := range all[:min(len(all), n)] {
		out = append(out, f.page)
	}
	return out
}
