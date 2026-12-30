package research

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"ethertimes/engine/reader"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// marking is a reading model that marks each of answers where a sentence has it, as sure
// as it stands there, and nothing it is sure of in every other.
func marking(answers map[string]float64) stories.Read {
	return func(_ context.Context, _ string, sentences []string) ([]reader.Mark, error) {
		out := make([]reader.Mark, len(sentences))
		for i, s := range sentences {
			out[i] = reader.Mark{To: 4, Sure: 0.01}
			for words, sure := range answers {
				if at := strings.Index(s, words); at >= 0 {
					out[i] = reader.Mark{From: at, To: at + len(words), Sure: sure}
				}
			}
		}
		return out, nil
	}
}

// The history has a line for what the note asks and a line for its answer,
// each a few words, and the page's sentence whole behind it. On 25 December
// 2026 a paragraph over two lines stood for the answer, and "this super long
// text is not an answer to a short question". No language model writes the line.
func TestAnAnswerHasALineInBrief(t *testing.T) {
	t.Parallel()
	const (
		asks   = "Who pays the fees?"
		long   = "Who pays the higher fees on Base this week, the traders, the bots or the people who send stablecoins?"
		quote  = "Traders on decentralized exchanges paid about 70 % of the fees on Base in the week that ended on Sunday."
		begins = "Traders on decentralized exchanges paid about 70 % of the …"
		other  = "Bots paid most of them."
		who    = "Traders on decentralized exchanges"
	)
	gone := func(context.Context, string, []string) ([]reader.Mark, error) { return nil, errors.New("gone") }
	few := func(context.Context, string, []string) ([]reader.Mark, error) {
		return []reader.Mark{{To: 4, Sure: 1}}, nil
	}
	for name, c := range map[string]struct {
		question string
		best     int
		mark     stories.Read
		want     store.Short
		state    string
		failed   bool
	}{
		"the words that answer":        {asks, 0, marking(map[string]float64{who: 0.9}), store.Short{Answer: who, Fact: 1}, store.QuestionAnswered, false},
		"more words than a line has":   {asks, 0, marking(map[string]float64{quote: 0.9}), store.Short{Answer: begins, Fact: 1}, store.QuestionAnswered, false},
		"the surest sentence":          {asks, 0, marking(map[string]float64{who: 0.4, "Bots": 0.9}), store.Short{Answer: "Bots", Fact: 2}, store.QuestionAnswered, false},
		"the one picked as its answer": {asks, 1, marking(map[string]float64{who: 0.4, "Bots": 0.9}), store.Short{Answer: who, Fact: 1}, store.QuestionAnswered, false},
		"a long question":              {long, 0, marking(map[string]float64{who: 0.9}), store.Short{Asked: "Who pays the higher fees on Base this week, the traders, the …", Answer: who, Fact: 1}, store.QuestionAnswered, false},
		"picked, and sure of no words": {asks, 1, marking(nil), store.Short{Answer: begins, Fact: 1}, store.QuestionAnswered, false},
		"sure of no words in any":      {asks, 0, marking(nil), store.Short{}, store.QuestionUnfound, false},
		"a short sentence, none sure":  {asks, 2, marking(nil), store.Short{Answer: other, Fact: 2}, store.QuestionAnswered, false},
		"no reading model":             {asks, 0, nil, store.Short{Answer: begins, Fact: 1}, store.QuestionAnswered, false},
		"it can't be asked":            {asks, 0, gone, store.Short{Answer: begins, Fact: 1}, store.QuestionAnswered, true},
		"it marks too few":             {asks, 0, few, store.Short{Answer: begins, Fact: 1}, store.QuestionAnswered, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := &state{headline: "Fees on Base double", res: &store.Research{
				Facts:     []store.Fact{{ID: 1, Quote: quote, Page: "https://base.example"}, {ID: 2, Quote: other, Page: "https://bots.example"}},
				Questions: []store.Question{{ID: 1, Text: c.question, Note: true, State: store.QuestionAnswered, Answer: []int{1, 2}, Best: c.best}},
			}}
			var counts Counts
			if err := (Run{Mark: c.mark}).shorten(t.Context(), st, &counts); err != nil {
				t.Fatal(err)
			}
			q := st.res.Questions[0]
			if q.Short != c.want || q.State != c.state || counts.ShortFailed != c.failed {
				t.Errorf("the question has %+v, state %q, failed %v, want %+v, %q, %v", q.Short, q.State, counts.ShortFailed, c.want, c.state, c.failed)
			}
			// What answers nothing is no answer to a draft either.
			if told := len(stories.Answering(st.res, q)) > 0; told != (c.state == store.QuestionAnswered) {
				t.Errorf("the drafts are told an answer: %v, in state %q", told, q.State)
			}
		})
	}
}

// Once the reading model is on the Mac, the next run has the words where the last had the
// start of the sentence.
func TestALineIsMadeAnewInEveryRun(t *testing.T) {
	t.Parallel()
	st := &state{res: &store.Research{
		Facts:     []store.Fact{{ID: 1, Quote: "Traders pay."}},
		Questions: []store.Question{{ID: 1, Text: "Who pays?", Note: true, State: store.QuestionAnswered, Answer: []int{1}}},
	}}
	for _, c := range []struct {
		mark stories.Read
		want string
	}{{nil, "Traders pay."}, {marking(map[string]float64{"Traders": 0.9}), "Traders"}} {
		if err := (Run{Mark: c.mark}).shorten(t.Context(), st, &Counts{}); err != nil {
			t.Fatal(err)
		}
		if got := st.res.Questions[0].Short.Answer; got != c.want {
			t.Errorf("the line is %q, want %q", got, c.want)
		}
	}
}

// A stop ends the run there, and what it found stays.
func TestAStopWhileTheAnswersAreShortened(t *testing.T) {
	t.Parallel()
	st := &state{res: &store.Research{
		Facts:     []store.Fact{{ID: 1, Quote: "Traders pay."}},
		Questions: []store.Question{{ID: 1, Text: "Who pays?", Note: true, State: store.QuestionAnswered, Answer: []int{1}}},
	}}
	ctx, stop := context.WithCancel(t.Context())
	r := Run{Mark: func(ctx context.Context, _ string, _ []string) ([]reader.Mark, error) {
		stop()
		return nil, ctx.Err()
	}}
	if err := r.shorten(ctx, st, &Counts{}); !errors.Is(err, context.Canceled) || st.res.Questions[0].State != store.QuestionAnswered {
		t.Errorf("a stop gave %v and left the question %+v", err, st.res.Questions[0])
	}
}

// Why it happened has its line in brief too, and the run says it with the page's whole
// sentence.
func TestTheReasonHasALineInBrief(t *testing.T) {
	t.Parallel()
	s, items, read, m, reason := eigenReason()
	const asks = "Why does Eigen Labs close EigenDA?"
	brief := strings.Join(strings.Fields(reason)[:3], " ")
	run := Run{Model: m.ask, Read: read.read, Mark: marking(map[string]float64{brief: 0.9}), Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	want := store.Step{What: store.StepReason, Words: asks, Found: true, Answer: reason, Short: brief, Link: items[0].URL, At: res.At}
	if !slices.Equal(res.Ran[0].Steps, []store.Step{want}) {
		t.Errorf("the run says %+v, want %+v", res.Ran[0].Steps, want)
	}
}
