package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

var now = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

// briefOf is a store with a brief of the stories given, each with an item
// of its own, judged 3 unless it has a score, and the brief in order.
func briefOf(t testing.TB, ss ...store.Story) (*Review, string) {
	t.Helper()
	return briefAt(t, now, ss...)
}

// briefAt is briefOf on a clock that stands at now.
func briefAt(t testing.TB, now time.Time, ss ...store.Story) (*Review, string) {
	t.Helper()
	return briefOn(t, afero.NewMemMapFs(), now, ss...)
}

// briefOn is briefAt in the app's folder on files.
func briefOn(t testing.TB, files afero.Fs, now time.Time, ss ...store.Story) (*Review, string) {
	t.Helper()
	st, err := store.Open(files, "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(b.ID, func(b *store.Brief) error {
		for i, s := range ss {
			it := store.Item{ID: fmt.Sprintf("i%d", i), Source: int64(i % 2), URL: "https://a.example/" + s.ID, Title: s.ID, At: now}
			b.Items = append(b.Items, it)
			s.Items, s.Headline, s.Judged = []string{it.ID}, s.ID, "j"
			if s.Score == 0 {
				s.Score = 3
			}
			b.Stories = append(b.Stories, s)
		}
		stories.Order(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Review{Store: st}, b.ID
}

// picked is a story Tim took into the brief and has not marked done.
func picked(id, section string) store.Story {
	return store.Story{ID: id, Section: section, State: store.StateBrief}
}

func ids(rows []Row) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func today(t *testing.T, r *Review, brief string) Today {
	t.Helper()
	td, err := r.Today(brief)
	if err != nil {
		t.Fatal(err)
	}
	return td
}

func acts(t *testing.T, r *Review) []store.Decision {
	t.Helper()
	all, err := r.Store.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestTodayGroupsTheStories(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t,
		picked("p2", "security"), picked("p1", "protocol"),
		store.Story{ID: "open", Score: 4},
		store.Story{ID: "out"},
		store.Story{ID: "q", State: store.StateQueued})
	td := today(t, r, brief)
	if got := ids(td.InBrief); !slices.Equal(got, []string{"p2", "p1"}) {
		t.Errorf("in the brief %v, want the order the brief puts, whatever the sections", got)
	}
	if td.InBrief[0].Number != 1 {
		t.Errorf("row %+v", td.InBrief[0])
	}
	if got := ids(td.Queued); !slices.Equal(got, []string{"q"}) || !td.Queued[0].Queued {
		t.Errorf("queued %v, want the story Tim queued", got)
	}
	if got := ids(td.LeftOut); !slices.Equal(got, []string{"open", "out"}) {
		t.Errorf("rejected %v, want the close call on top", got)
	}
	if td.Undo || td.Redo {
		t.Error("nothing to undo yet")
	}
}

// Every act is a line of the log, with what it changed and what the
// judge proposed, and Undo and Redo each a line of their own that takes
// it back and does it again.
func TestEveryActIsUndoneAndDoneAgain(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"), picked("c", "security"),
		store.Story{ID: "open", Score: 4}, store.Story{ID: "out"})
	steps := []struct {
		name string
		act  func() error
		want string
		look func(Today) bool
	}{
		{"take in", func() error { return r.TakeIn(brief, "open") }, store.ActTakeIn,
			func(td Today) bool { return slices.Contains(ids(td.InBrief), "open") }},
		{"pull in", func() error { return r.TakeIn(brief, "out") }, store.ActPullIn,
			func(td Today) bool { return slices.Contains(ids(td.InBrief), "out") }},
		{"move down", func() error { return r.Move(brief, "a", 1) }, store.ActMove,
			func(td Today) bool { return slices.Index(ids(td.InBrief), "a") > slices.Index(ids(td.InBrief), "b") }},
		{"move up", func() error { return r.Move(brief, "a", -1) }, store.ActMove,
			func(td Today) bool { return slices.Index(ids(td.InBrief), "a") < slices.Index(ids(td.InBrief), "b") }},
		{"place", func() error { return r.Place(brief, "b", "a") }, store.ActMove,
			func(td Today) bool { return slices.Index(ids(td.InBrief), "b") < slices.Index(ids(td.InBrief), "a") }},
		{"reject", func() error { return r.Reject(brief, "a") }, store.ActReject,
			func(td Today) bool { return slices.Contains(ids(td.LeftOut), "a") }},
		{"note", func() error {
			if err := r.Note(brief, "c", "Lead with the date"); err != nil {
				return err
			}
			return r.NoteDone(brief, "c")
		}, store.ActNote, func(Today) bool {
			s, _ := r.Story(brief, "c")
			return s.Note == "Lead with the date"
		}},
		{"done", func() error { return r.Accept(brief, "c") }, store.ActAccept,
			func(td Today) bool { return td.InBrief[0].ID == "c" && td.InBrief[0].Accepted }},
		{"work", func() error { _, err := r.Work(brief, "b"); return err }, store.ActWork,
			func(td Today) bool { return slices.Index(ids(td.InBrief), "b") == 1 }},
	}
	for _, s := range steps {
		before := today(t, r, brief)
		beforeStory, _ := r.Story(brief, "c")
		if s.look(before) {
			t.Fatalf("%s: shows before the act", s.name)
		}
		if err := s.act(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		all := acts(t, r)
		last := all[len(all)-1]
		if last.Act != s.want || last.Brief != brief || last.Proposed == nil || last.Before == nil || last.After == nil {
			t.Errorf("%s: logged %+v", s.name, last)
		}
		after := today(t, r, brief)
		if !s.look(after) || !after.Undo || after.Redo {
			t.Errorf("%s: after the act %+v", s.name, after)
		}
		if ok, err := r.Undo(brief); !ok.Did() || err != nil {
			t.Fatalf("%s: undo %v %v", s.name, ok, err)
		}
		undone := today(t, r, brief)
		undoneStory, _ := r.Story(brief, "c")
		if !slices.Equal(ids(undone.InBrief), ids(before.InBrief)) || !slices.Equal(ids(undone.LeftOut), ids(before.LeftOut)) ||
			undoneStory.Note != beforeStory.Note || !undone.Redo {
			t.Errorf("%s: undone %+v, want it as before %+v", s.name, undone, before)
		}
		if all := acts(t, r); all[len(all)-1].Act != store.ActUndo || all[len(all)-1].Undoes != last.Seq || all[len(all)-1].Story != last.Story {
			t.Errorf("%s: the undo logged %+v", s.name, all[len(all)-1])
		}
		if ok, err := r.Redo(brief); !ok.Did() || err != nil {
			t.Fatalf("%s: redo %v %v", s.name, ok, err)
		}
		if redone := today(t, r, brief); !slices.Equal(ids(redone.InBrief), ids(after.InBrief)) || redone.Redo {
			t.Errorf("%s: redone %v, want %v", s.name, ids(redone.InBrief), ids(after.InBrief))
		}
	}
	// Undo goes back through every act, and then there is nothing more.
	for range steps {
		if ok, err := r.Undo(brief); !ok.Did() || err != nil {
			t.Fatalf("undo %v %v", ok, err)
		}
	}
	if ok, _ := r.Undo(brief); ok.Did() {
		t.Error("an undo with nothing left to undo")
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("after undoing everything %v", got)
	}
}

// A story moves past any other, whatever its section, and a move past
// an end of the brief goes round to the other end, as Shift K and Shift
// J do on Today, which Tim asked for on 14 December 2026.
func TestAStoryMovesPastAnyOther(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "security"), picked("c", "security"))
	for _, step := range []struct {
		by   int
		want []string
	}{
		{1, []string{"b", "a", "c"}},
		{1, []string{"b", "c", "a"}},
		{1, []string{"a", "b", "c"}},
		{-1, []string{"b", "c", "a"}},
		{-1, []string{"b", "a", "c"}},
	} {
		if err := r.Move(brief, "a", step.by); err != nil {
			t.Fatal(err)
		}
		if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, step.want) {
			t.Fatalf("after a move by %d the brief is %v, want %v", step.by, got, step.want)
		}
	}
	if err := r.Move(brief, "a", 2); err == nil {
		t.Error("a move by two")
	}
	// Z takes a move round the end back.
	if err := r.Move(brief, "b", -1); err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"a", "c", "b"}) {
		t.Fatalf("after b went round the brief is %v", got)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Errorf("after undoing the move round the brief is %v", got)
	}
}

// A story alone in the brief has nowhere to go, and an act that changes
// nothing is not logged.
func TestAStoryAloneInTheBriefStays(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"))
	before := len(acts(t, r))
	for _, by := range []int{-1, 1} {
		if err := r.Move(brief, "a", by); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(acts(t, r)); n != before {
		t.Errorf("%d lines logged for moves that moved nothing", n-before)
	}
}

// Shift J and Shift K sort Queued as they sort the brief, round from
// either end, and Z takes a step back, which Tim asked for on 14
// December 2026 (#92).
func TestAStoryOfQueuedMovesPastAnyOther(t *testing.T) {
	t.Parallel()
	queued := func(id string) store.Story {
		return store.Story{ID: id, Score: 4, State: store.StateQueued}
	}
	r, brief := briefOf(t, picked("a", "protocol"), queued("u1"), queued("u2"), queued("u3"))
	for _, step := range []struct {
		id   string
		by   int
		want []string
	}{
		{"u1", 1, []string{"u2", "u1", "u3"}},
		{"u1", 1, []string{"u2", "u3", "u1"}},
		{"u1", 1, []string{"u1", "u2", "u3"}},
		{"u1", -1, []string{"u2", "u3", "u1"}},
		{"u3", -1, []string{"u3", "u2", "u1"}},
	} {
		if err := r.Move(brief, step.id, step.by); err != nil {
			t.Fatal(err)
		}
		if got := ids(today(t, r, brief).Queued); !slices.Equal(got, step.want) {
			t.Fatalf("after %s moved by %d Queued is %v, want %v", step.id, step.by, got, step.want)
		}
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"a"}) {
		t.Errorf("a move in Queued changed the brief to %v", got)
	}
	if all := acts(t, r); all[len(all)-1].Act != store.ActMove || all[len(all)-1].Story != "u3" {
		t.Errorf("the move was logged as %+v", all[len(all)-1])
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	if got := ids(today(t, r, brief).Queued); !slices.Equal(got, []string{"u2", "u3", "u1"}) {
		t.Errorf("after Z Queued is %v", got)
	}
}

// A story alone in Queued has nowhere to go, and nothing is logged.
func TestAStoryAloneInQueuedStays(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), store.Story{ID: "u", Score: 4, State: store.StateQueued})
	for _, by := range []int{-1, 1} {
		if err := r.Move(brief, "u", by); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(acts(t, r)); n != 0 {
		t.Errorf("%d lines logged for moves that moved nothing", n)
	}
}

// Move story up and down on a story of Rejected change nothing and are no error,
// since a key pressed on a close call is an everyday thing.
func TestAStoryOfRejectedStaysWhereItIs(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), store.Story{ID: "c", Section: "protocol", Score: 4})
	for _, by := range []int{-1, 1} {
		if err := r.Move(brief, "c", by); err != nil {
			t.Errorf("a move by %d of a close call: %v", by, err)
		}
	}
	if n := len(acts(t, r)); n != 0 {
		t.Errorf("%d lines logged for moves that moved nothing", n)
	}
}

