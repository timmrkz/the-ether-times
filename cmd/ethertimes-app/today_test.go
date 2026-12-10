package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// twoPosts is a feed with two posts about different news.
type twoPosts struct{}

func (twoPosts) Read(_ context.Context, req sources.Request) (sources.Result, error) {
	return sources.Result{Items: []istore.Item{
		{ID: "feed:1", Title: "Devnet goes live", URL: "https://example.org/devnet", At: req.Since, Kind: "article"},
		{ID: "feed:2", Title: "Rollup cuts fees", URL: "https://example.org/fees", At: req.Since, Kind: "article"},
	}}, nil
}

// standInModel answers as the local model would: every story judged 4 in
// protocol, and every editor picking the devnet only.
func standInModel(_ context.Context, a stories.Ask) (string, error) {
	switch {
	case strings.Contains(a.Schema, `"picks"`):
		for line := range strings.SplitSeq(a.User, "\n") {
			if n, rest, ok := strings.Cut(line, ". "); ok && strings.HasPrefix(rest, "Devnet") {
				return fmt.Sprintf(`{"picks":[{"story":%s,"section":"protocol","why":"the fork"}]}`, n), nil
			}
		}
		return `{"picks":[]}`, nil
	case strings.Contains(a.Schema, `"same"`):
		return `{"same":false}`, nil
	}
	return `{"section":"protocol","score":4,"update":false,"why":"It matters to builders today."}`, nil
}

// todayWith is the app with the two posts to collect and the stand-in
// model, Today told to the window, and what Collect said.
func todayWith(t *testing.T) (*EtherTimes, chan Collecting, func() []review.Today) {
	t.Helper()
	s, _, _, idle := collectingWith(t, twoPosts{})
	s.review = &review.Review{Store: s.store.data}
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

// After a collection the stories are grouped, judged and simulated, and
// Today shows the picked story in the brief and the other undecided or
// left out, told to the window as it goes.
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
	if !slices.Equal(stages, []string{stories.StageGroup, stories.StageJudge, stories.StageSimulate}) {
		t.Errorf("Collect said the stages %v", stages)
	}
	mu.Unlock()
	today, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	if len(today.InBrief) != 1 || today.InBrief[0].Headline != "Devnet goes live" || len(today.LeftOut) != 1 {
		t.Errorf("Today %+v", today)
	}
	if len(told()) == 0 {
		t.Error("the window was never told Today")
	}
	// Settings shows how many simulations ran and how long they took,
	// and no agreement before a brief went out.
	say, err := s.Simulations()
	if err != nil || say.Timing.Simulations != 8 || say.Agreement.Briefs != 0 || say.Agreement.Lenses == nil {
		t.Errorf("Simulations() = %+v, %v", say, err)
	}
}

// Every act on Today gives Today as it is after it, tells the window,
// and Undo and Redo take it back and do it again.
func TestAnActOnTodayIsShownAndUndone(t *testing.T) {
	s, idle, told := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	before, _ := s.Today()
	out := before.LeftOut[0].ID
	after, err := s.Accept(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.InBrief) != 2 || !after.Undo {
		t.Errorf("after the accept %+v", after)
	}
	if last := told(); last[len(last)-1].InBrief == nil || len(last[len(last)-1].InBrief) != 2 {
		t.Error("the window was not told Today after the act")
	}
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

// Started within the hour, the app does not collect, and carries on the
// work on the stories the last run left.
func TestAtStartTheStoriesWorkCarriesOn(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.askModel = nil
	s.Collect()
	end := ended(t, s, idle)
	if !end.Last.NoModel {
		t.Fatalf("without a model, ended %+v", end.Last)
	}
	s.askModel = standInModel
	s.collecting.atStart(s.store.data)
	end = ended(t, s, idle)
	if end.Last == nil || end.Last.NoModel || end.Last.Found != 2 {
		t.Errorf("the work at start ended %+v, want the collection it came after", end.Last)
	}
	today, _ := s.Today()
	if len(today.InBrief) != 1 {
		t.Errorf("Today %+v", today)
	}
}
