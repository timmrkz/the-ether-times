package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/brief"
	"ethertimes/internal/collect"
	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// twoPosts is a feed with two posts about different news.
type twoPosts struct{}

func (twoPosts) Read(_ context.Context, req sources.Request) (sources.Result, error) {
	return sources.Result{Items: []istore.Item{
		{ID: "feed:1", Title: "Devnet goes live", Text: "Devnet goes live on Monday with every client on it.", URL: "https://example.org/devnet", At: req.Since, Kind: "article"},
		{ID: "feed:2", Title: "Rollup cuts fees", Text: "Rollup cuts fees by half after the blob change.", URL: "https://example.org/fees", At: req.Since, Kind: "article"},
	}}, nil
}

// standInModel answers as the local model would: the devnet judged 4 in
// protocol, which the judge proposes, and the rollup 3.
func standInModel(_ context.Context, a stories.Ask) (string, error) {
	switch {
	case strings.Contains(a.Schema, `"news"`):
		return `{"news":1}`, nil
	case strings.Contains(a.Schema, `"drafts"`):
		return `{"drafts":[{"headline":"Devnet date set","blurb":"The core developers set the date of the first devnet of the next fork, where every client team runs the upgrade together on a short-lived network to find bugs in how they agree before any public testnet sees the change."}]}`, nil
	}
	if strings.Contains(a.User, "Rollup") {
		return `{"chain":"","section":"protocol","score":3}`, nil
	}
	return `{"chain":"","section":"protocol","score":4}`, nil
}

// collected collects the two posts, and takes the devnet into the brief
// as Tim does on Today, its drafts written after the act, and the rollup
// left in Rejected.
func collected(t *testing.T, s *EtherTimes, idle chan Collecting) {
	t.Helper()
	s.Collect()
	if end := ended(t, s, idle); end.Last == nil || end.Last.Error != "" {
		t.Fatalf("ended %+v", end.Last)
	}
	td, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(td.LeftOut, func(r review.Row) bool { return strings.HasPrefix(r.Headline, "Devnet") })
	if i < 0 {
		t.Fatalf("no devnet in Rejected: %+v", td.LeftOut)
	}
	if _, err := s.TakeIn(td.LeftOut[i].ID); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
}

// todayWith is the app with the two posts to collect and the stand-in
// model, Today told to the window, and what Collect said.
func todayWith(t *testing.T) (*EtherTimes, chan Collecting, func() []review.Today) {
	t.Helper()
	s, _, _, idle := collectingWith(t, twoPosts{})
	// The research an act started in the background ends before the
	// test does.
	t.Cleanup(s.researchRuns.Wait)
	s.review = &review.Review{Store: s.store.data, OnX: s.xOn}
	s.askModel = standInModel
	s.collecting.editor = s.editor
	s.collecting.changed = s.storiesChanged
	var mu sync.Mutex
	var told []review.Today
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if name == string(todayEvent) {
			mu.Lock()
			told = append(told, data[0].(review.Today))
			mu.Unlock()
		}
		return true
	})
	return s, idle, func() []review.Today {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(told)
	}
}

// dayOfNews gives three pieces of news of the hour before, told once,
// twice and three times. The judge scores them the same, so the more
// often told is the better.
type dayOfNews struct{}

func (dayOfNews) Read(context.Context, sources.Request) (sources.Result, error) {
	var out []istore.Item
	for i, title := range []string{"Wallet adds a theme", "Lender opens in Spain", "Mainnet doubles its gas limit"} {
		for told := range i + 1 {
			it := istore.Item{ID: fmt.Sprintf("feed:%d-%d", i, told), Title: title, URL: fmt.Sprintf("https://example.org/%d/%d", i, told), At: testNow.Add(-time.Hour), Kind: "article"}
			if told > 0 {
				it.Links = []string{fmt.Sprintf("https://example.org/%d/%d", i, told-1)}
			}
			out = append(out, it)
		}
	}
	return sources.Result{Items: out}, nil
}

// What a Collect takes into the brief starts with the best story, and
// still does once the app has researched and drafted them all: each
// landing on top of the one before put the best last.
func TestTheBestOfACollectStaysFirstOnceItIsDrafted(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.collecting.collector.Kinds = collect.Kinds{istore.KindFeed: {Reader: dayOfNews{}}}
	s.collecting.queue = s.afterCollect
	if err := s.store.data.Update(func(d *istore.Data) error {
		return d.SetSetting(stories.StoryCountMin, json.RawMessage("2"), testNow)
	}); err != nil {
		t.Fatal(err)
	}
	// Both are researched at once, and the lender's waits for the other
	// to land, so the best always lands first.
	s.researchTurn.room = func() int { return 2 }
	landed := make(chan struct{})
	var once sync.Once
	s.tell = emitterFunc(func(_ string, data ...any) bool {
		if r, ok := firstOf[Researching](data); ok && r.Done {
			once.Do(func() { close(landed) })
		}
		return true
	})
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if !strings.Contains(a.Schema, `"score"`) && strings.Contains(a.User, "Lender") {
			<-landed
		}
		return standInModel(ctx, a)
	}
	s.Collect()
	ended(t, s, idle)
	s.researchRuns.Wait()
	now := mustToday(t, s)
	b, err := s.store.data.Brief(now.Brief)
	if err != nil {
		t.Fatal(err)
	}
	// Drafted, a row wears its draft's headline, so each is told by its
	// story's own.
	var got []string
	for _, r := range now.InBrief {
		if !r.Drafted {
			t.Errorf("a row of the brief is not drafted: %+v", r)
		}
		for _, st := range b.Stories {
			if st.ID == r.ID {
				got = append(got, st.Headline)
			}
		}
	}
	if want := []string{"Mainnet doubles its gas limit", "Lender opens in Spain"}; !slices.Equal(got, want) {
		t.Errorf("the brief starts with %q, want %q", got, want)
	}
}

