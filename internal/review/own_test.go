package review

import (
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// A story Tim adds under Brief lands at the end of the brief, named by
// the first line of his note until Draft words it, and its sources are
// the links of the note. Z takes it back and Shift+Z brings it back
// where it was, with its note.
func TestAStoryOfYourOwnIsAddedUndoneAndDoneAgain(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"))
	id, err := r.Add(brief, GroupBrief)
	if err != nil {
		t.Fatal(err)
	}
	td := today(t, r, brief)
	if got := ids(td.InBrief); !slices.Equal(got, []string{"a", "b", id}) {
		t.Fatalf("in the brief %v, want the new story last", got)
	}
	if row := td.InBrief[2]; !row.Own || row.Headline != "" {
		t.Errorf("new row %+v, want your own with no headline yet", row)
	}
	// The drafting after an act leaves it to Draft, so adding it starts
	// no run, while a picked story with no drafts is drafted.
	if td.InBrief[2].ToDraft || !td.InBrief[0].ToDraft {
		t.Errorf("to draft: yours %v, a picked one %v, want false and true", td.InBrief[2].ToDraft, td.InBrief[0].ToDraft)
	}
	note := "donnoh on 0x02 credentials\nhttps://x.com/donnoh_/status/1 and https://eips.ethereum.org/EIPS/eip-7251."
	if err := r.Note(brief, id, note); err != nil {
		t.Fatal(err)
	}
	if err := r.NoteDone(brief, id); err != nil {
		t.Fatal(err)
	}
	s, err := r.Story(brief, id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Headline != "donnoh on 0x02 credentials" {
		t.Errorf("headline %q, want the note's first line", s.Headline)
	}
	if row := today(t, r, brief).InBrief[2]; !strings.Contains(row.Find, "donnoh on 0x02 credentials") || !strings.Contains(row.Find, "eips.ethereum.org") {
		t.Errorf("search looks in %q, want the note's first line and its links' sites", row.Find)
	}
	var got []string
	for _, it := range s.Items {
		got = append(got, it.Source+" "+it.URL)
	}
	want := []string{"@donnoh_ https://x.com/donnoh_/status/1", "eips.ethereum.org https://eips.ethereum.org/EIPS/eip-7251"}
	if !slices.Equal(got, want) || !s.Items[0].Main {
		t.Errorf("sources %q, want the note's links in its order, the first the main one", got)
	}
	link, err := r.ItemLink(brief, id, 1)
	if err != nil || link != "https://eips.ethereum.org/EIPS/eip-7251" {
		t.Errorf("second source opens %q, %v", link, err)
	}

	// Z twice: the note, then the story.
	for range 2 {
		if _, err := r.Undo(brief); err != nil {
			t.Fatal(err)
		}
	}
	td = today(t, r, brief)
	if slices.Contains(ids(td.InBrief), id) || slices.Contains(ids(td.Queued), id) || slices.Contains(ids(td.LeftOut), id) {
		t.Fatalf("the story taken back is still listed: %v %v %v", ids(td.InBrief), ids(td.Queued), ids(td.LeftOut))
	}
	for range 2 {
		if _, err := r.Redo(brief); err != nil {
			t.Fatal(err)
		}
	}
	td = today(t, r, brief)
	if got := ids(td.InBrief); !slices.Equal(got, []string{"a", "b", id}) {
		t.Fatalf("in the brief %v after Redo, want it back last", got)
	}
	if s, _ := r.Story(brief, id); s.Note != note {
		t.Errorf("note %q after Redo, want it back", s.Note)
	}
	if got := acts(t, r)[0].Act; got != store.ActAddStory {
		t.Errorf("first act logged %q, want %q", got, store.ActAddStory)
	}
}

// Under Queued it waits there until Queue is pressed again, which takes
// it into the brief.
func TestAStoryOfYourOwnUnderQueued(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"))
	id, err := r.Add(brief, GroupQueued)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, brief).Queued); !slices.Equal(got, []string{id}) {
		t.Errorf("queued %v, want the new story", got)
	}
	if _, err := r.Add(brief, GroupLeftOut); err == nil {
		t.Error("a story of your own was added straight to Rejected")
	}
	// Reject pressed again leaves it to no score: it stays in Queued.
	if err := r.Reject(brief, id); err != nil {
		t.Fatal(err)
	}
	if err := r.Reopen(brief, id); err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, brief).Queued); !slices.Equal(got, []string{id}) {
		t.Errorf("queued %v after Reject pressed again, want it there", got)
	}
	// Queue pressed again on it, in Queued, takes it into the brief, as
	// no score would, on top, as any story taken in.
	if err := r.Reopen(brief, id); err != nil {
		t.Fatal(err)
	}
	td := today(t, r, brief)
	if got := ids(td.InBrief); !slices.Equal(got, []string{id, "a"}) || len(td.Queued) != 0 {
		t.Errorf("in the brief %v, queued %v after Queue pressed again, want it in the brief", got, ids(td.Queued))
	}
}

