package memory

import (
	"os"
	"strings"
	"testing"

	"github.com/spf13/afero"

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