// After a collection the stories are grouped and judged, and Today shows
// them all in Rejected, the judge's best first, and nothing in the
// brief, told to the window as it goes. Taken in, a story is drafted.
func TestAfterACollectionTodayShowsTheStoriesDecided(t *testing.T) {
	s, idle, told := todayWith(t)
	var stages []string
	var mu sync.Mutex
	inner := s.collecting.told
	s.collecting.told = func(c Collecting) {
		mu.Lock()
		if c.Stage != "" && !slices.Contains(stages, c.Stage) {
			stages = append(stages, c.Stage)
		}
		mu.Unlock()
		inner(c)
	}
	s.Collect()
	end := ended(t, s, idle)
	if end.Last == nil || end.Last.Error != "" || end.Last.NoModel {
		t.Fatalf("ended %+v", end.Last)
	}
	mu.Lock()
	if !slices.Equal(stages, []string{stories.StageGroup, stories.StageJudge}) {
		t.Errorf("Collect said the stages %v", stages)
	}
	mu.Unlock()
	today, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	if len(today.InBrief) != 0 || len(today.LeftOut) != 2 || today.LeftOut[0].Headline != "Devnet goes live" {
		t.Errorf("Today %+v", today)
	}
	if len(told()) == 0 {
		t.Error("the window was never told Today")
	}
	if _, err := s.TakeIn(today.LeftOut[0].ID); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	if today, err = s.Today(); err != nil || len(today.InBrief) != 1 || today.InBrief[0].Headline != "Devnet date set" || !today.InBrief[0].Drafted {
		t.Errorf("Today after the devnet was taken in %+v, %v", today, err)
	}
}

// Every act on Today gives Today as it is after it, and Undo and Redo
// take it back and do it again. The answer is all the window gets of it,
// see TestAnActIsAnsweredAndNotTold.
func TestAnActOnTodayIsShownAndUndone(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	before, _ := s.Today()
	out := before.LeftOut[0].ID
	after, err := s.TakeIn(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.InBrief) != 2 || !after.Undo {
		t.Errorf("after the take in %+v", after)
	}
	// The story taken in is researched and drafted, as Research does,
	// with no act of its own, so Undo takes back the take in.
	s.researchRuns.Wait()
	undone, err := s.UndoAct()
	if err != nil || len(undone.InBrief) != 1 || !undone.Redo {
		t.Errorf("undone %+v, err %v", undone, err)
	}
	redone, err := s.RedoAct()
	if err != nil || len(redone.InBrief) != 2 {
		t.Errorf("redone %+v, err %v", redone, err)
	}
	story, err := s.Story(out)
	if err != nil || len(story.Items) != 1 || story.Items[0].Title != "Rollup cuts fees" {
		t.Errorf("story %+v, err %v", story, err)
	}
}

// A merge of two stories by a drop, its Undo and Redo, and a split by a
// drag each write a line to the app's log with the ids of the stories
// and none of their words, so a report says when they were made and
// taken back, see issue 135. The log is the app's one log, so this test runs alone.
func TestAMergeAndItsUndoAreInTheLog(t *testing.T) {
	_, read := testLog(t)
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	td, err := s.Today()
	if err != nil || len(td.InBrief) != 1 || len(td.LeftOut) != 1 {
		t.Fatalf("Today %+v, %v, want a story in the brief and one in Rejected", td, err)
	}
	keep, gone := td.InBrief[0].ID, td.LeftOut[0].ID
	press := "a41"
	theLog.act.Store(&press)
	if _, err := s.Merge(keep, gone); err != nil {
		t.Fatal(err)
	}
	// The merge has the judge read the story again, which ends first.
	ended(t, s, idle)
	if _, err := s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RedoAct(); err != nil {
		t.Fatal(err)
	}
	merged, err := s.Story(keep)
	if err != nil || len(merged.Items) != 2 {
		t.Fatalf("merged story %+v, %v, want both sources", merged, err)
	}
	item := merged.Items[1].ID
	if _, err := s.Split(keep, item, ""); err != nil {
		t.Fatal(err)
	}
	ended(t, s, idle)
	lines := read()
	var kept []string
	for _, l := range lines {
		if l["from"] == "decisions" {
			kept = append(kept, fmt.Sprint(l["did"]))
		}
	}
	// The app took the first story in by itself, before all of them.
	if want := []string{"take_in", "merge", "undo", "redo", "split"}; !slices.Equal(kept, want) {
		t.Errorf("the acts kept are %v, want %v", kept, want)
	}
	has(t, find(lines, "an act was undone"), map[string]any{"from": "today", "act": press, "step": "merge", "story": keep, "gone": gone})
	has(t, find(lines, "an act was done again"), map[string]any{"from": "today", "act": press, "step": "merge", "story": keep, "gone": gone})
	for _, l := range lines {
		if from := fmt.Sprint(l["from"]); from != "today" && from != "decisions" {
			continue
		}
		for _, words := range []string{"Devnet", "Rollup"} {
			if strings.Contains(fmt.Sprint(l), words) {
				t.Errorf("a line of Today holds a story's words: %v", l)
			}
		}
	}
}

