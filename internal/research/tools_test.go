package research

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

const (
	metricVolume = "Weekly volume on Metric: $2.1 billion in the 7 days to 14 December 2026."
	metricPage   = "https://defillama.com/protocol/metric"
)

// lookups is a box of three tools for two names, and what was asked of them.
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
	box = &Toolbox{Names: names, Embed: near, Tools: []data.Tool{
		tool("trades", "How much volume an app had.", data.App, volume),
		tool("fees", "How much an app took in fees.", data.App, data.Answer{Outcome: data.Nothing}),
		tool("chain fees", "How much a chain took in fees.", data.Chain, data.Answer{Outcome: data.Nothing}),
	}}
	return box, near, func() []string {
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

// near stands in for the embedding model: a text lies near another where both
// speak of volume, or both of fees.
func near(_ context.Context, texts []string) ([][]float32, error) {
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

func said(text, url string) data.Answer {
	return data.Answer{Outcome: data.Said, Says: []data.Sentence{{Text: text, URL: url, By: "DefiLlama", Day: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), Numbers: store.NumbersIn(text, []store.Number{metricTraded})}}}
}

// metricTraded is the number of metricVolume, taken apart.
var metricTraded = store.Number{Of: "Metric", What: "volume on Metric", Much: "$2.1 billion", To: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), Days: 7}

