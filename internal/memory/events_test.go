package memory

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
			hints = []float64{0.70, 0, 0, 0}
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
	ps := pairs("one", 6, false)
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

// A Collect asks no more than a few, those in most doubt, the weights settle the
// rest, and the next Collect goes on with those nobody was asked about.
func TestACollectAsksOfThePairsInMostDoubt(t *testing.T) {
	w, j := newWorld(t), &judge{}
	id := w.day()
	unclear, clear := pairs("unclear", askedMost, false), pairs("clear", 20, true)
	all := slices.Concat(clear, unclear)
	said, did := w.same(j, id, all)
	if len(said) != len(all) || did.Asked != askedMost || did.Settled != len(all)-askedMost {
		t.Errorf("of %d pairs %d are settled: %+v", len(all), len(said), did)
	}
	if did.Checked != askedMost/checkOne || did.CheckedOff != 0 {
		t.Errorf("the weights are held to %d of the pairs they are sure of: %+v", askedMost/checkOne, did)
	}
	for i, p := range clear {
		if said[p.Key()] != (i%2 == 0) {
			t.Errorf("the clear pair %d is settled wrong", i)
		}
	}
	if _, did := w.same(j, id, all); did.Known != askedMost || did.Asked != 4+1 {
		t.Errorf("the next Collect: %+v, want the 4 in doubt left over and one to be held to", did)
	}
}

// With no language model every pair is settled all the same.
func TestPairsAreSettledWithNoModel(t *testing.T) {
	w := newWorld(t)
	ps := pairs("d", 6, true)
	said, did, err := w.SameEvent(t.Context(), nil, 1, w.day(), ps, func() time.Time { return noon })
	if err != nil || len(said) != 6 || did.Settled != 6 {
		t.Fatalf("%d settled, %+v, %v", len(said), did, err)
	}
	for i, p := range ps {
		if said[p.Key()] != (i%2 == 0) {
			t.Errorf("pair %d is settled wrong", i)
		}
	}
}

// What is learned is used once it does better on briefs it never saw, and what
// the weights settled themselves is no lesson.
func TestWhatIsLearnedHasToDoBetter(t *testing.T) {
	// turned has the hints of one event say two, which the start gets wrong.
	turned := func(day string) (ps []stories.Pair) {
		for i, p := range pairs(day, 40, false) {
			p.Hints = []float64{0.72, 0.1, 0, 0}
			if i%2 == 0 {
				p.Hints = []float64{0.72, 0.1, 0.9, 0}
			}
			ps = append(ps, p)
		}
		return ps
	}
	for name, of := range map[string]struct {
		pairs   func(day string) []stories.Pair
		learned bool
	}{
		"hints that say something new": {turned, true},
		"hints that say nothing":       {func(day string) []stories.Pair { return pairs(day, 40, false) }, false},
	} {
		w := newWorld(t)
		for d := range 4 {
			id, day := w.day(), fmt.Sprint("d", d)
			var chosen []store.Choice
			for i, p := range of.pairs(day) {
				c := store.Choice{Kind: store.ChoiceEvent, About: p.B.ID, Of: []string{p.A.ID}, Hints: [][]float64{p.Hints}, Way: eventWay, By: store.ChosenByModel}
				if i%2 == 0 {
					c.Best = 1
				}
				own := c
				own.About, own.By = "own"+c.About, store.ChosenByWeights
				chosen = append(chosen, c, own)
			}
			if err := w.Store.AddChoices(id, chosen); err != nil {
				t.Fatal(err)
			}
		}
		e, err := w.Events()
		if err != nil {
			t.Fatal(err)
		}
		if e.Learned != of.learned || e.Answers != 160 || e.Tried != 160 {
			t.Errorf("%s: %+v", name, e)
		}
		if of.learned {
			for i, p := range turned("now") {
				if one, _ := e.Says(p.Hints); one != (i%2 == 0) {
					t.Errorf("pair %d is said wrong", i)
				}
			}
		}
	}
}

