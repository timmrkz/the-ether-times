package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
)

// busyToday is the app with a brief of n stories, 10 of them in the
// brief with their drafts, 20 queued and the rest in Rejected by their
// scores. Of 343 it is as busy as Tim's busiest, his of 18 December
// 2026: 810 items, about 2.4 MB on the disk. No link is asked for on
// the web.
func busyToday(tb testing.TB, n int) *EtherTimes {
	tb.Helper()
	s := &EtherTimes{store: memoryStore()}
	s.review = &review.Review{Store: s.store.data}
	s.getLink = func(context.Context, string) error { return nil }
	at := testNow
	b, err := s.store.data.OpenBrief(at)
	if err != nil {
		tb.Fatal(err)
	}
	err = s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
		for i := range n {
			id := fmt.Sprint("s", i)
			st := istore.Story{ID: id, Headline: "A story " + id, Section: "protocol", Judged: "j", Score: 1 + i%5}
			for k := range 1 + i%4 {
				it := istore.Item{ID: fmt.Sprint(id, "i", k), URL: fmt.Sprintf("https://a.example/%s/%d", id, k), Title: "An item about " + id, Text: strings.Repeat("words of the item ", 145), At: at, Kind: "post"}
				b.Items = append(b.Items, it)
				st.Items = append(st.Items, it.ID)
			}
			switch {
			case i < 10:
				st.State = istore.StateAccept
				st.Drafts = []istore.Draft{{Headline: "Headline " + id, Blurb: strings.Repeat("a blurb word ", 30)}}
				b.Order = append(b.Order, id)
			case i < 30:
				st.State = istore.StateQueued
			}
			b.Stories = append(b.Stories, st)
		}
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
	return s
}

// BenchmarkAnActWithThePreviewOpen times a story queued and rejected
// again on a busy day with the email open in Preview, and counts what
// reaches the window for each act as JSON, as Wails sends it: its
// answer, and what the window is told. Until issue 225 the window was
// told Today besides the answer and read the preview again for it.
func BenchmarkAnActWithThePreviewOpen(bm *testing.B) {
	s := busyToday(bm, 343)
	var mu sync.Mutex
	sent := 0
	count := func(v any) {
		raw, err := json.Marshal(v)
		if err != nil {
			bm.Fatal(err)
		}
		mu.Lock()
		sent += len(raw)
		mu.Unlock()
	}
	s.tell = emitterFunc(func(name string, data ...any) bool {
		count(data[0])
		return true
	})
	s.Previewing(true, 1)
	if _, err := s.Preview(); err != nil {
		bm.Fatal(err)
	}
	s.checking.runs.Wait()
	acts := 0
	for bm.Loop() {
		t, err := s.Queue("s40")
		if err != nil {
			bm.Fatal(err)
		}
		count(t)
		if t, err = s.Reject("s40"); err != nil {
			bm.Fatal(err)
		}
		count(t)
		acts += 2
	}
	s.checking.runs.Wait()
	bm.ReportMetric(float64(sent)/float64(acts), "B/act")
	bm.ReportMetric(float64(bm.Elapsed().Nanoseconds())/float64(acts), "ns/act")
}

// toldWindow is the app's window as a test hears it: every Today and every
// preview it is told, in order.
type toldWindow struct {
	mu       sync.Mutex
	today    []review.Today
	previews []review.Preview
}

func (w *toldWindow) Emit(name string, data ...any) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch name {
	case string(todayEvent):
		w.today = append(w.today, data[0].(review.Today))
	case string(previewEvent):
		w.previews = append(w.previews, data[0].(review.Preview))
	}
	return true
}

// heard is what the window was told since it was last asked.
func (w *toldWindow) heard() ([]review.Today, []review.Preview) {
	w.mu.Lock()
	defer w.mu.Unlock()
	t, p := w.today, w.previews
	w.today, w.previews = nil, nil
	return t, p
}

// An act is answered with Today as it left it, and the window is told
// nothing besides: it read and drew Today twice for every act, once
// told and once answered, issue 225.
func TestAnActIsAnsweredAndNotTold(t *testing.T) {
	s := busyToday(t, 40)
	w := &toldWindow{}
	s.tell = w
	got, err := s.Queue("s35")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Queued, func(r review.Row) bool { return r.ID == "s35" }) {
		t.Errorf("the answer does not have s35 queued: %+v", got.Queued)
	}
	if today, previews := w.heard(); len(today) != 0 || len(previews) != 0 {
		t.Errorf("the window was told %d Today and %d previews besides the answer", len(today), len(previews))
	}
}