// News of a post, with no number of a dashboard in it, has a question left open
// looked up: the tool that can answer it is asked, about the app the question
// names, before the web is. Its sentence is the answer, with its page, and which
// tool it was is a choice the app learns from, and Write is given it.
func TestAnyStorysOpenQuestionIsLookedUp(t *testing.T) {
	t.Parallel()
	s, items := story()
	box, points, asked := lookups(t, said(metricVolume, metricPage))
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` },
		again: func(user string) string {
			if strings.Contains(user, metricVolume) {
				return metricVolume
			}
			return ""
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
	if got := asked(); !slices.Equal(got, []string{"fees of metric", "trades of metric"}) {
		t.Errorf("the tools asked are %q", got)
	}
	if q := res.Questions[0]; q.State != store.QuestionAnswered || sought || len(res.Facts) != 1 || res.Facts[0].Quote != metricVolume || res.Facts[0].Page != clean(metricPage) {
		t.Errorf("the question is %+v with the facts %+v, the web asked %v", q, res.Facts, sought)
	}
	if got := res.Facts[0].Numbers; len(got) != 1 || got[0] != metricTraded {
		t.Errorf("the fact keeps the numbers %+v, want whose it is and its days", got)
	}
	chose = slices.DeleteFunc(chose, func(c store.Choice) bool { return c.Kind == store.ChoiceAnswers })
	if len(chose) != 1 || chose[0].Kind != store.ChoiceAsks || chose[0].About != store.AskedOf(s.ID, res.Questions[0]) || chose[0].Best != 1 || !slices.Equal(chose[0].Of, []string{"trades"}) {
		t.Errorf("the choice kept is %+v", chose)
	}
	// An answer nobody writes from is no answer: Write is handed the tool's
	// sentence, word for word.
	s.Research = &res
	of := map[string]store.Item{}
	for _, it := range items {
		of[it.ID] = it
	}
	if given := stories.DraftAsk(s, "", "", "", stories.Angles[:1], 60, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), of, nil, "", nil); !strings.Contains(given.User, metricVolume) {
		t.Errorf("Write was not given what the tool said:\n%s", given.User)
	}
}

// Whom a tool is asked about is what the question names, or what the headline
// does, and every tool that knows of it is asked. Where nothing they said is near
// to the question none of it is shown, and one that could not be read teaches
// nothing.
func TestAToolIsAskedOnlyWhatItMayKnow(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		headline, question string
		gives              data.Answer
		asked              string
		told, choices      int
	}{
		"named by the question":  {"News of a pool", "How much volume had Metric?", said(metricVolume, metricPage), "fees of metric, trades of metric", 1, 1},
		"named by the headline":  {"Metric opens a pool", "How much volume did it have?", said(metricVolume, metricPage), "fees of metric, trades of metric", 1, 1},
		"names nobody":           {"News of a pool", "How much volume did it have?", said(metricVolume, metricPage), "", 0, 0},
		"nothing the tools know": {"Metric opens a pool", "Who runs Metric?", said(metricVolume, metricPage), "fees of metric, trades of metric", 0, 0},
		"not read":               {"Metric opens a pool", "How much volume did it have?", data.Answer{Outcome: data.NotRead, Why: "busy"}, "fees of metric, trades of metric", 0, 0},
		"nothing there":          {"Metric opens a pool", "How much volume did it have?", data.Answer{Outcome: data.Nothing}, "fees of metric, trades of metric", 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			box, points, asked := lookups(t, c.gives)
			st := newState(&store.Research{}, store.Story{ID: "s", Headline: c.headline}, nil, nil, nil)
			run := Run{Embed: points, Tools: box}
			told := run.askTools(t.Context(), st, c.question, 4)
			st.toolAnswered(c.question, "")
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

// A tool that has nothing of whom a question is about is not asked, for a question or for why a story happened.
func TestAToolThatCannotHaveItIsNotAsked(t *testing.T) {
	t.Parallel()
	box, points, asked := lookups(t, said(metricVolume, metricPage))
	box.Tools[0].Has = func(data.Thing) bool { return false }
	st := newState(&store.Research{}, store.Story{ID: "s", Headline: "Metric opens a pool"}, nil, nil, nil)
	st.askReason()
	box.Tools[0].Explains = true
	run := Run{Embed: points, Tools: box}
	if told := run.askTools(t.Context(), st, "How much volume did it have?", 4); len(told)+run.lookUpWhy(t.Context(), st) > 0 || !slices.Equal(asked(), []string{"fees of metric"}) {
		t.Errorf("told %+v", told)
	}
}

// A tool that explains a change may read a chain for half a minute, so a question
// asks it only when hardly any lies nearer, and the others always.
func TestASlowToolIsAskedOnlyWhenItIsNear(t *testing.T) {
	t.Parallel()
	for question, want := range map[string]bool{"How much volume did it have?": false, "How much did it take in fees?": true} {
		box, points, asked := lookups(t, said(metricVolume, metricPage))
		volume, slow := box.Tools[0], box.Tools[1]
		slow.Name, slow.Explains = "slow", true
		slow.Ask = func(ctx context.Context, q data.Question) data.Answer {
			q.About.Key = "it, slowly"
			return volume.Ask(ctx, q)
		}
		box.Tools = []data.Tool{volume, volume, volume, slow}
		st := newState(&store.Research{}, store.Story{ID: "s", Headline: "Metric opens a pool"}, nil, nil, nil)
		run := Run{Embed: points, Tools: box}
		run.askTools(t.Context(), st, question, 4)
		if got := slices.Contains(asked(), "trades of it, slowly"); got != want {
			t.Errorf("%q asked the slow one: %v", question, got)
		}
	}
}

// Without the embedding model nobody is asked, and research goes on.
func TestWithoutTheEmbeddingModelNoToolIsAsked(t *testing.T) {
	t.Parallel()
	box, _, asked := lookups(t, said(metricVolume, metricPage))
	box.Tools[2].Explains = true
	st := newState(&store.Research{}, store.Story{ID: "s", Headline: "Arbitrum pays more fees than ever"}, nil, nil, nil)
	st.askReason()
	run := Run{Tools: box}
	if told := run.askTools(t.Context(), st, "How much volume did it have?", 4); len(told)+run.lookUpWhy(t.Context(), st) > 0 || len(asked()) > 0 {
		t.Error("a tool was asked")
	}
}

// A fault in a tool ends neither the app nor the research: it was not read.
func TestAFaultInAToolIsNoAnswer(t *testing.T) {
	t.Parallel()
	box, points, _ := lookups(t, data.Answer{})
	box.Tools[0].Ask = func(context.Context, data.Question) data.Answer { panic("it broke") }
	st := newState(&store.Research{}, store.Story{ID: "s", Headline: "Metric opens a pool"}, nil, nil, nil)
	run := Run{Embed: points, Tools: box}
	if told := run.askTools(t.Context(), st, "How much volume did it have?", 4); len(told) > 0 || st.tools.gave["trades | metric"].Outcome != data.NotRead {
		t.Errorf("told %+v of %+v", told, st.tools.gave)
	}
}

// What one tool gave is asked about whatever words it shares with the question: how
// many users a chain has is told as its addresses. Only a sentence the language
// model was shown teaches, so none where the story's own page had the answer
// before. A question that names an address keeps the name of the tool and nothing
// of the address.
func TestWhatAToolGaveIsShownForItsQuestion(t *testing.T) {
	t.Parallel()
	const question = "How many traders use it, 0x00000000219ab540356cBB839Cbe05303d7705Fa?"
	const words, elsewhere = "Active addresses on Metric: 40,000 on 14 December 2026.", "Metric has 40 traders, says its maker."
	for name, c := range map[string]struct {
		answer       string
		own, failed  bool
		unsure       bool
		open         bool
		choices, tak int
	}{
		"the tool has the answer":  {answer: words, choices: 1, tak: 1},
		"nobody has it":            {open: true, choices: 1},
		"nobody is sure":           {open: true, unsure: true, choices: 1, tak: -1},
		"another page has it":      {answer: elsewhere, choices: 1},
		"its own page has it":      {answer: elsewhere, own: true},
		"the model did not answer": {failed: true, open: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			box, points, _ := lookups(t, said(words, metricPage))
			box.Tools[0].Answers, box.Tools[0].Of = "How many use an address.", data.Address
			shown := false
			m := &model{again: func(user string) string {
				shown = shown || strings.Contains(user, words)
				return c.answer
			}}
			ask := m.ask
			if c.unsure {
				ask = func(context.Context, stories.Ask) (string, error) { return "[[0.4,0.3]]", nil }
			}
			if c.failed {
				ask = func(context.Context, stories.Ask) (string, error) { return "", errors.New("no answer") }
			}
			st := newState(&store.Research{Questions: []store.Question{{ID: 1, Text: question, Own: true, State: store.QuestionOpen}}}, store.Story{ID: "s", Headline: "Metric opens a pool"}, nil, nil, nil)
			st.had = []Page{{Link: "https://metric.example", Title: "Metric", Text: elsewhere}}
			st.near["https://metric.example"] = c.own
			run := Run{Model: ask, Embed: points, Tools: box}
			if run.lookUpOpen(t.Context(), st, againQuestions); len(st.had) != 2 {
				t.Fatal("no tool gave anything")
			}
			run.lookAgain(t.Context(), st, &Counts{}, againQuestions)
			if open := st.res.Questions[0].State == store.QuestionOpen; open != c.open {
				t.Errorf("the question is %+v", st.res.Questions[0])
			}
			if shown != (!c.own && !c.failed && !c.unsure) {
				t.Errorf("the model was shown what the tool gave: %v", shown)
			}
			chose := slices.DeleteFunc(st.chosen("s"), func(c store.Choice) bool { return c.Kind != store.ChoiceAsks })
			if len(chose) != c.choices {
				t.Fatalf("chose %+v", chose)
			}
			for _, got := range chose {
				if got.Best != c.tak || !slices.Equal(got.Of, []string{"trades"}) || !slices.Equal(got.Said, []string{store.Sentence{Words: words, Page: clean(metricPage)}.ID()}) {
					t.Errorf("chose %+v", got)
				}
			}
		})
	}
}

// Which tool to ask first is learned from whose sentences were the answer, and used
// only once that did better than nearness alone on answers of other briefs. Choices
// of another way of counting teach nothing.
func TestTheAppLearnsWhichToolAnswers(t *testing.T) {
	t.Parallel()
	// The tool nearest to the question is best where usual says so.
	briefs := func(n int, best int) [][]store.Choice {
		var out [][]store.Choice
		for i := range n {
			out = append(out, []store.Choice{
				{Kind: store.ChoiceAsks, Way: asksWay, Of: []string{"near", "good"}, Hints: [][]float64{{1, 1.2, -0.3}, {1, 1, 0.3}}, Best: best},
				{Kind: store.ChoiceAsks, Way: asksWay + 1, Of: []string{"near"}, Hints: [][]float64{{1, 1, 0}}, Best: 1},
				{Kind: store.ChoiceAsks, Way: asksWay, Of: []string{"unsure"}, Hints: [][]float64{{1, 1, 0}}, Best: -1},
				{Kind: store.ChoiceEvent, Way: asksWay, Of: []string{"x"}, Hints: [][]float64{{float64(i)}}},
			})
		}
		return out
	}
	for name, c := range map[string]struct {
		briefs [][]store.Choice
		first  int
		tried  int
	}{
		"nothing yet":                {nil, 0, 0},
		"too few answers":            {briefs(asksTried, 2), 0, 0},
		"it did better":              {briefs(asksTried+1, 2), 1, asksTried + 1},
		"nearness did as well":       {briefs(asksTried+1, 1), 0, asksTried + 1},
		"nobody answered a question": {briefs(asksTried+1, 0), 0, 0},
	} {
		a := AsksOf(c.briefs)
		if a.asked["unsure"] > 0 {
			t.Errorf("%s: what nobody was sure of taught something", name)
		}
		if got := first([][]float64{{1, 1.2, a.record("near")}, {1, 1, a.record("good")}}, a.speaks); got != c.first || a.Learned != (c.first == 1) || a.Tried != c.tried {
			t.Errorf("%s: number %d is first, after %+v", name, got, a)
		}
	}
	// Tools that never answer are asked on: only so can it show that they do.
	box, points, asked := lookups(t, said(metricVolume, metricPage))
	box.Learned = AsksOf(briefs(asksTried+1, 2))
	box.Learned.Weights.Usual = -50
	st := newState(&store.Research{}, store.Story{ID: "s", Headline: "Metric opens a pool"}, nil, nil, nil)
	if run := (Run{Embed: points, Tools: box}); len(run.askTools(t.Context(), st, "How much volume did it have?", 4)) != 1 || len(asked()) != 2 {
		t.Error("what was learned kept a tool from being asked")
	}
}

// A question about a day is asked of that day, and is not answered by what was read
// of today.
func TestAToolIsAskedOfTheDayInTheQuestion(t *testing.T) {
	t.Parallel()
	box, points, _ := lookups(t, data.Answer{})
	var got data.Question
	box.Tools[0].Ask = func(_ context.Context, q data.Question) data.Answer { got = q; return said(metricVolume, metricPage) }
	st := newState(&store.Research{}, store.Story{ID: "s", Headline: "Metric opens a pool"}, nil, nil, nil)
	st.tools.had = map[string]data.Answer{"trades | metric": {Outcome: data.Nothing}}
	run := Run{Embed: points, Tools: box, Now: func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) }}
	if told := run.askTools(t.Context(), st, "How much volume did it have on 5 December?", 4); len(told) != 1 || !got.From.IsZero() || !got.To.Equal(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("told %+v, asked %+v", told, got)
	}
}

// Why a number moved is asked of the days it is about, also where the story is
// researched later. Of a number of yesterday a tool is asked as of any other.
func TestWhyIsAskedOfTheDaysOfTheStorysNumber(t *testing.T) {
	t.Parallel()
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	for name, c := range map[string]struct{ of, want time.Time }{
		"three days before": {day(11), day(11)},
		"yesterday":         {day(13), time.Time{}},
		"no number":         {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			box, points, _ := lookups(t, data.Answer{})
			var got []data.Question
			box.Tools[0].Explains = true
			box.Tools[0].Ask = func(_ context.Context, q data.Question) data.Answer {
				got = append(got, q)
				return said(metricVolume, metricPage)
			}
			item := store.Item{ID: "i", URL: "https://metric.example/pool", Title: "Metric opens a pool"}
			if !c.of.IsZero() {
				item.Numbers = []store.Number{{Of: "Metric", Much: "$4 million", To: c.of}}
			}
			st := newState(&store.Research{}, store.Story{ID: "s", Headline: item.Title, Items: []string{"i"}}, []store.Item{item}, nil, nil)
			st.askReason()
			Run{Embed: points, Tools: box, Now: func() time.Time { return day(14).Add(12 * time.Hour) }}.lookUpWhy(t.Context(), st)
			if len(got) != 1 || !got[0].To.Equal(c.want) {
				t.Errorf("asked %+v, want once, of %s", got, c.want)
			}
		})
	}
}

// A line that lies near to every question is no better for one of them: what counts
// is how much nearer this question is than those before. And what a tool said counts
// beside what it says it can do, so the best of all of them comes first.
func TestAToolNearToEveryQuestionIsNotTheAnswer(t *testing.T) {
	t.Parallel()
	const fees = "Weekly fees of Metric: $1 million."
	for name, c := range map[string]struct{ line, sentence, first string }{
		"told apart by their lines":     {"How much volume an app had.", "", metricVolume},
		"told apart by what they said":  {"", metricVolume, metricVolume},
		"neither is nearer than usual":  {"", "", ""},
		"the other is nearer than that": {"", fees, fees},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			box, _, asked := lookups(t, said(metricVolume, metricPage))
			ask := box.Tools[1].Ask
			box.Tools[1].Ask = func(ctx context.Context, q data.Question) data.Answer { ask(ctx, q); return said(fees, metricPage) }
			points := func(_ context.Context, texts []string) ([][]float32, error) {
				var out [][]float32
				for _, text := range texts {
					switch {
					case text == c.line || text == c.sentence:
						out = append(out, []float32{0, 1, 0})
					case strings.Contains(text, "How much volume did"):
						out = append(out, []float32{0.7, 0.5, 0})
					case strings.Contains(text, "earlier"):
						out = append(out, []float32{0.7, 0.1, 0})
					default:
						out = append(out, []float32{1, 0, 0})
					}
				}
				return out, nil
			}
			box.Embed = points
			st := newState(&store.Research{}, store.Story{ID: "s", Headline: "Metric opens a pool"}, nil, nil, nil)
			learned := &Learned{}
			for i := range fewestUsual {
				learned.Questions = append(learned.Questions, fmt.Sprintf("An earlier question, %d?", i))
			}
			run := Run{Embed: points, Tools: box, Learned: learned}
			told := run.askTools(t.Context(), st, "How much volume did it have?", 1)
			if len(asked()) != 2 || (len(told) > 0) != (c.first != "") || len(told) > 0 && told[0].Text != c.first {
				t.Errorf("told %+v, want %q", told, c.first)
			}
		})
	}
}

// The questions a story raised are what the next briefs know a usual one by, not
// what the user's note asks.
func TestTheQuestionsOfBriefsAreKeptAsUsual(t *testing.T) {
	t.Parallel()
	b := store.Brief{ID: "2026-12-10", Stories: []store.Story{{ID: "a", Research: &store.Research{Questions: []store.Question{
		{ID: 1, Text: "Who runs it?", Own: true}, {ID: 2, Text: "Mine", Note: true}, {ID: 3, Text: "Who runs it?", Own: true},
	}}}}}
	if got := learnedOf([]lesson{lessonOf(b)}, lesson{}, day).Questions; !slices.Equal(got, []string{"Who runs it?"}) {
		t.Errorf("the usual questions are %q", got)
	}
}

// Why a story happened is asked of the tools that explain a change, of news of a
// post as of a number a dashboard gave: what one says is read like a page, and is
// the reason only once the checks of a reason hold it. What was read behind the
// story's own number is not asked for again, and news that only names a chain asks
// nobody who moved it. Who bought half a billion dollars of a fund was looked up
// only for a finding until 29 December 2026.
func TestTheToolsSayWhyAStoryHappened(t *testing.T) {
	t.Parallel()
	const reason = "Metric: one account made 51 % of the rise of its volume in the week to 14 December 2026."
	const own, account = "https://news.example/metric", "https://etherscan.io/token/0x1"
	for _, c := range []struct {
		name, kind, title string
		had               map[string]data.Answer
		asked             []string
		why               bool
	}{
		{"a post", "post", "Metric has more volume than ever", nil, []string{"trades of metric, who"}, true},
		{"a number of a dashboard", "finding", "Metric up 51 % in weekly volume", nil, []string{"trades of metric, who"}, true},
		{"what was read already", "finding", "Metric up 51 % in weekly volume", map[string]data.Answer{"who traded | metric": said(reason, account)}, nil, true},
		{"a chain busier than usual", "post", "Arbitrum pays more fees than ever", nil, []string{"chain fees of arbitrum, who"}, false},
		{"something on a chain", "post", "A wallet opens on Arbitrum", nil, nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			box, points, asked := lookups(t, said(metricVolume, metricPage))
			trades, fees := box.Tools[0], box.Tools[2]
			explains := func(like data.Tool, name string, gives data.Answer) data.Tool {
				ask := like.Ask
				like.Name, like.Explains = name, true
				like.Ask = func(ctx context.Context, q data.Question) data.Answer {
					q.About.Key += ", who"
					ask(ctx, q)
					return gives
				}
				return like
			}
			gives := said(reason, account)
			if c.had != nil {
				gives = data.Answer{Outcome: data.Nothing}
			}
			box.Tools = append(box.Tools, explains(trades, "who traded", gives), explains(fees, "who paid", data.Answer{Outcome: data.Nothing}))
			it := store.Item{ID: "a", Kind: c.kind, URL: own, Title: c.title, Text: c.title + ".", At: day}
			m := &model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` },
				why: func(user string) string {
					if !strings.Contains(user, reason) {
						return `{"why":[]}`
					}
					return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}`
				},
				tied: tiedBy(reason, "one account made 51 % of the rise", "Metric's volume rose because one account made 51 % of the rise.")}
			run := Run{Model: m.ask, Embed: points, Tools: box, Now: func() time.Time { return day }, Read: pages{own: {Text: it.Text}}.read,
				Numbers: func(context.Context, store.Item) data.Behind { return data.Behind{Gave: c.had} }}
			res, _, err := run.Research(t.Context(), store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it})
			if err != nil {
				t.Fatal(err)
			}
			if got := asked(); !slices.Equal(got, c.asked) {
				t.Errorf("the tools asked are %q, want %q", got, c.asked)
			}
			if why, ok := res.Why(); ok != c.why || ok && (why.Quote != reason || why.Page != account) {
				t.Errorf("the reason is %+v of the facts %+v", why, res.Facts)
			}
		})
	}
}

// What a dashboard says behind a finding keeps the parts of its numbers, on a page
// of its own and on the finding's own page alike.
func TestThePagesBehindANumberKeepItsParts(t *testing.T) {
	t.Parallel()
	it := store.Item{ID: "a", Kind: "finding", URL: metricPage, Title: "Metric up", Text: "Metric is up."}
	for _, page := range []string{metricPage, "https://defillama.com/chain/other"} {
		m := &model{plan: noPlan, narrow: keepAll, note: func(user string) string {
			if strings.Contains(user, metricVolume) {
				return `{"facts":[{"quote":"` + metricVolume + `"}],"links":[],"note":"a page"}`
			}
			return `{"facts":[],"links":[],"note":"nothing"}`
		}}
		run := Run{Model: m.ask, Read: pages{}.read, Numbers: func(context.Context, store.Item) data.Behind {
			return data.Behind{Pages: []store.Linked{{URL: page, Title: "Metric", Text: metricVolume, Numbers: []store.Number{metricTraded}}}}
		}}
		res, _, err := run.Research(t.Context(), store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it})
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(res.Facts, func(f store.Fact) bool { return strings.Contains(f.Quote, "$2.1 billion") })
		if i < 0 || !slices.Equal(res.Facts[i].Numbers, []store.Number{metricTraded}) {
			t.Errorf("%s: the facts are %+v, want the volume with its parts", page, res.Facts)
		}
	}
}

// Everything the tools were asked beside the first pages reaches its question, however
// many there were, and those raised since are asked too.
func TestWhatTheToolsSayReachesEveryQuestion(t *testing.T) {
	t.Parallel()
	box, points, _ := lookups(t, said(metricVolume, metricPage))
	st := newState(&store.Research{}, store.Story{ID: "s", Headline: "Metric opens a pool"}, nil, nil, nil)
	ask := func(from, to int) {
		for i := from; i <= to; i++ {
			st.res.Questions = append(st.res.Questions, store.Question{ID: i, Text: fmt.Sprintf("How much volume did Metric have on %d December?", i), Own: true, State: store.QuestionOpen})
		}
	}
	reached := func() (n int) {
		for _, q := range st.res.Questions {
			if len(st.untold(q.Text)) > 0 {
				n++
			}
		}
		return n
	}
	run := Run{Embed: points, Tools: box}
	ask(1, againQuestions)
	heard, stop := run.askToolsAhead(t.Context(), st)
	defer stop()
	heard()
	ask(againQuestions+1, 2*againQuestions+1)
	if run.lookUpOpen(t.Context(), st, 0); reached() != againQuestions {
		t.Errorf("%d questions have what the tools said, want the %d asked", reached(), againQuestions)
	}
	if run.lookUpOpen(t.Context(), st, againQuestions); reached() != 2*againQuestions {
		t.Errorf("%d questions have what the tools said, want %d more", reached(), againQuestions)
	}
}

// Nobody waits for a tool to say why once a page did.
func TestNobodyWaitsForWhyOnceAPageSaidIt(t *testing.T) {
	t.Parallel()
	box, points, _ := lookups(t, data.Answer{Outcome: data.Nothing})
	asked := make(chan struct{})
	box.Tools = append(box.Tools, data.Tool{Name: "blocks", Answers: "Who moved the volume.", Of: data.App, Explains: true, Ask: func(ctx context.Context, _ data.Question) data.Answer {
		close(asked)
		<-ctx.Done()
		return data.Answer{Outcome: data.NotRead}
	}})
	var told []string
	box.Told = func(tool string, _ data.Answer, _ time.Duration) { told = append(told, tool) }
	st := newState(&store.Research{Questions: []store.Question{{ID: 1, Text: "Why did the volume of Metric rise?", Reason: true, State: store.QuestionOpen}}}, store.Story{ID: "s", Headline: "Metric's volume doubles"}, nil, nil, nil)
	heard, stop := Run{Embed: points, Tools: box}.askToolsAhead(t.Context(), st)
	defer stop()
	<-asked
	st.res.Questions[0].State = store.QuestionAnswered
	heard()
	if len(told) > 0 {
		t.Errorf("%q counts as not read, though nobody waited for it", told)
	}
}
