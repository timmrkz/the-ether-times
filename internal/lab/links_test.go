package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/research"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// web is pages by their links, and counts what is asked of it, at most one page of a
// site at a time.
type web struct {
	t     *testing.T
	pages map[string]research.Page
	bad   map[string]error
	// bursts is a page its reader panics on.
	bursts string

	mu    sync.Mutex
	asked []string
	busy  map[string]bool
}

func (w *web) read(_ context.Context, link string) (research.Page, error) {
	site := siteOf(link)
	w.mu.Lock()
	if w.busy == nil {
		w.busy = map[string]bool{}
	}
	if w.busy[site] {
		w.t.Errorf("%s was asked for two pages at once", site)
	}
	w.busy[site] = true
	w.asked = append(w.asked, link)
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.busy[site] = false
		w.mu.Unlock()
	}()
	if link == w.bursts {
		panic("a fault")
	}
	if err := w.bad[link]; err != nil {
		return research.Page{}, err
	}
	p, ok := w.pages[link]
	if !ok {
		return p, sources.ErrMissing
	}
	return p, nil
}

// tryAll runs the test over cases on w.
func tryAll(t *testing.T, st *store.Store, w *web, cases ...Case) []Outcome {
	t.Helper()
	test := links
	test.Cases = cases
	l := &Lab{Store: st, Read: w.read, Wait: func(context.Context, time.Duration) error { return nil }}
	if err := l.Run(t.Context(), []Test{test}, Kept{}, func(Kept) {}); err != nil {
		t.Fatal(err)
	}
	return Last(st).Came[links.Key]
}

// labFile reads the file name of a test into out.
func labFile(t *testing.T, st *store.Store, name string, out any) {
	t.Helper()
	body, err := st.LabFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, out); err != nil {
		t.Fatalf("the file %s is %q: %v", name, body, err)
	}
}

// says is what became of each link of a case, by its round.
func says(t *testing.T, st *store.Store, no int) (linksOf, []string) {
	t.Helper()
	var is linksOf
	labFile(t, st, fmt.Sprintf("story-%d", no), &is)
	var out []string
	for _, o := range is.Links {
		what := "nothing"
		switch {
		case o.Page != "":
			what = "page"
		case o.Failed != "":
			what = "failed"
		case o.Left:
			what = "left alone"
		}
		out = append(out, o.Round+" "+strings.TrimPrefix(o.Link, "https://")+" "+what)
	}
	return is, out
}

const read, left, on, gone = "https://a.example/read", "https://b.example/left", "https://a.example/on", "https://c.example/gone"

// aWeb is the pages of a story research had read one page for and left two.
func aWeb(t *testing.T) (*web, *store.Research) {
	return &web{t: t, bad: map[string]error{}, pages: map[string]research.Page{
			read: {Title: "Read", Text: "Aave paused.", Whole: "Aave paused. It said why.", Links: []string{left, on + "?utm_source=x"}, Said: []string{"", "its own words"}},
			left: {Title: "Left", Text: "Lido voted."}, on: {Title: "On", Text: "More."}}},
		&store.Research{Trail: []store.Read{{Link: read}}, Frontier: []store.Lead{{Link: left, From: read}, {Link: gone}, {Link: "https://twitter.com/intent/tweet?x=1"}}}
}

