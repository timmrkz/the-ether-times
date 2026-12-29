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
	return data.Answer{Outcome: data.Said, Says: []data.Sentence{{Text: text, URL: url, By: "DefiLlama", Day: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)}}}
}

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
	told := run.askTools(t.Context(), st, "How much volume did it have?", 4)
	run.lookUpWhy(t.Context(), st, &Counts{})
	if len(told)+len(st.res.Facts) > 0 || !slices.Equal(asked(), []string{"fees of metric"}) {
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
	told := run.askTools(t.Context(), st, "How much volume did it have?", 4)
	run.lookUpWhy(t.Context(), st, &Counts{})
	if len(told)+len(st.res.Facts) > 0 || len(asked()) > 0 {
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
			if !run.lookUpOpen(t.Context(), st) {
				t.Fatal("no tool gave anything")
			}
			run.lookAgain(t.Context(), st, &Counts{}, againQuestions, false)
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
//
// Research again after a run that lost the reason has it again, though its page was
// read then and the file kept only who made a part of the rise: who made all of the
// rise of Invesco USTB was looked up twice that day, and no draft told it.
func TestTheToolsSayWhyAStoryHappened(t *testing.T) {
	t.Parallel()
	const reason = "Metric: one account made 51 % of the rise of its volume in the week to 14 December 2026."
	const lesser, ties = "Metric: another account made 28 % of the rise of its volume in the week to 14 December 2026.", "Metric: what DefiLlama counts as volume goes with what its accounts trade."
	const own, account = "https://news.example/metric", "https://etherscan.io/token/0x1"
	lost := func() *store.Research {
		return &store.Research{Runs: 1, Turns: 2,
			Ran:       []store.Ran{{Start: day.Add(-time.Hour)}},
			Facts:     []store.Fact{{ID: 9, Quote: lesser, Page: account, Kind: KindOf(account), Unnamed: []string{}}},
			Questions: []store.Question{{ID: 1, Text: "Why did this happen, and why now?", Reason: true, State: store.QuestionUnfound}},
			Trail:     []store.Read{{Link: account, Print: fingerprint(reason + "\n" + lesser + "\n" + ties), Facts: 2, Turn: 2, Run: 1}}}
	}
	rose := data.Change{Of: []string{"Metric"}, Counts: []string{data.CountsFees}, Way: 1, Days: 7}
	const weekly = "protocol-fees/metric"
	for _, c := range []struct {
		name, place, title string
		had                map[string]data.Answer
		asked              []string
		why                bool
		before             *store.Research
		other              bool
	}{
		{"a post", "", "Metric rises to more volume than ever", nil, []string{"trades of metric, who"}, true, nil, false},
		{"a post, once a run lost the reason", "", "Metric rises to more volume than ever", nil, []string{"trades of metric, who"}, true, lost(), false},
		{"a post on another number", "", "Metric's holders up 40 % in a week", nil, []string{"trades of metric, who"}, false, nil, false},
		{"a number, once a run lost the reason", weekly, "Metric up 51 % in a week", nil, []string{"trades of metric, who"}, true, lost(), false},
		{"a number of a dashboard", weekly, "Metric up 51 % in a week", nil, []string{"trades of metric, who"}, true, nil, false},
		{"a place on a board", "fees-list//Metric", "Metric climbs to 5th in fees", nil, []string{"trades of metric, who"}, true, nil, false},
		{"a number over a month", weekly, "Metric up 51 % in 30 days", nil, []string{"trades of metric, who"}, false, nil, false},
		{"what was read already", weekly, "Metric up 51 % in a week", map[string]data.Answer{"who traded | metric": explained(said(reason, account), rose)}, nil, true, nil, false},
		{"a chain busier than usual", "", "Arbitrum pays more fees than ever", nil, []string{"chain fees of arbitrum, who"}, false, nil, false},
		{"something on a chain", "", "A wallet opens on Arbitrum", nil, nil, false, nil, false},
		{"a number that went the other way", weekly, "Metric down 12 % in a week", nil, []string{"trades of metric, who"}, false, nil, false},
		{"other news of it", "", "Metric names a new auditor", nil, []string{"trades of metric, who"}, false, nil, true},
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
			gives.Says = append(gives.Says, data.Sentence{Text: lesser, URL: account, By: "the chain"}, data.Sentence{Text: ties, URL: account, By: "the chain", Ties: true})
			gives = explained(gives, rose)
			if c.had != nil {
				gives = data.Answer{Outcome: data.Nothing}
			}
			box.Tools = append(box.Tools, explains(trades, "who traded", gives), explains(fees, "who paid", data.Answer{Outcome: data.Nothing}))
			it := store.Item{ID: "a", Kind: "post", URL: own, Title: c.title, Text: c.title + ".", At: day}
			if c.place != "" {
				it.Kind, it.Place, it.About, it.Text = "finding", c.place, "Metric", "Metric: $5.4 million in the last 7 days, 5th of 16 on the board."
			}
			m := &model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` },
				why: func(user string) string {
					if !strings.Contains(user, reason) {
						return `{"why":[]}`
					}
					return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}`
				},
				tied: tiedBy(reason, "one account made 51 % of the rise", "Metric's volume rose because one account made 51 % of the rise."),
				// The check doubts the model's own sentence, as it did of every
				// fund tried. No draft is handed that one.
				odds: "[[0.19,0.61,0.2,0]]"}
			if c.place == "" || !c.why {
				// Of a post it is what decides, and of a wrong reason it was sure.
				m.odds = ""
			}
			if c.other || c.place != "" && c.why {
				// Of a number the values say it, whatever the model does.
				m.tied = func(string) string { return `{"fact":0,"cause":"","says":"","short":""}` }
			}
			run := Run{Model: m.ask, Embed: points, Tools: box, Now: func() time.Time { return day }, Read: pages{own: {Text: it.Text}}.read,
				Numbers: func(context.Context, store.Item) data.Behind { return data.Behind{Gave: c.had} }}
			res, _, err := run.Research(t.Context(), store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title, Research: c.before}, []store.Item{it})
			if err != nil {
				t.Fatal(err)
			}
			if got := asked(); !slices.Equal(got, c.asked) {
				t.Errorf("the tools asked are %q, want %q", got, c.asked)
			}
			if why, ok := res.Why(); ok != c.why || ok && (why.Quote != reason || why.Page != account) {
				t.Errorf("the reason is %+v of the facts %+v", why, res.Facts)
			}
			if slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return f.Quote == lesser && f.Joins != "" }) {
				t.Errorf("who made less of it is a reason too: %+v", res.Facts)
			}
			if c.had != nil || !c.why {
				return
			}
			// What ties it to the news goes with it, and the page is in the history.
			if why, _ := stories.ReasonToTell(&res); why.Before != ties {
				t.Errorf("before the reason stands %q, want %q", why.Before, ties)
			}
			if !slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == account && r.Run == res.Runs && r.Facts == 1 }) {
				t.Errorf("the history has no page of the lookup in run %d: %+v", res.Runs, res.Trail)
			}
			if again := slices.DeleteFunc(slices.Clone(res.Facts), func(f store.Fact) bool { return f.Quote != reason }); len(again) != 1 {
				t.Errorf("the reason stands %d times in the file", len(again))
			}
		})
	}
}

