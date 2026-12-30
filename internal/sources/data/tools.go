package data

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// What the app can look up about a chain or an app is a tool, and any story may
// use any tool. Until 29 December 2026 the days of a chain's transactions, the
// apps behind its fees and what a protocol is were read for a dashboard's own
// findings alone, and a post about a layer 2 or an app could have none of them:
// 44 of the 124 stories of the news in 18 briefs named one. The question decides
// which tool is asked, never where the story came from.

// A Tool is one thing the app can look up.
type Tool struct {
	// Name is what the log calls it, and Answers what it can answer, in one
	// plain sentence, for a question to be held against.
	Name, Answers string
	// Of is the kind of Thing it can be asked about.
	Of string
	// Explains says it tells who or what made a change, and nothing where there
	// was none, so it is asked why a story happened. The others tell a number,
	// which is never why it moved.
	Explains bool
	// Has says there may be something of that thing, by the lists its name is from,
	// nil for of any. One asked in vain takes the place of one that could answer,
	// since a question asks only a few.
	Has func(Thing) bool
	Ask func(context.Context, Question) Answer
}

// For says the tool can be asked about of.
func (t Tool) For(of Thing) bool { return t.Of == of.Kind && (t.Has == nil || t.Has(of)) }

// A Question is what a tool is asked: about whom, and up to which day. A zero To
// is now. A From asks for how it stood on that day too, and an address is read
// from then on. Words are those of the question and of the story it is asked for,
// which say what the story speaks of, such as the coin that matters in a
// transaction of many.
type Question struct {
	Words    string
	About    Thing
	From, To time.Time
}

// How asking a tool ended.
const (
	// Said is sentences that answer.
	Said = "said"
	// Nothing is a source that answered and has nothing of it.
	Nothing = "nothing there"
	// NotRead is a source that did not answer, or not in a way that could be
	// read, which says nothing of whether there is something.
	NotRead = "not read"
)

// An Answer is what a tool gave. Why is what went wrong on the way, for the log,
// said also of one that was read in the end: which node refused.
type Answer struct {
	Outcome string
	Says    []Sentence
	Why     string
}

// A Sentence is one thing a tool says, true by itself: the page to check it on,
// who counted it, the last day it is about, and its numbers taken apart, see parts.
type Sentence struct {
	Text, URL, By string
	Day           time.Time
	Numbers       []store.Number
}

func notRead(err error) Answer { return Answer{Outcome: NotRead, Why: short(err.Error())} }

// failed is the answer for err: a source that does not know a chain or an app
// says so, growthepie with 403, DefiLlama with 400. DefiLlama's 500 may be
// either.
func failed(err error) Answer {
	switch sources.Status(err) {
	case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound:
		return Answer{Outcome: Nothing}
	}
	if errors.Is(err, errNoSeries) {
		return Answer{Outcome: Nothing}
	}
	return notRead(err)
}

// chainNumbers and appNumbers are the numbers of a chain on growthepie and of an
// app on DefiLlama that are tools, by their kind of place there.
var (
	chainNumbers = []struct{ kind, name, answers string }{
		{"txcount", "transactions of a chain", "How many transactions a chain had on each day."},
		{"daa", "active addresses of a chain", "How many addresses were active on a chain on each day, its users."},
		{"fees", "fees of a chain", "How much the users of a chain paid in fees."},
		{"txcosts", "cost of a transaction", "How much a transaction on a chain costs."},
		{"throughput", "throughput of a chain", "How much gas a chain processes a second, how busy it is."},
		{"tvl", "value secured on a chain", "How much money is on a chain."},
		{"stables_mcap", "stablecoins on a chain", "How many dollars of stablecoins are on a chain."},
		{"app_revenue", "revenue of the apps of a chain", "How much the apps on a chain earned."},
		{"rent_paid", "rent a chain paid", "How much a layer 2 paid to Ethereum."},
		{"market_cap", "market cap of a chain's token", "What the token of a chain is worth, all of it."},
	}
	appNumbers = []struct{ kind, name, answers string }{
		{"protocol-fees", "fees of an app", "How much the users of an app or a protocol paid in fees."},
		{"protocol-volume", "trades on an app", "How much was traded on an exchange or an app."},
	}
)

