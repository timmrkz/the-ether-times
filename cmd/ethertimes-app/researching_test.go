package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ethertimes/engine"
	"ethertimes/engine/reader"
	"ethertimes/engine/runlog"
	"ethertimes/internal/collect"
	"ethertimes/internal/discover"
	"ethertimes/internal/memory"
	"ethertimes/internal/research"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Research on a story in Rejected leaves it there, marked worked on the
// moment it is pressed, reads what an earlier brief told of it and the
// pages its items link to, keeps what it found on the story and drafts
// it from that, one act in the log, which Z takes back with its drafts,
// setting what research found aside, and Redo brings both back.
func TestResearchKeepsWhatItFoundAndDraftsFromIt(t *testing.T) {
	s, idle, _ := todayWith(t)
	// A brief that went out before told of the rollup's fees already.
	sent, err := s.store.data.NewBrief(testNow.Add(-72*time.Hour), testNow.Add(-96*time.Hour))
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
		case strings.Contains(a.Schema, `"line"`):
			mu.Lock()
			if strings.Contains(a.User, "Page: brief:"+sent.ID+"/fees") {
				readEarlier = true
			}
			if strings.Contains(a.User, "That is 67 % lower than a week before") {
				readNumbers = true
			}
			mu.Unlock()
			if strings.Contains(a.User, "fee floor") {
				return `{"facts":[{"line":1,"answers":[1]}],"links":[],"note":"the change itself"}`, nil
			}
			return `{"facts":[],"links":[],"note":"nothing"}`, nil
		case strings.Contains(a.Schema, `"maker"`):
			return `{"maker":""}`, nil
		case strings.Contains(a.Schema, `"open"`):
			return `{"open":[],"own":[]}`, nil
		case strings.Contains(a.Schema, `"drafts"`):
			mu.Lock()
			researched = a.User
			mu.Unlock()
		}
		return standInModel(ctx, a)
	}
	// The window hears how far the research has come, forward only, to
	// the full rule as its drafts are shown.
	var steps []float64
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if len(data) == 0 {
			return true
		}
		if r, ok := data[0].(Researching); ok && name == string(researchEvent) && r.Story == out && !r.Done {
			steps = append(steps, r.Fraction)
		}
		return true
	})
	now, err := s.Research(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) < 3 || steps[0] != 0 || steps[len(steps)-1] != 1 || !slices.IsSorted(steps) {
		t.Errorf("the window heard the research at %v, want 0 rising to 1", steps)
	}
	// Research leaves the story in Rejected, as Tim chose on 19
	// December 2026.
	if !slices.ContainsFunc(now.LeftOut, func(r review.Row) bool { return r.ID == out }) {
		t.Errorf("after Research the story is not in Rejected: %+v", now)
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
	if !strings.Contains(researched, "lowers the fee floor of the rollup to a tenth") {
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
	if !slices.Equal(acts, []string{istore.ActWork, istore.ActResearch, istore.ActRedraft}) {
		t.Errorf("logged %v, want the press, the research and its drafts", acts)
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
	// the next Write drafts from the items. Redo brings it back.
	if _, err = s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	if found() != nil {
		t.Error("Undo after Research left what research found steering Write")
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

// Research runs one story at a time: a second pressed while the first
// reads waits its turn, and asks nothing of the model or the web until
// the first is done, so the first ends as soon as it would alone.
func TestResearchRunsOneStoryAtATime(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	now, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	if len(now.LeftOut) == 0 {
		t.Fatal("nothing in Rejected")
	}
	// A second story in Rejected, like the first, of an item of its own.
	first, second := now.LeftOut[0].ID, "second"
	if err := s.store.data.UpdateOpen(now.Brief, func(b *istore.Brief) error {
		i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == first })
		j := slices.IndexFunc(b.Items, func(it istore.Item) bool { return it.ID == b.Stories[i].Items[0] })
		item := b.Items[j]
		item.ID, item.URL = "second-item", item.URL+"-second"
		b.Items = append(b.Items, item)
		other := b.Stories[i]
		other.ID, other.Items = second, []string{item.ID}
		b.Stories = append(b.Stories, other)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var order []string
	reading, hold := make(chan struct{}), make(chan struct{})
	var once sync.Once
	s.pages = func(context.Context, string) (istore.Linked, error) {
		once.Do(func() {
			close(reading)
			<-hold
		})
		return istore.Linked{}, errors.New("not found")
	}
	s.tell = emitterFunc(func(name string, data ...any) bool {
		// Each step of the run and each page kept is told too, see
		// liveRun, and left out here.
		if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) && !r.Done && ((r.Fraction == 0 && r.Step == "") || (r.Fraction == 1 && r.Step == stepDrafting)) {
			mu.Lock()
			order = append(order, fmt.Sprintf("%s %.0f", r.Story, r.Fraction))
			mu.Unlock()
		}
		// The one waiting is told it is next in line.
		if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) && r.Fraction < 0 {
			mu.Lock()
			order = append(order, fmt.Sprintf("%s waits %d", r.Story, r.Place))
			mu.Unlock()
		}
		return true
	})
	waits := make(chan struct{})
	s.researchTurn.waits = func() { close(waits) }
	done := make(chan error, 2)
	go func() { _, err := s.Research(first); done <- err }()
	<-reading
	go func() { _, err := s.Research(second); done <- err }()
	<-waits
	close(hold)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	want := []string{first + " 0", second + " waits 1", first + " 1", second + " 0", second + " 1"}
	if !slices.Equal(order, want) {
		t.Errorf("the research ran in the order %v, want %v", order, want)
	}
}

// A story taken into the brief is researched and then drafted from what
// research found, as Research does, as Tim asked on 15 December 2026.
// The window hears it from its start to its end on the story, and no
// collection runs for it, so Sources shows nothing, issue #116. Another
// act researches it no second time.
func TestAStoryTakenInIsResearchedThenDrafted(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	now, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	devnet := now.LeftOut[0].ID
	var mu sync.Mutex
	var heard []Researching
	var collected bool
	var researchAsks int
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) {
			mu.Lock()
			heard = append(heard, r)
			mu.Unlock()
		}
		return true
	})
	inner := s.collecting.told
	s.collecting.told = func(c Collecting) {
		mu.Lock()
		collected = true
		mu.Unlock()
		inner(c)
	}
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"line"`) {
			mu.Lock()
			researchAsks++
			mu.Unlock()
			return `{"facts":[],"links":[],"note":"nothing new"}`, nil
		}
		return standInModel(ctx, a)
	}
	if _, err := s.TakeIn(devnet); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	b, err := s.store.data.Brief(now.Brief)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == devnet })
	if b.Stories[i].Found() == nil {
		t.Error("the story taken in keeps nothing research found")
	}
	// Its research and drafts place it as a press would, with no act,
	// see review.Began and review.Ended.
	if st := b.Stories[i]; st.Began == 0 || st.Landed <= st.Began {
		t.Errorf("the story researched by itself began at %d and landed at %d, want both, landing last", st.Began, st.Landed)
	}
	if st, err := s.Story(devnet); err != nil || len(st.Cards) == 0 {
		t.Errorf("the story taken in has %d cards, %v", len(st.Cards), err)
	}
	mu.Lock()
	if researchAsks == 0 {
		t.Error("the story taken in was never researched")
	}
	if len(heard) < 2 || heard[0].Fraction != 0 || !heard[len(heard)-1].Done || heard[len(heard)-1].Error != "" {
		t.Errorf("the window heard %+v, want 0 first and a done without error last", heard)
	}
	// The drafts after the research are told as its last step, from
	// where the research left the rule to full, with when they began.
	drafts := slices.IndexFunc(heard, func(r Researching) bool { return r.Drafting })
	if drafts < 0 || heard[drafts].Fraction != researchShare || heard[drafts].Step != stepDrafting || heard[drafts].Since.IsZero() || !heard[len(heard)-2].Drafting || heard[len(heard)-2].Fraction != 1 {
		t.Errorf("the window heard %+v, want drafting from %v to 1 before the end", heard, researchShare)
	}
	for _, r := range heard[:max(drafts, 0)] {
		if r.Drafting {
			t.Errorf("the research was told as drafting before its drafts: %+v", heard)
		}
	}
	// Each page is told as it is read and once it is kept, the run's
	// pages the newest first, so the pane shows the run as it goes.
	reads := slices.IndexFunc(heard, func(r Researching) bool {
		return r.Step == research.StepReading && r.Reading != "" && !r.Since.IsZero()
	})
	kept := slices.IndexFunc(heard, func(r Researching) bool { return r.Run != nil && len(r.Run.Pages) > 0 })
	if reads < 0 || kept < reads || heard[kept].Run.N != 1 || heard[kept].Run.Start.IsZero() || heard[kept].Run.Pages[0].Link != heard[reads].Reading {
		t.Errorf("the window heard %+v, want the page read told, then kept on run 1", heard)
	}
	// The model's work after the pages is told too, so the line never
	// stands still while the model works.
	if !slices.ContainsFunc(heard, func(r Researching) bool { return r.Step == research.StepPlanning }) {
		t.Errorf("the window heard %+v, want the next pages planned told", heard)
	}
	if collected {
		t.Error("taking a story in ran a collection, which Sources shows")
	}
	asks := researchAsks
	mu.Unlock()
	// Its drafts are no act, so Undo (⌘Z) still takes back what Tim did.
	logged, err := s.store.data.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range logged {
		if d.Story == devnet && d.Act == istore.ActRedraft {
			t.Error("the drafts of a story taken in were logged as an act")
		}
	}
	// Another act researches the story no second time.
	if _, err := s.Queue(now.LeftOut[1].ID); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	mu.Lock()
	defer mu.Unlock()
	if researchAsks != asks {
		t.Errorf("another act researched the story again, %d asks after %d", researchAsks, asks)
	}
}

// A story whose post holds no words, and of which research finds nothing,
// gets no drafts, and neither does a number research finds nobody behind: its
// pane says why, no
// toast comes, and it no longer counts as worked on. The model made up four
// drafts of a story of a link alone, report of 24 December 2026.
func TestAStoryWithNothingToTellGetsNoDrafts(t *testing.T) {
	for _, c := range []struct {
		name, step string
		change     func(b *istore.Brief)
	}{
		{"no words", istore.StepWords, func(b *istore.Brief) {
			for i := range b.Items {
				b.Items[i].Title, b.Items[i].Text = "", "https://t.co/x"
			}
		}},
		{"a number nobody moved", istore.StepStory, func(b *istore.Brief) {
			for i := range b.Items {
				b.Items[i].Kind = "finding"
			}
			for i := range b.Stories {
				b.Stories[i].Research = &istore.Research{Nobody: "Many small ones did.", Core: b.Stories[i].Headline}
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) { nothingToTell(t, c.step, c.change) })
	}
}

func nothingToTell(t *testing.T, step string, change func(b *istore.Brief)) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	now := mustToday(t, s)
	bare := now.LeftOut[0].ID
	if err := s.store.data.UpdateOpen(now.Brief, func(b *istore.Brief) error {
		change(b)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var drafts int
	var failed []string
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if r, ok := firstOf[Researching](data); ok && r.Error != "" {
			mu.Lock()
			failed = append(failed, r.Error)
			mu.Unlock()
		}
		return true
	})
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		switch {
		case strings.Contains(a.Schema, `"line"`):
			return `{"facts":[],"links":[],"note":"nothing new"}`, nil
		case strings.Contains(a.Schema, `"drafts"`):
			mu.Lock()
			drafts++
			mu.Unlock()
		}
		return standInModel(ctx, a)
	}
	if _, err := s.TakeIn(bare); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	mu.Lock()
	if drafts != 0 || len(failed) != 0 {
		t.Errorf("%d asks for drafts and the toasts %q, want none of either", drafts, failed)
	}
	mu.Unlock()
	st, err := s.Story(bare)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Cards) != 0 || st.Research == nil || len(st.Research.Runs) != 1 || len(st.Research.Runs[0].Steps) == 0 || st.Research.Runs[0].Steps[0].What != step {
		t.Errorf("the pane shows %d cards and the research %+v, want none, and why", len(st.Cards), st.Research)
	}
	b, err := s.store.data.Brief(now.Brief)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(b.Stories, func(x istore.Story) bool { return x.ID == bare }); b.Stories[i].Began != 0 {
		t.Errorf("the story still counts as worked on, begun at %d", b.Stories[i].Began)
	}
}

// The research of a story taken in ends at once when Undo takes back
// its taking in while it runs, and drafts nothing on it. Taken in
// again, the story is researched again. Before, the research ran on for
// minutes on the one model, every other story waiting behind it, drafted
// the story Tim threw out, and a story taken in again got no research.
func TestResearchOfAStoryTakenBackOutEnds(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	rollup := mustToday(t, s).LeftOut[1].ID
	var mu sync.Mutex
	var heard []Researching
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) {
			mu.Lock()
			heard = append(heard, r)
			mu.Unlock()
		}
		return true
	})
	// The first research holds the model until it is ended, as a run
	// of minutes on Tim's Mac does.
	asks, first := 0, make(chan struct{})
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"line"`) {
			mu.Lock()
			asks++
			n := asks
			mu.Unlock()
			if n == 1 {
				close(first)
				<-ctx.Done()
				return "", context.Cause(ctx)
			}
			return `{"facts":[],"links":[],"note":"nothing new"}`, nil
		}
		return standInModel(ctx, a)
	}
	if _, err := s.TakeIn(rollup); err != nil {
		t.Fatal(err)
	}
	<-first
	if _, err := s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	if st, err := s.Story(rollup); err != nil || len(st.Cards) != 0 {
		t.Fatalf("the story taken back out got %d cards, %v", len(st.Cards), err)
	}
	mu.Lock()
	for _, r := range heard {
		if r.Error != "" {
			t.Errorf("the research that ended as its story left said %q", r.Error)
		}
	}
	mu.Unlock()
	if _, err := s.TakeIn(rollup); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	mu.Lock()
	again := asks
	mu.Unlock()
	if again < 2 {
		t.Errorf("the story taken in again was not researched, %d asks", again)
	}
	if st, err := s.Story(rollup); err != nil || len(st.Cards) == 0 {
		t.Errorf("the story taken in again has %d cards, %v", len(st.Cards), err)
	}
}

