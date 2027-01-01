package research

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/graph"
	"ethertimes/internal/store"
)

// theDay is the day of the story the lens is of.
var theDay = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

const (
	toldOfButter = "Attackers drained Butter Network on Thursday. The exploit emptied 179 wallets through old approvals. Butter Network paused the router. "
	moreOfButter = "Butter Network warned the wallets of the exploit. Blockaid found the approvals in the router. "
)

// kept is an archive of pages among a thousand about other things, so that a word few pages
// have is rare in it.
func kept(pages ...Page) *Archive {
	for i := range 1000 {
		pages = append(pages, Page{Link: fmt.Sprintf("https://other.example/%d", i), At: theDay,
			Text: fmt.Sprintf("Validators%d moved the deposits%d.", i, i)})
	}
	return Join(partOf(slices.Values(pages)))
}

// seen is the pages a web is made of, in their order.
func seen(w *graph.Web) []string {
	var out []string
	for _, f := range w.Facts {
		if !slices.Contains(out, f.Page) {
			out = append(out, f.Page)
		}
	}
	return out
}

// A story sees what was told of its own affair until its day, and nothing else: what came
// later, another affair in much the same words, a change to code and what a language model
// wrote of it before would each put something into it that is not its own.
func TestAStorySeesOnlyItsOwnAffair(t *testing.T) {
	t.Parallel()
	own := Page{Link: "https://own.example/butter", At: theDay, Text: toldOfButter}
	near := Page{Link: "https://near.example/butter", At: theDay, Text: moreOfButter}
	a := kept(own, near,
		Page{Link: "https://near.example/undated", Text: moreOfButter},
		Page{Link: "https://late.example/butter", At: theDay.AddDate(0, 0, 1), Text: moreOfButter},
		Page{Link: "https://other.example/curve", At: theDay, Text: "Attackers drained Curve on Thursday. The exploit emptied 179 wallets through old approvals. Curve paused the router."},
		Page{Link: "https://github.com/butter/router/pull/1", At: theDay, Text: moreOfButter, Code: true},
		Page{Link: earlierScheme + "2026-12-23/1", At: theDay, Text: moreOfButter},
	)
	got := seen(a.Lens([]Page{own}, theDay))
	want := []string{own.Link, near.Link, "https://near.example/undated"}
	if !slices.Equal(got, want) {
		t.Errorf("the story sees %v, want %v", got, want)
	}
}

// A page that only names whom the story is about tells another affair of theirs, and one
// that touches it in passing stands behind those that tell it, a long one above all.
func TestAnAffairEndsWhereTheNextPageIsFurtherOff(t *testing.T) {
	t.Parallel()
	own := Page{Link: "https://own.example/butter", At: theDay, Text: toldOfButter}
	office := Page{Link: "https://other.example/office", At: theDay, Text: "Butter Network opened the office in Lisbon."}
	passing := Page{Link: "https://other.example/passing", At: theDay, Text: "Butter Network lost the router, says the newsletter on wallets."}
	long := Page{Link: "https://other.example/long", At: theDay, Text: moreOfButter + strings.Repeat("The newsletter covers many more topics every week. ", 400)}
	if got := seen(kept(own, office).Lens([]Page{own}, theDay)); !slices.Equal(got, []string{own.Link}) {
		t.Errorf("beside the office alone the story sees %v", got)
	}
	if got := seen(kept(own, passing).Lens([]Page{own}, theDay)); len(got) != 2 {
		t.Errorf("with nothing nearer the page that touches it is its affair, got %v", got)
	}
	pages := []Page{own, office, passing, long}
	want := []string{own.Link}
	for i := range 3 {
		pages = append(pages, Page{Link: fmt.Sprintf("https://near.example/%d", i), At: theDay, Text: toldOfButter})
		want = append(want, fmt.Sprintf("https://near.example/%d", i))
	}
	if got := seen(kept(pages...).Lens([]Page{own}, theDay)); !slices.Equal(got, want) {
		t.Errorf("the story sees %v, want %v", got, want)
	}
}

