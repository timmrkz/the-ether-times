package research

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
	"ethertimes/internal/weigh"
)

// What the app can look up, asked for a question that stayed open. A question
// names a chain, an app, an address or a transaction, and the tools whose own
// line says they can answer it are asked. Neither is a story of one kind asked
// more than one of another, nor does anybody say which question goes to which
// tool: that is a choice, see store.Choice, learned from which tool's sentence
// was taken as the answer before.
//
// Of the questions 18 briefs left open to 29 December 2026, 28 of the 108 of
// stories told from a number had an answer in one of them, and 4 of the 86 of
// news that names a chain or an app: most of those ask how something works.

// Toolbox is the tools, and the names by which a story says whom they are asked
// about.
type Toolbox struct {
	Tools []data.Tool
	Names data.Names
	// Embed is the embedding model for the lines of the tools and the questions
	// before, the same in every run, so what it gave is kept, see stories.Memo.
	Embed stories.Embed
	// Learned is what the choices before teach, see AsksOf.
	Learned Asks
	// Told hears how asking a tool ended and how long it took, for the log.
	Told func(tool string, gave data.Answer, took time.Duration)
}

const (
	// asksWay is the way the hints of a choice of tools are worked out, counted
	// up whenever one changes.
	asksWay = 1
	// asksMost is the most tools one question asks, and asksLeast the chance to
	// answer one needs to be asked. Of the 34 of those questions that a tool
	// could answer, 23 had one among those so asked, and one question in five
	// asked none.
	asksMost  = 3
	asksLeast = 0.01
	// whyLeast is how near a story has to come to the tools that explain a change
	// of a chain. Of 30 headlines of a dashboard's number that name a chain, 9 of
	// them of its transactions or its users, it takes those 9, and of 36 of news 6.
	whyLeast = 0.04
	// fewestUsual is the fewest questions that say what is usual, see usually.
	fewestUsual = 20
	// asksOf is how many chains and apps a story whose question names none is
	// taken to be about, those its headline names.
	asksOf = 2
	// askTime is the most the tools of one question take. Who bought into a fund
	// took 8 s, every number under one.
	askTime = 20 * time.Second
	// recordHeld is how many answers of the usual kind a tool's own are held to.
	recordHeld = 4
)

// asksStart is where the weights begin: of a tool's nearness to the question,
// against what is usual for it, and of its record. The first is fitted to 280
// questions of 20 briefs, marked by hand by which tool could answer them.
var asksStart = weigh.Start{
	Weights:   weigh.Weights{Of: []float64{1.33, 4}, Usual: -5.4},
	Spread:    []float64{1, 0.15},
	Pull:      8,
	HoldUsual: true,
}

// Asks is what the choices of tools before taught: what each hint is worth, and
// how often each tool was asked and its sentence taken.
type Asks struct {
	Weights       weigh.Weights
	asked, taken  map[string]int
	allAsked, all int
}

// asksBriefs is how many briefs, the newest, the app learns from which tool to
// ask, as many as it learns the events from.
const asksBriefs = 60

// Choices is where what was chosen is kept: the store.
type Choices interface {
	Briefs() ([]string, error)
	Choices(brief string) ([]store.Choice, error)
}

// AsksFrom is what the choices kept in st teach, see AsksOf.
func AsksFrom(st Choices) (Asks, error) {
	ids, err := st.Briefs()
	if err != nil {
		return Asks{}, err
	}
	var all []store.Choice
	for _, id := range ids[max(0, len(ids)-asksBriefs):] {
		chosen, err := st.Choices(id)
		if err != nil {
			return Asks{}, err
		}
		all = append(all, chosen...)
	}
	return AsksOf(all), nil
}

// AsksOf is what chosen teaches, the choices of every brief, the oldest first.
func AsksOf(chosen []store.Choice) Asks {
	a := Asks{asked: map[string]int{}, taken: map[string]int{}}
	var cases []weigh.Case
	for _, c := range chosen {
		if c.Kind != store.ChoiceAsks || c.Way != asksWay || len(c.Hints) != len(c.Of) {
			continue
		}
		for i, of := range c.Of {
			if len(c.Hints[i]) != len(asksStart.Spread) {
				continue
			}
			right := c.Best == i+1
			cases = append(cases, weigh.Case{Hints: c.Hints[i], Right: right})
			tool, _ := data.ToolAsked(of)
			a.asked[tool]++
			a.allAsked++
			if right {
				a.taken[tool]++
				a.all++
			}
		}
	}
	a.Weights = asksStart.Learn(cases)
	return a
}

