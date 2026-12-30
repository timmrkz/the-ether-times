package memory

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"ethertimes/internal/store"
)

// taughtOf keeps n picks a brief over four briefs, each as sure, half of them of a
// sentence far from its question, and has the user say wrong of the far ones where
// far says so.
func taughtOf(t *testing.T, n int, far bool) *world {
	t.Helper()
	w := newWorld(t)
	for range 4 {
		brief := w.day(told{id: fmt.Sprintf("s%d", w.days), words: "A bridge was drained"})
		var chosen []store.Choice
		for i := range n {
			near := 0.8 - 0.2*float64(i%2)
			chosen = append(chosen, store.Choice{Kind: store.ChoiceAnswers, About: store.AskedOf(brief, store.Question{ID: i}), Of: []string{"x", "y"}, Way: 1,
				Hints: [][]float64{{near, 0.5, 0}, {0.4, 0.1, 0}}, Best: 1, Sure: 0.8, By: store.ChosenByModel})
		}
		if err := w.Store.AddChoices(brief, chosen); err != nil {
			t.Fatal(err)
		}
		for i, c := range chosen {
			grade := store.GradeRight
			if far && i%2 == 1 {
				grade = store.GradeWrong
			}
			if err := w.Press("", store.Press{Kind: c.Kind, About: c.About, Of: "x", Grade: grade}); err != nil {
				t.Fatal(err)
			}
		}
	}
	return w
}

// What the user says of picks teaches which ones not to go by, and only once that
// was right more often than the model on briefs it had not seen, by more than chance
// gives.
func TestTheUserTeachesWhenToGoByAPick(t *testing.T) {
	t.Parallel()
	pick := func(near float64) store.Choice {
		return store.Choice{Kind: store.ChoiceAnswers, About: "new?1", Of: []string{"a"}, Way: 1, Hints: [][]float64{{near, 0.5, 0}}, Best: 1, Sure: 0.8, By: store.ChosenByModel}
	}
	for name, c := range map[string]struct {
		each    int
		far     bool
		learned bool
	}{
		"nobody said anything":    {},
		"the model was right":     {each: 20},
		"the far ones were wrong": {each: 20, far: true, learned: true},
		"too few to say":          {each: 4, far: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			trust, err := taughtOf(t, c.each, c.far).Trust(store.ChoiceAnswers)
			if err != nil {
				t.Fatal(err)
			}
			if trust.Learned != c.learned || trust.Doubts(pick(0.6)) != c.learned || trust.Doubts(pick(0.8)) {
				t.Errorf("it doubts the far pick %v and the near one %v, after %+v", trust.Doubts(pick(0.6)), trust.Doubts(pick(0.8)), trust)
			}
			if none := pick(0.6); c.learned {
				none.Best = 0
				if trust.Doubts(none) {
					t.Error("it doubts a pick nobody made")
				}
			}
		})
	}
}

// Hints that have nothing to do with what the user says teach nothing, however the
// dice fall: of forty rounds of six briefs with half the picks wrong, at most two
// get by. By more right alone it is 24 of 40.
func TestChanceTeachesNothing(t *testing.T) {
	t.Parallel()
	learned := 0
	for seed := range uint64(40) {
		dice := rand.New(rand.NewPCG(seed, 1))
		w := newWorld(t)
		for range 6 {
			brief := w.day(told{id: fmt.Sprintf("s%d", w.days), words: "A bridge was drained"})
			var chosen []store.Choice
			for i := range 12 {
				chosen = append(chosen, store.Choice{Kind: store.ChoiceAnswers, About: store.AskedOf(brief, store.Question{ID: i}), Of: []string{"x"}, Way: 1,
					Hints: [][]float64{{0.4 + 0.5*dice.Float64(), dice.Float64(), float64(dice.IntN(2))}}, Best: 1, Sure: 0.5 + dice.Float64()/2, By: store.ChosenByModel})
			}
			if err := w.Store.AddChoices(brief, chosen); err != nil {
				t.Fatal(err)
			}
			for _, c := range chosen {
				if err := w.Press("", store.Press{Kind: c.Kind, About: c.About, Of: "x", Grade: []int{store.GradeWrong, store.GradeRight}[dice.IntN(2)]}); err != nil {
					t.Fatal(err)
				}
			}
		}
		trust, err := w.Trust(store.ChoiceAnswers)
		if err != nil {
			t.Fatal(err)
		}
		if trust.Learned {
			learned++
		}
	}
	if learned > 2 {
		t.Errorf("chance taught it something in %d of 40 rounds", learned)
	}
}