// twoSourced is the app with one story in the brief of both posts collected, its
// drafts written, and the brief and the IDs of the story and of its sources, the
// one that heads it first.
func twoSourced(t *testing.T) (s *EtherTimes, idle chan Collecting, brief, id string, items []string) {
	t.Helper()
	s, idle, _ = todayWith(t)
	collected(t, s, idle)
	td, err := s.Today()
	if err != nil || len(td.InBrief) != 1 || len(td.LeftOut) != 1 {
		t.Fatalf("Today %+v, %v, want a story in the brief and one in Rejected", td, err)
	}
	id = td.InBrief[0].ID
	if _, err := s.Merge(id, td.LeftOut[0].ID); err != nil {
		t.Fatal(err)
	}
	ended(t, s, idle)
	st, err := s.Story(id)
	if err != nil || len(st.Items) != 2 || len(st.Cards) == 0 {
		t.Fatalf("story %+v, %v, want two sources and drafts", st, err)
	}
	return s, idle, td.Brief, id, []string{st.Items[0].ID, st.Items[1].ID}
}

// The source a story in the brief was drafted from is taken out: the story, with
// no draft left, is researched and drafted by itself from the source it has, as
// one taken in is. Undo gives it the drafts it had.
func TestAStoryWhoseDraftsWentWithASourceIsResearchedAgain(t *testing.T) {
	s, idle, brief, id, items := twoSourced(t)
	told := func() (heads []string) {
		b, err := s.store.data.Brief(brief)
		if err != nil {
			t.Fatal(err)
		}
		for _, st := range b.Stories {
			if st.ID == id {
				for _, d := range st.Drafts {
					heads = append(heads, d.Headline)
				}
			}
		}
		return heads
	}
	// Drafts that tell only the source taken out, in its own words.
	if err := s.store.data.UpdateBrief(brief, func(b *istore.Brief) error {
		at := slices.IndexFunc(b.Items, func(it istore.Item) bool { return it.ID == items[0] })
		for i := range b.Stories {
			if b.Stories[i].ID == id {
				b.Stories[i].Drafts = []istore.Draft{{Headline: "Of the wrong source", Blurb: b.Items[at].Title + " " + b.Items[at].Text}}
				b.Stories[i].Round, b.Stories[i].Picked = 0, 0
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Split(id, items[0], review.GroupLeftOut); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	ended(t, s, idle)
	if got := told(); len(got) == 0 || slices.Contains(got, "Of the wrong source") {
		t.Errorf("drafts %q, want new ones, without the source's", got)
	}
	if _, err := s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	if got := told(); !slices.Equal(got, []string{"Of the wrong source"}) {
		t.Errorf("undone: drafts %q, want those it had", got)
	}
}

// A source taken out while its story is researched ends that research, which
// read on from it, and one takes its place that reads what the story has left.
// The research held is on the page of the source that stays, which none read yet.
func TestResearchStartsAgainWithoutASourceTakenOut(t *testing.T) {
	s, idle, brief, id, items := twoSourced(t)
	b, err := s.store.data.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	gone := b.Items[slices.IndexFunc(b.Items, func(it istore.Item) bool { return it.ID == items[0] })].Title
	asked := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	var after []string
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		first := false
		if strings.Contains(a.Schema, `"line"`) {
			once.Do(func() { first = true })
			mu.Lock()
			after = append(after, a.System+a.User)
			mu.Unlock()
		}
		if first {
			// The first research is held until the split ends it.
			mu.Lock()
			after = nil
			mu.Unlock()
			close(asked)
			<-ctx.Done()
			return "", ctx.Err()
		}
		return standInModel(ctx, a)
	}
	pressed := make(chan error, 1)
	go func() { _, err := s.Research(id); pressed <- err }()
	<-asked
	if _, err := s.Split(id, items[0], ""); err != nil {
		t.Fatal(err)
	}
	if err := <-pressed; err != nil {
		t.Errorf("the research that gave way failed: %v", err)
	}
	s.researchRuns.Wait()
	ended(t, s, idle)
	mu.Lock()
	defer mu.Unlock()
	if len(after) == 0 {
		t.Fatal("no research took the place of the one that ended")
	}
	for _, a := range after {
		if strings.Contains(a, gone) {
			t.Errorf("research still reads the source taken out: %s", a)
		}
	}
}

// Write on a story in Rejected leaves it there, as Tim chose on 19
// December 2026, and marks it worked on the moment it is pressed, not
// once its drafts land: the model is asked with the story worked on
// already, and the window was told so. The mark is an act of its own,
// and a Write that fails keeps it. Z takes the mark back. A story
// Rejected holds has no drafts yet, and the first round of a story
// changes no draft it showed, so its redraft is no act to log or take
// back, as for a story of Tim's own, see #96. The drafting after an act,
// run while the Write runs, never drafts the story twice, and an act
// meanwhile asks nothing for it.
func TestDraftMarksAStoryWorkedOnAtThePress(t *testing.T) {
	for _, c := range []struct {
		name  string
		fails bool
	}{{"the drafts land", false}, {"the Write fails", true}} {
		t.Run(c.name, func(t *testing.T) {
			s, idle, told := todayWith(t)
			collected(t, s, idle)
			before, _ := s.Today()
			if len(before.LeftOut) != 1 {
				t.Fatalf("before the Write, Rejected holds %+v", before.LeftOut)
			}
			out := before.LeftOut[0].ID
			inRejected := func(t review.Today) bool {
				return slices.ContainsFunc(t.LeftOut, func(r review.Row) bool { return r.ID == out })
			}
			worked := func() bool {
				b, err := s.store.data.Brief(before.Brief)
				if err != nil {
					t.Error(err)
					return false
				}
				i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == out })
				return i >= 0 && b.Stories[i].Began > 0
			}
			var mu sync.Mutex
			var asks, twice int
			var askedIn, toldIn, meanwhile, pressed, actAsked bool
			var told0 int
			brief := before.Brief
			// A drafting that starts as the window is told the story
			// came in, run to its end.
			inner := s.tell
			s.tell = emitterFunc(func(name string, data ...any) bool {
				mu.Lock()
				gap := pressed && name == string(todayEvent)
				pressed = false
				if gap {
					meanwhile = true
				}
				mu.Unlock()
				if gap {
					s.collecting.redo()
					ended(t, s, idle)
					mu.Lock()
					meanwhile = false
					mu.Unlock()
				}
				return inner.Emit(name, data...)
			})
			s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
				if !strings.Contains(a.Schema, `"drafts"`) {
					return standInModel(ctx, a)
				}
				mu.Lock()
				asks++
				first, again := asks == 1, meanwhile
				if again {
					twice++
				}
				mu.Unlock()
				if again {
					return standInModel(ctx, a)
				}
				if first {
					now, err := s.Today()
					last := told()
					was := worked()
					mu.Lock()
					askedIn = err == nil && inRejected(now) && was
					toldIn = len(last) > 0 && inRejected(last[len(last)-1]) && len(last) > told0
					meanwhile = true
					mu.Unlock()
					// The drafting an act starts, run to its end while
					// this Write drafts.
					s.collecting.redo()
					ended(t, s, idle)
					mu.Lock()
					meanwhile = false
					mu.Unlock()
					// An act meanwhile asks nothing for the story.
					if now, err := s.Today(); err == nil {
						s.afterAct(now)
					}
					s.researchAsked.mu.Lock()
					actAsked = s.researchAsked.seen[brief+"/"+out]
					s.researchAsked.mu.Unlock()
				}
				if c.fails {
					return "", errors.New("the model is gone")
				}
				return standInModel(ctx, a)
			}
			told0 = len(told())
			mu.Lock()
			pressed = true
			mu.Unlock()
			if _, err := s.Redraft(out, "shorter"); (err != nil) != c.fails {
				t.Fatalf("the Write answered %v", err)
			}
			mu.Lock()
			if !askedIn || !toldIn {
				t.Errorf("the model was asked with the story worked on in Rejected %v, the window told so %v, want both", askedIn, toldIn)
			}
			if twice != 0 {
				t.Errorf("the drafting after an act asked for the story's drafts %d times while the Write wrote them", twice)
			}
			if actAsked {
				t.Error("an act while the Write wrote asked for the story's drafts")
			}
			mu.Unlock()
			// A Write that fails leaves the story worked on no more, see
			// review.Halted, so the next press goes over it.
			if now, _ := s.Today(); !inRejected(now) || worked() == c.fails {
				t.Fatalf("after the Write the story is not in Rejected, or worked on %v: %+v", worked(), now)
			}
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
			// Drafts that land place the story among those finished, an act
			// Z takes back before the press, see review.Redrafted.
			want := []string{istore.ActWork}
			if !c.fails {
				want = append(want, istore.ActRedraft)
			}
			if !slices.Equal(acts, want) {
				t.Errorf("logged %v, want %v", acts, want)
			}
			if st, err := s.Story(out); err != nil || (len(st.Cards) > 0) != !c.fails {
				t.Errorf("after the Write the story has %d cards, %v", len(st.Cards), err)
			}
			if !c.fails {
				if undone, err := s.UndoAct(); err != nil || !inRejected(undone) || !worked() {
					t.Errorf("the landing taken back, the story is not in Rejected or not worked on: %+v, %v", undone, err)
				}
			}
			undone, err := s.UndoAct()
			if err != nil || !inRejected(undone) || worked() {
				t.Errorf("the mark taken back, the story is not in Rejected or still worked on: %+v, %v", undone, err)
			}
		})
	}
}

