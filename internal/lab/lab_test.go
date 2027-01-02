package lab

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/memory"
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

// A run stopped goes on only on the build and with the writer it began with, and beside what came of it stands what another writer made
// of the same blurb, never of one told otherwise.
func TestNoRunHoldsTheAnswersOfTwoWriters(t *testing.T) {
	t.Parallel()
	st, brief := opened(t)
	blurb, anew, stop := "Fork live.", "A fork.", func() {}
	tests := []Test{{Key: "a", Cases: []Case{{No: 1, Brief: brief, Story: "s"}, {No: 2, Brief: brief, Story: "s"}},
		Try: func(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
			if a.Case.No == 2 {
				stop()
			}
			return Outcome{Came: Told, Light: &memory.Shone{Blurb: blurb, Written: l.Writer + " wrote it", Anew: []memory.Lit{{Line: anew}}, AnewWritten: l.Writer + " wrote this"}}, ctx.Err()
		}}}
	run := func(writer string) Kept {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		if stop = func() {}; writer == "stopped" {
			writer, stop = "Large", cancel
		}
		if err := (&Lab{Store: st, Writer: writer}).Run(ctx, tests, Last(st), func(Kept) {}); err != nil && ctx.Err() == nil {
			t.Fatal(err)
		}
		return Last(st)
	}
	k := run("stopped")
	if k.Writer != "Large" || k.Left(tests) != 1 {
		t.Fatalf("the run stopped is %+v", k)
	}
	if next := k.Next(tests, "a newer build", "Large"); next.Left(tests) != 2 || len(next.Before) != 1 {
		t.Errorf("on a newer build the next run begins with %+v", next)
	}
	k = run("Small")
	if k.Writer != "Small" || len(k.Came["a"]) != 2 || k.Came["a"][0].Light.Written != "Small wrote it" {
		t.Errorf("with another writer the run holds %+v", k.Came["a"])
	}
	if got := k.Others("a"); len(got) != 1 || got[0] != (Paragraphs{No: 1, Writer: "Large", Written: "Large wrote it", AnewWritten: "Large wrote this"}) {
		t.Errorf("beside it stands %+v", got)
	}
	blurb = "Fork is live."
	if got := run("Large").Others("a"); len(got) != 0 {
		t.Errorf("beside a blurb told otherwise stands %+v", got)
	}
	anew = "A fork is live."
	if got := run("Small").Others("a"); len(got) != 0 {
		t.Errorf("beside lines the new memory told otherwise stands %+v", got)
	}
}