// The tools of a chain whose answer Breakdown may have read already, see
// Behind.Gave.
const (
	whoMovedTool  = "who moved a chain"
	movedWithTool = "what moved with a chain"
	appsTool      = "apps of a chain"
)

// AskedAs is a tool asked about a thing, in one name.
func AskedAs(tool string, of Thing) string { return tool + " | " + of.Key }

// Lookups is how the app looks things up, one for its whole life, for what a
// number is made of and for the tools alike. The runs share how the public nodes
// are asked, see nodeGate, and what the tools said of a chain or an app is held
// for heardFor: who bought into a fund reads about 100 MB, and Research pressed
// again asks the same. An address is read for the words of one story, so what was
// said of it is not held.
type Lookups struct {
	// Client asks, sources.Client where it is nil.
	Client *http.Client
	once   sync.Once
	spread *http.Client
	mu     sync.Mutex
	heard  map[string]heardAnswer
}

type heardAnswer struct {
	Answer
	at time.Time
}

const heardFor = time.Hour

func (l *Lookups) client() *http.Client {
	l.once.Do(func() { l.spread = nodes(cmp.Or(l.Client, sources.Client())) })
	return l.spread
}

// Breakdown is what the number of finding is made of, asked now, see breakdownOf.
func (l *Lookups) Breakdown(ctx context.Context, finding store.Item, now time.Time) Behind {
	return breakdownOf(ctx, l.client(), finding, now)
}

// Tools is every tool, see toolsOf, each asked only for what is not held.
func (l *Lookups) Tools(names Names, now func() time.Time) []Tool {
	out := toolsOf(l.client(), names, now)
	for i, t := range out {
		if t.Of != Chain && t.Of != App {
			continue
		}
		out[i].Ask = func(ctx context.Context, q Question) Answer {
			name := AskedAs(t.Name, q.About) + q.From.Format(" 2006-01-02") + q.To.Format(" 2006-01-02")
			if had, ok := l.held(name, now()); ok {
				return had
			}
			got := t.Ask(ctx, q)
			// One read with trouble is asked again: the next may hear more.
			if got.Outcome != NotRead && got.Why == "" {
				l.hold(name, got, now())
			}
			return got
		}
	}
	return out
}

func (l *Lookups) held(name string, now time.Time) (Answer, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	had, ok := l.heard[name]
	return had.Answer, ok && now.Sub(had.at) < heardFor
}

func (l *Lookups) hold(name string, a Answer, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.heard == nil {
		l.heard = map[string]heardAnswer{}
	}
	maps.DeleteFunc(l.heard, func(_ string, had heardAnswer) bool { return now.Sub(had.at) >= heardFor })
	l.heard[name] = heardAnswer{a, now}
}

// toolsOf is every tool, asked through client. names gives what is locked in an
// app, and now is the clock.
func toolsOf(client *http.Client, names Names, now func() time.Time) []Tool {
	var out []Tool
	number := func(s site, kind, name, answers, of string) {
		out = append(out, Tool{Name: name, Answers: answers, Of: of, Ask: func(ctx context.Context, q Question) Answer {
			return s.numberOf(ctx, client, kind, q, now())
		}})
	}
	for _, c := range chainNumbers {
		number(growthepie, c.kind, c.name, c.answers, Chain)
	}
	for _, a := range appNumbers {
		number(llama, a.kind, a.name, a.answers, App)
	}
	for i, c := range chainNumbers {
		out[i].Has = func(t Thing) bool { return names.counts(t.Key, c.kind) }
	}
	out = append(out, chainTools(client, names, now)...)
	out = append(out,
		Tool{Name: appsTool, Answers: "Which apps of a chain took the most fees and had the most trades this week.", Of: Chain,
			Ask: func(ctx context.Context, q Question) Answer { return appsOf(ctx, client, q, now()) }},
		Tool{Name: "value locked in an app", Answers: "How much money is locked in an app or a protocol, its TVL.", Of: App,
			Has: func(t Thing) bool { return names.locked[t.Key].now > 0 },
			Ask: func(_ context.Context, q Question) Answer { return names.lockedSaid(q, now()) }},
		Tool{Name: "what an app is", Answers: "What an app or a protocol is, who is behind it and on which chains it runs.", Of: App,
			Ask: func(ctx context.Context, q Question) Answer { return aboutApp(ctx, client, q, now()) }},
	)
	for i, t := range out {
		out[i].Ask = func(ctx context.Context, q Question) Answer { return whose(t.Ask(ctx, q), q.About) }
	}
	return out
}

