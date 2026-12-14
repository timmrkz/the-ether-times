package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
// of its own, and the order the votes give them.
func briefOf(t *testing.T, ss ...store.Story) (*Review, string) {
	t.Helper()
	return briefAt(t, now, ss...)
}

// briefAt is briefOf on a clock that stands at now.
func briefAt(t *testing.T, now time.Time, ss ...store.Story) (*Review, string) {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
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
			s.Items, s.Headline, s.Judged, s.Score = []string{it.ID}, s.ID, "j", 3
			b.Stories = append(b.Stories, s)
		}
		b.Simulations = []store.Simulation{{Lens: "Tim", Pool: "p"}}
		b.Voted = "p"
		stories.Order(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Review{Store: st}, b.ID
}

func picked(id, section string) store.Story {
	return store.Story{ID: id, Section: section, Default: store.DefaultPicked, Votes: 1}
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
		store.Story{ID: "open", Default: store.DefaultOpen, Votes: 4},
		store.Story{ID: "out", Default: store.DefaultLeftOut},
		store.Story{ID: "old", Covered: true, Default: store.DefaultLeftOut})
	td := today(t, r, brief)
	if got := ids(td.InBrief); !slices.Equal(got, []string{"p2", "p1"}) {
		t.Errorf("in the brief %v, want the order the votes put, whatever the sections", got)
	}
	if td.InBrief[0].Number != 1 || td.InBrief[0].Status != "Picked by 1 of 1 editors" {
		t.Errorf("row %+v", td.InBrief[0])
	}
	if got := ids(td.Undecided); !slices.Equal(got, []string{"open"}) {
		t.Errorf("undecided %v", got)
	}
	if got := ids(td.LeftOut); !slices.Equal(got, []string{"out", "old"}) {
		t.Errorf("left out %v, want the covered one last", got)
	}
	if td.Undo || td.Redo {
		t.Error("nothing to undo yet")
	}
}

// Every act is a line of the log, with what it changed and what the
// votes proposed, and Undo and Redo each a line of their own that takes
// it back and does it again.
func TestEveryActIsUndoneAndDoneAgain(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"), picked("c", "security"),
		store.Story{ID: "open", Default: store.DefaultOpen}, store.Story{ID: "out", Default: store.DefaultLeftOut})
	steps := []struct {
		name string
		act  func() error
		want string
		look func(Today) bool
	}{
		{"accept", func() error { return r.Accept(brief, "open") }, store.ActAccept,
			func(td Today) bool { return slices.Contains(ids(td.InBrief), "open") }},
		{"pull in", func() error { return r.Accept(brief, "out") }, store.ActPullIn,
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
		if ok, err := r.Undo(brief); !ok || err != nil {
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
		if ok, err := r.Redo(brief); !ok || err != nil {
			t.Fatalf("%s: redo %v %v", s.name, ok, err)
		}
		if redone := today(t, r, brief); !slices.Equal(ids(redone.InBrief), ids(after.InBrief)) || redone.Redo {
			t.Errorf("%s: redone %v, want %v", s.name, ids(redone.InBrief), ids(after.InBrief))
		}
	}
	// Undo goes back through every act, and then there is nothing more.
	for range steps {
		if ok, err := r.Undo(brief); !ok || err != nil {
			t.Fatalf("undo %v %v", ok, err)
		}
	}
	if ok, _ := r.Undo(brief); ok {
		t.Error("an undo with nothing left to undo")
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("after undoing everything %v", got)
	}
}

// A story moves past any other, whatever its section, a move at the
// edge of the brief changes nothing, and an act that changes nothing is
// not logged.
func TestAStoryMovesPastAnyOther(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "security"))
	before := len(acts(t, r))
	if err := r.Move(brief, "a", -1); err != nil {
		t.Fatal(err)
	}
	if n := len(acts(t, r)); n != before {
		t.Errorf("%d lines logged for a move that moved nothing", n-before)
	}
	if err := r.Move(brief, "a", 1); err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("after D the brief is %v", got)
	}
	if err := r.Move(brief, "a", 2); err == nil {
		t.Error("a move by two")
	}
}

