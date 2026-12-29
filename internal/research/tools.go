package research

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/trace"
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
	// Learned is what the choices before teach, see AsksOf.
	Learned Asks
}

const (
	// asksWay is the way the hints of a choice of tools are worked out, counted
	// up whenever one changes.
	asksWay = 1
	// asksMost is the most tools one question asks, and asksLeast the chance to
	// answer one needs to be asked.
	asksMost  = 3
	asksLeast = 0.15
	// asksOf is how many chains and apps a story whose question names none is
	// taken to be about, those its headline names.
	asksOf = 2
	// askTime is the most the tools of one question take. Who bought into a fund
	// took 8 s, every number under one.
	askTime = 20 * time.Second
	// recordHeld is how many answers of the usual kind a tool's own are held to.
	recordHeld = 4
)

// asksStart is where the weights of the hints begin, see asksHints.
var asksStart = weigh.Start{
	Weights:   weigh.Weights{Of: []float64{20, 1, 4}, Usual: -13},
	Spread:    []float64{0.08, 0.5, 0.15},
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
			tool, _, _ := strings.Cut(of, asksOn)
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

// asksOn stands between a tool and whom it was asked about in a choice.
const asksOn = " | "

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

func (a toolAsk) name() string { return a.tool.Name + asksOn + a.of.Key }

// toolsAsked is what a run knows of the tools it asked: whom its story names, what
// each gave, and the choice each question was.
type toolsAsked struct {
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
	a := &st.tools
	if !a.ready {
		names := box.Names.Written(func(word string) (small, capital int) {
			n := r.Archive.usage(word)
			return int(n.small), int(n.capital)
		})
		*a = toolsAsked{ready: true, names: names, about: names.In(st.headline), gave: map[string]data.Answer{}, choices: map[string]*store.Choice{}, from: map[string]map[string]string{}}
		// An address and a transaction are told by their digits, which a
		// headline hardly has.
		for _, t := range names.In(st.said) {
			if (t.Kind == data.Address || t.Kind == data.Transaction) && !slices.Contains(a.about, t) {
				a.about = append(a.about, t)
			}
		}
	}
	if a.choices[question] != nil {
		return nil
	}
	named := a.names.In(question)
	about := named
	if len(about) == 0 {
		about = a.about[:min(len(a.about), asksOf)]
	}
	if len(about) == 0 {
		return nil
	}
	texts := []string{stories.PagesThatAnswer(oneLine(question, 300))}
	for _, t := range box.Tools {
		texts = append(texts, t.Answers)
	}
	points, err := st.embedded(ctx, r.Embed, texts)
	if err != nil {
		return nil
	}
	var picks []toolAsk
	for i, t := range box.Tools {
		near := float64(stories.Dot(points[0], points[i+1]))
		for _, of := range about {
			if of.Kind != t.Of {
				continue
			}
			byName := 0.0
			if len(named) > 0 {
				byName = 1
			}
			picks = append(picks, toolAsk{t, of, []float64{near, byName, box.Learned.record(t.Name)}})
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
	return r.closestTold(ctx, st, points[0], out, most)
}

// askEach asks each of picks what the run did not ask it yet, side by side.
func (r Run) askEach(ctx context.Context, st *state, question string, picks []toolAsk) {
	ctx, cancel := context.WithTimeout(ctx, askTime)
	defer cancel()
	gave := make([]*data.Answer, len(picks))
	var wait sync.WaitGroup
	for i, p := range picks {
		if _, had := st.tools.gave[p.name()]; had {
			continue
		}
		wait.Go(func() {
			got := p.tool.Ask(ctx, data.Question{Words: st.headline + "\n" + question, About: p.of})
			gave[i] = &got
		})
	}
	wait.Wait()
	for i, p := range picks {
		if gave[i] != nil {
			st.tools.gave[p.name()] = *gave[i]
		}
	}
}

// closestTold is the most of all closest to the point of a question, in the
// order their tools gave them.
func (r Run) closestTold(ctx context.Context, st *state, question []float32, all []told, most int) []told {
	if len(all) <= most {
		return all
	}
	texts := make([]string, len(all))
	for i, t := range all {
		texts[i] = t.Text
	}
	points, err := st.embedded(ctx, r.Embed, texts)
	if err != nil {
		return all[:most]
	}
	near := make([]int, len(all))
	for i := range near {
		near[i] = i
	}
	slices.SortStableFunc(near, func(a, b int) int {
		return cmp.Compare(stories.Dot(question, points[b]), stories.Dot(question, points[a]))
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

// chosen is the choice of tools for each question the run asked them, by the
// story and the number of the question, so no word of either is kept.
func (st *state) chosen(story string) []store.Choice {
	var out []store.Choice
	for _, q := range st.tools.order {
		c := *st.tools.choices[q]
		c.About = story
		if i := slices.IndexFunc(st.res.Questions, func(o store.Question) bool { return o.Text == q }); i >= 0 {
			c.About += "/" + strconv.Itoa(st.res.Questions[i].ID)
		}
		out = append(out, c)
	}
	return out
}

// FromTool is why a page is on the trail that a tool gave its sentence of.
const FromTool = "looked up for a question left open"

// toolsMost is how many sentences of the tools one question is held against.
const toolsMost = 4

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
