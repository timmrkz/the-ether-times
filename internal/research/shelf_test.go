package research

import (
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"ethertimes/internal/store"
)

// shelfBriefs is the store's briefs in memory, counting the briefs read.
type shelfBriefs struct {
	mu     sync.Mutex
	ids    []string
	briefs map[string]store.Brief
	writes map[string]uint64
	read   map[string]int
	pages  map[string][]store.ResearchPage
}

// Pages is what was kept for a story of any brief.
func (s *shelfBriefs) Pages(_, story string) []store.ResearchPage { return s.pages[story] }

func (s *shelfBriefs) Briefs() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.ids), nil
}

func (s *shelfBriefs) Brief(id string) (store.Brief, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.read[id]++
	b, ok := s.briefs[id]
	if !ok {
		return store.Brief{}, errors.New("no such brief")
	}
	return b, nil
}

func (s *shelfBriefs) Writes(id string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writes[id]
}

// write puts b in place of the brief of its ID, as the store writes it.
func (s *shelfBriefs) write(b store.Brief) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.briefs[b.ID]; !ok {
		s.ids = append(s.ids, b.ID)
	}
	s.briefs[b.ID] = b
	s.writes[b.ID]++
}

// reads is the briefs read since the last call, by ID.
func (s *shelfBriefs) reads() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.read
	s.read = map[string]int{}
	return r
}

// shelfDays is 12 briefs, oldest first, each of 30 items drawn from 80
// words and 40 links, so links and words repeat between briefs, and every
// brief but the open last one ran three of its stories, each with a fact
// research found.
func shelfDays() *shelfBriefs {
	r := rand.New(rand.NewPCG(4, 0))
	word := func() string { return fmt.Sprintf("term%d", r.IntN(80)) }
	words := func(n int) string {
		w := make([]string, n)
		for i := range w {
			w[i] = word()
		}
		return strings.Join(w, " ")
	}
	s := &shelfBriefs{briefs: map[string]store.Brief{}, writes: map[string]uint64{}, read: map[string]int{}}
	for d := range 12 {
		b := store.Brief{ID: fmt.Sprintf("2026-12-%02d", d+1)}
		for i := range 30 {
			b.Items = append(b.Items, store.Item{ID: fmt.Sprint(i), URL: fmt.Sprintf("https://site.example/%d", r.IntN(40)), Title: words(5), Text: words(20)})
		}
		if d < 11 {
			for i := range 3 {
				id := fmt.Sprint("s", i)
				b.Order = append(b.Order, id)
				b.Stories = append(b.Stories, store.Story{ID: id, Headline: "Move of " + id, Note: fmt.Sprintf("Move is a network, as brief %d says.", d), Drafts: []store.Draft{{Headline: words(4), Blurb: words(12)}},
					Research: &store.Research{Facts: []store.Fact{{ID: 1, Quote: words(8), Page: fmt.Sprintf("https://fact.example/%d", r.IntN(20))}}}})
			}
		}
		s.write(b)
	}
	return s
}

// fresh is what research read before the shelf, every brief from disk.
func fresh(s *shelfBriefs, brief string) ([]Earlier, *Archive) {
	ids, _ := s.Briefs()
	at := slices.Index(ids, brief)
	if at < 0 {
		at = len(ids)
	}
	before := func(at int) func(yield func(store.Brief) bool) {
		return func(yield func(store.Brief) bool) {
			for i := at - 1; i >= 0; i-- {
				b, err := s.Brief(ids[i])
				if err == nil && !yield(b) {
					return
				}
			}
		}
	}
	earlier := EarlierFrom(before(at))
	return earlier, ArchiveFrom(before(len(ids)), earlier)
}

// sameAs fails when the shelf's earlier stories and archive differ from
// those read fresh, by every search of 40 questions.
func sameAs(t *testing.T, s *shelfBriefs, sh *Shelf, brief string) {
	t.Helper()
	earlier, a, _, err := sh.For(s, brief, day)
	if err != nil {
		t.Fatal(err)
	}
	wantEarlier, want := fresh(s, brief)
	if !reflect.DeepEqual(earlier, wantEarlier) || a.Len() != want.Len() || a.Len() == 0 {
		t.Fatalf("%d earlier stories and %d pages kept, want %d and %d", len(earlier), a.Len(), len(wantEarlier), want.Len())
	}
	if len(want.notes) == 0 || !slices.Equal(a.notes, want.notes) {
		t.Fatalf("the notes are %+v, read fresh %+v", a.notes, want.notes)
	}
	r := rand.New(rand.NewPCG(5, 0))
	for range 40 {
		q := fmt.Sprintf("term%d term%d term%d", r.IntN(80), r.IntN(80), r.IntN(80))
		if got, w := a.Search(q, 6, nil), want.Search(q, 6, nil); len(w) == 0 || !slices.EqualFunc(got, w, func(x, y Page) bool { return x.Link == y.Link && x.Title == y.Title }) {
			t.Fatalf("%q found %v, read fresh %v", q, links(got), links(w))
		}
	}
	s.reads()
}

