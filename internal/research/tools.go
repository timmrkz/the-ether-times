package research

import (
	"cmp"
	"context"
	"errors"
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
// names a chain, an app, an address or a transaction, the tools that know of it
// are asked, and what they say is held against the question. Neither is a story of
// one kind asked more than one of another, nor does anybody say which question goes
// to which tool: whose sentence is the answer is a choice, see store.Choice, learned
// from those taken before.
//
// Of the 409 questions of 20 briefs to 29 December 2026 that hardly any had an
// answer to, a session found by hand that one of them could answer 32 of the 108
// of stories told from a number and 5 of the 301 of news: most of those ask how
// something works.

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
	asksWay = 2
	// Every tool that has something of whom a question is about is asked, since each
	// answers in about a second, and what they say is held against the question:
	// picked by their own line alone, three tools gave a sentence of the right one
	// among the four shown for 19 of 33 of those questions, and so it is 29. One
	// that explains a change may read the blocks of a chain, so it is asked only
	// when its line is among the explainsNear nearest.
	explainsNear = 3
	// asksFloor is how near the nearest sentence and its tool have to lie together
	// for any to be shown: it leaves out 83 of 280 questions that name a chain or an
	// app, and none of the 29. It is never learned, or the app would stop
	// asking and never hear that it was wrong.
	asksFloor = 2
	// whyLeast is how near a story has to come to the tools that explain a change
	// of a chain. Of 30 headlines of a dashboard's number that name a chain, 9 of
	// them of its transactions or its users, it takes those 9, and of 36 of news 6.
	whyLeast = 1.67
	// fewestUsual is the fewest questions that say what is usual, see usually.
	fewestUsual = 20
	// asksOf is how many chains and apps a story whose question names none is
	// taken to be about, those its headline names.
	asksOf = 2
	// askTime is the most a tool may take, and whyTime one that explains a change:
	// it reads the blocks or the coin of a fund, which took 3 to 23 s. toolsTime is
	// the most a run waits for all of them together.
	askTime   = 10 * time.Second
	whyTime   = 40 * time.Second
	toolsTime = 60 * time.Second
	// asksTried is the fewest answers of other briefs what was learned is tried
	// with, see AsksOf.
	asksTried = 30
	// AsksNeeds is that number, for the page that says how far it is.
	AsksNeeds = asksTried
	// recordHeld is how many answers of the usual kind a tool's own are held to.
	recordHeld = 4
)

// asksStart is where the weights begin: of how near a tool's line lies to the
// question and how near what it said does, each against what is usual for it, and
// of the tool's record. The first two are fitted to 279 questions of 20 briefs,
// marked by hand by which tool could answer them.
var asksStart = weigh.Start{
	Weights:   weigh.Weights{Of: []float64{1, 1, 4}, Usual: -6},
	Spread:    []float64{1, 1, 0.15},
	Pull:      8,
	HoldUsual: true,
}

// Asks is what the choices of tools before taught: what each hint is worth, and
// how often a sentence of each tool was shown and taken.
type Asks struct {
	Weights weigh.Weights
	// Learned says Weights are used. Of Tried answers in briefs they had not seen
	// they put the right sentence first for Right, and nearness alone for Near.
	Learned            bool
	Tried, Right, Near int
	// Answers is how many answers there are to learn from.
	Answers       int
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
	var briefs [][]store.Choice
	for _, id := range ids[max(0, len(ids)-asksBriefs):] {
		chosen, err := st.Choices(id)
		if err != nil {
			return Asks{}, err
		}
		briefs = append(briefs, chosen)
	}
	return AsksOf(briefs), nil
}

