package memory

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// linesWith is every line of the space that says word, as its text's name and its words.
func (w *world) linesWith(word string) []string {
	n, ok := w.Information.Find(word)
	if !ok {
		return nil
	}
	var out []string
	for _, t := range w.Information.Tellings(n) {
		words := []string{t.Of + ":"}
		for _, p := range t.Places {
			words = append(words, w.Information.Spelled(p.Word()))
		}
		out = append(out, strings.Join(words, " "))
	}
	return out
}

func (w *world) pour() Poured {
	w.t.Helper()
	p, err := w.Information.Pour(w.t.Context(), w.Store)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *world) change(brief string, fn func(*store.Brief)) {
	w.t.Helper()
	if err := w.Store.UpdateBrief(brief, func(b *store.Brief) error { fn(b); return nil }); err != nil {
		w.t.Fatal(err)
	}
}

// posts is a brief of the next day with one story, whose post says text.
func (w *world) posts(id, text string) string {
	w.t.Helper()
	brief := w.day(told{id: id, words: id})
	w.change(brief, func(b *store.Brief) { b.Items[0].Text = text })
	return brief
}

// reads keeps p as what research read for story of brief.
func (w *world) reads(brief, story string, p ...store.ResearchPage) {
	w.t.Helper()
	if err := w.Store.AddPages(brief, story, p); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) holds(word string, want ...string) {
	w.t.Helper()
	if got := w.linesWith(word); !slices.Equal(got, want) {
		w.t.Errorf("%s leads to %q, want %q", word, got, want)
	}
}

func TestEveryPostAndPageIsPouredWhole(t *testing.T) {
	w := newWorld(t)
	brief := w.day(told{id: "vote", words: "a draft the model wrote of Drosera"})
	w.change(brief, func(b *store.Brief) {
		b.Items[0].Title, b.Items[0].Text = "Aave votes", "Aave votes\nThe DAO won't pay. Drosera’s team did on Dec. 3, for 5 $ETH."
		b.Items[0].Linked = []store.Linked{{URL: "https://gov.example/1", Title: "Proposal", Text: "Drosera asks"}}
		b.Items = append(b.Items,
			store.Item{ID: "data:1", Kind: "finding", URL: "https://dash.example", Text: "Drosera fees doubled"},
			store.Item{ID: "data:2", Kind: "finding", URL: "https://dash.example", Text: "Drosera users halved"},
			store.Item{ID: "pr", Kind: "merged", Code: true, URL: "https://code.example/2", Text: "Drosera: bump a version", Linked: []store.Linked{{URL: "https://code.example/3", Text: "Drosera: why to bump it"}}})
	})
	w.reads(brief, "vote", []store.ResearchPage{
		{Link: "https://docs.example/d", Title: "Docs", Text: "# What Drosera is\n|| Name | Fee\n| Drosera | 2 %"},
		{Link: "https://code.example/2", Text: "Drosera: bump a version of it"},
		{Link: "brief:2026-12-01/x", Text: "Drosera as a language model told it"},
	}...)
	w.pour()
	w.holds("drosera",
		"data:1: drosera fees doubled",
		"data:2: drosera users halved",
		"https://docs.example/d: what drosera is",
		"https://docs.example/d: drosera | 2 %",
		"https://gov.example/1: drosera asks",
		pageOf("vote")+": drosera 's team did on dec . 3 , for 5 $ eth .")
	// Small words stay, and a title said again as the first line is one line.
	w.holds("n't", pageOf("vote")+": the dao wo n't pay .")
	w.holds("votes", pageOf("vote")+": aave votes")
}