// explained is a, what a tool said, of the change c.
func explained(a data.Answer, c data.Change) data.Answer {
	for i := range a.Says {
		a.Says[i].Change = c
	}
	return a
}

// A reason a tool worked out stands in every later run on the same news: the run
// that asked the tool knew which change it explains, and the next one, once any
// page gave it a fact, held it to the check, which doubts it.
func TestAToolsReasonStaysInALaterRun(t *testing.T) {
	t.Parallel()
	const reason, account = "Metric: one account made 51 % of the rise.", "https://etherscan.io/token/0x1"
	it := store.Item{ID: "a", Kind: "finding", Place: "protocol-fees/metric", About: "Metric", URL: "https://news.example/metric", Title: "Metric up 51 % in a week", Text: "Metric: $5.4 million."}
	for _, c := range []struct {
		name, core string
		lead       string
		want       bool
	}{
		{"the same news", "", FromTool, true},
		{"another number since", "Metric down 9 % in a week", FromTool, false},
		{"a page's reason", "", whyLinked, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			res := store.Research{Runs: 2, Core: c.core,
				Questions: []store.Question{{ID: 1, Text: "Why?", Reason: true, State: store.QuestionAnswered, Answer: []int{1}}},
				Facts:     []store.Fact{{ID: 1, Quote: reason, Page: account, Joins: store.JoinsReason, Unnamed: []string{}}, {ID: 2, Quote: "Metric opened in Berlin.", Page: "https://news.example/2"}},
				Bridges:   []store.Bridge{{Words: reason, Page: account, Reason: true, Fact: 1}},
				Trail:     []store.Read{{Link: account, Run: 1, Facts: 1, Lead: &store.Lead{Why: c.lead}}}}
			s := store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}
			if res.Core == "" {
				res.Core = newState(&store.Research{}, s, []store.Item{it}, nil, nil).core
			}
			m := &model{tied: tiedBy(reason, "one account made 51 % of the rise", "Metric rose because one account made 51 % of the rise."), odds: "[[0.19,0.61,0.2,0]]"}
			counts := Counts{Facts: 1}
			if err := (Run{Model: m.ask}).findReason(t.Context(), newState(&res, s, []store.Item{it}, nil, nil), &counts); err != nil {
				t.Fatal(err)
			}
			if _, ok := stories.ReasonToTell(&res); ok != c.want || (counts.ReasonLost == "") != c.want {
				t.Errorf("the reason stands: %v, lost %q, want %v. The file has %+v", ok, counts.ReasonLost, c.want, res.Bridges)
			}
		})
	}
}