// A note kept and not yet logged when an act comes goes into the log
// before the act, so Z takes back the act and the note stays, whatever
// order the window's calls arrive in.
func TestANoteBeforeAnActIsLoggedFirst(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"))
	if err := r.Note(brief, "a", "Leads the brief."); err != nil {
		t.Fatal(err)
	}
	if err := r.Reject(brief, "a"); err != nil {
		t.Fatal(err)
	}
	if err := r.NoteDone(brief, "a"); err != nil {
		t.Fatal(err)
	}
	all := acts(t, r)
	if len(all) != 2 || all[0].Act != store.ActNote || all[1].Act != store.ActReject {
		t.Fatalf("logged %+v, want the note, then the reject", all)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	td := today(t, r, brief)
	if !slices.Contains(ids(td.InBrief), "a") {
		t.Errorf("Z left a out: %v", ids(td.InBrief))
	}
	b, _ := r.Store.Brief(brief)
	if s, _ := story(&b, "a"); s.Note != "Leads the brief." {
		t.Errorf("Z took the note too: %q", s.Note)
	}
}

// What Undo and Redo take from is read from the log once and kept, so a
// review opened again over the same log finds the same acts to undo and
// redo.
func TestTheBooksAreTheLogs(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"))
	for _, step := range []func() error{
		func() error { return r.Reject(brief, "a") },
		func() error { return r.Move(brief, "b", -1) },
		func() error { _, err := r.Undo(brief); return err },
		func() error { return r.Accept(brief, "a") },
		func() error { _, err := r.Undo(brief); return err },
		func() error { _, err := r.Undo(brief); return err },
		func() error { _, err := r.Redo(brief); return err },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
		again := &Review{Store: r.Store}
		got, err := r.bookOf(brief)
		if err != nil {
			t.Fatal(err)
		}
		want, err := again.bookOf(brief)
		if err != nil {
			t.Fatal(err)
		}
		seqs := func(ds []store.Decision) []int64 {
			var out []int64
			for _, d := range ds {
				out = append(out, d.Seq)
			}
			return out
		}
		if !slices.Equal(seqs(got.done), seqs(want.done)) || !slices.Equal(seqs(got.undone), seqs(want.undone)) {
			t.Errorf("kept done %v undone %v, the log has done %v undone %v", seqs(got.done), seqs(got.undone), seqs(want.done), seqs(want.undone))
		}
	}
}

// A note is kept as it is typed and logged once it is done, once.
func TestANoteIsLoggedOnceItIsDone(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"))
	for _, text := range []string{"S", "Sh", "Shorter"} {
		if err := r.Note(brief, "a", text); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(acts(t, r)); n != 0 {
		t.Errorf("%d lines logged while typing", n)
	}
	for range 2 {
		if err := r.NoteDone(brief, "a"); err != nil {
			t.Fatal(err)
		}
	}
	all := acts(t, r)
	if len(all) != 1 || all[0].Note != "Shorter" {
		t.Errorf("logged %+v, want the note once", all)
	}
	var before, after mark
	_ = json.Unmarshal(all[0].Before, &before)
	_ = json.Unmarshal(all[0].After, &after)
	if *before.Note != "" || *after.Note != "Shorter" || before.State != nil {
		t.Errorf("before %+v after %+v", before, after)
	}
}

// Acts, splits, undos, stories of Tim's own added and left, and grouping from
// several goroutines at once lose nothing and break no line of the log.
func TestActsFromSeveralGoroutines(t *testing.T) {
	t.Parallel()
	var ss []store.Story
	for i := range 12 {
		ss = append(ss, drafted(fmt.Sprintf("s%d", i)))
	}
	r, brief := briefOf(t, ss...)
	// A second source of each story, which a split takes out.
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for i := range b.Stories {
			x := "x" + b.Stories[i].ID
			b.Items = append(b.Items, store.Item{ID: x, URL: "https://x.example/" + x, Title: x, At: now})
			b.Stories[i].Items = append(b.Stories[i].Items, x)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Go(func() {
			for i := range 18 {
				id := fmt.Sprintf("s%d", (g*3+i)%12)
				switch i % 9 {
				case 5:
					_ = r.Pick(brief, id, i%2, i%2)
				case 6:
					_ = r.Edit(brief, id, 0, "Mine", "As typed.")
					_ = r.EditDone(brief, id)
				case 7:
					_ = r.TakeIn(brief, id)
					_ = r.Redrafted(brief, id, 1, "shorter")
				case 8:
					_, _ = r.Story(brief, id)
					_, _ = r.Preview(brief)
					// New story pressed and left, as the pane does.
					if own, err := r.Add(brief, GroupBrief); err == nil {
						_, _ = r.Leave(brief, own)
					}
				case 0:
					_ = r.Reject(brief, id)
				case 1:
					_ = r.Accept(brief, id)
				case 2:
					_ = r.Move(brief, id, 1)
					_, _ = r.Split(brief, id, "x"+id, "", false)
					_ = r.Merge(brief, id, fmt.Sprintf("s%d", (g*3+i+1)%12))
				case 3:
					_, _ = r.Undo(brief)
				case 4:
					_ = r.Store.UpdateBrief(brief, func(b *store.Brief) error {
						stories.Apply(b, stories.Plan(b, nil, nil).Joinings)
						stories.Order(b)
						return nil
					})
				}
				_, _ = r.Today(brief)
			}
		})
	}
	wg.Wait()
	b, _ := r.Store.Brief(brief)
	seen := map[string]bool{}
	for _, id := range b.Order {
		if seen[id] {
			t.Errorf("%s is twice in the order %v", id, b.Order)
		}
		seen[id] = true
	}
	if _, err := r.Store.Decisions().All(); err != nil {
		t.Error(err)
	}
	// Each one added was left empty, so it went, unless another act
	// named it first: none other does, so none is listed.
	td, err := r.Today(brief)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range slices.Concat(td.InBrief, td.Queued, td.LeftOut) {
		if row.Own {
			t.Errorf("a story of Tim's own left empty is still listed: %+v", row)
		}
	}
}

// The browser is handed only a web page's address, read from the brief:
// an item whose address is a file, or no address at all, opens nothing.
func TestOnlyAWebPageOpens(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"))
	if u, err := r.ItemLink(brief, "a", 0); err != nil || u != "https://a.example/a" {
		t.Errorf("ItemLink = %q, %v", u, err)
	}
	if _, err := r.ItemLink(brief, "a", 1); err == nil {
		t.Error("an item the story does not have opened")
	}
	for _, bad := range []string{"file:///etc/passwd", "javascript:alert(1)", "https://", "ethertimes://x"} {
		err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
			b.Items[0].URL = bad
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if u, err := r.ItemLink(brief, "a", 0); err == nil {
			t.Errorf("%s opened as %q", bad, u)
		}
	}
}

// A key on Today, an act and the Today it answers with, on a brief of
// 400 stories and a log of 20,000 lines from earlier briefs: what the
// window waits on before the row moves, see Performance in the pull
// request. go test -run '^$' -bench AnAct ./internal/review
func BenchmarkAnActWithALongLog(b *testing.B) {
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		b.Fatal(err)
	}
	for i := range 20000 {
		if _, err := st.Decisions().Append(store.Decision{Act: store.ActReject, Brief: "earlier", Story: fmt.Sprintf("s%d", i%400), Note: "an earlier note"}); err != nil {
			b.Fatal(err)
		}
	}
	br, err := st.OpenBrief(now)
	if err != nil {
		b.Fatal(err)
	}
	err = st.UpdateBrief(br.ID, func(br *store.Brief) error {
		for i := range 400 {
			id := fmt.Sprintf("s%d", i)
			it := store.Item{ID: "i" + id, URL: "https://a.example/" + id, Title: "Story " + id, Text: "What the item says, in a sentence or two of plain text.", At: now}
			br.Items = append(br.Items, it)
			br.Stories = append(br.Stories, store.Story{ID: id, Items: []string{it.ID}, Headline: it.Title, Section: "protocol", State: store.StateBrief, Judged: "j", Score: 3})
		}
		stories.Order(br)
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	r := &Review{Store: st}
	for b.Loop() {
		if err := r.Reject(br.ID, "s1"); err != nil {
			b.Fatal(err)
		}
		if _, err := r.Today(br.ID); err != nil {
			b.Fatal(err)
		}
		if err := r.Accept(br.ID, "s1"); err != nil {
			b.Fatal(err)
		}
		if _, err := r.Today(br.ID); err != nil {
			b.Fatal(err)
		}
	}
}

// The Preview of the open brief and the calendar's list of days, with
// 60 briefs of 150 stories, 10 of them drafted, 59 sent: what Preview
// and the calendar beside the date wait on once the briefs pile up, see
// the pull request of batch 3 for the numbers.
func BenchmarkPreviewAndBriefs(b *testing.B) {
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		b.Fatal(err)
	}
	var last string
	for d := range 60 {
		br, err := st.OpenBrief(now.AddDate(0, 0, d-59))
		if err != nil {
			b.Fatal(err)
		}
		last = br.ID
		err = st.UpdateBrief(br.ID, func(br *store.Brief) error {
			for i := range 150 {
				id := fmt.Sprintf("s%d", i)
				it := store.Item{ID: "i" + id, URL: "https://a.example/" + id, Title: "Story " + id, Text: "What the item says, in a sentence or two of plain text.", At: now}
				br.Items = append(br.Items, it)
				s := store.Story{ID: id, Items: []string{it.ID}, Headline: it.Title, Section: "protocol", Judged: "j", Score: 3}
				if i < 10 {
					s.State = store.StateBrief
					s.Drafts = []store.Draft{{Headline: "Fork date set", Blurb: "Client teams agreed on the date of the fork in today's call."}}
				}
				br.Stories = append(br.Stories, s)
			}
			if d < 59 {
				br.Step, br.Link = store.StepSent, "https://example.org/"+br.ID
			}
			stories.Order(br)
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	r := &Review{Store: st}
	b.Run("Preview", func(b *testing.B) {
		for b.Loop() {
			if _, err := r.Preview(last); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Days", func(b *testing.B) {
		for b.Loop() {
			if _, err := r.Days(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// A story about another chain that Today does not show is there for good
// once anything acted on it: taken in for its bookmark and taken back
// with Z, or taken out of Queued by the app after three days. The others
// do not come with it.
func TestAStoryOfAnotherChainStaysOnceItWasActedOn(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t,
		store.Story{ID: "aptos", Elsewhere: true, Unlisted: true},
		store.Story{ID: "marked", Elsewhere: true, Unlisted: true},
		store.Story{ID: "old", Elsewhere: true, Unlisted: true})
	if td := today(t, r, brief); len(td.LeftOut) != 0 {
		t.Fatalf("Rejected lists %v before anything acted on them, want none", ids(td.LeftOut))
	}
	bookmark(t, r, brief, "marked")
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for i := range b.Items {
			if b.Items[i].Title == "old" {
				b.Items[i].At = now.AddDate(0, 0, -store.FreshDays)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := r.Queue(brief, "old"); err != nil {
		t.Fatal(err)
	}
	if q, err := r.AutoQueue(brief, 1); err != nil || !slices.Equal(q.Out, []string{"old"}) {
		t.Fatalf("the app did %+v, %v, want old taken out of Queued", q, err)
	}
	if in, err := r.TakeBookmarked(brief); err != nil || !slices.Equal(in, []string{"marked"}) {
		t.Fatalf("the app took in %v, %v, want marked", in, err)
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, "marked") == GroupBrief {
		t.Fatalf("Z did %v, %v, want marked out of the brief", undone, err)
	}
	got := ids(today(t, r, brief).LeftOut)
	slices.Sort(got)
	if !slices.Equal(got, []string{"marked", "old"}) {
		t.Errorf("Rejected lists %v, want marked and old, and never aptos", got)
	}
}

// Rejected is in score order, from the best to the worst, as Tim asked
// on 14 December 2026: the judge's score, then the story of more items,
// then the news of a recent brief told again, whatever its score, then
// the stories of changes to code alone, unjudged, as he chose on
// 17 December, then a story not about Ethereum whose items name it, and
// last a story set aside as not about crypto at all, as he asked on 16
// December. A wire's that hardly speaks of Ethereum is not there. A story
// Tim rejects goes on top, whatever its score, as he asked on 17
// December, and Z takes it back into the brief.
func TestRejectedIsInScoreOrder(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t,
		store.Story{ID: "a", Section: "protocol", State: store.StateBrief, Score: 4},
		store.Story{ID: "low", Score: 2},
		store.Story{ID: "aside", Aside: true},
		store.Story{ID: "chain", Score: 5, Elsewhere: true},
		store.Story{ID: "aptos", Score: 5, Elsewhere: true, Unlisted: true},
		store.Story{ID: "pr"},
		store.Story{ID: "prs"},
		store.Story{ID: "gala", Score: 5, Again: &store.Again{Brief: "2026-12-09", Story: "bridge"}},
		store.Story{ID: "close", Score: 3},
		store.Story{ID: "new"},
		store.Story{ID: "high", Score: 4},
		store.Story{ID: "closer", Score: 3})
	scores := map[string]int{"a": 1, "low": 2, "chain": 5, "close": 3, "new": 0, "high": 4, "closer": 3, "gala": 5}
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for i := range b.Items {
			if b.Items[i].Title == "pr" || b.Items[i].Title == "prs" {
				b.Items[i].Kind, b.Items[i].Code = "merged", true
			}
		}
		// Of two stories of code, the one of more items first.
		more := store.Item{ID: "more", URL: "https://a.example/more", Title: "more", At: now, Kind: "issue", Code: true}
		b.Items = append(b.Items, more)
		for i := range b.Stories {
			s := &b.Stories[i]
			s.Score = scores[s.ID]
			if s.ID == "pr" || s.ID == "prs" {
				s.Judged = ""
			}
			if s.ID == "prs" {
				s.Items = append(s.Items, more.ID)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, brief).LeftOut); !slices.Equal(got, []string{"high", "close", "closer", "low", "new", "gala", "prs", "pr", "chain", "aside"}) {
		t.Fatalf("Rejected lists %v, want the best first and the worst last", got)
	}
	if err := r.Reject(brief, "a"); err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, brief).LeftOut); !slices.Equal(got, []string{"a", "high", "close", "closer", "low", "new", "gala", "prs", "pr", "chain", "aside"}) {
		t.Fatalf("after a is rejected Rejected lists %v, want it on top", got)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	td := today(t, r, brief)
	if got := ids(td.LeftOut); slices.Contains(got, "a") || !slices.Contains(ids(td.InBrief), "a") {
		t.Fatalf("after Z, Rejected lists %v and the brief %v", got, ids(td.InBrief))
	}
}

// Queued is sorted by a drag like the brief, Tim's ask, 13 December
// 2026: the order he gives it stays, a story that comes into the list
// shows first, one that leaves it leaves his order, and Z takes back
// each step, the order with it. Rejected takes no drag.
func TestQueuedKeepsTheOrderTimDraggedItInto(t *testing.T) {
	t.Parallel()
	queued := func(id string) store.Story {
		return store.Story{ID: id, Score: 4, State: store.StateQueued}
	}
	r, brief := briefOf(t, picked("a", "protocol"), queued("u1"), queued("u2"), queued("u3"),
		store.Story{ID: "x"}, store.Story{ID: "y"})
	inQueue := func() []string { return ids(today(t, r, brief).Queued) }
	rejected := func() []string { return ids(today(t, r, brief).LeftOut) }
	step := func(name string, err error, list func() []string, want ...string) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := list(); !slices.Equal(got, want) {
			t.Fatalf("%s: the list is %v, want %v", name, got, want)
		}
	}
	undo := func() error { _, err := r.Undo(brief); return err }
	redo := func() error { _, err := r.Redo(brief); return err }

	step("the list's order", nil, inQueue, "u1", "u2", "u3")
	step("u3 dragged above u1", r.Place(brief, "u3", "u1"), inQueue, "u3", "u1", "u2")
	step("u1 dragged to the end", r.Place(brief, "u1", ""), inQueue, "u3", "u2", "u1")
	step("Z", undo(), inQueue, "u3", "u1", "u2")
	step("Shift Z", redo(), inQueue, "u3", "u2", "u1")
	step("a story queued comes in first", r.Queue(brief, "a"), inQueue, "a", "u3", "u2", "u1")
	step("a story rejected leaves the order", r.Reject(brief, "u2"), inQueue, "a", "u3", "u1")
	step("and goes on top of Rejected", nil, rejected, "u2", "x", "y")
	step("Z puts it back where Tim had it", undo(), inQueue, "a", "u3", "u2", "u1")

	if err := r.Reject(brief, "u1"); err != nil {
		t.Fatal(err)
	}
	if err := r.Place(brief, "y", "x"); err == nil {
		t.Error("a story of Rejected was dragged out of its score order")
	}
	step("Rejected takes no drag", nil, rejected, "u1", "x", "y")
	if err := r.Place(brief, "u3", "x"); err == nil {
		t.Error("a story was placed before one of another list")
	}
	all := acts(t, r)
	if last := all[len(all)-1]; last.Act != store.ActReject {
		t.Errorf("a failed place was logged: %+v", last)
	}
}

// The stories Tim marked done stand on top of their list whatever comes
// into it, as he said on 21 December 2026 when a story he took into the
// brief while its research ran pushed them down: a story he moves, at
// rest or worked on, one the app takes in or queues, and one merged with
// a done one all go under the lowest done, and Z takes each back.
func TestWhatComesIntoAListGoesUnderTheDone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		state string
		group string
		move  func(r *Review, brief, id string) error
		// from is the state of the story moved, before.
		from string
	}{
		{"Brief", store.StateBrief, GroupBrief, (*Review).TakeIn, store.StateQueued},
		{"Brief from Rejected", store.StateBrief, GroupBrief, (*Review).TakeIn, store.StateReject},
		{"Queued", store.StateQueued, GroupQueued, (*Review).Queue, store.StateBrief},
		{"Rejected", store.StateReject, GroupLeftOut, (*Review).Reject, store.StateBrief},
		{"Rejected by Queue pressed again", store.StateReject, GroupLeftOut, (*Review).Reopen, store.StateQueued},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var ss []store.Story
			for _, id := range []string{"d", "e", "w"} {
				s := drafted(id)
				s.State = c.state
				ss = append(ss, s)
			}
			for _, id := range []string{"m", "n", "o"} {
				ss = append(ss, store.Story{ID: id, State: c.from, Score: 5})
			}
			r, brief := briefOf(t, ss...)
			list := func() []string {
				td := today(t, r, brief)
				return ids(map[string][]Row{GroupBrief: td.InBrief, GroupQueued: td.Queued, GroupLeftOut: td.LeftOut}[c.group])
			}
			step := func(name string, err error, want ...string) {
				t.Helper()
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if got := list(); !slices.Equal(got, want) {
					t.Fatalf("%s: the list is %v, want %v", name, got, want)
				}
			}
			work := func(id string) error { _, err := r.Work(brief, id); return err }
			undo := func() error { _, err := r.Undo(brief); return err }
			redo := func() error { _, err := r.Redo(brief); return err }
			if err := r.Accept(brief, "d"); err != nil {
				t.Fatal(err)
			}
			step("Done on e", r.Accept(brief, "e"), "d", "e", "w")
			step("m moved in", c.move(r, brief, "m"), "d", "e", "m", "w")
			step("Z", undo(), "d", "e", "w")
			step("Shift Z", redo(), "d", "e", "m", "w")
			if err := work("n"); err != nil {
				t.Fatal(err)
			}
			step("n moved in while it is worked on", c.move(r, brief, "n"), "d", "e", "n", "m", "w")
			step("Research on w, over n", work("w"), "d", "e", "w", "n", "m")
			step("w's drafts land", r.ResearchDrafted(brief, "w", 1), "d", "e", "w", "n", "m")
			if err := r.Accept(brief, "o"); err != nil {
				t.Fatal(err)
			}
			step("o moved in done, the last of the done", c.move(r, brief, "o"), "d", "e", "o", "w", "n", "m")
			step("Done taken off d", r.Undone(brief, "d"), "e", "o", "d", "w", "n", "m")
			step("Z", undo(), "d", "e", "o", "w", "n", "m")
			step("Done taken off o, the lowest done", r.Undone(brief, "o"), "d", "e", "o", "w", "n", "m")
		})
	}
}

// Whatever Tim and the app do, in any order, the stories done stand on
// top of every list: only a drag, or Shift J and K, puts another over
// them, and none is among these acts.
func TestTheDoneStandOnTopWhateverIsDone(t *testing.T) {
	t.Parallel()
	for seed := range uint64(60) {
		rnd := rand.New(rand.NewPCG(seed, 0))
		var ss []store.Story
		all := []string{"a", "b", "c", "d", "e", "f", "g"}
		for i, id := range all {
			s := drafted(id)
			s.State, s.Score = []string{store.StateBrief, store.StateQueued, ""}[i%3], i%5
			ss = append(ss, s)
		}
		r, brief := briefOf(t, ss...)
		app := func(move func() error) error {
			r.mu.Lock()
			defer r.mu.Unlock()
			return move()
		}
		told := func(_ bool, err error) error { return err }
		stepped := func(_ Step, err error) error { return err }
		acts := []struct {
			name string
			do   func(id string) error
		}{
			{"Done", func(id string) error { return r.Accept(brief, id) }},
			{"Done again", func(id string) error { return r.Undone(brief, id) }},
			{"A", func(id string) error { return r.TakeIn(brief, id) }},
			{"Queue", func(id string) error { return r.Queue(brief, id) }},
			{"Reject", func(id string) error { return r.Reject(brief, id) }},
			{"Queue again", func(id string) error { return r.Reopen(brief, id) }},
			{"Research", func(id string) error { return told(r.Work(brief, id)) }},
			{"drafts land", func(id string) error { return r.ResearchDrafted(brief, id, 1) }},
			{"own research", func(id string) error { return told(r.Began(brief, id, false)) }},
			{"own drafts land", func(id string) error { return told(r.Ended(brief, id, false)) }},
			{"Stop", func(id string) error { return told(r.Halted(brief, id)) }},
			{"Z", func(string) error { return stepped(r.Undo(brief)) }},
			{"Shift Z", func(string) error { return stepped(r.Redo(brief)) }},
			{"the app after a Collect", func(id string) error {
				s, err := r.Story(brief, id)
				if err != nil {
					return err
				}
				switch s.Group {
				case GroupQueued:
					return app(func() error { return r.autoMove(brief, id, store.ActAutoUnqueue, "") })
				case GroupLeftOut:
					return app(func() error { return r.autoTakeIn(brief, id, store.ActAutoTakeIn, nil) })
				}
				return nil
			}},
		}
		var did []string
		for range 40 {
			// Every third act is a Done, so most lists hold a few done.
			act, id := acts[max(0, rnd.IntN(len(acts)*3/2)-len(acts)/2)], all[rnd.IntN(len(all))]
			did = append(did, act.name+" "+id)
			if err := act.do(id); err != nil {
				t.Fatalf("seed %d, %v: %v", seed, did, err)
			}
			td := today(t, r, brief)
			for name, rows := range map[string][]Row{"Brief": td.InBrief, "Queued": td.Queued, "Rejected": td.LeftOut} {
				for i := 1; i < len(rows); i++ {
					if rows[i].Accepted && !rows[i-1].Accepted {
						t.Fatalf("seed %d, %v: in %s %s, done, stands under %s: %v", seed, did, name, rows[i].ID, rows[i-1].ID, ids(rows))
					}
				}
			}
		}
	}
}

// What the app moves by itself after a Collect goes under the stories
// done too: its picks for the brief, the best first, what it queues, and
// a story done that it takes back to Rejected stands on top there.
func TestWhatTheAppMovesGoesUnderTheDone(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t,
		store.Story{ID: "d", State: store.StateBrief}, store.Story{ID: "w", State: store.StateBrief},
		store.Story{ID: "qd", State: store.StateQueued}, store.Story{ID: "qw", State: store.StateQueued},
		store.Story{ID: "x", Score: 5}, store.Story{ID: "y", Score: 4}, store.Story{ID: "v", Score: 5})
	for _, id := range []string{"d", "qd"} {
		if err := r.Accept(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	app := func(move func() error) {
		t.Helper()
		r.mu.Lock()
		defer r.mu.Unlock()
		if err := move(); err != nil {
			t.Fatal(err)
		}
	}
	app(func() error { return r.autoTakeIn(brief, "x", store.ActAutoTakeIn, nil) })
	app(func() error { return r.autoTakeIn(brief, "y", store.ActAutoTakeIn, []string{"x"}) })
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"d", "x", "y", "w"}) {
		t.Errorf("Brief is %v, want the app's picks under d", got)
	}
	app(func() error { return r.autoMove(brief, "v", store.ActAutoQueue, store.StateQueued) })
	if got := ids(today(t, r, brief).Queued); !slices.Equal(got, []string{"qd", "v", "qw"}) {
		t.Errorf("Queued is %v, want what the app queued under qd", got)
	}
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	if err := r.Reject(brief, "w"); err != nil {
		t.Fatal(err)
	}
	app(func() error { return r.autoMove(brief, "qd", store.ActAutoUnqueue, "") })
	if got := ids(today(t, r, brief).LeftOut); len(got) < 2 || got[0] != "qd" || got[1] != "w" {
		t.Errorf("Rejected is %v, want qd, done, over w", got)
	}
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, r, brief, "qd"); got.State != store.StateQueued || !got.Done {
		t.Errorf("Z brought qd back to %q, done %v, want it queued and done as it was", got.State, got.Done)
	}
}

// Shift Z puts a story back into Rejected as it stood there, and a story
// done that the app put there meanwhile keeps its place on top.
func TestRedoKeepsTheDoneTheAppMovedMeanwhile(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t,
		store.Story{ID: "x", State: store.StateBrief}, store.Story{ID: "q", State: store.StateQueued},
		store.Story{ID: "h1", Score: 5}, store.Story{ID: "h2", Score: 4})
	if err := r.Accept(brief, "q"); err != nil {
		t.Fatal(err)
	}
	if err := r.Reject(brief, "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	err := r.autoMove(brief, "q", store.ActAutoUnqueue, "")
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Redo(brief); err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, brief).LeftOut); !slices.Equal(got, []string{"q", "x", "h1", "h2"}) {
		t.Errorf("Rejected is %v, want q, done, still on top", got)
	}
}

// Drafts that land on a story marked done while they were written leave
// it in its place, and it is no longer worked on: it stayed so for good,
// and once its Done was taken off, every Research pressed went under it.
func TestDraftsLandingOnAStoryDoneEndItsWork(t *testing.T) {
	t.Parallel()
	for _, own := range []bool{false, true} {
		a := drafted("a")
		a.State = store.StateBrief
		r, brief := briefOf(t, a, store.Story{ID: "b", State: store.StateBrief}, store.Story{ID: "c", State: store.StateBrief})
		if _, err := r.Work(brief, "a"); err != nil {
			t.Fatal(err)
		}
		if err := r.Accept(brief, "a"); err != nil {
			t.Fatal(err)
		}
		land := func() error { return r.ResearchDrafted(brief, "a", 1) }
		if own {
			land = func() error { _, err := r.Ended(brief, "a", false); return err }
		}
		if err := land(); err != nil {
			t.Fatal(err)
		}
		if err := r.Undone(brief, "a"); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Work(brief, "c"); err != nil {
			t.Fatal(err)
		}
		if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"c", "a", "b"}) {
			t.Errorf("the app's own %v: Brief is %v, want c, worked on, over a, whose work ended", own, got)
		}
	}
}

