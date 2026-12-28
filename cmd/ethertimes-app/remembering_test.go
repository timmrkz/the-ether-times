package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/memory"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// aMemory gives s a story of yesterday and two of today, the first of which
// answers what yesterday's left open, and a model that says so.
func aMemory(t *testing.T, s *EtherTimes, answer stories.Model) (yesterday, today string) {
	t.Helper()
	st := s.store.data
	tell := func(at time.Time, names map[string]string) string {
		b, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *istore.Brief) error {
			for id, words := range names {
				b.Items = append(b.Items, istore.Item{ID: "i" + id, URL: "https://news.example/" + id, Text: words + ", as its team wrote."})
				b.Stories = append(b.Stories, istore.Story{ID: id, Items: []string{"i" + id}, Drafts: []istore.Draft{{Headline: words, Blurb: "A blurb."}}})
				b.Order = append(b.Order, id)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	yesterday = tell(testNow.Add(-24*time.Hour), map[string]string{"vote": "A lender votes on its bridge"})
	today = tell(testNow, map[string]string{"end": "The lender closes its bridge"})
	s.remembering.store = st
	s.remembering.line = s.researchTurn.takeIdle
	s.remembering.make = func() (*memory.Grower, error) {
		return &memory.Grower{Store: st, Model: answer,
			Embed: func(_ context.Context, texts []string) ([][]float32, error) {
				points := make([][]float32, len(texts))
				for i := range points {
					points[i] = []float32{1}
				}
				return points, nil
			},
		}, nil
	}
	s.remembering.refresh()
	return yesterday, today
}

// answersTheVote is a model that says the newer story answers how the vote of
// the older one ended, the question left open where it is told of it.
func answersTheVote(_ context.Context, a stories.Ask) (string, error) {
	if a.Name == "what a story leaves open" {
		return `{"open":[{"question":"How does the vote on the bridge end?","raised":1}]}`, nil
	}
	if strings.Contains(a.User, "How does the vote on the bridge end?") {
		return `{"is":"A","raised":1,"answer":1,"open":1,"question":""}`, nil
	}
	return `{"is":"A","raised":1,"answer":1,"open":0,"question":"Did the lender close its bridge?"}`, nil
}

// The memory grows once pressed for and from then on after every research, and
// an answer on its page is the act Connect on Today makes.
func TestTheMemoryGrowsAndTakesAnAnswer(t *testing.T) {
	s, _, _ := todayWith(t)
	yesterday, today := aMemory(t, s, answersTheVote)
	s.remembering.after()
	if m := s.Memory(); m.Running || m.Begun || m.Stories != 0 {
		t.Fatalf("before it was pressed for it is %+v", m)
	}
	if m := s.GrowMemory(); !m.Running || !m.Begun || m.Total == 0 {
		t.Fatalf("pressed for it is %+v", m)
	}
	s.remembering.runs.Wait()
	m := s.Memory()
	if m.Running || m.Error != "" || m.Left != 0 || len(m.Ask) != 1 || m.Ask[0].New.Story.Story != "end" {
		t.Fatalf("grown it is %+v", m)
	}
	m, err := s.JudgeMemory(today, "end", yesterday, "vote", "one")
	if err != nil || len(m.Ask) != 0 || m.Links[0].Said != istore.SaidOne || m.Score.Said != 1 {
		t.Errorf("answered it is %+v, %v", m, err)
	}
	if story, err := s.review.Story(today, "end"); err != nil || len(story.Earlier) != 1 || story.Earlier[0].Story != "vote" {
		t.Errorf("Today shows the story after %+v, %v", story.Earlier, err)
	}
	again := &EtherTimes{store: s.store}
	again.remembering.store = s.store.data
	if m := again.Memory(); !m.Begun || len(m.Links) != 1 {
		t.Errorf("after a restart it is %+v", m)
	}
}

// A growth waits while a research runs, with room for two, and once stopped no
// research begins another, also after a restart, nor does one that ends while
// the app quits.
func TestTheMemoryWaitsForResearchAndStaysStopped(t *testing.T) {
	s, _, _ := todayWith(t)
	aMemory(t, s, answersTheVote)
	s.researchTurn.room = func() int { return 2 }
	give, err := s.researchTurn.take(t.Context(), func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	waits := make(chan struct{}, 1)
	s.researchTurn.waits = func() { waits <- struct{}{} }
	s.GrowMemory()
	<-waits
	if m := s.Memory(); !m.Running || !m.Waiting || m.Done != 0 {
		t.Errorf("beside a research it is %+v", m)
	}
	if m := s.StopMemory(); m.Begun || !m.Stopping {
		t.Errorf("stopped it is %+v", m)
	}
	s.remembering.runs.Wait()
	give()
	s.remembering.after()
	if m := s.Memory(); m.Running || m.Begun || m.Left != m.Total || m.Left == 0 {
		t.Errorf("after the next research it is %+v", m)
	}
	s.GrowMemory()
	s.remembering.runs.Wait()
	if m := s.Memory(); !m.Begun || m.Left != 0 {
		t.Errorf("pressed for again it is %+v", m)
	}
	s.remembering.close()
	s.remembering.after()
	if s.Memory().Running {
		t.Error("a research that ended on the way out began a growth")
	}
}
