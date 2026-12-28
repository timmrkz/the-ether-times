package lab

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// near puts a text of storage one way and any other another, all far to one
// side, as the points of one trade's news lie.
func near(_ context.Context, texts []string) ([][]float32, error) {
	var out [][]float32
	for _, t := range texts {
		p := []float32{0.9, 0, 0}
		if strings.Contains(t, "storage") {
			p[1] = 0.43
		}
		if strings.Contains(t, "agents") {
			p[2] = 0.43
		}
		out = append(out, p)
	}
	return out, nil
}

// A story is drafted as Write does it today, from its own pages and the closest
// ones together, from each of them alone, and by sentences. A page about
// something else, an earlier brief of ours and a link that says next to nothing
// reach none of the new ways, nor do the research and the number of Ethereum's
// share. The user's note reaches none at all, and the story stays as it was. A
// way that writes nothing costs the others nothing, nor does a page.
func TestAStoryIsDraftedFromItsPagesInFourWays(t *testing.T) {
	t.Parallel()
	st, brief := opened(t)
	const long = "The storage network comes home, said the team, and its users move in the summer of next year."
	if err := st.UpdateBrief(brief, func(b *store.Brief) error {
		for i := range 20 {
			b.Items = append(b.Items, store.Item{ID: fmt.Sprintf("o%d", i), Text: "Prices fell."})
		}
		b.Items = append(b.Items,
			store.Item{ID: "a", Kind: "article", URL: "https://www.own.example/a/", Title: "Home", Text: "The storage network"},
			store.Item{ID: "f", Kind: "finding", Text: "storage"})
		b.Stories[0].Items, b.Stories[0].Note = []string{"a", "f"}, "The drafts are weak."
		b.Stories[0].Share = &store.Share{Subject: "storage", Ethereum: 0.6}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var kept []store.ResearchPage
	for _, p := range []struct{ link, text string }{
		{"https://own.example/a", long},
		{"https://close.example", long + " It pays for storage."},
		{"https://far.example", strings.Repeat("The agents share a registry. ", 5)},
		{"brief:2026-12-01/x", long},
		{"https://thin.example", "storage"},
	} {
		kept = append(kept, store.ResearchPage{Link: p.link, Title: "T", Text: p.text, At: noon})
	}
	// The story was carried on: its own page was read again in the brief it is
	// in now, and the close one only in the other.
	other, err := st.NewBrief(noon.Add(24*time.Hour), noon)
	if err != nil {
		t.Fatal(err)
	}
	for id, pages := range map[string][]store.ResearchPage{brief: append(slices.Clone(kept[:1]), kept[2:]...), other.ID: kept[1:2]} {
		if err := st.AddPages(id, "s", pages); err != nil {
			t.Fatal(err)
		}
	}
	var read []string
	l := &Lab{Store: st, Embed: near,
		Afresh: func(_ context.Context, s store.Story, items []store.Item, pages []store.ResearchPage) (store.Research, error) {
			if len(items) != 22 || len(pages) != len(kept) {
				t.Errorf("the research is brought up to date by %d items and %d pages", len(items), len(pages))
			}
			res := *s.Research
			res.Core = "Up to date."
			return res, nil
		},
		Sentences: func(_ context.Context, s store.Story, page store.Item, angle stories.Angle, taken []string) (store.Draft, []string, error) {
			read = append(read, fmt.Sprintf("%v %s %s %d", s.Share != nil, angle.Key, page.URL, len(taken)))
			if angle.Key == stories.Angles[1].Key {
				return store.Draft{}, nil, stories.ErrNoFit
			}
			return store.Draft{Headline: "Storage comes home", Unstated: "2.0"}, []string{"The news.", "More."}, nil
		},
		Draft: func(_ context.Context, id string, s store.Story, items []store.Item, _ time.Time, angles []stories.Angle) ([]store.Draft, error) {
			if id != brief || s.Note != "" {
				t.Errorf("drafted a story of %q with the note %q", id, s.Note)
			}
			var from []string
			for _, it := range items {
				if slices.Contains(s.Items, it.ID) {
					from = append(from, it.URL)
				}
			}
			read = append(read, fmt.Sprintf("%v %v %d %v", s.Found() != nil && s.Found().Core == "Up to date.", s.Share != nil, len(angles), from))
			if angles == nil && s.Found() == nil {
				return nil, stories.ErrNoFit
			}
			return []store.Draft{{Headline: "Up", Blurb: "It rose."}}, nil
		}}
	if err := l.Run(t.Context(), []Test{{Key: "a", Cases: []Case{{No: 1, Brief: brief, Story: "s"}}, Try: tryPages}}, Kept{}, func(Kept) {}); err != nil {
		t.Fatal(err)
	}
	const own, close = "https://www.own.example/a/", "https://close.example"
	want := []string{
		"true true 0 [" + own + " ]",
		"false false 0 [" + own + " " + close + "]",
		"false false 1 [" + own + "]", "false false 1 [" + close + "]", "false false 1 [" + own + "]", "false false 1 [" + close + "]",
		"false change " + own + " 0", "false how " + close + " 0", "false why " + own + " 1", "false fact " + close + " 0",
	}
	if !slices.Equal(read, want) {
		t.Errorf("drafted from\n%s\nwant\n%s", strings.Join(read, "\n"), strings.Join(want, "\n"))
	}
	o := Last(st).Came["a"][0]
	if o.Came != Told || o.Said != "1 of its own, 1 close to it" || len(o.Ways) != 4 {
		t.Fatalf("the story came to %+v", o)
	}
	if w := o.Ways[1]; w.Why != stories.ErrNoFit.Error() || len(w.Drafts) != 0 || !slices.Equal(w.Read, []string{own, close}) {
		t.Errorf("the way that wrote nothing is %+v", w)
	}
	if w := o.Ways[2]; len(w.Drafts) != 4 || w.Drafts[0].From != own || w.Drafts[1].From != close || w.Why != "" {
		t.Errorf("%s wrote %+v", w.Name, w)
	}
	if w := o.Ways[3]; len(w.Drafts) != 3 || !strings.HasPrefix(w.Why, close+": ") || w.Drafts[0].Red != "2.0" || len(w.Drafts[0].Picked) != 2 {
		t.Errorf("%s wrote %+v", w.Name, w)
	}
	b, err := st.Brief(brief)
	if err != nil || b.Stories[0].Note == "" || b.Stories[0].Research == nil {
		t.Errorf("the test changed the story, %v", err)
	}
}

// A model that is gone is no answer about a way, so the case fails.
func TestAModelThatIsGoneFailsTheStory(t *testing.T) {
	t.Parallel()
	st, brief := opened(t)
	if err := st.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items = []store.Item{{ID: "a", Kind: "article", URL: "https://own.example/a", Text: strings.Repeat("storage ", 30)}}
		for i := range 20 {
			b.Items = append(b.Items, store.Item{ID: fmt.Sprintf("o%d", i), Text: "Prices fell."})
		}
		b.Stories[0].Items = []string{"a"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	gone := errors.New("the model is gone")
	l := &Lab{Store: st, Embed: near,
		Afresh: func(context.Context, store.Story, []store.Item, []store.ResearchPage) (store.Research, error) {
			return store.Research{}, nil
		},
		Draft: func(context.Context, string, store.Story, []store.Item, time.Time, []stories.Angle) ([]store.Draft, error) {
			return nil, gone
		}}
	b, err := st.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	if o, err := tryPages(t.Context(), l, Asked{Brief: brief, Story: b.Stories[0], Items: b.Items}); !errors.Is(err, gone) {
		t.Errorf("it came to %+v, %v", o, err)
	}
}
