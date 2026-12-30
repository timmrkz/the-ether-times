package review

import (
	"slices"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// bookmark marks the first item of each story of ids as a post Tim
// bookmarked.
func bookmark(t *testing.T, r *Review, brief string, ids ...string) {
	t.Helper()
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for _, id := range ids {
			s, err := story(b, id)
			if err != nil {
				return err
			}
			for i := range b.Items {
				if b.Items[i].ID == s.Items[0] {
					b.Items[i].Bookmarked = true
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// Every story with a post Tim bookmarked is taken into the brief, on
// top of those not done and over the app's own picks: one the judge scored lowest, one set
// aside, one about another chain, one in Queued and one he rejected
// before, since the bookmark is the newer word. One in the brief stays
// where it is. Each bookmark counts once: a story he takes back with Z,
// or rejects after, stays out.
func TestAStoryWithABookmarkedPostIsTakenIntoTheBrief(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "best", Score: 5}, store.Story{ID: "weak", Score: 1}, store.Story{ID: "aside", Aside: true},
		store.Story{ID: "solana", Score: 2, Elsewhere: true}, store.Story{ID: "waits", Score: 4}, store.Story{ID: "no", Score: 3},
		store.Story{ID: "in", Score: 4}, store.Story{ID: "plain", Score: 1})
	if err := r.Queue(brief, "waits"); err != nil {
		t.Fatal(err)
	}
	if err := r.Reject(brief, "no"); err != nil {
		t.Fatal(err)
	}
	if err := r.TakeIn(brief, "in"); err != nil {
		t.Fatal(err)
	}
	picks := []string{"weak", "aside", "solana", "waits", "no"}
	bookmark(t, r, brief, append([]string{"in"}, picks...)...)
	least(t, r, 7)
	if in, err := r.TakeBookmarked(brief); err != nil || !slices.Equal(in, picks) {
		t.Fatalf("took in %v, %v, want the bookmarked %v", in, err, picks)
	}
	if q, err := r.AutoQueue(brief, 7); err != nil || !slices.Equal(q.Brief, []string{"best"}) {
		t.Fatalf("then took in %+v, %v, want best", q, err)
	}
	want := append(slices.Clone(picks), "best", "in")
	if got := today(t, r, brief); !slices.Equal(ids(got.InBrief), want) {
		t.Errorf("Brief holds %v, want %v", ids(got.InBrief), want)
	}
	all := acts(t, r)
	if n := len(all); n < 6 || all[n-6].Act != store.ActBookmark || all[n-6].Story != "weak" || all[n-2].Act != store.ActBookmark {
		t.Errorf("the log ends %+v", all)
	}
	// Z takes back the app's pick and then the last bookmark.
	for range 2 {
		if undone, err := r.Undo(brief); err != nil || !undone.Did() {
			t.Fatalf("Z did %v, %v", undone, err)
		}
	}
	for _, id := range []string{"in", "weak"} {
		if err := r.Reject(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	least(t, r, 0)
	if in, err := r.TakeBookmarked(brief); err != nil || len(in) != 0 {
		t.Errorf("after he took them out the app took in %v, %v", in, err)
	}
	for _, id := range []string{"no", "in", "weak"} {
		if g := groupOf(t, r, brief, id); g != GroupLeftOut {
			t.Errorf("%s is in %s, want Rejected", id, g)
		}
	}
}

// What Tim bookmarked goes under the stories done, a bookmarked one done
// itself among them, and the app's own picks go under it. One Tim did
// something with since, a note while the judge worked, is his like any
// other, and the app's picks go over it.
func TestABookmarkedStoryGoesUnderTheDone(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "open", Score: 4}, store.Story{ID: "done", Score: 4}, store.Story{ID: "one", Score: 1},
		store.Story{ID: "checked", Score: 4}, store.Story{ID: "two", Score: 1}, store.Story{ID: "best", Score: 5})
	for _, do := range []func() error{
		func() error { return r.TakeIn(brief, "open") },
		func() error { return r.TakeIn(brief, "done") },
		func() error { return r.Accept(brief, "done") },
		func() error { return r.Queue(brief, "checked") },
		func() error { return r.Accept(brief, "checked") },
	} {
		if err := do(); err != nil {
			t.Fatal(err)
		}
	}
	bookmark(t, r, brief, "one", "checked", "two")
	least(t, r, 6)
	if _, err := r.TakeBookmarked(brief); err != nil {
		t.Fatal(err)
	}
	if err := r.Note(brief, "two", "Ask who pays."); err != nil {
		t.Fatal(err)
	}
	if err := r.NoteDone(brief, "two"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AutoQueue(brief, 7); err != nil {
		t.Fatal(err)
	}
	if got, want := ids(today(t, r, brief).InBrief), []string{"done", "checked", "one", "best", "two", "open"}; !slices.Equal(got, want) {
		t.Errorf("Brief holds %v, want %v", got, want)
	}
}

// A story taken in for a bookmark says it came from one from then on:
// once Z takes it back out, in the next brief it is queued into, and
// where the bookmarked post goes as Tim splits it out of the story.
func TestAStoryKeepsThatItCameFromABookmark(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "weak", Score: 1}, store.Story{ID: "plain", Score: 1})
	kinds := func(brief, when string, want map[string]string) {
		t.Helper()
		got, now := map[string]string{}, today(t, r, brief)
		for _, row := range slices.Concat(now.InBrief, now.Queued, now.LeftOut) {
			got[row.ID] = row.Kind
		}
		for id, k := range want {
			if got[id] != k {
				t.Errorf("%s, %s came from %q, want %q", when, id, got[id], k)
			}
		}
	}
	bookmark(t, r, brief, "weak")
	if in, err := r.TakeBookmarked(brief); err != nil || !slices.Equal(in, []string{"weak"}) {
		t.Fatalf("took in %v, %v, want weak", in, err)
	}
	want := map[string]string{"weak": stories.KindBookmark, "plain": stories.KindNews}
	kinds(brief, "taken in", want)
	if undone, err := r.Undo(brief); err != nil || !undone.Did() {
		t.Fatalf("Z did %v, %v", undone, err)
	}
	kinds(brief, "taken back", want)
	if err := r.Merge(brief, "plain", "weak"); err != nil {
		t.Fatal(err)
	}
	kinds(brief, "merged", map[string]string{"plain": stories.KindBookmark})
	b, err := r.Store.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := story(&b, "plain")
	if err != nil {
		t.Fatal(err)
	}
	split, err := r.Split(brief, "plain", plain.Items[len(plain.Items)-1], "", false)
	if err != nil {
		t.Fatal(err)
	}
	out := split.Story
	kinds(brief, "split", map[string]string{"plain": stories.KindNews, out: stories.KindBookmark})
	if err := r.Queue(brief, out); err != nil {
		t.Fatal(err)
	}
	next, err := r.Store.OpenBrief(b.Day().AddDate(0, 0, 2))
	if err != nil || next.ID == brief {
		t.Fatalf("the next brief is %s, %v", next.ID, err)
	}
	kinds(next.ID, "in the next brief", map[string]string{out: stories.KindBookmark})
}
