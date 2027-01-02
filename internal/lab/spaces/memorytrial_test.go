package spaces

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/afero"

	"ethertimes/internal/lab/graph"
)

// few are the first texts of teach, enough to pour full and judge a memory of
// each learner, as the tests of a whole run need, in seconds.
var few = func() []byte {
	n, i := 0, 0
	for i < len(teach) && n < fewTexts {
		if teach[i] == '\n' {
			n++
		}
		i++
	}
	return teach[:i]
}()

// fewTexts is how many lines of teach few holds.
const fewTexts = 60

// The memory is poured full with each learner of its rules, judged, and says
// the same the second time, however many learn at once.
func TestTheMemorySaysWhatCameOfIt(t *testing.T) {
	t.Parallel()
	plan := MemoryPlan{Guessed: 100, PourEvery: 2, Judged: 40}
	said, err := RunMemory(t.Context(), few, held, Shapers, plan, 1, 8, Shelf{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	again, err := RunMemory(t.Context(), few, held, Shapers, plan, 1, 1, Shelf{}, nil)
	if err != nil || again != said {
		t.Errorf("a second time it says, with %v:\n%s\nand not\n%s", err, again, said)
	}
	// One short line for each measure, each naming every memory once.
	lines := strings.Split(said, "\n")
	if len(lines) != exercises+2 || !strings.HasPrefix(lines[0], "A word: ") || !strings.HasPrefix(lines[len(lines)-1], "Light goes most: ") {
		t.Errorf("it says:\n%s", said)
	}
	for _, line := range lines {
		for _, s := range Shapers {
			if strings.Count(line, s.Name+" ") != 1 {
				t.Errorf("%s is not said once in %q", s.Name, line)
			}
		}
	}
	if !strings.Contains(lines[len(lines)-1], " then ") {
		t.Errorf("the way of the light is not said: %q", lines[len(lines)-1])
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := RunMemory(ctx, few, held, Shapers, plan, 1, 8, Shelf{}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped, it gave %v", err)
	}
}

// A memory kept on the shelf is taken up as it was, so one stopped goes on
// from where it stood, and one poured full is judged as it was.
func TestAStoppedMemoryLosesNothing(t *testing.T) {
	t.Parallel()
	plan := MemoryPlan{Guessed: 100, PourEvery: 2, Judged: 40}
	c := Read(few, held)
	gym := NewGym(c, c.Train, Sizes{Guessed: plan.Guessed})
	judged := NewGym(c, c.Judge, Sizes{Guessed: plan.Guessed}).Gaps(7, plan.Judged)
	for _, s := range Shapers {
		shelf := Shelf{Files: afero.NewMemMapFs(), Dir: "/learned"}
		whole := &taught{shaper: s, seed: 1}
		if err := whole.learn(t.Context(), c, gym, judged, plan, len(c.Train), shelf, nil); err != nil {
			t.Fatal(err)
		}
		again := &taught{shaper: s, seed: 1}
		poured, err := shelf.takeMemory(again, plan)
		if err != nil || poured != len(c.Train) {
			t.Fatalf("%s was kept poured %d of %d, with %v", s.Name, poured, len(c.Train), err)
		}
		if !same(whole.memory, again.memory) {
			t.Errorf("%s took up a memory other than it kept", s.Name)
		}
		if err := again.learn(t.Context(), c, gym, judged, plan, len(c.Train), shelf, nil); err != nil || fmt.Sprint(again.right) != fmt.Sprint(whole.right) {
			t.Errorf("%s taken up judged otherwise, with %v", s.Name, err)
		}
		// Stopped, it keeps where it stood.
		ctx, stop := context.WithCancel(t.Context())
		stop()
		if err := (&taught{shaper: s, seed: 2}).learn(ctx, c, gym, judged, plan, len(c.Train), shelf, nil); !errors.Is(err, context.Canceled) {
			t.Errorf("%s stopped gave %v", s.Name, err)
		}
		if poured, err := shelf.takeMemory(&taught{shaper: s, seed: 2}, plan); err != nil || poured != 0 {
			t.Errorf("%s stopped before the first text was kept poured %d, with %v", s.Name, poured, err)
		}
	}
}

// same says whether two memories hold the same, their spaces and learners, as
// a file holds them.
func same(a, b *Memory) bool {
	for _, pair := range [][2]*graph.Graph{{a.Space, b.Space}, {a.Behavior, b.Behavior}, {a.Causation, b.Causation}} {
		var x, y graph.Graph
		ab, _ := pair[0].GobEncode()
		bb, _ := pair[1].GobEncode()
		if x.GobDecode(ab) != nil || y.GobDecode(bb) != nil || !reflect.DeepEqual(x, y) {
			return false
		}
	}
	return sameRule(a.Rule, b.Rule) && sameRule(a.Asks, b.Asks) && sameRule(a.Acts, b.Acts)
}

// sameRule says whether two learners hold the same. A learner with room of
// its own to work in is told by its file alone.
func sameRule(a, b graph.Rule) bool {
	if x, ok := a.(gob.GobEncoder); ok {
		ab, _ := x.GobEncode()
		bb, _ := b.(gob.GobEncoder).GobEncode()
		if bytes.Equal(ab, bb) {
			return true
		}
	}
	return reflect.DeepEqual(a, b)
}

// Stop is heard at the next text, not hundreds later, and where it stood is
// kept.
func TestAMemoryStopsAtTheNextText(t *testing.T) {
	t.Parallel()
	plan := MemoryPlan{Guessed: 100, PourEvery: 2, Judged: 40}
	c := Read(few, held)
	gym := NewGym(c, c.Train, Sizes{Guessed: plan.Guessed})
	judged := NewGym(c, c.Judge, Sizes{Guessed: plan.Guessed}).Gaps(7, plan.Judged)
	shelf := Shelf{Files: afero.NewMemMapFs(), Dir: "/learned"}
	ctx := &stopsAfter{Context: t.Context(), left: 5}
	if err := (&taught{shaper: Shapers[1], seed: 1}).learn(ctx, c, gym, judged, plan, len(c.Train), shelf, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("stopped, it gave %v", err)
	}
	if poured, err := shelf.takeMemory(&taught{shaper: Shapers[1], seed: 1}, plan); err != nil || poured != 5 {
		t.Errorf("stopped at the sixth text, it kept %d poured, with %v", poured, err)
	}
}

// A memory's line starts before anything is poured, and the judging says how
// far it has come.
func TestAMemorySaysHowFarItHasCome(t *testing.T) {
	t.Parallel()
	plan := MemoryPlan{Guessed: 100, PourEvery: 2, Judged: 40}
	c := Read(few, held)
	gym := NewGym(c, c.Train, Sizes{Guessed: plan.Guessed})
	judged := NewGym(c, c.Judge, Sizes{Guessed: plan.Guessed}).Gaps(7, plan.Judged)
	var points []Point
	if err := (&taught{shaper: Shapers[1], seed: 1}).learn(t.Context(), c, gym, judged, plan, len(c.Train), Shelf{}, func(p Point) { points = append(points, p) }); err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 || points[0].Texts != 0 || points[0].Judged != 0 || points[1].Texts != len(c.Train) || points[1].Judged != judgedEvery {
		t.Errorf("it said %+v", points)
	}
	if Work(len(c.Train), plan, 1) <= Work(len(c.Train), plan, 0) {
		t.Error("judging is no work")
	}
}

// stopsAfter is stopped once it was asked left times whether it is.
type stopsAfter struct {
	context.Context
	left int
}

func (s *stopsAfter) Err() error {
	if s.left == 0 {
		return context.Canceled
	}
	s.left--
	return nil
}

// A memory poured full in parts holds what one poured full at once holds, and
// is judged the same.
func TestAMemoryPouredInPartsIsTheSame(t *testing.T) {
	t.Parallel()
	plan := MemoryPlan{Guessed: 100, PourEvery: 2, Judged: 40}
	c := Read(few, held)
	gym := NewGym(c, c.Train, Sizes{Guessed: plan.Guessed})
	judged := NewGym(c, c.Judge, Sizes{Guessed: plan.Guessed}).Gaps(7, plan.Judged)
	s := Shapers[1]
	whole := &taught{shaper: s, seed: 1}
	if err := whole.learn(t.Context(), c, gym, judged, plan, len(c.Train), Shelf{}, nil); err != nil {
		t.Fatal(err)
	}
	shelf := Shelf{Files: afero.NewMemMapFs(), Dir: "/learned"}
	var parts *taught
	for _, until := range []int{len(c.Train) / 8, len(c.Train) / 2, len(c.Train)} {
		parts = &taught{shaper: s, seed: 1}
		if err := parts.learn(t.Context(), c, gym, judged, plan, until, shelf, nil); err != nil {
			t.Fatal(err)
		}
	}
	if !same(whole.memory, parts.memory) || fmt.Sprint(whole.right) != fmt.Sprint(parts.right) {
		t.Error("poured in parts, the memory is another")
	}
}
