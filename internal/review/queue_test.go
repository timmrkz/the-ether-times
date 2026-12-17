package review

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// numbersOf is a review of a brief whose first stories are data stories,
// a finding each about fees/<id>, standing out by stands.
func numbersOf(t *testing.T, stands []float64, ss ...store.Story) (*Review, string) {
	t.Helper()
	r, brief := briefOf(t, ss...)
	err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for i, v := range stands {
			b.Items[i].Kind, b.Items[i].Place, b.Items[i].Stands = "finding", "fees/"+b.Stories[i].ID, v
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return r, brief
}

// numbersQueued is what AutoQueue did with the data stories of brief:
// the one it queued and those it took out.
func numbersQueued(r *Review, brief string, back int) (string, []string, error) {
	q, err := r.AutoQueue(brief, back)
	return q.Numbers, q.Out, err
}

// groupOf is the list of Today the story id of brief is in.
func groupOf(t *testing.T, r *Review, brief, id string) string {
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

// The data story the app queues by itself after a Collect is in Queued,
// logged as the app's act, and Z takes it back. Taken back, it is never
// queued by itself again, and the next that stands out is.
func TestADataStoryQueuedByItselfIsTakenBackWithZ(t *testing.T) {
	t.Parallel()
	r, brief := numbersOf(t, []float64{2.5, 1.8}, store.Story{ID: "pancake", Score: 4}, store.Story{ID: "base", Score: 3}, store.Story{ID: "news", Score: 5})
	id, _, err := numbersQueued(r, brief, 7)
	if err != nil || id != "pancake" || groupOf(t, r, brief, "pancake") != GroupQueued {
		t.Fatalf("queued %q, %v, want pancake in Queued", id, err)
	}
	if all := acts(t, r); len(all) != 1 || all[0].Act != store.ActAutoQueue || all[0].Story != "pancake" {
		t.Errorf("the log %+v, want one line, the app's queue of pancake", all)
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, "pancake") != GroupLeftOut {
		t.Fatalf("Z took it back %v, %v, want pancake back in Rejected", undone, err)
	}
	if id, _, err = numbersQueued(r, brief, 7); err != nil || id != "base" {
		t.Errorf("after Z the app queued %q, %v, want base and never pancake again", id, err)
	}
	if id, _, err = numbersQueued(r, brief, 7); err != nil || id != "" {
		t.Errorf("with nothing left the app queued %q, %v, want none", id, err)
	}
}

// A data story Tim took back with Z stays back in the next brief too,
// where its finding is carried as a story of its own, for as long as a
// finding is carried, and no longer.
func TestADataStoryTakenBackIsNotQueuedInTheNextBrief(t *testing.T) {
	t.Parallel()
	r, first := numbersOf(t, []float64{2.5}, store.Story{ID: "pancake", Score: 4})
	if id, _, err := numbersQueued(r, first, 7); err != nil || id != "pancake" {
		t.Fatalf("queued %q, %v, want pancake", id, err)
	}
	if undone, err := r.Undo(first); err != nil || !undone.Did() {
		t.Fatalf("Z took nothing back, %v", err)
	}
	b, err := r.Store.Brief(first)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Store.UpdateBrief(first, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	next, err := r.Store.NewBrief(now.Add(24*time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	// The carry offers the finding again, grouped into a story of the
	// next brief, scored as before.
	err = r.Store.UpdateBrief(next.ID, func(nb *store.Brief) error {
		nb.Items = append(nb.Items, b.Items[0])
		nb.Stories = append(nb.Stories, store.Story{ID: "pancake-again", Items: []string{b.Items[0].ID}, Headline: "pancake", Judged: "j", Score: 4})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if id, _, err := numbersQueued(r, next.ID, 7); err != nil || id != "" {
		t.Errorf("the next brief queued %q, %v, want none", id, err)
	}
	if id, _, err := numbersQueued(r, next.ID, 1); err != nil || id != "pancake-again" {
		t.Errorf("looking back no further than its own brief queued %q, %v, want pancake-again", id, err)
	}
}

// The app's own act leaves Tim's Redo as it was: what he undid while
// the stories were worked on is still his to do again.
func TestADataStoryQueuedByItselfLeavesRedoAlone(t *testing.T) {
	t.Parallel()
	r, brief := numbersOf(t, []float64{2.5}, store.Story{ID: "pancake", Score: 4}, store.Story{ID: "news", Score: 5})
	if err := r.TakeIn(brief, "news"); err != nil {
		t.Fatal(err)
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() {
		t.Fatalf("Z took nothing back, %v", err)
	}
	if id, _, err := numbersQueued(r, brief, 7); err != nil || id != "pancake" {
		t.Fatalf("queued %q, %v, want pancake", id, err)
	}
	if redone, err := r.Redo(brief); err != nil || !redone.Did() || groupOf(t, r, brief, "news") != GroupBrief {
		t.Errorf("Redo after the app's queue %v, %v, want news in the brief again", redone, err)
	}
	// Read back from the log, as after a restart, the same holds.
	fresh := &Review{Store: r.Store}
	if _, redo, err := fresh.Steps(brief); err != nil || redo {
		t.Errorf("read back, Redo is left %v, %v, want nothing left once news was done again", redo, err)
	}
	if undone, err := fresh.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, "news") == GroupBrief {
		t.Errorf("read back, Z took back %v, %v, want news taken out again first", undone, err)
	}
}

// A data story the app queued goes back to Rejected a week of briefs
// later when nobody touched it, as Tim chose on 16 December 2026, so a
// queue left alone does not block a bigger move. Z brings it back for
// good, and one Tim acted on stays.
func TestADataStoryQueuedAWeekAgoGoesBackToRejected(t *testing.T) {
	t.Parallel()
	r, brief := numbersOf(t, []float64{2.5}, store.Story{ID: "pancake", Score: 4}, store.Story{ID: "kept", Score: 4, State: store.StateQueued})
	if id, _, err := numbersQueued(r, brief, 3); err != nil || id != "pancake" {
		t.Fatalf("queued %q, %v, want pancake", id, err)
	}
	if err := r.Note(brief, "kept", "for Friday"); err != nil {
		t.Fatal(err)
	}
	// next sends the open brief and opens the next one, which starts with
	// what waits in Queued.
	day := now
	next := func() {
		t.Helper()
		if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
			t.Fatal(err)
		}
		day = day.Add(24 * time.Hour)
		b, err := r.Store.OpenBrief(day)
		if err != nil {
			t.Fatal(err)
		}
		brief = b.ID
	}
	next()
	next()
	if _, out, err := numbersQueued(r, brief, 3); err != nil || len(out) != 0 || groupOf(t, r, brief, "pancake") != GroupQueued {
		t.Fatalf("two briefs on, %v went back, %v, want pancake still in Queued", out, err)
	}
	next()
	id, out, err := numbersQueued(r, brief, 3)
	if err != nil || !slices.Equal(out, []string{"pancake"}) || id != "" || groupOf(t, r, brief, "pancake") != GroupLeftOut {
		t.Fatalf("three briefs on, %v went back and %q was queued, %v, want pancake back in Rejected and not queued again", out, id, err)
	}
	if groupOf(t, r, brief, "kept") != GroupQueued {
		t.Errorf("the story Tim wrote a note on left Queued")
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, "pancake") != GroupQueued {
		t.Fatalf("Z brought it back %v, %v, want pancake in Queued", undone, err)
	}
	next()
	if _, out, err := numbersQueued(r, brief, 3); err != nil || len(out) != 0 || groupOf(t, r, brief, "pancake") != GroupQueued {
		t.Errorf("brought back with Z, %v went back again, %v, want it kept", out, err)
	}
}

// Data stories Tim queued himself do not count toward the five the app
// keeps in Queued, as in his report of 17 December 2026, where four of
// his own and one of the app's would have stopped the next queueing.
func TestDataStoriesTimQueuedLeaveTheAppsFiveFree(t *testing.T) {
	t.Parallel()
	ss := make([]store.Story, 6)
	stands := make([]float64, 6)
	for i := range ss {
		ss[i] = store.Story{ID: fmt.Sprintf("s%d", i), Score: 3}
		stands[i] = 1.5
	}
	stands[5] = 2.5
	r, brief := numbersOf(t, stands, ss...)
	for i := range 5 {
		if err := r.Queue(brief, ss[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	if id, _, err := numbersQueued(r, brief, 7); err != nil || id != "s5" {
		t.Errorf("with five of Tim's own in Queued the app queued %q, %v, want s5", id, err)
	}
}

// The stories that can wait go into Queued beside the data story that
// stands out most, each the app's act, and Z takes back the last first.
// Taken back, one is not queued by itself again.
func TestStoriesThatCanWaitAreQueuedBesideADataStory(t *testing.T) {
	t.Parallel()
	later := func(id string, score int) store.Story {
		return store.Story{ID: id, Score: score, Wait: &store.Wait{Of: "j", Meaning: 0.05, Would: true}}
	}
	r, brief := numbersOf(t, []float64{2.5}, store.Story{ID: "pancake", Score: 4}, later("roadmap", 4), later("plan", 3), store.Story{ID: "hack", Score: 5})
	q, err := r.AutoQueue(brief, 7)
	if err != nil || q.Numbers != "pancake" || !slices.Equal(q.Waits, []string{"roadmap", "plan"}) || groupOf(t, r, brief, "plan") != GroupQueued {
		t.Fatalf("queued %+v, %v, want pancake, roadmap and plan in Queued", q, err)
	}
	if all := acts(t, r); len(all) != 3 || all[2].Act != store.ActAutoQueue || all[2].Story != "plan" {
		t.Errorf("the log %+v, want the app's queue of pancake, roadmap and plan", all)
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, "plan") != GroupLeftOut || groupOf(t, r, brief, "roadmap") != GroupQueued {
		t.Fatalf("Z took back %v, %v, want plan back in Rejected and roadmap still in Queued", undone, err)
	}
	if q, err = r.AutoQueue(brief, 7); err != nil || len(q.Waits) != 0 || q.Numbers != "" {
		t.Errorf("after Z the app queued %+v, %v, want none and never plan again", q, err)
	}
}

// The app keeps at most five stories that can wait it queued in
// Queued, all queued at once: the sixth waits until one leaves.
func TestFiveStoriesThatCanWaitTheAppQueuedAreTheMost(t *testing.T) {
	t.Parallel()
	ss := make([]store.Story, 6)
	for i := range ss {
		ss[i] = store.Story{ID: fmt.Sprintf("w%d", i), Score: 4, Wait: &store.Wait{Of: "j", Meaning: 0.05, Would: true}}
	}
	r, brief := briefOf(t, ss...)
	if q, err := r.AutoQueue(brief, 7); err != nil || !slices.Equal(q.Waits, []string{"w0", "w1", "w2", "w3", "w4"}) {
		t.Fatalf("queued %+v, %v, want w0 to w4", q, err)
	}
	if q, err := r.AutoQueue(brief, 7); err != nil || len(q.Waits) != 0 {
		t.Errorf("with five of its own in Queued the app queued %+v, %v, want none", q, err)
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() {
		t.Fatalf("Z took nothing back, %v", err)
	}
	if q, err := r.AutoQueue(brief, 7); err != nil || !slices.Equal(q.Waits, []string{"w5"}) {
		t.Errorf("with four in Queued the app queued %+v, %v, want w5 and not w4 taken back", q, err)
	}
}

// A story that can wait the app queued goes back to Rejected a week of
// briefs later when nobody touched it, as a data story does, and is not
// queued by itself again.
func TestAStoryThatCanWaitQueuedAWeekAgoGoesBackToRejected(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "roadmap", Score: 4, Wait: &store.Wait{Of: "j", Meaning: 0.05, Would: true}})
	if q, err := r.AutoQueue(brief, 3); err != nil || !slices.Equal(q.Waits, []string{"roadmap"}) {
		t.Fatalf("queued %+v, %v, want roadmap", q, err)
	}
	day := now
	for range 3 {
		if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
			t.Fatal(err)
		}
		day = day.Add(24 * time.Hour)
		b, err := r.Store.OpenBrief(day)
		if err != nil {
			t.Fatal(err)
		}
		brief = b.ID
	}
	q, err := r.AutoQueue(brief, 3)
	if err != nil || !slices.Equal(q.Out, []string{"roadmap"}) || len(q.Waits) != 0 || groupOf(t, r, brief, "roadmap") != GroupLeftOut {
		t.Errorf("three briefs on: %+v, %v, want roadmap back in Rejected and not queued again", q, err)
	}
}

// BenchmarkAutoQueue times what a Collect adds to look for the stories
// to queue, in a brief of 250 stories after 2,000 acts, half of them
// marked as able to wait: the brief and the log read, and every story
// looked at.
func BenchmarkAutoQueue(b *testing.B) {
	ss := make([]store.Story, 250)
	for i := range ss {
		ss[i] = store.Story{ID: fmt.Sprintf("s%d", i), Score: 2, Wait: &store.Wait{Of: "j", Would: i%2 == 0}}
	}
	r, brief := briefOf(b, ss...)
	for i := range 2000 {
		if _, err := r.Store.Decisions().Append(store.Decision{Act: store.ActNote, Brief: brief, Story: ss[i%250].ID}); err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		if id, _, err := numbersQueued(r, brief, 7); err != nil || id != "" {
			b.Fatal(id, err)
		}
	}
}