// A story taken back out and in again at once, while its ended research
// still winds down, is researched again: work that was ended counts as
// none.
func TestAStoryTakenOutAndInAgainAtOnceIsResearched(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	rollup := mustToday(t, s).LeftOut[1].ID
	var mu sync.Mutex
	asks, first, unwind := 0, make(chan struct{}), make(chan struct{})
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"line"`) {
			mu.Lock()
			asks++
			n := asks
			mu.Unlock()
			if n == 1 {
				close(first)
				<-ctx.Done()
				<-unwind
				return "", context.Cause(ctx)
			}
			return `{"facts":[],"links":[],"note":"nothing new"}`, nil
		}
		return standInModel(ctx, a)
	}
	if _, err := s.TakeIn(rollup); err != nil {
		t.Fatal(err)
	}
	<-first
	if _, err := s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TakeIn(rollup); err != nil {
		t.Fatal(err)
	}
	close(unwind)
	s.researchRuns.Wait()
	mu.Lock()
	again := asks
	mu.Unlock()
	if again < 2 {
		t.Errorf("the story taken in again at once was not researched, %d asks", again)
	}
	if st, err := s.Story(rollup); err != nil || len(st.Cards) == 0 {
		t.Errorf("the story taken in again at once has %d cards, %v", len(st.Cards), err)
	}
}

// The research of a story taken in runs on to its drafts when the story
// moves on, to Queued or to Rejected, while it runs, as Tim asked on 18
// December 2026: a research nearly done had ended as he queued its story
// for the next day. Taken out and in again, it is researched once. Z of
// an act that did not start the research leaves it running too, issue
// 495: any Z at all had ended it once its story was out of the brief.
func TestResearchRunsOnWhenItsStoryMoves(t *testing.T) {
	moves := map[string]func(s *EtherTimes, id string) (review.Today, error){
		"queue":  (*EtherTimes).Queue,
		"reject": (*EtherTimes).Reject,
		"out and in again": func(s *EtherTimes, id string) (review.Today, error) {
			if _, err := s.Queue(id); err != nil {
				return review.Today{}, err
			}
			return s.TakeIn(id)
		},
		"queue, and another story queued and taken back": func(s *EtherTimes, id string) (review.Today, error) {
			t, err := s.Queue(id)
			if err != nil {
				return t, err
			}
			i := slices.IndexFunc(t.LeftOut, func(r review.Row) bool { return r.ID != id })
			if i < 0 {
				return t, errors.New("there is no other story to queue")
			}
			if t, err = s.Queue(t.LeftOut[i].ID); err != nil || len(t.Queued) != 2 {
				return t, fmt.Errorf("Queued holds %d stories, want 2, %v", len(t.Queued), err)
			}
			if t, err = s.UndoAct(); err == nil && len(t.Queued) != 1 {
				err = fmt.Errorf("Z left %d stories in Queued, want 1", len(t.Queued))
			}
			return t, err
		},
		"out and in again, and that taken back": func(s *EtherTimes, id string) (review.Today, error) {
			if _, err := s.Queue(id); err != nil {
				return review.Today{}, err
			}
			if _, err := s.TakeIn(id); err != nil {
				return review.Today{}, err
			}
			t, err := s.UndoAct()
			if err == nil && len(t.Queued) != 1 {
				err = fmt.Errorf("Z left %d stories in Queued, want 1", len(t.Queued))
			}
			return t, err
		},
	}
	for name, move := range moves {
		t.Run(name, func(t *testing.T) {
			s, idle, _ := todayWith(t)
			s.Collect()
			ended(t, s, idle)
			rollup := mustToday(t, s).LeftOut[1].ID
			var mu sync.Mutex
			var heard []Researching
			s.tell = emitterFunc(func(name string, data ...any) bool {
				if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) {
					mu.Lock()
					heard = append(heard, r)
					mu.Unlock()
				}
				return true
			})
			// The first ask of the research holds until the story has
			// moved, as a run of minutes on Tim's Mac does. A research
			// ended meanwhile hears it at once.
			asks, first, moved := 0, make(chan struct{}), make(chan struct{})
			s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
				if strings.Contains(a.Schema, `"line"`) {
					mu.Lock()
					asks++
					n := asks
					mu.Unlock()
					if n == 1 {
						close(first)
						select {
						case <-moved:
						case <-ctx.Done():
							return "", context.Cause(ctx)
						}
					}
					return `{"facts":[],"links":[],"note":"nothing new"}`, nil
				}
				return standInModel(ctx, a)
			}
			if _, err := s.TakeIn(rollup); err != nil {
				t.Fatal(err)
			}
			<-first
			if _, err := move(s, rollup); err != nil {
				t.Fatal(err)
			}
			close(moved)
			s.researchRuns.Wait()
			if st, err := s.Story(rollup); err != nil || len(st.Cards) == 0 {
				t.Errorf("the story moved while it was researched got %d cards, %v", len(st.Cards), err)
			}
			if st, _, err := s.storyOf(mustToday(t, s).Brief, rollup); err != nil || st.Research == nil {
				t.Errorf("what the research found was not kept on the story moved, %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			for _, r := range heard {
				if r.Error != "" {
					t.Errorf("the research of the story moved said %q", r.Error)
				}
			}
			if !slices.ContainsFunc(heard, func(r Researching) bool { return r.Story == rollup && r.Drafting }) {
				t.Error("the research of the story moved never came to its drafts")
			}
			if slices.ContainsFunc(heard, func(r Researching) bool { return r.Run != nil && r.Run.N > 1 }) {
				t.Error("the story moved was researched a second time")
			}
		})
	}
}

// The research of a story queued while it runs lands on that story
// whatever becomes of its brief meanwhile, issue 494: it went out and
// what the research found was thrown away, with a toast that the brief
// has already been sent. Here the brief goes out, is going out now, and
// is followed by the next one, which holds the queued story from then on.
// Tim may take the story into that brief, and it is not researched again.
func TestResearchOfAQueuedStoryLandsWhateverItsBriefDoes(t *testing.T) {
	goOut := func(t *testing.T, s *EtherTimes, brief string) {
		if err := s.store.data.UpdateBrief(brief, func(b *istore.Brief) error {
			b.Step = istore.StepSent
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	open := func(t *testing.T, s *EtherTimes) {
		if _, opened, err := s.store.data.BriefToCollect(testNow.AddDate(0, 0, 1)); err != nil || !opened {
			t.Fatalf("the next brief opened %v, %v", opened, err)
		}
	}
	for _, c := range []struct {
		name string
		then func(t *testing.T, s *EtherTimes, brief, id string)
		next bool
	}{
		{name: "it went out", then: func(t *testing.T, s *EtherTimes, brief, _ string) { goOut(t, s, brief) }},
		{name: "it is going out now", then: func(t *testing.T, s *EtherTimes, brief, _ string) {
			release, err := s.store.data.Hold(brief)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(release)
		}},
		{name: "it went out and the next began", next: true, then: func(t *testing.T, s *EtherTimes, brief, _ string) {
			goOut(t, s, brief)
			open(t, s)
		}},
		{name: "its day passed and the next began", next: true, then: func(t *testing.T, s *EtherTimes, _, _ string) { open(t, s) }},
		{name: "taken into the next", next: true, then: func(t *testing.T, s *EtherTimes, brief, id string) {
			goOut(t, s, brief)
			open(t, s)
			if now := mustToday(t, s); len(now.Queued) != 1 || now.Brief == brief {
				t.Fatalf("Today shows %s with %d stories in Queued, want the next brief with one", now.Brief, len(now.Queued))
			}
			if _, err := s.TakeIn(id); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		for _, pressed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, pressed %v", c.name, pressed), func(t *testing.T) {
				s, idle, _ := todayWith(t)
				s.Collect()
				ended(t, s, idle)
				now := mustToday(t, s)
				id := now.LeftOut[1].ID
				// Its item links to a page, which the research reads.
				if err := s.store.data.UpdateOpen(now.Brief, func(b *istore.Brief) error {
					for i := range b.Items {
						b.Items[i].Links = []string{"https://github.com/example/rollup/pull/7"}
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				s.pages = func(context.Context, string) (istore.Linked, error) {
					return istore.Linked{Title: "Lower the fee floor", Text: "This change lowers the fee floor of the rollup."}, nil
				}
				var mu sync.Mutex
				var heard []Researching
				var drafted string
				s.tell = emitterFunc(func(name string, data ...any) bool {
					if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) {
						mu.Lock()
						heard = append(heard, r)
						mu.Unlock()
					}
					return true
				})
				// The first ask of the research holds until its brief is
				// where the case takes it, as a run of minutes does.
				var once sync.Once
				first, moved := make(chan struct{}), make(chan struct{})
				s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
					if strings.Contains(a.Schema, `"line"`) {
						once.Do(func() { close(first) })
						select {
						case <-moved:
						case <-ctx.Done():
							return "", context.Cause(ctx)
						}
						return `{"facts":[],"links":[],"note":"nothing new"}`, nil
					}
					if strings.Contains(a.Schema, `"drafts"`) {
						mu.Lock()
						drafted = a.System + a.User
						mu.Unlock()
					}
					return standInModel(ctx, a)
				}
				done := make(chan error, 1)
				if pressed {
					if _, err := s.Queue(id); err != nil {
						t.Fatal(err)
					}
					go func() { _, err := s.Research(id); done <- err }()
					<-first
				} else {
					if _, err := s.TakeIn(id); err != nil {
						t.Fatal(err)
					}
					<-first
					if _, err := s.Queue(id); err != nil {
						t.Fatal(err)
					}
					done <- nil
				}
				c.then(t, s, now.Brief, id)
				holds := s.store.data.Home(now.Brief, id)
				if got := holds != now.Brief; got != c.next {
					t.Fatalf("the story went on to the next brief: %v, want %v", got, c.next)
				}
				if !s.redrafts.has(holds, id) {
					t.Error("the brief that holds the story does not say its research runs")
				}
				// A note typed in the next brief is on the story the drafts
				// are written from.
				const note = "Say what the fee floor was before"
				if c.next {
					if err := s.Note(holds, id, note); err != nil {
						t.Fatal(err)
					}
				}
				close(moved)
				if err := <-done; err != nil {
					t.Errorf("Research answered %v", err)
				}
				s.researchRuns.Wait()

				st, _, err := s.storyOf(holds, id)
				if err != nil || st.Research == nil || len(st.Drafts) == 0 {
					t.Fatalf("the queued story has research %v and %d drafts, %v", st.Research != nil, len(st.Drafts), err)
				}
				if st.Landed == 0 || st.Began > st.Landed {
					t.Errorf("the story still counts as worked on, begun at %d and landed at %d", st.Began, st.Landed)
				}
				if ran := st.Research.Ran; len(ran) == 0 || ran[len(ran)-1].Drafted.IsZero() {
					t.Error("the run does not say when its drafts landed")
				}
				if pages, err := s.store.data.PagesBytes(holds); err != nil || len(pages) != 1 {
					t.Errorf("the brief that holds the story keeps the pages of %d stories, want its own, %v", len(pages), err)
				}
				mu.Lock()
				defer mu.Unlock()
				if c.next && !strings.Contains(drafted, note) {
					t.Error("the drafts were asked for without the note typed in the next brief")
				}
				for _, r := range heard {
					if r.Error != "" {
						t.Errorf("the window was told %q", r.Error)
					}
					if r.Run != nil && r.Run.N > 1 {
						t.Error("the story was researched a second time")
					}
				}
				if last := heard[len(heard)-1]; !last.Done || last.Brief != holds {
					t.Errorf("the window heard %+v last, want the end of the research on %s", last, holds)
				}
				if !pressed || !c.next {
					return
				}
				// The drafts are an act on the brief they landed in, so Z
				// there takes them back, and sets what research found aside.
				back, err := s.UndoAct()
				if err != nil || back.Brief != holds {
					t.Fatalf("Z on %s, want %s, %v", back.Brief, holds, err)
				}
				if st, _, err := s.storyOf(holds, id); err != nil || st.Found() != nil {
					t.Errorf("Z left what research found on the story, %v", err)
				}
			})
		}
	}
}

// Stop on a story carried into the next brief ends the research that
// began in the brief before, where Tim now finds the story.
func TestStopFindsTheResearchOfACarriedStory(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	id := mustToday(t, s).LeftOut[1].ID
	first := make(chan struct{})
	var once sync.Once
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		once.Do(func() { close(first) })
		<-ctx.Done()
		return "", context.Cause(ctx)
	}
	if _, err := s.Queue(id); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := s.Research(id); done <- err }()
	<-first
	if _, err := s.store.data.OpenBrief(testNow.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	mustToday(t, s)
	if err := s.StopStory(id); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Errorf("Research stopped answered %v, want Today as it is", err)
	}
	st, _, err := s.storyOf(mustToday(t, s).Brief, id)
	if err != nil || st.Began > st.Landed {
		t.Errorf("stopped, the story still counts as worked on, begun at %d and landed at %d, %v", st.Began, st.Landed, err)
	}
}

// A story researched takes no Done, with its order as it was, and does
// again once the research ended, as Tim asked on 23 December 2026.
func TestAStoryWorkedOnIsNotMarkedDone(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	id := mustToday(t, s).LeftOut[1].ID
	first := make(chan struct{})
	var once sync.Once
	s.askModel = func(ctx context.Context, _ stories.Ask) (string, error) {
		once.Do(func() { close(first) })
		<-ctx.Done()
		return "", context.Cause(ctx)
	}
	isDone := func(today review.Today, err error) bool {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(today.LeftOut, func(r review.Row) bool { return r.ID == id })
		return i >= 0 && today.LeftOut[i].Accepted
	}
	done := make(chan error, 1)
	go func() { _, err := s.Research(id); done <- err }()
	<-first
	if isDone(s.Accept(id)) {
		t.Error("the story was marked done while it is researched")
	}
	if err := s.StopStory(id); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !isDone(s.Accept(id)) {
		t.Error("the story takes no Done once its research ended")
	}
}

// Work on a story of Tim's own ends when he removes the story, since
// there is nothing left to write it to, quietly, with no toast.
func TestWorkOnAStoryRemovedEnds(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	id, err := s.AddStory(review.GroupQueued)
	if err != nil {
		t.Fatal(err)
	}
	brief := mustToday(t, s).Brief
	if err := s.Note(brief, id, "Lido votes on the dual governance timelock today."); err != nil {
		t.Fatal(err)
	}
	// Every ask holds until the story is removed, and only then looks
	// whether that ended the work. A select on both would pick either once
	// both are there, and miss the end now and then.
	asking, removed := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var ended atomic.Bool
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		once.Do(func() { close(asking) })
		<-removed
		if ctx.Err() != nil {
			ended.Store(true)
			return "", context.Cause(ctx)
		}
		return standInModel(ctx, a)
	}
	done := make(chan error, 1)
	go func() { _, err := s.Redraft(id, ""); done <- err }()
	<-asking
	if _, err := s.RemoveStory(id); err != nil {
		t.Fatal(err)
	}
	close(removed)
	if err := <-done; err != nil {
		t.Errorf("Write on a story removed failed with %v, want Today as it is", err)
	}
	if !ended.Load() {
		t.Error("Write went on writing a story that was removed")
	}
}

// The research of a story taken in that moves to Queued while it waits
// its turn runs when its turn comes, and drafts the story there.
func TestResearchWaitingItsTurnRunsWhenItsStoryIsQueued(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	rollup := mustToday(t, s).LeftOut[1].ID
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"line"`) {
			return `{"facts":[],"links":[],"note":"nothing new"}`, nil
		}
		return standInModel(ctx, a)
	}
	// A research that holds the turn, so the one taken in waits.
	hold, holding := make(chan struct{}), make(chan struct{})
	waits := make(chan struct{})
	s.researchTurn.waits = func() { close(waits) }
	go func() {
		unlock, _ := s.researchTurn.take(context.Background(), func(int) {})
		close(holding)
		<-hold
		unlock()
	}()
	<-holding
	if _, err := s.TakeIn(rollup); err != nil {
		t.Fatal(err)
	}
	<-waits
	if _, err := s.Queue(rollup); err != nil {
		t.Fatal(err)
	}
	close(hold)
	s.researchRuns.Wait()
	now := mustToday(t, s)
	if !slices.ContainsFunc(now.Queued, func(r review.Row) bool { return r.ID == rollup }) {
		t.Errorf("the story queued is not in Queued: %+v", now)
	}
	if st, err := s.Story(rollup); err != nil || len(st.Cards) == 0 {
		t.Errorf("the story queued while it waited its turn got %d cards, %v", len(st.Cards), err)
	}
}

