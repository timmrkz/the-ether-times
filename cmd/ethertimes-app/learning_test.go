package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The learning goes one at a time. What comes up while it goes is done once after
// it, however often it came up, and the app's end ends it for good.
func TestTheLearningGoesOneAtATime(t *testing.T) {
	t.Parallel()
	var l learner
	began, goOn := make(chan struct{}), make(chan struct{})
	work := func(ctx context.Context) {
		began <- struct{}{}
		select {
		case <-goOn:
		case <-ctx.Done():
		}
	}
	l.begin(work)
	<-began
	l.begin(work)
	l.begin(work)
	goOn <- struct{}{}
	<-began
	goOn <- struct{}{}
	l.runs.Wait()
	l.begin(work)
	<-began
	l.close()
	l.begin(func(context.Context) { t.Error("it learns after the app's end") })
	l.runs.Wait()
}

// standInTrainer learns from each lesson it is given, and says the model came
// closer by it.
type standInTrainer struct {
	files afero.Fs
	// asked is the stories of each training, and first what the first one does in
	// place of learning.
	asked [][]string
	first func(ctx context.Context) error
}

func (*standInTrainer) Ready(context.Context) error { return nil }

func (f *standInTrainer) Do(ctx context.Context, program, _ string, args ...string) ([]byte, error) {
	dir := args[0]
	body, err := afero.ReadFile(f.files, dir+"/asked.json")
	if err != nil {
		return nil, err
	}
	var a struct{ Learn, Check []struct{ Story string } }
	if err := json.Unmarshal(body, &a); err != nil {
		return nil, err
	}
	var done []string
	for _, l := range a.Learn {
		done = append(done, l.Story)
	}
	f.asked = append(f.asked, done)
	if first := f.first; first != nil {
		f.first = nil
		return nil, first(ctx)
	}
	near, far := slices.Repeat([]float64{1}, len(a.Check)), slices.Repeat([]float64{2}, len(a.Check))
	for name, v := range map[string]any{
		"done.json": done, "now-1.gguf": program,
		"result.json": map[string]any{"best": map[string]any{"file": "now-1.gguf", "off": near}, "looks": []any{map[string]any{"off": near}}, "off": map[string]any{"none": far}, "whole": true, "lessons": len(done)},
	} {
		body, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		if err := afero.WriteFile(f.files, dir+"/"+name, body, 0o600); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// Once a brief is out the model learns from the ones before it, an ask in between
// only puts that off, and the drafts are then written with what it learned.
func TestTheAppLearnsFromTheBriefsItSent(t *testing.T) {
	t.Parallel()
	st, err := openStoreIn(afero.NewMemMapFs(), "/app", testClock)
	if err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2026-12-21", "2026-12-22"} {
		at, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		b, err := st.data.NewBrief(at.Add(12*time.Hour), at.Add(-12*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
			for i := range 3 {
				id := fmt.Sprintf("%s-%d", day, i)
				b.Items = append(b.Items, istore.Item{ID: "of-" + id, Kind: "post", Text: "The client is out and nodes can take it now.", At: at})
				b.Stories = append(b.Stories, istore.Story{ID: id, Items: []string{"of-" + id}, Research: &istore.Research{}, Mine: true,
					HandEdit: &istore.Draft{Headline: "The client is out", Blurb: "Nodes can take it now."}})
				b.Order = append(b.Order, id)
			}
			b.Step = istore.StepSent
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	s := &EtherTimes{store: st, askModel: func(context.Context, stories.Ask) (string, error) { return `{"news":1}`, nil }}
	f := &standInTrainer{files: st.files, first: func(context.Context) error { return engine.ErrGaveBack }}
	s.learner.trainer, s.learner.quiet, s.learner.room = f, time.Nanosecond, 1
	s.researchTurn.room = func() int { return 1 }
	if got := st.options().LLMLearned; got != "" {
		t.Fatalf("before any lesson the drafts are written with %q", got)
	}
	s.learner.begin(s.learn)
	s.learner.runs.Wait()
	if want := []string{"2026-12-21-0", "2026-12-21-1", "2026-12-21-2"}; len(f.asked) != 2 || !slices.Equal(f.asked[0], want) || !slices.Equal(f.asked[1], want) {
		t.Errorf("it was to learn from %v", f.asked)
	}
	if got := st.options().LLMLearned; !strings.HasSuffix(got, "learned/write-1.gguf") {
		t.Errorf("the drafts are written with %q", got)
	}
	s.learner.begin(s.learn)
	s.learner.runs.Wait()
	if len(f.asked) != 2 {
		t.Errorf("with nothing new it learned again, from %v", f.asked[2:])
	}
}
