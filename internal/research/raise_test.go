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

// A question that asks for two things was answered by half, so what the plan raises
// comes out as one for each, with its parts and the words the model gave it. Two
// built alike share most of their words and are two questions all the same.
func TestAQuestionTheStoryRaisesIsShortAndTakenApart(t *testing.T) {
	t.Parallel()
	s, items := story()
	m := &model{narrow: keepAll, note: func(user string) string {
		if strings.Contains(user, "news.example") {
			return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[]}],"links":[],"note":"post"}`
		}
		return `{"facts":[],"links":[],"note":"x"}`
	}, plan: func(string) string {
		return `{"open":[],"own":[{"text":"How much did Aave lose and how much did Morpho lose?","serves":1,"from":1,"guess":"about $2 million","links":[]}]}`
	}}
	var chose []store.Choice
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}, Chose: func(c []store.Choice) { chose = c }}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	var own []store.Question
	for _, q := range res.Questions {
		if q.Parts == nil {
			t.Errorf("%q has no parts", q.Text)
		}
		if q.Own {
			own = append(own, q)
		}
	}
	var texts []string
	for _, q := range own {
		texts = append(texts, q.Text)
		if q.Whole != "How much did Aave lose and how much did Morpho lose?" || q.Guess != "about $2 million" {
			t.Errorf("%q was made of %q with the guess %q", q.Text, q.Whole, q.Guess)
		}
	}
	if !slices.Equal(texts, []string{"How much did Aave lose?", "How much did Morpho lose?"}) {
		t.Fatalf("the story asks %q", texts)
	}
	if i := slices.IndexFunc(chose, func(c store.Choice) bool { return c.Kind == store.ChoiceWorth }); i < 0 || !slices.Equal(chose[i].Of, []string{store.AskedOf(s.ID, own[0]), store.AskedOf(s.ID, own[1])}) {
		t.Errorf("which questions were asked is not kept: %+v", chose)
	}
	if p := own[0].Parts; p.Kind != "how much" || p.Verb != "lose" || p.Doer != "Aave" {
		t.Errorf("what Aave lost came apart as %+v", *p)
	}
}

// A run that is stopped keeps its questions, and they have their parts too.
func TestAStoppedRunKeepsThePartsOfItsQuestions(t *testing.T) {
	t.Parallel()
	s, items := story()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string {
		stop()
		return `{"facts":[],"links":[],"note":"x"}`
	}}
	ask := func(ctx context.Context, a stories.Ask) (string, error) {
		got, err := m.ask(ctx, a)
		return got, errors.Join(err, ctx.Err())
	}
	res, _, err := Run{Model: ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}}.Research(ctx, s, items)
	if err == nil {
		t.Fatal("the run was not stopped")
	}
	for _, q := range res.Questions {
		if q.Parts == nil {
			t.Errorf("%q has no parts", q.Text)
		}
	}
	if len(res.Questions) == 0 {
		t.Error("the run kept no question")
	}
}
