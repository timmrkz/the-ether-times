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

// The history has a line for what the note asks and a line for its answer,
// each a few words, and the page's sentence whole behind it. On 25 December
// 2026 a paragraph over two lines stood for the answer, and "this super long
// text is not an answer to a short question".
func TestAnAnswerHasALineInBrief(t *testing.T) {
	t.Parallel()
	const (
		asks  = "Who pays the fees?"
		long  = "Who pays the higher fees on Base this week, the traders, the bots or the people who send stablecoins?"
		quote = "Traders on decentralized exchanges paid about 70 % of the fees on Base."
	)
	for name, c := range map[string]struct {
		question, answer string
		want             store.Short
		state            string
		failed           bool
	}{
		"in brief":                      {asks, `{"q1":{"from":1,"asked":"Who pays?","answer":"DEX traders, 70 % of fees."}}`, store.Short{Answer: "DEX traders, 70 % of fees", Fact: 1}, store.QuestionAnswered, false},
		"a long question":               {long, `{"q1":{"from":1,"asked":"Who pays the higher fees?","answer":"DEX traders"}}`, store.Short{Asked: "Who pays the higher fees?", Answer: "DEX traders", Fact: 1}, store.QuestionAnswered, false},
		"a number no sentence states":   {asks, `{"q1":{"from":1,"asked":"","answer":"DEX traders, 90 % of fees"}}`, store.Short{Fact: 1}, store.QuestionAnswered, true},
		"no sentence answers it":        {asks, `{"q1":{"from":0,"asked":"","answer":"DEX traders"}}`, store.Short{}, store.QuestionUnfound, false},
		"a sentence that is not there":  {asks, `{"q1":{"from":7,"asked":"","answer":"DEX traders"}}`, store.Short{}, store.QuestionAnswered, true},
		"no line for it":                {asks, `{}`, store.Short{}, store.QuestionAnswered, true},
		"an answer that does not parse": {asks, `DEX traders`, store.Short{}, store.QuestionAnswered, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := &state{headline: "Fees on Base double", res: &store.Research{
				Facts:     []store.Fact{{ID: 1, Quote: quote, Page: "https://base.example"}},
				Questions: []store.Question{{ID: 1, Text: c.question, Note: true, State: store.QuestionAnswered, Answer: []int{1}}},
			}}
			asked := 0
			r := Run{Model: func(_ context.Context, a stories.Ask) (string, error) {
				asked++
				if !strings.Contains(a.User, "q1: "+c.question+"\n1. \""+quote+"\"\n") {
					t.Errorf("the ask does not name the question and its sentence:\n%s", a.User)
				}
				return c.answer, nil
			}}
			var counts Counts
			if err := r.shorten(context.Background(), st, &counts); err != nil {
				t.Fatal(err)
			}
			q := st.res.Questions[0]
			if q.Short != c.want || q.State != c.state || counts.ShortFailed != c.failed {
				t.Errorf("the question has %+v, state %q, failed %v, want %+v, %q, %v", q.Short, q.State, counts.ShortFailed, c.want, c.state, c.failed)
			}
			// What the model says answers nothing is no answer to a draft either.
			if told := len(stories.Answering(st.res, q)) > 0; told != (c.state == store.QuestionAnswered) {
				t.Errorf("the drafts are told an answer: %v, in state %q", told, c.state)
			}
			// A line found, or found to be none, is not asked for again.
			before := asked
			if err := r.shorten(context.Background(), st, &counts); err != nil {
				t.Fatal(err)
			}
			if again, once := asked > before, c.want.Fact != 0 || c.state == store.QuestionUnfound; again == once {
				t.Errorf("asked again: %v, with the line %+v", again, q.Short)
			}
		})
	}
}

// A stop ends the run there, and what it found stays.
func TestAStopWhileTheAnswersAreShortened(t *testing.T) {
	t.Parallel()
	st := &state{res: &store.Research{
		Facts:     []store.Fact{{ID: 1, Quote: "Traders pay."}},
		Questions: []store.Question{{ID: 1, Text: "Who pays?", Note: true, State: store.QuestionAnswered, Answer: []int{1}}},
	}}
	r := Run{Model: func(context.Context, stories.Ask) (string, error) { return "", context.Canceled }}
	if err := r.shorten(context.Background(), st, &Counts{}); !errors.Is(err, context.Canceled) || st.res.Questions[0].State != store.QuestionAnswered {
		t.Errorf("a stop gave %v and left the question %+v", err, st.res.Questions[0])
	}
}

// What joins the facts has its line in brief too, asked for once, and the
// run says it with the whole sentence.
func TestABridgeHasALineInBrief(t *testing.T) {
	t.Parallel()
	s, items, read := dataServiceStory()
	const brief = "EigenDA closes, six customers move"
	m := &model{note: eigenNotes, narrow: keepAll, plan: noPlan, bridges: bridgesOf(eigenBridge), short: func(user string) string {
		return shortLines(user, func(question string) (string, string) {
			if question != bridgeWords {
				t.Errorf("a bridge is asked for as %q", question)
			}
			return question, brief
		})
	}}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	want := store.Step{What: store.StepBridge, Words: bridgeWords, Found: true, Answer: eigenBridge, Short: brief, Link: items[0].URL, At: res.At}
	if !slices.Equal(res.Ran[0].Steps, []store.Step{noReason(res.At), want}) {
		t.Errorf("the run says %+v, want %+v", res.Ran[0].Steps, want)
	}
	s.Research = &res
	if _, _, err := run.Research(context.Background(), s, items); err != nil {
		t.Fatal(err)
	}
	if m.asks["short"] != 1 {
		t.Errorf("asked %d times for the same line", m.asks["short"])
	}
}
