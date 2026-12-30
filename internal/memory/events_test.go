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
	"ethertimes/internal/weigh"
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

// The posts beside what was told are asked about on top, so the grouping of the day
// keeps all its questions, and the log says how many were of which.
func TestWhatWasToldTakesNoQuestionFromTheDay(t *testing.T) {
	w, j := newWorld(t), &judge{}
	day, before := pairs("day", askedMost+10, false), pairs("told", toldMost+10, false)
	for i := range before {
		before[i].Told = true
	}
	said, did := w.same(j, w.day(), slices.Concat(before, day))
	if len(said) != len(day)+len(before) || did.Told != len(before) || did.Asked != askedMost+toldMost || did.ToldAsked != toldMost {
		t.Errorf("%d settled, %+v", len(said), did)
	}
}

// A pair a story would be called told before by is always the model's to say, how sure
// the weights are of it and however many there are, and it is asked about once. With no
// model it is left out, though the weights settled it before.
func TestAMarkIsNeverMadeByTheWeights(t *testing.T) {
	w, j := newWorld(t), &judge{}
	id := w.day()
	ps := pairs("told", toldMost+20, true)
	for i := range ps {
		ps[i].Told = true
	}
	first, _, err := w.SameEvent(context.Background(), nil, 2, id, ps, func() time.Time { return noon })
	if err != nil || len(first) != len(ps) {
		t.Fatalf("%d of %d settled, %v", len(first), len(ps), err)
	}
	for i := range ps {
		ps[i].Marks = true
	}
	said, did, err := w.SameEvent(context.Background(), nil, 2, id, ps, func() time.Time { return noon })
	if err != nil || len(said) != 0 || did.Marks != len(ps) || did.Settled != 0 {
		t.Errorf("with no model %d are settled, %+v, %v", len(said), did, err)
	}
	for _, again := range []bool{false, true} {
		said, did = w.same(j, id, ps)
		if len(said) != len(ps) || j.asked != len(ps) || did.Unmarked != len(ps)/2 || again != (did.Known == len(ps)) {
			t.Errorf("%d settled, the model asked %d times, %+v", len(said), j.asked, did)
		}
	}
}

// What was learned is used only where it did worse on neither kind of pair: better
// on the posts of a day is no reason to take a next step for old news.
func TestWhatIsLearnedHelpsNeitherAtTheOthersCost(t *testing.T) {
	lesson := func(right bool, numbers, told float64) weigh.Case {
		return weigh.Case{Hints: []float64{0.72, 0.1, numbers, 0, 0, told}, Right: right}
	}
	for name, c := range map[string]struct {
		told    []weigh.Case
		learned bool
	}{
		"nothing told":                 {nil, true},
		"the same holds of what told":  {[]weigh.Case{lesson(true, 0.9, 1), lesson(false, 0, 1)}, true},
		"what was told goes otherwise": {[]weigh.Case{lesson(false, 0.9, 1), lesson(false, 0.9, 1)}, false},
	} {
		var cases [][]weigh.Case
		for range 4 {
			of := slices.Clone(c.told)
			for range 25 {
				of = append(of, lesson(true, 0.9, 0), lesson(false, 0, 0))
			}
			cases = append(cases, of)
		}
		if e := eventsFrom(cases); e.Learned != c.learned {
			t.Errorf("%s: %+v", name, e)
		}
	}
}

// A lesson kept before a hint was added still teaches, with nothing for the new one.
func TestALessonKeptBeforeAHintStillTeaches(t *testing.T) {
	c := store.Choice{Kind: store.ChoiceEvent, About: "b", Of: []string{"a"}, Hints: [][]float64{{0.8, 0.2, 0.1, 0.4}}, Way: eventWay, By: store.ChosenByModel, Best: 1}
	got := eventLessons(nil, []store.Choice{c}, nil)
	if len(got) != 1 || !slices.Equal(got[0].Hints, []float64{0.8, 0.2, 0.1, 0.4, 0, 0}) {
		t.Errorf("it teaches %+v", got)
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

// Closer and Farther move a pair by a quarter, whoever settled it, so one the app was
// in doubt of is grouped the other way by the next Collect, and one it was sure of is
// not. What was said of the pair is kept as it was, for the day the press is taken back.
func TestAPressBesideTheMiddleMovesAPair(t *testing.T) {
	for name, c := range map[string]struct {
		best  int
		sure  float64
		grade int
		want  bool
	}{
		"in doubt, moved farther":             {1, 0.6, store.GradeFarther, false},
		"sure, moved farther":                 {1, 0.9, store.GradeFarther, true},
		"apart in doubt, moved closer":        {0, 0.6, store.GradeCloser, true},
		"surely apart, moved closer":          {0, 0.9, store.GradeCloser, false},
		"in doubt, moved closer":              {1, 0.6, store.GradeCloser, true},
		"in doubt, left":                      {1, 0.6, store.GradeLeft, true},
		"the user's Right, whatever was said": {0, 0.9, store.GradeRight, true},
		"the user's Wrong, whatever was said": {1, 0.9, store.GradeWrong, false},
	} {
		t.Run(name, func(t *testing.T) {
			w, p := newWorld(t), pairs("one", 1, false)[0]
			id := w.day()
			kept := store.Choice{Kind: store.ChoiceEvent, About: p.B.ID, Of: []string{p.A.ID}, Hints: [][]float64{p.Hints}, Way: eventWay, Best: c.best, Sure: c.sure, By: store.ChosenByModel, At: noon}
			if err := w.Store.AddChoices(id, []store.Choice{kept}); err != nil {
				t.Fatal(err)
			}
			if err := w.Press(store.Press{Kind: store.ChoiceEvent, About: p.B.ID, Of: p.A.ID, Grade: c.grade}); err != nil {
				t.Fatal(err)
			}
			said, _, err := w.SameEvent(t.Context(), nil, 1, id, []stories.Pair{p}, func() time.Time { return noon })
			if err != nil || said[p.Key()] != c.want {
				t.Errorf("one event: %t, %v, want %t", said[p.Key()], err, c.want)
			}
			if all, err := w.Store.Choices(id); err != nil || len(all) != 1 || all[0].Best != c.best || all[0].Sure != c.sure {
				t.Errorf("kept %+v, %v, want it as it was said", all, err)
			}
		})
	}
	// The weights have this pair at even odds or near them, and no answer is kept yet.
	w, p := newWorld(t), pairs("one", 1, false)[0]
	id := w.day()
	settle := func() bool {
		said, _, err := w.SameEvent(t.Context(), nil, 1, id, []stories.Pair{p}, func() time.Time { return noon })
		if err != nil {
			t.Fatal(err)
		}
		return said[p.Key()]
	}
	was, grade := settle(), store.GradeCloser
	if was {
		grade = store.GradeFarther
	}
	if err := w.Press(store.Press{Kind: store.ChoiceEvent, About: p.B.ID, Of: p.A.ID, Grade: grade}); err != nil {
		t.Fatal(err)
	}
	if settle() == was {
		t.Errorf("a pair the weights alone settled stays %t, pressed %d", was, grade)
	}
}
