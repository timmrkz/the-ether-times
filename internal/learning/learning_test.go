package learning

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

const model, dir = "/models/gemma.gguf", "/app/learned"

// mac is a Mac whose training is done by the test.
type mac struct {
	*Preparer
	fs afero.Fs
}

// answers stands in for the language model: a lesson's two sentences are right.
func answers(_ context.Context, a stories.Ask) (string, error) {
	if a.Choices != nil {
		return `[[1,0,0,0],[1,0,0,0]]`, nil
	}
	return `{"news":1}`, nil
}

// newMac has a brief of four stories sent on each of days.
func newMac(t *testing.T, days ...string) *mac {
	t.Helper()
	fs := afero.NewMemMapFs()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	s, err := store.Open(fs, "/app", func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	m := &mac{fs: fs, Preparer: &Preparer{Folder: Folder{Store: s, Files: fs, Dir: dir, Model: model},
		Turn:   func(context.Context) (func(), error) { return func() {}, nil },
		Editor: &stories.Editor{Store: s, Model: answers}}}
	for _, day := range days {
		m.sends(t, day)
	}
	return m
}

// sends has a brief of four stories go out on day.
func (m *mac) sends(t *testing.T, day string) {
	t.Helper()
	at, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	at = at.Add(9 * time.Hour)
	b, err := m.Store.NewBrief(at, at.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Store.UpdateBrief(b.ID, func(b *store.Brief) error {
		for i := range 4 {
			id := fmt.Sprintf("%s-%d", day, i)
			b.Items = append(b.Items, store.Item{ID: "of-" + id, Kind: "post", Text: "The client of Nethermind is out and nodes can take it now.", At: at.Add(-time.Hour)})
			b.Stories = append(b.Stories, store.Story{ID: id, State: store.StateAccept, Items: []string{"of-" + id}, Research: &store.Research{}, Mine: true,
				HandEdit: &store.Draft{Headline: "Nethermind ships", Blurb: "The client is out, and nodes can take it now."}})
			b.Order = append(b.Order, id)
		}
		b.Step = store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// prepares is the lessons that lie ready after a Prepare.
func (m *mac) prepares(t *testing.T) asked {
	t.Helper()
	if _, err := m.Prepare(t.Context()); err != nil {
		t.Fatal(err)
	}
	return m.waiting(t)
}

func (m *mac) waiting(t *testing.T) (a asked) {
	t.Helper()
	if _, err := m.read(askedFile, &a); err != nil {
		t.Fatal(err)
	}
	return a
}

// trains stands in for evening.py: it learns from the first n lessons and, where
// off is not nil, measures how far off the model is by layer.
func (m *mac) trains(t *testing.T, n int, off map[string][]float64) {
	t.Helper()
	if !m.Waits() {
		t.Fatal("no lessons lie ready")
	}
	a := m.waiting(t)
	files := map[string]any{"state.json": 1, "state-1.safetensors": 1}
	done := []string{}
	for _, l := range a.Learn[:n] {
		done = append(done, l.Story)
	}
	files[doneFile] = done
	if off != nil {
		files["now-1.gguf"] = 1
		files[resultFile] = map[string]any{"best": map[string]any{"file": "now-1.gguf", "off": off[JustTaught]}, "looks": []any{map[string]any{"off": off[JustTaught]}},
			"off": off, "whole": n == len(a.Learn), "lessons": n}
	}
	for name, v := range files {
		if err := m.write(name, v); err != nil {
			t.Fatal(err)
		}
	}
}

func (m *mac) settles(t *testing.T) *Look {
	t.Helper()
	look, err := m.Settle()
	if err != nil {
		t.Fatal(err)
	}
	return look
}

func (m *mac) left(t *testing.T) bool {
	t.Helper()
	left, err := m.Left()
	if err != nil {
		t.Fatal(err)
	}
	return left
}

func (m *mac) files(t *testing.T) string {
	t.Helper()
	all, err := afero.ReadDir(m.fs, dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range all {
		names = append(names, f.Name())
	}
	return strings.Join(names, " ")
}

func told(ls []stories.Lesson) (days []string) {
	for _, l := range ls {
		if day := l.Story[:len(time.DateOnly)]; !slices.Contains(days, day) {
			days = append(days, day)
		}
	}
	return days
}

// helped is a training that brought the model closer.
func helped() map[string][]float64 {
	return map[string][]float64{AsItCame: {2, 2, 2, 2}, JustTaught: {1, 1, 1, 1}}
}

// The model learns from the briefs before the last, the newest first, is measured
// on the last one alone, and drafts are written with what it learned from then on,
// where that brings it closer. Then there is nothing to do until the next brief.
func TestTheModelLearnsFromTheBriefsBeforeTheLast(t *testing.T) {
	t.Parallel()
	m := newMac(t, "2026-12-20", "2026-12-21", "2026-12-22")
	if !m.left(t) || m.Waits() {
		t.Fatal("a brief went out and nothing is left to prepare")
	}
	a := m.prepares(t)
	if !slices.Equal(told(a.Learn), []string{"2026-12-21", "2026-12-20"}) || len(a.Learn) != 8 || !slices.Equal(told(a.Check), []string{"2026-12-22"}) || a.Used != "" {
		t.Errorf("it is to learn from %v, be measured on %v and used %q", told(a.Learn), told(a.Check), a.Used)
	}
	if m.left(t) {
		t.Error("the lessons lie ready and are left to prepare")
	}
	m.trains(t, 8, helped())
	look := m.settles(t)
	if look == nil || look.Uses != JustTaught || look.Lessons != 8 || look.Stories != 4 || look.Off[AsItCame] != 2 || look.Brief != "2026-12-22" {
		t.Fatalf("it came to %+v", look)
	}
	if got := m.Layer(); got != dir+"/write-1.gguf" {
		t.Errorf("drafts are written with %q", got)
	}
	if got := m.files(t); got != "state-1.safetensors state.json write-1.gguf" {
		t.Errorf("there lies %s", got)
	}
	if m.left(t) || m.Waits() || m.settles(t) != nil {
		t.Error("something is left to do")
	}
	another := m.Folder
	another.Model = "/models/another.gguf"
	if got := another.Layer(); got != "" {
		t.Errorf("another model is given %q", got)
	}
	m.sends(t, "2026-12-23")
	if a := m.prepares(t); a.Used != "write-1.gguf" || a.Learn[0].Story != "2026-12-22-0" || len(a.Learn) != 12 {
		t.Errorf("after the next brief it goes on with %d lessons from %s and %q", len(a.Learn), a.Learn[0].Story, a.Used)
	}
}

// What it never learned from always comes first, and what was sent before the app
// learned comes a brief at a time.
func TestWhatIsNewComesFirst(t *testing.T) {
	t.Parallel()
	var days []string
	for d := range 9 {
		days = append(days, fmt.Sprintf("2026-12-%02d", 10+d))
	}
	m := newMac(t, days...)
	if a := m.prepares(t); len(a.Learn) != lessonsMost || a.Learn[0].Story != "2026-12-17-0" {
		t.Fatalf("with 32 stories it never learned from it is given %d", len(a.Learn))
	}
	m.trains(t, lessonsMost, helped())
	m.settles(t)
	m.sends(t, "2026-12-19")
	if a := m.prepares(t); len(a.Learn) != lessonsMost || !slices.Equal(told(a.Learn), []string{"2026-12-18", "2026-12-11", "2026-12-10", "2026-12-17", "2026-12-16", "2026-12-15"}) {
		t.Errorf("then it is given %d, those of %v", len(a.Learn), told(a.Learn))
	}
}

// A story whose asks fail is passed over, and with none left that is a fault, so the
// brief is tried again.
func TestAStoryThatFailsStopsNoOther(t *testing.T) {
	t.Parallel()
	m := newMac(t, "2026-12-21", "2026-12-22")
	gone, asks := errors.New("the model is gone"), 0
	m.Editor.Model = func(ctx context.Context, a stories.Ask) (string, error) {
		if asks++; asks == 1 {
			return "", gone
		}
		return answers(ctx, a)
	}
	if a := m.prepares(t); len(a.Check) != 3 || len(a.Learn) != 4 {
		t.Errorf("one story failed and it is measured on %d and learns from %d", len(a.Check), len(a.Learn))
	}
	m.sends(t, "2026-12-23")
	m.Editor.Model = func(context.Context, stories.Ask) (string, error) { return "", gone }
	if n, err := m.Prepare(t.Context()); n != 0 || err == nil || !m.left(t) {
		t.Errorf("without a model it gives %d lessons, %v", n, err)
	}
}

// A layer cut short, or gone, is not written with.
func TestATornLayerIsNotUsed(t *testing.T) {
	t.Parallel()
	m := newMac(t, "2026-12-21", "2026-12-22")
	m.prepares(t)
	m.trains(t, 4, helped())
	m.settles(t)
	if m.Layer() == "" {
		t.Fatal("it is written with no layer")
	}
	if err := afero.WriteFile(m.fs, m.Layer(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := m.Layer(); got != "" {
		t.Errorf("a layer of nothing is written with, %s", got)
	}
}

// What a training of an earlier brief left behind is not taken for the next one's.
func TestWhatAnEarlierTrainingLeftIsNotTaken(t *testing.T) {
	t.Parallel()
	m := newMac(t, "2026-12-21", "2026-12-22")
	m.prepares(t)
	m.trains(t, 4, helped())
	m.sends(t, "2026-12-23")
	m.prepares(t)
	if look := m.settles(t); look != nil || !m.Waits() {
		t.Errorf("the next brief came to %+v without a lesson", look)
	}
}

// A training an ask ends keeps what it learned, and the next
// goes on with the stories it had not come to.
func TestATrainingThatIsEndedIsGoneOnWith(t *testing.T) {
	t.Parallel()
	m := newMac(t, "2026-12-20", "2026-12-21", "2026-12-22")
	m.prepares(t)
	m.trains(t, 5, nil)
	if look := m.settles(t); look != nil || !m.Waits() || m.Layer() != "" {
		t.Fatalf("ended before it was measured it came to %+v, and drafts are written with %q", look, m.Layer())
	}
	if a := m.waiting(t); len(a.Learn) != 3 || a.Learn[0].Story != "2026-12-20-1" {
		t.Errorf("%d lessons are left", len(a.Learn))
	}
	m.trains(t, 1, helped())
	m.settles(t)
	if a := m.waiting(t); len(a.Learn) != 2 || a.Used != "write-1.gguf" {
		t.Errorf("%d lessons are left, and it uses %q", len(a.Learn), a.Used)
	}
	m.trains(t, 2, map[string][]float64{AsItCame: {2, 2, 2, 2}, InUse: {1, 1, 1, 1}, JustTaught: {3, 1, 1, 1}})
	if look := m.settles(t); look.Uses != InUse || m.Layer() != dir+"/write-1.gguf" || m.Waits() {
		t.Errorf("it came to %+v and writes with %q", look, m.Layer())
	}
}

// Only a layer closer on the whole and for most stories comes into use, and one
// that no longer helps goes out.
func TestTheClosestLayerIsWrittenWith(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		none, used, now []float64
		want            string
	}{
		"learned something":             {[]float64{3, 3, 3}, nil, []float64{2, 2, 2}, JustTaught},
		"one odd story":                 {[]float64{3, 3, 9}, nil, []float64{4, 4, 2}, AsItCame},
		"no better than the one in use": {[]float64{3, 3, 3}, []float64{1, 1, 1}, []float64{2, 2, 2}, InUse},
		"better than the one in use":    {[]float64{3, 3, 3}, []float64{2, 2, 2}, []float64{1, 1, 1}, JustTaught},
		"none helps any more":           {[]float64{1, 1, 1}, []float64{2, 2, 2}, []float64{3, 3, 3}, AsItCame},
	} {
		if got := closest(c.none, c.used, c.now); got != c.want {
			t.Errorf("%s: it writes with %s, want %s", name, got, c.want)
		}
	}
}

// What got worse than nothing is thrown away whole, and the next brief starts
// from the model as it came.
func TestWhatIsWorseThanNothingIsBegunAnew(t *testing.T) {
	t.Parallel()
	m := newMac(t, "2026-12-20", "2026-12-21", "2026-12-22")
	m.prepares(t)
	m.trains(t, 4, map[string][]float64{AsItCame: {2, 2, 2, 2}, JustTaught: {3, 3, 3, 3}})
	if look := m.settles(t); look.Uses != AsItCame || !look.Again || m.Waits() || m.left(t) {
		t.Fatalf("it came to %+v", look)
	}
	if got := m.files(t); got != "" {
		t.Errorf("there is still %s", got)
	}
	m.sends(t, "2026-12-23")
	if a := m.prepares(t); len(a.Learn) != 12 {
		t.Errorf("it begins anew with %d lessons", len(a.Learn))
	}
}

// The first brief teaches nothing, since there is none before it, and is not
// asked about again.
func TestTheFirstBriefHasNothingToLearnFrom(t *testing.T) {
	t.Parallel()
	m := newMac(t, "2026-12-22")
	if n, err := m.Prepare(t.Context()); n != 0 || err != nil || m.Waits() || m.left(t) {
		t.Errorf("there are %d lessons, %v", n, err)
	}
}

// What a training left that cannot be read is taken away, and says why once.
func TestAFileThatCannotBeReadIsTakenAway(t *testing.T) {
	t.Parallel()
	m := newMac(t, "2026-12-21", "2026-12-22")
	m.prepares(t)
	if err := afero.WriteFile(m.fs, dir+"/"+doneFile, []byte("["), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Settle(); err == nil {
		t.Error("a file cut short is no fault")
	}
	if look := m.settles(t); look != nil || !m.Waits() {
		t.Errorf("it came to %+v", look)
	}
}