// With Preview open, the window is told the email again when an act
// changed it, and only then: a story queued out of Rejected leaves the
// email as it was, a story moved up in the brief changes its order.
// Closed, it is told nothing, and a saying of the window's that comes
// after a later one is not taken. The window read the preview again
// for every Today told, issue 225.
func TestThePreviewIsToldWhenAnActChangedTheEmail(t *testing.T) {
	t.Parallel()
	s := busyToday(t, 40)
	w := &toldWindow{}
	s.tell = w
	s.Previewing(true, 1)
	was, err := s.Preview()
	if err != nil {
		t.Fatal(err)
	}
	// The checks the read started, and what they tell, end first.
	s.checking.runs.Wait()
	w.heard()

	if _, err := s.Queue("s35"); err != nil {
		t.Fatal(err)
	}
	s.checking.runs.Wait()
	if _, previews := w.heard(); len(previews) != 0 {
		t.Errorf("a story queued out of Rejected told the preview %d times", len(previews))
	}

	if _, err := s.Move("s1", -1); err != nil {
		t.Fatal(err)
	}
	s.checking.runs.Wait()
	_, previews := w.heard()
	if len(previews) == 0 || previews[0].HTML == was.HTML {
		t.Fatalf("a story moved up in the brief told %d previews, the first the email as it was: %v", len(previews), len(previews) > 0)
	}
	if strings.Index(previews[0].HTML, "Headline s1") > strings.Index(previews[0].HTML, "Headline s0") {
		t.Error("the preview told does not have s1 before s0")
	}

	s.Previewing(false, 3)
	// Said before the close, it came after it.
	s.Previewing(true, 2)
	if _, err := s.Move("s1", 1); err != nil {
		t.Fatal(err)
	}
	s.checking.runs.Wait()
	if _, previews := w.heard(); len(previews) != 0 {
		t.Errorf("with Preview closed the window was told %d previews", len(previews))
	}
}

