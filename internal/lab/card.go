package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ethertimes/engine/runes"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A card is a story's open questions, each with the sentence of the memory that
// answers it, as the user asked on 27 December 2026: "connecting input and
// output layers with those little memory banks, like the cards". Research and a
// newcomer's look at the story put the questions on it, the memory and the
// language model the answers, and Write reads them.

// Asked is a question of a story's card, what the memory gave for it and, where
// one of those answers it, which.
type Asked struct {
	Question string `json:"question"`
	// Newcomer says the language model asked it as a reader who never heard of
	// the things in the story, and not research.
	Newcomer bool    `json:"newcomer,omitempty"`
	Finds    []Found `json:"finds"`
	// Answer is the place of the find that answers it, counted from 1, and 0
	// for none.
	Answer int `json:"answer"`
}

// Found is a sentence of the memory.
type Found struct {
	Words string `json:"words"`
	Head  string `json:"head,omitempty"`
	Page  string `json:"page"`
	Day   string `json:"day"`
}

const (
	// newcomerAsks is the most questions a newcomer has, and openAsks the most
	// of those research left open that are asked again.
	newcomerAsks = 4
	openAsks     = 3
)

const newcomerSystem = `You read a news story for readers who know Ethereum but never heard of the projects, people and terms in it.
Ask what such a reader has to know to follow the story and what it does not say: what a thing it names is, who a person is, what happened to them before, how large it is, how it works.
Each question names what it is about in full and is understood without the story. Ask nothing the story answers, nothing about the future and nothing every reader of news about Ethereum knows.`

// newcomer is what a newcomer to the story s would ask.
func (l *Lab) newcomer(ctx context.Context, s asked) ([]string, error) {
	var user strings.Builder
	fmt.Fprintf(&user, "The story: %s\n", s.story.Headline)
	for _, it := range s.items {
		fmt.Fprintf(&user, "\n%s\n%s\n", it.Title, runes.Prefix(it.Text, 1500))
	}
	var out struct {
		Questions []string `json:"questions"`
	}
	err := l.answer(ctx, stories.Ask{
		Name: "what a newcomer asks", System: newcomerSystem, User: runes.Prefix(user.String(), 6000), MaxTokens: 300,
		Schema: fmt.Sprintf(`{"type":"object","additionalProperties":false,"required":["questions"],"properties":{"questions":{"type":"array","maxItems":%d,"items":{"type":"string","minLength":8,"maxLength":160}}}}`, newcomerAsks),
	}, &out)
	return firstOf(out.Questions, newcomerAsks), err
}

// answers is the place of the find that answers question, 0 for none.
func (l *Lab) answers(ctx context.Context, question string, finds []sentence) (int, error) {
	if len(finds) == 0 {
		return 0, nil
	}
	var user strings.Builder
	user.WriteString("Sentences from a news archive, and a question. Which sentence answers the question? A sentence that is only about the same thing, or about another one, does not answer it. Give its number, or 0 when none answers.\n\n")
	for i, f := range finds {
		fmt.Fprintf(&user, "%d. %s\n", i+1, runes.Prefix(f.read(), 260))
	}
	fmt.Fprintf(&user, "\nQuestion: %s", question)
	var out struct {
		Answer int `json:"answer"`
	}
	err := l.answer(ctx, stories.Ask{
		Name: "which find answers", User: user.String(), MaxTokens: 20,
		Schema: fmt.Sprintf(`{"type":"object","additionalProperties":false,"required":["answer"],"properties":{"answer":{"type":"integer","minimum":0,"maximum":%d}}}`, len(finds)),
	}, &out)
	if out.Answer < 0 || out.Answer > len(finds) {
		return 0, errors.Join(err, fmt.Errorf("the language model named find %d of %d", out.Answer, len(finds)))
	}
	return out.Answer, err
}

// answer asks the language model a, and reads its answer into out.
func (l *Lab) answer(ctx context.Context, a stories.Ask, out any) error {
	text, err := l.Model(ctx, a)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), out); err != nil {
		return fmt.Errorf("the language model's answer to %s did not fit: %w", a.Name, err)
	}
	return nil
}