// A setting the brief reads, changed in Settings, reaches Today at once:
// the window is told Today again with the new reading time cap, so the
// head of the preview says it without an act on a story first. Tim
// changed the cap on 12 December 2026 and Today kept saying 90 s.
func TestASettingChangedTellsTheWindowToday(t *testing.T) {
	s, idle, told := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	before := len(told())
	if err := s.SetEditorSetting(brief.SecondsSetting, "240"); err != nil {
		t.Fatal(err)
	}
	all := told()
	if len(all) != before+1 {
		t.Fatalf("the window was told Today %d times for the setting, want once", len(all)-before)
	}
	if got := all[len(all)-1]; got.Cap != 240 || got.Brief == "" {
		t.Errorf("the window was told the cap %d for the brief %q, want 240", got.Cap, got.Brief)
	}
	// A setting refused tells the window nothing.
	if err := s.SetEditorSetting(brief.SecondsSetting, " "); err == nil {
		t.Fatal("an empty reading time was saved")
	}
	if len(told()) != before+1 {
		t.Error("a refused setting told the window Today")
	}
}

// A story an act took into the brief is drafted once: when the model
// cannot word it, the next act does not ask again, and Collect does not
// run after every key.
func TestAStoryTheModelCannotDraftIsAskedOnce(t *testing.T) {
	s, idle, _ := todayWith(t)
	var mu sync.Mutex
	asked := 0
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.Schema, `"drafts"`) && strings.Contains(a.User, "Rollup") {
			mu.Lock()
			asked++
			mu.Unlock()
			return "no words fit", nil
		}
		return standInModel(ctx, a)
	}
	collected(t, s, idle)
	before, _ := s.Today()
	out := before.LeftOut[0].ID
	if _, err := s.TakeIn(out); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	mu.Lock()
	first := asked
	mu.Unlock()
	if first == 0 {
		t.Fatal("the story the act took in was never drafted")
	}
	if _, err := s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RedoAct(); err != nil {
		t.Fatal(err)
	}
	// Whatever the acts started ends before it is counted.
	s.researchRuns.Wait()
	if s.Collection().Running {
		t.Error("an act ran the work again for a story already asked for")
	}
	mu.Lock()
	defer mu.Unlock()
	if asked != first {
		t.Errorf("the model was asked %d times, then %d", first, asked)
	}
}

