package lab

import (
	"context"
	"testing"
	"time"

	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
)

// A story is drafted from its research as it is kept and from the same with who
// moved its number, one nobody worth naming moved is drafted in no way, and the
// story in the brief stays as it was.
func TestAStoryIsDraftedWithAndWithoutWhoMovedItsNumber(t *testing.T) {
	t.Parallel()
	const somebody = "The account 0xde36…e537 sent most."
	for _, c := range []struct {
		name   string
		behind data.Behind
		came   string
		read   []string
	}{
		{"somebody", data.Behind{Who: somebody, Course: data.Course{Text: "One day."}}, Told, []string{"/It rose.", somebody + "/One day."}},
		{"nobody", data.Behind{Nobody: "Many small ones did."}, Whole, nil},
		{"not known", data.Behind{Senders: "no answer"}, Told, []string{"/It rose.", "/It rose."}},
	} {
		st, brief := opened(t)
		if err := st.UpdateBrief(brief, func(b *store.Brief) error {
			b.Items = []store.Item{{ID: "f", Kind: "finding", Place: "txcount/zksync_era", At: noon}}
			b.Stories[0].Items, b.Stories[0].Note = []string{"f"}, "The drafts are weak."
			b.Stories[0].Research.Course, b.Stories[0].Research.Who = "It rose.", "what a run before found"
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		var read []string
		l := &Lab{Store: st,
			Behind: func(_ context.Context, it store.Item) data.Behind {
				if it.ID != "f" {
					t.Errorf("%s: asked who moved %q", c.name, it.ID)
				}
				return c.behind
			},
			Draft: func(_ context.Context, id string, s store.Story, _ time.Time) ([]store.Draft, error) {
				if id != brief {
					t.Errorf("%s: drafted a story of the brief %q", c.name, id)
				}
				if s.Note != "" {
					t.Errorf("%s: drafted with the note %q", c.name, s.Note)
				}
				read = append(read, s.Research.Who+"/"+s.Research.Course)
				return []store.Draft{{Headline: "Up"}}, nil
			}}
		if err := l.Run(t.Context(), []Test{{Key: "a", Cases: []Case{{No: 1, Brief: brief, Story: "s"}}, Try: tryWho}}, Kept{}, func(Kept) {}); err != nil {
			t.Fatal(err)
		}
		o := Last(st).Came["a"][0]
		if o.Came != c.came || len(o.Ways) != len(c.read) || len(read) != len(c.read) {
			t.Fatalf("%s: the story came to %+v from %q", c.name, o, read)
		}
		for i, want := range c.read {
			if len(o.Ways[i].Drafts) != 1 || o.Ways[i].Drafts[0].Headline != "Up" {
				t.Errorf("%s: %s kept the drafts %+v", c.name, o.Ways[i].Name, o.Ways[i].Drafts)
			}
			if read[i] != want || o.Ways[i].Name != []string{withoutWho, withWho}[i] {
				t.Errorf("%s: %s was drafted from %q, want %q", c.name, o.Ways[i].Name, read[i], want)
			}
		}
		b, err := st.Brief(brief)
		if err != nil || b.Stories[0].Research.Who != "what a run before found" {
			t.Errorf("%s: the test changed the story, %v", c.name, err)
		}
	}
}