// fill is the card of s: its questions, and what m answers of them.
func (l *Lab) fill(ctx context.Context, s asked, m *recall) ([]Asked, []stories.Answer, error) {
	asks, err := l.newcomer(ctx, s)
	if err != nil {
		return nil, nil, err
	}
	var card []Asked
	for _, q := range asks {
		card = append(card, Asked{Question: q, Newcomer: true})
	}
	open := 0
	for _, q := range s.story.Found().Questions {
		if open < openAsks && q.OfStory() && !q.Reason && q.State != store.QuestionAnswered && q.State != store.QuestionAside {
			card = append(card, Asked{Question: q.Text})
			open++
		}
	}
	if len(card) == 0 {
		return nil, nil, nil
	}
	texts := make([]string, len(card))
	for i, q := range card {
		texts[i] = sentenceTask + q.Question
	}
	points, err := l.Embed(ctx, texts)
	if err != nil {
		return card, nil, err
	}
	if len(points) != len(texts) {
		return card, nil, fmt.Errorf("the embedding model gave %d points for %d questions", len(points), len(texts))
	}
	own := func(f sentence) bool {
		return f.story == s.story.ID || slices.ContainsFunc(s.items, func(it store.Item) bool { return it.ID == f.item || it.URL == f.page })
	}
	var answers []stories.Answer
	for i := range card {
		q := &card[i]
		finds := m.find(q.Question, points[i], own)
		q.Finds = make([]Found, len(finds))
		for k, f := range finds {
			q.Finds[k] = Found{Words: f.words, Head: f.head, Page: f.page, Day: f.day.Format("2006-01-02")}
		}
		if q.Answer, err = l.answers(ctx, q.Question, finds); err != nil {
			return card, nil, err
		}
		if q.Answer == 0 {
			continue
		}
		f := finds[q.Answer-1]
		if slices.ContainsFunc(answers, func(a stories.Answer) bool { return a.Fact.Quote == f.words }) {
			continue
		}
		before := f.head
		if f.read() == f.words {
			before = ""
		}
		answers = append(answers, stories.Answer{Question: q.Question, Fact: store.Fact{
			// The day goes with the sentence: a number of last week is no
			// number of today.
			Quote: f.words, Page: f.page, Kind: f.kind + " of " + f.day.Format("2 January 2006"), Before: before,
		}})
	}
	return card, answers, nil
}

// draftTwice drafts the story of c as Write does, and again with the answers of
// its card handed to it. The report carries both, so the user can compare them
// without being told which is which.
func draftTwice(ctx context.Context, l *Lab, s asked, _ Case) (Outcome, error) {
	o := Outcome{}
	made := l.memory == nil
	if made {
		// The points take minutes and ask nothing of the language model, so a
		// story of the user's does not wait for them.
		l.giveBack()
	}
	m, err := l.memorise(ctx)
	if err != nil {
		return o, err
	}
	if made {
		if err := l.take(ctx); err != nil {
			return o, err
		}
	}
	if made {
		o.Sentences, o.PointsMs = len(m.said), m.took.Milliseconds()
	}
	card, answers, err := l.fill(ctx, s, m.before(s.brief))
	o.Card = card
	if err != nil {
		return o, err
	}
	answered := 0
	for _, q := range card {
		if q.Answer > 0 {
			answered++
		}
	}
	o.Question = fmt.Sprintf("%d of %d questions answered", answered, len(card))
	for _, a := range answers {
		o.Answer = append(o.Answer, Said{Words: a.Fact.Quote, Page: a.Fact.Page})
	}
	if o.Came = Open; len(answers) == 0 {
		return o, nil
	}
	if o.Plain, err = l.Draft(ctx, s.brief, s.story, s.day); err != nil {
		return o, err
	}
	o.Carded, err = l.Draft(ctx, s.brief, stories.Handed(s.story, answers), s.day)
	o.Came = Told
	return o, err
}
