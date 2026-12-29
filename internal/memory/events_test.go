package memory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// judge is a language model that takes two posts for one event when both hold
// the same first word, and counts how often it was asked.
type judge struct {
	mu    sync.Mutex
	asked int
	fails int
}

func (j *judge) model(_ context.Context, a stories.Ask) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.asked++
	if j.fails > 0 && j.asked >= j.fails {
		return "", errors.New("the model is gone")
	}
	first, second, _ := strings.Cut(a.User, "Second: ")
	if strings.Fields(strings.TrimPrefix(first, "First: "))[0] == strings.Fields(second)[0] {
		return "[[0.02,0.98]]", nil
	}
	return "[[0.97,0.03]]", nil
}

// pairs is n pairs of posts named by day, half of one event, whose hints say so
// plainly when clear, and say nothing when not.
func pairs(day string, n int, clear bool) (out []stories.Pair) {
	for i := range n {
		one := i%2 == 0
		a, b := fmt.Sprintf("event%d", i), fmt.Sprintf("other%d", i)
		if one {
			b = a
		}
		hints := []float64{0.77, 0.3, 0.3, 0.3}
		if clear {
			hints = []float64{0.72, 0.1, 0, 0}
			if one {
				hints = []float64{0.83, 0.6, 0.6, 0.7}
			}
		}
		out = append(out, stories.Pair{
			A: store.Item{ID: fmt.Sprintf("%s-a%d", day, i), Title: a}, B: store.Item{ID: fmt.Sprintf("%s-b%d", day, i), Title: b}, Hints: hints,
		})
	}
	return out
}

func (w *world) same(j *judge, brief string, ps []stories.Pair) (map[[2]string]bool, Paired) {
	w.t.Helper()
	said, did, err := w.SameEvent(context.Background(), j.model, 2, brief, ps, func() time.Time { return noon })
	if err != nil {
		w.t.Fatal(err)
	}
	return said, did
}

func TestThePostsInDoubtAreAskedOnce(t *testing.T) {
	w, j := newWorld(t), &judge{}
	id := w.day()
	ps := pairs("one", 6, true)
	said, did := w.same(j, id, ps)
	for i, p := range ps {
		if one, there := said[p.Key()]; !there || one != (i%2 == 0) {
			t.Errorf("pair %d is settled %v, %v", i, one, there)
		}
	}
	if did.Asked != 6 || did.Known != 0 || did.Settled != 0 {
		t.Errorf("the first time: %+v", did)
	}
	if _, did := w.same(j, id, ps); did.Known != 6 || j.asked != 6 {
		t.Errorf("the second time: %+v, and the model was asked %d times in all", did, j.asked)
	}
}

func TestTheMoreItWasToldTheLessItAsks(t *testing.T) {
	w, j := newWorld(t), &judge{}
	for d := range 4 {
		w.same(j, w.day(), pairs(fmt.Sprint("d", d), 50, true))
	}
	// A brief is judged by what the others taught, so it takes three.
	if j.asked < 150 {
		t.Fatalf("it settled pairs after %d answers", j.asked)
	}
	before := j.asked
	said, did := w.same(j, w.day(), pairs("now", 50, true))
	if did.Settled < 40 || j.asked-before != did.Asked || did.Asked != did.Checked || did.Off != 0 {
		t.Errorf("after four briefs: %+v", did)
	}
	for i, p := range pairs("now", 50, true) {
		if said[p.Key()] != (i%2 == 0) {
			t.Errorf("it settled pair %d wrong", i)
		}
	}
	// What it settled itself is no lesson.
	e, err := w.Events()
	if err != nil {
		t.Fatal(err)
	}
	if e.Answers != j.asked {
		t.Errorf("it learned from %d answers, though it was told %d", e.Answers, j.asked)
	}
}

func TestHintsThatSayNothingSettleNothing(t *testing.T) {
	w, j := newWorld(t), &judge{}
	for d := range 4 {
		w.same(j, w.day(), pairs(fmt.Sprint("d", d), 50, false))
	}
	if _, did := w.same(j, w.day(), pairs("now", 50, false)); did.Settled != 0 || did.Asked != 50 {
		t.Errorf("with hints that say nothing: %+v", did)
	}
}

func TestWhatTheUserPutsRightTeaches(t *testing.T) {
	for name, stands := range map[string]struct {
		pair    int
		stories []store.Story
	}{
		"two stories of one brief sent": {0, []store.Story{{ID: "s", Items: []string{"d-a0"}, State: store.StateBrief}, {ID: "t", Items: []string{"d-b0"}, State: store.StateBrief}}},
		"a split":                       {0, []store.Story{{ID: "s", Items: []string{"d-a0"}, Apart: []string{"t"}}, {ID: "t", Items: []string{"d-b0"}, Apart: []string{"s"}}}},
		"a merge":                       {1, []store.Story{{ID: "s", Items: []string{"d-a1", "d-b1"}, Merged: []string{"t"}}}},
	} {
		w, j := newWorld(t), &judge{}
		id := w.day()
		w.same(j, id, pairs("d", 2, false))
		chosen, err := w.Store.Choices(id)
		if err != nil || len(chosen) != 2 {
			t.Fatal(chosen, err)
		}
		// Settled by the weights alone it would teach nothing.
		for i := range chosen {
			chosen[i].By = store.ChosenByWeights
		}
		got := eventLessons(store.Brief{Step: store.StepSent, Stories: stands.stories}, chosen)
		if len(got) != 1 || got[0].Right != (stands.pair == 1) || got[0].Counts != asMuchAs {
			t.Errorf("%s taught %+v", name, got)
		}
	}
}

func TestAnswersAreKeptWhenTheModelGoes(t *testing.T) {
	w, j := newWorld(t), &judge{fails: 4}
	id := w.day()
	said, did, err := w.SameEvent(context.Background(), j.model, 2, id, pairs("d", 6, true), func() time.Time { return noon })
	if err == nil || len(said) != did.Asked || did.Asked == 0 || did.Asked+did.Left != 6 {
		t.Errorf("%d settled, %+v, %v", len(said), did, err)
	}
	if chosen, _ := w.Store.Choices(id); len(chosen) != did.Asked {
		t.Errorf("%d answers are kept of %d", len(chosen), did.Asked)
	}
}