// restart forgets the collecting state, as the app does when it quits,
// and reads it back from ethertimes.json opened again, as it does when
// it starts.
func restart(t *testing.T, s *EtherTimes) {
	t.Helper()
	again, err := istore.Open(s.store.files, s.store.dir, testClock)
	if err != nil {
		t.Fatal(err)
	}
	s.collecting.mu.Lock()
	s.collecting.state = Collecting{}
	s.collecting.mu.Unlock()
	s.collecting.atStart(again)
}

// countedReads is the two posts, counting how often the source is read.
type countedReads struct{ reads *int }

func (c countedReads) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	*c.reads++
	return twoPosts{}.Read(ctx, req)
}

// Work on the stories stopped by hand is carried on by Continue, which
// reads no source again, since that would spend the budget of the paid
// ones for nothing.
func TestContinueAfterAStopInTheStoriesReadsNoSource(t *testing.T) {
	reads := 0
	s, _, _, idle := collectingWith(t, countedReads{&reads})
	s.review = &review.Review{Store: s.store.data}
	asked := make(chan struct{})
	var once sync.Once
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		hold := false
		if strings.Contains(a.Schema, `"score"`) {
			once.Do(func() { hold = true })
		}
		if hold {
			close(asked)
			<-ctx.Done()
			return "", ctx.Err()
		}
		return standInModel(ctx, a)
	}
	s.collecting.editor = s.editor
	s.Collect()
	<-asked
	s.StopCollecting()
	end := ended(t, s, idle)
	if end.Last == nil || !end.Last.Stopped || end.Last.StoppedIn != stories.StageJudge {
		t.Fatalf("after Stop in the judging it says %+v", end.Last)
	}
	// The app starts again: Collect still says Continue, issue #44.
	restart(t, s)
	if got := s.Collection(); got.Last == nil || !got.Last.Stopped || got.Last.StoppedIn != stories.StageJudge {
		t.Fatalf("after a restart it says %+v", got.Last)
	}
	if started := s.Collect(); started.Stage != stories.StageGroup {
		t.Errorf("Continue started %+v, want the stories", started)
	}
	end = ended(t, s, idle)
	if reads != 1 {
		t.Errorf("the source was read %d times, want once", reads)
	}
	if end.Last == nil || end.Last.Stopped || end.Last.StoppedIn != "" || end.Last.Error != "" {
		t.Errorf("after Continue it says %+v", end.Last)
	}
	// Carried on to its end, the run is no longer stopped after a
	// restart either.
	restart(t, s)
	if got := s.Collection(); got.Last == nil || got.Last.Stopped || got.Last.StoppedIn != "" {
		t.Errorf("after Continue and a restart it says %+v", got.Last)
	}
	if td, err := s.Today(); err != nil || len(td.LeftOut) != 2 || td.LeftOut[0].Headline != "Devnet goes live" {
		t.Errorf("Today after Continue: %+v %v", td, err)
	}
	if got := s.Collect(); got.Stage != "" {
		t.Errorf("Collect after the stories were done started %+v, want a collection", got)
	}
	ended(t, s, idle)
	if reads != 2 {
		t.Errorf("the source was read %d times, want twice", reads)
	}
}

// A language model that arrives after a collection, downloaded or chosen
// in Settings, judges what was collected by itself, with no source read
// again. Once the stories are judged, another load starts nothing.
func TestAModelThatArrivesJudgesWhatWaitedForOne(t *testing.T) {
	reads := 0
	s, _, _, idle := collectingWith(t, countedReads{&reads})
	s.review = &review.Review{Store: s.store.data}
	s.collecting.editor = s.editor
	s.Collect()
	end := ended(t, s, idle)
	if end.Last == nil || !end.Last.NoModel {
		t.Fatalf("with no model the collection ended %+v", end.Last)
	}
	s.askModel = standInModel
	s.collecting.modelHere()
	end = ended(t, s, idle)
	if end.Last == nil || end.Last.NoModel || end.Last.Error != "" {
		t.Fatalf("once the model was here it ended %+v", end.Last)
	}
	if reads != 1 {
		t.Errorf("the source was read %d times, want once", reads)
	}
	if td, err := s.Today(); err != nil || len(td.LeftOut) != 2 || td.LeftOut[0].Headline != "Devnet goes live" {
		t.Errorf("Today once the model was here: %+v %v", td, err)
	}
	s.collecting.modelHere()
	if s.Collection().Running {
		t.Error("a second load started the work again")
	}
}

