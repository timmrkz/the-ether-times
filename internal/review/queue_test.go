package review

import (
	"fmt"
	"testing"

	"ethertimes/internal/store"
)

// The data story the app queues by itself after a Collect is in Queued,
// logged as the app's act, and Z takes it back. Taken back, it is never
// queued by itself again, and the next that stands out is.
func TestADataStoryQueuedByItselfIsTakenBackWithZ(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "pancake", Score: 4}, store.Story{ID: "base", Score: 3}, store.Story{ID: "news", Score: 5})
	err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for i, stands := range []float64{2.5, 1.8} {
			b.Items[i].Kind, b.Items[i].Place, b.Items[i].Stands = "finding", "fees/"+b.Stories[i].ID, stands
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	group := func(id string) string {
		t.Helper()
		b, err := r.Store.Brief(brief)
		if err != nil {
			t.Fatal(err)
		}
		s, err := story(&b, id)
		if err != nil {
			t.Fatal(err)
		}
		return Group(*s)
	}

	id, err := r.QueueByNumbers(brief)
	if err != nil || id != "pancake" || group("pancake") != GroupQueued {
		t.Fatalf("queued %q in %q, %v, want pancake in Queued", id, group("pancake"), err)
	}
	if all := acts(t, r); len(all) != 1 || all[0].Act != store.ActAutoQueue || all[0].Story != "pancake" {
		t.Errorf("the log %+v, want one line, the app's queue of pancake", all)
	}
	if undone, err := r.Undo(brief); err != nil || !undone || group("pancake") != GroupLeftOut {
		t.Fatalf("Z took it back %v, %v, and it is in %q, want back in Rejected", undone, err, group("pancake"))
	}

	if id, err = r.QueueByNumbers(brief); err != nil || id != "base" {
		t.Errorf("after Z the app queued %q, %v, want base and never pancake again", id, err)
	}
	if id, err = r.QueueByNumbers(brief); err != nil || id != "" {
		t.Errorf("with nothing left the app queued %q, %v, want none", id, err)
	}
}

// BenchmarkQueueByNumbers times what a Collect adds to look for the data
// story to queue, in a brief of 250 stories after 2,000 acts: the brief
// and the log read, and every story looked at.
func BenchmarkQueueByNumbers(b *testing.B) {
	ss := make([]store.Story, 250)
	for i := range ss {
		ss[i] = store.Story{ID: fmt.Sprintf("s%d", i), Score: 2}
	}
	r, brief := briefOf(b, ss...)
	for i := range 2000 {
		if _, err := r.Store.Decisions().Append(store.Decision{Act: store.ActNote, Brief: brief, Story: ss[i%250].ID}); err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		if id, err := r.QueueByNumbers(brief); err != nil || id != "" {
			b.Fatal(id, err)
		}
	}
}
