package spaces

import (
	"slices"
	"testing"

	"github.com/spf13/afero"
)

// A learner stopped halfway and taken up again from the shelf learns what it
// would have learned without the stop, to the last guess, and a trial that
// learned all it had to is judged from the shelf alone.
func TestAStopLosesNothing(t *testing.T) {
	t.Parallel()
	j := NewJudge(Read(teach, held), tiny)
	shelf := Shelf{Files: afero.NewMemMapFs(), Dir: "/learned"}
	for _, v := range []Variant{placed, network, rules} {
		whole, err := j.Train(t.Context(), v, tiny, 1)
		if err != nil {
			t.Fatal(err)
		}
		first := j.start(v, tiny, 1)
		first.keep = func() error { return shelf.put(first, tiny, 1) }
		if err := j.teach(t.Context(), first, tiny, tiny.least()/2+7, true); err != nil {
			t.Fatal(err)
		}
		again := j.start(v, tiny, 1)
		if ok, err := shelf.take(again, tiny, 1); !ok || err != nil {
			t.Fatalf("%s was not taken from the shelf: %v", v.Name, err)
		}
		if again.lessons != tiny.least()/2+7 {
			t.Errorf("%s goes on from lesson %d, not %d", v.Name, again.lessons, tiny.least()/2+7)
		}
		if err := j.teach(t.Context(), again, tiny, tiny.most(), true); err != nil {
			t.Fatal(err)
		}
		if got := j.finish(again, tiny); !slices.Equal(got.Right[2], whole.Right[2]) || !slices.Equal(got.Right[0], whole.Right[0]) || got.Learner.Size() != whole.Learner.Size() {
			t.Errorf("%s taken up again found other words than without the stop", v.Name)
		}
	}
	trial := Trial{Variants: []Variant{placed, rules}}
	said, err := trial.Run(t.Context(), teach, held, tiny, 4, shelf)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := trial.Run(t.Context(), teach, held, tiny, 4, Shelf{})
	if err != nil || said != fresh {
		t.Errorf("from the shelf it says, with %v:\n%s\nand fresh\n%s", err, said, fresh)
	}
}

// What the rules learned stays in the space: each connection leads from a bit
// its rule holds to a word of that rule's bubble, the strongest first.
func TestTheSpaceHoldsWhatWasLearned(t *testing.T) {
	t.Parallel()
	j := NewJudge(Read(teach, held), tiny)
	o, err := j.Train(t.Context(), rules, tiny, 1)
	if err != nil {
		t.Fatal(err)
	}
	s := o.Learner.(*Rules).space
	all := s.Connections()
	if len(s.Levels) == 0 || len(all) == 0 {
		t.Fatalf("the space has %d levels and %d connections", len(s.Levels), len(all))
	}
	for i, c := range all {
		lv := s.Levels[c.Level]
		if !slices.Contains(lv.clauses[c.Bubble], c.From) || !slices.Contains(lv.Bubbles[c.Bubble], c.To) {
			t.Fatalf("connection %d leads from %d to %d, which bubble %d does not hold", i, c.From, c.To, c.Bubble)
		}
		if i > 0 && c.Strength > all[i-1].Strength {
			t.Fatalf("connection %d is stronger than the one before it", i)
		}
	}
}
