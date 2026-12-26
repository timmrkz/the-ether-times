package review

import (
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Every row says the one place its story came from: a dashboard's
// numbers, a post Tim bookmarked on X, whatever it is about and whatever
// else is in the story, or the news. A story with no items, Tim's own,
// is news.
func TestEveryRowSaysWhereItsStoryCameFrom(t *testing.T) {
	t.Parallel()
	finding := func(it *store.Item) { it.Kind = "finding" }
	marked := func(it *store.Item) { it.Bookmarked = true }
	r, brief := briefOf(t)
	var marks int64
	if err := r.Store.Update(func(d *store.Data) error {
		marks = d.NewID()
		d.Sources = append(d.Sources, &store.Source{ID: marks, Kind: store.KindBookmarks})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		want  string
		items []func(*store.Item)
	}{
		"post":            {stories.KindNews, []func(*store.Item){func(*store.Item) {}}},
		"numbers":         {stories.KindData, []func(*store.Item){finding}},
		"news-numbers":    {stories.KindData, []func(*store.Item){func(*store.Item) {}, finding}},
		"waits":           {stories.KindBookmark, []func(*store.Item){marked}},
		"taken":           {stories.KindBookmark, []func(*store.Item){func(it *store.Item) { it.ByBookmark = true }}},
		"from-the-source": {stories.KindBookmark, []func(*store.Item){func(it *store.Item) { it.Source = marks }}},
		"marked-numbers":  {stories.KindBookmark, []func(*store.Item){marked, finding}},
		"numbers-marked":  {stories.KindBookmark, []func(*store.Item){finding, marked}},
		"own-mine":        {stories.KindNews, nil},
	}
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for id, c := range cases {
			s := store.Story{ID: id, Headline: id, Note: id}
			for i, set := range c.items {
				it := store.Item{ID: id + string(rune('0'+i)), Title: id}
				set(&it)
				b.Items, s.Items = append(b.Items, it), append(s.Items, it.ID)
			}
			b.Stories = append(b.Stories, s)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, row := range today(t, r, brief).LeftOut {
		got[row.ID] = row.Kind
	}
	for id, c := range cases {
		if got[id] != c.want {
			t.Errorf("%s came from %q, want %q", id, got[id], c.want)
		}
	}
}

// A story whose item had its words taken out, and its headline with
// them, says so on its row rather than standing blank, and a story whose
// item still has its words keeps its headline. See store.Forget.
func TestAStoryWhoseWordsWereTakenOutSaysSo(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"))
	err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items[1] = store.Item{ID: b.Items[1].ID, Source: b.Items[1].Source, At: b.Items[1].At, Kind: b.Items[1].Kind}
		for i := range b.Stories {
			b.Stories[i].Headline = ""
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, row := range today(t, r, brief).InBrief {
		got[row.ID] = row.Headline
	}
	if got["b"] != Forgotten || got["a"] == Forgotten {
		t.Errorf("headlines %q, want only b's words said removed", got)
	}
}