func withStories(t *testing.T, all ...store.Story) (*store.Store, string) {
	t.Helper()
	st, brief := opened(t)
	if err := st.UpdateBrief(brief, func(b *store.Brief) error {
		b.Stories = all
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return st, brief
}

// Every link of a story is opened once in a run, read or left, then those their pages
// lead to that nobody noted. The story stays as it was, and its research is kept as it
// stood. A button to share is no link.
func TestEveryLinkOfAStoryIsOpened(t *testing.T) {
	t.Parallel()
	w, had := aWeb(t)
	st, brief := withStories(t, store.Story{ID: "s", Research: had}, store.Story{ID: "z", Research: had}, store.Story{ID: "a", Research: had}, store.Story{ID: "none"})
	before, err := st.BriefBytes(brief)
	if err != nil {
		t.Fatal(err)
	}
	came := tryAll(t, st, w, Case{No: 1, Brief: brief, Story: "s"}, Case{No: 2, Brief: brief, Nth: 1}, Case{No: 3, Brief: brief, Nth: 2}, Case{No: 4, Brief: brief, Nth: 3})
	if came[0].Came != Told || came[0].Said != "3 of 4" || came[1].Said != "3 of 4" || came[3].Came != Gone || came[3].Headline != "Story 3 of "+brief {
		t.Errorf("the cases came to %+v", came)
	}
	slices.Sort(w.asked)
	if want := []string{on, read, left, gone}; !slices.Equal(w.asked, want) {
		t.Errorf("asked for %q, want each once, %q", w.asked, want)
	}
	first, what := says(t, st, 1)
	if want := []string{"read a.example/read page", "left b.example/left page", "left c.example/gone failed", "of read a.example/on page"}; !slices.Equal(what, want) {
		t.Fatalf("the first story kept %q, want %q", what, want)
	}
	if o := first.Links[3]; first.Story != "s" || len(first.Research.Trail) != 1 || first.Drawn[roundOfRead] != 1 || o.From != read || o.Around != "its own words" {
		t.Errorf("kept %+v", first)
	}
	var p page
	if labFile(t, st, first.Links[0].Page, &p); p.Link != read || p.Whole != "Aave paused. It said why." || p.Text != "" || p.Start != len("Aave paused.") {
		t.Errorf("the page kept is %+v", p)
	}
	// The next ones by their place, without the one a case names.
	if second, _ := says(t, st, 2); second.Story != "a" || second.Links[0].Page != first.Links[0].Page {
		t.Errorf("the second story kept %+v", second)
	}
	if third, _ := says(t, st, 3); third.Story != "z" {
		t.Errorf("the third is %s", third.Story)
	}
	if after, _ := st.BriefBytes(brief); string(after) != string(before) {
		t.Error("the test changed the brief")
	}
}

// Pressed again, a page there is not asked for and never given up for a failure, one
// that failed is asked for again, and research that ended since moves no story.
func TestASecondRunKeepsThePagesOfTheFirst(t *testing.T) {
	t.Parallel()
	w, had := aWeb(t)
	st, brief := withStories(t, store.Story{ID: "m", Research: had})
	tryAll(t, st, w, Case{No: 1, Brief: brief, Nth: 1})
	if err := st.UpdateBrief(brief, func(b *store.Brief) error {
		b.Stories = append(b.Stories, store.Story{ID: "a", Research: had})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.asked, w.bad[read] = nil, sources.ErrLimited
	w.pages[gone] = research.Page{Text: "It is back."}
	came := tryAll(t, st, w, Case{No: 1, Brief: brief, Nth: 1}, Case{No: 2, Brief: brief, Nth: 2})
	if later, _ := says(t, st, 2); later.Story != "a" {
		t.Errorf("the story researched since is %s", later.Story)
	}
	if is, _ := says(t, st, 1); is.Story != "m" || came[0].Said != "4 of 4" || !slices.Equal(w.asked, []string{gone}) {
		t.Errorf("the second run was of %s, %s, and asked for %q", is.Story, came[0].Said, w.asked)
	}
}

// A site that takes no more requests is waited for once and then left alone, one that
// refuses after three pages in a row. The next story asks the second again and the first
// not for a while. A fault in a
// reader costs its page alone.
func TestASiteThatRefusesIsLeftAlone(t *testing.T) {
	t.Parallel()
	const ok = "https://ok.example/1"
	w := &web{t: t, bad: map[string]error{}, pages: map[string]research.Page{ok: {Text: "Words."}}, bursts: "https://ok.example/2"}
	var had, next store.Research
	for i := range 5 {
		limited, refused := fmt.Sprintf("https://limited.example/%d", i), fmt.Sprintf("https://refused.example/%d", i)
		w.bad[limited], w.bad[refused] = sources.ErrLimited, sources.ErrRefused
		had.Frontier = append(had.Frontier, store.Lead{Link: limited}, store.Lead{Link: refused})
	}
	// Pages that answer with nothing to read are no refusal.
	for i := range 4 {
		empty := fmt.Sprintf("https://empty.example/%d", i)
		w.bad[empty] = errors.New("it holds no words of its own")
		had.Frontier = append(had.Frontier, store.Lead{Link: empty})
	}
	had.Frontier = append(had.Frontier, store.Lead{Link: w.bursts}, store.Lead{Link: ok})
	next.Frontier = []store.Lead{{Link: "https://refused.example/9"}, {Link: ok}, {Link: "https://limited.example/9"}}
	w.pages["https://refused.example/9"] = research.Page{Text: "Open again."}
	st, brief := withStories(t, store.Story{ID: "s", Research: &had}, store.Story{ID: "t", Research: &next})
	tryAll(t, st, w, Case{No: 1, Brief: brief, Story: "s"}, Case{No: 2, Brief: brief, Story: "t"})
	_, what := says(t, st, 1)
	count := func(site, came string) int {
		n := 0
		for _, s := range what {
			if strings.HasPrefix(s, "left "+site) && strings.HasSuffix(s, came) {
				n++
			}
		}
		return n
	}
	if count("limited", "failed") != 1 || count("limited", "alone") != 4 || count("refused", "failed") != 3 || count("refused", "alone") != 2 || count("empty", "failed") != 4 || count("ok", "failed") != 1 || count("ok", "page") != 1 {
		t.Errorf("the links came to %q", what)
	}
	if _, what := says(t, st, 2); what[0] != "left refused.example/9 page" || what[2] != "left limited.example/9 left alone" {
		t.Errorf("the next story's came to %q", what)
	}
}

// A story none of whose pages opens failed, so it is seen that nothing was found out.
func TestAStoryWithNoPageFailed(t *testing.T) {
	t.Parallel()
	st, brief := withStories(t, store.Story{ID: "s", Research: &store.Research{Trail: []store.Read{{Link: gone}}}})
	if came := tryAll(t, st, &web{t: t}, Case{No: 1, Brief: brief, Story: "s"}); came[0].Came != Failed || came[0].Why == "" {
		t.Errorf("it came to %+v", came[0])
	}
}

// The test asks no language model, so research goes on while a story's links are opened.
func TestOpeningLinksHoldsUpNoResearch(t *testing.T) {
	t.Parallel()
	w, had := aWeb(t)
	st, brief := withStories(t, store.Story{ID: "s", Research: had})
	free := false
	test := links
	test.Cases = []Case{{No: 1, Brief: brief, Story: "s"}}
	l := &Lab{Store: st, Wait: func(context.Context, time.Duration) error { return nil },
		Turn: func(context.Context) (func(), error) { return func() { free = true }, nil },
		Read: func(ctx context.Context, link string) (research.Page, error) {
			if !free {
				t.Error("a page was opened with the turn of research held")
			}
			return w.read(ctx, link)
		}}
	if err := l.Run(t.Context(), []Test{test}, Kept{}, func(Kept) {}); err != nil {
		t.Fatal(err)
	}
}

// Every case of the build has a number of its own and a story.
func TestTheCasesOfLinks(t *testing.T) {
	t.Parallel()
	had := map[int]bool{}
	for _, c := range links.Cases {
		if had[c.No] || c.No < 1 || c.Brief == "" || (c.Story == "") == (c.Nth == 0) {
			t.Errorf("the case %+v", c)
		}
		had[c.No] = true
	}
}
