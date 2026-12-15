package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Research on a story in Rejected takes it into the brief the moment it
// is pressed, reads what an earlier brief told of it and the pages its
// items link to, keeps what it found on
// the story and drafts it from that, one act in the log, which Z takes
// back like a redraft while what research found stays.
func TestResearchKeepsWhatItFoundAndDraftsFromIt(t *testing.T) {
	s, idle, _ := todayWith(t)
	// A brief that went out before told of the rollup's fees already.
	sent, err := s.store.data.NewBrief(time.Now().Add(-72*time.Hour), time.Now().Add(-96*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(sent.ID, func(b *istore.Brief) error {
		b.Stories = []istore.Story{{ID: "fees", Headline: "Rollup cuts fees", Drafts: []istore.Draft{{Headline: "Rollup cuts fees again", Blurb: "The rollup cuts fees for its users once more."}}}}
		b.Order = []string{"fees"}
		b.Step = istore.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	collected(t, s, idle)
	before, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	if len(before.LeftOut) == 0 {
		t.Fatalf("nothing in Rejected: %+v", before)
	}
	out := before.LeftOut[0].ID
	// The story's item links to one page, which states one fact.
	if err := s.store.data.UpdateOpen(before.Brief, func(b *istore.Brief) error {
		for i := range b.Items {
			b.Items[i].Links = []string{"https://github.com/example/rollup/pull/7"}
		}
		// The rollup's story is also told by a dashboard's numbers.
		b.Items = append(b.Items, istore.Item{ID: "data:fees", Kind: "finding", Author: "The rollup's fees", URL: "https://growthepie.com/chains/rollup",
			Title: "The rollup's fees fall", Series: &istore.Series{Unit: "usd", First: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Values: []float64{9, 9, 9, 9, 9, 9, 9, 9, 9, 3}}})
		for i := range b.Stories {
			if b.Stories[i].ID == out {
				b.Stories[i].Items = append(b.Stories[i].Items, "data:fees")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var read []string
	s.pages = func(_ context.Context, link string) (istore.Linked, error) {
		mu.Lock()
		read = append(read, link)
		mu.Unlock()
		if link != "https://github.com/example/rollup/pull/7" {
			return istore.Linked{}, errors.New("not found")
		}
		return istore.Linked{Title: "Lower the fee floor", Text: "This change lowers the fee floor of the rollup to a tenth of what it was."}, nil
	}
	var researched string
	var readEarlier, readNumbers bool
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		switch {
		case strings.Contains(a.Schema, `"quote"`):
			mu.Lock()
			if strings.Contains(a.User, "Page: brief:"+sent.ID+"/fees") {
				readEarlier = true
			}
			if strings.Contains(a.User, "That is 67 % lower than a week before") {
				readNumbers = true
			}
			mu.Unlock()
			if strings.Contains(a.User, "fee floor") {
				return `{"facts":[{"says":"The fee floor falls to a tenth","quote":"lowers the fee floor of the rollup to a tenth","answers":[1]}],"links":[],"note":"the change itself"}`, nil
			}
			return `{"facts":[],"links":[],"note":"nothing"}`, nil
		case strings.Contains(a.Schema, `"background"`):
			return `{"core":"A rollup cuts its fees","background":"","facts":[{"id":1,"says":"The fee floor falls to a tenth"}],"same":[],"sides":[]}`, nil
		case strings.Contains(a.Schema, `"answered"`):
			return `{"answered":[],"leads":[],"own":[]}`, nil
		case strings.Contains(a.Schema, `"drafts"`):
			mu.Lock()
			researched = a.User
			mu.Unlock()
		}
		return standInModel(ctx, a)
	}
	now, err := s.Research(out)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(now.InBrief, func(r review.Row) bool { return r.ID == out }) {
		t.Errorf("after Research the story is not in the brief: %+v", now)
	}
	if !slices.Contains(read, "https://github.com/example/rollup/pull/7") {
		t.Errorf("research read %v, not the page the item links to", read)
	}
	b, err := s.store.data.Brief(before.Brief)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == out })
	res := b.Stories[i].Research
	if res == nil || res.Runs != 1 || len(res.Facts) != 1 || res.Facts[0].Page != "https://github.com/example/rollup/pull/7" {
		t.Fatalf("the story keeps %+v, want the one fact with its page", res)
	}
	mu.Lock()
	if !readEarlier {
		t.Error("research did not read what the earlier brief told of the rollup")
	}
	if !readNumbers {
		t.Error("research did not read what the dashboard's series says, worked out in Go")
	}
	if !strings.Contains(researched, "fee floor falls to a tenth") {
		t.Errorf("the drafts were asked from %q, not from the research file", researched)
	}
	mu.Unlock()
	logged, err := s.store.data.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	var acts []string
	for _, d := range logged {
		if d.Story == out {
			acts = append(acts, d.Act)
		}
	}
	// The drafts from research are an act of their own, so Undo reaches
	// them even as the story's first drafts.
	if !slices.Equal(acts, []string{istore.ActPullIn, istore.ActResearch, istore.ActRedraft}) {
		t.Errorf("logged %v, want a pull in, the research and its drafts", acts)
	}
	if st, err := s.Story(out); err != nil || len(st.Cards) == 0 {
		t.Fatalf("after Research the story has %d cards, %v", len(st.Cards), err)
	}
	found := func() *istore.Research {
		t.Helper()
		b, err := s.store.data.Brief(before.Brief)
		if err != nil {
			t.Fatal(err)
		}
		return b.Stories[i].Found()
	}
	// Undo takes back the drafts and sets what research found aside, so
	// the next Draft writes from the items. Redo brings it back.
	if _, err = s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	if found() != nil {
		t.Error("Undo after Research left what research found steering Draft")
	}
	if _, err = s.RedoAct(); err != nil {
		t.Fatal(err)
	}
	if found() == nil {
		t.Fatal("Redo did not bring back what research found")
	}
	// Undo again passes over the research line and takes back the pull in.
	if _, err = s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	if now, err = s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(now.LeftOut, func(r review.Row) bool { return r.ID == out }) {
		t.Error("Undo did not take the story back to Rejected")
	}
}