// A story Tim moves goes on top of the list it moves into, Brief,
// Queued or Rejected alike, whatever its score, as he asked on 17
// December 2026, and under the stories done, as he asked on 21 December: in Queued it stood where its score put it, and in the
// brief at the foot. Z puts it back where it stood, and Shift Z on top
// again. A story of his own he adds stands at the end, where New story
// is.
func TestAStoryMovedGoesOnTopOfItsList(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t,
		store.Story{ID: "b1", State: store.StateBrief, Score: 4},
		store.Story{ID: "b2", State: store.StateBrief, Score: 3},
		store.Story{ID: "b3", State: store.StateBrief, Score: 2},
		store.Story{ID: "q1", State: store.StateQueued, Score: 5},
		store.Story{ID: "q2", State: store.StateQueued, Score: 3},
		store.Story{ID: "r1", Score: 5},
		store.Story{ID: "r2", Score: 4},
		store.Story{ID: "lo", Score: 1})
	lists := func() [3][]string {
		td := today(t, r, brief)
		return [3][]string{ids(td.InBrief), ids(td.Queued), ids(td.LeftOut)}
	}
	step := func(name string, err error, brief, queued, rejected []string) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, want := lists(), [3][]string{brief, queued, rejected}; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: Brief, Queued and Rejected hold %v, want %v", name, got, want)
		}
	}
	undo := func() error { _, err := r.Undo(brief); return err }
	redo := func() error { _, err := r.Redo(brief); return err }
	b := func(ids ...string) []string { return ids }

	step("the lists as they came", nil, b("b1", "b2", "b3"), b("q1", "q2"), b("r1", "r2", "lo"))
	step("the story scored lowest queued", r.Queue(brief, "lo"), b("b1", "b2", "b3"), b("lo", "q1", "q2"), b("r1", "r2"))
	step("a story of the brief rejected", r.Reject(brief, "b2"), b("b1", "b3"), b("lo", "q1", "q2"), b("b2", "r1", "r2"))
	step("and another", r.Reject(brief, "b1"), b("b3"), b("lo", "q1", "q2"), b("b1", "b2", "r1", "r2"))
	step("a story taken into the brief", r.TakeIn(brief, "r2"), b("r2", "b3"), b("lo", "q1", "q2"), b("b1", "b2", "r1"))
	step("a story marked done in Rejected stays there, on top", r.Accept(brief, "b2"), b("r2", "b3"), b("lo", "q1", "q2"), b("b2", "b1", "r1"))
	step("Queue pressed again puts it under b2, done", r.Reopen(brief, "lo"), b("r2", "b3"), b("q1", "q2"), b("b2", "lo", "b1", "r1"))
	step("Z", undo(), b("r2", "b3"), b("lo", "q1", "q2"), b("b2", "b1", "r1"))
	step("Shift Z", redo(), b("r2", "b3"), b("q1", "q2"), b("b2", "lo", "b1", "r1"))
	step("a story rejected in Rejected stays where it is", r.Reject(brief, "r1"), b("r2", "b3"), b("q1", "q2"), b("b2", "lo", "b1", "r1"))
	step("a story dropped on Queued", r.Queue(brief, "b3"), b("r2"), b("b3", "q1", "q2"), b("b2", "lo", "b1", "r1"))
	id, err := r.Add(brief, GroupQueued)
	step("a story of Tim's own added to Queued", err, b("r2"), b("b3", "q1", "q2", id), b("b2", "lo", "b1", "r1"))
	own, err := r.Add(brief, GroupBrief)
	step("and to the brief", err, b("r2", own), b("b3", "q1", "q2", id), b("b2", "lo", "b1", "r1"))
	for range 10 {
		if err := undo(); err != nil {
			t.Fatal(err)
		}
	}
	step("Z all the way back", nil, b("b1", "b2", "b3"), b("q1", "q2"), b("r1", "r2", "lo"))
	if was, err := r.Store.Brief(brief); err != nil || len(was.Hand) != 0 {
		t.Fatalf("after Z all the way back the lists keep the orders %v (%v), want none", was.Hand, err)
	}

	// The app's own acts move a story where its list puts it: one it
	// takes back to Rejected three days on stands by its score, not on top.
	step("r1 rejected", r.Reject(brief, "r1"), b("b1", "b2", "b3"), b("q1", "q2"), b("r1", "r2", "lo"))
	r.mu.Lock()
	err = r.autoMove(brief, "q2", store.ActAutoUnqueue, "")
	r.mu.Unlock()
	step("q2 taken back by the app", err, b("b1", "b2", "b3"), b("q1"), b("r1", "r2", "q2", "lo"))
	// And Shift Z after Z puts a story over the ones Tim placed again,
	// though the app moved another between them, which stays first in
	// Queued as what the app queues does.
	step("lo queued", r.Queue(brief, "lo"), b("b1", "b2", "b3"), b("lo", "q1"), b("r1", "r2", "q2"))
	step("Z", undo(), b("b1", "b2", "b3"), b("q1"), b("r1", "r2", "q2", "lo"))
	r.mu.Lock()
	err = r.autoMove(brief, "r2", store.ActAutoQueue, store.StateQueued)
	r.mu.Unlock()
	step("r2 queued by the app", err, b("b1", "b2", "b3"), b("q1", "r2"), b("r1", "q2", "lo"))
	step("Shift Z", redo(), b("b1", "b2", "b3"), b("r2", "lo", "q1"), b("r1", "q2"))
}

// Done pressed again, or Reject, takes back what was decided, and the
// story goes where its score puts it. A story queued stays in Queued
// whatever its score. Each is undone by Z.
func TestDecidedAndQueuedByHand(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"))
	if err := r.Accept(brief, "a"); err != nil {
		t.Fatal(err)
	}
	if td := today(t, r, brief); !td.InBrief[0].Accepted {
		t.Fatalf("a is not decided: %+v", td.InBrief[0])
	}
	if err := r.Undone(brief, "a"); err != nil {
		t.Fatal(err)
	}
	if td := today(t, r, brief); td.InBrief[0].Accepted || !slices.Contains(ids(td.InBrief), "a") {
		t.Fatalf("after Done again a is %+v", td.InBrief)
	}
	if err := r.Queue(brief, "b"); err != nil {
		t.Fatal(err)
	}
	td := today(t, r, brief)
	if !slices.Equal(ids(td.Queued), []string{"b"}) || slices.Contains(ids(td.InBrief), "b") {
		t.Fatalf("b queued is in %v / %v", ids(td.InBrief), ids(td.Queued))
	}
	if all := acts(t, r); all[len(all)-1].Act != store.ActQueue || all[len(all)-2].Act != store.ActReopen {
		t.Errorf("logged %+v", all)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Z put the brief back as %v", got)
	}
}

