package memory

import (
	"context"
	"strings"
	"sync"
	"testing"
)

var small = Plan{Guessed: 100, Judged: 20, Checked: 10, Window: 16, Texts: 60}

// Every memory is tried in both orders, its curve grows as it learns and is
// told as it grows, and what came of it names each memory.
func TestEveryMemoryIsTriedAndItsCurveTold(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	told := 0
	said, live, err := Run(t.Context(), teachText, judgeText, Shapers, small, 4, func(Live) { mu.Lock(); told++; mu.Unlock() })
	if err != nil {
		t.Fatal(err)
	}
	if len(live.Curves) != 2*len(Shapers) {
		t.Fatalf("%d curves", len(live.Curves))
	}
	for _, cv := range live.Curves {
		if !cv.Done || cv.Texts != small.Texts || len(cv.Asked) == 0 || len(cv.Held) == 0 {
			t.Errorf("%s, order %d: %+v", cv.Name, cv.Order, cv)
		}
	}
	for _, s := range Shapers {
		if !strings.Contains(said, s.Name+", order 2") {
			t.Errorf("%q is not in what came of it", s.Name)
		}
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
