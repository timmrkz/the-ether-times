package lab

import (
	"context"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// agents gives a text of agents a point across from every other.
func agents(_ context.Context, texts []string) ([][]float32, error) {
	var points [][]float32
	for _, t := range texts {
		if strings.Contains(t, "agents") {
			points = append(points, []float32{0, 1})
		} else {
			points = append(points, []float32{1, 0})
		}
	}
	return points, nil
}

// The first way reads the research as it is, the second the story's own facts
// and a background written from them. A story with none of another matter is
// drafted in no way, and the story in the brief stays as it was.
func TestAStoryIsDraftedFromAllFactsAndFromItsOwn(t *testing.T) {
	t.Parallel()
	st, brief := opened(t)
	var read []store.Research
	l := &Lab{Store: st, Embed: agents,
		Model: func(_ context.Context, a stories.Ask) (string, error) {
			if strings.Contains(a.User, "agents") {
				t.Errorf("the background is told from\n%s", a.User)
			}
			return `{"background":"Validators set it.","sides":[],"maker":""}`, nil
		},
		Draft: func(_ context.Context, _ string, s store.Story, _ time.Time) ([]store.Draft, error) {
			read = append(read, *s.Research)
			return []store.Draft{{Headline: "Live"}}, nil
		}}
	tests := []Test{{Key: "a", Cases: []Case{{No: 1, Brief: brief, Story: "s"}}, try: ownFacts}}
	run := func() Outcome {
		t.Helper()
		if err := l.Run(t.Context(), tests, Last(st), func(Kept) {}); err != nil {
			t.Fatal(err)
		}
		return Last(st).Came["a"][0]
	}
	o := run()
	if o.Came != Told || o.Said != "1 of 3 facts" || len(o.Apart) != 1 || len(o.Ways) != 2 || o.Ways[0].Name != asIs || o.Ways[1].Name != ownOnly {
		t.Fatalf("the story came to %+v", o)
	}
	if len(read[0].Facts) != 3 || read[0].Background != "It is new." {
		t.Errorf("as it is, the drafting read %+v", read[0])
	}
	if len(read[1].Facts) != 2 || read[1].Background != "Validators set it." || o.Ways[1].Background != read[1].Background {
		t.Errorf("from its own facts, the drafting read %+v", read[1])
	}
	b, err := st.Brief(brief)
	if err != nil || len(b.Stories[0].Research.Facts) != 3 || b.Stories[0].Research.Background != "It is new." {
		t.Errorf("the test changed the story, %v", err)
	}
	if err := st.UpdateBrief(brief, func(b *store.Brief) error {
		b.Stories[0].Research.Facts = b.Stories[0].Research.Facts[1:]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	read = nil
	if o := run(); o.Came != Whole || o.Said != "0 of 2 facts" || len(read) != 0 {
		t.Errorf("a story with its own facts alone came to %+v with %d draftings", o, len(read))
	}
}
