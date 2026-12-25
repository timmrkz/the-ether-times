package stories

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"ethertimes/internal/store"
)

// sending has Publish hold the brief id, as it does while it sends, and
// gives what ends the send, with the step the brief is left at.
func sending(t *testing.T, st *store.Store, id string) func(string) {
	t.Helper()
	release, err := st.Hold(id)
	if err != nil {
		t.Fatal(err)
	}
	step := func(to string) {
		t.Helper()
		if err := st.UpdateBrief(id, func(b *store.Brief) error { b.Step = to; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	step(store.StepSending)
	return func(to string) {
		t.Helper()
		step(to)
		release()
	}
}

// Issue 563: Publish pressed while stories are judged ended the judging,
// and when the send failed the rest stayed unjudged with no word. The work
// waits for the answer, from wherever the send met it, and goes on when
// the brief is open again. On one that went out it ends quietly, and Stop
// ends it while it waits.
func TestTheWorkGoesOnWhenASendFails(t *testing.T) {
	for _, c := range []struct {
		name string
		// early has the send begin before the work, else it begins as
		// the first story is judged.
		early bool
		// ends is the step the send leaves the brief at, "" for a Stop.
		ends    string
		judged  int
		stopped bool
	}{
		{name: "the send fails while a story is judged", ends: store.StepDraft, judged: 3},
		{name: "the send fails as the work begins", early: true, ends: store.StepDraft, judged: 3},
		{name: "the brief goes out", ends: store.StepSent},
		{name: "stopped while the brief is sent", stopped: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
				st := openStore(t, now)
				id := withItems(t, st, now, item("a", "https://a.example/1", "Alpha ships", ""), item("b", "https://b.example/2", "Bravo votes", ""), item("c", "https://c.example/3", "Charlie pays", ""))
				var ended func(string)
				if c.early {
					ended = sending(t, st, id)
				}
				m := &model{judge: func(string) string {
					if ended == nil {
						ended = sending(t, st, id)
					}
					return judgement("protocol", 4)
				}}
				ctx, stop := context.WithCancel(t.Context())
				defer stop()
				var r Result
				var err error
				done := make(chan struct{})
				go func() {
					defer close(done)
					r, err = (&Editor{Store: st, Model: m.ask}).Run(ctx, nil)
				}()
				// The work has gone as far as it can: it waits for the send.
				synctest.Wait()
				if n := judgedIn(t, st, id); n != 0 {
					t.Fatalf("%d stories were judged while the brief was being sent", n)
				}
				if c.stopped {
					stop()
				} else {
					ended(c.ends)
				}
				<-done
				if err != nil || r.Stopped != c.stopped {
					t.Errorf("the work ended with %v, stopped %v, want no error and stopped %v", err, r.Stopped, c.stopped)
				}
				if n := judgedIn(t, st, id); n != c.judged || r.Judged != c.judged {
					t.Errorf("%d stories are judged and the work says %d, want %d", n, r.Judged, c.judged)
				}
			})
		})
	}
}

// judgedIn is how many stories of the brief id are judged.
func judgedIn(t *testing.T, st *store.Store, id string) int {
	t.Helper()
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, s := range b.Stories {
		if s.Judged != "" {
			n++
		}
	}
	return n
}

// Everything the work writes waits for a send, wherever the send meets it:
// the grouping, the scores of data stories, what can wait, and the drafts
// of a story, minutes of the model's work.
func TestWhatEachStepWroteIsThereOnceASendFailed(t *testing.T) {
	const news = "Foundation plans to ship post-quantum keys by Q3 2027"
	in := func(b store.Brief, id string) store.Story {
		for _, s := range b.Stories {
			if slices.Contains(s.Items, id) {
				return s
			}
		}
		return store.Story{}
	}
	for name, c := range map[string]struct {
		// begin has send called as the step has read the brief and not
		// written it yet.
		begin func(e *Editor, m *model, w *waitEmbedder, send func())
		// taken says the story is in the brief already, so it is drafted.
		taken bool
		wrote func(b store.Brief) bool
	}{
		"the grouping": {
			begin: func(e *Editor, _ *model, w *waitEmbedder, send func()) {
				e.Embed = func(ctx context.Context, texts []string) ([][]float32, error) {
					send()
					return w.embed(ctx, texts)
				}
			},
			wrote: func(b store.Brief) bool { return in(b, "a").ID != "" && in(b, "n").ID != "" },
		},
		"the scores of data stories": {
			begin: func(e *Editor, _ *model, _ *waitEmbedder, send func()) { e.Grouped = func(string) { send() } },
			wrote: func(b store.Brief) bool { return in(b, "n").Judged != "" },
		},
		"what can wait": {
			begin: func(_ *Editor, _ *model, w *waitEmbedder, send func()) { w.during = send },
			wrote: func(b store.Brief) bool { return in(b, "a").Wait != nil },
		},
		"the drafts": {
			begin: func(_ *Editor, m *model, _ *waitEmbedder, send func()) {
				m.drafts = func(Ask) string { send(); return draftsOf(4, "Clients ship", aBlurb) }
			},
			taken: true,
			wrote: func(b store.Brief) bool { return len(in(b, "a").Drafts) > 0 },
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
				st := openStore(t, now)
				id := withItems(t, st, now, item("a", "https://a.example/1", news, ""),
					finding("n", "fees/base", "Weekly fees paid by users of Base up 117 % in a week", 1.82, "defi"))
				if c.taken {
					if err := st.UpdateBrief(id, func(b *store.Brief) error {
						b.Stories = append(b.Stories, store.Story{ID: "s-1", Items: []string{"a"}, Headline: news, State: store.StateBrief})
						b.Order = []string{"s-1"}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				}
				var ended func(string)
				send := func() {
					if ended == nil {
						ended = sending(t, st, id)
					}
				}
				m, w := &model{judge: func(string) string { return judgement("protocol", 4) }}, &waitEmbedder{}
				e := &Editor{Store: st, Model: m.ask, Embed: w.embed}
				c.begin(e, m, w, send)
				done := make(chan error, 1)
				go func() { _, err := e.Run(t.Context(), nil); done <- err }()
				synctest.Wait()
				if ended == nil {
					t.Fatal("the send never began")
				}
				if b, err := st.Brief(id); err != nil || c.wrote(b) {
					t.Fatalf("it was written while the brief was being sent, %v", err)
				}
				ended(store.StepDraft)
				if err := <-done; err != nil {
					t.Fatal(err)
				}
				if b, err := st.Brief(id); err != nil || !c.wrote(b) {
					t.Errorf("it is not in the brief once the send failed, %v", err)
				}
			})
		})
	}
}
