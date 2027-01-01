package memory

import (
	"slices"
	"strings"
	"testing"
	"time"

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
		b.Items[0].Title, b.Items[0].Text = "Aave votes", "Aave votes\nThe DAO won't pay. Drosera’s team did, in 3 days."
		b.Items[0].Linked = []store.Linked{{URL: "https://gov.example/1", Title: "Proposal", Text: "Drosera asks"}}
		b.Items = append(b.Items,
			store.Item{ID: "data:1", Kind: "finding", URL: "https://dash.example", Text: "Drosera fees doubled"},
			store.Item{ID: "data:2", Kind: "finding", URL: "https://dash.example", Text: "Drosera users halved"},
			store.Item{ID: "pr", Kind: "merged", Code: true, URL: "https://code.example/2", Text: "Drosera: bump a version"})
	})
	if err := w.Store.AddPages(brief, "vote", []store.ResearchPage{
		{Link: "https://docs.example/d", Title: "Docs", Text: "# What Drosera is\n|| Name | Fee\n| Drosera | 2 %"},
		{Link: "https://code.example/2", Text: "Drosera: bump a version of it"},
		{Link: "brief:2026-12-01/x", Text: "Drosera as a language model told it"},
	}); err != nil {
		t.Fatal(err)
	}
	w.pour()
	w.holds("drosera",
		"data:1: drosera fees doubled",
		"data:2: drosera users halved",
		"https://docs.example/d: what drosera is",
		"https://docs.example/d: drosera | 2 %",
		"https://gov.example/1: drosera asks",
		pageOf("vote")+": drosera 's team did , in 3 days .")
	// Small words stay, and a title said again as the first line is one line.
	w.holds("n't", pageOf("vote")+": the dao wo n't pay .")
	w.holds("votes", pageOf("vote")+": aave votes")
}

func TestOnlyWhatIsNewIsPoured(t *testing.T) {
	w := newWorld(t)
	first := w.day(told{id: "a", words: "a"})
	w.change(first, func(b *store.Brief) { b.Items[0].Text = "Lido pays" })
	if p := w.pour(); p.In != 1 || p.Out != 0 {
		t.Fatalf("%d texts went in and %d out, want the 1 there is", p.In, p.Out)
	}
	if p := w.pour(); p.In != 0 || p.Out != 0 || p.Texts != 1 {
		t.Errorf("%d texts went in and %d out of %d, want nothing done again", p.In, p.Out, p.Texts)
	}
	// The same page, read whole the next day, takes the place of its teaser, and the
	// teaser read once more changes nothing.
	second := w.day(told{id: "a", words: "a"})
	w.change(second, func(b *store.Brief) { b.Items[0].Text = "Lido pays stakers" })
	if p := w.pour(); p.In != 1 || p.Out != 1 || p.Texts != 1 {
		t.Errorf("%d texts went in and %d out of %d, want the whole page for its teaser", p.In, p.Out, p.Texts)
	}
	w.change(first, func(b *store.Brief) { b.Title = "changed" })
	if p := w.pour(); p.In != 0 || p.Out != 0 {
		t.Errorf("%d texts went in and %d out, want none for a brief whose texts stayed", p.In, p.Out)
	}
	w.holds("lido", pageOf("a")+": lido pays stakers")
}

// Posts are kept 60 days, and memory may not keep them longer.
func TestWhatTheAppForgetsMemoryForgets(t *testing.T) {
	w := newWorld(t)
	old := w.day(told{id: "old", words: "old"})
	w.change(old, func(b *store.Brief) {
		b.Items[0].Text = "Alice left"
		b.Stories[0].State = ""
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