// A story taken in whose taking in Undo takes back while it waits its
// turn is not researched, and the story after it gets its turn at once.
// Stories in the brief with no drafts as the app starts are no story an
// act took in, so the first act after a restart researches none of them.
func TestResearchIsOnlyForAStoryTakenInThatIsNotUndone(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	now, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	devnet, rollup := now.LeftOut[0].ID, now.LeftOut[1].ID
	var mu sync.Mutex
	researched := map[string]int{}
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"line"`) {
			mu.Lock()
			for _, h := range []string{"Devnet", "Rollup"} {
				if strings.Contains(a.User, h) {
					researched[h]++
				}
			}
			mu.Unlock()
			return `{"facts":[],"links":[],"note":"nothing new"}`, nil
		}
		return standInModel(ctx, a)
	}
	// A research that holds the turn, so the one taken in waits.
	hold, holding := make(chan struct{}), make(chan struct{})
	waits := make(chan struct{})
	s.researchTurn.waits = func() { close(waits) }
	go func() {
		unlock, _ := s.researchTurn.take(context.Background(), func(int) {})
		close(holding)
		<-hold
		unlock()
	}()
	<-holding
	if _, err := s.TakeIn(rollup); err != nil {
		t.Fatal(err)
	}
	<-waits
	if _, err := s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	close(hold)
	s.researchRuns.Wait()
	mu.Lock()
	if researched["Rollup"] != 0 {
		t.Errorf("the story taken back out was researched, %d asks", researched["Rollup"])
	}
	mu.Unlock()
	// The app starts again with the devnet in the brief and no drafts.
	if err := s.store.data.UpdateOpen(now.Brief, func(b *istore.Brief) error {
		b.Order = append(b.Order, devnet)
		for i := range b.Stories {
			if b.Stories[i].ID == devnet {
				b.Stories[i].State = istore.StateBrief
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if row := slices.IndexFunc(mustToday(t, s).InBrief, func(r review.Row) bool { return r.ID == devnet && r.ToDraft }); row < 0 {
		t.Fatalf("the devnet is not in the brief to draft: %+v", mustToday(t, s))
	}
	s.researchAsked = once{}
	s.researchAtStart()
	if _, err := s.Queue(rollup); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	mu.Lock()
	defer mu.Unlock()
	if researched["Devnet"] != 0 {
		t.Errorf("the first act after a restart researched a story it did not take in, %d asks", researched["Devnet"])
	}
}

// Acts on Today from several at once, while the research they start
// runs, leave every research ended and nothing raced.
func TestActsAtOnceWhileResearchRuns(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	now := mustToday(t, s)
	var wg sync.WaitGroup
	for _, row := range now.LeftOut {
		wg.Go(func() { _, _ = s.TakeIn(row.ID) })
		wg.Go(func() { _, _ = s.Queue(row.ID) })
		wg.Go(func() { _, _ = s.UndoAct() })
		wg.Go(func() { _, _ = s.Today() })
	}
	wg.Wait()
	s.researchRuns.Wait()
	if _, err := s.Today(); err != nil {
		t.Fatal(err)
	}
}

// mustToday is Today, or the test ends.
func mustToday(t *testing.T, s *EtherTimes) review.Today {
	t.Helper()
	td, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	return td
}

// firstOf is the first of data when it is a T.
func firstOf[T any](data []any) (T, bool) {
	var zero T
	if len(data) == 0 {
		return zero, false
	}
	v, ok := data[0].(T)
	return v, ok
}

// Write says how far it has come as the model answers, forward only and
// never full before its drafts land, as Tim asked on 15 December 2026,
// when Write only spun.
func TestDraftSaysHowFarItHasCome(t *testing.T) {
	for asks := 1; asks < 8; asks++ {
		if a, b := draftShare(asks), draftShare(asks+1); a <= 0 || b <= a || b >= 1 {
			t.Errorf("after %d and %d answers the rule is at %v and %v, want rising, under full", asks, asks+1, a, b)
		}
	}
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	out := mustToday(t, s).LeftOut[0].ID
	var mu sync.Mutex
	var steps []float64
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if d, ok := firstOf[Drafting](data); ok && name == string(draftingEvent) && d.Story == out {
			mu.Lock()
			steps = append(steps, d.Fraction)
			mu.Unlock()
		}
		return true
	})
	if _, err := s.Redraft(out, ""); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(steps) == 0 || !slices.IsSorted(steps) || steps[0] <= 0 || steps[len(steps)-1] >= 1 {
		t.Errorf("the window heard the drafting at %v, want rising from above 0, under full", steps)
	}
}

// A run alone notes two pages at once where the model chosen in Settings
// answers two asks: the first note is given only once the second is asked.
func TestResearchAloneNotesAsManyPagesAsTheModelAnswers(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.store.machine.UseMemory(32 << 30)
	if err := s.SaveSettings(map[string]json.RawMessage{"llmModel": json.RawMessage(`"/models/gemma-4-26B_q4_0-it.gguf"`)}); err != nil {
		t.Fatal(err)
	}
	collected(t, s, idle)
	before := mustToday(t, s)
	if err := s.store.data.UpdateOpen(before.Brief, func(b *istore.Brief) error {
		for i := range b.Items {
			b.Items[i].Links = []string{"https://github.com/example/rollup/pull/7", "https://github.com/example/rollup/pull/8"}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.pages = func(_ context.Context, link string) (istore.Linked, error) {
		return istore.Linked{Title: link, Text: "This change, " + link + ", lowers the fee floor of the rollup."}, nil
	}
	both := make(chan struct{})
	var notes atomic.Int32
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		switch {
		case strings.Contains(a.Schema, `"line"`):
			if notes.Add(1) == 2 {
				close(both)
			}
			<-both
			return `{"facts":[],"links":[],"note":"nothing"}`, nil
		case strings.Contains(a.Schema, `"maker"`):
			return `{"maker":""}`, nil
		case strings.Contains(a.Schema, `"open"`):
			return `{"open":[],"own":[]}`, nil
		}
		return standInModel(ctx, a)
	}
	if _, err := s.Research(before.LeftOut[0].ID); err != nil {
		t.Fatal(err)
	}
}

// Research with no reading model says so in the log, each of them, and whether the model
// is on its way.
//
// On the real disk: the app's log is a file.
func TestResearchWithNoReadingModelIsInTheLog(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	id := mustToday(t, s).LeftOut[0].ID
	// The research of what the Collect took in is over.
	s.researchRuns.Wait()
	_, read := testLog(t)
	arrives, over := make(chan struct{}), make(chan struct{})
	if err := s.downloads.start(kindReading, "reading", 1, func(context.Context, *runlog.Log) error {
		<-arrives
		return errors.New("the line went dead")
	}, func() { close(over) }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Research(id); err != nil {
		t.Fatal(err)
	}
	close(arrives)
	<-over
	if _, err := s.Research(id); err != nil {
		t.Fatal(err)
	}
	var coming []any
	for _, line := range read() {
		if strings.HasPrefix(fmt.Sprint(line["msg"]), "research goes on without the reading model") {
			coming = append(coming, line["downloading"])
		}
	}
	if !slices.Equal(coming, []any{true, false}) {
		t.Errorf("two researches say in the log that they go without it, downloading %v, want true, then false", coming)
	}
}

// Research's asks of the language model give way, and the asks of a
// Collect's judging and of a pressed Write go while research is held
// back, so the user never waits behind research, see
// engine.Machine.HoldBehind.
func TestOnlyResearchGivesWayToTheModel(t *testing.T) {
	s, idle, _ := todayWith(t)
	var held atomic.Int32
	hold := func() func() {
		held.Add(1)
		var once sync.Once
		return func() { once.Do(func() { held.Add(-1) }) }
	}
	s.holdBehind = hold
	s.collecting.ahead = hold
	// phase is what the test runs: the Collect, the research of a story
	// taken in, or a pressed Write.
	var phase atomic.Value
	type asked struct {
		phase        string
		behind, held bool
	}
	var mu sync.Mutex
	var asks []asked
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		mu.Lock()
		asks = append(asks, asked{phase.Load().(string), engine.IsBehind(ctx), held.Load() > 0})
		mu.Unlock()
		return standInModel(ctx, a)
	}
	phase.Store("collect")
	s.Collect()
	if end := ended(t, s, idle); end.Last == nil || end.Last.Error != "" {
		t.Fatalf("ended %+v", end.Last)
	}
	phase.Store("research")
	in := mustToday(t, s).LeftOut[0].ID
	if _, err := s.TakeIn(in); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	phase.Store("draft")
	if _, err := s.Redraft(in, ""); err != nil {
		t.Fatal(err)
	}
	if n := held.Load(); n != 0 {
		t.Errorf("%d holds are left once the work is done, want none", n)
	}
	mu.Lock()
	defer mu.Unlock()
	seen := map[string]int{}
	for _, a := range asks {
		seen[a.phase]++
		want := asked{a.phase, a.phase == "research", a.phase != "research"}
		if a != want {
			t.Errorf("an ask of the %s was %+v, want %+v", a.phase, a, want)
		}
	}
	for _, p := range []string{"collect", "research", "draft"} {
		if seen[p] == 0 {
			t.Errorf("the %s asked the model nothing, asks %+v", p, asks)
		}
	}
}

// Research searches the items of every brief the app keeps, each link
// as the newest brief kept it.
func TestResearchSearchesEveryBriefNewestFirst(t *testing.T) {
	s, _, _ := todayWith(t)
	for _, c := range []struct {
		ago   time.Duration
		title string
	}{{96 * time.Hour, "Quicknode takes Google's customers, old words"}, {48 * time.Hour, "Quicknode takes Google's customers"}} {
		b, err := s.store.data.NewBrief(testNow.Add(-c.ago), testNow.Add(-c.ago-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
			b.Items = []istore.Item{{ID: "q", URL: "https://nodes.example/quicknode", Title: c.title, Text: "Quicknode runs nodes."}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	_, a, _, err := s.shelf.For(s.store.data, s.current(), testNow)
	if err != nil {
		t.Fatal(err)
	}
	got := a.Search("Quicknode", 1, nil)
	if a.Len() != 1 || len(got) != 1 || got[0].Title != "Quicknode takes Google's customers" {
		t.Errorf("%d pages, found %+v, want the one link as the newer brief kept it", a.Len(), got)
	}
}

// Write pressed again and answered Stop ends the drafting at once, as
// Tim asked on 16 December 2026: the model's answer is not waited for,
// the press answers with Today and no error, so no toast says it failed,
// the story keeps the drafts it had, and no act starts it again by
// itself.
func TestStopEndsADraftAtOnce(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	out := mustToday(t, s).LeftOut[0].ID
	asked := make(chan struct{})
	var once sync.Once
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		once.Do(func() { close(asked) })
		<-ctx.Done()
		return "", ctx.Err()
	}
	type answer struct {
		t   review.Today
		err error
	}
	done := make(chan answer, 1)
	go func() {
		t, err := s.Redraft(out, "")
		done <- answer{t, err}
	}()
	<-asked
	if err := s.StopStory(out); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil {
		t.Fatalf("Write stopped by hand failed with %v, want Today as it is", got.err)
	}
	if got.t.Brief == "" {
		t.Error("Write stopped by hand answered no Today")
	}
	if s.redrafts.has(got.t.Brief, out) {
		t.Error("the story stopped is still drafted")
	}
	st, err := s.Story(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Cards) != 0 {
		t.Errorf("the story stopped has %d drafts, want none", len(st.Cards))
	}
	// Write took it into the brief, and the next act starts no research
	// of it by itself.
	if s.researchAsked.first(got.t.Brief + "/" + out) {
		t.Error("a story stopped by hand would be researched by the next act")
	}
}

// Write stopped while the model checks its drafts' facts keeps none of
// them either: the drafts written are thrown away, as the box says, not
// kept unchecked, as the review of PR 152 found.
func TestStopDuringTheFactCheckKeepsNoDrafts(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	out := mustToday(t, s).LeftOut[0].ID
	checking := make(chan struct{})
	var once sync.Once
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if a.Choices != nil {
			once.Do(func() { close(checking) })
			<-ctx.Done()
			return "", ctx.Err()
		}
		return standInModel(ctx, a)
	}
	done := make(chan error, 1)
	go func() { _, err := s.Redraft(out, ""); done <- err }()
	<-checking
	if err := s.StopStory(out); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Write stopped in its fact check failed with %v", err)
	}
	st, err := s.Story(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Cards) != 0 {
		t.Errorf("Write stopped in its fact check landed %d drafts, want none", len(st.Cards))
	}
}

// Research pressed again and answered Stop ends it at once, while it
// reads a page, and the window hears it ended, so its button rests.
func TestStopEndsResearchAtOnce(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	out := mustToday(t, s).LeftOut[0].ID
	reading := make(chan struct{})
	var once sync.Once
	s.pages = func(ctx context.Context, _ string) (istore.Linked, error) {
		once.Do(func() { close(reading) })
		<-ctx.Done()
		return istore.Linked{}, ctx.Err()
	}
	ended := make(chan struct{})
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) && r.Story == out && r.Done {
			if r.Error != "" {
				t.Errorf("the research stopped says %q", r.Error)
			}
			close(ended)
		}
		return true
	})
	done := make(chan error, 1)
	go func() { _, err := s.Research(out); done <- err }()
	<-reading
	if err := s.StopStory(out); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Research stopped by hand failed with %v, want Today as it is", err)
	}
	<-ended
}

// Research stopped in its second round keeps what the first round
// found on the story, so Research again goes on from there, as Tim
// asked on 16 December 2026: the work stops, what it found stays.
func TestStopKeepsWhatResearchFoundInItsFinishedRounds(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	before := mustToday(t, s)
	out := before.LeftOut[0].ID
	const first, next = "https://github.com/example/rollup/pull/7", "https://github.com/example/rollup/pull/8"
	if err := s.store.data.UpdateOpen(before.Brief, func(b *istore.Brief) error {
		for i := range b.Items {
			b.Items[i].Links = []string{first}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The first page states a fact and links to the next, which only a
	// second round reads, and which is held until the stop.
	reading := make(chan struct{})
	s.pages = func(ctx context.Context, link string) (istore.Linked, error) {
		switch link {
		case first:
			return istore.Linked{Title: "Lower the fee floor", Text: "This change lowers the fee floor of the rollup to a tenth of what it was.", Links: []string{next}}, nil
		case next:
			close(reading)
			<-ctx.Done()
			return istore.Linked{}, ctx.Err()
		}
		return istore.Linked{}, errors.New("not found")
	}
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		switch {
		case strings.Contains(a.Schema, `"line"`):
			if strings.Contains(a.User, "fee floor") {
				return `{"facts":[{"line":1,"answers":[1]}],"links":[{"n":1,"for":[2]}],"note":"the change itself"}`, nil
			}
			return `{"facts":[],"links":[],"note":"nothing"}`, nil
		case strings.Contains(a.Schema, `"maker"`):
			return `{"maker":""}`, nil
		case strings.Contains(a.Schema, `"open"`):
			return `{"open":[],"own":[]}`, nil
		}
		return standInModel(ctx, a)
	}
	done := make(chan error, 1)
	go func() { _, err := s.Research(out); done <- err }()
	<-reading
	if err := s.StopStory(out); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Research stopped by hand failed with %v", err)
	}
	b, err := s.store.data.Brief(before.Brief)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == out })
	res := b.Stories[i].Found()
	if res == nil || res.Turns != 1 || len(res.Facts) != 1 || res.Facts[0].Page != first {
		t.Fatalf("after the stop the story keeps %+v, want the first round's fact", res)
	}
	if !slices.ContainsFunc(res.Frontier, func(l istore.Lead) bool { return l.Link == next }) {
		t.Errorf("after the stop the page the second round was reading is no lead left: %+v", res.Frontier)
	}
}

// paged is a page long enough to write from that says fact.
func paged(link, fact string) istore.ResearchPage {
	return istore.ResearchPage{Link: link, Title: "A page", Text: strings.Repeat(fact+" ", 25)}
}

// besides gives the open brief items about something else, so that the
// embedding model has something to measure a story against.
func besides(t *testing.T, s *EtherTimes, brief string) {
	t.Helper()
	if err := s.store.data.UpdateOpen(brief, func(b *istore.Brief) error {
		for i := range 16 {
			b.Items = append(b.Items, istore.Item{ID: fmt.Sprintf("other%d", i), Title: "Prices fell"})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// besidePoints measures texts so that all are close to one another but those of the
// items besides and one that speaks of agents.
func besidePoints(texts []string) [][]float32 {
	points := make([][]float32, len(texts))
	for i, text := range texts {
		points[i] = []float32{0.7, 0.7, 0}
		if strings.Contains(text, "Prices fell") {
			points[i] = []float32{1, 0, 0}
		}
		if strings.Contains(text, "agents") {
			points[i] = []float32{0.7, 0, 0.7}
		}
	}
	return points
}

// Write on a story whose research was stopped before it picked the pages picks
// them first, and only once. A Write stopped meanwhile picks none and writes no
// drafts. Where the embedding model does not answer the drafts are written
// without them, and the next Write picks.
func TestWriteAfterAStoppedResearchPicksThePagesFirst(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	before := mustToday(t, s)
	out := before.LeftOut[0].ID
	besides(t, s, before.Brief)
	const fact, link = "The change lowers the fee floor to a tenth.", "https://a.example/1"
	left := istore.Research{Runs: 1, Turns: 1, Ran: []istore.Ran{{Start: s.store.data.Now()}}, Core: "A rollup cuts its fees",
		Facts: []istore.Fact{{ID: 1, Quote: fact, Page: link}}}
	if err := s.review.Researched(before.Brief, out, left, true, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.AddPages(before.Brief, out, []istore.ResearchPage{paged(link, fact)}); err != nil {
		t.Fatal(err)
	}
	// Each step of the test says how the embedding model takes the pages.
	const stops, fails, answers = "stops", "fails", "answers"
	var mu sync.Mutex
	does, picks := stops, 0
	s.embed = func(ctx context.Context, texts []string) ([][]float32, error) {
		if !slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, fact) && strings.Contains(text, "A page") }) {
			return besidePoints(texts), nil
		}
		mu.Lock()
		how := does
		picks++
		mu.Unlock()
		switch how {
		case stops:
			if err := s.StopStory(out); err != nil {
				t.Error(err)
			}
			<-ctx.Done()
			return nil, ctx.Err()
		case fails:
			return nil, errors.New("gone")
		}
		return besidePoints(texts), nil
	}
	// drafted says of each ask for drafts whether it held the page.
	var drafted []bool
	ask := s.askModel
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"drafts"`) {
			mu.Lock()
			drafted = append(drafted, strings.Contains(a.User, fact))
			mu.Unlock()
		}
		return ask(ctx, a)
	}
	for _, c := range []struct {
		does   string
		drafts bool
		picks  int
		picked bool
	}{
		{stops, false, 1, false},
		{fails, true, 1, false},
		{answers, true, 1, true},
		{answers, true, 0, true},
	} {
		mu.Lock()
		does, picks, drafted = c.does, 0, nil
		mu.Unlock()
		if _, err := s.Redraft(out, ""); err != nil {
			t.Fatalf("the model %s: %v", c.does, err)
		}
		st, _, err := s.storyOf(before.Brief, out)
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		if got := st.Found(); got.NewsPicked != c.picked || slices.Contains(got.NewsPages, link) != c.picked || picks != c.picks || len(drafted) > 0 != c.drafts || slices.Contains(drafted, !c.picked) || len(got.Facts) != 1 {
			t.Errorf("the model %s: picked %v of %q, asked %d times, drafts with the page %v, want picked %v, %d times, drafts %v", c.does, got.NewsPicked, got.NewsPages, picks, drafted, c.picked, c.picks, c.drafts)
		}
		mu.Unlock()
	}
}

