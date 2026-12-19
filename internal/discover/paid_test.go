package discover

import (
	"net/http"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/collect"
	"ethertimes/internal/store"
)

// What Find sources suggests of X is held to X's budget: as many more
// accounts as the month leaves room for at the rate the accounts read
// spend, less the suggestions still waiting. With none read yet, one is
// tried. A budget of nothing, or one the month will spend on its
// course, has room for none.
func TestAccountsOnXAreSuggestedAsFarAsTheBudgetHasRoom(t *testing.T) {
	t.Parallel()
	k := kinds{collect.Readers(http.DefaultClient)}
	month := "2026-12"
	for _, c := range []struct {
		name    string
		budget  string
		spent   []int64
		waiting int
		want    int
	}{
		{"none read yet", "40", nil, 0, 1},
		{"none read yet, one waiting", "40", nil, 1, 0},
		{"no budget", "0", nil, 0, 0},
		// Two accounts of half a dollar each by the 10th come to about
		// 3.25 dollars on course, leaving 6.75 of 10, room for 4 at
		// about 1.62 each, one of them waiting.
		{"room left", "10", []int64{500_000, 500_000}, 1, 3},
		{"spent on course", "3", []int64{500_000, 500_000}, 0, 0},
	} {
		st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
		if err != nil {
			t.Fatal(err)
		}
		var room map[string]int
		err = st.Update(func(d *store.Data) error {
			if err := d.SetSetting(store.XBudget, []byte(c.budget), now); err != nil {
				return err
			}
			for i, micros := range c.spent {
				d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindX, Address: "https://x.com/read" + string(rune('a'+i)), State: store.Active,
					Spent: store.Spend{Month: month, Micros: micros}})
				if err := d.Paid(store.PaidX, micros, 0, now); err != nil {
					return err
				}
			}
			for range c.waiting {
				d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindX, Address: "https://x.com/waiting", State: store.Suggested})
			}
			// A source of another kind spends nothing of X's.
			d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: "https://blog.example.org/feed.xml", State: store.Suggested})
			room = k.room(d, now)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if room[store.PaidX] != c.want {
			t.Errorf("%s: room for %d accounts, want %d", c.name, room[store.PaidX], c.want)
		}
	}
}
