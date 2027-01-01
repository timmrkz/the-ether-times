package review

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// numbersOf is a review of a brief whose first stories are data stories,
// a finding each about fees/<id>, standing out by stands.
func numbersOf(t *testing.T, stands []float64, ss ...store.Story) (*Review, string) {
	t.Helper()
	r, brief := briefOf(t, ss...)
	err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for i, v := range stands {
			b.Items[i].Kind, b.Items[i].Place, b.Items[i].Stands = "finding", "fees/"+b.Stories[i].ID, v
			b.Items[i].At = b.Items[i].At.AddDate(0, 0, -store.DatedBehind)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return r, brief
}

// noneTakenIn sets Settings' least stories to 0, so AutoQueue takes no
// story into the brief and a test of Queued sees only what it queued.
func noneTakenIn(t *testing.T, r *Review) {
	t.Helper()
	least(t, r, 0)
}

// least sets Settings' least stories of a brief to n.
func least(t *testing.T, r *Review, n int) {
	t.Helper()
	if err := r.Store.Update(func(d *store.Data) error {
		return d.SetSetting(stories.StoryCountMin, json.RawMessage(strconv.Itoa(n)), now)
	}); err != nil {
		t.Fatal(err)
	}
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
	noneTakenIn(t, r)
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

// nextDay sends the open brief of r and opens the next one, a day after
// day, which starts with what waits in Queued, and gives its ID and day.
func nextDay(t *testing.T, r *Review, brief string, day time.Time) (string, time.Time) {
	t.Helper()
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	day = day.Add(24 * time.Hour)
	b, err := r.Store.OpenBrief(day)
	if err != nil {
		t.Fatal(err)
	}
	return b.ID, day
}

// Any story that waited three days in Queued without going out goes back
// to Rejected, as Tim asked on 18 December 2026: one the app queued, one
// he queued himself and wrote a note on, and one he wrote himself, as he
// asked on 21 December 2026. One he queued again since goes back too,
// since its news is as old. Z brings one back, and the next Collect
// takes it back again: after three days it is gone.
func TestAStoryQueuedThreeDaysAgoGoesBackToRejected(t *testing.T) {
	t.Parallel()
	r, brief := numbersOf(t, []float64{2.5}, store.Story{ID: "pancake", Score: 4}, store.Story{ID: "kept", Score: 4}, store.Story{ID: "again", Score: 4})
	if id, _, err := numbersQueued(r, brief, 7); err != nil || id != "pancake" {
		t.Fatalf("queued %q, %v, want pancake", id, err)
	}
	for _, id := range []string{"kept", "again"} {
		if err := r.Queue(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Note(brief, "kept", "for Friday"); err != nil {
		t.Fatal(err)
	}
	own, err := r.Add(brief, GroupQueued)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Note(brief, own, "My own"); err != nil {
		t.Fatal(err)
	}
	day := now
	for n := 1; n < store.FreshDays; n++ {
		brief, day = nextDay(t, r, brief, day)
		if n == 2 {
			// Taken into the brief, which did not go out, and queued
			// again two days on.
			if err := r.TakeIn(brief, "again"); err != nil {
				t.Fatal(err)
			}
			if err := r.Queue(brief, "again"); err != nil {
				t.Fatal(err)
			}
		}
		if _, out, err := numbersQueued(r, brief, 7); err != nil || len(out) != 0 {
			t.Fatalf("%d days on, %v went back, %v, want none", n, out, err)
		}
	}
	brief, day = nextDay(t, r, brief, day)
	if id, out, err := numbersQueued(r, brief, 7); err != nil || !slices.Equal(out, []string{"again", "kept", own, "pancake"}) || id != "" {
		t.Fatalf("three days on, %v went back and %q was queued, %v, want again, kept, %s and pancake back and nothing queued again", out, id, err, own)
	}
	for id, want := range map[string]string{"pancake": GroupLeftOut, "kept": GroupLeftOut, own: GroupLeftOut, "again": GroupLeftOut} {
		if got := groupOf(t, r, brief, id); got != want {
			t.Errorf("three days on %s is in %s, want %s", id, got, want)
		}
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, "pancake") != GroupQueued {
		t.Fatalf("Z brought it back %v, %v, want pancake in Queued", undone, err)
	}
	brief, _ = nextDay(t, r, brief, day)
	if _, out, err := numbersQueued(r, brief, 7); err != nil || !slices.Equal(out, []string{"pancake"}) {
		t.Errorf("a day after Z, %v went back, %v, want pancake again", out, err)
	}
}

// What a Collect took out of Queued is at the foot of Queued until the
// next brief, as Tim asked on 1 January 2027, when five stories were gone
// at once and nothing said where. One he acts on leaves it: taken into the
// brief, queued again or rejected himself. Z on that act brings it back, one he
// queued again and then let go of stays out, and the next brief has none.
func TestStoriesDroppedFromQueuedAreSaid(t *testing.T) {
	t.Parallel()
	ids := []string{"left", "taken", "queued", "rejected", "done"}
	var ss []store.Story
	for _, id := range ids {
		ss = append(ss, store.Story{ID: id, Score: 4})
	}
	r, brief := numbersOf(t, nil, append(ss, store.Story{ID: "never", Score: 4})...)
	for _, id := range ids {
		if err := r.Queue(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	droppedAre := func(when string, want ...string) {
		t.Helper()
		shown, err := r.Today(brief)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, row := range slices.Concat(shown.InBrief, shown.Queued, shown.LeftOut) {
			if row.Dropped {
				got = append(got, row.ID)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) || shown.DroppedAfter != store.FreshDays {
			t.Errorf("%s, Today says %v were dropped after %d days, want %v after %d", when, got, shown.DroppedAfter, want, store.FreshDays)
		}
	}
	day := now
	for range store.FreshDays {
		droppedAre("before the three days are over")
		brief, day = nextDay(t, r, brief, day)
	}
	if _, out, err := numbersQueued(r, brief, 7); err != nil || len(out) != len(ids) {
		t.Fatalf("three days on, %v went back, %v, want all five", out, err)
	}
	droppedAre("after the Collect", ids...)
	for _, a := range []struct {
		id  string
		act func(brief, id string) error
	}{{"taken", r.TakeIn}, {"queued", r.Queue}, {"rejected", r.Reject}, {"done", r.Accept}} {
		if err := a.act(brief, a.id); err != nil {
			t.Fatal(err)
		}
	}
	droppedAre("once four were acted on", "left", "done")
	if err := r.Reopen(brief, "queued"); err != nil {
		t.Fatal(err)
	}
	droppedAre("once the one queued again was let go of", "left", "done")
	if err := r.Reject(brief, "left"); err != nil {
		t.Fatal(err)
	}
	droppedAre("once the last was rejected", "done")
	if _, err := r.Undo(brief); err != nil {
		t.Fatal(err)
	}
	droppedAre("once that was taken back", "left", "done")
	// Merged with one from Queued it is queued again, and let go of from
	// there it is where he put it.
	if err := r.Queue(brief, "queued"); err != nil {
		t.Fatal(err)
	}
	if err := r.Merge(brief, "left", "queued"); err != nil {
		t.Fatal(err)
	}
	droppedAre("once one from Queued was put into it", "done")
	if err := r.Reopen(brief, "left"); err != nil {
		t.Fatal(err)
	}
	droppedAre("once the two were let go of", "done")
	brief, _ = nextDay(t, r, brief, day)
	droppedAre("in the next brief")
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
	noneTakenIn(t, r)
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
	noneTakenIn(t, r)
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

// A story that can wait the app queued goes back to Rejected three days
// later, as a data story does, and is not queued by itself again in the
// same Collect.
func TestAStoryThatCanWaitQueuedThreeDaysAgoGoesBackToRejected(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "roadmap", Score: 4, Wait: &store.Wait{Of: "j", Meaning: 0.05, Would: true}})
	if q, err := r.AutoQueue(brief, 3); err != nil || !slices.Equal(q.Waits, []string{"roadmap"}) {
		t.Fatalf("queued %+v, %v, want roadmap", q, err)
	}
	day := now
	for range store.FreshDays {
		brief, day = nextDay(t, r, brief, day)
	}
	q, err := r.AutoQueue(brief, 3)
	if err != nil || !slices.Equal(q.Out, []string{"roadmap"}) || len(q.Waits) != 0 || groupOf(t, r, brief, "roadmap") != GroupLeftOut {
		t.Errorf("three days on: %+v, %v, want roadmap back in Rejected and not queued again", q, err)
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

// After a Collect the app takes the judge's best news into the brief,
// the best on top, until the brief holds Settings' least with what Tim
// took in, each the app's act, the best first and each next under it, so
// Z takes back the lowest pick first. Its acts leave Tim's Redo alone. A
// pick taken back is never taken in by itself again: the next best is.
// A brief at or over its least takes none.
func TestTheBestNewsIsTakenIntoTheBriefUpToTheLeast(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "kept", Score: 3}, store.Story{ID: "vote", Score: 4}, store.Story{ID: "hack", Score: 5},
		store.Story{ID: "ruling", Score: 4}, store.Story{ID: "fork", Score: 4}, store.Story{ID: "line", Score: 3})
	// ruling has two items, so of the three scored 4 it is the best, and
	// vote stands before fork in the brief.
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items = append(b.Items, store.Item{ID: "more", URL: "https://b.example/ruling", Title: "ruling", At: now})
		b.Stories[3].Items = append(b.Stories[3].Items, "more")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	least(t, r, 3)
	// Tim took kept in, and took line in and back, so Redo has line.
	for _, id := range []string{"kept", "line"} {
		if err := r.TakeIn(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() {
		t.Fatalf("Z took nothing back, %v", err)
	}
	q, err := r.AutoQueue(brief, 7)
	if err != nil || !slices.Equal(q.Brief, []string{"hack", "ruling"}) {
		t.Fatalf("took in %+v, %v, want hack and ruling, with kept the least of 3", q, err)
	}
	if got := today(t, r, brief); !slices.Equal(ids(got.InBrief), []string{"hack", "ruling", "kept"}) {
		t.Errorf("Brief holds %v, want hack, ruling, then kept", ids(got.InBrief))
	}
	if all := acts(t, r); len(all) < 2 || all[len(all)-2].Act != store.ActAutoTakeIn || all[len(all)-2].Story != "hack" || all[len(all)-1].Act != store.ActAutoTakeIn || all[len(all)-1].Story != "ruling" {
		t.Errorf("the log %+v, want it to end with the app taking in hack, then ruling", all)
	}
	if redone, err := r.Redo(brief); err != nil || !redone.Did() || groupOf(t, r, brief, "line") != GroupBrief {
		t.Fatalf("Redo after the app's picks did %v, %v, want line in the brief again", redone, err)
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, "line") != GroupLeftOut {
		t.Fatalf("Z took back %v, %v, want line out again", undone, err)
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, "ruling") != GroupLeftOut || groupOf(t, r, brief, "hack") != GroupBrief {
		t.Fatalf("Z took back %v, %v, want ruling back in Rejected and hack still in the brief", undone, err)
	}
	if q, err = r.AutoQueue(brief, 7); err != nil || !slices.Equal(q.Brief, []string{"vote"}) {
		t.Errorf("after Z the app took in %+v, %v, want vote and never ruling again", q, err)
	}
	if q, err = r.AutoQueue(brief, 7); err != nil || len(q.Brief) != 0 {
		t.Errorf("with the brief at its least the app took in %+v, %v, want none", q, err)
	}
	least(t, r, 1)
	if q, err = r.AutoQueue(brief, 7); err != nil || len(q.Brief) != 0 {
		t.Errorf("with the brief over its least the app took in %+v, %v, want none", q, err)
	}
}

// Only news the judge proposed and nobody touched is taken in: never a
// story worth a line alone, one not judged yet, one about another chain,
// one set aside, news of a recent brief told again, one of changes to
// code, one Tim rejected, a data story
// whether queued or not, or one that can wait, queued or past the five
// Queued keeps.
func TestOnlyProposedNewsNobodyTouchedIsTakenIn(t *testing.T) {
	t.Parallel()
	ss := []store.Story{{ID: "pancake", Score: 4}, {ID: "base", Score: 5}, {ID: "line", Score: 3}, {ID: "unjudged", Score: 5},
		{ID: "solana", Score: 5, Elsewhere: true}, {ID: "spam", Score: 5, Aside: true}, {ID: "merged", Score: 5}, {ID: "rejected", Score: 5}}
	for i := range 6 {
		ss = append(ss, store.Story{ID: fmt.Sprintf("w%d", i), Score: 5, Wait: &store.Wait{Of: "j", Meaning: 0.05, Would: true}})
	}
	ss = append(ss, store.Story{ID: "again", Score: 5, Again: &store.Again{Brief: "2026-12-09", Story: "gala"}}, store.Story{ID: "news", Score: 4})
	r, brief := numbersOf(t, []float64{2.5, 1.8}, ss...)
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items[6].Code = true
		b.Stories[3].Judged = ""
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := r.Reject(brief, "rejected"); err != nil {
		t.Fatal(err)
	}
	q, err := r.AutoQueue(brief, 7)
	if err != nil || q.Numbers != "pancake" || len(q.Waits) != 5 || !slices.Equal(q.Brief, []string{"news"}) {
		t.Fatalf("queued %q and %v and took in %v, %v, want pancake and five that can wait queued and news alone taken in", q.Numbers, q.Waits, q.Brief, err)
	}
}

// The app takes no hack into the brief whose chain nothing names, as Tim
// asked on 20 December 2026: where it happened is part of the fact. One
// whose chain its item names is taken in.
func TestAHackOnNoKnownChainIsNotTakenIn(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "nowhere", Score: 5}, store.Story{ID: "somewhere", Score: 4})
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items[0].Title, b.Items[0].Text = "Exploit drains a vault", "The attacker emptied the contract and its pool."
		b.Items[1].Title, b.Items[1].Text = "Exploit drains a bridge", "The attacker emptied the contract on Ethereum and its pool."
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if q, err := r.AutoQueue(brief, 7); err != nil || !slices.Equal(q.Brief, []string{"somewhere"}) {
		t.Errorf("took in %v, %v, want the hack on Ethereum alone", q.Brief, err)
	}
}

// A hack stands before every other story, whatever its score among those
// the judge proposed, since the judge gives two dozen stories of a day
// the same score, and one the brief has no room for goes to Queued, as
// Tim asked on 19 December 2026: he could not tell the day's best story,
// and hacks were not suggested. One that can wait goes there too when the
// app's five fill Queued. A hack nothing names the chain of, one the judge
// did not propose, or one told only down in the text, stands by its
// score, and Z takes one queued back for good.
func TestHacksArePutForwardFirst(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "vote", Score: 5}, store.Story{ID: "small", Score: 3}, store.Story{ID: "nowhere", Score: 4},
		store.Story{ID: "bridge", Score: 4}, store.Story{ID: "pool", Score: 4}, store.Story{ID: "fork", Score: 4}, store.Story{ID: "report", Score: 4})
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for i, where := range map[int]string{1: " on Base", 2: "", 3: " on Ethereum", 4: " on Arbitrum"} {
			b.Items[i].Title, b.Items[i].Text = "Exploit drains a bridge", "The attacker emptied the contract"+where+" and its pool."
		}
		b.Items[6].Title, b.Items[6].Text = "The year in security", strings.Repeat("A hack drained a pool and a bridge on Ethereum. ", 5)
		// The one with more items is the better of two hacks.
		b.Items = append(b.Items, store.Item{ID: "more", URL: "https://b.example/pool", Title: "pool", At: now})
		b.Stories[4].Items = append(b.Stories[4].Items, "more")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := ids(today(t, r, brief).LeftOut), []string{"pool", "bridge", "vote", "nowhere", "fork", "report", "small"}; !slices.Equal(got, want) {
		t.Errorf("Rejected holds %v, want %v", got, want)
	}
	least(t, r, 1)
	q, err := r.AutoQueue(brief, 7)
	if err != nil || !slices.Equal(q.Brief, []string{"pool"}) || !slices.Equal(q.Hacks, []string{"bridge"}) {
		t.Fatalf("took in %v and queued %v, %v, want pool in the brief and bridge queued", q.Brief, q.Hacks, err)
	}
	if got := today(t, r, brief); !slices.Equal(ids(got.InBrief), []string{"pool"}) || !slices.Equal(ids(got.Queued), []string{"bridge"}) {
		t.Errorf("Brief holds %v and Queued %v, want pool and bridge", ids(got.InBrief), ids(got.Queued))
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, "bridge") != GroupLeftOut {
		t.Fatalf("Z took back %v, %v, want bridge back in Rejected", undone, err)
	}
	if q, err = r.AutoQueue(brief, 7); err != nil || len(q.Hacks) != 0 || len(q.Brief) != 0 {
		t.Errorf("after Z the app took in %v and queued %v, %v, want none", q.Brief, q.Hacks, err)
	}
}

// A story in Queued whose news began store.FreshDays before the brief
// goes back to Rejected after the next Collect, however lately and by
// whomever it was queued, and Z brings it back only until the Collect
// after, as Tim asked on 21 December 2026, issue 368: after three days
// it is gone, and news that is still news is found again.
func TestAQueuedStoryWhoseNewsIsThreeDaysOldGoesBackToRejected(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "old", Score: 4}, store.Story{ID: "younger", Score: 4}, store.Story{ID: "chosen", Score: 4})
	noneTakenIn(t, r)
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items[0].At = now.AddDate(0, 0, 1-store.FreshDays)
		b.Items[1].At = now
		b.Items[2].At = now.AddDate(0, 0, -store.FreshDays)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"old", "younger", "chosen"} {
		if err := r.Queue(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	// Queued by Tim the day its news turned three days old.
	if q, err := r.AutoQueue(brief, 3); err != nil || !slices.Equal(q.Out, []string{"chosen"}) {
		t.Fatalf("on the day took back %+v, %v, want chosen", q, err)
	}
	brief, _ = nextDay(t, r, brief, now)
	// Queued a day ago, its news is three days old now.
	if q, err := r.AutoQueue(brief, 3); err != nil || !slices.Equal(q.Out, []string{"old"}) {
		t.Fatalf("a day on took back %+v, %v, want old alone", q, err)
	}
	if got := groupOf(t, r, brief, "younger"); got != GroupQueued {
		t.Errorf("younger is in %s, want Queued", got)
	}
	if undone, err := r.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, "old") != GroupQueued {
		t.Fatalf("Z brought it back %v, %v, want old in Queued", undone, err)
	}
	if q, err := r.AutoQueue(brief, 3); err != nil || !slices.Equal(q.Out, []string{"old"}) {
		t.Errorf("after Z took back %+v, %v, want old again", q, err)
	}
}

// happened says on the stories ids of brief that research found their news
// happened days before now.
func happened(t *testing.T, r *Review, brief string, days int, ids ...string) {
	t.Helper()
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for _, id := range ids {
			s, err := story(b, id)
			if err != nil {
				return err
			}
			s.Research = &store.Research{Happened: &store.Happened{On: store.DateOf(now.AddDate(0, 0, -days))}}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// A story in the brief or Queued whose news research found to be days old
// goes on top of Rejected by itself, where the app put it there. Z brings it
// back, and research never moves it again. A post told the hack of
// Truebit of January as new, and it stood in the brief of 25 December 2026.
func TestOldNewsGoesToRejectedOnce(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "taken", Score: 5}, picked("fresh", "security"), picked("untold", "security"),
		store.Story{ID: "queued", Score: 4}, store.Story{ID: "below", Score: 5})
	happened(t, r, brief, 350, "taken", "queued", "below")
	happened(t, r, brief, store.FreshDays-1, "fresh")
	for id, want := range map[string]bool{"fresh": false, "untold": false, "below": false} {
		if moved, err := r.RejectOld(brief, id); err != nil || moved != want {
			t.Errorf("%s moved %v, %v, want %v", id, moved, err, want)
		}
	}
	for id, act := range map[string]string{"queued": store.ActAutoQueue, "taken": store.ActAutoTakeIn} {
		byApp(t, r, brief, id, act)
		was := groupOf(t, r, brief, id)
		if moved, err := r.RejectOld(brief, id); err != nil || !moved {
			t.Fatalf("%s was not moved, %v", id, err)
		}
		if td := today(t, r, brief); td.LeftOut[0].ID != id || !td.LeftOut[0].Rejected || slices.Contains(ids(td.InBrief), id) {
			t.Errorf("%s is not on top of Rejected: %+v", id, td.LeftOut)
		}
		if all := acts(t, r); all[len(all)-1].Act != store.ActAutoReject || all[len(all)-1].Story != id {
			t.Errorf("logged %+v", all[len(all)-1])
		}
		if undone, err := r.Undo(brief); err != nil || !undone.Did() || groupOf(t, r, brief, id) != was {
			t.Fatalf("Z left %s in %s, %v", id, groupOf(t, r, brief, id), err)
		}
		if moved, err := r.RejectOld(brief, id); err != nil || moved {
			t.Errorf("%s was moved again after Z, %v", id, err)
		}
	}
}

// byApp puts the story id where act does, as the app does by itself.
func byApp(t *testing.T, r *Review, brief, id, act string) {
	t.Helper()
	var err error
	if act == store.ActAutoQueue {
		err = r.autoMove(brief, id, act, store.StateQueued)
	} else {
		err = r.autoTakeIn(brief, id, act, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// Old news Tim took in or queued himself stays, by a key, by a bookmark or
// after the app had taken it in, and so does one he marked done: its drafts say when it was.
func TestOldNewsTheUserTookInStays(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "accepted", Score: 4}, store.Story{ID: "queued", Score: 4}, store.Story{ID: "bookmarked", Score: 4}, store.Story{ID: "both", Score: 4}, store.Story{ID: "done", Score: 4}, store.Story{ID: "moved", Score: 4})
	happened(t, r, brief, 350, "accepted", "queued", "bookmarked", "both", "done", "moved")
	byApp(t, r, brief, "bookmarked", store.ActBookmark)
	byApp(t, r, brief, "both", store.ActAutoTakeIn)
	byApp(t, r, brief, "done", store.ActAutoTakeIn)
	byApp(t, r, brief, "moved", store.ActAutoTakeIn)
	for _, act := range []func() error{
		func() error { return r.TakeIn(brief, "accepted") },
		func() error { return r.Queue(brief, "queued") },
		func() error { return r.Reject(brief, "both") },
		func() error { return r.TakeIn(brief, "both") },
		func() error { return r.Accept(brief, "done") },
		func() error { return r.Queue(brief, "moved") },
	} {
		if err := act(); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"accepted", "queued", "bookmarked", "both", "done", "moved"} {
		if moved, err := r.RejectOld(brief, id); err != nil || moved {
			t.Errorf("%s moved %v, %v, want it left where he put it", id, moved, err)
		}
	}
}

// Research the user did not press ends while they work on other stories, so
// Z takes back what they did last, and the app's move only after that.
func TestZTakesBackTheUsersActBeforeOldNewsMoved(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("other", "security"), store.Story{ID: "older", Score: 5}, store.Story{ID: "old", Score: 5})
	byApp(t, r, brief, "older", store.ActAutoTakeIn)
	byApp(t, r, brief, "old", store.ActAutoTakeIn)
	happened(t, r, brief, 350, "old", "older")
	if err := r.Reject(brief, "other"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"old", "older"} {
		if moved, err := r.RejectOld(brief, id); err != nil || !moved {
			t.Fatalf("%s moved %v, %v", id, moved, err)
		}
	}
	for _, want := range []struct{ back, brief, rejected string }{
		{"other", "other", "older old"},
		{"older", "older other", "old"},
		{"old", "old older other", ""},
	} {
		st, err := r.Undo(brief)
		if err != nil {
			t.Fatal(err)
		}
		td := today(t, r, brief)
		if st.Story != want.back || strings.Join(ids(td.InBrief), " ") != want.brief || strings.Join(ids(td.LeftOut), " ") != want.rejected {
			t.Errorf("Z took back %s, the brief is %v and Rejected %v, want %+v", st.Story, ids(td.InBrief), ids(td.LeftOut), want)
		}
	}
	if st, err := r.Redo(brief); err != nil || st.Story != "old" {
		t.Errorf("Redo did %+v, %v, want the last act taken back", st, err)
	}
}

// The app's new drafts of a story that moved on land while the user works on
// others too, and its old news may move right after them. Z takes back what the
// user did last, then what the app did, and only then what they did before.
func TestZTakesBackTheUsersActBeforeTheAppsNewDrafts(t *testing.T) {
	t.Parallel()
	a := drafted("a")
	a.State = ""
	r, brief := briefOf(t, a, picked("early", "security"), picked("late", "security"))
	byApp(t, r, brief, "a", store.ActAutoTakeIn)
	happened(t, r, brief, 350, "a")
	for _, id := range []string{"early", "late"} {
		if err := r.Reject(brief, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.CaughtUp(brief, "a", 1); err != nil {
		t.Fatal(err)
	}
	if moved, err := r.RejectOld(brief, "a"); err != nil || !moved {
		t.Fatalf("moved %v, %v", moved, err)
	}
	for _, want := range []struct{ act, story string }{
		{store.ActReject, "late"},
		{store.ActAutoReject, "a"},
		{store.ActAutoRedraft, "a"},
		{store.ActReject, "early"},
	} {
		if st, err := r.Undo(brief); err != nil || st.Act != want.act || st.Story != want.story {
			t.Errorf("Z took back %s of %s, %v, want %s of %s", st.Act, st.Story, err, want.act, want.story)
		}
	}
}

// A brief that went out stays as it is, whatever research finds after.
func TestOldNewsOfASentBriefStays(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, picked("old", "security"))
	happened(t, r, brief, 350, "old")
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Step = store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if moved, err := r.RejectOld(brief, "old"); err != nil || moved {
		t.Errorf("moved %v, %v", moved, err)
	}
}

// The app takes into the brief and queues no story whose news began
// store.FreshDays before the brief, as after days with no Collect, when
// the next brief reaches back to the last: it is past news, as Tim
// asked on 21 December 2026, issue 368.
func TestTheAppPicksNoPastNews(t *testing.T) {
	t.Parallel()
	later := func(id string) store.Story {
		return store.Story{ID: id, Score: 4, Wait: &store.Wait{Of: "j", Meaning: 0.05, Would: true}}
	}
	r, brief := briefOf(t, store.Story{ID: "old hack", Score: 5}, store.Story{ID: "hack", Score: 4}, later("old plan"), later("plan"))
	if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items[0].At = now.AddDate(0, 0, -store.FreshDays)
		b.Items[2].At = now.AddDate(0, 0, -store.FreshDays)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	least(t, r, 2)
	q, err := r.AutoQueue(brief, 7)
	if err != nil || !slices.Equal(q.Brief, []string{"hack"}) || !slices.Equal(q.Waits, []string{"plan"}) {
		t.Errorf("took in %v and queued %v, %v, want hack and plan alone", q.Brief, q.Waits, err)
	}
}

// notes is every note the log holds, in its order.
func notes(t *testing.T, r *Review) []string {
	t.Helper()
	var out []string
	for _, d := range acts(t, r) {
		if d.Act == store.ActNote {
			out = append(out, d.Note)
		}
	}
	return out
}

// A story keeps its note in every brief it waits in, and the log has the
// note once: an act there writes no second line of it, and Z after Z
// never empties it, issue 497.
func TestTheNoteOfAQueuedStoryIsLoggedOnce(t *testing.T) {
	t.Parallel()
	const typed = "Ask about the audit."
	noteOf := func(t *testing.T, r *Review, brief string) string {
		t.Helper()
		b, err := r.Store.Brief(brief)
		if err != nil {
			t.Fatal(err)
		}
		s, err := story(&b, "q")
		if err != nil {
			t.Fatal(err)
		}
		return s.Note
	}
	// waited is a review whose story q, with its note, waited in Queued
	// for two briefs. done says Tim left the field of the note, so it is
	// in the log.
	waited := func(t *testing.T, done bool) (*Review, string) {
		t.Helper()
		r, first := briefOf(t, store.Story{ID: "q"})
		if err := r.Queue(first, "q"); err != nil {
			t.Fatal(err)
		}
		if err := r.Note(first, "q", typed); err != nil {
			t.Fatal(err)
		}
		if done {
			if err := r.NoteDone(first, "q"); err != nil {
				t.Fatal(err)
			}
		}
		second, day := nextDay(t, r, first, now)
		third, _ := nextDay(t, r, second, day)
		return r, third
	}

	t.Run("an act logs no second note, and Z leaves it", func(t *testing.T) {
		t.Parallel()
		r, brief := waited(t, true)
		// As after a restart, when the log is read again.
		r = &Review{Store: r.Store}
		if err := r.TakeIn(brief, "q"); err != nil {
			t.Fatal(err)
		}
		if got := notes(t, r); !slices.Equal(got, []string{typed}) {
			t.Errorf("the log has the notes %q, want the one Tim typed", got)
		}
		if st, err := r.Undo(brief); err != nil || st.Act != store.ActTakeIn {
			t.Fatalf("Z took back %q, %v, want the taking in", st.Act, err)
		}
		if st, err := r.Undo(brief); err != nil || st.Did() {
			t.Errorf("the second Z took back %q, %v, want nothing", st.Act, err)
		}
		if got := noteOf(t, r, brief); got != typed {
			t.Errorf("the note is %q after Z, want it as it was", got)
		}
	})

	t.Run("a note changed or emptied is logged, and Z brings the old one back", func(t *testing.T) {
		t.Parallel()
		for _, changed := range []string{"Ask about the audit and the date.", ""} {
			r, brief := waited(t, true)
			if err := r.Note(brief, "q", changed); err != nil {
				t.Fatal(err)
			}
			if err := r.NoteDone(brief, "q"); err != nil {
				t.Fatal(err)
			}
			if got := notes(t, r); !slices.Equal(got, []string{typed, changed}) {
				t.Errorf("the log has the notes %q, want both", got)
			}
			if _, err := r.Undo(brief); err != nil {
				t.Fatal(err)
			}
			if got := noteOf(t, r, brief); got != typed {
				t.Errorf("Z made the note %q, want the one before", got)
			}
		}
	})

	t.Run("a note the app quit under is logged by the next act", func(t *testing.T) {
		t.Parallel()
		r, brief := waited(t, false)
		for range 2 {
			if err := r.TakeIn(brief, "q"); err != nil {
				t.Fatal(err)
			}
			if err := r.Queue(brief, "q"); err != nil {
				t.Fatal(err)
			}
		}
		if got := notes(t, r); !slices.Equal(got, []string{typed}) {
			t.Errorf("the log has the notes %q, want the one typed, once", got)
		}
	})
}

// A merge puts two notes together, each in the log already, so the next
// act on the story writes no line of the two, and Z after Z takes back
// the act and then the merge, issue 497.
func TestTheNotesAMergePutTogetherAreNotLoggedAgain(t *testing.T) {
	t.Parallel()
	r, brief := briefOf(t, store.Story{ID: "keep", Note: "First."}, store.Story{ID: "gone", Note: "Second."})
	if err := r.Merge(brief, "keep", "gone"); err != nil {
		t.Fatal(err)
	}
	if err := r.TakeIn(brief, "keep"); err != nil {
		t.Fatal(err)
	}
	if got := notes(t, r); !slices.Equal(got, []string{"First.", "Second."}) {
		t.Errorf("the log has the notes %q, want each once", got)
	}
	for _, want := range []string{store.ActPullIn, store.ActMerge} {
		if st, err := r.Undo(brief); err != nil || st.Act != want {
			t.Errorf("Z took back %q, %v, want %q", st.Act, err, want)
		}
	}
}