// Collect pressed after a brief went out opens a new brief, and Today
// goes to it before the first source is read, not once the stories are
// grouped: in Tim's report of 17 December 2026 Today stayed on the brief
// that went out, and he pressed the arrow himself.
func TestCollectAfterABriefWentOutShowsTheNewBriefAtOnce(t *testing.T) {
	h := held{asked: make(chan struct{}), let: make(chan struct{})}
	s, _, _, idle := collectingWith(t, h)
	s.review = &review.Review{Store: s.store.data}
	s.collecting.changed = s.storiesChanged
	// Large enough that telling never waits on the test.
	told := make(chan review.Today, 16)
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if name == string(todayEvent) {
			told <- data[0].(review.Today)
		}
		return true
	})
	sent, err := s.store.data.NewBrief(testNow.Add(-time.Hour), testNow.Add(-25*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(sent.ID, func(b *istore.Brief) error { b.Step = istore.StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	if now, err := s.Today(); err != nil || now.Brief != sent.ID {
		t.Fatalf("Today before Collect shows %q, err %v", now.Brief, err)
	}

	s.Collect()
	// The source is asked and not yet answered: nothing is read.
	<-h.asked
	select {
	case now := <-told:
		if now.Brief == sent.ID || now.Brief != s.newest() || now.Prev != sent.ID || now.Earlier {
			t.Errorf("Today was told the brief %q, before it %q, earlier %v, want the new one after %q", now.Brief, now.Prev, now.Earlier, sent.ID)
		}
	default:
		t.Error("Today was not told before the first source was read")
	}
	close(h.let)
	ended(t, s, idle)

	// A collection into the brief open already opens none, and Today,
	// which shows it, is not read again for it.
	for len(told) > 0 {
		<-told
	}
	h.let = make(chan struct{})
	s.collecting.collector.Kinds[istore.KindFeed] = collect.Kind{Reader: h}
	s.Collect()
	<-h.asked
	if len(told) > 0 {
		t.Errorf("Today was told %q as a collection into it started", (<-told).Brief)
	}
	close(h.let)
	ended(t, s, idle)
}

// Collect pressed while an earlier brief is chosen by the arrows brings
// Today back to the newest, where the collection's work lands, though it
// opens no brief. At every hour: in the first hour after midnight in
// Berlin, a newest brief made an hour before the real clock was
// yesterday's, and the Collect opened another, issue 335.
func TestCollectOnAnEarlierBriefShowsTheNewest(t *testing.T) {
	for _, at := range []time.Time{
		time.Date(2026, 12, 20, 0, 50, 0, 0, istore.Berlin),
		time.Date(2026, 12, 20, 13, 0, 0, 0, istore.Berlin),
	} {
		t.Run(at.Format("15.04"), func(t *testing.T) {
			h := held{asked: make(chan struct{}), let: make(chan struct{})}
			s, _, _, idle := collectingWith(t, h)
			clockAt(t, s, at)
			s.review = &review.Review{Store: s.store.data}
			s.collecting.changed = s.storiesChanged
			// Large enough that telling never waits on the test.
			told := make(chan review.Today, 16)
			s.tell = emitterFunc(func(name string, data ...any) bool {
				if name == string(todayEvent) {
					told <- data[0].(review.Today)
				}
				return true
			})
			first, err := s.store.data.NewBrief(at.Add(-48*time.Hour), at.Add(-72*time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			// Earlier today, by the store's clock.
			newest, err := s.store.data.NewBrief(at.Add(-10*time.Minute), first.Window.To)
			if err != nil {
				t.Fatal(err)
			}
			if shown, err := s.ShowBrief(first.ID); err != nil || shown.Brief != first.ID {
				t.Fatalf("ShowBrief showed %q, err %v", shown.Brief, err)
			}
			for len(told) > 0 {
				<-told
			}

			s.Collect()
			<-h.asked
			select {
			case now := <-told:
				if now.Brief != newest.ID || now.Earlier {
					t.Errorf("Today was told the brief %q, earlier %v, want the newest %q", now.Brief, now.Earlier, newest.ID)
				}
			default:
				t.Error("Today was not told as Collect was pressed")
			}
			if now, _ := s.Today(); now.Brief != newest.ID {
				t.Errorf("Today shows %q, want the newest %q", now.Brief, newest.ID)
			}
			close(h.let)
			ended(t, s, idle)
		})
	}
}

// clockAt opens the app's store again with a clock that stands at at, and
// hands it to the collection, so the days of a test come from at and not
// from the hour the test runs at. The briefs it makes are made from at
// too.
func clockAt(t *testing.T, s *EtherTimes, at time.Time) {
	t.Helper()
	data, err := istore.Open(s.store.files, s.store.dir, func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	s.store.data = data
	s.collecting.collector.Store = data
}

// The arrows and the calendar beside the date show an earlier brief on
// Today, read only: every act on it is refused and leaves no line in the
// log, Publish too, and a newer brief opened since ends the choice.
func TestAnEarlierBriefIsShownAndTakesNoAct(t *testing.T) {
	s, _ := publishingWith(t)
	first := s.newest()
	before, err := s.store.data.Brief(first)
	if err != nil || len(before.Stories) == 0 {
		t.Fatalf("the first brief %+v, err %v", before, err)
	}
	if len(before.Stories) < 2 {
		t.Fatalf("the first brief has %d stories", len(before.Stories))
	}
	// An act done and one undone, so Undo and Redo have something to
	// take back on the earlier brief.
	story, other := before.Stories[0].ID, before.Stories[1].ID
	if _, err := s.Reject(story); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reject(other); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UndoAct(); err != nil {
		t.Fatal(err)
	}
	if before, err = s.store.data.Brief(first); err != nil {
		t.Fatal(err)
	}
	second, err := s.store.data.NewBrief(testNow.Add(48*time.Hour), testNow)
	if err != nil {
		t.Fatal(err)
	}
	if now, err := s.Today(); err != nil || now.Brief != second.ID || now.Prev != first || now.Next != "" || now.Earlier {
		t.Fatalf("Today before a choice %+v, err %v", now, err)
	}

	shown, err := s.ShowBrief(first)
	if err != nil || shown.Brief != first || !shown.Earlier || shown.Next != second.ID || shown.Prev != "" || shown.Undo {
		t.Fatalf("ShowBrief %+v, err %v", shown, err)
	}
	if again, _ := s.Today(); again.Brief != first {
		t.Errorf("Today went back to %q by itself", again.Brief)
	}
	if _, err := s.Story(story); err != nil {
		t.Errorf("a story of the earlier brief could not be read: %v", err)
	}
	if _, err := s.Preview(); err != nil {
		t.Errorf("the earlier brief's email could not be read: %v", err)
	}
	logged, _ := s.store.data.Decisions().All()
	// Every binding that acts on Today, each refused by the store or
	// before the slow work it would start.
	for name, act := range map[string]func() error{
		"Accept":    func() error { _, err := s.Accept(story); return err },
		"TakeIn":    func() error { _, err := s.TakeIn(story); return err },
		"Reject":    func() error { _, err := s.Reject(other); return err },
		"Queue":     func() error { _, err := s.Queue(story); return err },
		"Reopen":    func() error { _, err := s.Reopen(story); return err },
		"Undone":    func() error { _, err := s.Undone(story); return err },
		"SetMain":   func() error { _, err := s.SetMain(story, "an item"); return err },
		"Split":     func() error { _, err := s.Split(story, "an item", ""); return err },
		"FixLink":   func() error { _, err := s.FixLink(story, "https://example.org/a"); return err },
		"Move":      func() error { _, err := s.Move(story, 1); return err },
		"Place":     func() error { _, err := s.Place(story, ""); return err },
		"Note":      func() error { return s.Note(first, story, "keep") },
		"NoteDone":  func() error { _, err := s.NoteDone(first, story); return err },
		"PickDraft": func() error { _, err := s.PickDraft(story, 0, 0); return err },
		"EditDraft": func() error { return s.EditDraft(first, story, 0, "A headline", "A blurb") },
		"EditEmail": func() error {
			return s.EditEmail(first, other, 0, brief.Words{}, brief.Words{Headline: "A headline", Blurb: "A blurb"})
		},
		"EditDone": func() error { _, err := s.EditDone(first, story); return err },
		"Retitle":  func() error { return s.Retitle(first, "A title") },
		"Redraft":  func() error { _, err := s.Redraft(story, ""); return err },
		"Polish":   func() error { _, err := s.Polish(story); return err },
		"Research": func() error { _, err := s.Research(story); return err },
		"Publish":  func() error { _, err := s.Publish("", "v"); return err },
	} {
		if err := act(); !errors.Is(err, istore.ErrEarlier) {
			t.Errorf("%s on an earlier brief answered %v", name, err)
		}
	}
	// Undo and Redo reach a story connected here, see review.reach, and find
	// nothing in the acts that are the brief's own.
	for name, act := range map[string]func() (review.Today, error){"UndoAct": s.UndoAct, "RedoAct": s.RedoAct} {
		if _, err := act(); err != nil {
			t.Errorf("%s on an earlier brief: %v", name, err)
		}
	}
	// Reading its story and its email ran no checks into it either.
	s.checking.wait()
	after, _ := s.store.data.Brief(first)
	if !reflect.DeepEqual(after.Stories, before.Stories) || after.Title != before.Title || !reflect.DeepEqual(after.Checks, before.Checks) {
		t.Error("an act or a read changed the earlier brief")
	}
	if now, _ := s.store.data.Decisions().All(); len(now) != len(logged) {
		t.Errorf("the log gained %d lines", len(now)-len(logged))
	}

	if _, err := s.ShowBrief("2001-01-01"); err == nil {
		t.Error("a brief that is not there was shown")
	}
	third, err := s.store.data.NewBrief(testNow.Add(96*time.Hour), testNow)
	if err != nil {
		t.Fatal(err)
	}
	if now, _ := s.Today(); now.Brief != third.ID || now.Earlier {
		t.Errorf("a new brief left Today on %q", now.Brief)
	}
	if _, err := s.ShowBrief(first); err != nil {
		t.Fatal(err)
	}
	if now, err := s.ShowBrief(""); err != nil || now.Brief != third.ID {
		t.Errorf("ShowBrief of the newest %q, err %v", now.Brief, err)
	}
	if _, err := s.Reject(story); errors.Is(err, istore.ErrEarlier) {
		t.Error("the newest brief took no act")
	}
}

// A note is kept and logged on the brief it was written on, though H
// showed the brief before it first: the note's pane, going, logs it
// after ShowBrief, as Tim's log of 14 December 2026 shows, issue #77.
func TestANoteLandsOnItsBriefAfterH(t *testing.T) {
	s, _ := publishingWith(t)
	newest := s.newest()
	b, err := s.store.data.Brief(newest)
	if err != nil || len(b.Stories) == 0 {
		t.Fatalf("the brief %+v, err %v", b, err)
	}
	story := b.Stories[0].ID
	if _, err := s.store.data.NewBrief(b.Window.To.Add(-72*time.Hour), b.Window.From.Add(-72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if s.newest() != newest {
		t.Fatalf("the brief made before it became the newest, %q", s.newest())
	}
	if err := s.Note(newest, story, "We reported on this yesterday already."); err != nil {
		t.Fatal(err)
	}
	shown, err := s.Today()
	if err != nil || shown.Prev == "" {
		t.Fatalf("Today has no brief before it: %+v, err %v", shown, err)
	}
	earlier, err := s.ShowBrief(shown.Prev)
	if err != nil || !earlier.Earlier {
		t.Fatalf("H showed %+v, err %v", earlier, err)
	}
	if _, err := s.NoteDone(newest, story); err != nil {
		t.Fatalf("the note's pane, going after H, answered %v", err)
	}
	logged, _ := s.store.data.Decisions().All()
	if len(logged) == 0 || logged[len(logged)-1].Note != "We reported on this yesterday already." || logged[len(logged)-1].Brief != newest {
		t.Errorf("the log ends %+v, want the note on %s", logged[len(logged)-1:], newest)
	}
	// The brief shown, an earlier one, takes no note by its name.
	if err := s.Note(earlier.Brief, story, "x"); !errors.Is(err, istore.ErrEarlier) {
		t.Errorf("a note named on the earlier brief answered %v", err)
	}
}

// Every word typed is kept on the brief it was typed on: on the newest
// though Today shows an earlier one by then, and never on the next brief,
// opened by a Collect under the hand, issue 570.
func TestWhatIsTypedStaysOnItsBrief(t *testing.T) {
	s, _ := publishingWith(t)
	typedOn := s.newest()
	b, err := s.store.data.Brief(typedOn)
	if err != nil || len(b.Stories) == 0 {
		t.Fatalf("the brief %+v, err %v", b, err)
	}
	story := b.Stories[0].ID
	typed := map[string]func() error{
		"EditDraft": func() error { return s.EditDraft(typedOn, story, 0, "Typed", "His own.") },
		"EditEmail": func() error {
			return s.EditEmail(typedOn, story, 0, brief.Words{Headline: "Typed", Blurb: "His own."}, brief.Words{Headline: "Typed", Blurb: "His own words."})
		},
		"Retitle":  func() error { return s.Retitle(typedOn, "Yesterday's subject") },
		"EditDone": func() error { _, err := s.EditDone(typedOn, story); return err },
	}
	before, err := s.store.data.NewBrief(b.Window.To.Add(-72*time.Hour), b.Window.From.Add(-72*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ShowBrief(before.ID); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"EditDraft", "EditEmail", "Retitle", "EditDone"} {
		if err := typed[name](); err != nil {
			t.Errorf("%s with an earlier brief shown answered %v", name, err)
		}
	}
	if now, _ := s.store.data.Brief(typedOn); now.Title != "Yesterday's subject" {
		t.Errorf("the subject typed reads %q", now.Title)
	}
	next, err := s.store.data.NewBrief(testNow.Add(48*time.Hour), testNow)
	if err != nil {
		t.Fatal(err)
	}
	for name, keep := range typed {
		if err := keep(); !errors.Is(err, istore.ErrEarlier) {
			t.Errorf("%s once the next brief opened answered %v", name, err)
		}
	}
	if now, _ := s.store.data.Brief(next.ID); now.Title != next.Title {
		t.Errorf("the next brief has the subject %q of the one before", now.Title)
	}
}

// wait returns once no checks run, the one asked for meanwhile too.
func (c *checking) wait() { c.runs.Wait() }

// ShowBrief and the acts run from many goroutines at once, as the window
// and the work after a collection may, while a collection opens a new
// brief: the earlier brief never changes and the log gains no line of it.
func TestShowingABriefFromManyGoroutines(t *testing.T) {
	s, _ := publishingWith(t)
	first := s.newest()
	before, err := s.store.data.Brief(first)
	if err != nil || len(before.Stories) == 0 {
		t.Fatalf("the first brief %+v, err %v", before, err)
	}
	story := before.Stories[0].ID
	if _, err := s.store.data.NewBrief(testNow.Add(48*time.Hour), testNow); err != nil {
		t.Fatal(err)
	}
	logged, _ := s.store.data.Decisions().All()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for n := range 20 {
				switch i % 8 {
				case 0:
					_, _ = s.ShowBrief(first)
				case 1:
					_, _ = s.ShowBrief("")
				case 2:
					_, _ = s.Today()
				case 3:
					_, _ = s.Days()
				case 4:
					_, _ = s.Reject(story)
				case 5:
					_, _ = s.UndoAct()
				case 6:
					_ = s.Note(first, story, "a note")
					_, _ = s.NoteDone(first, story)
				default:
					if n == 10 {
						_, _ = s.store.data.NewBrief(testNow.Add(96*time.Hour), testNow)
					}
					_, _ = s.Story(story)
				}
			}
		})
	}
	wg.Wait()
	s.checking.wait()
	after, _ := s.store.data.Brief(first)
	if !reflect.DeepEqual(after.Stories, before.Stories) {
		t.Error("the earlier brief changed")
	}
	now, _ := s.store.data.Decisions().All()
	for _, d := range now[len(logged):] {
		if d.Brief == first {
			t.Errorf("the log gained a line of the earlier brief: %+v", d)
		}
	}
	if _, err := s.Today(); err != nil {
		t.Errorf("Today after: %v", err)
	}
}
