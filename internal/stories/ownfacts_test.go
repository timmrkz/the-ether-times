package stories

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// swarmed gives a text a point by the word it has: news of the storage network
// one way, of AI agents another, and all of them far to one side, as the points
// of one trade's news lie.
func swarmed(_ context.Context, texts []string) ([][]float32, error) {
	var points [][]float32
	for _, t := range texts {
		p := []float32{0.9, 0, 0}
		if strings.Contains(t, "storage") {
			p[1] = 0.43
		}
		if strings.Contains(t, "agents") {
			p[2] = 0.43
		}
		points = append(points, p)
	}
	return points, nil
}

// The facts of a page about something else are left out, by the page and not by
// the fact. What was looked for stays whatever its page is about: the reason and
// what a bridge goes to. What answers the note stays where its page is about what
// the note asks, and goes where only the language model said that it answers.
func TestFactsOfPagesAboutSomethingElseAreLeftOut(t *testing.T) {
	t.Parallel()
	items := []store.Item{{ID: "a", Text: "The storage network comes home."}, {ID: "b", Text: "A swarm of agents wrote a parser."}, {ID: "c", Text: "Prices fell."}, {ID: "d", Kind: "finding", Text: "storage"}}
	facts := []store.Fact{
		{ID: 1, Quote: "Payments for storage move in summer.", Page: "https://own.example"},
		{ID: 2, Quote: "It said so on Monday.", Page: "https://own.example"},
		{ID: 3, Quote: "A framework measures how agents work.", Page: "https://other.example"},
		{ID: 4, Quote: "The agents share a registry.", Page: "https://other.example"},
		{ID: 5, Quote: "The agents asked for it.", Page: "https://why.example"},
		{ID: 6, Quote: "The agents pay for it.", Page: "https://bridge.example"},
		{ID: 7, Quote: "The agents are from Zug.", Page: "https://note.example"},
		{ID: 8, Quote: "Agents sign with new keys.", Page: "https://wrong.example"},
	}
	s := store.Story{ID: "s", Items: []string{"a"}, Research: &store.Research{Background: "Told from all of them.", Facts: facts,
		Bridges: []store.Bridge{{Reason: true, Fact: 5, Page: "https://why.example"}, {Page: "https://bridge.example"}},
		Questions: []store.Question{
			{ID: 1, Text: "Where are the agents from?", Note: true, State: store.QuestionAnswered, Answer: []int{7}},
			{ID: 2, Text: "How is the storage paid for?", Note: true, State: store.QuestionAnswered, Answer: []int{8}},
		}}}
	kept, apart, err := OwnFacts(context.Background(), swarmed, items, s)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int
	for _, f := range kept.Facts {
		ids = append(ids, f.ID)
	}
	if !slices.Equal(ids, []int{1, 2, 5, 6, 7}) || !kept.ToTell() {
		t.Errorf("kept %v, its background to be told again %v", ids, kept.ToTell())
	}
	if len(apart) != 2 || apart[0].Page != "https://other.example" || apart[0].Facts != 2 || apart[0].Close >= ownFrom || apart[1].Page != "https://wrong.example" {
		t.Errorf("apart are %+v", apart)
	}
	if len(s.Research.Facts) != 8 || s.Research.Untold {
		t.Error("the story's own research was changed")
	}
}

// Where nothing can be measured every fact stays: a story told from a
// dashboard's numbers alone has no words, and a model may fail.
func TestEveryFactStaysWhereNothingIsMeasured(t *testing.T) {
	t.Parallel()
	items := []store.Item{{ID: "a", Text: "Prices fell."}, {ID: "d", Kind: "finding", Text: "Fees rose."}}
	s := store.Story{ID: "s", Items: []string{"d"}, Research: &store.Research{Facts: []store.Fact{{ID: 1, Quote: "The agents share a registry.", Page: "https://other.example"}}}}
	if kept, apart, err := OwnFacts(context.Background(), swarmed, items, s); err != nil || len(kept.Facts) != 1 || len(apart) != 0 {
		t.Errorf("of a dashboard's story %d facts were kept, %v", len(kept.Facts), err)
	}
	s.Items = []string{"a"}
	for name, embed := range map[string]Embed{
		"a model that fails":         func(context.Context, []string) ([][]float32, error) { return nil, errors.New("gone") },
		"a model that gives too few": func(context.Context, []string) ([][]float32, error) { return [][]float32{{1}}, nil },
	} {
		if kept, _, err := OwnFacts(context.Background(), embed, items, s); err == nil || len(kept.Facts) != 1 {
			t.Errorf("with %s %d facts were kept, %v", name, len(kept.Facts), err)
		}
	}
}
