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

// answersLessons stands in for the language model as the lessons are made, whose
// sentences are all right, and as a story is drafted, with layer where it asks for it.
func answersLessons(layer string) func(context.Context, stories.Ask) (string, error) {
	return func(_ context.Context, a stories.Ask) (string, error) {
		switch {
		case a.Choices != nil:
			var n int
			_, after, _ := strings.Cut(a.Schema, `"minItems":`)
			_, _ = fmt.Sscan(after[:strings.IndexByte(after, ',')], &n)
			return "[" + strings.Join(slices.Repeat([]string{"[1,0,0,0]"}, n), ",") + "]", nil
		case !strings.Contains(a.Schema, `"drafts"`):
			return `{"news":1}`, nil
		}
		if a.Learned {
			a.Wrote(layer)
		}
		return `{"aim":"","drafts":[{"angle":"change","headline":"The client is out","blurb":"Nodes can take it now."}]}`, nil
	}
}

// learningWith is an app that sent a brief of three stories on two days, with trainer in
// place of the training.
func learningWith(t *testing.T, trainer *standInTrainer) (*EtherTimes, istore.Brief) {
	t.Helper()
	st, err := openStoreIn(afero.NewMemMapFs(), "/app", testClock)
	if err != nil {
		t.Fatal(err)
	}
	var last istore.Brief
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
		if last, err = st.data.Brief(b.ID); err != nil {
			t.Fatal(err)
		}
	}
	s := &EtherTimes{store: st, askModel: answersLessons("write-1.gguf"), keeping: newKeeping()}
	trainer.files = st.files
	s.learner.trainer, s.learner.quiet, s.learner.room = trainer, time.Nanosecond, 1
	s.researchTurn.room = func() int { return 1 }
	return s, last
}

// Once a brief is out the model learns from the ones before it, an ask in between
// only puts that off, the model is loaded again after it, and from then on some
// stories are drafted with what it learned, which their drafts say.
func TestTheAppLearnsFromTheBriefsItSent(t *testing.T) {
	t.Parallel()
	f := &standInTrainer{first: func(context.Context) error { return engine.ErrGaveBack }}
	s, last := learningWith(t, f)
	model := s.store.layers("").Model
	if got := s.store.machine.Learned(model); got != "" || s.editor().Learns != nil {
		t.Fatalf("before any lesson the drafts are written with %q", got)
	}
	s.wentOut(last)
	s.learner.runs.Wait()
	if want := []string{"2026-12-21-0", "2026-12-21-1", "2026-12-21-2"}; len(f.asked) != 2 || !slices.Equal(f.asked[0], want) || !slices.Equal(f.asked[1], want) {
		t.Errorf("it was to learn from %v", f.asked)
	}
	if got := s.store.machine.Learned(model); !strings.HasSuffix(got, "learned/write-1.gguf") {
		t.Errorf("the model is loaded with %q", got)
	}
	select {
	case <-s.keeping.wake:
	default:
		t.Error("the model is not loaded again")
	}
	e, sides := s.editor(), map[bool]string{}
	for i := range 40 {
		id := fmt.Sprintf("story %d", i)
		anew := last.Stories[0]
		anew.ID, anew.Drafts, anew.HandEdit, anew.Mine = id, nil, nil, false
		drafts, err := e.WriteAnew(t.Context(), last.ID, anew, last.Window.To)
		if err != nil || len(drafts) == 0 {
			t.Fatalf("it wrote %v, %v", drafts, err)
		}
		sides[e.Learns(id)] = drafts[0].Learned
	}
	if sides[true] != "write-1.gguf" || sides[false] != "" || len(sides) != 2 {
		t.Errorf("the drafts are written with %v", sides)
	}
	s.learnSoon()
	s.learner.runs.Wait()
	if len(f.asked) != 2 {
		t.Errorf("with nothing new it learned again, from %v", f.asked[2:])
	}
}

// A Publish and a Collect have the model learn, by themselves.
func TestAPublishAndACollectHaveTheModelLearn(t *testing.T) {
	s, _ := publishingWith(t)
	f := &standInTrainer{files: s.store.files}
	s.askModel, s.learner.trainer, s.learner.quiet, s.learner.room = answersLessons(""), f, time.Nanosecond, 1
	prepared := func() string {
		t.Helper()
		s.learner.runs.Wait()
		had, err := s.store.layers("").Read()
		if err != nil {
			t.Fatal(err)
		}
		return had.Of
	}
	id := s.newest()
	if _, err := s.Publish("", seen(t, s)); err != nil {
		t.Fatal(err)
	}
	if got := prepared(); got != id {
		t.Errorf("after Publish it prepared for the brief %q, want %q", got, id)
	}
	if err := s.store.data.KeepLearned([]byte("{}")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.afterCollect(id); err != nil {
		t.Fatal(err)
	}
	if got := prepared(); got != id {
		t.Errorf("after Collect it prepared for the brief %q, want %q", got, id)
	}
}

// Quit ends a training, which goes on where it was once the app is open again and
// something calls for it.
func TestQuitEndsTheLearning(t *testing.T) {
	s, _ := publishingWith(t)
	began := make(chan struct{})
	other, _ := learningWith(t, &standInTrainer{first: func(ctx context.Context) error {
		close(began)
		<-ctx.Done()
		return ctx.Err()
	}})
	s.store.data, s.store.files, s.store.dir, s.askModel = other.store.data, other.store.files, other.store.dir, other.askModel
	s.learner.trainer, s.learner.quiet, s.learner.room = other.learner.trainer, time.Nanosecond, 1
	s.learnSoon()
	<-began
	s.closeDown()
	s.learner.begin(func(context.Context) { t.Error("it learns after the app quit") })
	s.learner.runs.Wait()
	if !s.store.layers("").Waits() {
		t.Error("what it had left to learn is gone")
	}
}

// The model's memory is given away only while nothing works that would ask it.
func TestTheModelStaysWhileTheAppWorks(t *testing.T) {
	s, _ := publishingWith(t)
	if !s.mayLearn() {
		t.Fatal("at rest the app works")
	}
	_, done := s.begin(s.newest(), "queued", workAs{})
	if s.mayLearn() {
		t.Error("during a Write the model may go")
	}
	done()
	s.laboratory.mu.Lock()
	s.laboratory.state.Running = true
	s.laboratory.mu.Unlock()
	if s.mayLearn() {
		t.Error("while the Laboratory runs the model may go")
	}
}
