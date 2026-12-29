package review

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// mergeBrief is a brief of the stories given, over the items given, in
// a store of its own, those in the brief in the order given.
func mergeBrief(t *testing.T, items []store.Item, ss []store.Story, hand map[string][]string) (*Review, string) {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items, b.Stories, b.Hand = items, ss, hand
		for _, s := range ss {
			if stories.InBrief(s) {
				b.Order = append(b.Order, s.ID)
			}
		}
		stories.Order(b)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return &Review{Store: st}, b.ID
}

// The story dropped on the open story's sources leaves the list, and
// the open one has both stories' sources and notes. It stands where the
// story dropped on it stood in the brief, the better list, and keeps its
// own headline. Undo gives the dropped story back as it was, headline
// and place, and Redo merges it again.
func TestAMergedStoryGoesToTheBetterList(t *testing.T) {
	t.Parallel()
	r, brief := mergeBrief(t,
		[]store.Item{
			{ID: "a", Title: "Hegota devnet launches", At: now},
			{ID: "b", Title: "A report on the Hegota devnet", At: now},
			{ID: "c", Title: "Lido changes its fees", At: now},
			{ID: "d", Title: "The fork has a date", At: now},
		},
		[]store.Story{
			{ID: "first", Items: []string{"c"}, Headline: "Lido changes its fees", State: store.StateBrief},
			{ID: "dropped", Items: []string{"b"}, Headline: "A report on the Hegota devnet", State: store.StateAccept, Note: "Read the report.", Score: 2},
			{ID: "last", Items: []string{"d"}, Headline: "The fork has a date", State: store.StateBrief},
			{ID: "open", Items: []string{"a"}, Headline: "Devnet up", Note: "Big one.", Score: 5, Judged: "j", Apart: []string{"x"}},
		}, nil)
	if err := r.Merge(brief, "open", "dropped"); err != nil {
		t.Fatal(err)
	}
	check := func(when string, merged bool) {
		t.Helper()
		got, err := r.Store.Brief(brief)
		if err != nil {
			t.Fatal(err)
		}
		td := today(t, r, brief)
		o, _ := story(&got, "open")
		d, derr := story(&got, "dropped")
		if !merged {
			if derr != nil || !slices.Equal(d.Items, []string{"b"}) || d.Headline != "A report on the Hegota devnet" || d.Note != "Read the report." || d.State != store.StateAccept {
				t.Errorf("%s: dropped story %+v (%v), want it back as it was", when, d, derr)
			}
			if !slices.Equal(o.Items, []string{"a"}) || o.Note != "Big one." || o.State != "" || o.Score != 5 || o.Judged != "j" || !slices.Equal(o.Apart, []string{"x"}) {
				t.Errorf("%s: open story %+v, want it as it was", when, o)
			}
			if want := []string{"first", "dropped", "last"}; !slices.Equal(ids(td.InBrief), want) || !slices.Equal(ids(td.LeftOut), []string{"open"}) {
				t.Errorf("%s: brief %v, Rejected %v, want %v and [open]", when, ids(td.InBrief), ids(td.LeftOut), want)
			}
			return
		}
		if derr == nil {
			t.Errorf("%s: the dropped story is still in the brief", when)
		}
		if !slices.Equal(o.Items, []string{"a", "b"}) || o.Headline != "Devnet up" || o.Note != "Big one.\n\nRead the report." || o.State != store.StateAccept || !slices.Equal(o.Apart, []string{"x"}) {
			t.Errorf("%s: open story %+v, want both sources and notes, done, in the brief", when, o)
		}
		if want := []string{"first", "open", "last"}; !slices.Equal(ids(td.InBrief), want) || len(td.LeftOut) != 0 {
			t.Errorf("%s: brief %v, Rejected %v, want %v and nothing", when, ids(td.InBrief), ids(td.LeftOut), want)
		}
	}
	check("merged", true)
	// The notes typed before go into the log first, so the merge is
	// the last line, the one Undo takes back.
	all := acts(t, r)
	if len(all) != 3 || all[2].Act != store.ActMerge || all[2].Story != "open" {
		t.Fatalf("logged %+v, want the two notes and a merge naming the open story", all)
	}
	// The log keeps no words of a post: the headline the item's title
	// gave is left out, see issue 111.
	if before := string(all[2].Before); strings.Contains(before, "A report on the Hegota devnet") {
		t.Errorf("the merge's line holds the item's title: %s", before)
	}
	// Undo and Redo say it was the merge, and of which two stories, for
	// the app's log, see issue 135.
	want := Step{Act: store.ActMerge, Story: "open", Gone: "dropped", Seq: all[2].Seq}
	// The merge brought the open story into the brief, and Undo took it
	// out again, which ends research the merge started.
	out := want
	out.TookOut = true
	if st, err := r.Undo(brief); st != out || err != nil {
		t.Fatalf("undo took %+v, %v, want %+v", st, err, out)
	}
	check("undone", false)
	if st, err := r.Redo(brief); st != want || err != nil {
		t.Fatalf("redo did %+v, %v, want %+v", st, err, want)
	}
	check("done again", true)
}

