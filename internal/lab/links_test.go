package lab

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A story with answers is drafted in the three ways, the first without any of
// them. One without is drafted in none, and a way that goes wrong is said.
func TestAStoryIsDraftedInThreeWays(t *testing.T) {
	t.Parallel()
	link := store.Link{Question: "When is the fork?", Says: "In June.", Page: "https://fork.example"}
	for name, c := range map[string]struct {
		links []store.Link
		fails bool
		came  string
		drew  string
	}{
		"answers":       {[]store.Link{link}, false, Told, "0 false, 1 false, 1 true"},
		"none":          {nil, false, Whole, ""},
		"a way failing": {[]store.Link{link}, true, Failed, "0 false"},
	} {
		st, brief := opened(t)
		var drew []string
		l := &Lab{Store: st,
			Ready: func(_ context.Context, id string, s store.Story) (store.Story, error) {
				if id != brief || s.ID != "s" {
					t.Errorf("%s: made %q of %q ready", name, s.ID, id)
				}
				found := *s.Research
				found.Links = c.links
				s.Research = &found
				return s, nil
			},
			Draft: func(_ context.Context, id string, s store.Story, when time.Time, apart bool) ([]store.Draft, error) {
				if id != brief || !when.Equal(noon) {
					t.Errorf("%s: drafted for %q on %v", name, id, when)
				}
				drew = append(drew, map[bool]string{true: "1", false: "0"}[len(s.Research.Links) == 1]+" "+map[bool]string{true: "true", false: "false"}[apart])
				if c.fails {
					return nil, errors.New("the model gave no drafts")
				}
				return []store.Draft{{Headline: "The fork", Blurb: "It is near."}}, nil
			}}
		if err := l.Run(t.Context(), []Test{{Key: "a", Cases: []Case{{No: 1, Brief: brief, Story: "s"}}, Try: tryLinks}}, Kept{}, func(Kept) {}); err != nil {
			t.Fatal(err)
		}
		o := Last(st).Came["a"][0]
		if o.Came != c.came || strings.Join(drew, ", ") != c.drew {
			t.Errorf("%s: it came to %+v by %q", name, o, drew)
		}
		if c.came == Told && (len(o.Ways) != 3 || o.Ways[2].Name != oneLink || o.Ways[2].Drafts[0].Headline != "The fork" || !strings.Contains(o.Said, `When is the fork? "In June." https://fork.example`)) {
			t.Errorf("%s: it kept %+v", name, o)
		}
		if c.fails && !strings.Contains(o.Why, newsAlone+": the model gave no drafts") {
			t.Errorf("%s: it says %q", name, o.Why)
		}
	}
}
