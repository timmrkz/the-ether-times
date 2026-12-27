package lab

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// fillsIn is a model with a detail for each word of a sentence with a capital.
// It answers a question, "whose? Alba", from a page's line that starts with its
// first word, and calls two answers the same where they are.
func fillsIn(t *testing.T, a stories.Ask) string {
	t.Helper()
	give := func(v any) string {
		body, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	switch a.Name {
	case "the details of a sentence":
		type detail struct {
			Detail   string `json:"detail"`
			Question string `json:"question"`
		}
		var out []detail
		for i, w := range strings.Fields(strings.TrimSuffix(a.User, ".")) {
			if w != strings.ToLower(w) {
				out = append(out, detail{w, map[bool]string{true: "seller?", false: "sold?"}[i == 0]})
			}
		}
		return give(map[string]any{"details": out})
	case "what a page fills in":
		page, asks, _ := strings.Cut(a.User, "\nQuestions:\n")
		asks, _, _ = strings.Cut(asks, "\n\n")
		var out []string
		for _, q := range strings.Split(asks, "\n") {
			_, q, _ = strings.Cut(q, ". ")
			says := ""
			for _, line := range strings.Split(page, "\n") {
				if after, ok := strings.CutPrefix(line, "- "+strings.TrimSuffix(q, "?")+" "); ok {
					says = strings.TrimSuffix(after, ".")
				}
			}
			out = append(out, says)
		}
		return give(map[string]any{"answers": out})
	}
	var out [][]float64
	lines := strings.Split(a.User, "\n")
	for i, line := range lines {
		if detail, ok := strings.CutPrefix(line, "Summary: "); ok {
			if "Page: "+detail == lines[i+1] {
				out = append(out, []float64{0.9, 0.1, 0})
			} else {
				out = append(out, []float64{0.1, 0.1, 0.8})
			}
		}
	}
	return give(out)
}

// A detail is given by the page that says the same of it, whichever it is, and
// one no page gives, or only otherwise, is a hole. The background is not asked,
// no page is once every detail is given, and the page is never shown the detail.
// An item of another story is no page of this one.
func TestADetailIsGivenOnlyByAPage(t *testing.T) {
	t.Parallel()
	facts := []store.Fact{
		{ID: 1, Quote: "seller Alba.", Page: "https://one.example/a"},
		{ID: 2, Quote: "sold Birch.", Page: "https://two.example/b"},
		{ID: 3, Quote: "seller Dorn.", Page: "https://three.example/c"},
	}
	for name, tc := range map[string]struct {
		research   store.Research
		came, said string
		fills      string
		asks       int
	}{
		"two pages give it": {
			research: store.Research{Core: "Alba sold Birch (1, 2).", Background: "Nobody Says This."},
			came:     Told, said: "0 of 2 given by no page", fills: "Alba | Birch", asks: 5,
		},
		"only the story's own item gives it": {
			research: store.Research{Core: "Falk sold Birch."},
			came:     Told, said: "0 of 2 given by no page", fills: "Falk | Birch", asks: 6,
		},
		"another did it": {
			research: store.Research{Core: "Emil sold Birch."},
			came:     Hole, said: "1 of 2 given by no page", fills: "Alba, Dorn | Birch", asks: 7,
		},
		"no page says what": {
			research: store.Research{Core: "Alba sold it.", Bridges: []store.Bridge{{Words: "Alba sold it."}, {Words: "They sold Cedar."}}},
			came:     Hole, said: "2 of 3 given by no page", fills: "Alba | Alba, Dorn | Birch", asks: 10,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, brief := opened(t)
			tc.research.Facts = facts
			if err := st.UpdateBrief(brief, func(b *store.Brief) error {
				b.Stories[0].Research = &tc.research
				b.Items[0].Title, b.Items[0].Text = map[bool]string{true: "seller Falk."}[strings.Contains(tc.research.Core, "Falk")], ""
				b.Items[1].Title = "seller Emil."
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			asks := 0
			l := &Lab{Store: st, Model: func(_ context.Context, a stories.Ask) (string, error) {
				asks++
				if a.Name == "what a page fills in" && strings.Contains(a.User, "Emil") {
					t.Error("a page was shown the detail it is asked for")
				}
				return fillsIn(t, a), nil
			}}
			o, err := l.one(t.Context(), Test{Key: "blanks", try: fillBlanks}, Case{No: 1, Brief: brief, Story: "s"})
			if err != nil {
				t.Fatal(err)
			}
			if o.Came != tc.came || o.Said != tc.said {
				t.Errorf("it came to %q, %q, %q, want %q, %q", o.Came, o.Said, o.Why, tc.came, tc.said)
			}
			if asks != tc.asks {
				t.Errorf("it asked %d times, want %d", asks, tc.asks)
			}
			var all []string
			for _, c := range o.Checks {
				for _, b := range c.Blanks {
					var says []string
					for _, f := range b.Fills {
						says = append(says, f.Says)
					}
					all = append(all, strings.Join(says, ", "))
				}
			}
			if got := strings.Join(all, " | "); got != tc.fills {
				t.Errorf("the pages filled in %q, want %q", got, tc.fills)
			}
		})
	}
}

// A detail that is not the sentence's, or that its question gives away, is
// none, and an answer in words the page does not have is none either.
func TestWhatIsNoDetailAndNoAnswer(t *testing.T) {
	t.Parallel()
	l := &Lab{Model: func(context.Context, stories.Ask) (string, error) {
		return `{"details":[{"detail":"Alba","question":"Who sold Birch?"},{"detail":"a fund","question":"What is Alba?"},{"detail":"Birch","question":"Who sold Birch?"},{"detail":" ","question":"What?"}]}`, nil
	}}
	got, err := l.blanks(t.Context(), "Alba sold Birch.")
	if err != nil || len(got) != 1 || got[0].Detail != "Alba" {
		t.Errorf("the details are %v, %v, want Alba alone", got, err)
	}
	p := &pageOf{link: "https://one.example/a"}
	p.words.WriteString("- A fund sold Birch.\n")
	l.Model = func(_ context.Context, a stories.Ask) (string, error) {
		if len(a.Choices) > 0 {
			t.Error("an answer the page does not have was compared")
		}
		return `{"answers":["Alba"]}`, nil
	}
	if err := l.fill(t.Context(), got, p); err != nil || len(got[0].Fills) != 0 {
		t.Errorf("the page filled in %v, %v, want nothing", got[0].Fills, err)
	}
}

// An answer that does not fit fails the case and is never read as a hole.
func TestAnAnswerThatDoesNotFitIsNoHole(t *testing.T) {
	t.Parallel()
	for name, bad := range map[string][2]string{
		"no details":      {"the details of a sentence", `[]`},
		"too few answers": {"what a page fills in", `{"answers":[]}`},
		"too few checks":  {"whether two answers are the same", `[]`},
		"too few odds":    {"whether two answers are the same", `[[0.1],[0.1]]`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, brief := opened(t)
			if err := st.UpdateBrief(brief, func(b *store.Brief) error {
				b.Stories[0].Research = &store.Research{Core: "Alba sold Birch.", Facts: []store.Fact{{ID: 1, Quote: "seller Alba.", Page: "https://one.example/a"}, {ID: 2, Quote: "sold Birch.", Page: "https://one.example/a"}}}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			l := &Lab{Store: st, Model: func(_ context.Context, a stories.Ask) (string, error) {
				if a.Name == bad[0] {
					return bad[1], nil
				}
				return fillsIn(t, a), nil
			}}
			o, err := l.one(t.Context(), Test{Key: "blanks", try: fillBlanks}, Case{No: 1, Brief: brief, Story: "s"})
			if err != nil {
				t.Fatal(err)
			}
			if o.Came != Failed || o.Why == "" || o.Said != "" {
				t.Errorf("it came to %q, %q, %q", o.Came, o.Why, o.Said)
			}
		})
	}
}