func TestOnlyWhatIsNewIsPoured(t *testing.T) {
	w := newWorld(t)
	first := w.posts("a", "Lido pays")
	if p := w.pour(); p.In != 1 || p.Out != 0 {
		t.Fatalf("%d texts went in and %d out, want the 1 there is", p.In, p.Out)
	}
	if p := w.pour(); p.In != 0 || p.Out != 0 || p.Texts != 1 {
		t.Errorf("%d texts went in and %d out of %d, want nothing done again", p.In, p.Out, p.Texts)
	}
	w.change(first, func(b *store.Brief) { b.Title = "changed" })
	if p := w.pour(); p.In != 0 || p.Out != 0 {
		t.Errorf("%d texts went in and %d out, want none for a brief whose texts stayed", p.In, p.Out)
	}
	w.posts("b", "Aave votes")
	if p := w.pour(); p.In != 1 || p.Out != 0 || p.Texts != 2 {
		t.Errorf("%d texts went in and %d out of %d, want the new one alone", p.In, p.Out, p.Texts)
	}
}

// What a page says now comes before what it said, and a teaser of it says nothing new.
func TestAPageStandsAsItWasReadLast(t *testing.T) {
	for name, c := range map[string]struct{ before, after, want string }{
		"whole after its teaser": {"Lido pays", "Lido pays 5 stakers in ether", "lido pays 5 stakers in ether"},
		"a number put right":     {"Lido pays 5 stakers", "Lido pays 6 stakers", "lido pays 6 stakers"},
		"a word taken out":       {"Lido pays all 5 stakers", "Lido pays 5 stakers", "lido pays 5 stakers"},
		"a teaser after it":      {"Lido pays 5 stakers in ether", "Lido pays", "lido pays 5 stakers in ether"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.posts("a", c.before)
			w.pour()
			w.posts("a", c.after)
			w.pour()
			w.holds("lido", pageOf("a")+": "+c.want)
			// Read in one go, as after a start, it comes to the same.
			w.Information = Information{}
			w.pour()
			w.holds("lido", pageOf("a")+": "+c.want)
		})
	}
}

// Research often reads a page with no day on it that a source told the day of.
func TestAPageHasTheDayAnyOfItsCopiesHas(t *testing.T) {
	w := newWorld(t)
	day := noon.Add(-48 * time.Hour)
	first := w.posts("a", "Lido pays")
	w.change(first, func(b *store.Brief) { b.Items[0].At = day })
	second := w.posts("b", "Aave votes")
	w.reads(second, "b", store.ResearchPage{Link: pageOf("a"), Text: "Lido pays 5 stakers"})
	w.change(second, func(b *store.Brief) {
		b.Items[0].At = day.Add(time.Hour)
		b.Items[0].Linked = []store.Linked{{URL: pageOf("b"), Text: "Aave votes on its fees"}}
	})
	w.pour()
	for word, want := range map[string]time.Time{"stakers": day, "fees": day.Add(time.Hour)} {
		n, _ := w.Information.Find(word)
		if got := w.Information.Tellings(n); len(got) != 1 || !got[0].Day.Equal(want) {
			t.Errorf("%s is told in %+v, want one line of %s", word, got, want)
		}
	}
}

// The order the news came in is kept, so what reads the space can go by it.
func TestTheNewsIsPouredInItsOrder(t *testing.T) {
	w := newWorld(t)
	brief := w.posts("a", "Lido pays today")
	w.change(brief, func(b *store.Brief) {
		b.Items[0].At = noon
		b.Items = append(b.Items, store.Item{ID: "z", At: noon.Add(-time.Hour), Text: "Lido paid before"})
	})
	w.pour()
	w.holds("lido", "z: lido paid before", pageOf("a")+": lido pays today")
}

// What research read stays read when its story was merged into another or taken out.
func TestAPageOfAStoryNoLongerInItsBriefIsPoured(t *testing.T) {
	w := newWorld(t)
	brief := w.posts("a", "Lido pays")
	w.reads(brief, "merged", store.ResearchPage{Link: "https://docs.example/d", Text: "Drosera asks"})
	w.pour()
	w.holds("drosera", "https://docs.example/d: drosera asks")
}

