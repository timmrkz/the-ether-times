package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/afero"

	"ethertimes/engine/trace"
	"ethertimes/internal/store"
)

// kept is every file of the app as it stands.
func (w *world) kept() map[string]string {
	w.t.Helper()
	out := map[string]string{}
	if err := afero.Walk(w.files, "/app", func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		body, err := afero.ReadFile(w.files, path)
		out[path] = string(body)
		return err
	}); err != nil {
		w.t.Fatal(err)
	}
	return out
}

// A story is told from the posts and pages of its day, with what the user sent beside it, and every file
// of the app stays as it was.
func TestAStoryIsToldByItsLightAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var brief string
	for _, n := range []string{"one", "two", "three"} {
		brief = w.posts(n, "Vault"+n+" opened its Gate"+n+" bridge to everyone on Monday.\nThe Gate"+n+" bridge now carries a third of its money.")
		w.change(brief, func(b *store.Brief) {
			b.Stories[0].Drafts = []store.Draft{{Headline: n, Blurb: "Vault" + n + " opened its Gate" + n + " bridge."}}
			b.Step = store.StepSent
		})
	}
	before := w.kept()
	x := &Lenses{}
	told, err := x.Shine(t.Context(), w.Store, brief, "three")
	if err != nil {
		t.Fatal(err)
	}
	if len(told.Steps) == 0 || !strings.Contains(told.Blurb, "Vaultthree") || strings.Contains(told.Blurb, "Vaultone") {
		t.Errorf("it told %+v, as %q", told.Steps, told.Blurb)
	}
	if told.Sent != "Vaultthree opened its Gatethree bridge." {
		t.Errorf("what was sent is %q", told.Sent)
	}
	after := w.kept()
	if len(after) != len(before) {
		t.Errorf("the app had %d files and has %d", len(before), len(after))
	}
	for path, body := range before {
		if after[path] != body {
			t.Errorf("%s was written", path)
		}
	}
	if _, err := x.Shine(t.Context(), w.Store, brief, "gone"); err == nil {
		t.Error("a story that is gone was told")
	}
}

// A story is told from what the app knew that evening: of a page read again later what it said then, and nothing
// of one read only later, which says no day of its own.
func TestAStoryIsToldFromWhatWasKnownThen(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	page := func(link, text string) store.ResearchPage {
		return store.ResearchPage{Link: link, Title: "Vaultone", Text: text}
	}
	brief := w.posts("one", "Vaultone opened its Gateone bridge to everyone.")
	w.reads(brief, "one", page("https://a.example/vault", "Vaultone opened its Gateone bridge with forty guards."))
	later := w.posts("two", "Vaulttwo closed its Gatetwo bridge.")
	w.reads(later, "two",
		page("https://a.example/vault", "Vaultone opened its Gateone bridge with ninety guards."),
		page("https://b.example/vault", "Vaultone opened its Gateone bridge and lost robots."))
	x := &Lenses{}
	if _, err := x.Shine(t.Context(), w.Store, brief, "one"); err != nil {
		t.Fatal(err)
	}
	for word, want := range map[string]bool{"forty": true, "ninety": false, "robots": false} {
		if _, ok := x.then.Find(word); ok != want {
			t.Errorf("%q is in the memory of that evening: %v, want %v", word, ok, want)
		}
	}
}

// counted says how often each brief was read.
type counted struct {
	Kept
	read map[string]int
}

func (c counted) Brief(id string) (store.Brief, error) {
	c.read[id]++
	return c.Kept.Brief(id)
}

// Learning reads a brief no more often for having more pages in it: read again for each, it took twice as long as
// telling the stories.
func TestABriefIsNotReadAgainForEachOfItsPages(t *testing.T) {
	t.Parallel()
	reads := func(pages int) int {
		w := newWorld(t)
		brief := w.posts("one", "Vaultone opened its Gateone bridge to everyone.")
		var kept []store.ResearchPage
		for i := range pages {
			kept = append(kept, store.ResearchPage{Link: fmt.Sprintf("https://%d.example/vault", i), Title: "Vaultone", Text: "Vaultone opened its Gateone bridge to everyone."})
		}
		w.reads(brief, "one", kept...)
		st := counted{w.Store, map[string]int{}}
		if _, err := (&Lenses{}).Shine(t.Context(), st, brief, "one"); err != nil {
			t.Fatal(err)
		}
		return st.read[brief]
	}
	if few, many := reads(1), reads(20); many > few {
		t.Errorf("a brief of 20 pages was read %d times, and one of 1 page %d times", many, few)
	}
}

