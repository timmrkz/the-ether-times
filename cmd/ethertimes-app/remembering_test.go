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

// aMemory gives s stories of yesterday and of today, three of them of one
// bridge and two of one fork, a question research asked of the first, and a
// model that answers what the Laboratory's tasks ask.
func aMemory(t *testing.T, s *EtherTimes, answer stories.Model) (yesterday, today string) {
	t.Helper()
	st := s.store.data
	tell := func(at time.Time, told ...[2]string) string {
		b, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *istore.Brief) error {
			for _, s := range told {
				story := istore.Story{ID: s[0], Items: []string{"i" + s[0]}, Drafts: []istore.Draft{{Headline: s[1], Blurb: "A blurb."}}}
				if s[0] == "vote" {
					story.Research = &istore.Research{Questions: []istore.Question{{ID: 1, Text: "When does the vote on the bridge end?", Own: true}}}
				}
				b.Items = append(b.Items, istore.Item{ID: "i" + s[0], URL: "https://news.example/" + s[0], Text: s[1] + ", as its team wrote."})
				b.Stories = append(b.Stories, story)
				b.Order = append(b.Order, s[0])
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	yesterday = tell(testNow.Add(-24*time.Hour), [2]string{"vote", "A lender votes on its bridge"}, [2]string{"fork", "Clients test the next fork"}, [2]string{"gas", "Validators want a higher gas limit"}, [2]string{"name", "A wallet has a new name"})
	today = tell(testNow, [2]string{"end", "The lender closes its bridge"}, [2]string{"back", "Users of the bridge are paid back"}, [2]string{"date", "Clients agree on a day for the fork"}, [2]string{"fund", "A bank opens a money market fund"})
	s.remembering.memory = &memory.Memory{Store: st}
	s.remembering.line = s.researchTurn.takeIdle
	s.remembering.make = func() (*memory.Grower, error) {
		return &memory.Grower{Memory: s.remembering.memory, Model: answer,
			Embed: func(_ context.Context, texts []string) ([][]float32, error) {
				points := make([][]float32, len(texts))
				for i, text := range texts {
					points[i] = make([]float32, 5)
					for j, about := range []string{"bridge", "fork", "gas limit", "wallet", "bank"} {
						if strings.Contains(text, about) {
							points[i][j] = 1
						}
					}
				}
				return points, nil
			},
		}, nil
	}
	s.remembering.refresh()
	return yesterday, today
}

// guessesYes is a model that says Yes to every task, and that the first
// headline is the one that does not belong.
func guessesYes(_ context.Context, a stories.Ask) (string, error) {
	if strings.Contains(a.System, "four headlines") {
		return `{"is":1}`, nil
	}
	return `{"is":"yes"}`, nil
}

// Its page opened has the app answer the next ones of every task, and what is
// said of two stories there is the act Connect on Today makes, which Undo there
// passes over.
func TestTheLaboratoryAsksAndLearns(t *testing.T) {
	s, _, _ := todayWith(t)
	yesterday, today := aMemory(t, s, guessesYes)
	if m := s.Memory(); m.Running || len(m.Ready[memory.Storyline]) != 0 {
		t.Fatalf("before its page was opened it is %+v", m)
	}
	if m := s.GrowMemory(); !m.Running {
		t.Fatalf("its page opened it is %+v", m)
	}
	s.remembering.runs.Wait()
	m := s.Memory()
	if m.Running || m.Error != "" {
		t.Fatalf("grown it is %+v", m)
	}
	for _, task := range memory.Tasks() {
		if len(m.Ready[task]) == 0 {
			t.Errorf("nothing of %s is ready", task)
		}
	}
	m, err := s.AnswerMemory("storyline/vote/end", memory.Yes)
	if err != nil || m.Last[memory.Storyline] == nil || m.Last[memory.Storyline].App != memory.Yes {
		t.Fatalf("answered it is %+v, %v", m, err)
	}
	if story, err := s.review.Story(today, "end"); err != nil || len(story.Earlier) != 1 || story.Earlier[0].Story != "vote" || story.Earlier[0].Brief != yesterday {
		t.Errorf("Today shows the story after %+v, %v", story.Earlier, err)
	}
	if _, err := s.AnswerMemory(m.Ready[memory.Answer][0].Key, memory.No); err != nil {
		t.Fatal(err)
	}
	s.remembering.runs.Wait()
	var acts []string
	log, err := s.store.data.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range log {
		acts = append(acts, d.Act)
	}
	if n := len(acts); n < 2 || acts[n-2] != istore.ActJudge || acts[n-1] != istore.ActTeach {
		t.Errorf("the log holds %v", acts)
	}
	again := &EtherTimes{store: s.store}
	again.remembering.memory = &memory.Memory{Store: s.store.data}
	if m := again.Memory(); m.Last[memory.Answer] == nil || m.Score.Tasks[0].Said != 1 {
		t.Errorf("after a restart it is %+v", m)
	}
}

// It waits while a research runs, with room for two, and an answer given on the
// way out starts nothing.
func TestTheLaboratoryWaitsForResearch(t *testing.T) {
	s, _, _ := todayWith(t)
	aMemory(t, s, guessesYes)
	s.researchTurn.room = func() int { return 2 }
	give, err := s.researchTurn.take(t.Context(), func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	waits := make(chan struct{}, 1)
	s.researchTurn.waits = func() { waits <- struct{}{} }
	s.GrowMemory()
	<-waits
	if m := s.Memory(); !m.Running || !m.Waiting || len(m.Ready[memory.Storyline]) != 0 {
		t.Errorf("beside a research it is %+v", m)
	}
	s.researchTurn.waits = nil
	give()
	s.remembering.runs.Wait()
	if m := s.Memory(); m.Running || m.Waiting || len(m.Ready[memory.Storyline]) == 0 {
		t.Errorf("after the research it is %+v", m)
	}
	s.remembering.close()
	if m, err := s.AnswerMemory("storyline/vote/end", memory.No); err != nil || m.Running {
		t.Errorf("on the way out it is %+v, %v", m, err)
	}
}