// A story done by a merge goes with the stories done, on top of its
// list, and so does one that comes done to the place of one that was
// not. Z gives the lists back as they were.
func TestAStoryDoneByAMergeStandsWithTheDone(t *testing.T) {
	t.Parallel()
	items := []store.Item{{ID: "a", At: now}, {ID: "b", At: now}, {ID: "c", At: now}, {ID: "d", At: now}, {ID: "e", At: now}}
	r, brief := mergeBrief(t, items,
		[]store.Story{
			{ID: "d1", Items: []string{"a"}, State: store.StateAccept, Done: true},
			{ID: "d2", Items: []string{"b"}, State: store.StateAccept, Done: true},
			{ID: "x", Items: []string{"c"}, State: store.StateBrief},
			{ID: "y", Items: []string{"d"}, State: store.StateBrief},
			{ID: "q", Items: []string{"e"}, State: store.StateQueued, Done: true},
		}, nil)
	was := []string{"d1", "d2", "x", "y"}
	for _, c := range []struct {
		keep, gone string
		want       []string
	}{
		{"y", "d2", []string{"d1", "y", "x"}},
		{"q", "y", []string{"d1", "d2", "q", "x"}},
		{"d1", "y", []string{"d1", "d2", "x"}},
	} {
		if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, was) {
			t.Fatalf("before %s merges into %s the brief is %v, want %v", c.gone, c.keep, got, was)
		}
		if err := r.Merge(brief, c.keep, c.gone); err != nil {
			t.Fatal(err)
		}
		if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, c.want) {
			t.Errorf("%s merged into %s: the brief is %v, want %v", c.gone, c.keep, got, c.want)
		}
		if ok, err := r.Undo(brief); !ok.Did() || err != nil {
			t.Fatalf("undo: %v %v", ok, err)
		}
	}
}

