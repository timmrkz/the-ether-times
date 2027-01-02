package spaces

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// The memory is poured full with each learner of its rules, judged, and says
// the same the second time, however many learn at once.
func TestTheMemorySaysWhatCameOfIt(t *testing.T) {
	t.Parallel()
	plan := MemoryPlan{Guessed: 100, PourEvery: 2, Judged: 40}
	said, err := RunMemory(t.Context(), teach, held, Shapers, plan, 8)
	if err != nil {
		t.Fatal(err)
	}
	again, err := RunMemory(t.Context(), teach, held, Shapers, plan, 1)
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
	if !strings.Contains(said, "ways of the light start then follow ") {
		t.Errorf("the ways of the light are not said:\n%s", said)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := RunMemory(ctx, teach, held, Shapers, plan, 8); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped, it gave %v", err)
	}
}