// What research read of another matter stays in the file and reaches no draft:
// not those of a Write after a stopped research, which marks its facts and picks
// its pages first,
// and not those a research ends with.
func TestNoDraftIsWrittenFromAnotherMatter(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	before := mustToday(t, s)
	out := before.LeftOut[0].ID
	besides(t, s, before.Brief)
	const own, other = "The change lowers the fee floor to a tenth.", "A framework measures how agents work."
	s.embed = func(_ context.Context, texts []string) ([][]float32, error) { return besidePoints(texts), nil }
	if err := s.store.data.AddPages(before.Brief, out, []istore.ResearchPage{paged("https://a.example/1", own), paged("https://b.example/1", other)}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	drafted := 0
	ask := s.askModel
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if strings.Contains(a.Schema, `"drafts"`) {
			drafted++
			if !strings.Contains(a.User, own) || strings.Contains(a.User, "framework") {
				t.Errorf("the drafts are written from %q", a.User)
			}
		}
		return ask(ctx, a)
	}
	// marked says which facts of the story are marked, and unmarks them.
	marked := func() (is []bool) {
		t.Helper()
		if err := s.store.data.UpdateOpen(before.Brief, func(b *istore.Brief) error {
			for i := range b.Stories {
				if b.Stories[i].ID != out {
					continue
				}
				for j, f := range b.Stories[i].Research.Facts {
					is = append(is, f.Apart)
					b.Stories[i].Research.Facts[j].Apart = false
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return is
	}
	left := istore.Research{Runs: 1, Turns: 1, Ran: []istore.Ran{{Start: s.store.data.Now()}}, Core: "A rollup cuts its fees",
		Facts: []istore.Fact{{ID: 1, Quote: own, Page: "https://a.example/1"}, {ID: 2, Quote: other, Page: "https://b.example/1"}}}
	if err := s.review.Researched(before.Brief, out, left, true, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Redraft(out, ""); err != nil {
		t.Fatal(err)
	}
	if got := marked(); drafted == 0 || !slices.Equal(got, []bool{false, true}) {
		t.Errorf("after Write %d rounds were drafted and the facts are marked %v", drafted, got)
	}
	drafted = 0
	if _, err := s.Research(out); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	if got := marked(); drafted == 0 || len(got) < 2 || got[0] || !got[1] {
		t.Errorf("after Research %d rounds were drafted and the facts are marked %v", drafted, got)
	}
}

// A research stopped while it waits its turn behind another leaves the
// line at once, and never reads.
func TestStopEndsResearchWaitingItsTurn(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	out := mustToday(t, s).LeftOut[0].ID
	s.pages = func(context.Context, string) (istore.Linked, error) {
		t.Error("a research stopped in line read a page")
		return istore.Linked{}, errors.New("not read")
	}
	give, err := s.researchTurn.take(context.Background(), func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	defer give()
	waits := make(chan struct{})
	s.researchTurn.waits = func() { close(waits) }
	done := make(chan error, 1)
	go func() { _, err := s.Research(out); done <- err }()
	<-waits
	if err := s.StopStory(out); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Research stopped in line failed with %v", err)
	}
}

// Work waiting its turn is told its place in the line as it comes and
// each time the line moves: when the turn is handed on, and when work
// in front of it is stopped and leaves. The turn goes to the line in the
// order it came.
func TestTurnTellsEachWaiterItsPlace(t *testing.T) {
	var tr turn
	give, err := tr.take(context.Background(), func(int) { t.Error("the first was told a place") })
	if err != nil {
		t.Fatal(err)
	}
	places := make([]chan int, 3)
	got := make(chan int, 3)
	ctxs := make([]context.CancelFunc, 3)
	for i := range places {
		places[i] = make(chan int, 8)
		waits := make(chan struct{})
		tr.waits = func() { close(waits) }
		ctx, cancel := context.WithCancel(context.Background())
		ctxs[i] = cancel
		go func() {
			g, err := tr.take(ctx, func(p int) { places[i] <- p })
			if err != nil {
				return
			}
			got <- i
			g()
		}()
		<-waits
		if p := <-places[i]; p != i+1 {
			t.Fatalf("waiter %d was told place %d, want %d", i, p, i+1)
		}
	}
	tr.waits = nil
	// The second leaves: the third moves up to 2, the first stays 1.
	ctxs[1]()
	if p := <-places[0]; p != 1 {
		t.Errorf("after the second left, the first was told %d", p)
	}
	if p := <-places[2]; p != 2 {
		t.Errorf("after the second left, the third was told %d, want 2", p)
	}
	// The turn goes on: the first takes it, the third is next.
	give()
	if i := <-got; i != 0 {
		t.Errorf("the turn went to waiter %d, want the first", i)
	}
	if p := <-places[2]; p != 1 {
		t.Errorf("once the first took the turn, the third was told %d, want 1", p)
	}
	if i := <-got; i != 2 {
		t.Errorf("the turn went to waiter %d, want the third", i)
	}
	for _, c := range ctxs {
		c()
	}
}

// Work stopped before its turn came never gets it, though the turn is
// there by the time it looks: a story rejected while its research waited
// asked the model all the same, about every second time. The turn goes on
// to the next. Work stopped before it asks gets no free turn either.
func TestStoppedWorkNeverTakesTheTurn(t *testing.T) {
	why := errors.New("rejected")
	none := func(int) {}
	// Often, since with the stop and the turn both there Go picks either.
	for range 50 {
		var tr turn
		give, err := tr.take(context.Background(), none)
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithCancelCause(context.Background())
		// In the line and not looking yet: stopped, and then handed the turn.
		tr.waits = func() {
			stop(why)
			give()
		}
		if _, err := tr.take(ctx, none); !errors.Is(err, why) {
			t.Fatalf("stopped while it waited, it got the turn, %v, want why it was stopped", err)
		}
		tr.waits = func() { t.Fatal("the turn was not handed on") }
		if _, err := tr.take(ctx, none); !errors.Is(err, why) {
			t.Fatalf("stopped before it asked, it got the free turn, %v, want why it was stopped", err)
		}
		if _, err := tr.take(context.Background(), none); err != nil {
			t.Fatal(err)
		}
	}
}

// Many take, stop and give the turn at once: no more hold it at once
// than its room, every place told is within the line, and the turn is
// free at the end. Run under the race detector, with room for one and
// for two.
func TestTurnHoldsFromManyAtOnce(t *testing.T) {
	for _, room := range []int32{1, 2} {
		tr := turn{room: func() int { return int(room) }}
		var holding, most atomic.Int32
		var wg sync.WaitGroup
		for i := range 40 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if i%3 == 0 {
					cancel()
				}
				g, err := tr.take(ctx, func(p int) {
					if p < 1 || p > 40 {
						t.Errorf("told place %d", p)
					}
				})
				if err != nil {
					return
				}
				n := holding.Add(1)
				for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
				}
				holding.Add(-1)
				g()
			}()
		}
		wg.Wait()
		if most.Load() > room {
			t.Errorf("with room for %d, %d held the turn at once", room, most.Load())
		}
		var gs []func()
		for range room {
			g, err := tr.take(context.Background(), func(int) { t.Error("the turn was still taken at the end") })
			if err != nil {
				t.Fatal(err)
			}
			gs = append(gs, g)
		}
		for _, g := range gs {
			g()
		}
	}
}

// A page the run going kept opens before the run is kept on the story,
// as Tim found he could not click one on 17 December 2026, but only on
// that story of that brief, and only while the run goes. Two runs going
// at once each keep their own pages.
func TestThePagesOfTheRunGoingOpen(t *testing.T) {
	t.Parallel()
	var l liveReads
	stays := func(brief, _ string) string { return brief }
	l.start("2026-12-17", "a")
	l.start("2026-12-17", "c")
	l.kept("2026-12-17", "a", "https://example.org/page")
	l.kept("2026-12-17", "c", "https://example.org/beside")
	if !l.read(stays, "2026-12-17", "a", "https://example.org/page") {
		t.Error("a page the run kept does not open")
	}
	if !l.read(stays, "2026-12-17", "c", "https://example.org/beside") {
		t.Error("a page the run beside it kept does not open")
	}
	for _, c := range [][3]string{{"2026-12-17", "b", "https://example.org/page"}, {"2026-12-16", "a", "https://example.org/page"},
		{"2026-12-17", "a", "https://example.org/other"}, {"2026-12-17", "c", "https://example.org/page"}} {
		if l.read(stays, c[0], c[1], c[2]) {
			t.Errorf("%q opens, which the run going on it did not keep", c)
		}
	}
	l.end("2026-12-17", "a")
	if l.read(stays, "2026-12-17", "a", "https://example.org/page") {
		t.Error("a page of a run that ended opens from the run, not the story")
	}
	if !l.read(stays, "2026-12-17", "c", "https://example.org/beside") {
		t.Error("the end of one run closed the pages of the run beside it")
	}
}

// With room for two, the second piece of work runs beside the first, the
// third waits as first in line, and takes its turn when either ends.
func TestTurnLetsAsManyRunAsItHasRoomFor(t *testing.T) {
	t.Parallel()
	tr := turn{room: func() int { return 2 }}
	none := func(int) { t.Error("work that had room was told a place") }
	first, err := tr.take(context.Background(), none)
	if err != nil {
		t.Fatal(err)
	}
	second, err := tr.take(context.Background(), none)
	if err != nil {
		t.Fatal(err)
	}
	place := make(chan int, 4)
	ran := make(chan func())
	waits := make(chan struct{})
	tr.waits = func() { close(waits) }
	go func() {
		g, err := tr.take(context.Background(), func(p int) { place <- p })
		if err != nil {
			t.Error(err)
			return
		}
		ran <- g
	}()
	<-waits
	if p := <-place; p != 1 {
		t.Errorf("the third was told place %d, want 1", p)
	}
	second()
	third := <-ran
	first()
	third()
	// Free again: two take it at once.
	a, _ := tr.take(context.Background(), none)
	b, _ := tr.take(context.Background(), none)
	a()
	b()
}

// A room that grows lets the line in from its first: a newcomer never
// passes work that waited before it.
func TestTurnLetsTheLineInWhenTheRoomGrows(t *testing.T) {
	t.Parallel()
	var room atomic.Int32
	room.Store(1)
	tr := turn{room: func() int { return int(room.Load()) }}
	first, _ := tr.take(context.Background(), func(int) {})
	waits := make(chan struct{}, 2)
	tr.waits = func() { waits <- struct{}{} }
	ran := make(chan string, 2)
	gives := make(chan func(), 2)
	go func() {
		g, _ := tr.take(context.Background(), func(int) {})
		ran <- "waited"
		gives <- g
	}()
	<-waits
	room.Store(2)
	go func() {
		g, _ := tr.take(context.Background(), func(int) {})
		ran <- "newcomer"
		gives <- g
	}()
	if got := <-ran; got != "waited" {
		t.Errorf("the turn went to the %s first, want the one that waited", got)
	}
	<-waits
	first()
	if got := <-ran; got != "newcomer" {
		t.Errorf("the turn went to the %s, want the newcomer", got)
	}
	(<-gives)()
	(<-gives)()
}

// With room for two, two stories taken in research at once: each run's
// reading of its pages waits until the other's has begun, which it never
// would one at a time. Each tells the window the room.
func TestTwoStoriesResearchAtOnce(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	now := mustToday(t, s)
	devnet, rollup := now.LeftOut[0].ID, now.LeftOut[1].ID
	s.researchTurn.room = func() int { return 2 }
	var mu sync.Mutex
	reading := map[string]bool{}
	both := make(chan struct{})
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"line"`) {
			mu.Lock()
			for _, h := range []string{"Devnet", "Rollup"} {
				if strings.Contains(a.User, h) {
					reading[h] = true
				}
			}
			if len(reading) == 2 && !isClosed(both) {
				close(both)
			}
			mu.Unlock()
			<-both
			return `{"facts":[],"links":[],"note":"nothing new"}`, nil
		}
		return standInModel(ctx, a)
	}
	var rooms []int
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if r, ok := data[0].(Researching); ok && name == string(researchEvent) && !r.Done {
			mu.Lock()
			rooms = append(rooms, r.Room)
			mu.Unlock()
		}
		return true
	})
	if _, err := s.TakeIn(devnet); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TakeIn(rollup); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	mu.Lock()
	defer mu.Unlock()
	if len(reading) != 2 {
		t.Errorf("the pages of %v were read, want both stories", reading)
	}
	if len(rooms) == 0 || slices.ContainsFunc(rooms, func(n int) bool { return n != 2 }) {
		t.Errorf("the window was told rooms %v, want 2 each time", rooms)
	}
}

func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// A room that shrinks while two run hands the turn on only once one
// runs, so a model started again with one slot is never asked by two.
func TestTurnHandsOnOnlyWithinARoomThatShrank(t *testing.T) {
	t.Parallel()
	var room atomic.Int32
	room.Store(2)
	tr := turn{room: func() int { return int(room.Load()) }}
	first, _ := tr.take(context.Background(), func(int) {})
	second, _ := tr.take(context.Background(), func(int) {})
	room.Store(1)
	waits := make(chan struct{})
	tr.waits = func() { close(waits) }
	ran := make(chan func(), 1)
	go func() {
		g, err := tr.take(context.Background(), func(int) {})
		if err != nil {
			t.Error(err)
			return
		}
		ran <- g
	}()
	<-waits
	first()
	tr.mu.Lock()
	held := tr.held
	tr.mu.Unlock()
	if held != 1 || len(ran) != 0 {
		t.Fatalf("with room for one, %d run and the third ran: %v", held, len(ran) != 0)
	}
	second()
	(<-ran)()
}

// Each research compares its story to the stories of earlier briefs by
// what the embedding model says of them. The model is asked about the
// earlier stories once: a story that changed is asked about again alone,
// and Research again on a story as it was asks the model nothing, so it
// is not even started, issue 234. Each research asked it about every
// earlier story again, about 50 texts.
func TestResearchAsksTheEmbeddingModelAboutEarlierStoriesOnce(t *testing.T) {
	s, idle, _ := todayWith(t)
	sent, err := s.store.data.NewBrief(testNow.Add(-72*time.Hour), testNow.Add(-96*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(sent.ID, func(b *istore.Brief) error {
		b.Stories = []istore.Story{{ID: "fees", Drafts: []istore.Draft{{Headline: "Rollup cuts fees again", Blurb: "The rollup cuts fees once more."}}}}
		b.Order = []string{"fees"}
		b.Step = istore.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	collected(t, s, idle)
	before, err := s.Today()
	if err != nil || len(before.LeftOut) == 0 {
		t.Fatalf("Rejected holds no story, %v", err)
	}
	id := before.LeftOut[0].ID
	var mu sync.Mutex
	var asked [][]string
	s.embed = func(_ context.Context, texts []string) ([][]float32, error) {
		mu.Lock()
		asked = append(asked, slices.Clone(texts))
		mu.Unlock()
		out := make([][]float32, len(texts))
		for i := range texts {
			out[i] = []float32{1, 0}
		}
		return out, nil
	}
	// research runs it once and gives what it asked the model about
	// stories, the asks of grouping and the like left out.
	research := func() []string {
		t.Helper()
		mu.Lock()
		n := len(asked)
		mu.Unlock()
		if _, err := s.Research(id); err != nil {
			t.Fatal(err)
		}
		s.researchRuns.Wait()
		mu.Lock()
		defer mu.Unlock()
		var out []string
		for _, a := range asked[n:] {
			for _, text := range a {
				if strings.HasPrefix(text, stories.SameEvent("")) {
					out = append(out, text)
				}
			}
		}
		return out
	}
	earlier := stories.SameEvent("Rollup cuts fees again\nThe rollup cuts fees once more.")
	if got := research(); !slices.Contains(got, earlier) {
		t.Fatalf("the first research asked %q, not about the earlier story", got)
	}
	if err := s.store.data.UpdateOpen(before.Brief, func(b *istore.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == id {
				b.Stories[i].Headline = "A headline of its own"
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	own := stories.SameEvent("A headline of its own")
	if got := research(); !slices.Contains(got, own) || slices.Contains(got, earlier) {
		t.Errorf("research of the story with a new headline asked %q, want the headline and not the earlier story", got)
	}
	if got := research(); slices.Contains(got, own) || slices.Contains(got, earlier) {
		t.Errorf("Research again on the story as it was asked %q, want neither", got)
	}
}

// A story researched is linked by the language model to an earlier one that
// shares no name with it, and its drafts are written with the sentence of that
// story's page its reader needs, which the log names by its number alone.
func TestResearchHandsTheDraftsWhatWasKnownBefore(t *testing.T) {
	s, idle, _ := todayWith(t)
	_, log := testLog(t)
	s.memory = &memory.Memory{Store: s.store.data}
	const known = "The teams put the date off twice after a bug in the clients."
	told, err := s.store.data.NewBrief(testNow.Add(-72*time.Hour), testNow.Add(-96*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(told.ID, func(b *istore.Brief) error {
		b.Stories = []istore.Story{{ID: "plan", Drafts: []istore.Draft{{Headline: "Devnet fails a rehearsal"}}, Research: &istore.Research{Facts: []istore.Fact{{ID: 7, Quote: known, Page: "https://news.example/rehearsal"}}}}}
		for i := range 20 {
			b.Stories = append(b.Stories, istore.Story{ID: fmt.Sprint("o", i), Drafts: []istore.Draft{{Headline: "Rollup cuts fees"}}})
		}
		for _, st := range b.Stories {
			b.Order = append(b.Order, st.ID)
		}
		b.Step = istore.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.AddPages(told.ID, "plan", []istore.ResearchPage{{Link: "https://news.example/rehearsal", Text: "The Devnet is late. " + known}}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var drafted []string
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		switch {
		case a.Name == "the earlier story one goes on from" || a.Name == "what was known before":
			return "[[0,1" + strings.Repeat(",0", len(a.Choices)-2) + "]]", nil
		case strings.Contains(a.Schema, `"drafts"`):
			mu.Lock()
			drafted = append(drafted, a.User)
			mu.Unlock()
		}
		return standInModel(ctx, a)
	}
	s.embed = func(_ context.Context, texts []string) ([][]float32, error) {
		var out [][]float32
		for _, text := range texts {
			p := []float32{1, 0}
			if strings.Contains(text, "evnet") || strings.Contains(text, "rehearsal") {
				p = []float32{1, 1}
			}
			out = append(out, p)
		}
		return out, nil
	}
	collected(t, s, idle)
	today, err := s.Today()
	if err != nil || len(today.InBrief) != 1 {
		t.Fatalf("Brief holds %+v, %v", today.InBrief, err)
	}
	// last is the first ask for drafts since the one before.
	last := func() string {
		mu.Lock()
		defer mu.Unlock()
		if len(drafted) == 0 {
			t.Fatal("no drafts were asked for")
		}
		ask := drafted[0]
		drafted = nil
		return ask
	}
	if ask := last(); !strings.Contains(ask, known) || !strings.Contains(ask, "news.example") {
		t.Errorf("the drafts were asked for with %q, want the sentence and its page", ask)
	}
	got, err := s.Story(today.InBrief[0].ID)
	if err != nil || len(got.Earlier) != 0 {
		t.Errorf("the pane shows the earlier days %+v, %v, which the language model alone linked", got.Earlier, err)
	}
	if text := fmt.Sprint(log()); !strings.Contains(text, "known:plan/7") || strings.Contains(text, known) {
		t.Errorf("the log has to name the sentence by its number, and never in its words: %s", text)
	}
	// Once the user takes the earlier story out, Write is handed it no more, with
	// no research in between.
	id := today.InBrief[0].ID
	if _, err := s.Connect(id, told.ID, "plan"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Disconnect(id, told.ID, "plan"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Redraft(id, ""); err != nil {
		t.Fatal(err)
	}
	if ask := last(); strings.Contains(ask, known) {
		t.Errorf("the story was taken out, and its sentence is handed on: %q", ask)
	}
}

// A story researched says which story of an earlier brief it goes on from, by
// the draft research wrote, and the log says which by their IDs alone.
func TestResearchSaysWhatAStoryGoesOnFrom(t *testing.T) {
	s, idle, _ := todayWith(t)
	_, log := testLog(t)
	s.memory = &memory.Memory{Store: s.store.data}
	told, err := s.store.data.NewBrief(testNow.Add(-72*time.Hour), testNow.Add(-96*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(told.ID, func(b *istore.Brief) error {
		b.Stories = []istore.Story{{ID: "plan", Drafts: []istore.Draft{{Headline: "Aave plans a devnet", Blurb: "The teams agreed on it."}}}}
		for i := range 20 {
			b.Stories = append(b.Stories, istore.Story{ID: fmt.Sprint("o", i), Drafts: []istore.Draft{{Headline: "Rollup cuts fees", Blurb: "By a little."}}})
		}
		for _, st := range b.Stories {
			b.Order = append(b.Order, st.ID)
		}
		b.Step = istore.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	collected(t, s, idle)
	before, err := s.Today()
	if err != nil || len(before.LeftOut) == 0 {
		t.Fatalf("Rejected holds no story, %v", err)
	}
	id := before.LeftOut[0].ID
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"drafts"`) {
			return `{"drafts":[{"headline":"Aave sets the date","blurb":"It starts in January."}]}`, nil
		}
		return standInModel(ctx, a)
	}
	s.embed = func(_ context.Context, texts []string) ([][]float32, error) {
		var out [][]float32
		for _, text := range texts {
			p := []float32{1, 0}
			if strings.Contains(text, "Aave") {
				p = []float32{1, 1}
			}
			out = append(out, p)
		}
		return out, nil
	}
	if _, err := s.Research(id); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	got, err := s.Story(id)
	want := []review.Continued{{Brief: told.ID, Story: "plan", Headline: "Aave plans a devnet", Sent: true}}
	if err != nil || !slices.Equal(got.Earlier, want) {
		t.Fatalf("the pane shows the earlier days %+v, %v, want %+v", got.Earlier, err, want)
	}
	if text := fmt.Sprint(log()); !strings.Contains(text, "told_as:plan") || strings.Contains(text, "Aave plans a devnet") {
		t.Error("the log has to name the earlier story by its ID, and never by its headline")
	}
}

