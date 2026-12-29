package collect

import (
	"context"
	"fmt"
	"maps"
	"testing"
	"time"

	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// shelf is a reader that gives the posts put on it once, as the
// bookmarks reader does.
type shelf struct{ posts []store.Item }

func (s *shelf) Read(context.Context, sources.Request) (sources.Result, error) {
	res := sources.Result{Items: s.posts, Cursor: "read"}
	s.posts = nil
	return res, nil
}

// answered is the post at id that a bookmarked one answers.
func answered(id string) store.Item {
	it := item(id, start.Add(-4*time.Hour))
	it.Kind, it.Answered = "post", true
	return it
}

func bookmarked(id string) store.Item {
	it := item(id, start.Add(-3*time.Hour))
	it.Kind, it.Bookmarked = "post", true
	return it
}

// A post Tim bookmarks counts whether or not another source gave it
// before: one new to the app is written with its mark, one the open
// brief has takes the mark, one an earlier brief left out comes into
// this one, and one that was in an earlier brief does not come twice.
func TestABookmarkOfAPostTheAppHasStillCounts(t *testing.T) {
	t.Parallel()
	st, c := open(t)
	feed := &shelf{posts: []store.Item{item("ran", start), item("left", start)}}
	marks := &shelf{}
	add(t, st, store.KindFeed, "blog")
	ids := add(t, st, store.KindBookmarks, "https://x.com/i/bookmarks")
	col := &Collector{Store: st, Parallel: 1, Kinds: Kinds{store.KindFeed: {Reader: feed}, store.KindBookmarks: {Reader: marks, Picked: true, Quiet: true}}}
	collect := func() store.Brief {
		t.Helper()
		res, err := col.Collect(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		b, err := st.Brief(res.Brief)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	first := collect()
	if err := st.UpdateBrief(first.ID, func(b *store.Brief) error {
		b.Step = store.StepSent
		b.Stories = []store.Story{{ID: "s1", Items: []string{"ran"}, State: store.StateAccept}, {ID: "s2", Items: []string{"left"}, State: store.StateReject}}
		b.Order = []string{"s1"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c.move(24 * time.Hour)
	feed.posts = []store.Item{item("here", c.now())}
	if b := collect(); len(b.Items) != 1 {
		t.Fatalf("the second brief has %+v, want what the feed gave", b.Items)
	}
	marks.posts = []store.Item{bookmarked("new"), bookmarked("here"), bookmarked("left"), bookmarked("ran")}
	c.move(time.Hour)
	b := collect()
	got := map[string]bool{}
	for _, it := range b.Items {
		got[it.ID] = it.Bookmarked
	}
	if len(b.Items) != 3 || !got["new"] || !got["here"] || !got["left"] {
		t.Errorf("the brief has %v, want new, here and left, each bookmarked, and never ran", got)
	}
	if s := source(st, ids[0]); s.Cursor != "read" || s.Health[len(s.Health)-1].Found != 1 {
		t.Errorf("the source is %+v", s)
	}
}

// The post a bookmarked reply answers comes with it, one the brief has and
// one the brief before told too, and neither becomes a bookmark. A reply the
// brief before took in too late takes it along.
func TestThePostABookmarkAnswersComesWithIt(t *testing.T) {
	t.Parallel()
	to := func(it store.Item, post string) store.Item {
		it.Continues = item(post, start).URL
		return it
	}
	st, c := open(t)
	feed := &shelf{posts: []store.Item{item("ran", start)}}
	// The post it answers was read a Collect later, so its link names no account.
	late := bookmarked("late")
	late.Continues = "https://x.com/i/status/first"
	marks := &shelf{posts: []store.Item{answered("first"), late}}
	add(t, st, store.KindFeed, "blog")
	add(t, st, store.KindBookmarks, "https://x.com/i/bookmarks")
	col := &Collector{Store: st, Parallel: 1, Kinds: Kinds{store.KindFeed: {Reader: feed}, store.KindBookmarks: {Reader: marks, Picked: true, Quiet: true}}}
	first, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(first.Brief, func(b *store.Brief) error {
		b.Step = store.StepSent
		b.Stories = []store.Story{{ID: "s1", Items: []string{"ran"}, State: store.StateAccept}}
		b.Order = []string{"s1"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c.move(24 * time.Hour)
	feed.posts = []store.Item{item("here", c.now())}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	marks.posts = []store.Item{answered("here"), to(bookmarked("one"), "here"), answered("ran"), to(bookmarked("two"), "ran")}
	c.move(time.Hour)
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	type mark struct{ bookmarked, answered bool }
	got := map[string]mark{}
	for _, it := range items(t, st, res.Brief) {
		got[it.ID] = mark{it.Bookmarked, it.Answered}
	}
	picked, reply := mark{false, true}, mark{true, false}
	if want := map[string]mark{"late": reply, "first": picked, "one": reply, "here": picked, "two": reply, "ran": picked}; !maps.Equal(got, want) {
		t.Errorf("the brief has %v, want %v", got, want)
	}
}

// A brief sent while its last Collect read a bookmark never used it, so
// the next brief has it.
func TestABookmarkABriefTookInTooLateIsInTheNext(t *testing.T) {
	t.Parallel()
	st, c := open(t)
	marks := &shelf{posts: []store.Item{bookmarked("late")}}
	add(t, st, store.KindBookmarks, "https://x.com/i/bookmarks")
	col := &Collector{Store: st, Kinds: Kinds{store.KindBookmarks: {Reader: marks, Picked: true}}}
	first, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(first.Brief, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	c.move(24 * time.Hour)
	next, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := items(t, st, next.Brief); next.Brief == first.Brief || len(got) != 1 || !got[0].Bookmarked {
		t.Errorf("the next brief %s has %+v", next.Brief, got)
	}
	// Taken in there and back out with Z, it is not in the one after,
	// though the first brief still has its mark.
	if err := st.UpdateBrief(next.Brief, func(b *store.Brief) error {
		b.Items[0].Bookmarked = false
		b.Stories = []store.Story{{ID: "late", Items: []string{"late"}}}
		b.Step = store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c.move(24 * time.Hour)
	last, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := items(t, st, last.Brief); last.Brief == next.Brief || len(got) != 0 {
		t.Errorf("the brief after that %s has %+v", last.Brief, got)
	}
}

// A night with far more bookmarks than usual loses none to the cut-off.
func TestNoBookmarkIsCutOff(t *testing.T) {
	t.Parallel()
	st, c := open(t)
	marks := &shelf{}
	id := add(t, st, store.KindBookmarks, "https://x.com/i/bookmarks")[0]
	col := &Collector{Store: st, Kinds: Kinds{store.KindBookmarks: {Reader: marks, Picked: true, Quiet: true}}}
	for i := range 6 {
		if i == 5 {
			for n := range 20 {
				marks.posts = append(marks.posts, bookmarked(fmt.Sprint("p", n)))
			}
		}
		if _, err := col.Collect(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		c.move(time.Hour)
	}
	if h := source(st, id).Health; h[len(h)-1].Found != 20 || h[len(h)-1].Cut != 0 {
		t.Errorf("the last read is %+v, want all 20 kept", h[len(h)-1])
	}
}

// The bookmarks are read on a day whose share of the month the accounts
// spent, and never past the month, and a sign-in only Tim can make is
// said in the source's row as what waits for him, not as a failure.
func TestBookmarksWaitForNoShareOfTheDay(t *testing.T) {
	t.Parallel()
	st, c := open(t)
	if err := st.Update(func(d *store.Data) error { return d.SetSetting(store.XBudget, []byte("1"), c.now()) }); err != nil {
		t.Fatal(err)
	}
	var share int64
	st.Read(func(d *store.Data) { share = d.Share(store.PaidX, c.now()) })
	const ask = 300_000
	if share >= ask {
		t.Fatalf("the day's share is %d, want less than the ask", share)
	}
	held := int64(0)
	marks := reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		held = req.Budget.Hold(ask)
		req.Budget.Spend(held, 0)
		return sources.Result{}, sources.NotAsked("Connect X in Settings")
	})
	id := add(t, st, store.KindBookmarks, "https://x.com/i/bookmarks")[0]
	col := &Collector{Store: st, Keys: keyring{keys.X: "t"}, Kinds: Kinds{store.KindBookmarks: {Reader: marks, Paid: store.PaidX, Picked: true}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if held != ask {
		t.Errorf("the read could hold %d of %d", held, ask)
	}
	if state, _, why := source(st, id).HealthAt(c.now()); res.Failed != 0 || state != store.HealthWaiting || why != "Connect X in Settings" {
		t.Errorf("the source is %s, %q, with %d failed", state, why, res.Failed)
	}
}