// AsksOf is what the choices of briefs teach. It is used only once it did better
// than nearness alone: each brief's answers are tried with what the others teach,
// and the right tool has to come first more often.
func AsksOf(briefs [][]store.Choice) Asks {
	a := Asks{asked: map[string]int{}, taken: map[string]int{}}
	cases, answered := make([][]weigh.Case, len(briefs)), make([][]store.Choice, len(briefs))
	for b, chosen := range briefs {
		for _, c := range chosen {
			if c.Kind != store.ChoiceAsks || c.Way != asksWay || len(c.Hints) != len(c.Of) || c.Best < 0 ||
				slices.ContainsFunc(c.Hints, func(h []float64) bool { return len(h) != len(asksStart.Spread) }) {
				continue
			}
			for i, tool := range c.Of {
				right := c.Best == i+1
				cases[b] = append(cases[b], weigh.Case{Hints: c.Hints[i], Right: right})
				a.asked[tool]++
				a.allAsked++
				if right {
					a.taken[tool]++
					a.all++
				}
			}
			// One tool alone is first whatever was learned.
			if c.Best > 0 && len(c.Of) > 1 {
				answered[b] = append(answered[b], c)
			}
		}
	}
	tries := 0
	for _, held := range answered {
		tries += len(held)
	}
	a.Answers = tries
	var trial weigh.Trial
	for b, held := range answered {
		if len(held) == 0 || tries-len(held) < asksTried {
			continue
		}
		w := asksStart.Learn(slices.Concat(slices.Concat(cases[:b]...), slices.Concat(cases[b+1:]...)))
		for _, c := range held {
			trial.Add(first(c.Hints, w.Sum) == c.Best-1, first(c.Hints, byNearness) == c.Best-1, 1)
		}
	}
	a.Tried, a.Right, a.Near = int(trial.Tried), int(trial.Right), int(trial.Start)
	if trial.Won() {
		a.Weights, a.Learned = asksStart.Learn(slices.Concat(cases...)), true
	}
	return a
}

// first is the place of the hints for which the most speaks.
func first(hints [][]float64, speaks func([]float64) float64) int {
	at := 0
	for i, h := range hints {
		if speaks(h) > speaks(hints[at]) {
			at = i
		}
	}
	return at
}

// byNearness is what speaks for a sentence before anything was learned.
func byNearness(hints []float64) float64 { return hints[0] + hints[1] }

// record is how much more often than any the sentences of tool were taken, held
// to the usual while it was hardly asked.
func (a Asks) record(tool string) float64 {
	if a.allAsked == 0 {
		return 0
	}
	usual := float64(a.all) / float64(a.allAsked)
	return (float64(a.taken[tool])+recordHeld*usual)/(float64(a.asked[tool])+recordHeld) - usual
}

// speaks is how much speaks for a sentence before another.
func (a Asks) speaks(hints []float64) float64 {
	if !a.Learned {
		return byNearness(hints)
	}
	return a.Weights.Sum(hints)
}

// told is a sentence that may answer a question: its page, who says it, and the
// day it is of, with its numbers taken apart. It stands alone, so it names whose
// it is.
type told struct {
	Text, URL, By string
	Day           time.Time
	Numbers       []store.Number
}

// toolAsk is one tool asked about one thing, and of which days, see
// data.Question.
type toolAsk struct {
	tool     data.Tool
	of       data.Thing
	from, to time.Time
}

// name is what the run knows its answer by.
func (a toolAsk) name() string {
	name := data.AskedAs(a.tool.Name, a.of)
	if !a.from.IsZero() || !a.to.IsZero() {
		name += a.from.Format(" 2006-01-02") + a.to.Format(" 2006-01-02")
	}
	return name
}

// lookedUp is a question the tools were asked: the sentences shown for it, the best
// first, and the choice among them. shown says the language model was asked whether
// one of them answers, taught that what it said teaches something of the tools, and
// handed that whoever asks was given what they said, see askTools.
type lookedUp struct {
	choice store.Choice
	told   []told
	shown  bool
	taught bool
	handed bool
}

// toolsAsked is what a run knows of the tools it asked: whom its story names, what
// each gave, and each question they were asked, in their order. had is what they
// would say that was read behind the story's own number, see data.Behind, and
// spent how long the run waited for them. placed are the answers to why the story
// happened that are among its pages, see lookUpWhy.
type toolsAsked struct {
	had       map[string]data.Answer
	ready     bool
	names     data.Names
	about     []data.Thing
	gave      map[string]data.Answer
	placed    map[string]bool
	questions map[string]*lookedUp
	order     []string
	spent     time.Duration
}

// askTools gives at most most sentences that may answer question, from the tools
// that could know, none where the question names nothing they know or none is
// near enough to it. Each question's are given once. Whoever takes one as the answer
// says so, see toolAnswered.
func (r Run) askTools(ctx context.Context, st *state, question string, most int) []told {
	if r.Tools == nil || r.Embed == nil || most < 1 || ctx.Err() != nil {
		return nil
	}
	r.hearTools(ctx, st, question, most)
	q := st.tools.questions[question]
	if q == nil || q.handed {
		return nil
	}
	q.handed = true
	return q.told
}

