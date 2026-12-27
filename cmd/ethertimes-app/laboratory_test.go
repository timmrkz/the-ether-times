package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/lab"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// aLaboratory gives s two past stories and a brief before them that knows the
// day of the first one's fork, and the test of a card with a case for each,
// whose model answers with answer.
func aLaboratory(t *testing.T, s *EtherTimes, answer stories.Model) {
	t.Helper()
	st := s.store.data
	filled := func(day time.Time, fill func(b *istore.Brief)) string {
		t.Helper()
		b, err := st.NewBrief(day, day.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *istore.Brief) error { fill(b); return nil }); err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	filled(testNow.Add(-72*time.Hour), func(b *istore.Brief) {
		b.Items = []istore.Item{{ID: "before", URL: "https://news.example/plan", Title: "A fork is planned", Text: "The fork is on 3 March, the client teams said."}}
	})
	brief := filled(testNow, func(b *istore.Brief) {
		b.Items = []istore.Item{{ID: "i", URL: "https://news.example/a", Title: "A fork is tested"}, {ID: "j", URL: "https://news.example/b", Title: "A client has a new name"}}
		b.Stories = []istore.Story{{ID: "s", Headline: "A fork is tested", Items: []string{"i"}, Research: &istore.Research{Core: "A fork is tested."}},
			{ID: "t", Headline: "A client has a new name", Items: []string{"j"}, Research: &istore.Research{Core: "A client has a new name."}}}
	})
	test := lab.Tests[0]
	test.Cases = []lab.Case{{No: 1, Brief: brief, Story: "s"}, {No: 2, Brief: brief, Story: "t"}}
	s.laboratory.tests = []lab.Test{test}
	s.laboratory.make = func() (*lab.Lab, error) {
		return &lab.Lab{Store: st, Model: answer, Memory: &s.laboratory.memory,
			Embed: func(_ context.Context, texts []string) ([][]float32, error) {
				points := make([][]float32, len(texts))
				for i := range points {
					points[i] = []float32{1}
				}
				return points, nil
			},
			Draft: func(context.Context, string, istore.Story, time.Time, []stories.Answer) ([]istore.Draft, error) {
				return []istore.Draft{{Headline: "The fork nears"}}, nil
			},
			Turn: func(ctx context.Context) (func(), error) {
				return s.researchTurn.takeBehind(ctx, func(int) {})
			}}, nil
	}
	s.laboratory.atStart(lab.Last(st))
}

// answersTheDay is a model that asks a question of each story, and finds the
// day of the fork in what was read before and no other answer.
func answersTheDay(_ context.Context, a stories.Ask) (string, error) {
	fork := strings.Contains(a.User, "A fork is tested") || strings.Contains(a.User, "On which day is the fork?")
	switch {
	case a.Name == "what a newcomer asks" && fork:
		return `{"questions":["On which day is the fork?"]}`, nil
	case a.Name == "what a newcomer asks":
		return `{"questions":["Who chose the name?"]}`, nil
	case fork:
		return `{"answer":1}`, nil
	}
	return `{"answer":0}`, nil
}

func laboratoryWith(t *testing.T, answer stories.Model) *EtherTimes {
	t.Helper()
	s := &EtherTimes{store: memoryStore()}
	aLaboratory(t, s, answer)
	return s
}

// The tests run once pressed for, and what came of them is there after a
// restart and goes into a report as it is kept.
func TestTheLaboratoryKeepsWhatCameOfATest(t *testing.T) {
	s := laboratoryWith(t, answersTheDay)
	if st := s.Laboratory(); st.Running || st.Total != 2 || st.Done != 0 || st.Seconds != 2*lab.Tests[0].Seconds {
		t.Fatalf("before a run the page says %+v", st)
	}
	if st := s.StartLaboratory(); !st.Running {
		t.Fatalf("pressed, the page says %+v", st)
	}
	s.laboratory.runs.Wait()
	st := s.Laboratory()
	if st.Running || st.Done != 2 || st.Ended == nil || st.Error != "" || len(st.Tests[0].Came) != 2 {
		t.Fatalf("after the run the page says %+v", st)
	}
	if came := st.Tests[0].Came; came[0].Came != lab.Told || came[0].Question != "1 of 1 questions answered" || came[1].Came != lab.Open {
		t.Errorf("the stories came to %+v", came)
	}
	again := &EtherTimes{store: s.store}
	again.laboratory.tests = s.laboratory.tests
	again.laboratory.atStart(lab.Last(s.store.data))
	if st := again.Laboratory(); st.Done != 2 || st.Ended == nil {
		t.Errorf("after a restart the page says %+v", st)
	}
}

// A run waits behind research, and stopped while it waits it ends with what
// it has, for the next press to go on from.
func TestTheLaboratoryWaitsBehindResearch(t *testing.T) {
	s := laboratoryWith(t, func(context.Context, stories.Ask) (string, error) { return "", errors.New("no answer") })
	waits := make(chan struct{})
	var once sync.Once
	s.laboratory.told = func(l Laboratory) {
		if l.Waiting {
			once.Do(func() { close(waits) })
		}
	}
	give, err := s.researchTurn.take(t.Context(), func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	s.StartLaboratory()
	<-waits
	if st := s.StopLaboratory(); !st.Stopping {
		t.Errorf("stopped, the page says %+v", st)
	}
	s.laboratory.runs.Wait()
	give()
	if st := s.Laboratory(); st.Running || st.Waiting || st.Done != 0 || st.Error != "" {
		t.Errorf("after the stop the page says %+v", st)
	}
}

// Without the language model a press says what is missing and runs nothing.
func TestTheLaboratorySaysWhatItNeeds(t *testing.T) {
	s := laboratoryWith(t, nil)
	s.laboratory.make = s.newLab
	if st := s.StartLaboratory(); st.Running || st.Error != "The tests need the language model, which Settings fetches." {
		t.Errorf("without a model the page says %+v", st)
	}
}

// Everything the window can do to a run at once leaves it whole.
func TestTheLaboratoryIsPressedFromEverywhere(t *testing.T) {
	s := laboratoryWith(t, func(context.Context, stories.Ask) (string, error) { return "", errors.New("no answer") })
	s.laboratory.told = func(Laboratory) {}
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() { s.StartLaboratory() })
		all.Go(func() { s.StopLaboratory() })
		all.Go(func() { s.Laboratory() })
	}
	all.Wait()
	s.laboratory.runs.Wait()
	if st := s.Laboratory(); st.Running || st.Stopping || st.Error != "" {
		t.Errorf("after all of it the page says %+v", st)
	}
}