// Move story up and down on a story outside the brief change nothing and are no error,
// since a key pressed on a close call is an everyday thing.
func TestAStoryOutsideTheBriefStaysWhereItIs(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), store.Story{ID: "c", Section: "protocol", Default: store.DefaultOpen, Votes: 1})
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
	if ok, err := r.Undo(brief); !ok || err != nil {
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

// Acts, undos, stories of Tim's own added and left, and the votes from
// several goroutines at once lose nothing and break no line of the log.
func TestActsFromSeveralGoroutines(t *testing.T) {
	t.Parallel()
	var ss []store.Story
	for i := range 12 {
		ss = append(ss, drafted(fmt.Sprintf("s%d", i)))
	}
	r, brief := briefOf(t, ss...)
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Go(func() {
			for i := range 18 {
				id := fmt.Sprintf("s%d", (g*3+i)%12)
				switch i % 9 {
				case 5:
					_ = r.Next(brief, id)
				case 6:
					_ = r.Edit(brief, id, "Mine", "As typed.")
					_ = r.EditDone(brief, id)
				case 7:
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
				case 3:
					_, _ = r.Undo(brief)
				case 4:
					_ = r.Store.UpdateBrief(brief, func(b *store.Brief) error { stories.Vote(b, "p", 8); return nil })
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
	for _, row := range slices.Concat(td.InBrief, td.Undecided, td.LeftOut) {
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
			br.Stories = append(br.Stories, store.Story{ID: id, Items: []string{it.ID}, Headline: it.Title, Section: "protocol", Default: store.DefaultPicked, Votes: 1, Judged: "j", Score: 3})
		}
		br.Simulations = []store.Simulation{{Lens: "Tim", Pool: "p"}}
		br.Voted = "p"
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
				s := store.Story{ID: id, Items: []string{it.ID}, Headline: it.Title, Section: "protocol", Default: store.DefaultLeftOut, Judged: "j", Score: 3}
				if i < 10 {
					s.Default, s.Votes = store.DefaultPicked, 1
					s.Drafts = []store.Draft{{Headline: "Fork date set", Blurb: "Client teams agreed on the date of the fork in today's call."}}
				}
				br.Stories = append(br.Stories, s)
			}
			br.Simulations = []store.Simulation{{Lens: "Tim", Pool: "p"}}
			br.Voted = "p"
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

// A story rejected goes to the top of Rejected, the latest first, over
// the stories the votes left out, and Z puts it back where it was.
func TestARejectedStoryGoesToTheTopOfRejected(t *testing.T) {
	t.Parallel()
	left := store.Story{ID: "z", Section: "protocol", Default: store.DefaultLeftOut}
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"), left)
	for _, id := range []string{"a", "b"} {
		if err := r.Reject(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := ids(today(t, r, brief).LeftOut); !slices.Equal(got, []string{"b", "a", "z"}) {
		t.Fatalf("Rejected lists %v, want the latest rejected first", got)
	}
	if ok, err := r.Undo(brief); !ok || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	td := today(t, r, brief)
	if got := ids(td.LeftOut); !slices.Equal(got, []string{"a", "z"}) || !slices.Contains(ids(td.InBrief), "b") {
		t.Fatalf("after Z, Rejected lists %v and the brief %v", got, ids(td.InBrief))
	}
}

// Undecided and Rejected are sorted by a drag like the brief, Tim's ask,
// 13 December 2026: the order he gives them stays, a story that comes
// into the list shows first, one that leaves it leaves his order, and Z
// takes back each step, the order with it.
func TestAListOutsideTheBriefKeepsTheOrderTimDraggedItInto(t *testing.T) {
	t.Parallel()
	open := func(id string, votes int) store.Story {
		return store.Story{ID: id, Default: store.DefaultOpen, Votes: votes}
	}
	r, brief := briefOf(t, picked("a", "protocol"), open("u1", 3), open("u2", 2), open("u3", 1),
		store.Story{ID: "x", Default: store.DefaultLeftOut}, store.Story{ID: "y", Default: store.DefaultLeftOut})
	undecided := func() []string { return ids(today(t, r, brief).Undecided) }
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

	step("the votes' order", nil, undecided, "u1", "u2", "u3")
	step("u3 dragged above u1", r.Place(brief, "u3", "u1"), undecided, "u3", "u1", "u2")
	step("u1 dragged to the end", r.Place(brief, "u1", ""), undecided, "u3", "u2", "u1")
	step("Z", undo(), undecided, "u3", "u1", "u2")
	step("Shift Z", redo(), undecided, "u3", "u2", "u1")
	step("a story undecided by hand comes in first", r.Undecide(brief, "a"), undecided, "a", "u3", "u2", "u1")
	step("a story rejected leaves the order", r.Reject(brief, "u2"), undecided, "a", "u3", "u1")
	step("and stands on top of Rejected", nil, rejected, "u2", "x", "y")
	step("Z puts it back where Tim had it", undo(), undecided, "a", "u3", "u2", "u1")

	step("Rejected is sorted too", r.Place(brief, "y", "x"), rejected, "y", "x")
	step("one rejected later still comes in on top", r.Reject(brief, "u1"), rejected, "u1", "y", "x")
	if err := r.Place(brief, "u3", "x"); err == nil {
		t.Error("a story was placed before one of another list")
	}
	all := acts(t, r)
	if last := all[len(all)-1]; last.Act != store.ActReject {
		t.Errorf("a failed place was logged: %+v", last)
	}
}

// Done pressed again, or Reject, takes back what was decided, and the
// story goes where the votes put it. A story dragged onto Undecided
// stays there whatever the votes say. Each is undone by Z.
func TestDecidedAndUndecidedByHand(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"))
	if err := r.Accept(brief, "a"); err != nil {
		t.Fatal(err)
	}
	if td := today(t, r, brief); !td.InBrief[0].Accepted {
		t.Fatalf("a is not decided: %+v", td.InBrief[0])
	}
	if err := r.Reopen(brief, "a"); err != nil {
		t.Fatal(err)
	}
	if td := today(t, r, brief); td.InBrief[0].Accepted || !slices.Contains(ids(td.InBrief), "a") {
		t.Fatalf("after Done again a is %+v", td.InBrief)
	}
	if err := r.Undecide(brief, "b"); err != nil {
		t.Fatal(err)
	}
	td := today(t, r, brief)
	if !slices.Equal(ids(td.Undecided), []string{"b"}) || slices.Contains(ids(td.InBrief), "b") {
		t.Fatalf("b dragged to Undecided is in %v / %v", ids(td.InBrief), ids(td.Undecided))
	}
	if all := acts(t, r); all[len(all)-1].Act != store.ActUndecide || all[len(all)-2].Act != store.ActReopen {
		t.Errorf("logged %+v", all)
	}
	if ok, err := r.Undo(brief); !ok || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Z put the brief back as %v", got)
	}
}

// Done pressed again keeps a story in the brief, also one the votes did
// not put there: it is not done any more, and stays where it stands.
// Reject pressed again still leaves the story to the votes.
func TestDoneAgainKeepsTheStoryInTheBrief(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"),
		store.Story{ID: "open", Section: "protocol", Default: store.DefaultOpen, Votes: 3},
		store.Story{ID: "out", Section: "protocol", Default: store.DefaultLeftOut})
	for _, id := range []string{"open", "out"} {
		if err := r.Accept(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	before := ids(today(t, r, brief).InBrief)
	for _, id := range []string{"open", "out"} {
		if err := r.Reopen(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	td := today(t, r, brief)
	if got := ids(td.InBrief); !slices.Equal(got, before) {
		t.Fatalf("after Done again the brief is %v, was %v", got, before)
	}
	for _, row := range td.InBrief {
		if row.Accepted {
			t.Errorf("%s is still done", row.ID)
		}
	}
	if err := r.Accept(brief, "open"); err != nil {
		t.Fatal(err)
	}
	if td := today(t, r, brief); !slices.Equal(ids(td.InBrief), before) || !td.InBrief[1].Accepted {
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
	if ok, err := r.Undo(brief); !ok || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	if got := ids(today(t, r, brief).LeftOut); !slices.Equal(got, []string{"out"}) {
		t.Errorf("Z after Reject again: left out %v", got)
	}
}

// A story dropped on Brief's tab, or taken in with A, is in the brief and
// not done, since Done is Tim's own mark. One done already stays done,
// one from Left out is a pull in, and Z takes each back.
func TestATakenInStoryIsNotDone(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"),
		store.Story{ID: "open", Section: "protocol", Default: store.DefaultOpen, Votes: 3},
		store.Story{ID: "out", Section: "protocol", Default: store.DefaultLeftOut})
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
		if ok, err := r.Undo(brief); !ok || err != nil {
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
	if ok, err := r.Undo(brief); !ok || err != nil {
		t.Fatalf("undo %v %v", ok, err)
	}
	b, _ = r.Store.Brief(brief)
	if s, _ := story(&b, "a"); s.Main != "" {
		t.Fatalf("after Z main %q", s.Main)
	}
}

// A brief that went out takes no act and no word: an act, a note, a
// wording, its subject and an undo are refused with store.ErrOut, the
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
		"Pick":    func() error { return r.Pick(brief, "a", 1) },
		"Note":    func() error { return r.Note(brief, "a", "later") },
		"Edit":    func() error { return r.Edit(brief, "a", "Mine", "My words.") },
		"Retitle": func() error { return r.Retitle(brief, "Another") },
		"Undo":    func() error { _, err := r.Undo(brief); return err },
	} {
		if err := change(); !errors.Is(err, store.ErrOut) {
			t.Errorf("%s on a sent brief answered %v, want store.ErrOut", name, err)
		}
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

// The pane of a story a recent brief ran says how that story went out,
// in the words of the brief, so a story taken for old news by mistake is
// seen to be one. A story no brief ran says nothing of the kind.
func TestAStoryARecentBriefRanSaysHowItWentOut(t *testing.T) {
	t.Parallel()
	yesterday := now.Add(-24 * time.Hour)
	at := yesterday
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	old, err := st.OpenBrief(yesterday)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(old.ID, func(b *store.Brief) error {
		b.Items = []store.Item{{ID: "y", URL: "https://a.example/fork", Title: "ACD call 201", At: yesterday}}
		b.Stories = []store.Story{{ID: "x", Items: []string{"y"}, Headline: "ACD call 201", Drafts: []store.Draft{{Headline: "Fork in March", Blurb: "Teams agreed."}}}}
		b.Order, b.SendAt, b.Step = []string{"x"}, yesterday, store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	at = now
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{{ID: "a", URL: "https://a.example/a", Title: "Mainnet upgrade mid spring", At: now}, {ID: "f", URL: "https://a.example/f", Title: "Fresh", At: now}}
		b.Stories = []store.Story{
			{ID: "a", Items: []string{"a"}, Headline: "Mainnet upgrade mid spring", Judged: "j", Score: 4, Covered: true, Update: true, Covers: old.ID + "/x", CoveredBy: store.CoveredJudge, Default: store.DefaultOpen},
			{ID: "f", Items: []string{"f"}, Headline: "Fresh", Judged: "j", Score: 4, Default: store.DefaultOpen},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := &Review{Store: st}
	s, err := r.Story(b.ID, "a")
	if err != nil {
		t.Fatal(err)
	}
	if want := "In a recent brief · Update · Ran as “Fork in March” on 9 December, found by the judge"; s.Status != want {
		t.Errorf("status %q, want %q", s.Status, want)
	}
	if s.Group != GroupUndecided {
		t.Errorf("an update is in %q, want Undecided", s.Group)
	}
	if s, _ := r.Story(b.ID, "f"); strings.Contains(s.Status, "Ran as") {
		t.Errorf("a story no brief ran says %q", s.Status)
	}
}

// A story Tim keeps in the brief though it was taken for news a recent
// brief ran fails no check, in the box Publish asks in or in its pane:
// the warning was wrong both ways, and Tim had it taken out on 14
// December 2026. Its pane's status line still says what it was taken
// for, once.
func TestARepeatFailsNoCheck(t *testing.T) {
	t.Parallel()
	yesterday := now.Add(-24 * time.Hour)
	at := yesterday
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	old, err := st.OpenBrief(yesterday)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(old.ID, func(b *store.Brief) error {
		b.Items = []store.Item{{ID: "y", URL: "https://a.example/skill", Title: "Aztec skill", At: yesterday}}
		b.Stories = []store.Story{{ID: "x", Items: []string{"y"}, Headline: "Aztec skill", Drafts: []store.Draft{{Headline: "Aztec ships a skill", Blurb: "Build apps."}}}}
		b.Order, b.SendAt, b.Step = []string{"x"}, yesterday, store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	at = now
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{{ID: "a", URL: "https://a.example/skill", Title: "Aztec skill", At: now}}
		b.Stories = []store.Story{{
			ID: "a", Items: []string{"a"}, Headline: "Aztec skill", Judged: "j", Score: 4, State: store.StateAccept,
			Covered: true, Covers: old.ID + "/x", CoveredBy: store.CoveredLink, Drafts: []store.Draft{{Headline: "Aztec releases a skill", Blurb: "Build apps."}},
		}}
		b.Order = []string{"a"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := &Review{Store: st}
	p, err := r.Preview(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range p.Findings {
		if f.Kind == "repeat" || strings.Contains(f.Says, "Ran as") || strings.Contains(f.Says, "recent brief") {
			t.Errorf("Publish is told of a repeat: %+v", f)
		}
	}
	pane, err := r.Story(b.ID, "a")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(pane.Status+fmt.Sprint(pane.Checks), "Ran as"); n != 1 || !strings.Contains(pane.Status, "Ran as “Aztec ships a skill” on 9 December, found by a link both share") {
		t.Errorf("the pane says Ran as %d times: %q %v", n, pane.Status, pane.Checks)
	}
	for _, c := range pane.Checks {
		if c.Kind == "repeat" {
			t.Errorf("the pane lists a repeat in red: %+v", c)
		}
	}
}

// BenchmarkPreviewWithARepeat times the preview and a story's pane of a
// brief of 150 stories that keeps one a brief of 150 ran, the size of a
// day's brief with its left out, so naming the repeat is timed against
// the rest of the work.
func BenchmarkPreviewWithARepeat(bm *testing.B) {
	yesterday := now.Add(-24 * time.Hour)
	at := yesterday
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		bm.Fatal(err)
	}
	day := func(b *store.Brief, when time.Time, covers string) {
		for i := range 150 {
			id := fmt.Sprint("s", i)
			b.Items = append(b.Items, store.Item{ID: id, URL: "https://a.example/" + id, Title: "An item about " + id, Text: strings.Repeat("words of the item ", 40), At: when})
			st := store.Story{ID: id, Items: []string{id}, Headline: "A story " + id, Judged: "j", Score: 3, Default: store.DefaultLeftOut,
				Drafts: []store.Draft{{Headline: "Headline " + id, Blurb: strings.Repeat("a blurb word ", 30)}}}
			if i < 8 {
				st.State = store.StateAccept
				b.Order = append(b.Order, id)
			}
			if i == 0 && covers != "" {
				st.Covered, st.Covers = true, covers
			}
			b.Stories = append(b.Stories, st)
		}
	}
	old, err := st.OpenBrief(yesterday)
	if err != nil {
		bm.Fatal(err)
	}
	if err := st.UpdateBrief(old.ID, func(b *store.Brief) error {
		day(b, yesterday, "")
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
		day(b, now, old.ID+"/s0")
		return nil
	}); err != nil {
		bm.Fatal(err)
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

// A story the judge found is not about Ethereum waits in Rejected and
// its pane says why, also before the votes are counted, and Tim can still
// take it into the brief by hand.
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
		b.Items = []store.Item{{ID: "s", URL: "https://a.example/s", Title: "Lender opens on Solana", At: now}}
		b.Stories = []store.Story{{ID: "s", Items: []string{"s"}, Headline: "Lender opens on Solana", Judged: "j", Score: 5, Elsewhere: true, Default: store.DefaultOpen}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := &Review{Store: st}
	s, err := r.Story(b.ID, "s")
	if err != nil {
		t.Fatal(err)
	}
	if s.Group != GroupLeftOut || s.Status != "Not about Ethereum" {
		t.Errorf("group %q, status %q, want Rejected and Not about Ethereum", s.Group, s.Status)
	}
	if err := r.Accept(b.ID, "s"); err != nil {
		t.Fatal(err)
	}
	if s, _ := r.Story(b.ID, "s"); s.Group != GroupBrief {
		t.Errorf("taken in by hand, it is in %q, want the brief", s.Group)
	}
	// The log keeps what the judge said, so how often it was wrong can
	// be counted later.
	lines, err := st.Decisions().All()
	if err != nil || len(lines) != 1 {
		t.Fatalf("log %v, err %v", lines, err)
	}
	var prop proposed
	if err := json.Unmarshal(lines[0].Proposed, &prop); err != nil || !prop.Elsewhere {
		t.Errorf("the accept proposed %s, want elsewhere", lines[0].Proposed)
	}
}

// A story Tim picked a draft of is never joined away when the model
// finds it tells the same news as another: the other joins it, and Undo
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
			{ID: "b", URL: "https://b.example/b", Title: "Instadapp brings its new exchange to Arbitrum", At: now.Add(time.Minute), Kind: "post"},
		}
		b.Stories = []store.Story{
			{ID: "fresh", Items: []string{"b"}, Headline: "Instadapp brings its new exchange to Arbitrum", Default: store.DefaultPicked, Drafts: drafts},
			{ID: "picked", Items: []string{"a"}, Headline: "Fluid DEX v2 is live on Arbitrum", Default: store.DefaultPicked, Drafts: drafts},
		}
		b.Order = []string{"fresh", "picked"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := &Review{Store: st}
	if err := r.Pick(b.ID, "picked", 1); err != nil {
		t.Fatal(err)
	}
	model := func(_ context.Context, a stories.Ask) (string, error) {
		switch {
		case strings.Contains(a.Schema, `"groups"`):
			return `{"groups":[[1,2]]}`, nil
		case strings.Contains(a.Schema, `"same"`):
			return `{"same":true}`, nil
		case strings.Contains(a.Schema, `"picks"`):
			return `{"picks":[{"story":1,"section":"defi","why":"it matters"}]}`, nil
		case strings.Contains(a.Schema, `"drafts"`):
			return `{"drafts":[]}`, nil
		}
		return `{"chain":"","repeats":0,"section":"defi","score":4,"update":false,"why":"It matters today."}`, nil
	}
	res, err := (&stories.Editor{Store: st, Model: model}).Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Joins) != 1 || res.Joins[0] != (stories.Joined{Story: "fresh", Into: "picked"}) {
		t.Fatalf("joins %v, want the fresh story into the one Tim picked a draft of", res.Joins)
	}
	got, _ := st.Brief(b.ID)
	if len(got.Stories) != 1 || got.Stories[0].Picked != 1 || !slices.Equal(got.Stories[0].Items, []string{"a", "b"}) {
		t.Errorf("stories %+v", got.Stories)
	}
	if ok, err := r.Undo(b.ID); err != nil || !ok {
		t.Fatalf("Undo of the pick: %v, %v", ok, err)
	}
	if got, _ := st.Brief(b.ID); got.Stories[0].Picked != 0 {
		t.Errorf("after Undo the story shows draft %d, want the first", got.Stories[0].Picked)
	}
}