// Research kept the archive of no run: each read every brief from disk
// twice and indexed every item again, issue 400. The shelf keeps each
// brief's part, and a run reads only its own brief, finding the same
// pages in the same order as when every brief was read again.
func TestARunReadsOnlyItsOwnBrief(t *testing.T) {
	t.Parallel()
	s := shelfDays()
	open := "2026-12-12"
	var sh Shelf
	sameAs(t, s, &sh, open)
	if _, _, _, err := sh.For(s, open, day); err != nil {
		t.Fatal(err)
	}
	if got := s.reads(); !maps.Equal(got, map[string]int{open: 1}) {
		t.Errorf("a second run read %v, want only its own brief once", got)
	}

	// A Collect adds to the open brief, and the next run finds it.
	b, _ := s.Brief(open)
	b.Items = append(b.Items, store.Item{ID: "new", URL: "https://new.example/1", Title: "Quicknode takes Google's customers"})
	s.write(b)
	sameAs(t, s, &sh, open)
	_, a, _, _ := sh.For(s, open, day)
	if got := a.Search("Quicknode", 1, nil); len(got) != 1 || got[0].Link != "https://new.example/1" {
		t.Errorf("the item a Collect added is not found: %v", links(got))
	}

	// Forget empties an older brief's items: that brief alone is read
	// again, and its words are no longer found.
	old, _ := s.Brief("2026-12-02")
	old.Items = []store.Item{{ID: "kept", URL: "https://kept.example/1", Title: "Devnet starts in Berlin"}}
	s.write(old)
	s.reads()
	if _, _, _, err := sh.For(s, open, day); err != nil {
		t.Fatal(err)
	}
	if got := s.reads(); !maps.Equal(got, map[string]int{open: 1, "2026-12-02": 1}) {
		t.Errorf("after Forget wrote one brief, a run read %v, want that one and its own", got)
	}
	sameAs(t, s, &sh, open)

	// The next brief starts: the one before is kept from then on, and
	// research of a story of an earlier brief sees what it saw.
	s.write(store.Brief{ID: "2026-12-13", Items: []store.Item{{ID: "1", URL: "https://site.example/3", Title: "term1 term2 term3"}}})
	sameAs(t, s, &sh, "2026-12-13")
	sameAs(t, s, &sh, open)
	sameAs(t, s, &sh, "2026-12-05")
}

// Two runs of research at once share the shelf, as Tim's Mac runs two.
func TestTwoRunsShareTheShelf(t *testing.T) {
	t.Parallel()
	s := shelfDays()
	var sh Shelf
	var wg sync.WaitGroup
	lens := make([]int, 8)
	for i := range lens {
		wg.Go(func() {
			_, a, _, err := sh.For(s, "2026-12-12", day)
			if err != nil {
				t.Error(err)
				return
			}
			lens[i] = a.Len()
		})
	}
	wg.Wait()
	_, want := fresh(s, "2026-12-12")
	for i, n := range lens {
		if n != want.Len() || n == 0 {
			t.Errorf("run %d had %d pages, want %d", i, n, want.Len())
		}
	}
}

// A run with the parts of 60 days of 250 items kept, the most the app
// keeps, which reads and indexes only its own brief, the newest, against
// BenchmarkArchiveFrom's build of them all. MB-kept is what the shelf
// holds in memory between runs.
func BenchmarkShelfFor(b *testing.B) {
	s := &shelfBriefs{briefs: map[string]store.Brief{}, writes: map[string]uint64{}, read: map[string]int{}}
	for d, brief := range sixtyDays() {
		brief.ID = fmt.Sprintf("day%02d", d)
		s.write(brief)
	}
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	var shelf Shelf
	brief := s.ids[len(s.ids)-1]
	if _, _, _, err := shelf.For(s, brief, day); err != nil {
		b.Fatal(err)
	}
	var after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&after)
	kept := float64(after.HeapAlloc) - float64(before.HeapAlloc)
	for b.Loop() {
		if _, _, _, err := shelf.For(s, brief, day); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(kept/1e6, "MB-kept")
}

// TestWhatOneStoryReadAnswersTheNext: research noted one sentence of a page for one
// story. Another sentence of it answers another story's question, and the page is none
// to open again.
func TestWhatOneStoryReadAnswersTheNext(t *testing.T) {
	const page = "https://fund.example/etfs"
	noted, passed := "Ondo Finance signed an agreement with Asset Management One.", "Only investors outside Japan and the United States can buy the tokenized funds."
	s := &shelfBriefs{briefs: map[string]store.Brief{}, writes: map[string]uint64{}, read: map[string]int{}, pages: map[string][]store.ResearchPage{
		"a": {{Link: page, Title: "Japanese funds on Ethereum", Text: noted + "\n" + passed}},
	}}
	s.write(store.Brief{ID: "2026-12-29", Stories: []store.Story{{ID: "a", Research: &store.Research{Facts: []store.Fact{{ID: 1, Quote: noted, Page: page}}}}}})
	s.write(store.Brief{ID: "2026-12-30"})
	_, a, _, err := new(Shelf).For(s, "2026-12-30", day)
	if err != nil {
		t.Fatal(err)
	}
	got := a.said(a.asks("Which investors can buy the tokenized funds?"), 1, 0, nil)
	if len(got) != 1 || got[0].words != passed || got[0].page.Title != "Japanese funds on Ethereum" {
		t.Errorf("memory says %+v, want the sentence nobody noted, with its page's title", got)
	}
	if found := a.Search("investors outside Japan", 5, nil); len(found) != 0 {
		t.Errorf("a search for pages to open gives %+v, whose every sentence memory has", found)
	}
}
