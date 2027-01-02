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

// The memory is poured full with each learner of its rules, judged, and says
// the same the second time, however many learn at once.
func TestTheMemorySaysWhatCameOfIt(t *testing.T) {
	t.Parallel()
	plan := MemoryPlan{Guessed: 100, PourEvery: 2, Judged: 40}
	said, err := RunMemory(t.Context(), teach, held, Shapers, plan, 1, 8, Shelf{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	again, err := RunMemory(t.Context(), teach, held, Shapers, plan, 1, 1, Shelf{}, nil)
	if err != nil || again != said {
		t.Errorf("a second time it says, with %v:\n%s\nand not\n%s", err, again, said)
	}
	for i, s := range Shapers {
		for _, order := range []string{"1", "2"} {
			if !strings.Contains(said, s.Name+", order "+order+": a word ") {
				t.Errorf("nothing is said of %s in order %s:\n%s", s.Name, order, said)
			}
		}
		if i > 0 && !strings.Contains(said, s.Name+" against "+Shapers[0].Name+": ") {
			t.Errorf("%s is not held against %s:\n%s", s.Name, Shapers[0].Name, said)
		}
	}
	if !strings.Contains(said, "Ways of the light: start then follow ") {
		t.Errorf("the ways of the light are not said:\n%s", said)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := RunMemory(ctx, teach, held, Shapers, plan, 1, 8, Shelf{}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped, it gave %v", err)
	}
}

// A memory kept on the shelf is taken up as it was, so one stopped goes on
// from where it stood, and one poured full is judged as it was.
func TestAStoppedMemoryLosesNothing(t *testing.T) {
	t.Parallel()
	plan := MemoryPlan{Guessed: 100, PourEvery: 2, Judged: 40}
	c := Read(teach, held)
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

// same says whether two memories hold the same, their spaces and learner, as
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
	// A learner with room of its own to work in is told by its file alone.
	if x, ok := a.Rule.(gob.GobEncoder); ok {
		ab, _ := x.GobEncode()
		bb, _ := b.Rule.(gob.GobEncoder).GobEncode()
		if bytes.Equal(ab, bb) {
			return true
		}
	}
	return reflect.DeepEqual(a.Rule, b.Rule)
}

// A memory poured full in parts holds what one poured full at once holds, and
// is judged the same.
func TestAMemoryPouredInPartsIsTheSame(t *testing.T) {
	t.Parallel()
	plan := MemoryPlan{Guessed: 100, PourEvery: 2, Judged: 40}
	c := Read(teach, held)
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