// Research on a story of Tim's own whose note says nothing yet says so
// at once, at the press, and leaves the story where it was: it waited
// 26 minutes in line on Tim's Mac before it failed, issue 192. The turn
// is held, so a Research that waited for it would never answer.
func TestResearchOfAnEmptyStoryOfYourOwnSaysSoAtOnce(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	id, err := s.AddStory(review.GroupQueued)
	if err != nil {
		t.Fatal(err)
	}
	give, err := s.researchTurn.take(context.Background(), func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	defer give()
	waits := make(chan struct{})
	s.researchTurn.waits = func() { close(waits) }
	done := make(chan error, 1)
	go func() { _, err := s.Research(id); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, stories.ErrNothingToResearch) {
			t.Fatalf("Research of an empty story of Tim's own answered %v, want ErrNothingToResearch", err)
		}
	case <-waits:
		t.Fatal("Research of an empty story of Tim's own waited its turn")
	}
	if !slices.ContainsFunc(mustToday(t, s).Queued, func(r review.Row) bool { return r.ID == id }) {
		t.Error("the story left Queued for a Research that was refused")
	}
}

// A note emptied while its Research waited its turn is read again once
// the turn comes, and the run reads no page and drafts nothing.
func TestResearchWhoseNoteWasEmptiedInLineEndsAtItsTurn(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	id, err := s.AddStory(review.GroupQueued)
	if err != nil {
		t.Fatal(err)
	}
	brief := mustToday(t, s).Brief
	if err := s.Note(brief, id, "Lido votes on the dual governance timelock today."); err != nil {
		t.Fatal(err)
	}
	s.pages = func(context.Context, string) (istore.Linked, error) {
		t.Error("a research with nothing to go on read a page")
		return istore.Linked{}, errors.New("not read")
	}
	give, err := s.researchTurn.take(context.Background(), func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	waits := make(chan struct{})
	s.researchTurn.waits = func() { close(waits) }
	done := make(chan error, 1)
	go func() { _, err := s.Research(id); done <- err }()
	<-waits
	if err := s.Note(brief, id, ""); err != nil {
		t.Fatal(err)
	}
	give()
	if err := <-done; !errors.Is(err, stories.ErrNothingToResearch) {
		t.Fatalf("Research whose note was emptied in line answered %v, want ErrNothingToResearch", err)
	}
}

// A story the app takes into the brief after a Collect is researched
// and drafted as one Tim takes in is, but behind his own work: a story
// he takes in while the app's pick waits its turn goes ahead of it, and
// is told so.
func TestTheAppsPickIsResearchedBehindTimsOwn(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	now := mustToday(t, s)
	devnet, rollup := now.LeftOut[0].ID, now.LeftOut[1].ID
	if err := s.store.data.UpdateBrief(now.Brief, func(b *istore.Brief) error {
		for i := range b.Stories {
			b.Stories[i].Score = map[bool]int{true: 5, false: 2}[b.Stories[i].ID == devnet]
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.Update(func(d *istore.Data) error {
		return d.SetSetting(stories.StoryCountMin, json.RawMessage("1"), time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC))
	}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var order []string
	places := map[string][]int{}
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"line"`) {
			mu.Lock()
			for _, h := range []string{"Devnet", "Rollup"} {
				if strings.Contains(a.User, h) && !slices.Contains(order, h) {
					order = append(order, h)
				}
			}
			mu.Unlock()
			return `{"facts":[],"links":[],"note":"nothing new"}`, nil
		}
		return standInModel(ctx, a)
	}
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) && r.Place > 0 {
			mu.Lock()
			places[r.Story] = append(places[r.Story], r.Place)
			mu.Unlock()
		}
		return true
	})
	// A research that holds the turn, so both wait.
	hold, holding := make(chan struct{}), make(chan struct{})
	waits := make(chan struct{}, 2)
	s.researchTurn.waits = func() { waits <- struct{}{} }
	go func() {
		unlock, _ := s.researchTurn.take(context.Background(), func(int) {})
		close(holding)
		<-hold
		unlock()
	}()
	<-holding
	q, err := s.afterCollect(now.Brief)
	if err != nil || !slices.Equal(q.Brief, []string{devnet}) {
		t.Fatalf("the app took in %v, %v, want the devnet story", q.Brief, err)
	}
	<-waits
	if _, err := s.TakeIn(rollup); err != nil {
		t.Fatal(err)
	}
	<-waits
	mu.Lock()
	if got := places[rollup]; len(got) == 0 || got[len(got)-1] != 1 {
		t.Errorf("Tim's story was told places %v, want 1 last", got)
	}
	if got := places[devnet]; len(got) == 0 || got[len(got)-1] != 2 {
		t.Errorf("the app's pick was told places %v, want 2 last", got)
	}
	mu.Unlock()
	close(hold)
	s.researchRuns.Wait()
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(order, []string{"Rollup", "Devnet"}) {
		t.Errorf("researched %v, want Tim's rollup story before the app's devnet pick", order)
	}
	if st, err := s.Story(devnet); err != nil || len(st.Cards) == 0 {
		t.Errorf("the app's pick got %d cards, %v", len(st.Cards), err)
	}
}

// The line of research goes by who picked a story and then by when. What the
// app took in waits behind what Tim takes in after it, but not what it took in
// for a post he bookmarked: on 30 December 2026 two stories he moved to Brief
// went ahead of one he had bookmarked, and he said "the Q got messed up".
// Stories taken in together are researched in the order they were taken in.
func TestTheLineOfResearchGoesByWhoPickedAStory(t *testing.T) {
	for _, tt := range []struct {
		name       string
		bookmarked bool
		want       []int // The places of the app's two stories and of Tim's, taken in last.
	}{
		{"the app's own picks", false, []int{2, 3, 1}},
		{"posts he bookmarked", true, []int{1, 2, 3}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, idle, _ := todayWith(t)
			s.collecting.collector.Kinds[istore.KindFeed] = collect.Kind{Reader: dayOfNews{}}
			s.Collect()
			ended(t, s, idle)
			now := mustToday(t, s)
			if len(now.LeftOut) != 3 {
				t.Fatalf("Rejected holds %d stories, want 3", len(now.LeftOut))
			}
			ids := []string{now.LeftOut[0].ID, now.LeftOut[1].ID, now.LeftOut[2].ID}
			if err := s.store.data.UpdateBrief(now.Brief, func(b *istore.Brief) error {
				for i := range b.Items {
					b.Items[i].ByBookmark = tt.bookmarked
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			places := map[string]int{}
			s.tell = emitterFunc(func(name string, data ...any) bool {
				if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) && r.Place > 0 {
					mu.Lock()
					places[r.Story] = r.Place
					mu.Unlock()
				}
				return true
			})
			give, err := s.researchTurn.take(context.Background(), func(int) {})
			if err != nil {
				t.Fatal(err)
			}
			waits := make(chan struct{}, 3)
			s.researchTurn.waits = func() { waits <- struct{}{} }
			s.takenIn(now.Brief, ids[:2], true)
			<-waits
			<-waits
			s.takenIn(now.Brief, ids[2:], false)
			<-waits
			mu.Lock()
			got := []int{places[ids[0]], places[ids[1]], places[ids[2]]}
			mu.Unlock()
			if !slices.Equal(got, tt.want) {
				t.Errorf("the places in the line were %v, want %v", got, tt.want)
			}
			give()
			s.researchRuns.Wait()
		})
	}
}

// A story taken in since Tim bookmarked a post of it on X is researched
// and drafted by itself, and one that has its drafts keeps them as they
// are.
func TestABookmarkedStoryIsResearchedAndDrafted(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	now := mustToday(t, s)
	bare, drafted := now.LeftOut[0].ID, now.LeftOut[1].ID
	if err := s.store.data.UpdateBrief(now.Brief, func(b *istore.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == drafted {
				b.Stories[i].Drafts = []istore.Draft{{Headline: "Kept", Blurb: "As it was."}}
			}
		}
		for i := range b.Items {
			b.Items[i].Bookmarked = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.Update(func(d *istore.Data) error {
		return d.SetSetting(stories.StoryCountMin, json.RawMessage("0"), time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))
	}); err != nil {
		t.Fatal(err)
	}
	in, err := s.bookmarked(now.Brief)
	if err != nil || !slices.Contains(in, bare) || !slices.Contains(in, drafted) {
		t.Fatalf("the app took in %v, %v, want both bookmarked stories", in, err)
	}
	s.researchRuns.Wait()
	b, err := s.store.data.Brief(now.Brief)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range b.Stories {
		switch st.ID {
		case bare:
			if len(st.Drafts) == 0 {
				t.Error("the bookmarked story has no drafts")
			}
		case drafted:
			if len(st.Drafts) != 1 || st.Research != nil {
				t.Errorf("the story with its drafts has %d now", len(st.Drafts))
			}
		}
	}
}

// movedOn is an app with one story, drafted and researched, that three items
// joined since its research, with one before, and stand as it stands. The
// drafts of a model that was shown the new items read "Devnet moves on".
type movedOn struct {
	*testing.T
	app          *EtherTimes
	brief, story string
	mu           sync.Mutex
	told         int
	reached      chan struct{}
}

func moved(t *testing.T, stand func(b *istore.Brief, s *istore.Story)) *movedOn {
	t.Helper()
	const added = "185,305 ETH is on its way out."
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	now := mustToday(t, s)
	m := &movedOn{T: t, app: s, brief: now.Brief, story: now.InBrief[0].ID}
	if err := s.store.data.Update(func(d *istore.Data) error {
		return d.SetSetting(stories.StoryCountMin, json.RawMessage("0"), testNow)
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(m.brief, func(b *istore.Brief) error {
		st := &b.Stories[slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == m.story })]
		first := b.Items[slices.IndexFunc(b.Items, func(it istore.Item) bool { return it.ID == st.Items[0] })]
		page := istore.PageLink(first.URL)
		st.Research = &istore.Research{Runs: 1, Trail: []istore.Read{{Link: page, Facts: 1}}, Facts: []istore.Fact{{ID: 1, Quote: "The devnet has a date.", Page: page, Kind: "post"}}}
		for n := range 3 {
			id := fmt.Sprintf("feed:late-%d", n)
			b.Items = append(b.Items, istore.Item{ID: id, Source: first.Source, URL: fmt.Sprintf("https://example.org/late/%d", n), Title: "Devnet news", Text: added, Kind: "article", At: testNow})
			st.Items = append(st.Items, id)
		}
		stand(b, st)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		m.mu.Lock()
		reached := m.reached
		m.reached = nil
		drafts := a.Name == "the drafts of a story" && strings.Contains(a.User, added)
		if drafts {
			m.told++
		}
		m.mu.Unlock()
		if reached != nil {
			close(reached)
			<-ctx.Done()
			return "", ctx.Err()
		}
		out, err := standInModel(ctx, a)
		if drafts {
			out = strings.Replace(out, oldHead, newHead, 1)
		}
		return out, err
	}
	return m
}

// researching is an act that starts the second research, up to the first thing
// it asks the model, which then waits until something ends it.
func (m *movedOn) researching(act func()) {
	m.Helper()
	reached := make(chan struct{})
	m.mu.Lock()
	m.reached = reached
	m.mu.Unlock()
	act()
	<-reached
}

// collect is the end of a Collect.
func (m *movedOn) collect() {
	m.Helper()
	if _, err := m.app.afterCollect(m.brief); err != nil {
		m.Fatal(err)
	}
}

// act does one act on the story, with what it started run through.
func (m *movedOn) act(name string, _ review.Today, err error) {
	m.Helper()
	if err != nil {
		m.Fatalf("%s: %v", name, err)
	}
	m.app.researchRuns.Wait()
}

// head is the headline the story shows, and drafts how often the model was
// asked for drafts from the new items.
func (m *movedOn) head() string {
	m.Helper()
	b, err := m.app.store.data.Brief(m.brief)
	if err != nil {
		m.Fatal(err)
	}
	for _, st := range b.Stories {
		if d, ok := st.Wording(); st.ID == m.story && ok {
			return d.Headline
		}
	}
	return ""
}

func (m *movedOn) drafts() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.told
}

func inQueued(b *istore.Brief, s *istore.Story) {
	s.State = istore.StateQueued
	b.Order = slices.DeleteFunc(b.Order, func(id string) bool { return id == s.ID })
}

func isDone(_ *istore.Brief, s *istore.Story) { s.State, s.Done = istore.StateAccept, true }

func asItIs(*istore.Brief, *istore.Story) {}

const (
	oldHead = "Devnet date set"
	newHead = "Devnet moves on"
)

// A story of the brief three items joined since its research, with one before,
// has moved on: after a Collect the app researches it again, drafts it from
// those items too and shows the new drafts, as an act of its own that Z takes
// back. It does so once. One in Queued stays as it is until Tim takes it in,
// and so do one he is done with and one he typed into.
func TestAStoryThatMovedOnIsResearchedAgain(t *testing.T) {
	for _, c := range []struct {
		name  string
		stand func(b *istore.Brief, s *istore.Story)
		takes bool
	}{{"in the brief", asItIs, false}, {"in Queued, then taken in", inQueued, true}} {
		t.Run(c.name, func(t *testing.T) {
			m := moved(t, c.stand)
			m.collect()
			m.app.researchRuns.Wait()
			if c.takes {
				if m.head() != oldHead || m.drafts() != 0 {
					t.Fatalf("in Queued it reads %q after %d drafts", m.head(), m.drafts())
				}
				now, err := m.app.TakeIn(m.story)
				m.act("taking it in", now, err)
			}
			if got := m.head(); got != newHead {
				t.Fatalf("it reads %q, want the drafts of the new items", got)
			}
			asked := m.drafts()
			m.collect()
			m.app.researchRuns.Wait()
			if m.drafts() != asked {
				t.Errorf("the next Collect drafted it %d times more, want none", m.drafts()-asked)
			}
			logged, err := m.app.store.data.Decisions().All()
			if err != nil {
				t.Fatal(err)
			}
			if last := logged[len(logged)-1]; last.Act != istore.ActAutoRedraft || last.Story != m.story {
				t.Errorf("the last act is %s on %s, want the app's own on %s", last.Act, last.Story, m.story)
			}
			now, err := m.app.UndoAct()
			m.act("Z", now, err)
			if got := m.head(); got != oldHead {
				t.Errorf("Z leaves %q, want %q back", got, oldHead)
			}
		})
	}
	for name, stand := range map[string]func(*istore.Brief, *istore.Story){
		"done": isDone,
		"typed into": func(_ *istore.Brief, s *istore.Story) {
			s.Mine, s.HandEdit = true, &istore.Draft{Headline: "Mine", Blurb: "Mine."}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := moved(t, stand)
			was := m.head()
			m.collect()
			m.app.researchRuns.Wait()
			if m.head() != was || m.drafts() != 0 {
				t.Errorf("it reads %q after %d drafts, want %q", m.head(), m.drafts(), was)
			}
		})
	}
}

// Only a Collect or taking it in researches a story again, so Done taken off
// and the first act after the app started start nothing.
func TestAnActOnAStoryThatMovedOnStartsNoResearch(t *testing.T) {
	for name, starts := range map[string]func(m *movedOn){
		"Done taken off": func(m *movedOn) {
			now, err := m.app.Undone(m.story)
			m.act("taking Done off", now, err)
		},
		"Done taken off after a start": func(m *movedOn) {
			m.app.stands = once{}
			m.app.researchAtStart()
			now, err := m.app.Undone(m.story)
			m.act("taking Done off", now, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := moved(t, isDone)
			starts(m)
			if m.drafts() != 0 {
				t.Fatalf("the act had it drafted %d times", m.drafts())
			}
			m.collect()
			m.app.researchRuns.Wait()
			if got := m.head(); got != newHead {
				t.Errorf("after the next Collect it reads %q, want %q", got, newHead)
			}
		})
	}
}

// A second research that Reject or Z ended starts again once the story is back
// in the brief. One stopped by hand does not.
func TestASecondResearchThatEndedStartsAgainUnlessItWasStopped(t *testing.T) {
	t.Run("rejected, and Z", func(t *testing.T) {
		m := moved(t, asItIs)
		m.researching(m.collect)
		now, err := m.app.Reject(m.story)
		m.act("Reject", now, err)
		now, err = m.app.UndoAct()
		m.act("Z", now, err)
		if got := m.head(); got != newHead {
			t.Errorf("back in the brief it reads %q, want %q", got, newHead)
		}
	})
	t.Run("taken in, Z, and taken in", func(t *testing.T) {
		m := moved(t, inQueued)
		m.collect()
		m.researching(func() {
			if _, err := m.app.TakeIn(m.story); err != nil {
				t.Fatal(err)
			}
		})
		now, err := m.app.UndoAct()
		m.act("Z", now, err)
		if got := m.head(); got != oldHead {
			t.Fatalf("back in Queued it reads %q, want %q", got, oldHead)
		}
		now, err = m.app.TakeIn(m.story)
		m.act("taking it in again", now, err)
		if got := m.head(); got != newHead {
			t.Errorf("taken in again it reads %q, want %q", got, newHead)
		}
	})
	t.Run("a Research of his own, stopped", func(t *testing.T) {
		m := moved(t, asItIs)
		ended := make(chan error, 1)
		m.researching(func() {
			go func() {
				_, err := m.app.Research(m.story)
				ended <- err
			}()
		})
		if err := m.app.StopStory(m.story); err != nil {
			t.Fatal(err)
		}
		if err := <-ended; err != nil {
			t.Fatal(err)
		}
		m.collect()
		m.app.researchRuns.Wait()
		if m.drafts() != 0 || m.head() != oldHead {
			t.Errorf("the next Collect drafted it %d times and it reads %q", m.drafts(), m.head())
		}
	})
}

// oldPage has every item link a page that dates the news to January, which
// it returns, and the model sure of that day.
func oldPage(t *testing.T, s *EtherTimes) string {
	t.Helper()
	const page = "https://example.org/devnet-date"
	if err := s.store.data.UpdateOpen(mustToday(t, s).Brief, func(b *istore.Brief) error {
		for i := range b.Items {
			b.Items[i].Links = []string{page}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.pages = func(_ context.Context, link string) (istore.Linked, error) {
		if link != page {
			return istore.Linked{}, errors.New("not found")
		}
		return istore.Linked{Title: "Devnet date set", Text: "The devnet date was set on January 8, 2026."}, nil
	}
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		switch {
		case strings.Contains(a.Schema, `"day"`):
			return `[[0,1]]`, nil
		case a.Name == "the notes of a page" && strings.Contains(a.User, "January 8, 2026"):
			return `{"facts":[{"line":1,"answers":[1]}],"links":[]}`, nil
		}
		// The fact check of the drafts is answered, so it has nothing to say.
		return checksWords("no such words", nil)(ctx, a)
	}
	return page
}

// Research is told when a page it reads came out, for the day old news
// happened.
func TestAPageOfResearchKeepsWhenItCameOut(t *testing.T) {
	s, _, _ := todayWith(t)
	at := time.Date(2026, 8, 5, 9, 0, 0, 0, time.UTC)
	s.pages = func(context.Context, string) (istore.Linked, error) {
		return istore.Linked{Title: "Senators write", Text: "Nine senators wrote to the CFTC.", Published: at}, nil
	}
	if p, err := s.readPage(t.Context(), "https://example.org/letter"); err != nil || !p.At.Equal(at) {
		t.Errorf("it came out %v, %v, want %v", p.At, err, at)
	}
}

// appsPick collects and has the app take the story of the devnet into the
// brief by itself.
func appsPick(t *testing.T, s *EtherTimes, idle chan Collecting) string {
	t.Helper()
	s.Collect()
	ended(t, s, idle)
	now := mustToday(t, s)
	i := slices.IndexFunc(now.LeftOut, func(r review.Row) bool { return strings.HasPrefix(r.Headline, "Devnet") })
	if i < 0 {
		t.Fatalf("no devnet in Rejected: %+v", now.LeftOut)
	}
	id := now.LeftOut[i].ID
	if err := s.store.data.UpdateBrief(now.Brief, func(b *istore.Brief) error {
		for i := range b.Stories {
			b.Stories[i].Score = map[bool]int{true: 5, false: 2}[b.Stories[i].ID == id]
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if q, err := s.review.AutoQueue(now.Brief, 1); err != nil || !slices.Equal(q.Brief, []string{id}) {
		t.Fatalf("the app took in %+v, %v, want %s", q, err, id)
	}
	return id
}

// A story whose news a page dates to months ago, which the app took in by
// itself, leaves the brief once its
// drafts are there, the history of research says when it happened, and one Z
// brings it back with its drafts, as Tim asked on 25 December 2026. Research
// of it again leaves it there.
func TestOldNewsLeavesTheBriefOnceItsDraftsAreThere(t *testing.T) {
	s, idle, _ := todayWith(t)
	id := appsPick(t, s, idle)
	page := oldPage(t, s)
	in := func(rows []review.Row) bool {
		return slices.ContainsFunc(rows, func(r review.Row) bool { return r.ID == id })
	}
	now, err := s.Research(id)
	if err != nil {
		t.Fatal(err)
	}
	if in(now.InBrief) || !in(now.LeftOut) || in(mustToday(t, s).InBrief) {
		t.Fatalf("old news is still in the brief: %+v", now)
	}
	st, err := s.Story(id)
	if err != nil {
		t.Fatal(err)
	}
	if step := st.Research.Runs[0].Steps[0]; step.What != istore.StepWhen || step.Short != "8 January 2026, old news" || step.Link != page {
		t.Errorf("the history of research begins with %+v, want the day", step)
	}
	if now, err = s.UndoAct(); err != nil || !in(now.InBrief) {
		t.Fatalf("Z did not bring it back: %+v, %v", now, err)
	}
	if st, err = s.Story(id); err != nil || len(st.Cards) == 0 {
		t.Errorf("back in the brief it has %d drafts, %v", len(st.Cards), err)
	}
	if now, err = s.Research(id); err != nil || !in(now.InBrief) {
		t.Errorf("researched again it left the brief again: %v", err)
	}
}

// Old news leaves the brief also when its drafts fail, since the ones it
// had tell it as new. Stopped while they are written, it stays: the user is
// on it, and the line of research says the day.
func TestOldNewsWithNoNewDrafts(t *testing.T) {
	for _, stop := range []bool{false, true} {
		t.Run(map[bool]string{false: "failed", true: "stopped"}[stop], func(t *testing.T) {
			s, idle, _ := todayWith(t)
			id := appsPick(t, s, idle)
			oldPage(t, s)
			answers := s.askModel
			s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
				if !strings.Contains(a.Schema, `"drafts"`) {
					return answers(ctx, a)
				}
				if stop {
					if err := s.StopStory(id); err != nil {
						t.Error(err)
					}
					return "", ctx.Err()
				}
				return "", errors.New("the model stopped")
			}
			if _, err := s.Research(id); (err == nil) != stop {
				t.Errorf("research ended with %v", err)
			}
			if got := slices.ContainsFunc(mustToday(t, s).InBrief, func(r review.Row) bool { return r.ID == id }); got != stop {
				t.Errorf("in the brief %v, want %v", got, stop)
			}
			if st, err := s.Story(id); err != nil || st.Research.Runs[0].Steps[0].What != istore.StepWhen {
				t.Errorf("the history does not say the day, %v", err)
			}
		})
	}
}

// Rejecting a story the app took in by itself after a Collect ends the
// research and drafting the app started on it, at once and quietly,
// running or waiting its turn, as Tim asked on the brief of 20
// December 2026, issue 378. Z brings it back into the brief, still the
// app's own, and it is researched again, which Redo of the Reject and a
// second Reject end too. Before, the research ran on for minutes on the
// one model and drafted the story he threw out. Work he started himself
// runs on, see TestResearchRunsOnWhenItsStoryMoves.
func TestRejectingTheAppsPickEndsItsResearch(t *testing.T) {
	for _, waiting := range []bool{false, true} {
		t.Run(map[bool]string{false: "running", true: "waiting its turn"}[waiting], func(t *testing.T) {
			s, idle, _ := todayWith(t)
			s.Collect()
			ended(t, s, idle)
			now := mustToday(t, s)
			devnet := now.LeftOut[0].ID
			if err := s.store.data.UpdateBrief(now.Brief, func(b *istore.Brief) error {
				for i := range b.Stories {
					b.Stories[i].Score = map[bool]int{true: 5, false: 2}[b.Stories[i].ID == devnet]
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := s.store.data.Update(func(d *istore.Data) error {
				return d.SetSetting(stories.StoryCountMin, json.RawMessage("1"), time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC))
			}); err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			var heard []Researching
			s.tell = emitterFunc(func(name string, data ...any) bool {
				if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) {
					mu.Lock()
					heard = append(heard, r)
					mu.Unlock()
				}
				return true
			})
			// Each research's first ask holds the model until it is
			// ended or let go, as a run of minutes on Tim's Mac does. One
			// let go before it ended goes on to its drafts.
			asks, started, letGo := 0, make(chan struct{}, 8), make(chan struct{})
			s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
				if strings.Contains(a.Schema, `"line"`) {
					mu.Lock()
					asks++
					mu.Unlock()
					started <- struct{}{}
					select {
					case <-letGo:
					case <-ctx.Done():
						return "", context.Cause(ctx)
					}
					return `{"facts":[],"links":[],"note":"nothing new"}`, nil
				}
				return standInModel(ctx, a)
			}
			// Waiting its turn: another research holds the turn until the
			// story is rejected.
			hold, holding, waits := make(chan struct{}), make(chan struct{}), make(chan struct{}, 1)
			if waiting {
				s.researchTurn.waits = func() { waits <- struct{}{} }
				go func() {
					unlock, _ := s.researchTurn.take(context.Background(), func(int) {})
					close(holding)
					<-hold
					unlock()
				}()
				<-holding
			}
			if q, err := s.afterCollect(now.Brief); err != nil || !slices.Equal(q.Brief, []string{devnet}) {
				t.Fatalf("the app took in %v, %v, want the devnet story", q.Brief, err)
			}
			if waiting {
				<-waits
			} else {
				<-started
			}
			act := func(name string, do func() (review.Today, error)) {
				t.Helper()
				if _, err := do(); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
			}
			act("Reject", func() (review.Today, error) { return s.Reject(devnet) })
			s.researchTurn.waits = nil
			close(hold)
			s.researchRuns.Wait()
			mu.Lock()
			if waiting && asks != 0 {
				t.Errorf("the rejected story still asked the model %d times once its turn came", asks)
			}
			mu.Unlock()
			if st, err := s.Story(devnet); err != nil || len(st.Cards) != 0 {
				t.Fatalf("the rejected story got %d cards, %v", len(st.Cards), err)
			}
			// Z brings it back and its research starts again, which Redo
			// of the Reject ends, and so does a second Reject after Z.
			for _, again := range []struct {
				name string
				do   func() (review.Today, error)
			}{{"Redo", s.RedoAct}, {"Reject again", func() (review.Today, error) { return s.Reject(devnet) }}} {
				act("Undo", s.UndoAct)
				<-started
				act(again.name, again.do)
				s.researchRuns.Wait()
				if st, err := s.Story(devnet); err != nil || len(st.Cards) != 0 {
					t.Fatalf("after Z and %s the rejected story got %d cards, %v", again.name, len(st.Cards), err)
				}
			}
			mu.Lock()
			for _, r := range heard {
				if r.Error != "" {
					t.Errorf("the research ended by a reject said %q", r.Error)
				}
			}
			mu.Unlock()
			// Brought back and let be, the story is researched and drafted.
			close(letGo)
			act("Undo", s.UndoAct)
			s.researchRuns.Wait()
			if !slices.ContainsFunc(mustToday(t, s).InBrief, func(r review.Row) bool { return r.ID == devnet }) {
				t.Fatal("Z did not bring the rejected story back into the brief")
			}
			if st, err := s.Story(devnet); err != nil || len(st.Cards) == 0 {
				t.Errorf("the story Z brought back has %d cards, %v", len(st.Cards), err)
			}
		})
	}
}

// Work Tim starts goes ahead of the app's own that waits, and behind
// his own that waited before it. The app's own keeps its order.
func TestTurnPutsTimsWorkAheadOfTheAppsOwn(t *testing.T) {
	var tr turn
	give, err := tr.take(context.Background(), func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 4)
	waits := make(chan struct{}, 4)
	tr.waits = func() { waits <- struct{}{} }
	start := func(name string, behind bool) {
		take := tr.take
		if behind {
			take = tr.takeBehind
		}
		go func() {
			g, err := take(context.Background(), func(int) {})
			if err != nil {
				return
			}
			got <- name
			g()
		}()
		<-waits
	}
	start("app1", true)
	start("tim1", false)
	start("app2", true)
	start("tim2", false)
	give()
	var order []string
	for range 4 {
		order = append(order, <-got)
	}
	if want := []string{"tim1", "tim2", "app1", "app2"}; !slices.Equal(order, want) {
		t.Errorf("the turn went %v, want %v", order, want)
	}
}

// A Relaunch ends the research running and the research waiting its
// turn the way Stop does, with no toast, marks their stories, and the
// app starts both again as it comes back, each as it was, and only
// once, as Tim asked on 21 December 2026, issue 392: the Relaunch at
// 11:31 that day cut one research in an ask and dropped six that
// waited, and nothing started them again.
func TestResearchARelaunchEndedStartsAgainAsTheAppComesBack(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	now := mustToday(t, s)
	if len(now.LeftOut) < 2 {
		t.Fatalf("Rejected holds %+v, want two stories", now.LeftOut)
	}
	mine, apps := now.LeftOut[0].ID, now.LeftOut[1].ID
	var mu sync.Mutex
	// Each run is told with when it started, so the runs of a story are
	// its starts told.
	started := map[string]map[time.Time]bool{}
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) {
			mu.Lock()
			defer mu.Unlock()
			if r.Error != "" {
				t.Errorf("the research of %s says %q", r.Story, r.Error)
			}
			if r.Run != nil {
				if started[r.Story] == nil {
					started[r.Story] = map[time.Time]bool{}
				}
				started[r.Story][r.Run.Start] = true
			}
		}
		return true
	})
	reading := make(chan struct{})
	var once sync.Once
	s.pages = func(ctx context.Context, _ string) (istore.Linked, error) {
		once.Do(func() { close(reading) })
		<-ctx.Done()
		return istore.Linked{}, ctx.Err()
	}
	waits := make(chan struct{})
	s.researchTurn.waits = func() { close(waits) }
	done := make(chan error, 1)
	go func() { _, err := s.Research(mine); done <- err }()
	<-reading
	// The app takes a story in by itself, as after a Collect: the app's
	// own research runs only on a story in the brief, see
	// redrafts.rejected.
	if err := s.review.TakeIn(now.Brief, apps); err != nil {
		t.Fatal(err)
	}
	s.takenIn(now.Brief, []string{apps}, true)
	<-waits
	s.researchTurn.waits = nil

	s.relaunched(nil)
	if err := <-done; err != nil {
		t.Fatalf("Research ended by the Relaunch failed with %v, want Today as it is", err)
	}
	s.researchRuns.Wait()
	b, err := s.store.data.Brief(now.Brief)
	if err != nil {
		t.Fatal(err)
	}
	marked := map[string]*istore.Resume{}
	for _, st := range b.Stories {
		marked[st.ID] = st.Resume
	}
	if m := marked[mine]; m == nil || *m != (istore.Resume{Nth: 1}) {
		t.Errorf("Tim's research is marked %+v, want his own", m)
	}
	if m := marked[apps]; m == nil || *m != (istore.Resume{Taken: true, ByApp: true, Nth: 2}) {
		t.Errorf("the app's research is marked %+v, want the app's own", m)
	}

	// The app comes back: what was asked before is not known.
	s.researchAsked.forget(now.Brief + "/" + apps)
	s.pages = func(context.Context, string) (istore.Linked, error) { return istore.Linked{}, errors.New("not found") }
	mu.Lock()
	clear(started)
	mu.Unlock()
	// It waits until Today is on the screen, see opening.go.
	s.opening = newOpening(context.Background(), s.store.data.Now, time.Time{}, s.store.data.Now(), false)
	s.researchAtStart()
	mustToday(t, s)
	s.researchRuns.Wait()
	mu.Lock()
	early := len(started)
	mu.Unlock()
	if early != 0 {
		t.Errorf("%d researches began before Today was drawn", early)
	}
	s.Opened(PageOpened{})
	s.researchRuns.Wait()
	for _, id := range []string{mine, apps} {
		if st, err := s.Story(id); err != nil || len(st.Cards) == 0 {
			t.Errorf("story %s has %d cards after the app came back, %v", id, len(st.Cards), err)
		}
	}
	b, err = s.store.data.Brief(now.Brief)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range b.Stories {
		if st.Resume != nil {
			t.Errorf("story %s is still marked %+v", st.ID, st.Resume)
		}
	}
	// Tim's research started again is still his act, which Z takes back
	// with what it found, and the app's is no act. Neither is a new
	// press, see review.Work.
	logged, err := s.store.data.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	acts := map[string][]string{}
	for _, d := range logged {
		acts[d.Story] = append(acts[d.Story], string(d.Act))
	}
	presses := func(acts []string) int {
		n := 0
		for _, a := range acts {
			if a == string(istore.ActWork) {
				n++
			}
		}
		return n
	}
	if got := acts[mine]; presses(got) != 1 || got[len(got)-1] != string(istore.ActRedraft) {
		t.Errorf("Tim's story has the acts %v, want his one press, then the drafts", got)
	}
	if got := acts[apps]; slices.Contains(got, string(istore.ActRedraft)) || slices.Contains(got, string(istore.ActWork)) {
		t.Errorf("the app's story has the acts %v, want none of its research", got)
	}
	// Opening the app again starts nothing.
	s.researchAtStart()
	mustToday(t, s)
	s.researchRuns.Wait()
	mu.Lock()
	defer mu.Unlock()
	if len(started[mine]) != 1 || len(started[apps]) != 1 || len(started) != 2 {
		t.Errorf("research started %v, want each story once", started)
	}
}

// Only a Relaunch marks the research it ends to start again: Cmd+Q
// quits as before, and the next start starts nothing, as Tim asked on
// 11 December 2026. The window hears research started again only once
// it asks for Today, so it hears every place in the line.
func TestOnlyARelaunchStartsResearchAgain(t *testing.T) {
	for _, relaunch := range []bool{false, true} {
		t.Run(fmt.Sprint("relaunch ", relaunch), func(t *testing.T) {
			s, idle, _ := todayWith(t)
			s.Collect()
			ended(t, s, idle)
			now := mustToday(t, s)
			id := now.LeftOut[0].ID
			if relaunch {
				s.updates = &updating{relaunching: true}
			}
			reading := make(chan struct{})
			var once sync.Once
			s.pages = func(ctx context.Context, _ string) (istore.Linked, error) {
				once.Do(func() { close(reading) })
				<-ctx.Done()
				return istore.Linked{}, ctx.Err()
			}
			done := make(chan error, 1)
			go func() { _, err := s.Research(id); done <- err }()
			<-reading
			s.closeDown()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			b, err := s.store.data.Brief(now.Brief)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == id })
			if marked := b.Stories[i].Resume != nil; marked != relaunch {
				t.Fatalf("marked %v after a quit, want %v", marked, relaunch)
			}

			var mu sync.Mutex
			told := 0
			s.tell = emitterFunc(func(name string, data ...any) bool {
				if _, ok := firstOf[Researching](data); ok && name == string(researchEvent) {
					mu.Lock()
					told++
					mu.Unlock()
				}
				return true
			})
			s.pages = func(context.Context, string) (istore.Linked, error) { return istore.Linked{}, errors.New("not found") }
			s.researchAtStart()
			s.researchRuns.Wait()
			mu.Lock()
			if told != 0 {
				t.Errorf("research was told %d times before the window asked for Today", told)
			}
			mu.Unlock()
			mustToday(t, s)
			s.researchRuns.Wait()
			mu.Lock()
			defer mu.Unlock()
			if (told > 0) != relaunch {
				t.Errorf("after Today research was told %d times, want some only after a Relaunch", told)
			}
		})
	}
}

// seekerStandIn is the search of the web for an open question, and hears
// what a run of research asks of it, in order.
type seekerStandIn struct {
	seek  func(stories.Model, discover.Seeking) discover.Sought
	heard []string
}

func (s *seekerStandIn) Place(context.Context, stories.Model, discover.Seeking) (discover.Placed, error) {
	return discover.Placed{}, nil
}

func (s *seekerStandIn) Seek(_ context.Context, m stories.Model, of discover.Seeking) (discover.Sought, error) {
	s.heard = append(s.heard, "sought")
	return s.seek(m, of), nil
}

func (s *seekerStandIn) Answered(key string) error {
	s.heard = append(s.heard, "answered "+key)
	return nil
}

func (s *seekerStandIn) Told(key string) error {
	s.heard = append(s.heard, "told "+key)
	return nil
}

// A question research leaves open is searched for on the web inside its
// run: the page found is read in that run, the drafts are written once
// from its answer too, the window hears the step, and the answer and the
// draft that told it are counted for Searches.
func TestResearchReadsWhatItsSearchFound(t *testing.T) {
	const page = "https://github.com/foundation/grants/pull/7"
	for _, told := range []bool{true, false} {
		t.Run(fmt.Sprint(told), func(t *testing.T) {
			s, idle, _ := todayWith(t)
			collected(t, s, idle)
			before, err := s.Today()
			if err != nil {
				t.Fatal(err)
			}
			out := before.LeftOut[0].ID
			if err := s.store.data.UpdateOpen(before.Brief, func(b *istore.Brief) error {
				for i := range b.Stories {
					if b.Stories[i].ID == out {
						b.Stories[i].Research = &istore.Research{Runs: 1, Questions: []istore.Question{{ID: 1, Text: "Who pays for the rollup?", Own: true, State: istore.QuestionDead, Pages: 2, Dead: 2}}}
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			seeker := &seekerStandIn{seek: func(m stories.Model, of discover.Seeking) discover.Sought {
				if m == nil || of.Story.ID != out || of.News.IsZero() || len(of.Open) != 2 || !of.Open[0].Reason || of.Open[1].ID != 1 {
					t.Errorf("sought for %+v, want the reason of the story and the one question left open", of.Open)
				}
				of.Asks()
				return discover.Sought{Question: 1, Key: "gap 1", Links: []string{page}}
			}}
			s.seeker = seeker
			s.pages = func(_ context.Context, link string) (istore.Linked, error) {
				if link != page {
					return istore.Linked{}, errors.New("not found")
				}
				return istore.Linked{Title: "Rollup grant", Text: "The foundation pays the rollup $12 million a year."}, nil
			}
			s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
				switch {
				case strings.Contains(a.Schema, `"line"`):
					if strings.Contains(a.User, "The foundation pays") {
						return `{"facts":[{"line":1,"answers":[1]}],"links":[],"note":"who pays"}`, nil
					}
					return `{"facts":[],"links":[],"note":"nothing"}`, nil
				case strings.Contains(a.Schema, `"maker"`):
					return `{"maker":""}`, nil
				case strings.Contains(a.Schema, `"open"`):
					if strings.Contains(a.User, "1. The foundation pays") {
						return `{"open":[{"question":1,"says":"The foundation, $12 million a year","facts":[1],"links":[]}],"own":[]}`, nil
					}
					return `{"open":[],"own":[]}`, nil
				case strings.Contains(a.Schema, `"drafts"`) && told:
					return `{"drafts":[{"headline":"Rollup cuts fees","blurb":"The rollup cuts its fees for everyone who uses it, and the foundation pays $12 million a year so that it can. Users of the network see the lower fees at once, with no change to the apps they use every day on it and no step of their own."}]}`, nil
				}
				return standInModel(ctx, a)
			}
			var steps []string
			s.tell = emitterFunc(func(name string, data ...any) bool {
				if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) && r.Step != "" && !slices.Contains(steps, r.Step) {
					steps = append(steps, r.Step)
				}
				return true
			})
			if _, err := s.Research(out); err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(steps, research.StepSearching) {
				t.Errorf("the window heard %q, not that the web was searched", steps)
			}
			story, _, err := s.storyOf(before.Brief, out)
			if err != nil {
				t.Fatal(err)
			}
			if q := story.Research.Questions[0]; q.State != istore.QuestionAnswered || story.Research.Runs != 2 {
				t.Errorf("after run %d the question is %+v, want it answered in the run that searched", story.Research.Runs, q)
			}
			want := []string{"sought", "answered gap 1"}
			if told {
				want = append(want, "told gap 1")
			}
			if !slices.Equal(seeker.heard, want) {
				t.Errorf("the finder heard %q, want %q", seeker.heard, want)
			}
		})
	}
}

// What the briefs taught reaches a run, and the log says it once: a site
// that refused two pages of another story is asked for none of this one's.
func TestResearchLearnsFromTheBriefsAndLogsIt(t *testing.T) {
	_, lines := testLog(t)
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	before := mustToday(t, s)
	id := before.LeftOut[0].ID
	if err := s.store.data.UpdateBrief(before.Brief, func(b *istore.Brief) error {
		b.Stories = append(b.Stories, istore.Story{ID: "walled", Headline: "Another story", Research: &istore.Research{Trail: []istore.Read{
			{Link: "https://wall.example/1", At: testNow, Refused: true}, {Link: "https://wall.example/2", At: testNow.Add(time.Minute), Refused: true},
			// Six days before by the app's clock, so asked again.
			{Link: "https://rested.example/1", At: testNow.AddDate(0, 0, -6), Refused: true}, {Link: "https://rested.example/2", At: testNow.AddDate(0, 0, -6), Refused: true}}}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, items, err := s.storyOf(before.Brief, id)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var asked []string
	s.pages = func(_ context.Context, link string) (istore.Linked, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, link)
		if link != items[0].URL {
			return istore.Linked{}, errors.New("not found")
		}
		return istore.Linked{Title: "The rollup", Text: "The rollup cuts its fees.", Links: []string{"https://wall.example/3", "https://x.com/dev/status/2", "https://x.com/dev/status/1"}, Said: []string{"[a wall]", "Follow us [here]", before.LeftOut[0].Headline + " [as the team said]"}}, nil
	}
	ask := s.askModel
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.User, "https://x.com/dev/status/1\n") && strings.Contains(a.Schema, `"links"`) {
			return `{"facts":[],"links":[{"n":1,"for":[1]},{"n":2,"for":[1]},{"n":3,"for":[1]}],"note":"the item"}`, nil
		}
		return ask(ctx, a)
	}
	for range 2 {
		if _, err := s.Research(id); err != nil {
			t.Fatal(err)
		}
		s.researchRuns.Wait()
	}
	mu.Lock()
	defer mu.Unlock()
	if slices.Contains(asked, "https://wall.example/3") || !slices.Contains(asked, "https://x.com/dev/status/1") {
		t.Errorf("asked for %q, want the post and nothing of the site left alone", asked)
	}
	// Two posts' addresses say nothing, so what the page says of them tells
	// which is about the news.
	story, _, err := s.storyOf(before.Brief, id)
	if err != nil {
		t.Fatal(err)
	}
	at := func(link string) int {
		return slices.IndexFunc(story.Research.Trail, func(r istore.Read) bool { return r.Link == link })
	}
	if at("https://x.com/dev/status/1") > at("https://x.com/dev/status/2") {
		t.Errorf("read %+v, want the post on the news first", story.Research.Trail)
	}
	const msg = "the briefs taught research which pages pay off"
	// The research the collection started knew of nothing yet.
	said := slices.DeleteFunc(lines(), func(l map[string]any) bool { return l["msg"] != msg || len(l["sites_left"].([]any)) == 0 })
	if len(said) != 1 {
		t.Fatalf("the log says %d times that a site is left alone, want once: %v", len(said), said)
	}
	has(t, said[0], map[string]any{"sites_left": []any{"wall.example"}})
}

// What came of the questions other stories asked reaches a run: how often one of its
// kind paid off is among what the choice kept says of each question raised.
func TestResearchGoesByWhatCameOfOtherQuestions(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.memory = &memory.Memory{Store: s.store.data}
	collected(t, s, idle)
	before := mustToday(t, s)
	id := before.LeftOut[0].ID
	found := &istore.Research{Facts: []istore.Fact{{ID: 1, Quote: "The rollup cuts its fees.", Page: "https://rollup.example"}}}
	paid := istore.Question{ID: 1, Text: "Who audited the bridge?", Own: true, State: istore.QuestionAnswered, Best: 1, Sure: 1}
	if err := s.store.data.UpdateBrief(before.Brief, func(b *istore.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == id {
				b.Stories[i].Research = found
			}
		}
		b.Stories = append(b.Stories, istore.Story{ID: "asked", Headline: "Another story", Research: &istore.Research{
			Questions: []istore.Question{paid, {ID: 2, Text: "How much was lost?", Own: true, State: istore.QuestionDead}},
			Facts:     []istore.Fact{{ID: 1, Quote: "Two firms looked at it.", Page: "https://audits.example"}}}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	story, err := s.store.data.Brief(before.Brief)
	if err != nil {
		t.Fatal(err)
	}
	asked := story.Stories[len(story.Stories)-1].Research.Questions
	if err := s.store.data.AddChoices(before.Brief, []istore.Choice{{Kind: istore.ChoiceWorth, About: "asked", Way: 4, Took: []int{1, 2}, Best: 1, By: istore.ChosenByWeights,
		Of: []string{istore.AskedOf("asked", asked[0]), istore.AskedOf("asked", asked[1])}, Hints: [][]float64{{0, 0, 0, 0, 0, 0, 0, 0}, {0, 0, 0, 1, 0, 0, 0, 0}}}}); err != nil {
		t.Fatal(err)
	}
	ask := s.askModel
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"own"`) {
			from := regexp.MustCompile(`(?m)^Facts by id:\n(\d+)\.`).FindStringSubmatch(a.User)
			if from == nil {
				return `{"open":[],"own":[]}`, nil
			}
			return fmt.Sprintf(`{"open":[],"own":[{"text":"Who runs the sequencer of the rollup?","serves":1,"from":%s,"guess":"","links":[]}]}`, from[1]), nil
		}
		return ask(ctx, a)
	}
	if _, err := s.Research(id); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	kept, err := s.store.data.Choices(before.Brief)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(kept, func(c istore.Choice) bool { return c.Kind == istore.ChoiceWorth && c.About == id })
	if at < 0 {
		t.Fatalf("no choice of the questions of %s among %+v", id, kept)
	}
	if h := kept[at].Hints[0]; h[len(h)-1] <= 0 {
		t.Errorf("the hints are %v, and the last knows nothing of other questions that ask who", h)
	}
}

// marking is a reading model that is sure of each of answers where a sentence has it, and
// of nothing in any other.
func marking(answers ...string) stories.Read {
	return func(_ context.Context, _ string, sentences []string) ([]reader.Mark, error) {
		out := make([]reader.Mark, len(sentences))
		for i, s := range sentences {
			for _, words := range answers {
				if at := strings.Index(s, words); at >= 0 {
					out[i] = reader.Mark{From: at, To: at + len(words), Sure: 0.9}
				}
			}
		}
		return out, nil
	}
}

// A note written on a story before its first Research steers it to the
// drafts: the web is searched for what the note asks before anything else,
// the page found is read in that run, and the drafts are asked to tell its
// answer, every one of them. Where no page has one, the pane says so, but
// for what the news means for Ethereum, which the share the collection read
// answers.
// "I make a note for that story, I research, and then my note, based on the
// drafts that I see generated, is completely ignored", report of 25
// December 2026.
func TestANoteWrittenBeforeResearchReachesTheDrafts(t *testing.T) {
	const page, asks = "https://github.com/foundation/grants/pull/7", "Who pays for the rollup?"
	for _, by := range []string{"a page", "a share", "nothing", "a page on something else"} {
		t.Run(by, func(t *testing.T) {
			found, kind := strings.HasPrefix(by, "a page"), "other"
			if by == "a share" {
				kind = "ethereum"
			}
			s, idle, _ := todayWith(t)
			collected(t, s, idle)
			before, err := s.Today()
			if err != nil {
				t.Fatal(err)
			}
			if err := s.store.data.UpdateOpen(before.Brief, func(b *istore.Brief) error {
				b.Shares = []istore.Share{{Subject: istore.ShareStablecoins, Ethereum: 46.7, By: "DefiLlama"}}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			out := before.LeftOut[0].ID
			const note = "Interesting, but only if we can say who pays for it."
			if err := s.Note(before.Brief, out, note); err != nil {
				t.Fatal(err)
			}
			s.seeker = &seekerStandIn{seek: func(_ stories.Model, of discover.Seeking) discover.Sought {
				// A share answers it, so no page is looked for.
				if len(of.Open) == 0 || (of.Open[0].Note && of.Open[0].Text == asks) != (by != "a share") {
					t.Errorf("sought for %+v, want what the note asks first where nothing answers it yet", of.Open)
				}
				of.Asks()
				if !found {
					return discover.Sought{}
				}
				return discover.Sought{Question: of.Open[0].ID, Key: "gap 1", Links: []string{page}}
			}}
			s.pages = func(_ context.Context, link string) (istore.Linked, error) {
				if link != page {
					return istore.Linked{}, errors.New("not found")
				}
				return istore.Linked{Title: "Rollup grant", Text: "The foundation pays the rollup $12 million a year."}, nil
			}
			// The page's sentence is tied to the question in both, and only where it
			// is no answer is the reading model sure of no words in it.
			s.marks = marking()
			if by == "a page" {
				s.marks = marking("The foundation")
			}
			var drafting []string
			s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
				switch {
				case strings.Contains(a.Schema, `"subject"`):
					return `{"questions":[{"words":"who pays for it","question":"` + asks + `","subject":["rollup"],"asks":"` + kind + `"}],"part":"stablecoins"}`, nil
				case strings.Contains(a.Schema, `"line"`) && !strings.Contains(a.Schema, `"kind"`):
					if strings.Contains(a.User, "The foundation pays") {
						n := regexp.MustCompile(`(?m)^(\d+)\. ` + regexp.QuoteMeta(asks)).FindStringSubmatch(a.User)
						if n == nil {
							t.Errorf("the page is not asked what the note asks:\n%s", a.User)
							return `{"facts":[],"links":[],"note":"nothing"}`, nil
						}
						return `{"facts":[{"line":1,"answers":[` + n[1] + `]}],"links":[],"note":"who pays"}`, nil
					}
					return `{"facts":[],"links":[],"note":"nothing"}`, nil
				case strings.Contains(a.Schema, `"maker"`):
					return `{"maker":""}`, nil
				case strings.Contains(a.Schema, `"open"`):
					return `{"open":[],"own":[]}`, nil
				case strings.Contains(a.Schema, `"drafts"`):
					drafting = append(drafting, a.User)
				}
				return standInModel(ctx, a)
			}
			if _, err := s.Research(out); err != nil {
				t.Fatal(err)
			}
			if len(drafting) == 0 {
				t.Fatal("nothing was drafted")
			}
			answer := "What answers Tim's note. It asks: " + asks + "\n- (repository) \"The foundation pays the rollup $12 million a year.\""
			if by == "a share" {
				answer = "What answers Tim's note, as of 1 January 0001: Of the value held in stablecoins, Ethereum has 47 %"
			}
			answered := by == "a page" || by == "a share"
			told := "Its answer: The foundation pays the rollup $12 million a year."
			if by == "a share" {
				told = "Its answer: Of the value held in stablecoins, Ethereum has 47 %"
			}
			for _, ask := range drafting {
				if !strings.Contains(ask, "Tim asks for new drafts: "+note) || strings.Contains(ask, answer) != answered || strings.Contains(ask, told) != answered {
					t.Errorf("the drafts are asked\n%s\nwant the note, and its answer for every draft to tell %v", ask, answered)
				}
			}
			story, err := s.Story(out)
			if err != nil {
				t.Fatal(err)
			}
			says := map[string]string{"a page": "The foundation pays the rollup $12 million a year.", "a share": "Of the value held in stablecoins, Ethereum has 47 %, as DefiLlama counts it."}
			short := map[string]string{"a page": "The foundation", "a share": "Ethereum 47 % of stablecoins"}
			if got := slices.DeleteFunc(story.Research.Runs[0].Steps, func(s istore.Step) bool { return s.What != istore.StepAnswer }); len(got) != 1 || got[0].Words != asks || got[0].Found != answered || got[0].Answer != says[by] || got[0].Short != short[by] {
				t.Errorf("the run says of the note %+v, want %q answered with %q and in brief %q", got, asks, says[by], short[by])
			}
		})
	}
}

// Research compares the links it saw with the story's news before it opens
// one, a post by what the page says around its link, since its address says
// nothing.
func TestResearchComparesALinkByWhatThePageSaysOfIt(t *testing.T) {
	s, idle, _ := todayWith(t)
	// An earlier story to compare this one to.
	sent, err := s.store.data.NewBrief(testNow.Add(-72*time.Hour), testNow.Add(-96*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(sent.ID, func(b *istore.Brief) error {
		b.Stories = []istore.Story{{ID: "fees", Drafts: []istore.Draft{{Headline: "Rollup cuts fees again", Blurb: "The rollup cuts fees once more."}}}}
		b.Order, b.Step = []string{"fees"}, istore.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	collected(t, s, idle)
	before := mustToday(t, s)
	id := before.LeftOut[0].ID
	_, items, err := s.storyOf(before.Brief, id)
	if err != nil {
		t.Fatal(err)
	}
	s.pages = func(_ context.Context, link string) (istore.Linked, error) {
		if link != items[0].URL {
			return istore.Linked{}, errors.New("not found")
		}
		return istore.Linked{Title: "The rollup", Text: "The rollup cuts its fees.", Links: []string{"https://x.com/dev/status/1"}, Said: []string{"The team [said how]"}}, nil
	}
	// The model is started once for all a research asks it, and is gone
	// before the drafts, which need the memory.
	var mu sync.Mutex
	var asked []string
	starts, running, beside := 0, 0, 0
	ask := s.askModel
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.User, "1. https://x.com/dev/status/1\n") && strings.Contains(a.Schema, `"links"`) {
			return `{"facts":[],"links":[{"n":1,"for":[1]}],"note":"the item"}`, nil
		}
		if strings.Contains(a.Schema, `"drafts"`) {
			mu.Lock()
			beside += running
			mu.Unlock()
		}
		return ask(ctx, a)
	}
	s.holdEmbed = func(context.Context) (stories.Embed, func(), error) {
		mu.Lock()
		defer mu.Unlock()
		starts++
		running++
		return func(_ context.Context, texts []string) ([][]float32, error) {
				mu.Lock()
				asked = append(asked, texts...)
				mu.Unlock()
				out := make([][]float32, len(texts))
				for i := range texts {
					out[i] = []float32{1, 0}
				}
				return out, nil
			}, func() {
				mu.Lock()
				defer mu.Unlock()
				running--
			}, nil
	}
	if _, err := s.Research(id); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	mu.Lock()
	defer mu.Unlock()
	if starts != 1 || running != 0 || beside != 0 {
		t.Errorf("the embedding model started %d times, %d run after the research and %d drafts were asked for beside it, want one start, gone before the drafts", starts, running, beside)
	}
	if !slices.ContainsFunc(asked, func(text string) bool { return strings.HasPrefix(text, stories.SameEvent("")) }) {
		t.Errorf("the same start was asked about %q, not about the earlier stories", asked)
	}
	if want := "x.com dev status 1 The team [said how]"; !slices.Contains(asked, want) {
		t.Errorf("the embedding model was asked about %q, want %q among them", asked, want)
	}
}

// llamaLists answers DefiLlama's two lists and nothing else, and says what it
// was asked for.
type llamaLists struct {
	mu    sync.Mutex
	asked []string
}

func (l *llamaLists) RoundTrip(r *http.Request) (*http.Response, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, r.URL.Path)
	doc := map[string]string{
		"/protocols": `[{"name":"Kleros","slug":"kleros","category":"Services","url":"https://kleros.example","description":"The best there is. An arbitration service."}]`,
		"/hacks":     `[{"date":1736294400,"name":"Kleros","amount":26400000}]`,
	}[r.URL.Path]
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(doc)), Request: r}, nil
}

// Research in the app looks a project nobody explains and a hack nobody dates
// up in DefiLlama's lists, and the drafts are told what the project is.
func TestResearchLooksInDefiLlamasLists(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	lists := &llamaLists{}
	s.index.Client = &http.Client{Transport: lists}
	before := mustToday(t, s)
	out := before.LeftOut[0].ID
	const headline = "A hacker drained $26 million from Kleros"
	if err := s.store.data.UpdateOpen(before.Brief, func(b *istore.Brief) error {
		for i := range b.Items {
			b.Items[i].Title, b.Items[i].Text, b.Items[i].Links = headline, "The hacker drained $26 million from Kleros at night.", []string{"https://docs.kleros.example/plan"}
		}
		for i := range b.Stories {
			if b.Stories[i].ID == out {
				b.Stories[i].Headline = headline
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.pages = func(context.Context, string) (istore.Linked, error) {
		return istore.Linked{Title: "The plan of Kleros", Text: "Kleros was drained at night by one hacker."}, nil
	}
	var mu sync.Mutex
	drafts, days := "", ""
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.Contains(a.Schema, `"line"`):
			return `{"facts":[{"line":1,"answers":[1]}],"links":[],"note":"it"}`, nil
		case strings.Contains(a.User, "The days its pages name:\n"):
			days = a.User
		case strings.Contains(a.Schema, `"drafts"`):
			drafts = a.User
		}
		return standInModel(ctx, a)
	}
	if _, err := s.Research(out); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(drafts, "DefiLlama lists the project Kleros in its category Services. It says of itself: An arbitration service.") {
		t.Errorf("the lists were asked for %v, and the drafts are not told what Kleros is:\n%s", lists.asked, drafts)
	}
	if !strings.Contains(days, "DefiLlama lists the hack of Kleros on 8 January 2025, with $26.4 million taken.") {
		t.Errorf("the lists were asked for %v, and the day of the hack is asked from %q", lists.asked, days)
	}
}