// After 60 days a brief keeps the words of its own stories alone, and memory forgets the others with it.
func TestWhatTheAppForgetsMemoryForgets(t *testing.T) {
	w := newWorld(t)
	old := w.day(told{id: "old", words: "old"})
	w.change(old, func(b *store.Brief) {
		b.Items[0].Text = "Alice left"
		b.Stories[0].State, b.Order = "", nil
	})
	fresh := w.day(told{id: "fresh", words: "fresh"})
	w.change(fresh, func(b *store.Brief) { b.Items[0].Text = "Bob stayed" })
	w.pour()
	w.holds("alice", pageOf("old")+": alice left")
	if _, err := w.Store.Forget(noon.Add(time.Duration(w.days) * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if p := w.pour(); p.Out != 1 {
		t.Errorf("%d texts went out, want the 1 forgotten", p.Out)
	}
	w.holds("alice")
	w.holds("bob", pageOf("fresh")+": bob stayed")
}

// The pages of a brief go by themselves where none of its items has words left.
func TestAForgottenPageLeavesMemoryToo(t *testing.T) {
	w := newWorld(t)
	old := w.day(told{id: "old", words: "old"})
	w.change(old, func(b *store.Brief) { b.Items, b.Stories, b.Order = nil, nil, nil })
	w.reads(old, "old", store.ResearchPage{Link: "https://docs.example/d", Text: "Alice left"})
	w.posts("fresh", "Bob stayed")
	w.pour()
	w.holds("alice", "https://docs.example/d: alice left")
	if _, err := w.Store.Forget(noon.Add(time.Duration(w.days) * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	w.pour()
	w.holds("alice")
}

// stopping is a store that calls stop as the brief is read for the nth time.
type stopping struct {
	*store.Store
	reads, n int
	stop     func()
}

func (s *stopping) Brief(id string) (store.Brief, error) {
	if s.reads++; s.reads == s.n {
		s.stop()
	}
	return s.Store.Brief(id)
}

func TestAStoppedPourGoesOnWithTheNext(t *testing.T) {
	w := newWorld(t)
	w.posts("a", "Lido pays")
	w.posts("b", "Aave votes")
	ctx, stop := context.WithCancel(t.Context())
	// Three briefs are looked through, and then the first with a text is read for it.
	p, err := w.Information.Pour(ctx, &stopping{Store: w.Store, n: 4, stop: stop})
	if !errors.Is(err, context.Canceled) || p.In != 0 {
		t.Errorf("%d texts went in and it ended with %v, want it stopped before the first", p.In, err)
	}
	if p := w.pour(); p.In != 2 || p.Texts != 2 {
		t.Errorf("%d texts went in of %d, want the 2 the stopped one left", p.In, p.Texts)
	}
	w.posts("c", "Maker saves")
	read := &stopping{Store: w.Store}
	if p, err := w.Information.Pour(ctx, read); !errors.Is(err, context.Canceled) || read.reads != 0 || p.Texts != 2 {
		t.Errorf("one stopped from the start read %d briefs, holds %d texts and ended with %v, want none, the 2 and stopped", read.reads, p.Texts, err)
	}
}

// A Collect and every research end in a pour, side by side.
func TestPoursAtOnceEndAsOne(t *testing.T) {
	w := newWorld(t)
	for _, id := range []string{"a", "b", "c", "d"} {
		w.posts(id, "Lido pays "+id)
	}
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if _, err := w.Information.Pour(t.Context(), w.Store); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	w.holds("lido", pageOf("a")+": lido pays a", pageOf("b")+": lido pays b", pageOf("c")+": lido pays c", pageOf("d")+": lido pays d")
}

// One brief that cannot be read costs memory its own words alone.
func TestADamagedBriefIsPassedOver(t *testing.T) {
	w := newWorld(t)
	bad := w.posts("a", "Lido pays")
	w.posts("b", "Aave votes")
	if err := afero.WriteFile(w.files, "/app/briefs/"+bad+"/"+store.BriefFile, []byte(`{"version":1,"items":"none"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	w.pour()
	w.holds("lido")
	w.holds("aave", pageOf("b")+": aave votes")
}
