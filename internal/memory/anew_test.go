package memory

import (
	"context"
	_ "embed"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ethertimes/internal/core"
	"ethertimes/internal/store"
)

// What memory tells of a story comes from its web alone, each line with how much of it one sentence has, and a story of
// the same brief is told from the same web.
//
// On the real disk, since the real news it is told from, of Wikinews, is a file of the package core.
func TestTheWebAloneTellsAStory(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../core/testdata/wikinews.txt")
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t)
	brief := ""
	for i, article := range strings.Split(string(raw), "\n\n# ")[1:] {
		about, text, _ := strings.Cut(article, "\n")
		id := "a" + strconv.Itoa(i)
		if strings.HasPrefix(about, "US Coast Guard") {
			id = "one"
		}
		if b := w.posts(id, strings.TrimSpace(text)); id == "one" {
			brief = b
		}
	}
	x := &Anew{}
	told, err := x.Tell(t.Context(), w.Store, brief, "one")
	if err != nil || !slices.ContainsFunc(told, func(l Lit) bool { return strings.Contains(strings.ToLower(l.Line), "rescue") }) {
		t.Fatalf("it told %+v, %v", told, err)
	}
	if l := told[0]; l.Says == 0 || l.Near == 0 || l.Near > l.Says || len(l.From) != 1 {
		t.Errorf("%q has %d of %d words in one sentence, of %v", l.Line, l.Near, l.Says, l.From)
	}
	web := x.web
	if _, err := x.Tell(t.Context(), w.Store, brief, "one"); err != nil || x.web != web {
		t.Errorf("a second story of the brief has a web of its own, %v", err)
	}
	if _, err := x.Tell(t.Context(), w.Store, brief, "gone"); err == nil {
		t.Error("a story that is gone was told")
	}
}

func TestALineIsHeldAgainstTheSentenceThatHasMostOfIt(t *testing.T) {
	t.Parallel()
	x := &Anew{in: map[string][]int{}}
	x.keep("far", "Emergency personnel were notified and CPR was performed on the student, without success.")
	x.keep("near", "On February 28, 18 countries signed an additional protocol to the UN Convention on the Rights of the Child.")
	got := x.held("18 countries signed an additional protocol on the student.")
	if got.Near != 5 || got.Says != 6 || got.From[0] != "near" {
		t.Errorf("%d of %d words in a sentence of %v, want 5 of 6 of near", got.Near, got.Says, got.From)
	}
}

// Memory learns from a post and a page as their source gave them, not from the start a brief holds, and a change to code
// stays out however it is kept.
func TestMemoryLearnsFromTheWholeText(t *testing.T) {
	t.Parallel()
	const start, rest = "Emergency personnel were notified.", "CPR was performed on the student, without success."
	w := newWorld(t)
	brief := w.posts("post", start)
	w.change(brief, func(b *store.Brief) {
		b.Items[0].URL = "https://news.example/post"
		b.Items = append(b.Items, store.Item{ID: "code", URL: "https://code.example/1", Text: start, Code: true})
	})
	w.reads(brief, "post", store.ResearchPage{Link: "https://news.example/page", Text: start})
	kept := []store.Text{
		{Of: "post", Kind: "post", Link: "https://news.example/post", Text: start + "\n" + rest},
		{Of: "https://news.example/page", Kind: store.TextPage, Link: "https://news.example/page", Text: start + "\n" + rest},
		{Of: "code", Kind: "post", Link: "https://code.example/1", Text: start + "\n" + rest},
	}
	if err := w.Store.AddTexts(brief, kept); err != nil {
		t.Fatal(err)
	}
	got, err := Texts(w.Store)
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{"https://news.example/post", "https://news.example/page"} {
		if text := got[store.PageLink(link)]; !slices.Contains(text, start) || !slices.Contains(text, rest) {
			t.Errorf("of %s it learns from %q", link, text)
		}
	}
	if text, in := got[store.PageLink("https://code.example/1")]; in {
		t.Errorf("it learns from a change to code, %q", text)
	}
}

// Each article is a text of its own, its title first, and the first one, whose title the set cut off, is its lines alone.
func TestEachArticleIsAText(t *testing.T) {
	t.Parallel()
	body := articles
	got := Articles(body)
	if len(got) != 3 {
		t.Fatalf("%d texts of 3 articles", len(got))
	}
	for i, first := range []string{"Kate Mara (born February 27, 1983) is an American actress.", "Hop", "Battle of Wilson's Creek"} {
		if got[i][0] != first {
			t.Errorf("article %d begins %q, want %q", i+1, got[i][0], first)
		}
	}
	if n := len(got[2]); n < 4 {
		t.Errorf("the battle has %d lines", n)
	}
}

// What is poured in beside what the app keeps is learned from too, and counted as a sentence a line may stand in.
func TestMoreIsPouredIn(t *testing.T) {
	t.Parallel()
	body := articles
	x := &Anew{More: func(context.Context) ([]core.Text, error) { return Articles(body), nil }}
	if err := x.train(t.Context(), newWorld(t).Store); err != nil {
		t.Fatal(err)
	}
	if x.More == nil {
		t.Error("training forgot what to pour in beside")
	}
	if _, ok := x.web.Find("Chappaquiddick"); !ok {
		t.Error("a word of the articles is no node")
	}
	if lit := x.held("Mara was born in Bedford, New York."); lit.Near != lit.Says {
		t.Errorf("%d of %d words stand in the one sentence", lit.Near, lit.Says)
	}
}

// articles are the first of Simple English Wikipedia, see testdata/README.md.
//
//go:embed testdata/articles.txt
var articles []byte
