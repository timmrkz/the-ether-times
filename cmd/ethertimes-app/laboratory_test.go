package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/lab"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// ownFactsTest is the test whose cases are drafted twice.
func ownFactsTest(t *testing.T) lab.Test {
	t.Helper()
	i := slices.IndexFunc(lab.Parked, func(l lab.Test) bool { return l.Key == "near" })
	if i < 0 {
		t.Fatal("no test drafts stories from their own facts")
	}
	return lab.Parked[i]
}

// aLaboratory gives s two past stories and the test that drafts a story from
// all its facts and from its own, with a case for each, whose model answers with
// answer.
func aLaboratory(t *testing.T, s *EtherTimes, answer stories.Model) {
	t.Helper()
	st := s.store.data
	b, err := st.NewBrief(testNow, testNow.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *istore.Brief) error {
		b.Items = []istore.Item{{ID: "i", URL: "https://news.example/a", Title: "A fork is tested"}, {ID: "j", URL: "https://news.example/b", Title: "A client has a new name"}, {ID: "k", URL: "https://news.example/c", Title: "Agents wrote a parser"}}
		b.Stories = []istore.Story{
			{ID: "s", Headline: "A fork is tested", Items: []string{"i"}, Research: &istore.Research{Core: "A fork is tested.", Facts: []istore.Fact{{ID: 1, Quote: "Two client teams tested the fork.", Page: "https://news.example/a"}, {ID: 2, Quote: "Agents wrote a parser.", Page: "https://news.example/c"}}}},
			{ID: "t", Headline: "A client has a new name", Items: []string{"j"}, Research: &istore.Research{Core: "A client has a new name.", Facts: []istore.Fact{{ID: 1, Quote: "The client is now called Reef.", Page: "https://news.example/b"}}}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	test := ownFactsTest(t)
	test.Cases = []lab.Case{{No: 1, Brief: b.ID, Story: "s"}, {No: 2, Brief: b.ID, Story: "t"}}
	s.laboratory.tests = []lab.Test{test}
	s.laboratory.make = func() (*lab.Lab, error) {
		return &lab.Lab{Store: st, Model: answer, Embed: agentsApart,
			Draft: func(context.Context, string, istore.Story, time.Time) ([]istore.Draft, error) {
				return []istore.Draft{{Headline: "The fork nears"}}, nil
			},
			Turn: func(ctx context.Context) (func(), error) {
				return s.researchTurn.takeBehind(ctx, func(int) {})
			}}, nil
	}
	s.laboratory.atStart(lab.Last(st))
}

// agentsApart gives a text of agents a point across from every other.
func agentsApart(_ context.Context, texts []string) ([][]float32, error) {
	var points [][]float32
	for _, t := range texts {
		if strings.Contains(t, "Agents") {
			points = append(points, []float32{0, 1})
		} else {
			points = append(points, []float32{1, 0})
		}
	}
	return points, nil
}

// tellsBackground is a model that writes a background.
func tellsBackground(context.Context, stories.Ask) (string, error) {
	return `{"background":"Teams test every fork.","sides":[],"maker":""}`, nil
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
	s := laboratoryWith(t, tellsBackground)
	if st := s.Laboratory(); st.Running || st.Total != 2 || st.Done != 0 || st.Seconds != 2*ownFactsTest(t).Seconds {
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
	if came := st.Tests[0].Came; came[0].Came != lab.Told || came[0].Said != "1 of 2 facts" || len(came[0].Ways) != 2 || came[1].Came != lab.Whole {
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
