package research

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// researched is a story as three turns left it: the first read its post and a
// news page, a later one the specification, for a question the first plan
// raised.
func researched() (store.Story, []store.Item) {
	s, items := story()
	s.Research = &store.Research{
		Core: "Devnet 3 starts", Background: "A devnet is a trial.", Turns: 3,
		Facts: []store.Fact{
			{ID: 1, Quote: "Client teams started devnet 3 on Monday", Page: items[0].URL, Kind: "news"},
			{ID: 2, Quote: "Nethermind joined devnet 3 first", Page: "https://news.example/first", Kind: "news"},
			{ID: 7, Quote: "The devnet has a gas limit of 150 million", Page: "https://spec.example/devnet", Kind: "spec"},
		},
		Questions: []store.Question{
			{ID: 1, Text: "What exactly happened?", State: store.QuestionAnswered, Answer: []int{1, 7}},
			{ID: 2, Text: "What is it?", State: store.QuestionAside},
			{ID: 3, Text: "What is the gas limit of devnet 3?", Own: true, Serves: 1, State: store.QuestionAnswered, Answer: []int{7}},
		},
		Trail: []store.Read{
			{Link: items[0].URL, Turn: 1}, {Link: "https://news.example/first", Turn: 1},
			{Link: "https://spec.example/devnet", Turn: 3, Lead: &store.Lead{Why: "an earlier link", From: items[0].URL, Step: 1, For: []int{1, 3}}},
			{Link: "https://found.example/limit", Turn: 3, Lead: &store.Lead{Why: "found for the limit", Step: 1, For: []int{3}}},
		},
		Frontier: []store.Lead{
			{Link: "https://left.example/early", From: "https://news.example/first", Step: 2},
			{Link: "https://left.example/late", From: "https://spec.example/devnet", Step: 2},
		},
	}
	return s, items
}

// Asked again, the plan of the first turn reads what that turn had read and
// nothing a later one knew, neither a fact, a link, a question it raised nor
// an answer. What it raises is then held to its own facts first, and what they
// do not answer to those found later.
func TestTheFirstPlanIsAskedAgain(t *testing.T) {
	t.Parallel()
	s, items := researched()
	before := fmt.Sprintf("%+v", *s.Research)
	var asked []string
	own := func(text string) string {
		return `{"missing":"m","text":"` + text + `","serves":1,"from":1,"guess":"g","links":[]}`
	}
	model := func(_ context.Context, a stories.Ask) (string, error) {
		asked = append(asked, a.User)
		switch len(asked) {
		case 1:
			return `{"open":[],"own":[` + own("Which client joined the trial first?") + `,` + own("How much gas fits in a block there?") + `,` + own("Who pays for the machines?") + `]}`, nil
		case 2:
			return `{"open":[{"question":2,"says":"Nethermind","facts":[2]},{"question":3,"says":"","facts":[]},{"question":4,"says":"","facts":[]}]}`, nil
		}
		return `{"open":[{"question":3,"says":"150 million","facts":[7]},{"question":4,"says":"","facts":[]}]}`, nil
	}
	got, err := Run{Model: model}.Replan(t.Context(), s, items)
	if err != nil || len(asked) != 3 {
		t.Fatalf("%d asks, %v", len(asked), err)
	}
	for _, want := range []string{"R1. What exactly happened?", "1. What exactly happened? (open)", "Nethermind joined", "https://spec.example/devnet an earlier link", "https://left.example/early"} {
		if !strings.Contains(asked[0], want) {
			t.Errorf("the plan is not told %q:\n%s", want, asked[0])
		}
	}
	for _, late := range []string{"150 million", "gas limit", "A devnet is a trial", "What is it?", "found.example", "left.example/late"} {
		if strings.Contains(asked[0], late) {
			t.Errorf("the plan is told %q, which only a later turn knew:\n%s", late, asked[0])
		}
	}
	if strings.Contains(asked[1], "150 million") || !strings.Contains(asked[2], "150 million") || strings.Contains(asked[2], "Which client") {
		t.Errorf("the questions are held to\n%s\nand then to\n%s", asked[1], asked[2])
	}
	want := []Replanned{{"Which client joined the trial first?", true, false}, {"How much gas fits in a block there?", false, true}, {"Who pays for the machines?", false, false}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the plan raised %v, want %v", got, want)
	}
	if fmt.Sprintf("%+v", *s.Research) != before {
		t.Error("the story's research was changed")
	}
}

// Every fact shown at once, an answer may name one the plan had. That was
// known, also where the first look missed it.
func TestAnAnswerThePlanHadIsNotFoundLater(t *testing.T) {
	t.Parallel()
	s, items := researched()
	n := 0
	model := func(context.Context, stories.Ask) (string, error) {
		n++
		return []string{
			`{"open":[],"own":[{"missing":"m","text":"Which client joined the trial first?","serves":1,"from":1,"guess":"g","links":[]}]}`,
			`{"open":[{"question":2,"says":"","facts":[]}]}`,
			`{"open":[{"question":2,"says":"Nethermind","facts":[2]}]}`,
		}[n-1], nil
	}
	got, err := Run{Model: model}.Replan(t.Context(), s, items)
	if err != nil || len(got) != 1 || !got[0].Known || got[0].Found {
		t.Errorf("the plan raised %v, %v, want one it knew the answer of", got, err)
	}
}

// Only research with facts from its first turn and from a later one says how
// good a question of the first plan was.
func TestWhichStoriesCanBePlannedAgain(t *testing.T) {
	t.Parallel()
	whole, _ := researched()
	if !Replans(whole) {
		t.Fatal("a story researched in three turns cannot be planned again")
	}
	for what, change := range map[string]func(*store.Research){
		"one with nothing found later":         func(r *store.Research) { r.Facts = r.Facts[:2] },
		"one with nothing from its first turn": func(r *store.Research) { r.Facts = r.Facts[2:] },
		"one the user set aside":               func(r *store.Research) { r.Aside = true },
	} {
		s, _ := researched()
		change(s.Research)
		if Replans(s) {
			t.Errorf("%s is planned again", what)
		}
	}
	if Replans(store.Story{}) {
		t.Error("a story never researched is planned again")
	}
}
