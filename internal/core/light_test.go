package core

import (
	"context"
	"reflect"
	"sync"
	"testing"
)

// archive is a web of all the news, with the article each happening stands in, and what was learned from it.
type archive struct {
	*Web
	texts []Text
	of    []int
	// lessons are two articles in three. The others are told by what those taught.
	lessons []Hidden
	law     Law
}

// learned is made once, and the tests only read it.
var learned = sync.OnceValue(func() *archive {
	x := &archive{texts: news()}
	x.Web = New(Learn(context.Background(), x.texts))
	for i, text := range x.texts {
		x.Pour(text)
		for len(x.of) < len(x.Haps) {
			x.of = append(x.of, i)
		}
	}
	for i, text := range x.texts {
		if i%3 != 0 {
			h := x.Hide(text)[0]
			h.Had = true
			x.lessons = append(x.lessons, h)
		}
	}
	x.law = x.Train(context.Background(), x.lessons)
	return x
})

// A story is lit by the words of one article, in a web of sixty. What it tells is of that article, and it ends.
func TestAStoryIsToldOfTheNewsThatLightsIt(t *testing.T) {
	t.Parallel()
	x := learned()
	steps, own := 0, 0
	for i := 0; i < len(x.texts); i += 3 {
		told := x.Tell(x.Lens(x.texts[i]), x.law)
		if len(told) == 0 || len(told) >= mostSteps/2 {
			t.Errorf("%q is told in %d steps", x.texts[i][0], len(told))
		}
		for _, step := range told {
			if x.of[step.Hap] == i {
				own++
			}
		}
		steps += len(told)
	}
	if own*5 < steps*4 {
		t.Errorf("%d of %d steps are of the article that lit them, want four in five", own, steps)
	}
}

func TestPractisingTellsNewsAgainBetter(t *testing.T) {
	t.Parallel()
	x := learned()
	s := x.shine()
	by, light := 0.0, 0.0
	for _, h := range x.lessons {
		told, alone, truth := s.story(h.Lens, x.law), s.story(h.Lens, unlearned()), h.Told.shine()
		by += s.rebuilt(told, truth)
		light += s.rebuilt(alone[:min(len(told), len(alone))], truth)
	}
	if by <= light {
		t.Errorf("40 articles are told again %.2f well, and %.2f by the light alone", by, light)
	}
}

func TestTheStorysOwnLightIsOnlyUsedUp(t *testing.T) {
	t.Parallel()
	x := learned()
	for i := 0; i < len(x.texts); i += 10 {
		left := 1.0
		for _, s := range x.Tell(x.Lens(x.texts[i]), x.law) {
			if s.Left > left {
				t.Fatalf("%q has %v of its light left after a step, and had %v before it", x.texts[i][0], s.Left, left)
			}
			left = s.Left
		}
		if left == 1 {
			t.Errorf("%q was told and used none of its light", x.texts[i][0])
		}
	}
	if told := x.Tell(Lens{}, x.law); told != nil {
		t.Errorf("no light told %v", told)
	}
}

// A wish for a shorter story is less energy to begin with.
func TestLessEnergyIsAShorterStory(t *testing.T) {
	t.Parallel()
	x := learned()
	short := x.law
	short.energy = 1
	long, less := 0, 0
	for i := 0; i < len(x.texts); i += 5 {
		long += len(x.Tell(x.Lens(x.texts[i]), x.law))
		less += len(x.Tell(x.Lens(x.texts[i]), short))
	}
	if less >= long || less == 0 {
		t.Errorf("with less energy they have %d steps, and %d with all of it", less, long)
	}
}

func TestAStoryIsToldTheSameEveryTime(t *testing.T) {
	t.Parallel()
	x := learned()
	lens := x.Lens(x.texts[3])
	first := x.Tell(lens, x.law)
	for range 10 {
		if again := x.Tell(lens, x.law); !reflect.DeepEqual(first, again) {
			t.Fatalf("told %v, then %v", first, again)
		}
	}
	if again := x.Train(t.Context(), x.lessons); !reflect.DeepEqual(x.law, again) {
		t.Fatal("the same texts taught something else")
	}
}

// The energy learned is the one by which the texts are told again best on the whole. Both are at their best before the
// step that needs 10, and the second only after the one that needs 5.
func TestTheEnergyIsWhatTellsMostTextsBest(t *testing.T) {
	t.Parallel()
	ends := []ended{
		{needs: 0, rebuilt: 0, first: true}, {needs: 10, rebuilt: .5}, {needs: 30, rebuilt: .4},
		{needs: 0, rebuilt: 0, first: true}, {needs: 5, rebuilt: .1}, {needs: 10, rebuilt: .7}, {needs: 30, rebuilt: .6},
	}
	if got := best(ends); got < 5 || got >= 10 {
		t.Errorf("the energy is %v, want one from 5 up to 10", got)
	}
}
