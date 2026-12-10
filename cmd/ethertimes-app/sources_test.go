package main

import (
	"errors"
	"net/http"
	"testing"

	"ethertimes/internal/collect"
	istore "ethertimes/internal/store"
)

// sourcesApp is the app with its table of kinds, in memory.
func sourcesApp() *EtherTimes {
	return &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
}

// What is typed in Sources is added as a source of its kind, read from
// now on, shows as a new row, and the same source typed again is refused
// at the field.
func TestASourceTypedInSourcesIsAdded(t *testing.T) {
	s := sourcesApp()
	for _, typed := range []string{"@VitalikButerin", "github.com/ethereum/pm", "/ethereum"} {
		r, err := s.AddSource(typed)
		if err != nil {
			t.Fatalf("%q: %v", typed, err)
		}
		if r.ID == 0 || r.Health != istore.HealthNew || r.Says != "Not collected yet" || r.Checked != nil {
			t.Fatalf("%q was added as %+v", typed, r)
		}
	}
	if _, err := s.AddSource("@vitalikbuterin"); !errors.Is(err, collect.ErrThere) {
		t.Fatalf("the same account again said %v", err)
	}
	page, err := s.Sources()
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{}
	for _, r := range page.Sources {
		kinds = append(kinds, r.Kind)
	}
	if len(page.Sources) != 3 || kinds[0] != "X" || kinds[1] != "GitHub" || kinds[2] != "Farcaster" {
		t.Fatalf("Sources shows %+v", page.Sources)
	}
	if page.Sources[0].Cost != 0 || page.Sources[1].Cost != -1 {
		t.Fatalf("an X account costs %d and a repository %d, want 0 and -1", page.Sources[0].Cost, page.Sources[1].Cost)
	}
	decisions, err := s.store.data.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 3 || decisions[0].Act != istore.ActSource || decisions[0].Before != nil || decisions[0].After == nil {
		t.Fatalf("the log says %+v", decisions)
	}
}

// A source removed is out of the list, and put back it is where it was,
// as it was, with an undo in the log that names its removal.
func TestASourceRemovedIsPutBackWhereItWas(t *testing.T) {
	s := sourcesApp()
	var ids []int64
	for _, typed := range []string{"@a", "@b", "@c"} {
		r, err := s.AddSource(typed)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources[1].Cursor = `{"user":"2"}`
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveSource(ids[1]); err != nil {
		t.Fatal(err)
	}
	page, _ := s.Sources()
	if len(page.Sources) != 2 {
		t.Fatalf("after Remove Sources shows %+v", page.Sources)
	}
	if err := s.PutBackSource(ids[1]); err != nil {
		t.Fatal(err)
	}
	s.store.data.Read(func(d *istore.Data) {
		if len(d.Sources) != 3 || d.Sources[1].ID != ids[1] || d.Sources[1].Cursor != `{"user":"2"}` {
			t.Fatalf("put back, the sources are %+v", d.Sources)
		}
	})
	if err := s.PutBackSource(ids[1]); err == nil {
		t.Fatal("a source was put back twice")
	}
	decisions, _ := s.store.data.Decisions().All()
	last := decisions[len(decisions)-1]
	if last.Act != istore.ActUndo || last.Undoes != decisions[len(decisions)-2].Seq || decisions[len(decisions)-2].After != nil {
		t.Fatalf("the log ends %+v", decisions[len(decisions)-2:])
	}
}

// The month is on course for what was spent at the rate of its days gone.
func TestSourcesSaysWhatTheMonthIsOnCourseFor(t *testing.T) {
	s := sourcesApp()
	page, err := s.Sources()
	if err != nil {
		t.Fatal(err)
	}
	if page.Spent != 0 || page.Budget == 0 || page.OnCourse != 0 || page.Sources == nil {
		t.Fatalf("with nothing spent Sources says %+v", page)
	}
}

// An X account's replies are let in from Sources and left out again,
// each a line in the log. A kind without replies has no such switch.
func TestAnXAccountLetsItsRepliesIn(t *testing.T) {
	s := sourcesApp()
	acct, err := s.AddSource("@a")
	if err != nil {
		t.Fatal(err)
	}
	repo, err := s.AddSource("github.com/ethereum/pm")
	if err != nil {
		t.Fatal(err)
	}
	if acct.Replies == nil || *acct.Replies || repo.Replies != nil {
		t.Fatalf("replies of the account %v, of the repository %v", acct.Replies, repo.Replies)
	}
	if err := s.SetReplies(acct.ID, true); err != nil {
		t.Fatal(err)
	}
	page, _ := s.Sources()
	if r := page.Sources[0].Replies; r == nil || !*r {
		t.Fatalf("after letting them in, replies are %v", r)
	}
	if err := s.SetReplies(repo.ID, true); err == nil {
		t.Fatal("a repository let its replies in")
	}
	decisions, _ := s.store.data.Decisions().All()
	if last := decisions[len(decisions)-1]; string(last.After) != `{"kind":"x","address":"@a","state":"active","replies":true}` {
		t.Fatalf("the log ends %s", last.After)
	}
}

// A note on a source is kept as it is typed and shown on its row, and
// logged once its field is left, once for each note it ends as. Leaving
// the field again with nothing changed logs nothing.
func TestANoteOnASourceIsKeptAndLoggedOnce(t *testing.T) {
	s := sourcesApp()
	src, err := s.AddSource("@a")
	if err != nil {
		t.Fatal(err)
	}
	before, _ := s.store.data.Decisions().All()
	for _, text := range []string{"G", "Good on", "Good on clients"} {
		if err := s.SourceNote(src.ID, text); err != nil {
			t.Fatal(err)
		}
	}
	page, _ := s.Sources()
	if got := page.Sources[0].Note; got != "Good on clients" {
		t.Fatalf("the row says %q", got)
	}
	for range 2 {
		if err := s.SourceNoteDone(src.ID); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := s.store.data.Decisions().All()
	logged := after[len(before):]
	if len(logged) != 1 || logged[0].Act != istore.ActNote || logged[0].Source != src.ID || logged[0].Note != "Good on clients" {
		t.Fatalf("the log has %+v", logged)
	}
	if err := s.SourceNote(src.ID+1, "x"); err == nil {
		t.Fatal("a note was kept on a source there is not")
	}
	if err := s.SourceNoteDone(src.ID + 1); err == nil {
		t.Fatal("a note was logged on a source there is not")
	}
}