func TestOnlyAnActTeachesMore(t *testing.T) {
	split := []store.Story{{ID: "s", Items: []string{"d-a0"}, Apart: []string{"t"}}, {ID: "t", Items: []string{"d-b0"}, Apart: []string{"s"}}}
	for name, c := range map[string]struct {
		pair    int
		by      string
		stories []store.Story
		// counts is what the lesson counts for, -1 for none.
		counts float64
		grade  int
	}{
		"a split":                              {0, store.ChosenByWeights, split, asMuchAs, 0},
		"a merge that brought one of them":     {1, store.ChosenByWeights, []store.Story{{ID: "s", Items: []string{"d-a1", "d-b1"}, Merged: []string{"t"}, Came: []string{"d-b1"}}}, asMuchAs, 0},
		"a merge that brought another post":    {1, store.ChosenByWeights, []store.Story{{ID: "s", Items: []string{"d-a1", "d-b1", "x"}, Merged: []string{"t"}, Came: []string{"x"}}}, -1, 0},
		"a merge that brought both":            {1, store.ChosenByWeights, []store.Story{{ID: "s", Items: []string{"d-a1", "d-b1", "x"}, Merged: []string{"t"}, Came: []string{"d-a1", "d-b1"}}}, -1, 0},
		"two stories left as the app had them": {0, store.ChosenByWeights, []store.Story{{ID: "s", Items: []string{"d-a0"}, State: store.StateBrief}, {ID: "t", Items: []string{"d-b0"}, State: store.StateBrief}}, -1, 0},
		"the model":                            {0, store.ChosenByModel, nil, 0, 0},
		"an answer the user pressed":           {0, store.ChosenByUser, nil, asMuchAs, 0},
		"one they moved closer":                {0, store.ChosenByModel, nil, nearAs, store.GradeCloser},
	} {
		p := pairs("d", 2, false)[c.pair]
		chosen := store.Choice{Kind: store.ChoiceEvent, About: p.B.ID, Of: []string{p.A.ID}, Hints: [][]float64{p.Hints}, Way: eventWay, By: c.by, Best: 1 - c.pair}
		got := eventLessons(standingOf(store.Brief{Step: store.StepSent, Stories: c.stories}), []store.Choice{chosen}, map[store.Press]int{{Kind: chosen.Kind, About: chosen.About, Of: chosen.Of[0]}: c.grade})
		if c.counts < 0 {
			if len(got) != 0 {
				t.Errorf("%s taught %+v", name, got)
			}
			continue
		}
		right := c.pair == 1 || c.stories == nil
		if len(got) != 1 || got[0].Right != right || got[0].Counts != c.counts {
			t.Errorf("%s taught %+v", name, got)
		}
	}
}

func TestAnswersAreKeptWhenTheModelGoes(t *testing.T) {
	w, j := newWorld(t), &judge{fails: 4}
	id := w.day()
	said, did, err := w.SameEvent(context.Background(), j.model, 2, id, pairs("d", 6, false), func() time.Time { return noon })
	if err == nil || len(said) != 6 || did.Asked == 0 || did.Asked+did.Settled != 6 {
		t.Errorf("%d settled, %+v, %v", len(said), did, err)
	}
	j.fails = 0
	if _, again := w.same(j, id, pairs("d", 6, false)); again.Known != did.Asked || again.Asked != 6-did.Asked {
		t.Errorf("the next time %+v, after %+v", again, did)
	}
}

// A story that waited in Queued comes along with what was said of its posts in the
// briefs before, the user's word over the model's, so it is not grouped otherwise
// the day after. What the weights alone had settled is settled again.
func TestWhatWasSaidOfAPairComesAlongWithItsStory(t *testing.T) {
	w, j := newWorld(t), &judge{}
	first, ps := w.day(), pairs("one", 6, false)
	was, _ := w.same(j, first, ps)
	p := ps[1]
	if was[p.Key()] {
		t.Fatal("the model took two events for one")
	}
	if err := w.Press(store.Press{Kind: store.ChoiceEvent, About: p.B.ID, Of: p.A.ID, Grade: store.GradeRight}); err != nil {
		t.Fatal(err)
	}
	next := w.day()
	if err := w.Store.UpdateBrief(next, func(b *store.Brief) error {
		b.Stories = append(b.Stories, store.Story{ID: "waited", Items: []string{p.A.ID, p.B.ID}, WaitedIn: []string{first}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	said, did := w.same(j, next, ps)
	if did.Known != len(ps) || did.Asked != 0 || !said[p.Key()] {
		t.Errorf("%+v, the pair the user called right %t, want all known and that one the same news", did, said[p.Key()])
	}
}