// hearTools asks the tools question and keeps the best of what they say, most
// sentences at most, for askTools. Of the run's state it reads and writes what it
// knows of the tools alone, but for the story's own words, which stand still.
func (r Run) hearTools(ctx context.Context, st *state, question string, most int) {
	box := r.Tools
	named := r.whom(st)
	a := &st.tools
	if a.questions[question] != nil {
		return
	}
	about := a.names.In(question)
	if len(about) == 0 {
		about = named[:min(len(named), asksOf)]
	}
	if len(about) == 0 {
		return
	}
	y, near, err := r.toolsNear(ctx, question)
	if err != nil {
		return
	}
	may := func(i int) bool {
		return slices.ContainsFunc(about, func(of data.Thing) bool { return box.Tools[i].For(of) })
	}
	nearer := func(i int) (n int) {
		for j := range box.Tools {
			if near[j] > near[i] && may(j) {
				n++
			}
		}
		return n
	}
	from, to := stories.DaysAsked(question, r.now())
	var picks []toolAsk
	var lines []float64
	for i, t := range box.Tools {
		if !may(i) || t.Explains && nearer(i) >= explainsNear {
			continue
		}
		for _, of := range about {
			if t.For(of) {
				picks, lines = append(picks, toolAsk{t, of, from, to}), append(lines, near[i])
			}
		}
	}
	if len(picks) == 0 {
		return
	}
	at, step := trace.Start(ctx, "ask the tools", trace.Int("tools", len(picks)))
	defer step.End(nil)
	r.askEach(at, st, question, picks)
	q := &lookedUp{choice: store.Choice{Kind: store.ChoiceAsks, Way: asksWay, By: store.ChosenByModel, Sure: 1, At: r.now()}}
	a.questions[question] = q
	type option struct {
		told
		tool  string
		hints []float64
	}
	var all []option
	var texts []string
	for i, p := range picks {
		for _, s := range a.gave[p.name()].Says {
			if !slices.Contains(texts, s.Text) {
				all, texts = append(all, option{told(s), p.tool.Name, []float64{lines[i], 0, box.Learned.record(p.tool.Name)}}), append(texts, s.Text)
			}
		}
	}
	if len(all) == 0 {
		return
	}
	points, err := pointsOf(ctx, r.Embed, texts)
	if err != nil {
		return
	}
	best := math.Inf(-1)
	for i := range all {
		all[i].hints[1] = y.near(points[i])
		best = max(best, byNearness(all[i].hints))
	}
	if best < asksFloor {
		return
	}
	a.order = append(a.order, question)
	slices.SortStableFunc(all, func(x, y option) int {
		return cmp.Compare(box.Learned.speaks(y.hints), box.Learned.speaks(x.hints))
	})
	for _, o := range all[:min(len(all), most)] {
		q.told = append(q.told, o.told)
		q.choice.Of, q.choice.Hints = append(q.choice.Of, o.tool), append(q.choice.Hints, o.hints)
		q.choice.Said = append(q.choice.Said, store.Sentence{Words: o.Text, Page: clean(o.URL)}.ID())
	}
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
		*a = toolsAsked{ready: true, had: a.had, names: names, about: names.In(st.headline), gave: map[string]data.Answer{}, placed: map[string]bool{}, questions: map[string]*lookedUp{}, spent: a.spent}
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
	left := toolsTime - st.tools.spent
	waited := time.Now()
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
			most := askTime
			if p.tool.Explains {
				most = whyTime
			}
			within, cancel := context.WithTimeout(ctx, min(most, left))
			defer cancel()
			began := time.Now()
			got := p.tool.Ask(within, data.Question{Words: st.headline + "\n" + question, About: p.of, From: p.from, To: p.to})
			gave[i], took[i] = &got, time.Since(began)
		})
	}
	wait.Wait()
	st.tools.spent += time.Since(waited)
	for i, p := range picks {
		// One called off, since a page gave the answer first, says nothing of its tool.
		if gave[i] == nil || ctx.Err() != nil && gave[i].Outcome == data.NotRead {
			continue
		}
		st.tools.gave[p.name()] = *gave[i]
		if _, had := st.tools.had[p.name()]; !had && r.Tools.Told != nil {
			r.Tools.Told(p.tool.Name, *gave[i], took[i])
		}
	}
}

// yard measures how near a line lies to a question, in how far the questions before
// spread around their mean. The nearness alone chose badly: a line that says
// Ethereum lies near to every question that does.
type yard struct {
	asked  []float32
	before [][]float32
}

func (y yard) near(line []float32) float64 {
	mean, spread := usually(line, y.before)
	return (float64(stories.Dot(y.asked, line)) - mean) / spread
}

