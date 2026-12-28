package research

import (
	"context"
	"slices"
	"testing"

	"ethertimes/internal/store"
)

// What was kept before facts said whom their page never names, or which are of
// other matters, says it once brought up to date, and its background is written
// from the rest. The story it is of stays as it was.
func TestKeptResearchIsBroughtUpToDate(t *testing.T) {
	t.Parallel()
	const own, other, far = "https://news.example/theft", "https://news.example/other", "https://news.example/far"
	it := store.Item{ID: "a", URL: own, Title: "Facehawk theft grows", Text: "The Facehawk theft at an exchange lasted a year."}
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title, Research: &store.Research{
		Core: "Facehawk robbed an exchange.", Background: "Written from all three.",
		Questions: []store.Question{{ID: 1, Text: "Who?", State: store.QuestionUnfound}},
		Facts:     []store.Fact{{ID: 1, Quote: it.Text, Page: own}, {ID: 2, Quote: "The operation used fake job interviews.", Page: other}, {ID: 3, Quote: "Bridges lock tokens.", Page: far}},
	}}
	m := &model{tell: func(string) string { return `{"background":"Written anew.","sides":[],"maker":""}` }}
	run := Run{Model: m.ask, Apart: func(_ context.Context, found store.Research) (store.Research, error) {
		found = clone(found)
		for i, f := range found.Facts {
			found.Facts[i].Apart = f.Page == far
		}
		return found, nil
	}}
	got, err := run.Afresh(t.Context(), s, []store.Item{it, {ID: "b", Title: "Kestrel, Kestrel and Kestrel", Text: "Kestrel is of another story."}}, []store.ResearchPage{
		{Link: own, Text: it.Text}, {Link: other, Text: "Ravenjob ran it."}, {Link: far, Text: "A bridge of Facehawk."}})
	if err != nil {
		t.Fatal(err)
	}
	f := got.Facts
	if len(f) != 3 || len(f[0].Unnamed) != 0 || !slices.Equal(f[1].Unnamed, []string{"Facehawk"}) || !f[2].Apart {
		t.Errorf("the facts are %+v", f)
	}
	if got.Background != "Written anew." || got.Questions[0].State != store.QuestionUnfound || m.asks["tell"] != 1 {
		t.Errorf("the background is %q, the question is %+v", got.Background, got.Questions[0])
	}
	if was := s.Research; was.Background != "Written from all three." || was.Facts[1].Unnamed != nil || was.Facts[2].Apart {
		t.Errorf("the story's own research became %+v", was)
	}
}