// whose names the chain or the app a was asked about in every sentence that does
// not, since each is taken alone.
func whose(a Answer, of Thing) Answer {
	if of.Kind != Chain && of.Kind != App {
		return a
	}
	for i, s := range a.Says {
		if !strings.Contains(s.Text, of.Name) {
			a.Says[i].Text = of.Name + ": " + s.Text
		}
	}
	return a
}

// lastDay is the last whole day a question asks about.
func (q Question) lastDay(now time.Time) time.Time {
	yesterday := day(now).AddDate(0, 0, -1)
	if q.To.IsZero() || day(q.To).After(yesterday) {
		return yesterday
	}
	return day(q.To)
}

// numberOf is what the chart of that kind of s says of what q asks about.
func (s site) numberOf(ctx context.Context, client *http.Client, kind string, q Question, now time.Time) Answer {
	k := s.kinds[kind]
	if !slug.MatchString(q.About.Key) {
		return Answer{Outcome: Nothing}
	}
	get, _ := askers(ctx, client)
	body, err := get(k.address(q.About.Key))
	if err != nil {
		return failed(err)
	}
	points, err := k.parse(body)
	if err != nil {
		return failed(err)
	}
	if err := notAhead(points, now); err != nil {
		return notRead(err)
	}
	return numberSaid(k, q, Daily(points, k.unit), s.Name, now)
}

// A number that stops lateDays before the day asked for is not the answer, and
// its course is told from courseLeast on: a week is never quite the week before.
const (
	lateDays    = 3
	courseLeast = 0.1
)

// numberSaid is what the days of a number say: a week of a flow, or a day of a
// level, against the week before and against the day q begins, how it got there,
// and for a flow its last day, which is what the news of a day is about.
func numberSaid(k kind, q Question, s store.Series, by string, now time.Time) Answer {
	if len(s.Values) == 0 {
		return Answer{Outcome: Nothing}
	}
	at := q.lastDay(now)
	if last := s.Day(len(s.Values) - 1); last.Before(at) {
		if at.Sub(last) > lateDays*24*time.Hour {
			return Answer{Outcome: Nothing}
		}
		at = last
	}
	// told is the number as it is told on a day: a week of a flow.
	told := func(at time.Time) (float64, bool) {
		n := week
		if k.flow == "" {
			n = 1
		}
		v, ok := lastDays(s, at, n)
		if !ok {
			return 0, false
		}
		if k.flow == Mean {
			return total(v) / week, true
		}
		return total(v), true
	}
	days, adds := 0, 0
	if k.flow != "" {
		days = week
	}
	if k.flow == Sum {
		adds = week
	}
	when := func(at time.Time) string { return store.Number{To: at, Days: days}.When() }
	is, ok := told(at)
	if !ok {
		return Answer{Outcome: Nothing}
	}
	name := k.name(q.About.Name)
	if q.About.Kind == App {
		name += " on every chain it runs on"
	}
	// Each sentence starts its own parts, and count keeps the number of the week
	// or the day to a day.
	var p parts
	count := func(x float64, to time.Time) string { return p.of(q.About.Name, name).on(amount(x, s.Unit), to, adds) }
	say := func(text string) Sentence {
		said := Sentence{Text: text, URL: k.page(q.About.Key), By: by, Day: at, Numbers: p.numbers}
		p = parts{}
		return said
	}
	daily := upper(strings.Replace(strings.TrimPrefix(name, "Weekly "), ", weekly average", "", 1))
	text := name + ": " + count(is, at) + " " + when(at)
	was, ok := told(at.AddDate(0, 0, -week))
	change := 0.0
	if ok && was > 0 {
		change = is/was - 1
		text += ", against " + count(was, at.AddDate(0, 0, -week)) + " a week before, " + signed(change)
	}
	text += "."
	if math.Abs(change) >= courseLeast {
		c := Course{}
		if k.flow == "" {
			c = levelCourse(s, at, week, p.of(q.About.Name, name))
		} else {
			c = flowCourse(s, at, week, p.of(q.About.Name, name).as(""))
		}
		text = strings.TrimSpace(text + " " + c.Text)
	}
	out := Answer{Outcome: Said, Says: []Sentence{say(text)}}
	if from := day(q.From); !q.From.IsZero() && at.Sub(from) > week*24*time.Hour {
		if then, ok := told(from); ok && then > 0 {
			out.Says = append(out.Says, say(fmt.Sprintf("%s went from %s %s to %s %s, %s.", name, count(then, from), when(from), count(is, at), when(at), signed(is/then-1))))
		}
	}
	if v, ok := lastDays(s, at, 1+usualDays); ok && k.flow != "" {
		of := p.of(q.About.Name, name).as("")
		out.Says = append(out.Says, say(fmt.Sprintf("%s: %s on %s alone, against %s on a usual day of the four weeks before.",
			daily, of.on(amount(v[usualDays], s.Unit), at, 0), longDay(at, 0), of.as(aUsualDay).on(amount(usualOf(v[:usualDays]), s.Unit), at, 0))))
	}
	return out
}

