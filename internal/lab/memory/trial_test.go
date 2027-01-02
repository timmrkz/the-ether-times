package memory

import (
	"context"
	"strings"
	"sync"
	"testing"

	"ethertimes/internal/lab/space"
)

var small = Plan{Guessed: 100, Judged: 8, Checked: 4, Window: 8, Texts: 24}

// Every memory is tried in both orders, the control in one, its curve grows
// as it learns and is told as it grows, and what came of it names each memory
// and holds each learner against the control.
func TestEveryMemoryIsTriedAndItsCurveTold(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	told := 0
	said, live, err := Run(t.Context(), teachText, judgeText, Shapers, small, 4, func(Live) { mu.Lock(); told++; mu.Unlock() })
	if err != nil {
		t.Fatal(err)
	}
	if len(live.Curves) != 2*len(Shapers)-1 {
		t.Fatalf("%d curves", len(live.Curves))
	}
	for _, cv := range live.Curves {
		if !cv.Done || cv.Texts != small.Texts || len(cv.Asked) == 0 || len(cv.Held) == 0 {
			t.Errorf("%s, order %d: %+v", cv.Name, cv.Order, cv)
		}
	}
	for _, s := range Shapers {
		order := ", order 2"
		if s.Once {
			order = ", order 1"
		} else if !strings.Contains(said, s.Name+" against "+Shapers[0].Name) {
			t.Errorf("%q is not held against the control", s.Name)
		}
		if !strings.Contains(said, s.Name+order) {
			t.Errorf("%q is not in what came of it", s.Name)
		}
	}
	if !strings.Contains(said, "lost without ties of words alone") {
		t.Error("what came of it says nothing of what each space brought")
	}
	if told < len(live.Curves) {
		t.Errorf("told %d times", told)
	}
}

// A run that is stopped ends at once with the stop as its error.
func TestAStoppedRunEnds(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, _, err := Run(ctx, teachText, judgeText, Shapers, small, 2, nil); err == nil {
		t.Error("a stopped run said nothing of the stop")
	}
}

// The gym covers bigger parts once the share found of the biggest stopped
// rising, and not while it rises.
func TestTheGymGetsHarderOnceLearningStalls(t *testing.T) {
	t.Parallel()
	h := &Harder{Window: 10}
	// Rising: 3, then 6, then 9 of 10.
	for _, right := range []int{3, 6, 9} {
		for k := range 10 {
			h.Count(OneWord, k < right)
		}
	}
	if h.Size != OneWord {
		t.Fatalf("harder while rising, at %d", h.Size)
	}
	for range 2 {
		for k := range 10 {
			h.Count(OneWord, k < 9)
		}
	}
	if h.Size != ThreeWords {
		t.Errorf("not harder after two windows that did not rise, at %d", h.Size)
	}
}

// A way is through the deepest it went: each zoom out a level up, each zoom in
// one down, causation from the second level up.
func TestAWayIsThroughTheDeepestItWent(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		steps []space.Node
		want  int
	}{
		{[]space.Node{Start, Follow, Stop}, WordsAlone},
		{[]space.Node{Start, Out, Follow, In, Stop}, Bubbles},
		{[]space.Node{Start, In, Out, Stop}, Bubbles},
		{[]space.Node{Start, Out, Out, Follow, In, In, Stop}, Causation},
		{[]space.Node{Start, Out, In, Out, In, Stop}, Bubbles},
	} {
		if got := (Way{Steps: c.steps}).Through(); got != c.want {
			t.Errorf("%v went through %s, not %s", c.steps, ThroughName[got], ThroughName[c.want])
		}
	}
}
