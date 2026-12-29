package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// sent is a store with a brief for each day that went out with one story of the
// user's own wording, and one day's that never did, with the briefs' IDs.
func sent(t *testing.T, days ...string) (*store.Store, []string) {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return noon })
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i, day := range append(days, "2026-12-20") {
		at, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		at = at.Add(12 * time.Hour)
		b, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
			b.Items = []store.Item{{ID: "a", Kind: "post", URL: "https://post.example", Text: "The sweep threshold is live. Clients ship it.", At: at}}
			b.Stories = []store.Story{
				{ID: "s" + day, Items: []string{"a"}, Headline: "The sweep threshold is live.", Mine: true, Research: &store.Research{}, HandEdit: &store.Draft{Headline: "Live on " + day, Blurb: "Clients ship it."}},
				{ID: "x", Items: []string{"a"}, Mine: true, HandEdit: &store.Draft{Headline: "Never sent", Blurb: "Clients ship it."}},
			}
			b.Order = []string{"s" + day}
			if i < len(days) {
				b.Step = store.StepSent
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
	}
	return st, ids
}

// says answers for the language model, with a draft of head for a drafting.
func says(head string) stories.Model {
	return func(_ context.Context, a stories.Ask) (string, error) {
		if a.Choices != nil {
			// The headline and the one sentence of a story are right.
			return `[[1,0,0,0],[1,0,0,0]]`, nil
		}
		if !strings.Contains(a.Schema, `"drafts"`) {
			return `{"news":1}`, nil
		}
		var drafts []string
		for _, angle := range []string{"change", "how", "why", "fact"} {
			if strings.Contains(a.Schema, `"`+angle+`"`) {
				drafts = append(drafts, fmt.Sprintf(`{"angle":%q,"headline":"%s by %s","blurb":"%s %s clients %s ship 95%% of it %s."}`, angle, head, angle, angle, head, angle, angle))
			}
		}
		return `{"aim":"","drafts":[` + strings.Join(drafts, ",") + `]}`, nil
	}
}

// The lessons are made once, of the stories that went out, by their day, and a
// training goes on to the lesson its case ends with.
func TestATrainingLearnsFromWhatWasSentAndNeverSeesTheLastDays(t *testing.T) {
	t.Parallel()
	st, _ := sent(t, "2026-12-19", "2026-12-24", "2026-12-25", "2026-12-26", "2026-12-28", "2026-12-29")
	files, asks := afero.NewMemMapFs(), 0
	var ran []string
	model := says("New")
	l := &Lab{Store: st, Files: files, Course: "/t/course",
		Editor: &stories.Editor{Store: st, Model: func(ctx context.Context, a stories.Ask) (string, error) { asks++; return model(ctx, a) }},
		Train: func(_ context.Context, program string, args ...string) ([]byte, error) {
			ran = append(ran, strings.Join(append([]string{program}, args...), " "))
			if slices.Contains(args, "--mixed") {
				return nil, errors.New("the training stopped: no more memory")
			}
			return []byte(`{"lessons": 95, "gb": 21.04, "room": 26.8, "longest": 3801, "best": {"steps": 24, "check": 1.5},
				"told": [{"steps": 0, "check": 2.25, "unseen": 2.5}, {"steps": 24, "check": 1.5, "seconds": 20}, {"steps": 48, "check": 1.75, "unseen": 2, "seconds": 21.26}]}`), nil
		}}
	tests := []Test{learning, mixing}
	tests[0].Cases, tests[1].Cases = stretches(2, "Lessons"), stretches(1, "Mixed-up lessons")
	if err := l.Run(t.Context(), tests, Kept{}, func(Kept) {}); err != nil {
		t.Fatal(err)
	}
	body, err := afero.ReadFile(files, "/t/course/lessons.json")
	if err != nil {
		t.Fatal(err)
	}
	var c course
	if err := json.Unmarshal(body, &c); err != nil {
		t.Fatal(err)
	}
	of := func(all []stories.Lesson) string {
		var out []string
		for _, l := range all {
			out = append(out, l.Story)
		}
		return strings.Join(out, " ")
	}
	if of(c.Learn) != "s2026-12-19 s2026-12-24" || of(c.Check) != "s2026-12-25" || of(c.Unseen) != "s2026-12-26 s2026-12-28" {
		t.Errorf("it learns from %q, is watched on %q and never sees %q", of(c.Learn), of(c.Check), of(c.Unseen))
	}
	if asks != 10 {
		t.Errorf("the lessons took %d asks, want the news and the check of each story, once", asks)
	}
	if want := []string{"learn.py /t/course --until 24 --unseen 96", "learn.py /t/course --until 48 --unseen 96", "learn.py /t/course --until 24 --unseen 96 --mixed"}; !slices.Equal(ran, want) {
		t.Errorf("the programs run were %q", ran)
	}
	came := Last(st).Came
	for i, want := range []string{
		"2.250 at first, now 1.500, best 1.500 after 24. 20.0 seconds a lesson, 21.0 of 26.8 GB, 95 lessons, the longest 3801 tokens",
		"2.250 at first, now 1.750, best 1.500 after 24. never shown: 2.500 at first, now 2.000. 21.3 seconds a lesson, 21.0 of 26.8 GB, 95 lessons, the longest 3801 tokens",
	} {
		if got := came["learning"][i]; got.Came != Told || got.Said != want {
			t.Errorf("case %d came to %+v, want %q", i+1, got, want)
		}
	}
	if got := came["mixing"][0]; got.Came != Failed || !strings.Contains(got.Why, "no more memory") {
		t.Errorf("a training that stopped came to %+v", got)
	}
}

// A later story is written by the app's model and by the one that learned, from
// the same sources, and both are in the report. With nothing learned it says so.
func TestALaterStoryIsWrittenBothWays(t *testing.T) {
	t.Parallel()
	st, ids := sent(t, "2026-12-26")
	files := afero.NewMemMapFs()
	l := &Lab{Store: st, Files: files, Course: "/t/course", Editor: &stories.Editor{Store: st, Model: says("Plain")},
		Taught: func(file string) stories.Model {
			if file != "/t/course/learned.gguf" {
				t.Errorf("the model writes with %q", file)
			}
			return says("Taught")
		}}
	test := writing
	test.Cases = []Case{{No: 1, Brief: ids[0], Story: "s2026-12-26"}}
	run := func() Outcome {
		if err := l.Run(t.Context(), []Test{test}, Kept{}, func(Kept) {}); err != nil {
			t.Fatal(err)
		}
		return Last(st).Came[test.Key][0]
	}
	if o := run(); o.Came != Failed || o.Why != "the model learned nothing to write with" {
		t.Errorf("with nothing learned it came to %+v", o)
	}
	if err := afero.WriteFile(files, "/t/course/learned.gguf", []byte("GGUF"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := run()
	if o.Came != Told || len(o.Ways) != 2 {
		t.Fatalf("it came to %+v", o)
	}
	for i, want := range []struct{ name, head string }{{asToday, "Plain"}, {withLessons, "Taught"}} {
		w := o.Ways[i]
		if w.Name != want.name || len(w.Drafts) == 0 || !strings.HasPrefix(w.Drafts[0].Headline, want.head) || !strings.Contains(w.Drafts[0].Unstated, "95") {
			t.Errorf("way %d is %+v", i+1, w)
		}
	}
	if !strings.Contains(o.Said, asToday+": ") || !strings.Contains(o.Said, "with a number no source states") {
		t.Errorf("it says %q", o.Said)
	}
}
