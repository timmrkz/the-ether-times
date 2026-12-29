package research

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
)

const (
	metricVolume = "Weekly volume on Metric: $2.1 billion in the 7 days to 14 December 2026."
	metricPage   = "https://defillama.com/protocol/metric"
)

// lookups is a box of three tools for two names, and what was asked of them.
// points stands in for the embedding model: a text is near another where both
// speak of volume, or both of fees.
func lookups(t *testing.T, volume data.Answer) (box *Toolbox, points func(context.Context, []string) ([][]float32, error), asked func() []string) {
	t.Helper()
	names, err := data.ReadNames([]byte(`{"chains":{"arbitrum":{"name":"Arbitrum One","name_short":"Arbitrum","deployment":"PROD"}}}`),
		[]byte(`{"protocols":[{"name":"Metric","category":"Dexs","tvl":36000000}]}`))
	if err != nil {
		t.Fatal(err)
	}
	calls := make(chan string, 20)
	tool := func(name, answers, of string, gives data.Answer) data.Tool {
		return data.Tool{Name: name, Answers: answers, Of: of, Ask: func(_ context.Context, q data.Question) data.Answer {
			calls <- name + " of " + q.About.Key
			return gives
		}}
	}
	box = &Toolbox{Names: names, Tools: []data.Tool{
		tool("trades", "How much volume an app had.", data.App, volume),
		tool("fees", "How much an app took in fees.", data.App, data.Answer{Outcome: data.Nothing}),
		tool("chain fees", "How much a chain took in fees.", data.Chain, data.Answer{Outcome: data.Nothing}),
	}}
	points = func(_ context.Context, texts []string) ([][]float32, error) {
		var out [][]float32
		for _, text := range texts {
			p := []float32{0, 0, 1}
			switch {
			case strings.Contains(text, "volume"):
				p = []float32{1, 0, 0}
			case strings.Contains(text, "fees"):
				p = []float32{0, 1, 0}
			}
			out = append(out, p)
		}
		return out, nil
	}
	return box, points, func() []string {
		var got []string
		for {
			select {
			case c := <-calls:
				got = append(got, c)
			default:
				slices.Sort(got)
				return got
			}
		}
	}
}

func said(text, url string) data.Answer {
	return data.Answer{Outcome: data.Said, Says: []data.Sentence{{Text: text, URL: url, By: "DefiLlama", Day: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)}}}
}