// record is how much more often than any the sentences of tool were taken, held
// to the usual while it was hardly asked.
func (a Asks) record(tool string) float64 {
	if a.allAsked == 0 {
		return 0
	}
	usual := float64(a.all) / float64(a.allAsked)
	return (float64(a.taken[tool])+recordHeld*usual)/(float64(a.asked[tool])+recordHeld) - usual
}

func (a Asks) chance(hints []float64) float64 {
	if a.Weights.Of == nil {
		return asksStart.Weights.Chance(hints)
	}
	return a.Weights.Chance(hints)
}

// told is a sentence that may answer a question: its page, who says it, and the
// day it is of. It stands alone, so it names whose it is.
type told struct {
	Text, URL, By string
	Day           time.Time
}

// toolAsk is one tool asked about one thing.
type toolAsk struct {
	tool  data.Tool
	of    data.Thing
	hints []float64
}

func (a toolAsk) name() string { return data.AskedAs(a.tool.Name, a.of) }

// toolsAsked is what a run knows of the tools it asked: whom its story names, what
// each gave, and the choice each question was. had is what they would say that
// was read behind the story's own number, see data.Behind.
type toolsAsked struct {
	had     map[string]data.Answer
	ready   bool
	names   data.Names
	about   []data.Thing
	gave    map[string]data.Answer
	choices map[string]*store.Choice
	from    map[string]map[string]string
	order   []string
}

// askTools gives at most most sentences that may answer question, from the tools
// that could know, none where the question names nothing they know or none is
// near enough to it. Whoever takes one as the answer says so, see toolAnswered.
func (r Run) askTools(ctx context.Context, st *state, question string, most int) []told {
	if r.Tools == nil || r.Embed == nil || most < 1 || ctx.Err() != nil {
		return nil
	}
	box := r.Tools
	named := r.whom(st)
	a := &st.tools
	if a.choices[question] != nil {
		return nil
	}
	about := a.names.In(question)
	if len(about) == 0 {
		about = named[:min(len(named), asksOf)]
	}
	if len(about) == 0 {
		return nil
	}
	near, err := r.toolsNear(ctx, question)
	if err != nil {
		return nil
	}
	var picks []toolAsk
	for i, t := range box.Tools {
		for _, of := range about {
			if of.Kind == t.Of {
				picks = append(picks, toolAsk{t, of, []float64{near[i], box.Learned.record(t.Name)}})
			}
		}
	}
	slices.SortStableFunc(picks, func(x, y toolAsk) int {
		return cmp.Compare(box.Learned.chance(y.hints), box.Learned.chance(x.hints))
	})
	picks = picks[:min(len(picks), asksMost)]
	picks = slices.DeleteFunc(picks, func(p toolAsk) bool { return box.Learned.chance(p.hints) < asksLeast })
	if len(picks) == 0 {
		return nil
	}
	r.doing(StepPlanning, "")
	at, step := trace.Start(ctx, "ask the tools", trace.Int("tools", len(picks)))
	defer step.End(nil)
	r.askEach(at, st, question, picks)
	c := &store.Choice{Kind: store.ChoiceAsks, Way: asksWay, By: store.ChosenByModel, Sure: 1, At: r.now()}
	from := map[string]string{}
	var out []told
	for _, p := range picks {
		gave := a.gave[p.name()]
		// One that was not read says nothing of what it could answer.
		if gave.Outcome == data.NotRead {
			continue
		}
		c.Of, c.Hints = append(c.Of, p.name()), append(c.Hints, p.hints)
		for _, s := range gave.Says {
			from[s.Text] = p.name()
			out = append(out, told(s))
		}
	}
	if len(c.Of) == 0 {
		return nil
	}
	a.choices[question], a.from[question] = c, from
	a.order = append(a.order, question)
	return r.closestTold(ctx, question, out, most)
}

// whom is the chains, the apps, the addresses and the transactions the story of st
// names, those of its headline first.
func (r Run) whom(st *state) []data.Thing {
	a := &st.tools
	if !a.ready {
		names := r.Tools.Names.Written(func(word string) (small, capital int) {
			n := r.Archive.usage(word)
			return int(n.small), int(n.capital)
		})
		*a = toolsAsked{ready: true, had: a.had, names: names, about: names.In(st.headline), gave: map[string]data.Answer{}, choices: map[string]*store.Choice{}, from: map[string]map[string]string{}}
		// An address and a transaction are told by their digits, which a
		// headline hardly has.
		for _, t := range names.In(st.said) {
			if (t.Kind == data.Address || t.Kind == data.Transaction) && !slices.Contains(a.about, t) {
				a.about = append(a.about, t)
			}
		}
	}
	return a.about
}

