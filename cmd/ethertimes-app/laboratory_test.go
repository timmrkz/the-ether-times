package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/lab"
	"ethertimes/internal/sources/github"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// aLaboratory gives s a brief with a story that has two questions open, and a
// test with a case for each, whose model answers with answer.
func aLaboratory(t *testing.T, s *EtherTimes, answer stories.Model) {
	t.Helper()
	st := s.store.data
	b, err := st.NewBrief(testNow, testNow.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *istore.Brief) error {
		b.Items = []istore.Item{{ID: "i", URL: "https://news.example/a", Title: "A fork is dated"}}
		b.Stories = []istore.Story{{ID: "s", Headline: "A fork is dated", Items: []string{"i"}, Research: &istore.Research{Core: "A fork is dated.",
			Facts: []istore.Fact{{ID: 1, Quote: forkDay, Page: "https://news.example/a"}},
			Questions: []istore.Question{
				{ID: 1, Text: "On which day is the fork?", Own: true, State: istore.QuestionUnfound}, {ID: 2, Text: "Who chose the day?", Own: true, State: istore.QuestionUnfound}}}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	test := lab.Tests[0]
	test.Cases = []lab.Case{{No: 1, Brief: b.ID, Story: "s", Question: 1, Says: [][]string{{"3 March"}}}, {No: 2, Brief: b.ID, Story: "s", Question: 2, Says: [][]string{{"the client teams"}}}}
	s.laboratory.tests = []lab.Test{test}
	s.laboratory.make = func() (*lab.Lab, error) {
		return &lab.Lab{Store: st, Model: answer, Turn: func(ctx context.Context) (func(), error) {
			return s.researchTurn.takeBehind(ctx, func(int) {})
		}}, nil
	}
	s.laboratory.atStart(lab.Last(st))
}

const forkDay = "The fork is on 3 March, the client teams said."

// answersTheDay is a model that finds the day of the fork among the facts and
// no other answer.
func answersTheDay(_ context.Context, a stories.Ask) (string, error) {
	if a.Name == "the questions the facts answer" && strings.Contains(a.User, "On which day is the fork?") {
		return `{"open":[{"question":1,"says":"3 March","facts":[1]}]}`, nil
	}
	return `{"open":[]}`, nil
}

// searchedInVain is the page after a search of GitHub that gave nothing, for a
// question of aLaboratory.
func searchedInVain(t *testing.T, s *EtherTimes) Laboratory {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	t.Cleanup(srv.Close)
	test := lab.Tests[1]
	test.Cases = s.laboratory.tests[0].Cases[:1]
	l := &lab.Lab{Store: s.store.data, GitHub: github.Reader{Client: srv.Client(), API: srv.URL},
		Model: func(context.Context, stories.Ask) (string, error) {
			return `{"searches":[{"in":"pulls","words":"fork"}]}`, nil
		}}
	var kept lab.Kept
	if err := l.Run(t.Context(), []lab.Test{test}, kept, func(k lab.Kept) { kept = k }); err != nil {
		t.Fatal(err)
	}
	return (&laboratory{tests: []lab.Test{test}}).view(Laboratory{}, kept)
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
	if day := st.Tests[0].Came[0]; day.Came != lab.Right || len(day.Answer) != 1 || day.Answer[0].Words != forkDay {
		t.Errorf("the day came to %+v", day)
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

// Without the model or the key a press says what is missing and runs nothing.
func TestTheLaboratorySaysWhatItNeeds(t *testing.T) {
	s := laboratoryWith(t, nil)
	s.laboratory.make = s.newLab
	s.askModel = func(context.Context, stories.Ask) (string, error) { return "", nil }
	if st := s.StartLaboratory(); st.Running || st.Error != "The tests need your GitHub key, which goes into Settings." {
		t.Errorf("without a key the page says %+v", st)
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
