package stories

import (
	"context"
	"errors"
	"fmt"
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

// unslashed is a link as a page is written in these tests.
func unslashed(link string) string { return strings.TrimSuffix(link, "/") }

// others are items of a brief about nothing the stories here tell.
func others() []store.Item {
	var out []store.Item
	for i := range middleLeast {
		out = append(out, store.Item{ID: fmt.Sprintf("o%d", i), Text: "Prices fell."})
	}
	return out
}

// swarm is news of a storage network whose research read of AI agents too, and
// the items of its brief.
func swarm() ([]store.Item, store.Story) {
	items := append(others(), []store.Item{
		{ID: "a", URL: "https://post.example", Text: "The storage network comes home.", Links: []string{"https://linked.example/"}, Linked: []store.Linked{{URL: "https://led.example"}}},
		{ID: "d", Kind: "finding", Text: "storage"},
	}...)
	return items, store.Story{ID: "s", Headline: "The storage network comes home", Items: []string{"a"}, Note: "See https://note-link.example", Research: &store.Research{
		Facts: []store.Fact{
			{ID: 1, Quote: "Payments for storage move in summer.", Page: "https://own.example"},
			{ID: 2, Quote: "It said so on Monday.", Page: "https://own.example", Apart: true},
			{ID: 3, Quote: "A framework measures how agents work.", Page: "https://other.example"},
			{ID: 4, Quote: "The agents share a registry.", Page: "https://other.example"},
			{ID: 5, Quote: "The agents asked for it.", Page: "https://why.example"},
			{ID: 6, Quote: "The agents pay for it.", Page: "https://bridge.example"},
			{ID: 7, Quote: "The agents are from Zug.", Page: "https://note.example"},
			{ID: 8, Quote: "New keys for agents.", Page: "https://wrong.example"},
			{ID: 9, Quote: "Eight agents run it.", Page: "https://post.example"},
			{ID: 10, Quote: "Its agents have a site.", Page: "https://linked.example"},
			{ID: 11, Quote: "Its agents have a shop.", Page: "https://led.example"},
			{ID: 12, Quote: "Its agents are named.", Page: "https://copy.example", Also: []string{"https://linked.example"}},
			{ID: 13, Quote: "Its agents are paid.", Page: "https://note-link.example"},
		},
		Bridges: []store.Bridge{{Reason: true, Fact: 5, Page: "https://why.example"}, {Page: "https://bridge.example"}},
		Questions: []store.Question{
			{ID: 1, Text: "Where are the agents from?", Note: true, State: store.QuestionAnswered, Answer: []int{7}},
			{ID: 2, Text: "How is the storage paid for?", Note: true, State: store.QuestionAnswered, Answer: []int{8}},
		}}}
}

func idsOwn(r store.Research) []int { return factIDs(r.OwnNews().Facts) }

func factIDs(facts []store.Fact) (ids []int) {
	for _, f := range facts {
		ids = append(ids, f.ID)
	}
	return ids
}

// No draft is given the facts of a page about something else, told by the page
// and not by the fact, and they stay in the file. A bridge to such a page is not
// given either, only why the story happened is, whatever its page is about. So is what
// stands on a page the story or the user's note links to. What answers the note is where its page
// is about what the note asks, and where only the language model said that it
// answers, the question reads as not found.
func TestNoDraftIsGivenAFactOfAnotherMatter(t *testing.T) {
	t.Parallel()
	items, s := swarm()
	marked, err := MarkApart(t.Context(), swarmed, items, s, *s.Research, unslashed)
	if err != nil {
		t.Fatal(err)
	}
	if got := factIDs(given(&marked)); !slices.Equal(got, []int{1, 2, 5, 7, 9, 10, 11, 12, 13}) || len(marked.Facts) != 13 {
		t.Errorf("the drafts are given %v of %d facts", got, len(marked.Facts))
	}
	if got := marked.Joined(); len(got) != 1 || !got[0].Reason {
		t.Errorf("the drafts are given the bridges %v", got)
	}
	if s.Research.Facts[2].Apart || !s.Research.Facts[1].Apart {
		t.Error("the research it was given was changed")
	}
	s.Research = &marked
	var told []string
	for _, b := range noted(s, false) {
		told = append(told, b.Words)
	}
	if all := strings.Join(told, "\n"); !strings.Contains(all, "Zug") || strings.Contains(all, "New keys") {
		t.Errorf("the note is answered with %q", all)
	}
	if own := idsOwn(marked); slices.Contains(own, 3) || !slices.Contains(own, 5) {
		t.Errorf("the story's own news is told by %v", own)
	}
	if len(Answering(&marked, marked.Questions[0])) != 1 || len(Answering(&marked, marked.Questions[1])) != 0 {
		t.Error("the question a page of another matter was to answer does not read as not found")
	}
}

// Where nothing can be measured every fact is as it was: a story told from a
// dashboard's numbers or a link alone has no words, and a model may fail.
func TestEveryFactStaysWhereNothingIsMeasured(t *testing.T) {
	t.Parallel()
	many := append(others(), store.Item{ID: "a", Text: "The storage network comes home."}, store.Item{ID: "d", Kind: "finding", Text: "Fees rose."}, store.Item{ID: "l", Text: "https://link.example"})
	found := store.Research{Facts: []store.Fact{{ID: 1, Quote: "The agents share a registry.", Page: "https://other.example"}}}
	gone := func(context.Context, []string) ([][]float32, error) { return nil, errors.New("gone") }
	few := func(context.Context, []string) ([][]float32, error) { return [][]float32{{1}}, nil }
	for _, c := range []struct {
		name, item string
		items      []store.Item
		embed      Embed
		fails      bool
	}{
		{"a dashboard's story", "d", many, swarmed, true},
		{"a link alone", "l", many, swarmed, true},
		{"no model", "a", many, nil, true},
		{"a model that fails", "a", many, gone, true},
		{"a model that gives too few", "a", many, few, true},
		{"a brief of few items", "a", many[2:], swarmed, true},
	} {
		marked, err := MarkApart(t.Context(), c.embed, c.items, store.Story{ID: "s", Items: []string{c.item}}, found, unslashed)
		if (err != nil) != c.fails || len(given(&marked)) != 1 {
			t.Errorf("with %s %d facts are given, %v", c.name, len(given(&marked)), err)
		}
	}
}

// A story whose every fact is of another matter is drafted from its posts: its
// file is empty, and the chain of another hack is not taken for its own.
func TestAStoryLeftWithNoFactIsToldFromItsPosts(t *testing.T) {
	t.Parallel()
	res := store.Research{Core: "A vault was hacked", Facts: []store.Fact{{ID: 1, Quote: "The hack happened on Solana.", Page: "https://other.example", Apart: true}},
		Questions: []store.Question{{ID: 1, Text: HackQuestion, State: store.QuestionAnswered, Answer: []int{1}}}}
	if file := ResearchFile(&res); file != "" {
		t.Errorf("the drafts are given %q", file)
	}
	if on := FoundOn(&res); len(on) != 0 {
		t.Errorf("the hack is put on %v", on)
	}
	res.Facts[0].Apart = false
	if on := FoundOn(&res); len(on) != 1 || ResearchFile(&res) == "" {
		t.Errorf("with its own fact the hack is put on %v", on)
	}
}

// Points of one trade all lie to one side, so any two of them look close. Seen
// from their middle those of one matter are, and those of two are not.
func TestPointsAreComparedFromTheirMiddle(t *testing.T) {
	t.Parallel()
	points, _ := swarmed(t.Context(), []string{"storage", "storage", "agents", "agents"})
	near := FromTheMiddle(points)
	if one, two := near(0, 1), near(0, 2); one < 0.99 || two > 0 {
		t.Errorf("one matter lies at %.2f and two at %.2f, want 1 and under 0", one, two)
	}
}