// A press beside the middle counts for half of one on an end, the middle for
// nothing, and a story taken out on Today teaches as a press does.
func TestWhatTeachesAndHowMuch(t *testing.T) {
	t.Parallel()
	hints := [][]float64{{0.7, 0, 1}, {0.6, 0, 0}, {0.5, 0, 0}}
	chosen := []store.Choice{{Kind: store.ChoiceGoesOn, About: "now", Of: []string{"a", "b", "c"}, Way: goesOnWay, Hints: hints, Best: 1, Sure: 0.9, By: store.ChosenByModel}}
	w := newWorld(t)
	brief := w.day(told{id: "now", words: "A bridge was drained"})
	if err := w.Store.AddChoices(brief, chosen); err != nil {
		t.Fatal(err)
	}
	for of, grade := range map[string]int{"a": store.GradeCloser, "b": store.GradeLeft} {
		if err := w.Press("", store.Press{Kind: store.ChoiceGoesOn, About: "now", Of: of, Grade: grade}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Store.Update(func(d *store.Data) error { d.Say("now", "c", store.SaidApart); return nil }); err != nil {
		t.Fatal(err)
	}
	said, err := w.taught(store.ChoiceGoesOn)
	if err != nil {
		t.Fatal(err)
	}
	got := lessonsOf(store.ChoiceGoesOn, chosen, said)
	if len(got) != 2 || !got[0].Right || got[0].Counts != 1 || !got[0].pick || got[1].Right || got[1].Counts != endCounts || got[1].pick {
		t.Errorf("the lessons are %+v", got)
	}
}

// A pick nobody goes by answers nothing until the user moves it closer, and theirs
// is the word that counts.
func TestADoubtedPickWaitsForTheUser(t *testing.T) {
	t.Parallel()
	c := store.Choice{Kind: store.ChoiceAnswers, About: "s?1", Of: []string{"a", "b"}, Best: 1, Sure: 0.8, By: store.ChosenByModel, Doubted: true}
	for grade, best := range map[int]int{store.GradeWrong: 0, store.GradeFarther: 0, store.GradeLeft: 0, store.GradeCloser: 1, store.GradeRight: 1} {
		if got := pressedOver(c, map[store.Press]int{{Kind: c.Kind, About: c.About, Of: "a"}: grade}); got.Best != best {
			t.Errorf("after %d the pick is %d", grade, got.Best)
		}
	}
	if r := readingOf(store.Choice{Kind: store.ChoiceGoesOn, About: "s", Of: []string{"a", "b"}, Best: 1, Doubted: true}); r.Story != "s" || len(r.Of) != 0 || r.On != "" {
		t.Errorf("a doubted link says %+v", r)
	}
}

// What the user taught of the model's picks leaves an answer the very same question had
// before in use, though another story brought it, until they say otherwise of those too.
func TestTheSameQuestionsAnswerIsGoneByOnceTheUserTaught(t *testing.T) {
	t.Parallel()
	trust, err := taughtOf(t, 20, true).Trust(store.ChoiceAnswers)
	if err != nil || !trust.Learned {
		t.Fatalf("nothing was learned: %+v, %v", trust, err)
	}
	for same, doubted := range map[float64]bool{0.95: false, 0: true} {
		c := store.Choice{Kind: store.ChoiceAnswers, About: "new?1", Of: []string{"a"}, Way: 5, Hints: [][]float64{{0.62, 0.5, 0, 0, 0, 0, 0, 0.5, same}}, Best: 1, Sure: 0.8, By: store.ChosenByWeights}
		if got := trust.Doubts(c); got != doubted {
			t.Errorf("of a question the same for %v it doubts the answer: %v, after %+v", same, got, trust)
		}
	}
}