// A story merged into one of the brief leaves the brief's order as it
// was, and one merged from Queued into a story of Rejected gives it its
// place in Queued's hand order.
func TestAMergedStoryKeepsTheBetterPlace(t *testing.T) {
	t.Parallel()
	items := []store.Item{{ID: "a", At: now}, {ID: "b", At: now}, {ID: "c", At: now}, {ID: "d", At: now}}
	r, brief := mergeBrief(t, items,
		[]store.Story{
			{ID: "in", Items: []string{"a"}, State: store.StateBrief},
			{ID: "out", Items: []string{"b"}, State: store.StateReject},
			{ID: "q1", Items: []string{"c"}, State: store.StateQueued},
			{ID: "q2", Items: []string{"d"}, State: store.StateQueued},
		},
		map[string][]string{GroupQueued: {"q2", "q1"}})
	if err := r.Merge(brief, "in", "out"); err != nil {
		t.Fatal(err)
	}
	if err := r.Merge(brief, "in", "q2"); err != nil {
		t.Fatal(err)
	}
	td := today(t, r, brief)
	if !slices.Equal(ids(td.InBrief), []string{"in"}) || !slices.Equal(ids(td.Queued), []string{"q1"}) || len(td.LeftOut) != 0 {
		t.Fatalf("brief %v, Queued %v, Rejected %v, want [in], [q1], nothing", ids(td.InBrief), ids(td.Queued), ids(td.LeftOut))
	}
	got, _ := r.Store.Brief(brief)
	if s, _ := story(&got, "in"); s.State != store.StateBrief || !slices.Equal(s.Items, []string{"a", "b", "d"}) {
		t.Errorf("story %+v, want in the brief, not done, with three sources", s)
	}
	for range 2 {
		if ok, err := r.Undo(brief); !ok.Did() || err != nil {
			t.Fatalf("undo: %v %v", ok, err)
		}
	}

	r, brief = mergeBrief(t, items,
		[]store.Story{
			{ID: "q1", Items: []string{"a"}, State: store.StateQueued},
			{ID: "q2", Items: []string{"b"}, State: store.StateQueued},
			{ID: "q3", Items: []string{"c"}, State: store.StateQueued},
			{ID: "open", Items: []string{"d"}},
		},
		map[string][]string{GroupQueued: {"q3", "q2", "q1"}})
	if err := r.Merge(brief, "open", "q2"); err != nil {
		t.Fatal(err)
	}
	if td := today(t, r, brief); !slices.Equal(ids(td.Queued), []string{"q3", "open", "q1"}) || len(td.LeftOut) != 0 {
		t.Errorf("Queued %v, Rejected %v, want [q3 open q1] and nothing", ids(td.Queued), ids(td.LeftOut))
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	if td := today(t, r, brief); !slices.Equal(ids(td.Queued), []string{"q3", "q2", "q1"}) || !slices.Equal(ids(td.LeftOut), []string{"open"}) {
		t.Errorf("undone: Queued %v, Rejected %v, want [q3 q2 q1] and [open]", ids(td.Queued), ids(td.LeftOut))
	}
}

// Two stories merged by hand stay one when the stories are grouped
// again, though Tim had split one from the other before, and Undo after
// grouping added a source to the merged story keeps that source there.
func TestAMergeOutlastsGrouping(t *testing.T) {
	t.Parallel()
	r, brief := mergeBrief(t,
		[]store.Item{{ID: "a", Title: "Hegota devnet launches", At: now}, {ID: "b", Title: "Gas limit vote", At: now}, {ID: "c", Title: "Another word on it", At: now}},
		[]store.Story{
			{ID: "open", Items: []string{"a"}, Apart: []string{"dropped"}},
			{ID: "dropped", Items: []string{"b"}, Apart: []string{"open"}},
			{ID: "late", Items: []string{"c"}},
		}, nil)
	if err := r.Merge(brief, "open", "dropped"); err != nil {
		t.Fatal(err)
	}
	named, err := r.Store.Decisions().Named(brief)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Store.UpdateOpen(brief, func(b *store.Brief) error {
		g := stories.Plan(b, named, nil)
		stories.Apply(b, g.Joinings)
		for _, j := range g.Joins {
			stories.Join(b, j.Into, j.Story, named)
		}
		if !stories.Join(b, "open", "late", named) {
			t.Error("late was not joined")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, _ := r.Store.Brief(brief)
	if o, _ := story(&got, "open"); len(got.Stories) != 1 || !slices.Equal(o.Items, []string{"a", "b", "c"}) || len(o.Apart) != 0 {
		t.Fatalf("stories %+v, want one story of three sources, kept apart from nothing", got.Stories)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	got, _ = r.Store.Brief(brief)
	o, _ := story(&got, "open")
	d, err := story(&got, "dropped")
	if err != nil || !slices.Equal(o.Items, []string{"a", "c"}) || !slices.Equal(d.Items, []string{"b"}) || !slices.Equal(d.Apart, []string{"open"}) || d.Headline != "Gas limit vote" {
		t.Errorf("open %+v, dropped %+v (%v), want c kept and the dropped story back, apart", o, d, err)
	}
}

// Undo takes back a merge and a split after the app started again, when
// the acts are read back from the log, as it does right after them.
func TestMergeAndSplitAreUndoneAfterARestart(t *testing.T) {
	t.Parallel()
	r, brief := mergeBrief(t,
		[]store.Item{{ID: "a", Title: "One", At: now}, {ID: "b", Title: "Two", At: now}, {ID: "c", Title: "Three", At: now}},
		[]store.Story{
			{ID: "open", Items: []string{"a", "b"}, State: store.StateBrief},
			{ID: "dropped", Items: []string{"c"}},
		}, nil)
	split, err := r.Split(brief, "open", "b", "", false)
	if err != nil {
		t.Fatal(err)
	}
	fresh := split.Story
	if err := r.Merge(brief, "open", "dropped"); err != nil {
		t.Fatal(err)
	}
	merged, _ := r.Store.Brief(brief)
	if o, _ := story(&merged, "open"); !slices.Equal(o.Came, []string{"c"}) {
		t.Errorf("the merge says it brought %q", o.Came)
	}
	r = &Review{Store: r.Store}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo the merge: %v %v", ok, err)
	}
	got, _ := r.Store.Brief(brief)
	if o, _ := story(&got, "open"); len(o.Came) != 0 {
		t.Errorf("the merge is undone, and %q still came with it", o.Came)
	}
	if _, err := story(&got, "dropped"); err != nil {
		t.Errorf("the merge was not undone: %+v", got.Stories)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo the split: %v %v", ok, err)
	}
	got, _ = r.Store.Brief(brief)
	if o, _ := story(&got, "open"); !slices.Equal(o.Items, []string{"a", "b"}) {
		t.Errorf("the split was not undone: %+v", got.Stories)
	}
	if _, err := story(&got, fresh); err == nil {
		t.Errorf("the split's story is still there: %+v", got.Stories)
	}
}

// News of a recent brief told again is news of its own once a fresh
// story merges into it, whichever is put into the other, and once an
// item is split from it, so a fresh story never sinks under the other
// news. Two that both tell old news still do. Undo brings the mark back.
func TestAMergeOrASplitWithFreshNewsClearsTheMark(t *testing.T) {
	t.Parallel()
	old := &store.Again{Brief: "2026-12-09", Story: "gala"}
	for _, c := range []struct {
		name string
		act  func(r *Review, brief string) error
		want string
	}{
		{"fresh into old", func(r *Review, b string) error { return r.Merge(b, "old", "fresh") }, "older"},
		{"old into fresh", func(r *Review, b string) error { return r.Merge(b, "fresh", "old") }, "older"},
		{"old into old", func(r *Review, b string) error { return r.Merge(b, "old", "older") }, "old"},
		{"split", func(r *Review, b string) error { _, err := r.Split(b, "old", "b", "", false); return err }, "older"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r, brief := mergeBrief(t,
				[]store.Item{{ID: "a", Title: "One", At: now}, {ID: "b", Title: "Two", At: now}, {ID: "c", Title: "Three", At: now}, {ID: "d", Title: "Four", At: now}},
				[]store.Story{{ID: "old", Items: []string{"a", "b"}, Again: old}, {ID: "older", Items: []string{"c"}, Again: old}, {ID: "fresh", Items: []string{"d"}}}, nil)
			marked := func() string {
				b, err := r.Store.Brief(brief)
				if err != nil {
					t.Fatal(err)
				}
				var out []string
				for _, s := range b.Stories {
					if s.Again != nil {
						out = append(out, s.ID)
					}
				}
				return strings.Join(out, " ")
			}
			if err := c.act(r, brief); err != nil {
				t.Fatal(err)
			}
			if got := marked(); got != c.want {
				t.Errorf("marked are %q, want %q", got, c.want)
			}
			if ok, err := r.Undo(brief); !ok.Did() || err != nil {
				t.Fatalf("undo: %v %v", ok, err)
			}
			if got := marked(); got != "old older" {
				t.Errorf("undone, marked are %q, want both", got)
			}
			if ok, err := r.Redo(brief); !ok.Did() || err != nil || marked() != c.want {
				t.Errorf("redone, %v %v, marked are %q, want %q", ok, err, marked(), c.want)
			}
		})
	}
}

// A story is not merged into itself, nor into or from a story of Tim's
// own, which has no sources, nor from one the brief does not have, and
// none of these is logged.
func TestWhatCannotBeMerged(t *testing.T) {
	t.Parallel()
	r, brief := mergeBrief(t,
		[]store.Item{{ID: "a", At: now}},
		[]store.Story{
			{ID: "open", Items: []string{"a"}},
			{ID: store.OwnPrefix + "mine", Items: []string{}, State: store.StateBrief, Note: "My own."},
		}, nil)
	for _, c := range [][2]string{{"open", "open"}, {"open", store.OwnPrefix + "mine"}, {store.OwnPrefix + "mine", "open"}, {"open", "missing"}} {
		if err := r.Merge(brief, c[0], c[1]); err == nil {
			t.Errorf("%s was merged into %s", c[1], c[0])
		}
	}
	for _, d := range acts(t, r) {
		if d.Act == store.ActMerge {
			t.Errorf("logged %+v", d)
		}
	}
}

// A merge of two stories nobody touched leaves its mark in the brief, so
// grouping that read the log before the merge, as a collection running
// at that moment does, never joins the merged story into another, and
// Undo still finds it.
func TestAMergedStoryIsTouched(t *testing.T) {
	t.Parallel()
	r, brief := mergeBrief(t,
		[]store.Item{{ID: "a", At: now}, {ID: "b", At: now}, {ID: "c", At: now}},
		[]store.Story{
			{ID: "open", Items: []string{"a"}},
			{ID: "dropped", Items: []string{"b"}},
			{ID: "big", Items: []string{"c"}},
		}, nil)
	named, err := r.Store.Decisions().Named(brief)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Merge(brief, "open", "dropped"); err != nil {
		t.Fatal(err)
	}
	if err := r.Store.UpdateOpen(brief, func(b *store.Brief) error {
		if stories.Join(b, "big", "open", named) {
			t.Error("grouping joined the merged story into another")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	got, _ := r.Store.Brief(brief)
	if len(got.Stories) != 3 || got.Touched("open") {
		t.Errorf("undone: stories %+v, want all three, open untouched again", got.Stories)
	}
}

// A story of Queued merged with one of the brief goes into the brief and
// leaves Queued's hand order, and an item both stories had stays with
// the story that kept it when the merge is undone.
func TestAMergeLeavesTheWorseList(t *testing.T) {
	t.Parallel()
	r, brief := mergeBrief(t,
		[]store.Item{{ID: "a", At: now}, {ID: "b", At: now}, {ID: "s", At: now}, {ID: "q", At: now}},
		[]store.Story{
			{ID: "open", Items: []string{"a", "s"}, State: store.StateQueued},
			{ID: "dropped", Items: []string{"b", "s"}, State: store.StateBrief},
			{ID: "other", Items: []string{"q"}, State: store.StateQueued},
		},
		map[string][]string{GroupQueued: {"open", "other"}})
	if err := r.Merge(brief, "open", "dropped"); err != nil {
		t.Fatal(err)
	}
	got, _ := r.Store.Brief(brief)
	if o, _ := story(&got, "open"); o.State != store.StateBrief || !slices.Equal(o.Items, []string{"a", "s", "b"}) || !slices.Equal(got.Hand[GroupQueued], []string{"other"}) {
		t.Errorf("open %+v, Queued's hand %v, want in the brief with three sources and [other]", o, got.Hand[GroupQueued])
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	got, _ = r.Store.Brief(brief)
	o, _ := story(&got, "open")
	d, _ := story(&got, "dropped")
	if !slices.Equal(o.Items, []string{"a", "s"}) || !slices.Equal(d.Items, []string{"b", "s"}) || !slices.Equal(got.Hand[GroupQueued], []string{"open", "other"}) {
		t.Errorf("undone: open %+v, dropped %+v, Queued's hand %v", o, d, got.Hand[GroupQueued])
	}
}

// What research found on the story dropped goes to the open story when
// it has none of its own, and back with Undo. The log never holds it,
// since it quotes pages.
func TestResearchFollowsTheMergeOutOfTheLog(t *testing.T) {
	t.Parallel()
	r, brief := mergeBrief(t,
		[]store.Item{{ID: "a", At: now}, {ID: "b", At: now}},
		[]store.Story{
			{ID: "open", Items: []string{"a"}},
			{ID: "dropped", Items: []string{"b"}, Research: &store.Research{Core: "The devnet page says forty clients joined."}},
		}, nil)
	if err := r.Merge(brief, "open", "dropped"); err != nil {
		t.Fatal(err)
	}
	got, _ := r.Store.Brief(brief)
	if o, _ := story(&got, "open"); o.Research == nil || o.Research.Core != "The devnet page says forty clients joined." {
		t.Errorf("open story's research %+v, want the dropped story's", o.Research)
	}
	for _, d := range acts(t, r) {
		if strings.Contains(string(d.Before)+string(d.After), "forty clients") {
			t.Errorf("the log holds what research found: %s", d.Before)
		}
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	got, _ = r.Store.Brief(brief)
	o, _ := story(&got, "open")
	d, _ := story(&got, "dropped")
	if o.Research != nil || d.Research == nil || d.Research.Core != "The devnet page says forty clients joined." {
		t.Errorf("undone: open's research %+v, dropped's %+v, want it back on the dropped story", o.Research, d.Research)
	}
}

// On the brief after it went out, two stories it did not send still
// merge, and a story it sent neither takes another in nor goes into one.
func TestStoriesNotSentMergeAfterPublish(t *testing.T) {
	t.Parallel()
	r, sent := mergeBrief(t,
		[]store.Item{{ID: "a", At: now}, {ID: "b", At: now}, {ID: "c", At: now}},
		[]store.Story{
			{ID: "ran", Items: []string{"a"}, State: store.StateAccept},
			{ID: "open", Items: []string{"b"}, State: store.StateQueued},
			{ID: "dropped", Items: []string{"c"}},
		}, nil)
	if err := r.Store.UpdateBrief(sent, func(b *store.Brief) error {
		b.Step, b.SendAt, b.Link = store.StepSent, now, "https://example.kit.com/posts/1"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"ran", "dropped"}, {"open", "ran"}} {
		if err := r.Merge(sent, c[0], c[1]); !errors.Is(err, store.ErrOut) {
			t.Errorf("merging %s into %s on the sent brief answered %v, want store.ErrOut", c[1], c[0], err)
		}
	}
	if err := r.Merge(sent, "open", "dropped"); err != nil {
		t.Fatalf("merging two stories the brief did not send: %v", err)
	}
	td := today(t, r, sent)
	if !slices.Equal(ids(td.InBrief), []string{"ran"}) || !slices.Equal(ids(td.Queued), []string{"open"}) || len(td.LeftOut) != 0 {
		t.Errorf("brief %v, Queued %v, Rejected %v, want [ran], [open], nothing", ids(td.InBrief), ids(td.Queued), ids(td.LeftOut))
	}
	got, _ := r.Store.Brief(sent)
	if o, _ := story(&got, "open"); !slices.Equal(o.Items, []string{"b", "c"}) {
		t.Errorf("open story %+v, want both sources", o)
	}
	if n := len(acts(t, r)); n != 1 {
		t.Errorf("logged %d lines, want the one merge", n)
	}
}

// A story headed by the newest finding of a place, as grouping heads
// it, see stories.Head, is headed the same way by split and merge: split
// from that finding, it is headed by the newest left, never back by its
// first, and merged away, its line in the log keeps no finding's title,
// and Undo heads it again by the newest. Issue 287, where Goliath AMM's
// row said 3rd while the newer finding said 4th.
func TestSplitAndMergeHeadAStoryByItsNewestFinding(t *testing.T) {
	t.Parallel()
	const place = "dexs-kinds/Prop AMM/Goliath AMM"
	finding := func(id, title string, days int) store.Item {
		return store.Item{ID: id, Kind: "finding", Place: place, At: now.AddDate(0, 0, days), Title: title}
	}
	r, brief := mergeBrief(t,
		[]store.Item{
			finding("fifth", "Goliath AMM climbs to 5th", -2), finding("fourth", "Goliath AMM climbs to 4th", -1), finding("third", "Goliath AMM climbs to 3rd", 0),
			{ID: "news", Title: "Prop AMMs grow on Ethereum", At: now},
		},
		[]store.Story{
			{ID: "g", Items: []string{"fifth", "fourth", "third"}, Headline: "Goliath AMM climbs to 3rd"},
			{ID: "open", Items: []string{"news"}, Headline: "Prop AMMs grow on Ethereum", State: store.StateBrief},
		}, nil)
	headline := func(when, id, want string) {
		t.Helper()
		got, _ := r.Store.Brief(brief)
		if s, err := story(&got, id); err != nil || s.Headline != want {
			t.Errorf("%s: %s headed %q, %v, want %q", when, id, s.Headline, err, want)
		}
	}
	if _, err := r.Split(brief, "g", "third", "", false); err != nil {
		t.Fatal(err)
	}
	headline("split", "g", "Goliath AMM climbs to 4th")
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo the split: %v %v", ok, err)
	}
	headline("split undone", "g", "Goliath AMM climbs to 3rd")

	if err := r.Merge(brief, "open", "g"); err != nil {
		t.Fatal(err)
	}
	all := acts(t, r)
	if before := string(all[len(all)-1].Before); strings.Contains(before, "Goliath AMM climbs") {
		t.Errorf("the merge's line holds a finding's title: %s", before)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo the merge: %v %v", ok, err)
	}
	headline("merge undone", "g", "Goliath AMM climbs to 3rd")
}

// A merge keeps no headline in the log, also one no item of the story
// says now, as 28 stories of the brief of 18 December 2026 had after a
// repair split a brief of two days, issue 467. Undo heads the story by
// its first item.
func TestAMergeKeepsNoHeadlineItsItemsDoNotSay(t *testing.T) {
	t.Parallel()
	r, brief := mergeBrief(t,
		[]store.Item{{ID: "a", Title: "Hegota devnet launches", At: now}, {ID: "b", Title: "Market close, 17 December", At: now}},
		[]store.Story{
			{ID: "open", Items: []string{"a"}, Headline: "Hegota devnet launches"},
			{ID: "gone", Items: []string{"b"}, Headline: "Market close, 16 December"},
		}, nil)
	if err := r.Merge(brief, "open", "gone"); err != nil {
		t.Fatal(err)
	}
	all := acts(t, r)
	if len(all) != 1 || strings.Contains(string(all[0].Before), "Market close") {
		t.Fatalf("the log holds %+v, want one merge with no headline of a post", all)
	}
	if st, err := r.Undo(brief); !st.Did() || err != nil {
		t.Fatalf("undo the merge: %v %v", st, err)
	}
	got, _ := r.Store.Brief(brief)
	if s, err := story(&got, "gone"); err != nil || s.Headline != "Market close, 17 December" {
		t.Errorf("Undo headed the story %q, %v, want its item's title", s.Headline, err)
	}
}

// Merged, a story of many items keeps apart what told other news in
// either, and is told from the rest, main item and links alike. Undo
// gives it back the order it was judged into.
func TestAMergeKeepsWhatToldOtherNewsBeside(t *testing.T) {
	t.Parallel()
	r, brief := mergeBrief(t,
		[]store.Item{
			{ID: "a", Title: "The fork has a date", URL: "https://a.example/1", At: now},
			{ID: "b", Title: "A client ships a fix", URL: "https://a.example/2", At: now},
			{ID: "c", Title: "The date, in detail", URL: "https://a.example/3", At: now},
			{ID: "d", Title: "A meetup in Berlin", URL: "https://a.example/4", At: now},
			{ID: "e", Title: "Notes on the date", URL: "https://a.example/5", At: now},
		},
		[]store.Story{
			{ID: "keep", Items: []string{"b", "a"}, Beside: []string{"b"}, Headline: "The fork has a date", Score: 5, Reach: 4, Judged: "j", Parted: []string{"far"}},
			{ID: "gone", Items: []string{"d", "e", "c"}, Beside: []string{"d"}, Headline: "The date, in detail", Parted: []string{"near"}, Score: 4, NoEvent: true, Judged: "j"},
		}, nil)
	if err := r.Merge(brief, "keep", "gone"); err != nil {
		t.Fatal(err)
	}
	got, err := r.Store.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	if k, _ := story(&got, "keep"); !slices.Equal(k.Told(), []string{"a", "e", "c"}) {
		t.Errorf("the merged story is told from %v, want what is about the date", k.Told())
	}
	st, err := r.Story(brief, "keep")
	if err != nil {
		t.Fatal(err)
	}
	var links []string
	for _, i := range st.Items {
		links = append(links, i.ID)
	}
	if want := []string{"a", "e", "c", "b", "d"}; !slices.Equal(links, want) {
		t.Errorf("the pane lists %v, want %v, the other news last", links, want)
	}
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	if got, err = r.Store.Brief(brief); err != nil {
		t.Fatal(err)
	}
	k, _ := story(&got, "keep")
	g, _ := story(&got, "gone")
	if !slices.Equal(k.Told(), []string{"a"}) || k.Reach != 4 || k.NoEvent || !slices.Equal(g.Told(), []string{"e", "c"}) || !g.NoEvent ||
		!slices.Equal(k.Beside, []string{"b"}) || !slices.Equal(k.Parted, []string{"far"}) || g.Headline != "The date, in detail" {
		t.Errorf("undone, %+v and %+v, want them told, headed, parted and ranked as before", k, g)
	}
}

// Queued and Rejected list what happened before what only talks, the
// news that reaches the most people first, as the user asked on 23
// December 2026, whatever the judge's score says of two of them.
func TestTheListsPutTheBiggestEventsFirst(t *testing.T) {
	t.Parallel()
	for _, state := range []string{store.StateQueued, ""} {
		r, brief := mergeBrief(t, nil, []store.Story{
			{ID: "talk", Headline: "A view on fees", Score: 5, NoEvent: true, Judged: "j", State: state},
			{ID: "small", Headline: "A tool ships", Score: 4, Reach: 2, Judged: "j", State: state},
			{ID: "minor", Headline: "A meetup", Score: 3, Judged: "j", State: state},
			{ID: "big", Headline: "The fork is live", Score: 4, Reach: 5, Judged: "j", State: state},
		}, nil)
		td := today(t, r, brief)
		got := ids(td.LeftOut)
		if state != "" {
			got = ids(td.Queued)
		}
		if want := []string{"big", "small", "talk", "minor"}; !slices.Equal(got, want) {
			t.Errorf("state %q: the list is %v, want %v", state, got, want)
		}
	}
}

// A Collect between an act taken back and its Redo may move the posts it was
// about. The Redo, and the Undo after it, leave every post in one story.
func TestRedoAfterACollectLeavesAPostInOneStory(t *testing.T) {
	t.Parallel()
	for name, act := range map[string]func(r *Review, brief string) error{
		"split": func(r *Review, brief string) error { _, err := r.Split(brief, "open", "b", "", false); return err },
		"merge": func(r *Review, brief string) error { return r.Merge(brief, "open", "other") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, brief := mergeBrief(t,
				[]store.Item{{ID: "a", Title: "One", At: now}, {ID: "b", Title: "Two", At: now}, {ID: "c", Title: "Three", At: now}, {ID: "d", Title: "Four", At: now}},
				[]store.Story{{ID: "open", Items: []string{"a", "b"}, Headline: "One"}, {ID: "other", Items: []string{"c", "d"}, Headline: "Three"}}, nil)
			once := func(when string) {
				t.Helper()
				b, err := r.Store.Brief(brief)
				if err != nil {
					t.Fatal(err)
				}
				held := map[string]int{}
				for _, s := range b.Stories {
					if len(s.Items) == 0 {
						t.Errorf("%s: story %s holds nothing", when, s.ID)
					}
					for _, id := range s.Items {
						held[id]++
					}
				}
				if len(held) != 4 || held["a"]+held["b"]+held["c"]+held["d"] != 4 {
					t.Errorf("%s: %v, want each post once in %+v", when, held, b.Stories)
				}
			}
			if err := act(r, brief); err != nil {
				t.Fatal(err)
			}
			if _, err := r.Undo(brief); err != nil {
				t.Fatal(err)
			}
			if err := r.Store.UpdateOpen(brief, func(b *store.Brief) error {
				for i := range b.Stories {
					b.Stories[i].Items = b.Stories[i].Items[:1]
				}
				b.Stories = append(b.Stories, store.Story{ID: "moved", Items: []string{"b", "d"}, Headline: "Two"})
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := r.Redo(brief); err != nil {
				t.Fatal(err)
			}
			once("redone")
			if _, err := r.Undo(brief); err != nil {
				t.Fatal(err)
			}
			once("undone again")
		})
	}
}
