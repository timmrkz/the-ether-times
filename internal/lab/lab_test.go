package lab

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/lab/memory"
	"ethertimes/internal/store"
)

var noon = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

// opened is a store with a brief of one researched story, and the brief's ID.
func opened(t *testing.T) (*store.Store, string) {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return noon })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.NewBrief(noon, noon.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Stories = []store.Story{{ID: "s", Headline: "The sweep threshold is live", Research: &store.Research{Core: "The threshold is live."}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return st, b.ID
}

// A run stopped goes on with the cases it has nothing of, one that ended
// begins anew, and a story that is gone or a case that goes wrong costs no
// other.
func TestARunGoesOnWhereItWasStopped(t *testing.T) {
	t.Parallel()
	st, brief := opened(t)
	ctx, stop := context.WithCancel(t.Context())
	var tried []int
	tests := []Test{{Key: "a", Cases: []Case{
		{No: 1, Brief: brief, Story: "gone"}, {No: 2, Brief: brief, Story: "s"}, {No: 3, Brief: brief, Story: "s"}, {No: 4, Brief: brief, Story: "s"}},
		Try: func(ctx context.Context, _ *Lab, a Asked) (Outcome, error) {
			tried = append(tried, a.Case.No)
			if a.Case.No == 3 {
				stop()
				return Outcome{}, ctx.Err()
			}
			if a.Case.No == 2 {
				return Outcome{}, errors.New("the page burst")
			}
			return Outcome{Came: Told}, nil
		}}}
	l := &Lab{Store: st, Build: "b"}
	came := func() string {
		var out []string
		for _, o := range Last(st).Came["a"] {
			out = append(out, o.Came)
		}
		return strings.Join(out, " ")
	}
	if err := l.Run(ctx, tests, Kept{}, func(Kept) {}); !errors.Is(err, context.Canceled) {
		t.Fatalf("the run stopped gave %v", err)
	}
	if got := came(); got != "gone failed" || Last(st).Left(tests) != 2 {
		t.Fatalf("a run stopped kept %q with %d left", got, Last(st).Left(tests))
	}
	tests[0].Try = func(_ context.Context, _ *Lab, a Asked) (Outcome, error) {
		tried = append(tried, a.Case.No)
		return Outcome{Came: Told}, nil
	}
	for i, want := range []struct {
		came  string
		tried []int
	}{{"gone failed told told", []int{2, 3, 3, 4}}, {"gone told told told", []int{2, 3, 3, 4, 2, 3, 4}}} {
		if got := len(Last(st).Before); got != 0 {
			t.Errorf("before run %d there are %d runs before it", i+1, got)
		}
		if err := l.Run(t.Context(), tests, Last(st), func(Kept) {}); err != nil {
			t.Fatal(err)
		}
		if got := came(); got != want.came || !slices.Equal(tried, want.tried) {
			t.Errorf("run %d kept %q and tried %v, want %q and %v", i+1, got, tried, want.came, want.tried)
		}
	}
	// The runs before the last stay beside it, the latest first, a few of them.
	if had := Last(st).Before; len(had) != 1 || had[0].Came["a"][1].Came != Failed {
		t.Errorf("beside the last run stand %+v", had)
	}
	for range 2 * keptBefore {
		if err := l.Run(t.Context(), tests, Last(st), func(Kept) {}); err != nil {
			t.Fatal(err)
		}
	}
	if had := Last(st).Before; len(had) != keptBefore || had[0].Before != nil {
		t.Errorf("after many runs %d are kept beside the last", len(had))
	}
}

// The curves of the case running are kept every checkpoint, so a run stopped
// keeps them as they stood at the stop, and a case that ends hands them to its
// outcome.
func TestTheCurvesOfACaseAreKeptAsItRuns(t *testing.T) {
	t.Parallel()
	now := noon
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	at := func(texts int) memory.Live { return memory.Live{Curves: []memory.Curve{{Texts: texts}}} }
	kept := func() int {
		r := Last(st).Running
		if r == nil {
			return 0
		}
		return r.Curves[0].Texts
	}
	ctx, stop := context.WithCancel(t.Context())
	tests := []Test{{Key: "m", Cases: []Case{{No: 1, Name: "All of the text"}},
		Try: func(ctx context.Context, l *Lab, _ Asked) (Outcome, error) {
			for _, step := range []struct {
				after time.Duration
				texts int
				kept  int
			}{{0, 100, 100}, {2 * time.Second, 200, 100}, {3 * time.Second, 300, 300}, {time.Second, 400, 300}} {
				now = now.Add(step.after)
				l.Heard(at(step.texts))
				if got := kept(); got != step.kept {
					t.Errorf("at %d texts, %d were kept, not %d", step.texts, got, step.kept)
				}
			}
			stop()
			return Outcome{}, ctx.Err()
		}}}
	l := &Lab{Store: st, Build: "b"}
	if err := l.Run(ctx, tests, Kept{}, func(Kept) {}); !errors.Is(err, context.Canceled) {
		t.Fatalf("the run stopped gave %v", err)
	}
	if got := kept(); got != 400 {
		t.Errorf("a run stopped kept its curves at %d texts, not at the stop's 400", got)
	}
	tests[0].Try = func(_ context.Context, l *Lab, _ Asked) (Outcome, error) {
		l.Heard(at(500))
		v := at(500)
		return Outcome{Came: Told, Live: &v}, nil
	}
	if err := l.Run(t.Context(), tests, Last(st), func(Kept) {}); err != nil {
		t.Fatal(err)
	}
	if got := Last(st); got.Running != nil || got.Came["m"][0].Live.Curves[0].Texts != 500 {
		t.Errorf("a case that ended left %+v running and %+v in its outcome", got.Running, got.Came["m"][0].Live)
	}
}
