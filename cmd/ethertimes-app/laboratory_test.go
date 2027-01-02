package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/lab"
	"ethertimes/internal/memory"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// aLaboratory gives s two past stories and a made-up test with a case for each,
// that finds nothing to try on the second and asks answer about the first.
func aLaboratory(t *testing.T, s *EtherTimes, answer stories.Model) {
	t.Helper()
	st := s.store.data
	b, err := st.NewBrief(testNow, testNow.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *istore.Brief) error {
		b.Stories = []istore.Story{
			{ID: "s", Headline: "A fork is tested", Research: &istore.Research{Core: "A fork is tested.", Facts: []istore.Fact{{ID: 1, Quote: "Two client teams tested the fork.", Page: "https://news.example/a"}}}},
			{ID: "t", Headline: "A client has a new name", Research: &istore.Research{Core: "A client has a new name."}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.laboratory.tests = []lab.Test{{
		Key: "made", Tab: "Made up", Name: "Does the model answer?", Does: "Asks once a story.", Costs: "Costs nothing.", Seconds: 65,
		Says: lab.Words{Told: "Answered", Whole: "Nothing to ask"}, Head: "Facts", Means: "Answered is a story the model said something of.",
		Cases: []lab.Case{{No: 1, Brief: b.ID, Story: "s"}, {No: 2, Brief: b.ID, Story: "t"}},
		Try: func(ctx context.Context, l *lab.Lab, a lab.Asked) (lab.Outcome, error) {
			n := len(a.Story.Found().Facts)
			if n == 0 {
				return lab.Outcome{Came: lab.Whole, Said: "none"}, nil
			}
			_, err := l.Model(ctx, stories.Ask{User: a.Story.Found().Core})
			return lab.Outcome{Came: lab.Told, Said: fmt.Sprintf("%d fact", n)}, err
		},
	}}
	s.laboratory.make = func() (*lab.Lab, error) {
		return &lab.Lab{Store: st, Model: answer, Turn: func(ctx context.Context) (func(), error) {
			return s.researchTurn.takeBehind(ctx, func(int) {})
		}}, nil
	}
	s.laboratory.atStart(lab.Last(st))
}

// aComparison adds a test of the same two stories to s, each told by both
// memories, for the page to show its versions side by side.
func aComparison(s *EtherTimes) {
	l := &s.laboratory
	line := func(said string, near int) memory.Lit {
		return memory.Lit{Line: said, From: []string{}, Parts: []memory.Part{}, Says: 4, Near: near}
	}
	l.tests = append(l.tests, lab.Test{
		Key: "both", Tab: "New and old", Name: "Which tells better?", Does: "Tells each story twice.", Costs: "Costs nothing.", Seconds: 1,
		Says: lab.Words{Told: "Told"}, Cases: l.tests[0].Cases,
		Try: func(_ context.Context, _ *lab.Lab, a lab.Asked) (lab.Outcome, error) {
			of := a.Story.Headline
			return lab.Outcome{Came: lab.Told, Light: &memory.Shone{
				Headline: of, Steps: []memory.Lit{line(of+", as of old.", 4)}, Written: "The old paragraph: " + of + ".",
				Anew: []memory.Lit{line(of+", anew.", 2), line("And more.", 4)}, AnewWritten: "The new paragraph: " + of + ".", Sent: "As sent: " + of + ".",
			}}, nil
		},
	})
	l.atStart(lab.Last(s.store.data))
}

// answersAnything is a model that answers whatever it is asked.
func answersAnything(context.Context, stories.Ask) (string, error) { return "{}", nil }

func laboratoryWith(t *testing.T, answer stories.Model) *EtherTimes {
	t.Helper()
	s := &EtherTimes{store: memoryStore()}
	aLaboratory(t, s, answer)
	return s
}

// The tests run once pressed for, and what came of them is there after a
// restart and goes into a report as it is kept.
func TestTheLaboratoryKeepsWhatCameOfATest(t *testing.T) {
	s := laboratoryWith(t, answersAnything)
	if st := s.Laboratory(); st.Running || st.Total != 2 || st.Done != 0 || st.Seconds != 2*65 {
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
	if came := st.Tests[0].Came; came[0].Came != lab.Told || came[0].Said != "1 fact" || came[1].Came != lab.Whole {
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

// A run that was stopped is not gone on with once the app was updated or another language model is picked, and the page
// says so at once.
func TestAnotherBuildOrModelRunsTheTestsAnew(t *testing.T) {
	s := laboratoryWith(t, answersAnything)
	l := &s.laboratory
	l.kept = lab.Kept{Build: "one", Writer: "Large", Came: map[string][]lab.Outcome{"made": {{No: 1, Came: lab.Told}}}}
	build, writer := "one", "Large"
	l.by = func() (string, string) { return build, writer }
	l.picked()
	if st := s.Laboratory(); st.Anew || st.Seconds != 65 {
		t.Errorf("with its own build and model the page says %+v", st)
	}
	for _, by := range [][2]string{{"one", "Small"}, {"two", "Large"}} {
		build, writer = by[0], by[1]
		l.picked()
		if st := s.Laboratory(); !st.Anew || st.Seconds != 2*65 {
			t.Errorf("with %v the page says %+v", by, st)
		}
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
