package review

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"ethertimes/internal/store"
)

// Issue 563: what research found of a story in the brief, its drafts as
// they land and what the app queues by itself wait while Publish sends the
// brief, and are there when the send fails. Tim's own act meanwhile is
// answered at once, never held up behind them.
func TestWhatTheAppWritesWaitsForASend(t *testing.T) {
	for name, c := range map[string]struct {
		write func(r *Review, brief string) error
		wrote func(b store.Brief) bool
	}{
		"what research found": {
			func(r *Review, brief string) error {
				return r.Researched(brief, "a", store.Research{}, true, nil)
			},
			func(b store.Brief) bool { return b.Stories[0].Research != nil },
		},
		"its place": {
			func(r *Review, brief string) error { _, err := r.Began(brief, "a", false); return err },
			func(b store.Brief) bool { return b.Stories[0].Began != 0 },
		},
		"its drafts": {
			func(r *Review, brief string) error { return r.Redrafted(brief, "a", 1, "") },
			func(b store.Brief) bool { return b.Stories[0].Round == 1 },
		},
		"what waits": {
			func(r *Review, brief string) error { _, err := r.AutoQueue(brief, 7); return err },
			func(b store.Brief) bool { return b.Stories[1].State == store.StateQueued },
		},
		"a post bookmarked": {
			func(r *Review, brief string) error { _, err := r.TakeBookmarked(brief); return err },
			func(b store.Brief) bool { return b.Stories[1].State == store.StateBrief },
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r, brief := briefOf(t, drafted("a"), store.Story{ID: "w", Section: "protocol", Wait: &store.Wait{Of: "j", Would: true}})
				if name == "a post bookmarked" {
					bookmark(t, r, brief, "w")
				}
				step := func(to string) {
					t.Helper()
					if err := r.Store.UpdateBrief(brief, func(b *store.Brief) error { b.Step = to; return nil }); err != nil {
						t.Fatal(err)
					}
				}
				was, err := r.Store.Brief(brief)
				if err != nil || c.wrote(was) {
					t.Fatalf("the brief holds it before it was written, %v", err)
				}
				release, err := r.Store.Hold(brief)
				if err != nil {
					t.Fatal(err)
				}
				step(store.StepSending)
				done := make(chan error, 1)
				go func() { done <- c.write(r, brief) }()
				synctest.Wait()
				if err := r.Reject(brief, "a"); !errors.Is(err, store.ErrSending) {
					t.Errorf("Reject during the send answered %v, want ErrSending", err)
				}
				step(store.StepDraft)
				release()
				if err := <-done; err != nil {
					t.Fatalf("it was refused with %v", err)
				}
				if b, err := r.Store.Brief(brief); err != nil || !c.wrote(b) {
					t.Errorf("it is not in the brief once the send failed, %v", err)
				}
			})
		})
	}
}

// A send that begins between two of the app's own acts refuses the next,
// and the picks are run again after it: what was queued before it is not
// queued twice, nor another data story in its place, and the rest is.
func TestQueueingGoesOnWhereASendCutIt(t *testing.T) {
	t.Parallel()
	later := store.Story{ID: "roadmap", Score: 4, Wait: &store.Wait{Of: "j", Meaning: 0.05, Would: true}}
	r, brief := numbersOf(t, []float64{2.5, 1.8}, store.Story{ID: "pancake", Score: 4}, store.Story{ID: "base", Score: 3}, later)
	noneTakenIn(t, r)
	// What the run did before the send.
	if err := r.autoMove(brief, "pancake", store.ActAutoQueue, store.StateQueued); err != nil {
		t.Fatal(err)
	}
	q := Queued{Numbers: "pancake"}
	if err := r.autoQueue(brief, 7, &q); err != nil {
		t.Fatal(err)
	}
	if q.Numbers != "pancake" || !slices.Equal(q.Waits, []string{"roadmap"}) {
		t.Errorf("queued %+v, want pancake and roadmap", q)
	}
	if groupOf(t, r, brief, "base") != GroupLeftOut {
		t.Error("a second data story was queued")
	}
	if all := acts(t, r); len(all) != 2 {
		t.Errorf("the log %+v, want one line for each story queued", all)
	}
}