// New story pressed and left as it came goes away by itself, so the
// brief never runs a story with no words. One with a note stays.
func TestAStoryOfYourOwnLeftEmptyGoes(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"))
	empty, err := r.Add(brief, GroupBrief)
	if err != nil {
		t.Fatal(err)
	}
	if gone, err := r.Leave(brief, empty); err != nil || !gone {
		t.Fatalf("leaving the empty story took it back: %v, %v", gone, err)
	}
	td := today(t, r, brief)
	if got := ids(td.InBrief); !slices.Equal(got, []string{"a"}) {
		t.Errorf("in the brief %v, want the empty story gone", got)
	}
	if !td.Redo {
		t.Error("the empty story went with no Redo to bring it back")
	}
	kept, err := r.Add(brief, GroupBrief)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Note(brief, kept, "A post I want in"); err != nil {
		t.Fatal(err)
	}
	if gone, err := r.Leave(brief, kept); err != nil || gone {
		t.Fatalf("leaving a story with a note took it back: %v, %v", gone, err)
	}
	// Leaving a story that is not new, or one Tim acted on since, takes
	// nothing back.
	if gone, err := r.Leave(brief, "a"); err != nil || gone {
		t.Fatalf("leaving a collected story took it back: %v, %v", gone, err)
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"a", kept}) {
		t.Errorf("in the brief %v, want the story with a note kept", got)
	}
}

// New story pressed in Queued, then Q on two other stories, which go on
// top, then the empty story left: it goes, and Queued keeps the order
// the two Qs gave it. Shift Z brings the empty story back at the end,
// where New story put it, and keeps that order too, issue 221. So does
// the brief as it was saved, read again.
func TestAnEmptyStoryLeftInQueuedKeepsItsOrder(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"), picked("b", "protocol"), picked("c", "protocol"))
	empty, err := r.Add(brief, GroupQueued)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		if err := r.Queue(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := ids(today(t, r, brief).Queued); !slices.Equal(got, []string{"b", "a", empty}) {
		t.Fatalf("queued %v before leaving, want b and a on top of the new story", got)
	}
	if gone, err := r.Leave(brief, empty); err != nil || !gone {
		t.Fatalf("leaving the empty story took it back: %v, %v", gone, err)
	}
	if got := ids(today(t, r, brief).Queued); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("queued %v after leaving the empty story, want b and a as the Qs left them", got)
	}
	if _, err := r.Redo(brief); err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, brief).Queued); !slices.Equal(got, []string{"b", "a", empty}) {
		t.Errorf("queued %v after Shift Z, want the empty story back at the end", got)
	}
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	again := &Review{Store: r.Store}
	if got := ids(today(t, again, brief).Queued); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("queued %v read again from what was saved, want b and a", got)
	}
}

// New story pressed again while an empty one is open adds the second
// before the first is left: the first still goes, and so it does after
// the app opens again, from the log. One Tim moved since stays, his to
// undo.
func TestAnEmptyStoryOfYourOwnGoesAfterTheNextAdd(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"))
	first, err := r.Add(brief, GroupBrief)
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.Add(brief, GroupBrief)
	if err != nil {
		t.Fatal(err)
	}
	if gone, err := r.Leave(brief, first); err != nil || !gone {
		t.Fatalf("leaving the first empty story after the second was added took it back: %v, %v", gone, err)
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"a", second}) {
		t.Errorf("in the brief %v, want the first gone and the second kept", got)
	}
	again := &Review{Store: r.Store}
	if got := ids(today(t, again, brief).InBrief); !slices.Equal(got, []string{"a", second}) {
		t.Errorf("in the brief %v read back from the log, want the same", got)
	}
	if err := again.Move(brief, second, -1); err != nil {
		t.Fatal(err)
	}
	if gone, err := again.Leave(brief, second); err != nil || gone {
		t.Fatalf("leaving a story moved since its add took it back: %v, %v", gone, err)
	}
}

// Remove takes a story of Tim's own away, to no list and not to
// Rejected, and Z brings it back where it was. A collected story is
// rejected, never removed.
func TestAStoryOfYourOwnIsRemoved(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("a", "protocol"))
	id, err := r.Add(brief, GroupBrief)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Note(brief, id, "A post I want in"); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove(brief, id); err != nil {
		t.Fatal(err)
	}
	td := today(t, r, brief)
	if got := ids(slices.Concat(td.InBrief, td.Queued, td.LeftOut)); !slices.Equal(got, []string{"a"}) {
		t.Errorf("listed %v, want the story of your own in no list", got)
	}
	if got := acts(t, r); got[len(got)-1].Act != store.ActRemoveStory {
		t.Errorf("last act %q, want %q", got[len(got)-1].Act, store.ActRemoveStory)
	}
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	if got := ids(today(t, r, brief).InBrief); !slices.Equal(got, []string{"a", id}) {
		t.Errorf("in the brief %v after Z, want it back last", got)
	}
	if err := r.Remove(brief, "a"); err == nil {
		t.Error("a collected story was removed")
	}
}
