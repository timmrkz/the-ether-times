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

// A story is lit by the words of one article, in a web of them all. More of what it tells is of that article than where the
// light alone leads in as many steps, and it ends.
func TestAStoryIsToldOfTheNewsThatLightsIt(t *testing.T) {
	t.Parallel()
	x := learned()
	s := x.shine()
	steps, learned, light := 0, 0, 0
	for i := 0; i < len(x.texts); i += 3 {
		lens := x.Lens(x.texts[i])
		told := s.story(lens, x.law)
		if len(told) == 0 || len(told) >= mostSteps/2 {
			t.Errorf("%q is told in %d steps", x.texts[i][0], len(told))
		}
		own := func(told []Step) (n int) {
			for _, step := range told {
				if x.of[step.Hap] == i {
					n++
				}
			}
			return n
		}
		alone := s.story(lens, unlearned())
		learned += own(told)
		light += own(alone[:min(len(told), len(alone))])
		steps += len(told)
	}
	if learned <= light || learned*4 < steps*3 {
		t.Errorf("%d of %d steps are of the article that lit them, and %d by the light alone, want more, and three in four", learned, steps, light)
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

// What a step adds makes the story better where more of it is right than of the whole, and a story ends where none is left
// that does.
func TestAStoryEndsWhereNothingMakesItBetter(t *testing.T) {
	t.Parallel()
	x := learned()
	s := x.shine()
	for i := 0; i < len(x.texts); i += 10 {
		told := s.begin(x.Lens(x.texts[i]))
		for range s.story(x.Lens(x.texts[i]), x.law) {
			next := told.answers(x.law)[0]
			if was := told.right / (told.used + x.law.energy*told.opens); next.right/next.says <= was {
				t.Errorf("%q goes on with what is %.2f right, and is told %.2f well", x.texts[i][0], next.right/next.says, was)
			}
			told.tell(next, x.law)
		}
		for _, next := range told.answers(x.law) {
			if was := told.right / (told.used + x.law.energy*told.opens); next.says > 0 && next.right/next.says > was+1e-9 && len(told.told) < mostSteps {
				t.Errorf("%q ends, and something is %.2f right where it is told %.2f well", x.texts[i][0], next.right/next.says, was)
			}
		}
	}
}

// rebuilt is how much what was told and the hidden text have in common, from 0 to 1, each happening held against one: it
// falls with what is told and not in the text, and with what the text says and was not told.
func (s *light) rebuilt(told []Step, truth *light) float64 {
	t := s.begin(Lens{})
	both, said := 0.0, 0.0
	for _, step := range told {
		var has []stood
		for _, x := range s.has[step.Hap] {
			if s.w.says(step.Say, x) {
				has = append(has, x)
			}
		}
		_, same := t.nearest(has, truth)
		both += same
		for _, x := range has {
			if t.lit[x.word] == nil { // a name said again is no news, and no mistake
				said += x.sure * s.rare[x.word]
				t.lit[x.word] = &lit{used: 1}
			}
		}
	}
	return 2 * both / max(said+s.size(truth), 1e-9)
}
