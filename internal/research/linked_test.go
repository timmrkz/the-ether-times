package research

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// asked is a brief with one story that had question answered by words, which share no
// word with the question asked later.
func briefWithAnswer(change func(*store.Question)) store.Brief {
	q := store.Question{ID: 1, Text: "Who runs Ink?", Own: true, State: store.QuestionAnswered, Best: 2, Answer: []int{1, 2}}
	if change != nil {
		change(&q)
	}
	return store.Brief{Stories: []store.Story{{ID: "before", Research: &store.Research{
		Questions: []store.Question{q},
		Trail:     []store.Read{{Link: "https://kraken.example", Title: "Kraken in 2026"}},
		Facts: []store.Fact{
			{ID: 1, Page: "https://ink.example", Quote: "Ink went live in December."},
			{ID: 2, Page: "https://kraken.example", Quote: "Kraken operates it."},
		},
	}}}}
}

// The two questions lie together in the number space, and everything else apart.
func meaning(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		switch {
		case t == "Who runs Ink?", t == "Which firm is behind the L2?":
			out[i] = []float32{1, 0}
		default:
			out[i] = []float32{0, 1}
		}
	}
	return out, nil
}

// A question asked again in other words leads to the sentence that answered it, though
// the two share no word, so no search would find it.
func TestAKnownQuestionLeadsToItsAnswer(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(*store.Question)
		want   []string
	}{
		"the one the model picked":     {want: []string{"Kraken operates it."}},
		"all of them where none was":   {change: func(q *store.Question) { q.Best = 0 }, want: []string{"Ink went live in December.", "Kraken operates it."}},
		"none where it stayed open":    {change: func(q *store.Question) { q.State = store.QuestionOpen }},
		"none where nobody knew":       {change: func(q *store.Question) { q.Unsaid = true }},
		"none of why a story happened": {change: func(q *store.Question) { q.Reason = true }},
		"none of one of Settings":      {change: func(q *store.Question) { q.Own = false }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			st := newState(&store.Research{}, s, items, nil, nil)
			run := Run{Embed: meaning, Archive: ArchiveFrom(slices.Values([]store.Brief{briefWithAnswer(c.change)}), nil)}
			var got []string
			for _, f := range run.linked(t.Context(), st, store.Question{ID: 9, Text: "Which firm is behind the L2?", Own: true}) {
				got = append(got, f.words)
				if !f.linked || f.hints[hintLinked] != 1 {
					t.Errorf("%q is not marked as known: %+v", f.words, f)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("it leads to %q, want %q", got, c.want)
			}
		})
	}
}

// What the known question gives stands beside the four of the search of all the app
// kept and takes no place of theirs, since a link may be wrong. The story's own questions and pages it read are left
// out, and with no embedding model the search does its work as before.
func TestAKnownAnswerIsShownBesideWhatTheSearchFinds(t *testing.T) {
	t.Parallel()
	const asks = "Which firm is behind the L2?"
	found := store.Brief{Items: []store.Item{
		{URL: "https://a.example", Text: "The firm Offchain Labs is behind the L2 Arbitrum."},
		{URL: "https://b.example", Text: "A firm said it is behind the L2 named Base."},
		{URL: "https://c.example", Text: "Matter Labs is the firm behind another L2."},
		{URL: "https://e.example", Text: "Behind the L2 Linea is the firm Consensys."},
		{URL: "https://f.example", Text: "The firm Sony is behind the L2 Soneium."},
	}}
	before := briefWithAnswer(func(q *store.Question) { q.Best = 0 })
	before.Stories[0].Research.Facts = append(before.Stories[0].Research.Facts, store.Fact{ID: 3, Page: "https://d.example", Quote: "Optimism built the stack below."})
	before.Stories[0].Research.Questions[0].Answer = []int{1, 2, 3}
	for name, c := range map[string]struct {
		embed func(context.Context, []string) ([][]float32, error)
		id    string
		read  string
		wrong string
		known []string
	}{
		"two of the known":               {embed: meaning, known: []string{"Ink went live in December.", "Kraken operates it."}},
		"not of a page it read":          {embed: meaning, read: "https://ink.example", known: []string{"Kraken operates it.", "Optimism built the stack below."}},
		"not one the user said is wrong": {embed: meaning, wrong: "Kraken operates it.", known: []string{"Ink went live in December.", "Optimism built the stack below."}},
		"not of the story itself":        {embed: meaning, id: "before"},
		"none without the model":         {},
		"none where the model fails":     {embed: func(context.Context, []string) ([][]float32, error) { return nil, errors.New("gone") }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			s.ID = c.id
			st := newState(&store.Research{Trail: []store.Read{{Link: c.read}}, Questions: []store.Question{{ID: 9, Text: asks, Own: true, State: store.QuestionOpen}}}, s, items, nil, nil)
			run := Run{Embed: c.embed, Archive: ArchiveFrom(slices.Values([]store.Brief{found, before}), nil), Model: (&model{}).ask,
				Graded: func(string) map[string]int {
					return map[string]int{store.Sentence{Page: "https://kraken.example", Words: c.wrong}.ID(): store.GradeWrong}
				}}
			all := run.toRemember(t.Context(), st, st.openOnes(), 1)
			if len(all) != 1 {
				t.Fatalf("%d questions go to memory, want one", len(all))
			}
			var known, other []string
			for _, f := range run.recalling(t.Context(), all[0]).of {
				if f.linked {
					known = append(known, f.words)
				} else {
					other = append(other, f.words)
				}
			}
			if !slices.Equal(known, c.known) || len(other) != stories.AnswerMost {
				t.Errorf("known are %q, want %q, beside %q", known, c.known, other)
			}
			if strings.Contains(strings.Join(other, " "), "Kraken operates") {
				t.Errorf("the search found what shares no word: %q", other)
			}
		})
	}
}