// A sentence a page repeats is told once, and a row of a table, cut off from the names of
// its columns, tells nothing.
func TestAPageTellsASentenceOnce(t *testing.T) {
	t.Parallel()
	own := Page{Link: "https://own.example/butter", At: theDay, Text: "Butter Network paused the router.\n" + store.RowMark + "Butter Network lost the vault\nButter Network paused the router."}
	if w := Join().Lens([]Page{own}, theDay); len(w.Facts) != 1 || w.Facts[0].Words != "Butter Network paused the router." {
		t.Errorf("facts %+v", w.Facts)
	}
}

// The lines research noted of a page stand beside its first lines and beside the whole of
// it, and the whole tells the most.
func TestTheLensTakesAPageWhole(t *testing.T) {
	t.Parallel()
	own := Page{Link: "https://own.example/butter", At: theDay, Text: toldOfButter}
	link := "https://near.example/butter"
	first := partOf(slices.Values([]Page{own, {Link: link, At: theDay, Text: "Butter Network warned the wallets of the exploit."}}))
	whole := partOf(slices.Values([]Page{{Link: link, At: theDay, Text: moreOfButter}}))
	whole.read = true
	a := Join(first, kept().parts[0], whole)
	w := a.Lens([]Page{own}, theDay)
	if got := seen(w); !slices.Equal(got, []string{own.Link, link}) {
		t.Fatalf("the story sees %v", got)
	}
	if !slices.ContainsFunc(w.Facts, func(f graph.Fact) bool { return f.Page == link && strings.HasPrefix(f.Words, "Blockaid") }) {
		t.Error("what only the whole page says is missing")
	}
}

// A story that names nobody has an affair too, of the things it speaks of.
func TestAStoryOfNoNameSeesItsAffair(t *testing.T) {
	t.Parallel()
	own := Page{Link: "https://own.example/miners", At: theDay, Text: "The miners face a lower difficulty. The hashrate of the miners fell."}
	a := kept(own, Page{Link: "https://near.example/miners", At: theDay, Text: "The hashrate and the difficulty fell for the miners."})
	if got := seen(a.Lens([]Page{own}, theDay)); !slices.Equal(got, []string{own.Link, "https://near.example/miners"}) {
		t.Errorf("the story sees %v", got)
	}
}

// Before anything was kept a story still has itself.
func TestAStorySeesItselfWithNothingKept(t *testing.T) {
	t.Parallel()
	own := Page{Link: "https://own.example/butter", Title: "Butter Network loses $2.8 million", At: theDay, Text: toldOfButter + "Who did it?"}
	for name, a := range map[string]*Archive{"no archive": nil, "an empty one": Join()} {
		w := a.Lens([]Page{own}, theDay)
		var said []string
		for _, f := range w.Facts {
			said = append(said, f.Words)
		}
		want := []string{"Butter Network loses $2.8 million", "Attackers drained Butter Network on Thursday.", "The exploit emptied 179 wallets through old approvals.", "Butter Network paused the router."}
		if !slices.Equal(said, want) || len(w.Bridges) == 0 {
			t.Errorf("%s: %q with %d bridges, want %q", name, said, len(w.Bridges), want)
		}
	}
}

// Of news everybody tells only the nearest pages are taken apart.
func TestAnAffairHasAnEnd(t *testing.T) {
	t.Parallel()
	own := Page{Link: "https://own.example/butter", At: theDay, Text: toldOfButter}
	pages := []Page{own}
	for i := range 40 {
		pages = append(pages, Page{Link: fmt.Sprintf("https://near.example/%d", i), At: theDay, Text: moreOfButter})
	}
	if got := seen(kept(pages...).Lens([]Page{own}, theDay)); len(got) != 1+affairMost {
		t.Errorf("%d pages, want the story's own and %d", len(got), affairMost)
	}
}