// askEach asks each of picks what the run did not ask it yet, side by side.
func (r Run) askEach(ctx context.Context, st *state, question string, picks []toolAsk) {
	ctx, cancel := context.WithTimeout(ctx, askTime)
	defer cancel()
	gave, took := make([]*data.Answer, len(picks)), make([]time.Duration, len(picks))
	var wait sync.WaitGroup
	for i, p := range picks {
		if _, had := st.tools.gave[p.name()]; had {
			continue
		}
		if had, ok := st.tools.had[p.name()]; ok {
			gave[i] = &had
			continue
		}
		wait.Go(func() {
			defer func() {
				// One tool that goes wrong is one that was not read.
				if raised := recover(); raised != nil {
					gave[i] = &data.Answer{Outcome: data.NotRead, Why: "a fault: " + sources.Caught(raised).String()}
				}
			}()
			began := time.Now()
			got := p.tool.Ask(ctx, data.Question{Words: st.headline + "\n" + question, About: p.of})
			gave[i], took[i] = &got, time.Since(began)
		})
	}
	wait.Wait()
	for i, p := range picks {
		if gave[i] == nil {
			continue
		}
		st.tools.gave[p.name()] = *gave[i]
		if _, had := st.tools.had[p.name()]; !had && r.Tools.Told != nil {
			r.Tools.Told(p.tool.Name, *gave[i], took[i])
		}
	}
}

// toolsNear is how near question lies to what each tool can answer, in how far the
// questions before spread around their mean. The nearness alone chose badly: a
// tool whose line says Ethereum lies near to every question that does, and of
// those 34 only 19 had the right one among the three nearest, against 26.
func (r Run) toolsNear(ctx context.Context, question string) ([]float64, error) {
	var texts []string
	for _, t := range r.Tools.Tools {
		texts = append(texts, t.Answers)
	}
	if r.Learned != nil && len(r.Learned.Questions) >= fewestUsual {
		for _, q := range r.Learned.Questions {
			texts = append(texts, asAsked(q))
		}
	}
	points, err := pointsOf(ctx, r.Tools.Embed, texts)
	if err != nil {
		return nil, err
	}
	asked, err := pointsOf(ctx, r.Embed, []string{asAsked(question)})
	if err != nil {
		return nil, err
	}
	n := len(r.Tools.Tools)
	out := make([]float64, n)
	for i, line := range points[:n] {
		mean, spread := usually(line, points[n:])
		out[i] = (float64(stories.Dot(asked[0], line)) - mean) / spread
	}
	return out, nil
}