// Making the memory of an evening ready is five steps a page can hold beside each other, and a second story of
// that evening only looks whether more came in. None says a word of what went in.
func TestTellingSaysWhatItTook(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.posts("one", "Vaultone opened its Gateone bridge to everyone.\nIt carries money.")
	brief := w.posts("two", "Vaulttwo closed its Gatetwo bridge on Monday.\nNobody knows why.")
	heard := map[string][]map[string]any{}
	var mu sync.Mutex
	ctx := trace.NewRecorder(w.Store.Now, func(d trace.Told) {
		mu.Lock()
		defer mu.Unlock()
		if d.Outcome == trace.Running {
			return
		}
		said := map[string]any{}
		for _, f := range d.Fields {
			said[f.Key] = f.Value
		}
		heard[d.Name] = append(heard[d.Name], said)
	}).On(t.Context())
	x := &Lenses{}
	for range 2 {
		if _, err := x.Shine(ctx, w.Store, brief, "two"); err != nil {
			t.Fatal(err)
		}
	}
	for name, times := range map[string]int{"pour the news into memory": 2, "weigh the memory": 2, "gather the words into bubbles": 1, "learn how stories are told": 1, "learn how lines are built": 1, "shine a light": 2} {
		if len(heard[name]) != times {
			t.Errorf("%q was timed %d times, want %d", name, len(heard[name]), times)
		}
	}
	size := x.then.Space().Size()
	poured := heard["pour the news into memory"][0]
	if poured["words"] != int64(size.Places) || poured["knows"] != int64(size.Words) || poured["of_texts"] != int64(size.Texts) || poured["texts"] != int64(size.Texts) {
		t.Errorf("the pouring says %v of a memory of %+v", poured, size)
	}
	kept, telling := heard["weigh the memory"][0], heard["weigh the memory"][1]
	if kept["as"] != "kept" || telling["as"] != "told from" || kept["bytes"].(int64) < 4*int64(size.Places) || telling["bytes"].(int64) <= kept["bytes"].(int64) {
		t.Errorf("it weighs %v as it is kept and %v as a story is told from it", kept, telling)
	}
}

// A brief still being made takes in more posts, and each story added is told from them: kept by the day alone, the
// memory of an earlier story had none of its words.
func TestAStoryAddedToTheBriefIsToldToo(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	brief := w.posts("one", "Vaultone opened its Gateone bridge to everyone.")
	x := &Lenses{}
	if _, err := x.Shine(t.Context(), w.Store, brief, "one"); err != nil {
		t.Fatal(err)
	}
	w.change(brief, func(b *store.Brief) {
		b.Items = append(b.Items, store.Item{ID: "itwo", URL: pageOf("two"), Text: "Vaulttwo closed its Gatetwo bridge on Monday."})
		b.Stories = append(b.Stories, store.Story{ID: "two", Headline: "two", Items: []string{"itwo"}})
	})
	told, err := x.Shine(t.Context(), w.Store, brief, "two")
	if err != nil || !strings.Contains(told.Blurb, "Vaulttwo") {
		t.Errorf("it told %q, %v", told.Blurb, err)
	}
	w.change(brief, func(b *store.Brief) { b.Items[0].Text = "" })
	if _, err := x.Shine(t.Context(), w.Store, brief, "two"); err != nil {
		t.Fatal(err)
	}
	if got := x.then.Space().Size().Texts; got != 1 {
		t.Errorf("%d texts are left once the words of one of two were forgotten", got)
	}
	x.Drop()
	if x.then != nil || x.web != nil {
		t.Error("it is still held once let go of")
	}
}

// The Laboratory shows what an earlier build told until it is run again, and the page reads every list as there.
func TestAStoryToldByAnEarlierBuildIsStillShown(t *testing.T) {
	t.Parallel()
	var s Shone
	if err := json.Unmarshal([]byte(`{"steps":[{"line":"Vaultco pays."}],"information":{"glow":[[1],[2]]}}`), &s); err != nil {
		t.Fatal(err)
	}
	if s.Steps[0].Parts == nil || s.Information.Bubbles == nil || len(s.Information.Ways) != 2 || len(s.Beats) != 1 || len(s.Moves.Kinds) == 0 || s.Information.Ways[1] == nil || s.Steps[0].Line != "Vaultco pays." {
		t.Errorf("it is shown as %+v", s)
	}
}