// News of a post, with no number of a dashboard in it, has a question left open
// looked up: the tool that can answer it is asked, about the app the question
// names, before the web is. Its sentence is the answer, with its page, and which
// tool it was is a choice the app learns from.
func TestAnyStorysOpenQuestionIsLookedUp(t *testing.T) {
	t.Parallel()
	s, items := story()
	box, points, asked := lookups(t, said(metricVolume, metricPage))
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` },
		again: func(user string) string {
			for l := range strings.Lines(user) {
				var n int
				if _, err := fmt.Sscanf(l, "%d.", &n); err == nil && strings.Contains(l, metricVolume) {
					return fmt.Sprintf(`{"q1":{"from":%d,"says":"$2.1 billion in the 7 days","answers":"yes"}}`, n)
				}
			}
			return `{}`
		}}
	var chose []store.Choice
	sought := false
	run := Run{Model: m.ask, Read: pages{}.read, Embed: points, Tools: box, Chose: func(c []store.Choice) { chose = c },
		Seek: func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
			sought = sought || slices.ContainsFunc(open, func(q store.Question) bool { return q.ID == 1 })
			return nil
		}}
	s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: "How much volume does Metric have?", Own: true, State: store.QuestionOpen}}}
	res, _, err := run.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if got := asked(); !slices.Equal(got, []string{"trades of metric"}) {
		t.Errorf("the tools asked are %q", got)
	}
	if q := res.Questions[0]; q.State != store.QuestionAnswered || sought || len(res.Facts) != 1 || res.Facts[0].Quote != metricVolume || res.Facts[0].Page != clean(metricPage) {
		t.Errorf("the question is %+v with the facts %+v, the web asked %v", q, res.Facts, sought)
	}
	if len(chose) != 1 || chose[0].Kind != store.ChoiceAsks || chose[0].About != s.ID+"/1" || chose[0].Best != 1 || !slices.Equal(chose[0].Of, []string{"trades | metric"}) {
		t.Errorf("the choice kept is %+v", chose)
	}
}

// Whom a tool is asked about is what the question names, or what the headline
// does. A question no tool is near to asks none, and one that could not be read
// is no answer and teaches nothing.
func TestAToolIsAskedOnlyWhatItMayKnow(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		headline, question string
		gives              data.Answer
		asked              string
		told, choices      int
	}{
		"named by the question":  {"News of a pool", "How much volume had Metric?", said(metricVolume, metricPage), "trades of metric", 1, 1},
		"named by the headline":  {"Metric opens a pool", "How much volume did it have?", said(metricVolume, metricPage), "trades of metric", 1, 1},
		"names nobody":           {"News of a pool", "How much volume did it have?", said(metricVolume, metricPage), "", 0, 0},
		"nothing the tools know": {"Metric opens a pool", "Who runs Metric?", said(metricVolume, metricPage), "", 0, 0},
		"not read":               {"Metric opens a pool", "How much volume did it have?", data.Answer{Outcome: data.NotRead, Why: "busy"}, "trades of metric", 0, 0},
		"nothing there":          {"Metric opens a pool", "How much volume did it have?", data.Answer{Outcome: data.Nothing}, "trades of metric", 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			box, points, asked := lookups(t, c.gives)
			st := newState(&store.Research{}, store.Story{ID: "s", Headline: c.headline}, nil, nil, nil)
			run := Run{Embed: points, Tools: box}
			told := run.askTools(t.Context(), st, c.question, 4)
			if got := strings.Join(asked(), ", "); len(told) != c.told || got != c.asked || len(st.chosen("s")) != c.choices {
				t.Errorf("asked %q, told %+v, chose %+v", got, told, st.chosen("s"))
			}
			// Asked once more, no tool is.
			if run.askTools(t.Context(), st, c.question, 4); len(asked()) > 0 {
				t.Error("a tool was asked twice in one run")
			}
		})
	}
}

// A tool whose sentences were hardly ever the answer is asked no more, though it
// lies as near to the question as one whose were, and choices of another way of
// counting teach nothing.
func TestTheAppLearnsWhichToolAnswers(t *testing.T) {
	t.Parallel()
	var chosen []store.Choice
	for i := range 60 {
		chosen = append(chosen, store.Choice{Kind: store.ChoiceAsks, Way: asksWay, Of: []string{"good | a", "bad | a"}, Hints: [][]float64{{0.62, 1, 0}, {0.62, 1, 0}}, Best: 1},
			store.Choice{Kind: store.ChoiceAsks, Way: asksWay + 1, Of: []string{"bad | a"}, Hints: [][]float64{{0.62, 1, 0}}, Best: 1},
			store.Choice{Kind: store.ChoiceEvent, Way: asksWay, Of: []string{"x"}, Hints: [][]float64{{float64(i)}}})
	}
	a := AsksOf(chosen)
	chance := func(tool string) float64 { return a.chance([]float64{0.62, 1, a.record(tool)}) }
	if chance("good") <= chance("new") || chance("new") <= chance("bad") {
		t.Errorf("the chances are good %.2f, new %.2f, bad %.2f", chance("good"), chance("new"), chance("bad"))
	}
	if none := AsksOf(nil); none.record("good") != 0 || none.chance([]float64{0.62, 1, 0}) != asksStart.Weights.Chance([]float64{0.62, 1, 0}) {
		t.Error("with nothing learned it does not start where it was fitted")
	}
}