// pointsOf is embed's point for each of texts, or why there is not one for each.
func pointsOf(ctx context.Context, embed stories.Embed, texts []string) ([][]float32, error) {
	points, err := embed(ctx, texts)
	if err == nil && len(points) != len(texts) {
		err = fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	return points, err
}

// usually is how near the questions before lie to line, their mean and their
// spread. Without them it is what the 19 tools have on average.
func usually(line []float32, before [][]float32) (mean, spread float64) {
	mean, spread = 0.42, 0.065
	if len(before) == 0 {
		return mean, spread
	}
	var sum, squares float64
	for _, q := range before {
		d := float64(stories.Dot(q, line))
		sum, squares = sum+d, squares+d*d
	}
	n := float64(len(before))
	return sum / n, max(0.01, math.Sqrt(max(0, squares/n-sum*sum/n/n)))
}

// asAsked is question as the embedding model is asked about it.
func asAsked(question string) string { return stories.PagesThatAnswer(oneLine(question, 300)) }

// closestTold is the most of all closest to question, in the order their tools gave
// them.
func (r Run) closestTold(ctx context.Context, question string, all []told, most int) []told {
	if len(all) <= most {
		return all
	}
	texts := []string{asAsked(question)}
	for _, t := range all {
		texts = append(texts, t.Text)
	}
	points, err := pointsOf(ctx, r.Embed, texts)
	if err != nil {
		return all[:most]
	}
	near := make([]int, len(all))
	for i := range near {
		near[i] = i
	}
	slices.SortStableFunc(near, func(x, y int) int {
		return cmp.Compare(stories.Dot(points[0], points[y+1]), stories.Dot(points[0], points[x+1]))
	})
	near = near[:most]
	slices.Sort(near)
	out := make([]told, most)
	for i, at := range near {
		out[i] = all[at]
	}
	return out
}

// toolAnswered says sentence, one askTools gave for question, was taken as its
// answer. One of anybody else's is none of the tools'.
func (st *state) toolAnswered(question, sentence string) {
	c := st.tools.choices[question]
	if c == nil {
		return
	}
	for text, tool := range st.tools.from[question] {
		if sentence != "" && strings.Contains(text, sentence) {
			c.Best = slices.Index(c.Of, tool) + 1
		}
	}
}

// chosen is every choice of the run: which sentence was said to answer a question,
// and which tools were asked it, by the story and the number of the question, so
// no word of either is kept.
func (st *state) chosen(story string) []store.Choice {
	out := slices.Clone(st.chose)
	for _, q := range st.tools.order {
		c := *st.tools.choices[q]
		c.About = story
		if i := slices.IndexFunc(st.res.Questions, func(o store.Question) bool { return o.Text == q }); i >= 0 {
			c.About = store.AskedOf(story, st.res.Questions[i].ID)
		}
		out = append(out, c)
	}
	return out
}

// FromTool is why a page is on the trail that a tool gave its sentence of.
const FromTool = "looked up for a question left open"

// toolsMost is how many sentences of the tools one question is held against.
const toolsMost = 4

// lookUpWhy asks why the story happened, of any story, the tools that say what
// made a change, about whom its headline names, and puts what they say on the
// frontier, a page for each place that says it: what a page gives as the reason is
// held to its words, see findReason. It says how many pages there are. They are
// asked all or none, so there is no choice in it to learn from. By nearness alone
// who bought into a fund was not asked why one climbed among the fees: the
// question lies nearer to every tool of fees, whose numbers only tell the change
// again.
func (r Run) lookUpWhy(ctx context.Context, st *state) int {
	q := st.reason()
	if r.Tools == nil || r.Embed == nil || q == nil || q.State == store.QuestionAnswered || st.settled(q.Answer) || ctx.Err() != nil {
		return 0
	}
	var picks []toolAsk
	about := r.whom(st)
	about = about[:min(len(about), asksOf)]
	if !r.nearAChange(ctx, st.headline, q.Text) {
		about = slices.DeleteFunc(slices.Clone(about), func(t data.Thing) bool { return t.Kind == data.Chain })
	}
	for _, of := range about {
		for _, t := range r.Tools.Tools {
			if _, had := st.tools.gave[data.AskedAs(t.Name, of)]; t.Explains && t.Of == of.Kind && !had {
				picks = append(picks, toolAsk{tool: t, of: of})
			}
		}
	}
	if len(picks) == 0 {
		return 0
	}
	r.doing(StepPlanning, "")
	at, step := trace.Start(ctx, "ask the tools why", trace.Int("tools", len(picks)))
	defer step.End(nil)
	r.askEach(at, st, q.Text, picks)
	n := 0
	for _, p := range picks {
		for _, t := range st.tools.gave[p.name()].Says {
			link := clean(t.URL)
			if link == "" || st.read(link) {
				continue
			}
			if p, there := st.items[link]; there {
				if st.given[link] && !strings.Contains(p.Text, t.Text) {
					p.Text += "\n" + t.Text
					st.items[link] = p
				}
				continue
			}
			st.items[link] = Page{Link: link, Title: t.By, Text: t.Text}
			st.given[link] = true
			st.lead(store.Lead{Link: link, Why: FromTool, Step: 0, For: []int{q.ID}})
			n++
		}
	}
	return n
}

// nearAChange says the news of headline is of what a chain is used for, so that who
// moved it may be why: most news that names a chain is of something on it.
func (r Run) nearAChange(ctx context.Context, headline, why string) bool {
	near, err := r.toolsNear(ctx, why+" "+headline)
	if err != nil {
		return false
	}
	for i, t := range r.Tools.Tools {
		if t.Explains && t.Of == data.Chain && asksStart.Weights.Chance([]float64{near[i], 0}) >= whyLeast {
			return true
		}
	}
	return false
}

// lookUpOpen asks the tools for the questions still wanted that lookAgain goes
// through next, and has what they say read like a page. It says whether there is
// anything new.
func (r Run) lookUpOpen(ctx context.Context, st *state) bool {
	any := false
	for _, q := range st.wanted() {
		if q.Reason || q.Text == stories.WhenQuestion {
			continue
		}
		for _, t := range r.askTools(ctx, st, q.Text, toolsMost) {
			link := clean(t.URL)
			if link == "" {
				continue
			}
			any = true
			st.led[link] = store.Lead{Link: link, Why: FromTool, Step: 1, For: []int{q.ID}}
			st.titles[link] = t.By
			st.had = append(st.had, Page{Link: link, Title: t.By, Text: t.Text})
		}
		if len(st.tools.order) >= againQuestions {
			break
		}
	}
	return any
}