// Done pressed again keeps a story in the brief: it is not done any
// more, and goes under the stories still done, or stays where it stands
// with none. Reject or Queue pressed again leaves
// the story in Rejected, by its score.
func TestDoneAgainKeepsTheStoryInTheBrief(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"),
		store.Story{ID: "open", Section: "protocol", Score: 4},
		store.Story{ID: "out", Section: "protocol"})
	for _, id := range []string{"open", "out"} {
		if err := r.TakeIn(brief, id); err != nil {
			t.Fatal(err)
		}
		if err := r.Accept(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	before := ids(today(t, r, brief).InBrief)
	for _, id := range []string{"open", "out"} {
		if err := r.Undone(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	td := today(t, r, brief)
	if got := ids(td.InBrief); !slices.Equal(got, []string{"out", "open", "a"}) {
		t.Fatalf("after Done again the brief is %v, want open under out, done then", got)
	}
	for _, row := range td.InBrief {
		if row.Accepted {
			t.Errorf("%s is still done", row.ID)
		}
	}
	if err := r.Accept(brief, "open"); err != nil {
		t.Fatal(err)
	}
	// Done again puts it on top, under no story done.
	if td := today(t, r, brief); !slices.Equal(ids(td.InBrief), before) || td.InBrief[0].ID != "open" || !td.InBrief[0].Accepted {
		t.Fatalf("Done a third time: %+v", td.InBrief)
	}
	if err := r.Reject(brief, "out"); err != nil {
		t.Fatal(err)
	}
	if err := r.Reopen(brief, "out"); err != nil {
		t.Fatal(err)
	}
	if td := today(t, r, brief); slices.Contains(ids(td.InBrief), "out") || !slices.Contains(ids(td.LeftOut), "out") {
		t.Fatalf("Reject again put out in %v / %v", ids(td.InBrief), ids(td.LeftOut))
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	if got := ids(today(t, r, brief).LeftOut); !slices.Equal(got, []string{"out"}) {
		t.Errorf("Z after Reject again: left out %v", got)
	}
	// Queue pressed again leaves the story in Rejected too, where the
	// judge puts it, not in the brief.
	if err := r.Queue(brief, "open"); err != nil {
		t.Fatal(err)
	}
	if err := r.Reopen(brief, "open"); err != nil {
		t.Fatal(err)
	}
	if td := today(t, r, brief); slices.Contains(ids(td.InBrief), "open") || !slices.Contains(ids(td.LeftOut), "open") {
		t.Errorf("Queue again put open in %v / %v", ids(td.InBrief), ids(td.LeftOut))
	}
}

// Done is Tim's own mark that he worked on a story, so it stays with the
// story wherever he moves it, Queued and Rejected too, and back into the
// brief, as he asked on 16 December 2026. Done pressed again takes the
// mark off where the story stands, and Z puts it back.
func TestDoneStaysWithTheStoryWhereverItGoes(t *testing.T) {
	t.Parallel()
	// old is a story a build before Done wrote: accepted, with no mark.
	r, brief := briefOf(t, picked("a", "protocol"), picked("s", "protocol"),
		store.Story{ID: "old", Section: "protocol", State: store.StateAccept})
	at := func(id string) (string, Row) {
		t.Helper()
		td := today(t, r, brief)
		for list, rows := range map[string][]Row{"brief": td.InBrief, "queued": td.Queued, "rejected": td.LeftOut} {
			for _, row := range rows {
				if row.ID == id {
					return list, row
				}
			}
		}
		t.Fatalf("%s is in no list", id)
		return "", Row{}
	}
	step := func(name string, err error, id, list string, done bool) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, row := at(id); got != list || row.Accepted != done {
			t.Fatalf("%s: %s is in %s, done %v, want %s, done %v", name, id, got, row.Accepted, list, done)
		}
	}
	undo := func() error { _, err := r.Undo(brief); return err }
	redo := func() error { _, err := r.Redo(brief); return err }

	step("a story an older build accepted", nil, "old", "brief", true)
	step("Done", r.Accept(brief, "s"), "s", "brief", true)
	step("queued", r.Queue(brief, "s"), "s", "queued", true)
	step("taken back in", r.TakeIn(brief, "s"), "s", "brief", true)
	// In the file a done story in the brief is accepted, as every build
	// reads it.
	if got := stored(t, r, brief, "s"); got.State != store.StateAccept || !got.Done {
		t.Fatalf("taken back in, s is written as %q, done %v", got.State, got.Done)
	}
	step("rejected", r.Reject(brief, "s"), "s", "rejected", true)
	step("dropped on Queued's tab", r.Queue(brief, "s"), "s", "queued", true)
	step("Queue pressed again", r.Reopen(brief, "s"), "s", "rejected", true)
	step("Z", undo(), "s", "queued", true)
	step("Done pressed again in Queued", r.Undone(brief, "s"), "s", "queued", false)
	step("Z gives the mark back", undo(), "s", "queued", true)
	step("Shift Z takes it off again", redo(), "s", "queued", false)
	step("Z", undo(), "s", "queued", true)
	step("dropped on Brief's tab", r.TakeIn(brief, "s"), "s", "brief", true)
	step("Done pressed again in the brief", r.Undone(brief, "s"), "s", "brief", false)
	step("Z", undo(), "s", "brief", true)
	// Z takes back the take in, the queue, the reject, the take in, the
	// queue and the Done.
	for range 6 {
		if err := undo(); err != nil {
			t.Fatal(err)
		}
	}
	step("Z back to before Done", nil, "s", "brief", false)
	step("Done pressed again on the older build's story", r.Undone(brief, "old"), "old", "brief", false)
}

// stored is the story id as the brief's file holds it.
func stored(t *testing.T, r *Review, brief, id string) store.Story {
	t.Helper()
	b, err := r.Store.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	s, err := story(&b, id)
	if err != nil {
		t.Fatal(err)
	}
	return *s
}

// A story of Tim's own keeps its Done too: queued and taken back into
// the brief with Q again, it is done there, and accepted in the file.
func TestAStoryOfTimsOwnKeepsItsDone(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"))
	id, err := r.Add(brief, GroupQueued)
	if err != nil {
		t.Fatal(err)
	}
	for _, act := range []func(string, string) error{r.Accept, r.Queue, r.Reopen} {
		if err := act(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := stored(t, r, brief, id); got.State != store.StateAccept || !got.Done {
		t.Fatalf("queued and taken back in, the story is %q, done %v", got.State, got.Done)
	}
}

// A story merged into another leaves its Done with it: the story that
// kept the items is done when either was, and Z gives each its own back.
func TestAMergeKeepsTheDoneOfEither(t *testing.T) {
	t.Parallel()
	queued := func(id string) store.Story { return store.Story{ID: id, Score: 4, State: store.StateQueued} }
	r, brief := briefOf(t, picked("a", "protocol"), queued("keep"), queued("gone"))
	if err := r.Accept(brief, "gone"); err != nil {
		t.Fatal(err)
	}
	if err := r.Queue(brief, "gone"); err != nil {
		t.Fatal(err)
	}
	if err := r.Merge(brief, "keep", "gone"); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, r, brief, "keep"); got.State != store.StateQueued || !got.Done {
		t.Fatalf("merged, keep is %q, done %v, want queued and done", got.State, got.Done)
	}
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	if k, g := stored(t, r, brief, "keep"), stored(t, r, brief, "gone"); k.Done || !g.Done {
		t.Fatalf("Z, keep done %v and gone done %v, want only gone", k.Done, g.Done)
	}
}

// A line a build before Done wrote has no Done in its marks: there an
// accepted story was done and any other not, so Z on its Done takes the
// mark off.
func TestZOnADoneOfAnOlderBuild(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), store.Story{ID: "old", Section: "protocol", State: store.StateAccept})
	if _, err := r.Store.Decisions().Append(store.Decision{Act: store.ActAccept, Brief: brief, Story: "old",
		Before: []byte(`{"state":"brief","at":1}`), After: []byte(`{"state":"accept","at":1}`)}); err != nil {
		t.Fatal(err)
	}
	r = &Review{Store: r.Store}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	if got := stored(t, r, brief, "old"); got.State != store.StateBrief || got.Done {
		t.Fatalf("Z on an older build's Done left the story %q, done %v", got.State, got.Done)
	}
	if ok, err := r.Redo(brief); !ok.Did() || err != nil {
		t.Fatalf("redo %v %v", ok, err)
	}
	if got := stored(t, r, brief, "old"); got.State != store.StateAccept || !got.Done {
		t.Fatalf("Shift Z left the story %q, done %v", got.State, got.Done)
	}
}

// A story dropped on Brief's tab, or taken in with A, is in the brief and
// not done, since Done is Tim's own mark. One done already stays done,
// one from Left out is a pull in, and Z takes each back.
func TestATakenInStoryIsNotDone(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"),
		store.Story{ID: "open", Section: "protocol", Score: 4},
		store.Story{ID: "out", Section: "protocol"})
	for _, id := range []string{"open", "out"} {
		if err := r.TakeIn(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	td := today(t, r, brief)
	if got := ids(td.InBrief); !slices.Contains(got, "open") || !slices.Contains(got, "out") {
		t.Fatalf("after TakeIn the brief is %v", got)
	}
	for _, row := range td.InBrief {
		if row.Accepted {
			t.Errorf("%s is done after it was only taken in", row.ID)
		}
	}
	if err := r.Accept(brief, "open"); err != nil {
		t.Fatal(err)
	}
	if err := r.TakeIn(brief, "open"); err != nil {
		t.Fatal(err)
	}
	for _, row := range today(t, r, brief).InBrief {
		if row.ID == "open" && !row.Accepted {
			t.Error("A on a story done took its Done away")
		}
	}
	all, err := r.Store.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	acts := map[string]string{}
	for _, d := range all {
		acts[d.Story] = d.Act
	}
	if acts["out"] != store.ActPullIn {
		t.Errorf("out was logged as %q, want a pull in", acts["out"])
	}
	for range 3 {
		if ok, err := r.Undo(brief); !ok.Did() || err != nil {
			t.Fatalf("undo %v %v", ok, err)
		}
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"a"}) {
		t.Errorf("after Z three times the brief is %v", got)
	}
}

// The main source is one of the story's own items, and Z takes it back.
func TestTheMainSourceIsChosenFromTheStorysItems(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"))
	if err := r.SetMain(brief, "a", "nope"); err == nil {
		t.Fatal("an item of no story became the main source")
	}
	if err := r.SetMain(brief, "a", "i0"); err != nil {
		t.Fatal(err)
	}
	b, _ := r.Store.Brief(brief)
	if s, _ := story(&b, "a"); s.Main != "i0" {
		t.Fatalf("main %q", s.Main)
	}
	if ok, err := r.Undo(brief); !ok.Did() || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	b, _ = r.Store.Brief(brief)
	if s, _ := story(&b, "a"); s.Main != "" {
		t.Fatalf("after Z main %q", s.Main)
	}
}

// A brief that went out takes no act and no word: an act, a note, a
// wording and its subject are refused with store.ErrOut, an undo finds
// nothing to take back, the
// brief stays as it went out and the decision log gains no line. So a
// redraft still running when Tim pressed Send now writes nothing either,
// as the review of 11 December 2026 found it could.
func TestASentBriefTakesNoChange(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, drafted("a"), picked("b", "protocol"))
	if err := r.Reject(brief, "b"); err != nil {
		t.Fatal(err)
	}
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Step, b.Link = store.StepSent, "https://example.kit.com/posts/1"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	was, _ := r.Store.Brief(brief)
	lines, _ := r.Store.Decisions().All()
	for name, change := range map[string]func() error{
		"Accept":  func() error { return r.Accept(brief, "a") },
		"Reject":  func() error { return r.Reject(brief, "a") },
		"TakeIn":  func() error { return r.TakeIn(brief, "b") },
		"Pick":    func() error { return r.Pick(brief, "a", 1, 1) },
		"Note":    func() error { return r.Note(brief, "a", "later") },
		"Edit":    func() error { return r.Edit(brief, "a", 0, "Mine", "My words.") },
		"Retitle": func() error { return r.Retitle(brief, "Another") },
	} {
		if err := change(); !errors.Is(err, store.ErrOut) {
			t.Errorf("%s on a sent brief answered %v, want store.ErrOut", name, err)
		}
	}
	// What was done before it went out is not taken back.
	if ok, err := r.Undo(brief); ok.Did() || err != nil {
		t.Errorf("Undo on a sent brief undid %v, %v", ok, err)
	}
	now, _ := r.Store.Brief(brief)
	if !reflect.DeepEqual(was, now) {
		t.Error("the sent brief changed")
	}
	if after, _ := r.Store.Decisions().All(); len(after) != len(lines) {
		t.Errorf("the log went from %d lines to %d", len(lines), len(after))
	}
	if today, err := r.Today(brief); err != nil || today.Went != brief || today.Undo {
		t.Errorf("Today of the sent brief: went %q, undo %v, err %v", today.Went, today.Undo, err)
	}
}

// A story the newest brief did not send is queued from it after Publish,
// as Tim asked on 15 December 2026: he found one in Rejected he wanted
// for the next day. Queue, Queue again and Reject reach it and are
// logged, the next brief starts with it, and what went out stays as it
// went: an act on a story it sent is refused with store.ErrOut, and once
// the next brief is open the sent one takes no act at all.
func TestAStoryNotSentIsQueuedAfterPublish(t *testing.T) {
	t.Parallel()
	done := drafted("a")
	done.State = store.StateAccept
	r, sent := briefOf(t, done, store.Story{ID: "b"}, store.Story{ID: "c"})
	if err := r.Reject(sent, "c"); err != nil {
		t.Fatal(err)
	}
	if err := r.Store.UpdateBrief(sent, func(b *store.Brief) error {
		b.Step, b.SendAt, b.Link = store.StepSent, now, "https://example.kit.com/posts/1"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if today(t, r, sent).Undo {
		t.Error("Z is offered while the brief is on its way, before Publish logged it")
	}
	published, err := r.Store.Decisions().Append(store.Decision{Act: store.ActPublish, Brief: sent})
	if err != nil {
		t.Fatal(err)
	}
	if today(t, r, sent).Undo {
		t.Error("Z is offered for what was done before Publish")
	}
	was, _ := r.Store.Brief(sent)
	if err := r.Queue(sent, "a"); !errors.Is(err, store.ErrOut) {
		t.Errorf("Queue on a story the brief sent answered %v, want store.ErrOut", err)
	}
	if err := r.Reject(sent, "a"); !errors.Is(err, store.ErrOut) {
		t.Errorf("Reject on a story the brief sent answered %v, want store.ErrOut", err)
	}
	if err := r.Reopen(sent, "a"); !errors.Is(err, store.ErrOut) {
		t.Errorf("Reopen on a story the brief sent answered %v, want store.ErrOut", err)
	}
	for _, step := range []struct {
		name string
		do   func() error
		want []string
	}{
		{"Queue b", func() error { return r.Queue(sent, "b") }, []string{"b"}},
		{"Queue c", func() error { return r.Queue(sent, "c") }, []string{"c", "b"}},
		{"Queue c again", func() error { return r.Reopen(sent, "c") }, []string{"b"}},
		{"Reject c", func() error { return r.Reject(sent, "c") }, []string{"b"}},
	} {
		if err := step.do(); err != nil {
			t.Fatalf("%s on the sent brief: %v", step.name, err)
		}
		if got := ids(today(t, r, sent).Queued); !slices.Equal(got, step.want) {
			t.Errorf("after %s Queued holds %v, want %v", step.name, got, step.want)
		}
	}
	if got := ids(today(t, r, sent).InBrief); !slices.Equal(got, []string{"a"}) {
		t.Errorf("the sent brief holds %v, want [a]", got)
	}
	now2, _ := r.Store.Brief(sent)
	if was.Step != now2.Step || was.Link != now2.Link || !slices.Equal(was.Order, now2.Order) {
		t.Error("what the brief sent changed")
	}
	if row := today(t, r, sent).LeftOut[0]; row.ID != "c" || !row.Rejected || !row.Unsent {
		t.Errorf("c stands in Rejected as %+v", row)
	}
	if !today(t, r, sent).Undo {
		t.Fatal("Z is not offered for an act after Publish")
	}
	if ok, err := r.Undo(sent); !ok.Did() || err != nil {
		t.Fatalf("Z after Publish: %v, %v", ok, err)
	}
	if row := today(t, r, sent).LeftOut[0]; row.ID != "c" || row.Rejected {
		t.Errorf("after Z c stands in Rejected as %+v", row)
	}
	if ok, err := r.Redo(sent); !ok.Did() || err != nil {
		t.Fatalf("Redo after Publish: %v, %v", ok, err)
	}
	for range 4 {
		if _, err := r.Undo(sent); err != nil {
			t.Fatal(err)
		}
	}
	if td := today(t, r, sent); td.Undo || len(td.Queued) != 0 {
		t.Errorf("after every act since Publish is taken back, Z is offered %v and Queued holds %v", td.Undo, ids(td.Queued))
	}
	if ok, err := r.Undo(sent); ok.Did() || err != nil {
		t.Errorf("Z took back what was done before Publish: %v, %v", ok, err)
	}
	for range 4 {
		if _, err := r.Redo(sent); err != nil {
			t.Fatal(err)
		}
	}
	var logged []string
	for _, d := range acts(t, r) {
		if d.Seq > published.Seq && isAct(d.Act) {
			logged = append(logged, d.Act+" "+d.Story)
		}
	}
	want := []string{store.ActQueue + " b", store.ActQueue + " c", store.ActReopen + " c", store.ActReject + " c"}
	if !slices.Equal(logged, want) {
		t.Errorf("the log holds %v after Publish, want %v", logged, want)
	}
	next, err := r.Store.OpenBrief(now.Add(24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, next.ID).Queued); !slices.Equal(got, []string{"b"}) {
		t.Errorf("the next brief starts with %v queued, want [b]", got)
	}
	if err := r.Queue(sent, "c"); !errors.Is(err, store.ErrEarlier) {
		t.Errorf("Queue on the sent brief once the next is open answered %v, want store.ErrEarlier", err)
	}
}

// A story an older build marked as news a recent brief ran, as its file
// still says, is a story like any other: Today shows it where its score
// puts it, its pane says nothing of a recent brief, and Publish and the
// pane fail no check for it. Tim had the repeat marks taken out on 14
// December 2026, since every one he looked at was wrong.
func TestAStoryMarkedARepeatBeforeIsAStoryLikeAnyOther(t *testing.T) {
	t.Parallel()
	fs := afero.NewMemMapFs()
	st, err := store.Open(fs, "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{{ID: "ia", URL: "https://a.example/skill", Title: "Aztec skill", At: now}, {ID: "io", URL: "https://a.example/o", Title: "Open", At: now}}
		b.Stories = []store.Story{
			{ID: "a", Items: []string{"ia"}, Headline: "Aztec skill", Judged: "j", Score: 4, State: store.StateAccept,
				Drafts: []store.Draft{{Headline: "Aztec releases a skill", Blurb: "Build apps."}}},
			{ID: "o", Items: []string{"io"}, Headline: "Open", Judged: "j", Score: 4},
		}
		b.Order = []string{"a"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The file as a build before 14 December 2026 wrote it, with both
	// stories marked as news a brief ran the day before.
	path := filepath.Join("/app", store.BriefsDir, b.ID, store.BriefFile)
	raw, err := afero.ReadFile(fs, path)
	if err != nil {
		t.Fatal(err)
	}
	marked := strings.NewReplacer(`"id": "a",`, `"id": "a", "covered": true, "covers": "2026-12-09/x", "covered_by": "link",`,
		`"id": "o",`, `"id": "o", "covered": true, "covers": "2026-12-09/x", "covered_by": "judge",`).Replace(string(raw))
	if strings.Count(marked, `"covered": true`) != 2 {
		t.Fatalf("the file did not take the old marks:\n%s", marked)
	}
	if err := afero.WriteFile(fs, path, []byte(marked), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &Review{Store: st}
	td := today(t, r, b.ID)
	if got := ids(td.InBrief); !slices.Equal(got, []string{"a"}) {
		t.Errorf("in the brief %v, want the story Tim accepted", got)
	}
	if got := ids(td.LeftOut); !slices.Contains(got, "o") {
		t.Errorf("rejected %v, want the open story, whatever its old mark", got)
	}
	p, err := r.Preview(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range p.Findings {
		if strings.Contains(f.Says, "Ran as") || strings.Contains(f.Says, "recent brief") {
			t.Errorf("Publish is told of a repeat: %+v", f)
		}
	}
	for _, id := range []string{"a", "o"} {
		pane, err := r.Story(b.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(fmt.Sprint(pane.Checks), "Ran as") || strings.Contains(fmt.Sprint(pane.Checks), "recent brief") {
			t.Errorf("the pane of %s says %v", id, pane.Checks)
		}
	}
}

// BenchmarkPreview times the preview and a story's pane of a brief of
// 150 stories, the size of a day's brief with its left out, after a
// brief of 150 went out.
func BenchmarkPreview(bm *testing.B) { benchPreview(bm, false) }

// BenchmarkPreviewTagged is BenchmarkPreview with 60 tags kept, and the
// drafts of the 8 stories in the brief each naming one and a handle no
// tag has.
func BenchmarkPreviewTagged(bm *testing.B) { benchPreview(bm, true) }

func benchPreview(bm *testing.B, tagged bool) {
	yesterday := now.Add(-24 * time.Hour)
	at := yesterday
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		bm.Fatal(err)
	}
	day := func(b *store.Brief, when time.Time) {
		for i := range 150 {
			id := fmt.Sprint("s", i)
			b.Items = append(b.Items, store.Item{ID: id, URL: "https://a.example/" + id, Title: "An item about " + id, Text: strings.Repeat("words of the item ", 40), At: when})
			st := store.Story{ID: id, Items: []string{id}, Headline: "A story " + id, Judged: "j", Score: 3,
				Drafts: []store.Draft{{Headline: "Headline " + id, Blurb: blurb(tagged && i < 8, i)}}}
			if i < 8 {
				st.State = store.StateAccept
				b.Order = append(b.Order, id)
			}
			b.Stories = append(b.Stories, st)
		}
	}
	old, err := st.OpenBrief(yesterday)
	if err != nil {
		bm.Fatal(err)
	}
	if err := st.UpdateBrief(old.ID, func(b *store.Brief) error {
		day(b, yesterday)
		b.SendAt, b.Step = yesterday, store.StepSent
		return nil
	}); err != nil {
		bm.Fatal(err)
	}
	at = now
	b, err := st.OpenBrief(now)
	if err != nil {
		bm.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		day(b, now)
		return nil
	}); err != nil {
		bm.Fatal(err)
	}
	if tagged {
		if err := st.Update(func(d *store.Data) error {
			for i := range 60 {
				if _, err := d.AddTag(fmt.Sprintf("https://x.com/handle%d", i), false, now); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			bm.Fatal(err)
		}
	}
	r := &Review{Store: st}
	bm.Run("Preview", func(bm *testing.B) {
		for bm.Loop() {
			if _, err := r.Preview(b.ID); err != nil {
				bm.Fatal(err)
			}
		}
	})
	bm.Run("Story", func(bm *testing.B) {
		for bm.Loop() {
			if _, err := r.Story(b.ID, "s1"); err != nil {
				bm.Fatal(err)
			}
		}
	})
}

// blurb is the blurb of story i of benchPreview, tagging one of its
// tags when tagged.
func blurb(tagged bool, i int) string {
	if !tagged {
		return strings.Repeat("a blurb word ", 30)
	}
	return fmt.Sprintf("Met @handle%d and @nobody%d. ", i, i) + strings.Repeat("a blurb word ", 26)
}

// BenchmarkStoryResearched times the pane of a story researched three
// times that read 60 pages, which lists what each run did, see
// researchLine.
func BenchmarkStoryResearched(b *testing.B) {
	s := drafted("a")
	res := store.Research{Runs: 3}
	for i := range 60 {
		res.Trail = append(res.Trail, store.Read{Link: fmt.Sprintf("https://example.org/%d", i), Facts: i % 3, Turn: i / 10, Run: i/20 + 1})
	}
	s.Research = &res
	r, id := briefOf(b, s)
	b.ResetTimer()
	for b.Loop() {
		if _, err := r.Story(id, "a"); err != nil {
			b.Fatal(err)
		}
	}
}

// Today says how many drafts a round writes, Settings' count, so a story
// with none shows as many cards waiting for them.
func TestTodaySaysHowManyDraftsARoundWrites(t *testing.T) {
	t.Parallel()
	r, id := briefOf(t, drafted("a"))
	if got := today(t, r, id).Drafts; got != 4 {
		t.Errorf("Today says %d drafts a round, want Settings' 4", got)
	}
	if err := r.Store.Update(func(d *store.Data) error {
		return d.SetSetting(stories.VariantsSetting, json.RawMessage("2"), now.Add(time.Hour))
	}); err != nil {
		t.Fatal(err)
	}
	if got := today(t, r, id).Drafts; got != 2 {
		t.Errorf("Today says %d drafts a round after Settings said 2", got)
	}
	// More than the drafting writes is as many as it writes.
	if err := r.Store.Update(func(d *store.Data) error {
		return d.SetSetting(stories.VariantsSetting, json.RawMessage("1000000"), now.Add(2*time.Hour))
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := today(t, r, id).Drafts, stories.DraftsWanted(1000000); got != want {
		t.Errorf("Today says %d drafts a round after Settings said a million, want the drafting's %d", got, want)
	}
}

// Today says how many stories Settings asks the brief for, at least and
// at most, so the list of the brief breaks after them.
func TestTodaySaysHowManyStoriesTheBriefAsksFor(t *testing.T) {
	t.Parallel()
	r, id := briefOf(t, drafted("a"))
	if got := today(t, r, id); got.Least != 8 || got.Most != 12 {
		t.Errorf("Today says %d to %d stories, want Settings' 8 to 12", got.Least, got.Most)
	}
	if err := r.Store.Update(func(d *store.Data) error {
		if err := d.SetSetting(stories.StoryCountMin, json.RawMessage("2"), now.Add(time.Hour)); err != nil {
			return err
		}
		return d.SetSetting(stories.StoryCountMax, json.RawMessage("5"), now.Add(time.Hour))
	}); err != nil {
		t.Fatal(err)
	}
	if got := today(t, r, id); got.Least != 2 || got.Most != 5 {
		t.Errorf("Today says %d to %d stories after Settings said 2 to 5", got.Least, got.Most)
	}
}

// Today and the preview say the reading time against the cap the brief
// went out under, and a brief not sent yet against Settings' cap now, so
// a change in Settings moves only the brief still being made, as Tim
// asked on 12 December 2026.
func TestASentBriefKeepsItsCap(t *testing.T) {
	t.Parallel()
	r, sent := briefOf(t, drafted("a"))
	if err := r.Store.UpdateBrief(sent, func(b *store.Brief) error {
		b.Step, b.SendAt, b.Link = store.StepSent, now, "https://example.kit.com/posts/1"
		b.Sent = &store.Email{Subject: "The brief", HTML: "<p>a</p>", Cap: 120}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	next, err := r.Store.OpenBrief(now.Add(24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Store.Update(func(d *store.Data) error {
		return d.SetSetting(thebrief.SecondsSetting, json.RawMessage("240"), now.Add(time.Hour))
	}); err != nil {
		t.Fatal(err)
	}
	if got := today(t, r, sent).Cap; got != 120 {
		t.Errorf("Today of the sent brief says the cap %d, want 120", got)
	}
	if p, err := r.Preview(sent); err != nil || p.Cap != 120 {
		t.Errorf("the preview of the sent brief says the cap %d, %v, want 120", p.Cap, err)
	}
	if got := today(t, r, next.ID).Cap; got != 240 {
		t.Errorf("Today of the brief being made says the cap %d, want 240", got)
	}
}

// A story the judge found is not about Ethereum waits in Rejected, and Tim can still take it into the brief
// by hand.
func TestAStoryNotAboutEthereumWaitsInRejected(t *testing.T) {
	t.Parallel()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{{ID: "s", URL: "https://a.example/s", Title: "Lender opens on Solana", At: now}, {ID: "w", URL: "https://a.example/w", Title: "Airflow fixes a flaw", At: now},
			{ID: "m", URL: "https://github.com/o/r/pull/1", Title: "o/r: lower the gas target", At: now, Kind: "merged", Code: true},
			{ID: "g", URL: "https://a.example/g", Title: "Gala bridge drained", At: now}}
		b.Stories = []store.Story{{ID: "s", Items: []string{"s"}, Headline: "Lender opens on Solana", Judged: "j", Score: 5, Elsewhere: true},
			{ID: "w", Items: []string{"w"}, Headline: "Airflow fixes a flaw", Aside: true},
			{ID: "m", Items: []string{"m"}, Headline: "o/r: lower the gas target"},
			{ID: "g", Items: []string{"g"}, Headline: "Gala bridge drained", Judged: "j", Score: 5, Again: &store.Again{Brief: "2026-12-09", Story: "gala"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := &Review{Store: st}
	s, err := r.Story(b.ID, "s")
	if err != nil {
		t.Fatal(err)
	}
	if s.Group != GroupLeftOut {
		t.Errorf("group %q, want Rejected", s.Group)
	}
	if err := r.TakeIn(b.ID, "s"); err != nil {
		t.Fatal(err)
	}
	if s, _ := r.Story(b.ID, "s"); s.Group != GroupBrief {
		t.Errorf("taken in by hand, it is in %q, want the brief", s.Group)
	}
	if err := r.Accept(b.ID, "w"); err != nil {
		t.Fatal(err)
	}
	if err := r.Accept(b.ID, "m"); err != nil {
		t.Fatal(err)
	}
	if err := r.Accept(b.ID, "g"); err != nil {
		t.Fatal(err)
	}
	// The log keeps what the judge said, what grouping set aside, what
	// it kept apart as code and what it found told before, so how often each was wrong can be
	// counted later.
	lines, err := st.Decisions().All()
	if err != nil || len(lines) != 4 {
		t.Fatalf("log %v, err %v", lines, err)
	}
	var again proposed
	if err := json.Unmarshal(lines[3].Proposed, &again); err != nil || !again.Again {
		t.Errorf("the accept of news told before proposed %s, want again", lines[3].Proposed)
	}
	var code proposed
	if err := json.Unmarshal(lines[2].Proposed, &code); err != nil || !code.Code || code.Aside || code.Elsewhere {
		t.Errorf("the accept of the story of code proposed %s, want code alone", lines[2].Proposed)
	}
	var prop, aside proposed
	if err := json.Unmarshal(lines[0].Proposed, &prop); err != nil || !prop.Elsewhere || prop.Code {
		t.Errorf("the accept proposed %s, want elsewhere", lines[0].Proposed)
	}
	if err := json.Unmarshal(lines[1].Proposed, &aside); err != nil || !aside.Aside {
		t.Errorf("the accept of the story set aside proposed %s, want aside", lines[1].Proposed)
	}
}

// A story Tim picked a draft of is never joined away when a tie reaches
// it from another: the other joins it, and Undo
// takes the pick back, as the review of 13 December 2026 found it could
// not when the picked story went.
func TestAJoinKeepsTheStoryTimActedOn(t *testing.T) {
	t.Parallel()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	drafts := []store.Draft{{Headline: "Fluid opens", Blurb: "One."}, {Headline: "Fluid on Arbitrum", Blurb: "Two."}}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{
			{ID: "a", URL: "https://a.example/a", Title: "Fluid DEX v2 is live on Arbitrum", At: now, Kind: "post"},
			{ID: "b", URL: "https://b.example/b", Title: "Instadapp brings its new exchange to Arbitrum", At: now.Add(time.Minute), Kind: "post",
				Links: []string{"https://a.example/a"}},
			// A new item, so the run groups at all.
			{ID: "c", URL: "https://c.example/c", Title: "A validator client ships a release", At: now.Add(2 * time.Minute), Kind: "post"},
		}
		b.Stories = []store.Story{
			{ID: "fresh", Items: []string{"b"}, Headline: "Instadapp brings its new exchange to Arbitrum", Drafts: drafts},
			{ID: "picked", Items: []string{"a"}, Headline: "Fluid DEX v2 is live on Arbitrum", State: store.StateBrief, Drafts: drafts},
		}
		b.Order = []string{"picked"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := &Review{Store: st}
	if err := r.Pick(b.ID, "picked", 1, 1); err != nil {
		t.Fatal(err)
	}
	model := func(_ context.Context, a stories.Ask) (string, error) {
		switch {
		case strings.Contains(a.Schema, `"drafts"`):
			return `{"drafts":[]}`, nil
		}
		return `{"chain":"","section":"defi","score":4}`, nil
	}
	res, err := (&stories.Editor{Store: st, Model: model}).Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Joins) != 1 || res.Joins[0] != (stories.Joined{Story: "fresh", Into: "picked"}) {
		t.Fatalf("joins %v, want the fresh story into the one Tim picked a draft of", res.Joins)
	}
	got, _ := st.Brief(b.ID)
	if p, err := story(&got, "picked"); len(got.Stories) != 2 || err != nil || p.Picked != 1 || !slices.Equal(p.Items, []string{"a", "b"}) {
		t.Errorf("stories %+v", got.Stories)
	}
	if ok, err := r.Undo(b.ID); err != nil || !ok.Did() {
		t.Fatalf("Undo of the pick: %v, %v", ok, err)
	}
	got, _ = st.Brief(b.ID)
	if p, _ := story(&got, "picked"); p.Picked != 0 {
		t.Errorf("after Undo the story shows draft %d, want the first", p.Picked)
	}
}

// A source split out of a story is a story of its own, in Rejected until
// the judge reads it, and the two stay apart when the stories are grouped
// again, though their items are tied. Undo puts the source back and takes
// the new story away, Redo splits it again, and a story of one source
// has nothing to split from.
func TestASplitSourceIsAStoryOfItsOwn(t *testing.T) {
	t.Parallel()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	page := "https://a.example/fork"
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{
			{ID: "a", URL: page, Title: "The fork has a date", At: now},
			{ID: "b", URL: "https://b.example/lido", Title: "Lido changes its fees", At: now, Links: []string{page}},
		}
		b.Stories = []store.Story{{ID: "s", Items: []string{"a", "b"}, Headline: "The fork has a date", State: store.StateBrief, Main: "b", Judged: "j", Score: 4}}
		stories.Order(b)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := &Review{Store: st}
	if _, err := r.Split(b.ID, "s", "missing", "", false); err == nil {
		t.Error("an item the story does not have was split")
	}
	split, err := r.Split(b.ID, "s", "b", "", false)
	if err != nil {
		t.Fatal(err)
	}
	fresh := split.Story
	check := func(when string, split bool) {
		t.Helper()
		td := today(t, r, b.ID)
		got, _ := st.Brief(b.ID)
		s, _ := story(&got, "s")
		if !split {
			if len(got.Stories) != 1 || !slices.Equal(s.Items, []string{"a", "b"}) || len(s.Apart) != 0 {
				t.Errorf("%s: stories %+v, want the source back in its story", when, got.Stories)
			}
			// b's title never headed the story, so Undo gives the
			// story no headline of b's.
			if s.Headline != "The fork has a date" {
				t.Errorf("%s: headline %q, want the one it had", when, s.Headline)
			}
			return
		}
		n, err := story(&got, fresh)
		if err != nil || !slices.Equal(s.Items, []string{"a"}) || s.Main != "" || !slices.Equal(n.Items, []string{"b"}) ||
			n.Headline != "Lido changes its fees" || !slices.Equal(n.Apart, []string{"s"}) || !slices.Equal(s.Apart, []string{fresh}) {
			t.Errorf("%s: stories %+v, want b a story of its own, kept apart", when, got.Stories)
		}
		if !slices.Equal(ids(td.InBrief), []string{"s"}) || !slices.Equal(ids(td.LeftOut), []string{fresh}) {
			t.Errorf("%s: brief %v, Rejected %v", when, ids(td.InBrief), ids(td.LeftOut))
		}
	}
	check("split", true)
	if all := acts(t, r); len(all) != 1 || all[0].Act != store.ActSplit || all[0].Story != fresh {
		t.Errorf("logged %+v, want one split naming the new story", all)
	}
	// Grouped again, as the next collection does, the two stay apart.
	named, err := st.Decisions().Named(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateOpen(b.ID, func(b *store.Brief) error {
		g := stories.Plan(b, named, nil)
		stories.Apply(b, g.Joinings)
		for _, j := range g.Joins {
			stories.Join(b, j.Into, j.Story, named)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	check("grouped again", true)
	if ok, err := r.Undo(b.ID); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	check("undone", false)
	if ok, err := r.Redo(b.ID); !ok.Did() || err != nil {
		t.Fatalf("redo: %v %v", ok, err)
	}
	check("done again", true)
	if _, err := r.Split(b.ID, fresh, "b", "", false); err == nil {
		t.Error("a story of one source was split")
	}
}

// A split logged before issue 111 kept the story's headline in its
// line, and Undo of such a line still gives that headline back.
func TestUndoingASplitLoggedWithItsHeadlineGivesItBack(t *testing.T) {
	t.Parallel()
	b := &store.Brief{
		Items: []store.Item{
			{ID: "a", Title: "The fork has a date", At: now},
			{ID: "b", Title: "Lido changes its fees", At: now},
		},
		Stories: []store.Story{
			{ID: "s", Items: []string{"b"}, Headline: "Lido changes its fees", Apart: []string{"n"}},
			{ID: "n", Items: []string{"a"}, Headline: "The fork has a date", Apart: []string{"s"}},
		},
	}
	if err := split(b, "n", splitMark{From: "s", Item: "a", Headline: "The fork has a date"}); err != nil {
		t.Fatal(err)
	}
	s, _ := story(b, "s")
	if !slices.Equal(s.Items, []string{"a", "b"}) || s.Headline != "The fork has a date" {
		t.Errorf("story %+v, want a back first with the headline the line kept", s)
	}
}

// Undoing a split loses nothing: an item grouping put in the new story
// since stays there, and the source goes back to its place in its story
// with the headline the story had, which its title gave.
func TestUndoingASplitLosesNoItem(t *testing.T) {
	t.Parallel()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{
			{ID: "a", Title: "The fork has a date", At: now},
			{ID: "b", Title: "Lido changes its fees", At: now},
			{ID: "c", Title: "Clients are ready", At: now},
			{ID: "u", Title: "Lido's fee vote", At: now},
		}
		b.Stories = []store.Story{
			{ID: "s", Items: []string{"a", "b", "c"}, Headline: "The fork has a date"},
			{ID: "t", Items: []string{"u"}, Headline: "Lido's fee vote"},
		}
		stories.Order(b)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := &Review{Store: st}
	split, err := r.Split(b.ID, "s", "a", "", false)
	if err != nil {
		t.Fatal(err)
	}
	fresh := split.Story
	got, _ := st.Brief(b.ID)
	if s, _ := story(&got, "s"); s.Headline != "Lido changes its fees" {
		t.Errorf("headline %q after its source left, want the next item's title", s.Headline)
	}
	// The log keeps no words of a post: the headline the item's title
	// gave is named, not written, and Undo gives it back from the item,
	// see issue 111.
	all := acts(t, r)
	if len(all) != 1 || strings.Contains(string(all[0].Before)+string(all[0].After), "The fork has a date") {
		t.Errorf("the split's line holds the item's title: %+v", all)
	}
	// Grouping joins the untouched story t into the new one, as a tie to
	// the split source would.
	if err := st.UpdateOpen(b.ID, func(b *store.Brief) error {
		if !stories.Join(b, fresh, "t", nil) {
			t.Fatal("t was not joined")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if ok, err := r.Undo(b.ID); !ok.Did() || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	got, _ = st.Brief(b.ID)
	s, _ := story(&got, "s")
	n, err := story(&got, fresh)
	if !slices.Equal(s.Items, []string{"a", "b", "c"}) || s.Headline != "The fork has a date" || len(s.Apart) != 0 {
		t.Errorf("story %+v, want a back first with its headline", s)
	}
	if err != nil || !slices.Equal(n.Items, []string{"u"}) || len(n.Apart) != 0 {
		t.Errorf("new story %+v (%v), want it kept with u", n, err)
	}
}

// A story's row says how many runs of research it had, so its mark shows
// it was researched before, and none once Undo set the research aside.
func TestARowSaysHowOftenItsStoryWasResearched(t *testing.T) {
	t.Parallel()
	r, id := briefOf(t, drafted("a"))
	row := func() Row {
		t.Helper()
		for _, rw := range slices.Concat(today(t, r, id).InBrief, today(t, r, id).Queued, today(t, r, id).LeftOut) {
			if rw.ID == "a" {
				return rw
			}
		}
		t.Fatal("no row of the story")
		return Row{}
	}
	if got := row().ResearchRuns; got != 0 {
		t.Errorf("a story never researched says %d runs", got)
	}
	if err := r.Researched(id, "a", store.Research{Runs: 2, Turns: 5}, false, nil); err != nil {
		t.Fatal(err)
	}
	if got := row().ResearchRuns; got != 2 {
		t.Errorf("a story researched twice says %d runs", got)
	}
	if err := r.Researched(id, "a", store.Research{Runs: 2, Aside: true}, false, nil); err != nil {
		t.Fatal(err)
	}
	if got := row().ResearchRuns; got != 0 {
		t.Errorf("a story whose research was set aside says %d runs", got)
	}
}

// The pane lists what research did, the newest run first and its pages
// the newest first, each with when, and when its drafts landed. A page
// from before runs were kept goes under the first run, which has no
// time, and none of it shows once Undo set the research aside.
func TestThePaneListsWhatResearchDid(t *testing.T) {
	t.Parallel()
	r, id := briefOf(t, drafted("a"))
	at := func(m int) time.Time { return time.Date(2026, 12, 17, 13, m, 0, 0, time.UTC) }
	found := store.Research{
		Runs: 2,
		At:   at(34),
		Ran:  []store.Ran{{Start: at(31), Steps: []store.Step{{What: store.StepAnswer, Words: "Who pays for it?", At: at(33)}, {What: store.StepAnswer, Words: "Why now?", Found: true, Answer: "The vote passed.", Link: "https://carried.example/vote", At: at(33)}}}},
		Trail: []store.Read{
			{Link: "https://old.example/a", Facts: 2, Turn: 1},
			{Link: "https://example.org/one", Facts: 3, Turn: 2, Run: 2, At: at(31)},
			{Link: "https://example.org/two", Dead: true, Strayed: 4, Turn: 2, Run: 2, At: at(32)},
			{Link: "https://example.org/three", Failed: "404", Turn: 2, Run: 2, At: at(32)},
		},
	}
	if err := r.Researched(id, "a", found, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.DraftsLanded(id, "a", at(34)); err != nil {
		t.Fatal(err)
	}
	s, err := r.Story(id, "a")
	if err != nil {
		t.Fatal(err)
	}
	got := s.Research
	if got == nil || len(got.Runs) != 2 || !got.At.Equal(at(34)) {
		t.Fatalf("the pane shows research %+v, want two runs", got)
	}
	last, first := got.Runs[0], got.Runs[1]
	if last.N != 2 || !last.Start.Equal(at(31)) || !last.Drafted.Equal(at(34)) || len(last.Pages) != 3 {
		t.Errorf("the last run shows %+v", last)
	}
	if s := last.Steps; len(s) != 2 || s[0].Words != "Why now?" || !s[0].Found || s[1].Words != "Who pays for it?" || s[1].Found || !s[1].At.Equal(at(33)) {
		t.Errorf("the last run's steps show %+v, want the newest first", s)
	}
	if p := last.Pages; p[0].Link != "https://example.org/three" || !p[0].Failed || p[1].Facts != 0 || p[1].Failed || p[2].Facts != 3 || !p[2].At.Equal(at(31)) {
		t.Errorf("the last run's pages show %+v, want the newest first", p)
	}
	if last.Pages[1].Strayed != 4 {
		t.Errorf("a page's facts of other news left out show as %d, want 4", last.Pages[1].Strayed)
	}
	if first.N != 1 || !first.Start.IsZero() || len(first.Pages) != 1 || first.Pages[0].Link != "https://old.example/a" {
		t.Errorf("the first run shows %+v, want the untimed page under it", first)
	}
	// A page research read opens, and a link it never read does not.
	if u, err := r.ReadLink(id, "a", "https://example.org/three"); err != nil || u != "https://example.org/three" {
		t.Errorf("the page read opens %q, %v", u, err)
	}
	if u, err := r.ReadLink(id, "a", "https://carried.example/vote"); err != nil || u != "https://carried.example/vote" {
		t.Errorf("the page of an answer opens %q, %v", u, err)
	}
	if u, err := r.ReadLink(id, "a", "https://elsewhere.example/"); err == nil {
		t.Errorf("a page research never read opens %q", u)
	}
	found.Aside = true
	if err := r.Researched(id, "a", found, false, nil); err != nil {
		t.Fatal(err)
	}
	if s, err := r.Story(id, "a"); err != nil || s.Research != nil {
		t.Errorf("research set aside shows %+v, %v", s.Research, err)
	}
}

// A run whose story nothing says a word of leaves its reason in the
// research log at the foot of the pane, on top of the run's steps, as
// something looked for and not found.
func TestThePaneSaysThereWasNothingToWriteFrom(t *testing.T) {
	t.Parallel()
	r, id := briefOf(t, drafted("a"))
	at := time.Date(2026, 12, 24, 13, 31, 0, 0, time.UTC)
	if err := r.NothingSaid(id, "a", at); err != nil {
		t.Fatalf("a story never researched: %v", err)
	}
	if err := r.Researched(id, "a", store.Research{Runs: 1, Ran: []store.Ran{{Start: at, Steps: []store.Step{{What: store.StepReason, Words: "Why"}}}}}, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.NothingSaid(id, "a", at); err != nil {
		t.Fatal(err)
	}
	s, err := r.Story(id, "a")
	if err != nil {
		t.Fatal(err)
	}
	steps := s.Research.Runs[0].Steps
	if len(steps) != 2 || steps[0].What != store.StepWords || steps[0].Words == "" || steps[0].Found || steps[0].Failed || !steps[0].At.Equal(at) {
		t.Errorf("the run's steps show %+v, want the words looked for and not found on top", steps)
	}
	if err := r.Researched(id, "a", store.Research{Runs: 1, Nobody: "Many small ones did.", Ran: []store.Ran{{Start: at}}}, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.NoStoryYet(id, "a", at); err != nil {
		t.Fatal(err)
	}
	if s, err = r.Story(id, "a"); err != nil || len(s.Research.Runs[0].Steps) != 1 || s.Research.Runs[0].Steps[0].What != store.StepStory || s.Research.Runs[0].Steps[0].Found || s.Research.Runs[0].Steps[0].Answer != "Many small ones did." {
		t.Errorf("the run's steps show %+v, %v, want that it has no story yet, and what there was to see", s.Research.Runs[0].Steps, err)
	}
}

// How the fact check of new drafts ended is in the research log: that it
// did not answer, over each sentence no source says, and once a later one
// found nothing, that it checked them. One with nothing to say says
// nothing, and a polish is its own question.
func TestThePaneSaysWhatTheFactCheckLeft(t *testing.T) {
	t.Parallel()
	r, id := briefOf(t, drafted("a"))
	at := time.Date(2026, 12, 25, 13, 31, 0, 0, time.UTC)
	says := func(took stories.Result, polish bool) []string {
		t.Helper()
		if err := r.FactChecked(id, "a", took, polish, at); err != nil {
			t.Fatal(err)
		}
		s, err := r.Story(id, "a")
		if err != nil {
			t.Fatal(err)
		}
		if s.Research == nil {
			return nil
		}
		var out []string
		for _, one := range s.Research.Runs[0].Steps {
			if one.What != store.StepCheck || !one.At.Equal(at) {
				t.Errorf("the run says %+v", one)
			}
			out = append(out, fmt.Sprintf("%s: found %v failed %v %s", one.Words, one.Found, one.Failed, one.Short+one.Answer))
		}
		return out
	}
	left := stories.Result{CheckEnd: stories.CheckUnanswered, NoSource: []string{"One.", "Two."}}
	if got := says(left, false); got != nil {
		t.Errorf("a story never researched says %q", got)
	}
	if err := r.Researched(id, "a", store.Research{Runs: 1, Ran: []store.Ran{{Start: at}}}, false, nil); err != nil {
		t.Fatal(err)
	}
	if got := says(stories.Result{}, false); got != nil {
		t.Errorf("a check with nothing to say says %q", got)
	}
	want := []string{draftsChecked + ": found false failed true The check did not answer", draftsChecked + ": found false failed false One.", draftsChecked + ": found false failed false Two."}
	if got := says(left, false); !slices.Equal(got, want) {
		t.Errorf("says %q, want %q", got, want)
	}
	if got := says(stories.Result{}, true); !slices.Equal(got, want) {
		t.Errorf("a polish checked well says %q, want nothing new", got)
	}
	want = append([]string{draftsChecked + ": found true failed false "}, want...)
	for range 2 {
		if got := says(stories.Result{}, false); !slices.Equal(got, want) {
			t.Errorf("says %q, want once that the new drafts were checked, %q", got, want)
		}
	}
	want = append([]string{polishChecked + ": found false failed true Checked, but not again after it was put right"}, want...)
	if got := says(stories.Result{CheckEnd: stories.CheckNotAgain}, true); !slices.Equal(got, want) {
		t.Errorf("a polish not checked says %q, want %q", got, want)
	}
}

// busyDay fills b as a busy day of Tim's fills a brief, his of 18
// December 2026: 343 stories of 810 items, about 2.4 MB on the disk,
// 10 of them in the brief with their drafts, 20 queued and the rest in
// Rejected by their scores, three hacks among them.
func busyDay(b *store.Brief, at time.Time) {
	for i := range 343 {
		id := fmt.Sprint("s", i)
		s := store.Story{ID: id, Headline: "A story " + id, Section: "protocol", Judged: "j", Score: 1 + i%5}
		for k := range 1 + i%4 {
			it := store.Item{ID: fmt.Sprint(id, "i", k), URL: fmt.Sprintf("https://a.example/%s/%d", id, k), Title: "An item about " + id, Text: strings.Repeat("words of the item ", 145), At: at, Kind: "post"}
			b.Items = append(b.Items, it)
			s.Items = append(s.Items, it.ID)
		}
		// Three hacks of Rejected nothing names the chain of, as on 22
		// December 2026, whose words are read to the end for one.
		if i == 103 || i == 203 || i == 303 {
			b.Items[len(b.Items)-1-i%4].Title = "Exploit drains the vault contract of " + id
		}
		switch {
		case i < 10:
			s.State = store.StateAccept
			s.Drafts = []store.Draft{{Headline: "Headline " + id, Blurb: strings.Repeat("a blurb word ", 30)}}
			b.Order = append(b.Order, id)
		case i < 30:
			s.State = store.StateQueued
		}
		b.Stories = append(b.Stories, s)
	}
}

// BenchmarkTodayOfABusyDay times Today of a brief as busy as Tim's
// busiest, which the window is told after every act and as each story
// is judged or drafted, see issue 225.
func BenchmarkTodayOfABusyDay(bm *testing.B) {
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		bm.Fatal(err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		bm.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		busyDay(b, now)
		return nil
	}); err != nil {
		bm.Fatal(err)
	}
	r := &Review{Store: st}
	for bm.Loop() {
		if _, err := r.Today(b.ID); err != nil {
			bm.Fatal(err)
		}
	}
}

// Done, Research and Write each put a story under the lowest story done
// in its list, whatever else is worked on there, in Brief, Queued and
// Rejected alike, as Tim asked on 21 December 2026, and none of them
// moves a story out of its list, as he asked on 19 December.
func TestDoneAndWorkOrderEveryList(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		state string
		group string
	}{
		{"Brief", store.StateBrief, GroupBrief},
		{"Queued", store.StateQueued, GroupQueued},
		{"Rejected", "", GroupLeftOut},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var ss []store.Story
			for _, id := range []string{"w", "x", "y", "z"} {
				ss = append(ss, store.Story{ID: id, State: c.state})
			}
			r, brief := briefOf(t, ss...)
			list := func() []string {
				td := today(t, r, brief)
				return ids(map[string][]Row{GroupBrief: td.InBrief, GroupQueued: td.Queued, GroupLeftOut: td.LeftOut}[c.group])
			}
			work := func(id string) error { _, err := r.Work(brief, id); return err }
			step := func(name string, err error, want ...string) {
				t.Helper()
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if got := list(); !slices.Equal(got, want) {
					t.Fatalf("%s: the list is %v, want %v", name, got, want)
				}
			}
			step("as it came", nil, "w", "x", "y", "z")
			step("Write on z puts it on top, with nothing done or worked on", work("z"), "z", "w", "x", "y")
			step("Done on y puts it over z, with nothing done", r.Accept(brief, "y"), "y", "z", "w", "x")
			step("Research on x puts it under y, over z at work", work("x"), "y", "x", "z", "w")
			step("Done on w puts it under y", r.Accept(brief, "w"), "y", "w", "x", "z")
			step("Research on a story done leaves it", work("y"), "y", "w", "x", "z")
			step("Write again on z, worked on, puts it under the done", work("z"), "y", "w", "z", "x")
			if all := acts(t, r); len(all) != 5 {
				t.Errorf("logged %d acts, want 5, the presses that changed something", len(all))
			}
			_, err := r.Undo(brief)
			step("Z takes back the Write again", err, "y", "w", "x", "z")
			_, err = r.Undo(brief)
			step("Z takes back the last Done", err, "y", "x", "z", "w")
			_, err = r.Undo(brief)
			step("and Z the Research", err, "y", "z", "w", "x")
			if s, _ := r.Story(brief, "x"); s.Group != c.group {
				t.Errorf("x is in %q after Z, want %q", s.Group, c.group)
			}
			if st, err := r.Store.Brief(brief); err != nil || st.Stories[1].Began != 0 || st.Stories[3].Began == 0 {
				t.Errorf("Z left x worked on (began %d) or took z's mark (%v)", st.Stories[1].Began, err)
			}
			_, err = r.Redo(brief)
			step("Shift Z does the Research again", err, "y", "x", "z", "w")
			for _, id := range []string{"w", "x", "y", "z"} {
				if s, _ := r.Story(brief, id); s.Group != c.group {
					t.Errorf("%s is in %q, want it left in %q", id, s.Group, c.group)
				}
			}
		})
	}
}

// Drafts landing put their story under the lowest story done in its
// list again, over all else worked on or finished there, so what
// finished last stands first, as Tim asked on 21 December 2026. Z takes the place back
// with the drafts, and a story not worked on keeps its place when
// drafts land.
func TestDraftsLandingOrderEveryList(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		state string
		group string
	}{
		{"Brief", store.StateBrief, GroupBrief},
		{"Queued", store.StateQueued, GroupQueued},
		{"Rejected", "", GroupLeftOut},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var ss []store.Story
			for _, id := range []string{"d", "w", "x", "y", "z"} {
				s := drafted(id)
				s.State, s.Score = c.state, 0
				ss = append(ss, s)
			}
			r, brief := briefOf(t, ss...)
			list := func() []string {
				td := today(t, r, brief)
				return ids(map[string][]Row{GroupBrief: td.InBrief, GroupQueued: td.Queued, GroupLeftOut: td.LeftOut}[c.group])
			}
			work := func(id string) error { _, err := r.Work(brief, id); return err }
			step := func(name string, err error, want ...string) {
				t.Helper()
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if got := list(); !slices.Equal(got, want) {
					t.Fatalf("%s: the list is %v, want %v", name, got, want)
				}
			}
			step("Done on d", r.Accept(brief, "d"), "d", "w", "x", "y", "z")
			step("Research on y", work("y"), "d", "y", "w", "x", "z")
			step("Write on z, over y at work", work("z"), "d", "z", "y", "w", "x")
			step("y's drafts land first, over z still at work", r.ResearchDrafted(brief, "y", 1), "d", "y", "z", "w", "x")
			step("z's land next, over y", r.Redrafted(brief, "z", 1, ""), "d", "z", "y", "w", "x")
			step("x's drafts, never pressed, leave it", r.Redrafted(brief, "x", 1, ""), "d", "z", "y", "w", "x")
			step("Write again on y, finished, over z", work("y"), "d", "y", "z", "w", "x")
			step("y's drafts land, and it stays", r.Redrafted(brief, "y", 1, ""), "d", "y", "z", "w", "x")
			step("Research on d, done, leaves it", work("d"), "d", "y", "z", "w", "x")
			step("Write on w, at the foot, takes it to the top under d", work("w"), "d", "w", "y", "z", "x")
			step("w's drafts land, the latest, over y and z finished before", r.Redrafted(brief, "w", 1, ""), "d", "w", "y", "z", "x")
			_, err := r.Undo(brief)
			step("Z takes back w's drafts", err, "d", "w", "y", "z", "x")
			running := func(id string) bool {
				t.Helper()
				b, err := r.Store.Brief(brief)
				if err != nil {
					t.Fatal(err)
				}
				i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == id })
				return b.Stories[i].Began > b.Stories[i].Landed
			}
			if !running("w") || running("y") || running("z") {
				t.Errorf("after Z w running %v, y %v, z %v, want w alone", running("w"), running("y"), running("z"))
			}
			_, err = r.Undo(brief)
			step("Z takes back the Write on w", err, "d", "y", "z", "w", "x")
			if running("w") {
				t.Error("w is still worked on after Z took back the Write")
			}
			_, err = r.Redo(brief)
			step("Shift Z does the Write on w again", err, "d", "w", "y", "z", "x")
		})
	}
}

// Research the app runs by itself on a story taken in with no drafts
// orders Brief as a press does, when it begins and when its drafts
// land, with no line in the log, so Z still takes back what Tim did.
// Before, only a press counted, and the first story researched in
// Tim's 19 December 2026 report stayed at the foot of Brief. Work that
// ends with no drafts stops counting as worked on, and outside Brief
// the app moves nothing, since Z gives those lists back whole. A story
// the app took in keeps the place it gave it.
func TestResearchByItselfOrdersLikeAPress(t *testing.T) {
	t.Parallel()
	var ss []store.Story
	for _, id := range []string{"d", "w", "x", "y", "z"} {
		ss = append(ss, store.Story{ID: id, State: store.StateBrief})
	}
	ss = append(ss, store.Story{ID: "q1", State: store.StateQueued}, store.Story{ID: "q2", State: store.StateQueued})
	r, brief := briefOf(t, ss...)
	list := func() []string { return ids(today(t, r, brief).InBrief) }
	step := func(name string, changed bool, err error, wantChanged bool, want ...string) {
		t.Helper()
		if err != nil || changed != wantChanged {
			t.Fatalf("%s: changed %v, %v, want changed %v", name, changed, err, wantChanged)
		}
		if got := list(); !slices.Equal(got, want) {
			t.Fatalf("%s: Brief is %v, want %v", name, got, want)
		}
	}
	if err := r.Accept(brief, "d"); err != nil {
		t.Fatal(err)
	}
	logged := len(acts(t, r))
	c, err := r.Began(brief, "z", false)
	step("z's research begins", c, err, true, "d", "z", "w", "x", "y")
	c, err = r.Work(brief, "y")
	step("Research pressed on y", c, err, true, "d", "y", "z", "w", "x")
	c, err = r.Began(brief, "x", false)
	step("x's research begins", c, err, true, "d", "x", "y", "z", "w")
	c, err = r.Ended(brief, "z", false)
	step("z's drafts land first, over x and y still at work", c, err, true, "d", "z", "x", "y", "w")
	c, err = r.Ended(brief, "x", false)
	step("x's land next, over z", c, err, true, "d", "x", "z", "y", "w")
	c, err = r.Ended(brief, "z", false)
	step("z landing again leaves it", c, err, false, "d", "x", "z", "y", "w")
	c, err = r.Began(brief, "d", false)
	step("research on d, done, leaves it", c, err, false, "d", "x", "z", "y", "w")
	c, err = r.Ended(brief, "w", false)
	step("w, never begun, stays", c, err, false, "d", "x", "z", "y", "w")
	c, err = r.Halted(brief, "y")
	step("y stopped with no drafts stays", c, err, true, "d", "x", "z", "y", "w")
	c, err = r.Halted(brief, "y")
	step("and stopping again changes nothing", c, err, false, "d", "x", "z", "y", "w")
	c, err = r.Began(brief, "y", true)
	step("research of y as the app's own pick begins where it stands", c, err, true, "d", "x", "z", "y", "w")
	c, err = r.Ended(brief, "y", true)
	step("and its drafts land there", c, err, true, "d", "x", "z", "y", "w")
	c, err = r.Work(brief, "w")
	step("Write on w goes under d", c, err, true, "d", "w", "x", "z", "y")
	if got := len(acts(t, r)); got != logged+2 {
		t.Errorf("logged %d acts after Done, want 2, the presses on y and w", got-logged)
	}
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	if got := list(); !slices.Equal(got, []string{"d", "x", "z", "y", "w"}) {
		t.Errorf("Z gives Brief %v, want the app's own places kept", got)
	}
	queued := ids(today(t, r, brief).Queued)
	c, err = r.Began(brief, "q2", false)
	if err != nil || !c {
		t.Fatalf("q2's research begins: changed %v, %v", c, err)
	}
	if got := ids(today(t, r, brief).Queued); !slices.Equal(got, queued) {
		t.Errorf("research beginning in Queued moved it from %v to %v", queued, got)
	}
}

// In Rejected, Done looks for the lowest story done among those Tim
// moved or pressed there, its hand order, alone: a story done that
// stands there by its score, as the app put it back from Queued after
// three days, neither takes the press under it nor pins the stories over
// it into the hand order, which would count them as touched.
func TestDoneInRejectedLooksOnlyAtTheStoriesPutThereByHand(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t,
		store.Story{ID: "a", Score: 5},
		store.Story{ID: "b", Score: 4, Done: true},
		store.Story{ID: "c", Score: 3},
		store.Story{ID: "d", Score: 2})
	if err := r.Accept(brief, "d"); err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, brief).LeftOut); !slices.Equal(got, []string{"d", "a", "b", "c"}) {
		t.Errorf("Rejected reads %v, want d on top and the rest by score", got)
	}
	b, err := r.Store.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Hand[GroupLeftOut]; !slices.Equal(got, []string{"d"}) {
		t.Errorf("Rejected's hand order is %v, want d alone", got)
	}
	for _, id := range []string{"a", "c"} {
		if b.Touched(id) {
			t.Errorf("%s counts as touched after Done on d", id)
		}
	}
}

// A story merged into another gives it its mark of Research or Write
// pressed, as it gives its Done, and Z takes the mark back with the
// merge.
func TestAMergeKeepsWorkedOn(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("keep", "protocol"), picked("gone", "protocol"))
	if _, err := r.Work(brief, "gone"); err != nil {
		t.Fatal(err)
	}
	worked := func(id string) bool {
		t.Helper()
		b, err := r.Store.Brief(brief)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == id })
		return i >= 0 && b.Stories[i].Began > b.Stories[i].Landed
	}
	if worked("keep") || !worked("gone") {
		t.Fatalf("before the merge keep worked %v, gone %v", worked("keep"), worked("gone"))
	}
	if err := r.Merge(brief, "keep", "gone"); err != nil {
		t.Fatal(err)
	}
	if !worked("keep") {
		t.Error("the story kept lost the mark of the story merged into it")
	}
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	if worked("keep") || !worked("gone") {
		t.Errorf("after Z keep worked %v, gone %v, want only gone", worked("keep"), worked("gone"))
	}
}

// twoNews is a story of the brief of two items grouping joined wrongly: a post
// on a fork, and the main one, an article on a wallet, which its newest drafts
// tell. A story done and one in every other list stand around it.
func twoNews(t *testing.T, change func(s *store.Story)) (*Review, string) {
	t.Helper()
	done := func(id, state string) store.Story { return store.Story{ID: id, State: state, Done: true} }
	r, brief := briefOf(t, done("in", store.StateBrief), done("wait", store.StateQueued), store.Story{ID: "waits", State: store.StateQueued}, store.Story{ID: "best", Score: 5}, picked("s", ""))
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items = append(b.Items,
			store.Item{ID: "fork", URL: "https://x.com/alice/status/1", Text: "The Glamsterdam fork has a date, validators upgrade before June", At: now},
			store.Item{ID: "wallet", URL: "https://a.example/wallet", Title: "Walletmaker wants faster hardware signatures", Text: "Its engineers measured hashing on small chips.", At: now})
		s, err := story(b, "s")
		if err != nil {
			return err
		}
		s.Items, s.Main, s.Headline = []string{"fork", "wallet"}, "wallet", "Glamsterdam fork date"
		s.Drafts = []store.Draft{
			{Headline: "Glamsterdam gets its date", Blurb: "Validators upgrade before June."},
			{Headline: "Walletmaker asks for faster signatures", Blurb: "Its engineers measured hashing.", Round: 1},
			{Headline: "Small chips sign slowly", Blurb: "Hardware hashing takes long, engineers measured.", Round: 1},
		}
		s.Round, s.Picked = 1, 2
		s.Research = &store.Research{Runs: 1, Facts: []store.Fact{{ID: 1, Quote: "Chips are slow."}}}
		if change != nil {
			change(s)
		}
		stories.Order(b)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return r, brief
}

// A source let go over a list goes to that list, on top under the stories done
// there, and over none to the top of Rejected with nothing decided of it. The
// main source goes like any other. Undo puts it back as the main one, and Redo
// puts it where it was let go.
func TestASourceGoesToTheListItIsLetGoOver(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		to, state               string
		inBrief, queued, reject []string
	}{
		{GroupLeftOut, store.StateReject, []string{"in", "s"}, []string{"wait", "waits"}, []string{"new", "best"}},
		{GroupQueued, store.StateQueued, []string{"in", "s"}, []string{"wait", "new", "waits"}, []string{"best"}},
		{GroupBrief, store.StateBrief, []string{"in", "new", "s"}, []string{"wait", "waits"}, []string{"best"}},
		{"", "", []string{"in", "s"}, []string{"wait", "waits"}, []string{"new", "best"}},
	} {
		t.Run("over "+c.to, func(t *testing.T) {
			t.Parallel()
			r, brief := twoNews(t, nil)
			was := today(t, r, brief)
			st, err := r.Split(brief, "s", "wallet", c.to, false)
			if err != nil {
				t.Fatal(err)
			}
			check := func(when string) {
				t.Helper()
				td, b := today(t, r, brief), briefNow(t, r, brief)
				named := func(rows []Row) []string {
					out := ids(rows)
					if i := slices.Index(out, st.Story); i >= 0 {
						out[i] = "new"
					}
					return out
				}
				if a, q, l := named(td.InBrief), named(td.Queued), named(td.LeftOut); !slices.Equal(a, c.inBrief) || !slices.Equal(q, c.queued) || !slices.Equal(l, c.reject) {
					t.Errorf("%s: brief %v, Queued %v, Rejected %v, want %v, %v, %v", when, a, q, l, c.inBrief, c.queued, c.reject)
				}
				if n, err := story(b, st.Story); err != nil || n.State != c.state || !slices.Equal(n.Items, []string{"wallet"}) {
					t.Errorf("%s: the new story is %+v, %v, want the source in state %q", when, n, err, c.state)
				}
				if s, _ := story(b, "s"); s.Main != "" || !slices.Equal(s.Items, []string{"fork"}) {
					t.Errorf("%s: the story it left has main %q and %v", when, s.Main, s.Items)
				}
			}
			check("let go")
			if u, err := r.Undo(brief); err != nil || u.From != "s" {
				t.Fatalf("undo %+v, %v, want a source given back to s", u, err)
			}
			td := today(t, r, brief)
			if s, _ := story(briefNow(t, r, brief), "s"); s.Main != "wallet" || !slices.Equal(s.Items, []string{"fork", "wallet"}) {
				t.Errorf("undone: main %q and %v, want the source back as the main one", s.Main, s.Items)
			}
			if !slices.Equal(ids(td.InBrief), ids(was.InBrief)) || !slices.Equal(ids(td.Queued), ids(was.Queued)) || !slices.Equal(ids(td.LeftOut), ids(was.LeftOut)) {
				t.Errorf("undone: %v, %v, %v, want the lists as they were", ids(td.InBrief), ids(td.Queued), ids(td.LeftOut))
			}
			if _, err := r.Redo(brief); err != nil {
				t.Fatal(err)
			}
			check("done again")
		})
	}
	r, brief := twoNews(t, nil)
	if _, err := r.Split(brief, "s", "wallet", "elsewhere", false); err == nil {
		t.Error("a source went to a list there is none of")
	}
}

func briefNow(t *testing.T, r *Review, brief string) *store.Brief {
	t.Helper()
	b, err := r.Store.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	return &b
}

// The drafts told from a source go with it, and what research found from it is
// set aside: the story then shows its newest drafts told from what is left, or
// none. Undo gives them all back. A source no draft tells takes none along, and
// a story done, or with words the user typed, keeps every draft.
func TestDraftsGoWithTheSourceTheyWereToldFrom(t *testing.T) {
	t.Parallel()
	onlyWallet := func(s *store.Story) { s.Drafts = s.Drafts[1:]; s.Picked = 1 }
	for _, c := range []struct {
		name, item string
		change     func(s *store.Story)
		left       []string
		shown      string
		untold     bool
	}{
		{"drafts of before the source are shown again", "wallet", nil, []string{"Glamsterdam gets its date"}, "Glamsterdam gets its date", true},
		{"no draft is left", "wallet", onlyWallet, nil, "", true},
		{"no draft tells the source", "fork", onlyWallet, []string{"Walletmaker asks for faster signatures", "Small chips sign slowly"}, "Small chips sign slowly", false},
		{"one of the round shown is left", "wallet", func(s *store.Story) { s.Drafts[0].Round = 1 }, []string{"Glamsterdam gets its date"}, "Glamsterdam gets its date", true},
		{"a story done", "wallet", func(s *store.Story) { s.Done = true }, []string{"Glamsterdam gets its date", "Walletmaker asks for faster signatures", "Small chips sign slowly"}, "Small chips sign slowly", false},
		{"words of the user's own", "wallet", func(s *store.Story) { s.Edits = []store.Edit{{Of: 1, Draft: store.Draft{Headline: "His"}}} }, []string{"Glamsterdam gets its date", "Walletmaker asks for faster signatures", "Small chips sign slowly"}, "Small chips sign slowly", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r, brief := twoNews(t, c.change)
			was, _ := story(briefNow(t, r, brief), "s")
			st, err := r.Split(brief, "s", c.item, GroupLeftOut, false)
			if err != nil || st.Untold != c.untold {
				t.Fatalf("%+v, %v, want drafts gone %v", st, err, c.untold)
			}
			check := func(when string) {
				t.Helper()
				s, _ := story(briefNow(t, r, brief), "s")
				var left []string
				for _, d := range s.Drafts {
					left = append(left, d.Headline)
				}
				if d, _ := s.Chosen(); !slices.Equal(left, c.left) || d.Headline != c.shown {
					t.Errorf("%s: drafts %q with %q picked, want %q with %q", when, left, d.Headline, c.left, c.shown)
				}
				if cards := Cards(s); len(c.left) > 0 && len(cards) == 0 {
					t.Errorf("%s: no card is shown", when)
				}
				if s.Research.Aside != c.untold {
					t.Errorf("%s: research set aside %v, want %v", when, s.Research.Aside, c.untold)
				}
			}
			check("split")
			if _, err := r.Undo(brief); err != nil {
				t.Fatal(err)
			}
			if s, _ := story(briefNow(t, r, brief), "s"); !slices.Equal(s.Drafts, was.Drafts) || s.Round != was.Round || s.Picked != was.Picked || s.Research.Aside {
				t.Errorf("undone: %+v, want the drafts and the research as they were", s)
			}
			if _, err := r.Redo(brief); err != nil {
				t.Fatal(err)
			}
			check("done again")
		})
	}
}

// A source taken out of a story of a busy day, Today read, and the act undone,
// which a person waits for as they let go of the source.
func BenchmarkSplitAndUndo(b *testing.B) {
	st, _ := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	br, err := st.OpenBrief(now)
	if err != nil {
		b.Fatal(err)
	}
	err = st.UpdateBrief(br.ID, func(br *store.Brief) error {
		for i := range 400 {
			id := fmt.Sprintf("s%d", i)
			s := store.Story{ID: id, Headline: "Story " + id, State: store.StateBrief, Judged: "j", Score: 3}
			for k := range 4 {
				it := store.Item{ID: fmt.Sprintf("i%d-%d", i, k), URL: fmt.Sprintf("https://a.example/%s/%d", id, k), Title: "Story " + id, Text: "What the item says, in a sentence or two of plain text.", At: now}
				br.Items = append(br.Items, it)
				s.Items = append(s.Items, it.ID)
			}
			br.Stories = append(br.Stories, s)
		}
		br.Stories[1].Drafts = []store.Draft{{Headline: "One thing", Blurb: "It says one thing of the story in plain text."}, {Headline: "Another", Blurb: "It says another."}, {Headline: "Third", Blurb: "It says a third."}, {Headline: "Fourth", Blurb: "Fourth."}}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	r := &Review{Store: st}
	for b.Loop() {
		if _, err := r.Split(br.ID, "s1", "i1-2", "", false); err != nil {
			b.Fatal(err)
		}
		if _, err := r.Today(br.ID); err != nil {
			b.Fatal(err)
		}
		if _, err := r.Undo(br.ID); err != nil {
			b.Fatal(err)
		}
	}
}
