package quality

import (
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// A brief whose file was cut short is passed over, the first time the page
// is asked for too, and the others are on it.
func TestADamagedBriefIsPassedOver(t *testing.T) {
	t.Parallel()
	files := afero.NewMemMapFs()
	now := noon.AddDate(0, 0, 4)
	st, err := store.Open(files, "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for day := range 3 {
		at := noon.AddDate(0, 0, day)
		b, err := st.NewBrief(at, at.AddDate(0, 0, -1))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
			b.Stories, b.Order, b.Step = []store.Story{told("Fees fall")}, []string{""}, store.StepSent
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
	}
	// Its index is read before it is damaged, so the store still lists it.
	if _, err := st.BriefDays(); err != nil {
		t.Fatal(err)
	}
	path := "/app/briefs/" + ids[1] + "/brief.json"
	if ok, err := afero.Exists(files, path); !ok || err != nil {
		t.Fatalf("there is no %s: %v", path, err)
	}
	if err := afero.WriteFile(files, path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var c Counts
	page, err := c.Page(st, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Briefs) != 2 || page.Briefs[0].ID != ids[0] || page.Briefs[1].ID != ids[2] {
		t.Errorf("the page shows %+v, want the two that can be read", page.Briefs)
	}
}
