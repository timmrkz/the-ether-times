package lab

import (
	"context"
	"testing"
	"time"

	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
)

// A move is drafted without who moved it and with it, from a story of its own
// that no brief gets, and one where nothing worth naming appeared is drafted in
// no way.
func TestAMoveIsDraftedWithAndWithoutWhatAppeared(t *testing.T) {
	t.Parallel()
	const somebody = "About 350k transactions went to 2 contracts."
	for _, c := range []struct {
		name       string
		behind     data.Behind
		came, said string
		read       []string
	}{
		{"somebody", data.Behind{Who: somebody, Course: data.Course{Text: "One day."}}, Told, somebody, []string{"/One day.", somebody + "/One day."}},
		{"nobody", data.Behind{Nobody: "Many small ones did."}, Whole, "Many small ones did.", nil},
		{"not known", data.Behind{Senders: "no answer"}, Whole, "Not known: no answer", nil},
	} {
		st, brief := opened(t)
		var read []string
		l := &Lab{Store: st,
			Behind: func(_ context.Context, it store.Item) data.Behind {
				if it.Place != "txcount/fraxtal" || it.Title != "Weekly transactions on Fraxtal up 1004 % in a week" || it.Text != "Weekly transactions on Fraxtal was 5.34 million on 27 December 2026. A week before: 483k, +1004 %." {
					t.Errorf("%s: asked who moved %+v", c.name, it)
				}
				return c.behind
			},
			Draft: func(_ context.Context, id string, s store.Story, told store.Item, day time.Time) ([]store.Draft, error) {
				if id != brief || len(s.Items) != 1 || s.Items[0] != told.ID || !day.Equal(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)) {
					t.Errorf("%s: drafted %+v of the brief %q on %v", c.name, s, id, day)
				}
				read = append(read, s.Research.Who+"/"+s.Research.Course)
				return []store.Draft{{Headline: "Up"}}, nil
			}}
		if err := l.Run(t.Context(), []Test{{Key: "a", Cases: []Case{{No: 2, Brief: brief, Story: "s"}}, Try: tryHour}}, Kept{}, func(Kept) {}); err != nil {
			t.Fatal(err)
		}
		o := Last(st).Came["a"][0]
		if o.Came != c.came || o.Said != c.said || o.Headline != "Weekly transactions on Fraxtal up 1004 % in a week" || len(o.Ways) != len(c.read) || len(read) != len(c.read) {
			t.Fatalf("%s: the move came to %+v from %q", c.name, o, read)
		}
		for i, want := range c.read {
			if len(o.Ways[i].Drafts) != 1 || o.Ways[i].Drafts[0].Headline != "Up" || read[i] != want || o.Ways[i].Name != []string{withoutHour, withHour}[i] {
				t.Errorf("%s: %s was drafted from %q, want %q, and kept %+v", c.name, o.Ways[i].Name, read[i], want, o.Ways[i].Drafts)
			}
		}
	}
}