// newest says q asks about now, which is all some answers of DefiLlama tell of.
func (q Question) newest(now time.Time) bool {
	return !q.lastDay(now).Before(day(now).AddDate(0, 0, -2))
}

var errOnlyNow = errors.New("DefiLlama tells this of today alone")

// appsOf is the apps of a chain with the most fees and trades of the week.
func appsOf(ctx context.Context, client *http.Client, q Question, now time.Time) Answer {
	if !q.newest(now) {
		return notRead(errOnlyNow)
	}
	get, _ := askers(ctx, client)
	chain := llamaChain(q.About.Key)
	if !breakdownChain.MatchString(chain) {
		return Answer{Outcome: Nothing}
	}
	page, _, ok := chainBreakdown(get, chain, q.About.Name, day(now).AddDate(0, 0, -llamaLag))
	if !ok {
		// It answers 500 for a chain it does not know and when it is down.
		return notRead(errors.New("DefiLlama gave no apps of it"))
	}
	return pagesSaid([]store.Linked{page}, llama.Name, day(now))
}

// aboutApp is what an app is.
func aboutApp(ctx context.Context, client *http.Client, q Question, now time.Time) Answer {
	if !slug.MatchString(q.About.Key) {
		return Answer{Outcome: Nothing}
	}
	get, _ := askers(ctx, client)
	body, err := get(summaryOf("protocol-fees", q.About.Key))
	if err != nil && failed(err).Outcome == Nothing {
		// One with trades and no fees is known by those.
		body, err = get(summaryOf("protocol-volume", q.About.Key))
	}
	if err != nil {
		return failed(err)
	}
	page, _, ok := protocolBreakdown(body, q.About.Key)
	if !ok {
		return notRead(errors.New("DefiLlama's answer could not be read"))
	}
	return Answer{Outcome: Said, Says: []Sentence{{Text: page.Text, URL: page.URL, By: llama.Name, Day: day(now)}}}
}

// lockedSaid is what is locked in an app now, a week and a month before.
func (n Names) lockedSaid(q Question, now time.Time) Answer {
	in := n.locked[q.About.Key]
	if in.now <= 0 {
		return Answer{Outcome: Nothing}
	}
	if !q.newest(now) {
		return notRead(errOnlyNow)
	}
	var p parts
	locked := func(x float64, back int) string {
		return p.of(q.About.Name, "value locked on every chain it runs on").on(amount(x, USD), day(now).AddDate(0, 0, -back), 0)
	}
	text := fmt.Sprintf("Value locked in %s on every chain it runs on: %s on %s", q.About.Name, locked(in.now, 0), longDay(now, 0))
	if in.week > 0 {
		text += fmt.Sprintf(", against %s a week before, %s", locked(in.week, week), signed(in.now/in.week-1))
	}
	if in.month > 0 {
		text += fmt.Sprintf(", and %s a month before, %s", locked(in.month, monthDays), signed(in.now/in.month-1))
	}
	return Answer{Outcome: Said, Says: []Sentence{{Text: text + ".", URL: llamaProtocolPage(q.About.Key), By: llama.Name, Day: day(now), Numbers: p.numbers}}}
}