// toolsNear is the yard of question, and how near the line of each tool lies to it.
func (r Run) toolsNear(ctx context.Context, question string) (yard, []float64, error) {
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
		return yard{}, nil, err
	}
	asked, err := pointsOf(ctx, r.Embed, []string{asAsked(question)})
	if err != nil {
		return yard{}, nil, err
	}
	n := len(r.Tools.Tools)
	y := yard{asked[0], points[n:]}
	out := make([]float64, n)
	for i, line := range points[:n] {
		out[i] = y.near(line)
	}
	return y, out, nil
}

var errNoEmbed = errors.New("there is no embedding model")

// pointsOf is embed's point for each of texts, or why there is not one for each.
func pointsOf(ctx context.Context, embed stories.Embed, texts []string) ([][]float32, error) {
	if embed == nil {
		return nil, errNoEmbed
	}
	points, err := embed(ctx, texts)
	if err == nil && len(points) != len(texts) {
		err = fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	return points, err
}

// usually is how near the questions before lie to line, their mean and their
// spread. Without them it is what the tools and what they say have on average.
func usually(line []float32, before [][]float32) (mean, spread float64) {
	mean, spread = 0.4, 0.07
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

// untold is the sentences the tools gave for question that nobody was asked about
// yet: each was looked up for it, so it is shown whatever words the two share.
func (st *state) untold(question string) []told {
	if q := st.tools.questions[question]; q != nil && q.handed && !q.shown {
		return q.told
	}
	return nil
}

// toolsShown says the language model was shown what the tools gave for question and
// was not sure of any, which teaches nothing of them but by what the user says.
func (st *state) toolsShown(question string) {
	if q := st.tools.questions[question]; q != nil {
		q.shown, q.taught, q.choice.Best = true, true, -1
	}
}

// toolAnswered says the language model was shown what the tools gave for question,
// see untold, and that sentence is its answer, "" for none. One of anybody else's
// teaches nothing of the tools: theirs may have answered it too.
func (st *state) toolAnswered(question, sentence string) {
	q := st.tools.questions[question]
	if q == nil || q.shown {
		return
	}
	q.shown, q.taught = true, sentence == ""
	for i, t := range q.told {
		if sentence != "" && strings.Contains(t.Text, sentence) {
			q.choice.Best, q.taught = i+1, true
			return
		}
	}
}

// chosen is every choice of the run: which sentence was said to answer a question,
// and which tools were asked it, where the answer says something of them, by the
// story and the number of the question, so no word of either is kept.
func (st *state) chosen(story string) []store.Choice {
	out := slices.Clone(st.chose)
	for _, text := range st.tools.order {
		q := st.tools.questions[text]
		if !q.taught {
			continue
		}
		c := q.choice
		c.About = story
		if i := slices.IndexFunc(st.res.Questions, func(o store.Question) bool { return o.Text == text }); i >= 0 {
			c.About = store.AskedOf(story, st.res.Questions[i])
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
	q := st.whyOpen()
	if r.Tools == nil || r.Embed == nil || q == nil || ctx.Err() != nil {
		return 0
	}
	picks := r.whyAsks(ctx, st, q.Text)
	if len(picks) == 0 {
		return 0
	}
	r.doing(StepPlanning, "")
	r.hearWhy(ctx, st, q.Text, picks)
	n := 0
	for _, p := range picks {
		st.tools.placed[p.name()] = true
		for _, t := range st.tools.gave[p.name()].Says {
			link := clean(t.URL)
			if link == "" || st.read(link) {
				continue
			}
			if p, there := st.items[link]; there {
				if st.given[link] && !strings.Contains(p.Text, t.Text) {
					p.Text += "\n" + t.Text
					p.Numbers = slices.Concat(p.Numbers, t.Numbers)
					st.items[link] = p
				}
				continue
			}
			st.items[link] = Page{Link: link, Title: t.By, Text: t.Text, Numbers: t.Numbers}
			st.given[link] = true
			st.lead(store.Lead{Link: link, Why: FromTool, Step: 0, For: []int{q.ID}})
			n++
		}
	}
	return n
}

// whyOpen is the question for why the story happened while nobody answered it.
func (st *state) whyOpen() *store.Question {
	if q := st.reason(); q != nil && q.State != store.QuestionAnswered && !st.settled(q.Answer) {
		return q
	}
	return nil
}

// hearWhy asks picks question, those not asked in this run yet.
func (r Run) hearWhy(ctx context.Context, st *state, question string, picks []toolAsk) {
	at, step := trace.Start(ctx, "ask the tools why", trace.Int("tools", len(picks)))
	defer step.End(nil)
	r.askEach(at, st, question, picks)
}

// whyAsks is the tools to ask why the story happened, and about whom.
func (r Run) whyAsks(ctx context.Context, st *state, question string) []toolAsk {
	var picks []toolAsk
	about := r.whom(st)
	about = about[:min(len(about), asksOf)]
	to := st.numbersDay(r.now())
	if !r.nearAChange(ctx, st.headline, question) {
		about = slices.DeleteFunc(slices.Clone(about), func(t data.Thing) bool { return t.Kind == data.Chain })
	}
	for _, of := range about {
		for _, t := range r.Tools.Tools {
			ask := toolAsk{tool: t, of: of}
			if _, had := st.tools.had[ask.name()]; !had {
				ask.to = to // what was read behind that very number is of its days
			}
			if t.Explains && t.For(of) && !st.tools.placed[ask.name()] {
				picks = append(picks, ask)
			}
		}
	}
	return picks
}

// numbersDay is the last day the story's own number is about, so that a story
// researched later is told what moved that number and not today's. It is zero where
// the story has none, and where that is the day before now, which a tool goes by anyway.
func (st *state) numbersDay(now time.Time) time.Time {
	var to time.Time
	for _, it := range st.from {
		for _, n := range itemKept(it).Numbers {
			if n.To.After(to) {
				to = n.To
			}
		}
	}
	if !store.DateOf(to).Before(store.DateOf(now).AddDate(0, 0, -1)) {
		return time.Time{}
	}
	return to
}

// nearAChange says the news of headline is of what a chain is used for, so that who
// moved it may be why: most news that names a chain is of something on it.
func (r Run) nearAChange(ctx context.Context, headline, why string) bool {
	_, near, err := r.toolsNear(ctx, why+" "+headline)
	if err != nil {
		return false
	}
	for i, t := range r.Tools.Tools {
		if t.Explains && t.Of == data.Chain && near[i] >= whyLeast {
			return true
		}
	}
	return false
}

// lookUpOpen has what the tools say to the questions still wanted shown as lookAgain
// goes through them, see untold: to each they were asked already, and to most more.
func (r Run) lookUpOpen(ctx context.Context, st *state, most int) {
	if r.Tools == nil {
		return
	}
	most += len(st.tools.order)
	for _, q := range st.wanted() {
		if !toolsAnswer(q) {
			continue
		}
		if _, asked := st.tools.questions[q.Text]; !asked {
			if len(st.tools.order) >= most {
				continue
			}
			r.doing(StepPlanning, "")
		}
		for _, t := range r.askTools(ctx, st, q.Text, toolsMost) {
			link := clean(t.URL)
			if link == "" {
				continue
			}
			st.led[link] = store.Lead{Link: link, Why: FromTool, Step: 1, For: []int{q.ID}}
			st.titles[link] = t.By
			st.had = append(st.had, Page{Link: link, Title: t.By, Text: t.Text, Numbers: t.Numbers})
			st.count(link, t.Numbers)
		}
	}
}

// toolsAnswer says that q is asked of the tools by what they said: why it happened is
// asked of those that explain a change, see lookUpWhy, and the day of news is on its
// page.
func toolsAnswer(q store.Question) bool { return !q.Reason && q.Text != stories.WhenQuestion }

// askToolsAhead asks the tools what the run would ask them once its first pages are
// read, while they load: the questions there are, and then why the story happened, which
// reads the blocks of a chain for up to 40 s. What they say is held against a question
// where it was before. heard waits for them, but not for why where a page said so by
// then, and stop ends those nobody waits for.
func (r Run) askToolsAhead(ctx context.Context, st *state) (heard, stop func()) {
	if r.Tools == nil || r.Embed == nil {
		return func() {}, func() {}
	}
	// The questions change as the pages come in, so they are taken down first.
	why := ""
	if q := st.whyOpen(); q != nil {
		why = q.Text
	}
	var open []string
	for _, q := range st.wanted() {
		if toolsAnswer(q) && len(open) < againQuestions {
			open = append(open, q.Text)
		}
	}
	asking, cancel := context.WithCancel(ctx)
	whying, known := context.WithCancel(asking)
	// A fault comes out where the run waits, which its caller recovers from.
	hear := sync.OnceFunc(func() {
		for _, q := range open {
			if asking.Err() == nil {
				r.hearTools(asking, st, q, toolsMost)
			}
		}
		if why == "" || whying.Err() != nil {
			return
		}
		if picks := r.whyAsks(whying, st, why); len(picks) > 0 {
			r.hearWhy(whying, st, why, picks)
		}
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = recover() }()
		hear()
	}()
	heard = func() {
		if st.whyOpen() == nil {
			known()
		}
		hear()
	}
	return heard, func() {
		cancel()
		<-done
	}
}
