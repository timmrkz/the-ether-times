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
// reach none of the new ways, the user's note reaches none at all, and the story
// stays as it was. A way that writes nothing costs the others nothing.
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
	if err := st.AddPages(brief, "s", kept); err != nil {
		t.Fatal(err)
	}
	var read []string
	l := &Lab{Store: st, Embed: near,
		Model: func(_ context.Context, a stories.Ask) (string, error) {
			switch {
			case strings.Contains(a.Schema, `"news"`):
				return `{"news":1,"more":[]}`, nil
			case strings.Contains(a.Schema, `"headline"`):
				return `{"says":"The network comes home.","headline":"Storage comes home"}`, nil
			}
			return "", errors.New("asked something else")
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
			read = append(read, fmt.Sprintf("%v %d %v", s.Found() != nil, len(angles), from))
			if angles == nil && s.Found() == nil {
				return nil, errors.New("no draft fit")
			}
			return []store.Draft{{Headline: "Up", Blurb: "It rose."}}, nil
		}}
	if err := l.Run(t.Context(), []Test{{Key: "a", Cases: []Case{{No: 1, Brief: brief, Story: "s"}}, Try: tryPages}}, Kept{}, func(Kept) {}); err != nil {
		t.Fatal(err)
	}
	const own, close = "https://www.own.example/a/", "https://close.example"
	want := []string{
		"true 0 [" + own + " ]",
		"false 0 [" + own + " " + close + "]",
		"false 1 [" + own + "]", "false 1 [" + close + "]", "false 1 [" + own + "]", "false 1 [" + close + "]",
	}
	if !slices.Equal(read, want) {
		t.Errorf("drafted from\n%s\nwant\n%s", strings.Join(read, "\n"), strings.Join(want, "\n"))
	}
	o := Last(st).Came["a"][0]
	if o.Came != Told || o.Said != "1 of its own, 1 close to it" || len(o.Ways) != 4 {
		t.Fatalf("the story came to %+v", o)
	}
	if w := o.Ways[1]; w.Why != "no draft fit" || len(w.Drafts) != 0 {
		t.Errorf("the way that wrote nothing is %+v", w)
	}
	for _, i := range []int{2, 3} {
		w := o.Ways[i]
		if len(w.Drafts) != 4 || w.Drafts[0].From != own || w.Drafts[1].From != close || w.Drafts[0].Headline == "" {
			t.Errorf("%s wrote %+v", w.Name, w.Drafts)
		}
	}
	b, err := st.Brief(brief)
	if err != nil || b.Stories[0].Note == "" || b.Stories[0].Research == nil {
		t.Errorf("the test changed the story, %v", err)
	}
}
