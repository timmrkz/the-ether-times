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
	x := &Lenses{Information: &Information{}}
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
