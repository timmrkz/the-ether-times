package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/lab"
	"ethertimes/internal/review"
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

// The Laboratory writes the drafts of a story of a brief that went out from the research
// it had and from one made anew, and leaves every file of the app as it was.
func TestAStoryIsDraftedBothWaysOnACopy(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	now, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	id := now.LeftOut[0].ID
	link := "https://github.com/example/rollup/pull/7"
	if err := s.store.data.UpdateBrief(now.Brief, func(b *istore.Brief) error {
		for i := range b.Items {
			b.Items[i].Links = []string{link}
		}
		for i := range b.Stories {
			if b.Stories[i].ID == id {
				b.Stories[i].HandEdit = &istore.Draft{Headline: "Words of the user's own", Blurb: "They came of the old drafts."}
				b.Stories[i].Drafts = []istore.Draft{{Headline: "The rollup lowers its fees"}}
				b.Stories[i].Research = &istore.Research{Core: "The rollup lowers its fees.", Questions: []istore.Question{{ID: 1, Text: "What did it read?", Own: true, State: istore.QuestionAnswered, Best: 1}},
					Facts: []istore.Fact{{ID: 1, Quote: "The old research read this alone.", Page: "https://old.example/a"}}}
			}
		}
		b.Order = append(b.Order, id)
		b.Step = istore.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var asked []string
	s.pages = func(_ context.Context, at string) (istore.Linked, error) {
		if at != link {
			return istore.Linked{}, errors.New("not found")
		}
		return istore.Linked{Title: "Lower the fee floor", Text: "This change lowers the fee floor of the rollup to a tenth of what it was."}, nil
	}
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		switch {
		case strings.Contains(a.Schema, `"line"`) && strings.Contains(a.Schema, `"links"`):
			t.Error("the language model was asked to note a page, the way there was")
		case strings.Contains(a.Schema, `"drafts"`):
			mu.Lock()
			asked = append(asked, a.User)
			mu.Unlock()
		}
		return standInModel(ctx, a)
	}
	s.marks = marking()
	s.embed = func(_ context.Context, texts []string) ([][]float32, error) {
		out := make([][]float32, len(texts))
		for i := range out {
			out[i] = []float32{1, 0}
		}
		return out, nil
	}
	before := filesOf(t, s.store.files)
	p, err := s.draftedBothWays(t.Context(), lab.Case{Brief: now.Brief, Story: id})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Had.Drafts) == 0 || len(p.New.Drafts) == 0 || p.Pages == 0 || p.Without != "" {
		t.Errorf("the drafts came to %+v", p)
	}
	if len(asked) != len(p.Had.Asks)+len(p.New.Asks) || len(p.Had.Asks) == 0 || len(p.New.Asks) == 0 {
		t.Errorf("%d asks for drafts are kept of the old side and %d of the new, of %d", len(p.Had.Asks), len(p.New.Asks), len(asked))
	}
	for _, a := range p.Had.Asks {
		if !strings.Contains(a, "The old research read this alone") || strings.Contains(a, "Words of the user's own") {
			t.Errorf("for the old side Write was handed\n%s", a)
		}
	}
	for _, a := range p.New.Asks {
		if strings.Contains(a, "The old research") || strings.Contains(a, "Words of the user's own") || !strings.Contains(a, "lowers the fee floor") {
			t.Errorf("for the new side Write was handed\n%s", a)
		}
	}
	if after := filesOf(t, s.store.files); !maps.Equal(before, after) {
		t.Error("the test changed the app's own files")
	}
	// Without the reading model the new side would be the old way once more.
	s.marks = nil
	if _, err := s.newLab(); err == nil || !strings.Contains(err.Error(), "reading model") {
		t.Errorf("without the reading model the Laboratory says %v", err)
	}
}

// A story of the copy stands in its brief with no drafts between the two ways, and each was
// researched a second time beside the test on the user's Mac on 30 December 2026.
func TestACopyResearchesNothingByItself(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	now, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	id := now.LeftOut[0].ID
	if err := s.store.data.UpdateBrief(now.Brief, func(b *istore.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == id {
				b.Stories[i].State = istore.StateBrief
			}
		}
		b.Order = append(b.Order, id)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	on, err := s.beside(now.Brief)
	if err != nil {
		t.Fatal(err)
	}
	on.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		t.Error("the copy asked the language model by itself")
		return standInModel(ctx, a)
	}
	after, err := on.worked(nil)
	if err != nil {
		t.Fatal(err)
	}
	on.researchRuns.Wait()
	if !slices.ContainsFunc(after.InBrief, func(r review.Row) bool { return r.ID == id && r.ToDraft }) {
		t.Fatal("the story does not wait for its first drafts, so nothing was tried")
	}
	if on.redrafts.has(now.Brief, id) {
		t.Error("work on the story goes on in the copy")
	}
}

// filesOf is every file of files with its content.
func filesOf(t *testing.T, files afero.Fs) map[string]string {
	t.Helper()
	out := map[string]string{}
	if err := afero.Walk(files, "/", func(path string, info fs.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		body, err := afero.ReadFile(files, path)
		out[path] = string(body)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}
