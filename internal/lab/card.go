package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"ethertimes/engine/runes"
	"ethertimes/internal/research"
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

// Found is a sentence of the memory, and where it is from. Only the one that
// answers keeps its words: the others are of posts whose words the app forgets.
type Found struct {
	Words string `json:"words,omitempty"`
	Page  string `json:"page"`
	From  string `json:"from"`
}

const (
	// newcomerAsks is the most questions a newcomer has, and openAsks the most
	// of those research left open that are asked again.
	newcomerAsks = 4
	openAsks     = 3
)

// newcomerSystem names the kinds of question, as an archive of news can answer
// them. Told only of a reader who never heard of the projects, people and terms
// of the story, the model asked what the Ethereum Foundation is, and told to ask
// what the story does not say, which criteria a rule will have. With the kinds
// it asked what BOOSTRY, EthBench and Titan Builder are.
const newcomerSystem = `You read a news story for people who follow Ethereum every day. They know its general terms, its large organisations and how a blockchain works, so never ask what those are.
An archive of earlier news will be asked your questions. Ask only of these kinds, about the lesser known projects, companies, people and products the story names, and about the thing it is of:
- What is it, or who is it?
- What happened to it before?
- How large is it, or how large was it before?
- Why did it come to this?
Each question names in full what it is about and is understood without the story. Ask nothing the story answers, no detail of the story itself, and nothing about what comes next. Fewer questions are better than weak ones.`

// newcomer is what a newcomer to the story s would ask.
func (l *Lab) newcomer(ctx context.Context, s asked) ([]string, error) {
	var user strings.Builder
	fmt.Fprintf(&user, "The story: %s\n", s.story.Headline)
	for _, it := range s.items {
		fmt.Fprintf(&user, "\n%s\n%s\n", it.Title, runes.Prefix(it.Text, 1500))
	}
	out, err := ask[struct {
		Questions []string `json:"questions"`
	}](ctx, l, stories.Ask{
		Name: "what a newcomer asks", System: newcomerSystem, User: runes.Prefix(user.String(), 6000), MaxTokens: 300,
		Schema: fmt.Sprintf(`{"type":"object","additionalProperties":false,"required":["questions"],"properties":{"questions":{"type":"array","maxItems":%d,"items":{"type":"string","minLength":8,"maxLength":160}}}}`, newcomerAsks),
	})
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
	out, err := ask[struct {
		Answer int `json:"answer"`
	}](ctx, l, stories.Ask{
		Name: "which find answers", User: user.String(), MaxTokens: 20,
		Schema: fmt.Sprintf(`{"type":"object","additionalProperties":false,"required":["answer"],"properties":{"answer":{"type":"integer","minimum":0,"maximum":%d}}}`, len(finds)),
	})
	if out.Answer < 0 || out.Answer > len(finds) {
		return 0, errors.Join(err, fmt.Errorf("the language model named find %d of %d", out.Answer, len(finds)))
	}
	if out.Answer > 0 && !mentionsAny(finds[out.Answer-1].read(), about(question)) {
		return 0, err
	}
	return out.Answer, err
}

// mentionsAny says text names one of names, or there are none.
func mentionsAny(text string, names []string) bool {
	return len(names) == 0 || slices.ContainsFunc(names, func(n string) bool { return research.Mentions(text, n) })
}

// about is who and what question names: its words with a capital that stand
// together, but for its first. An answer has to name one of them. The language
// model took a sentence on Figure-Agora for what Project Agorá is and one on
// the Geth GigaGas Builder for what Titan Builder is: of the 9 answers it named
// to 38 questions on 9 stories, 3 were about another thing, and none of the 3
// named the one asked about. This leaves out 1 of the other 6, and 2 of 17 right
// ones to questions asked by hand. Ethereum counts only where a question names
// nothing else.
func about(question string) []string {
	var names []string
	var name []string
	end := func() {
		for len(name) > 0 && name[len(name)-1] == "of" {
			name = name[:len(name)-1]
		}
		if len(name) > 0 {
			names = append(names, strings.Join(name, " "))
		}
		name = nil
	}
	for i, w := range strings.Fields(question) {
		bare := strings.TrimFunc(w, unicode.IsPunct)
		bare = strings.TrimSuffix(strings.TrimSuffix(bare, "'s"), "’s")
		switch {
		case i > 0 && strings.ContainsFunc(bare, unicode.IsUpper), bare == "of" && len(name) > 0:
			if strings.HasPrefix(w, "(") {
				end()
			}
			name = append(name, bare)
		default:
			end()
		}
		if strings.ContainsAny(w[len(w)-1:], ",;:?)") {
			end()
		}
	}
	end()
	others := slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == "Ethereum" || n == "ETH" })
	if len(others) > 0 {
		return others
	}
	return names
}

// ask asks the model a, whose answer is a T.
func ask[T any](ctx context.Context, l *Lab, a stories.Ask) (T, error) {
	parse := func(answer string) (v T, err error) {
		err = json.Unmarshal([]byte(strings.TrimSpace(answer)), &v)
		return v, err
	}
	var v T
	text, err := l.Model(ctx, stories.Fitted(a, 1, parse))
	if err != nil {
		return v, err
	}
	if v, err = parse(text); err != nil {
		return v, fmt.Errorf("the language model's answer did not fit, %s: %w", a.Name, err)
	}
	return v, nil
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
			q.Finds[k] = Found{Page: f.page, From: f.from}
		}
		if q.Answer, err = l.answers(ctx, q.Question, finds); err != nil {
			return card, nil, err
		}
		if q.Answer == 0 {
			continue
		}
		f := finds[q.Answer-1]
		q.Finds[q.Answer-1].Words = f.read()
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
			Quote: f.words, Page: f.page, Kind: f.from, Before: before,
		}})
	}
	return card, answers, nil
}

// draftTwice drafts the story of c as Write does, and again with the answers of
// its card handed to it, one to a draft, see stories.Editor.Trial. The report
// carries both, and whoever wrote the test lays them side by side for the user,
// each draft that was given an answer beside the one of the same angle without.
// The page says how many questions were answered and no answer, which would
// tell the drafts apart.
func draftTwice(ctx context.Context, l *Lab, s asked, _ Case) (Outcome, error) {
	o := Outcome{}
	made := l.Memory.made()
	if !made {
		// The points take minutes and ask nothing of the language model, so a
		// story of the user's does not wait for them.
		l.giveBack()
	}
	if err := l.memorise(ctx, s.last); err != nil {
		return o, err
	}
	if !made {
		if err := l.take(ctx); err != nil {
			return o, err
		}
		o.Sentences, o.PointsMs = len(l.Memory.said), l.Memory.took.Milliseconds()
	}
	card, answers, err := l.fill(ctx, s, l.Memory.before(s.brief))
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
	if o.Came = Open; len(answers) == 0 {
		return o, nil
	}
	if o.Plain, err = l.Draft(ctx, s.brief, s.story, s.day, nil); err != nil {
		return o, err
	}
	o.Carded, err = l.Draft(ctx, s.brief, s.story, s.day, answers)
	o.Came = Told
	return o, err
}