// The window says Preview opens and closes while acts and the work on
// the stories tell it, all at once, as the race detector watches.
func TestThePreviewFromSeveralAtOnce(t *testing.T) {
	t.Parallel()
	s := busyToday(t, 12)
	s.tell = &toldWindow{}
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Go(func() {
			for i := range 10 {
				s.Previewing(i%2 == 0, g*10+i+1)
				if _, err := s.Preview(); err != nil {
					t.Error(err)
				}
			}
		})
		wg.Go(func() {
			for range 5 {
				if _, err := s.Move("s1", -1); err != nil {
					t.Error(err)
				}
				s.storiesChanged()
				if _, err := s.Move("s0", -1); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	s.checking.runs.Wait()
}

// With Preview open, the work after a collection, or a setting, tells
// the email again when it changed it: drafts landing on a story in the
// brief do, a story judged in Rejected does not. Review of #302.
func TestThePreviewIsToldWhenTheWorkChangedTheEmail(t *testing.T) {
	t.Parallel()
	s := busyToday(t, 40)
	w := &toldWindow{}
	s.tell = w
	s.Previewing(true, 1)
	if _, err := s.Preview(); err != nil {
		t.Fatal(err)
	}
	s.checking.runs.Wait()
	w.heard()
	brief := s.shown()
	work := func(id string, change func(*istore.Story)) {
		t.Helper()
		err := s.store.data.UpdateBrief(brief, func(b *istore.Brief) error {
			for i := range b.Stories {
				if b.Stories[i].ID == id {
					change(&b.Stories[i])
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		s.storiesChanged()
		s.checking.runs.Wait()
	}

	work("s35", func(st *istore.Story) { st.Score = 5 })
	today, previews := w.heard()
	if len(today) != 1 || len(previews) != 0 {
		t.Errorf("a story judged in Rejected told %d Today and %d previews", len(today), len(previews))
	}

	work("s2", func(st *istore.Story) {
		st.Drafts = []istore.Draft{{Headline: "Drafts landed", Blurb: "A new draft of the story."}}
	})
	_, previews = w.heard()
	if len(previews) == 0 || !strings.Contains(previews[0].HTML, "Drafts landed") {
		t.Errorf("drafts landing in the brief told %d previews, the first without them", len(previews))
	}
}

// A read of the preview is the email the window has: an act that leaves
// it as it was tells nothing, even while the checks the read started
// have told nothing yet. Review of #302.
func TestAReadIsTheEmailTheWindowHas(t *testing.T) {
	s := busyToday(t, 40)
	w := &toldWindow{}
	s.tell = w
	// The checks wait on the web until the end of the test, so only the
	// read can say what the window has.
	web := make(chan struct{})
	s.getLink = func(ctx context.Context, _ string) error {
		<-web
		return nil
	}
	defer func() {
		close(web)
		s.checking.runs.Wait()
	}()
	s.Previewing(true, 1)
	if _, err := s.Preview(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Queue("s35"); err != nil {
		t.Fatal(err)
	}
	if _, previews := w.heard(); len(previews) != 0 {
		t.Errorf("an act that left the email as it was told %d previews", len(previews))
	}
}

// The links of a story of the user's own are asked for once its note is
// left, never while one is still typed there, whatever is read meanwhile:
// half an address is another site's. Review of #555.
func TestALinkIsNotAskedForWhileItIsTyped(t *testing.T) {
	s := busyToday(t, 0)
	s.tell = &toldWindow{}
	var mu sync.Mutex
	var asked []string
	s.getLink = func(_ context.Context, link string) error {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, link)
		return nil
	}
	id, err := s.AddStory(review.GroupBrief)
	if err != nil {
		t.Fatal(err)
	}
	note := s.shown()
	for _, text := range []string{"See https://exa", "See https://example.co", "See https://example.com/page"} {
		if err := s.Note(note, id, text); err != nil {
			t.Fatal(err)
		}
		if st, err := s.Story(id); err != nil || len(st.Items) != 1 {
			t.Fatalf("%q: its sources are %+v, err %v, want the link", text, st.Items, err)
		}
		if _, err := s.Preview(); err != nil {
			t.Fatal(err)
		}
		s.checking.runs.Wait()
	}
	if len(asked) != 0 {
		t.Errorf("asked for %q while the note was typed into", asked)
	}
	if _, err := s.NoteDone(note, id); err != nil {
		t.Fatal(err)
	}
	s.checking.runs.Wait()
	if !slices.Equal(asked, []string{"https://example.com/page"}) {
		t.Errorf("asked for %q once the note was left, want the whole link", asked)
	}
}

// Every Today and every preview made for the window counts one more than
// the last, whichever way it goes, told or answered, so the window keeps
// the newest. Review of #302.
func TestWhatTheWindowGetsCountsOn(t *testing.T) {
	s := busyToday(t, 12)
	w := &toldWindow{}
	s.tell = w
	s.Previewing(true, 1)
	read, err := s.Preview()
	if err != nil {
		t.Fatal(err)
	}
	s.checking.runs.Wait()
	w.heard()
	answer, err := s.Move("s1", -1)
	if err != nil {
		t.Fatal(err)
	}
	s.checking.runs.Wait()
	s.storiesChanged()
	s.checking.runs.Wait()
	today, previews := w.heard()
	if len(today) != 1 || today[0].Made <= answer.Made || answer.Made == 0 {
		t.Errorf("the answer counted %d, Today told after it %+v", answer.Made, len(today))
	}
	if len(previews) == 0 || previews[0].Made <= read.Made || read.Made == 0 {
		t.Errorf("the read counted %d, the previews told after it %d", read.Made, len(previews))
	}
}

// BenchmarkAnActsAnswer times what a press on Today waits on, the act
// and its answer, on a busy day, with Preview closed and open. What the
// window is told meanwhile is encoded as Wails encodes it.
func BenchmarkAnActsAnswer(bm *testing.B) {
	for _, open := range []bool{false, true} {
		name := "Preview closed"
		if open {
			name = "Preview open"
		}
		bm.Run(name, func(bm *testing.B) {
			s := busyToday(bm, 343)
			s.tell = emitterFunc(func(_ string, data ...any) bool {
				_, _ = json.Marshal(data[0])
				return true
			})
			if open {
				s.Previewing(true, 1)
				if _, err := s.Preview(); err != nil {
					bm.Fatal(err)
				}
				s.checking.runs.Wait()
			}
			acts := 0
			for bm.Loop() {
				if _, err := s.Queue("s40"); err != nil {
					bm.Fatal(err)
				}
				if _, err := s.Reject("s40"); err != nil {
					bm.Fatal(err)
				}
				acts += 2
			}
			s.checking.runs.Wait()
			bm.ReportMetric(float64(bm.Elapsed().Nanoseconds())/float64(acts), "ns/act")
		})
	}
}
