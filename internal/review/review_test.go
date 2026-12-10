package review

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

var now = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

// briefOf is a store with a brief of the stories given, each with an item
// of its own, and the order the votes give them.
func briefOf(t *testing.T, ss ...store.Story) (*Review, string) {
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
	if got := ids(td.InBrief); !slices.Equal(got, []string{"p1", "p2"}) {
		t.Errorf("in the brief %v, want its sections in order", got)
	}
	if td.InBrief[0].Number != 1 || td.InBrief[0].Section != "Protocol" || td.InBrief[0].Status != "Protocol · Picked by 1 of 1 editors" {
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

// A story moves only within its section, which is where the brief runs
// it, and an act that changes nothing is not logged.
func TestAStoryMovesWithinItsSection(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "security"))
	before := len(acts(t, r))
	if err := r.Move(brief, "a", 1); err != nil {
		t.Fatal(err)
	}
	if err := r.Move(brief, "a", -1); err != nil {
		t.Fatal(err)
	}
	if n := len(acts(t, r)); n != before {
		t.Errorf("%d lines logged for moves that moved nothing", n-before)
	}
	if err := r.Move(brief, "a", 2); err == nil {
		t.Error("a move by two")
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

// Acts, undos and the votes from several goroutines at once lose nothing
// and break no line of the log.
func TestActsFromSeveralGoroutines(t *testing.T) {
	t.Parallel()
	var ss []store.Story
	for i := range 12 {
		ss = append(ss, picked(fmt.Sprintf("s%d", i), "protocol"))
	}
	r, brief := briefOf(t, ss...)
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Go(func() {
			for i := range 12 {
				id := fmt.Sprintf("s%d", (g*3+i)%12)
				switch i % 5 {
				case 0:
					_ = r.Reject(brief, id)
				case 1:
					_ = r.Accept(brief, id)
				case 2:
					_ = r.Move(brief, id, 1)
				case 3:
					_, _ = r.Undo(brief)
				case 4:
					_ = r.Store.UpdateBrief(brief, func(b *store.Brief) error { stories.Vote(b, "p"); return nil })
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
