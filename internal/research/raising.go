package research

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"ethertimes/internal/grammar"
	"ethertimes/internal/graph"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
	"ethertimes/internal/weigh"
)

// Which of the questions a story raises are asked. The plan raises twice as many as
// there is room for, what the story leaves open gives more with no language model, see
// Run.gaps, and code puts them in order by a few signs and takes the first.
// The whole choice is kept, see store.ChoiceWorth, with the words of those passed
// over in store.Research.Passed, so what came of each question asked teaches what the
// signs are worth, see RaisingOf, and a reader can hold the ones taken against the
// first the language model named. See
// docs/decisions/2026-12-30-the-best-of-six-questions-is-asked.md.
//
// No sign throws a question away: with room for all, all are asked. Of 29 that
// asked for a forecast or an opinion since 26 December 2026, a reader called 11 worth
// asking all the same.

const (
	// raisedFor is how many questions the plan may raise for each there is room for.
	raisedFor = 2
	// passedMost is how many questions passed over a story keeps, the newest: what
	// three turns raise at most, half by the plan and half of gaps.
	passedMost = 2 * maxTurns * raisedFor * ownOpen
	// raisingWay is the way the hints of a choice of questions are worked out,
	// counted up whenever one changes.
	raisingWay = 4
	// raisingLeast is the fewest lessons of other briefs what was learned is tried
	// with, a rule of thumb. That it is no luck the trial says.
	raisingLeast = 90
	// RaisingNeeds is that number, for the page that says how far it is.
	RaisingNeeds = raisingLeast
)

// What came of a question counts for as many cases as it says something of the
// question itself. What the user says says most, then what a brief told. An answer
// counts only as far as the app was sure of it, see store.Question.Sure: of 107 it
// called answered in December 2026 a reader found 16 answered whole and 33 in part.
// That nobody had the answer says little: "that the app did not find it doesn't make
// it a bad question", as the user said on 29 December 2026.
const (
	cameSaid   = 2
	cameTold   = 2
	cameKnown  = 1
	cameFound  = 1
	cameNobody = 0.25
)

// raisingStart is where the weights begin, for each hint of raisedHints, set by hand:
// what the story answers already counts most against a question, a forecast and one like
// another half as much, and one that names nothing a quarter. On 53 pairs of questions of
// one story a reader marked in December 2026, one worth asking and not known yet and one
// not, they put the better one first in 57 of 100 and the language model's own order in
// 55, so they begin as good as it and no better. That was before there was a sign for
// names. One made of an empty place counts as much against a question as a forecast: of 16
// two readers called 1 good, and 33 to 36 of 83 of the language model's. One made of a name
// starts even with those, with 4 or 5 of 8 good, and so does each kind by how often it paid
// off. What comes of them moves every one.
var raisingStart = weigh.Start{
	Weights: weigh.Weights{Of: []float64{-1, -2, -1, -0.2, -0.5, -1, 0, 0}},
	Spread:  []float64{0.3, 0.3, 0.2, 1.7, 0.25, 0.5, 0.5, 0.1},
	Pull:    30,
}

// Raising is what the questions asked before taught of which to ask.
type Raising struct {
	Weights weigh.Weights
	// Learned says Weights are used. Of Tried stories, as many as they stand for, in
	// briefs they had not seen, they put a question that paid off before one that did
	// not for Right, and the start alone for Start.
	Learned             bool
	Tried, Right, Start float64
	// Lessons is how many questions there are to learn from, and Briefs what came of
	// those of each brief.
	Lessons int
	Briefs  []RaisedIn
	kinds   map[string]paidOff
}

// RaisedIn is how many of the questions asked for a brief were answered or judged, how
// many of those paid off, and how many nobody had an answer to, which is no word on
// them.
type RaisedIn struct{ Asked, Paid, Nobody int }

// paidOff is how many questions paid off, of how many, each counted for as much as
// it says.
type paidOff struct{ paid, of float64 }

// kindHeld is how many questions of the usual sort a kind's own are held to.
const kindHeld = 10

// kind is how much more often than any a question of kind paid off.
func (r Raising) kind(kind string) float64 {
	var all paidOff
	for _, p := range r.kinds {
		all.paid, all.of = all.paid+p.paid, all.of+p.of
	}
	if all.of == 0 {
		return 0
	}
	usual, of := all.paid/all.of, r.kinds[kind]
	return (of.paid+kindHeld*usual)/(of.of+kindHeld) - usual
}

func (r Raising) speaks(hints []float64) float64 {
	if r.Learned {
		return r.Weights.Sum(hints)
	}
	return raisingStart.Weights.Sum(hints)
}

// Came is what came of a question that was asked: whether it was worth asking, as
// far as that shows, how much that says, and what kind of question it is.
type Came struct {
	Paid   bool
	Counts float64
	Kind   string
	// Nobody says no answer was found, Known that the story had it already.
	Nobody, Known bool
	// By are the sentences its answer stands in, by their ID.
	By []string
}

// CameOf is what came of each question the stories of b raised, by the name a choice
// has for it, see store.AskedOf, whether or not b ran the story: a wasted question was
// wasted either way. That a brief told the answer shows only once it went out. Of one
// set aside only the user's word says anything.
func CameOf(b store.Brief) map[string]Came {
	out := map[string]Came{}
	byID := make(map[string]store.Item, len(b.Items))
	for _, it := range b.Items {
		byID[it.ID] = it
	}
	ran := map[string]bool{}
	for _, s := range b.Ran() {
		ran[s.ID] = true
	}
	for _, s := range b.Stories {
		found := s.Found()
		if found == nil {
			continue
		}
		var items []store.Item
		own := map[string]bool{}
		for _, id := range s.Told() {
			if it, ok := byID[id]; ok {
				items, own[clean(it.URL)] = append(items, it), true
			}
		}
		brought := stories.Brought(s, items)
		for _, q := range found.Questions {
			if !q.Own || q.Reason {
				continue
			}
			c := Came{Kind: kindAsked(q)}
			at := slices.IndexFunc(found.Facts, func(f store.Fact) bool { return f.ID == q.Best })
			switch {
			case q.State == store.QuestionAside:
			case q.Best == 0 || at < 0 || q.Unsaid:
				c = c.unanswered()
			default:
				best := found.Facts[at]
				c.By = []string{best.Sentence().ID()}
				for _, h := range q.Held {
					if h.In(best) {
						c.By = append(c.By, h.ID())
					}
				}
				c.Known = own[best.Page] || inHand(q, best)
				c.Paid, c.Counts = !c.Known, cameFound
				if c.Known {
					c.Counts = cameKnown
				} else if ran[s.ID] && brought(best.Words()) {
					c.Counts = cameTold
				}
				c.Counts *= q.Sure
			}
			out[store.AskedOf(s.ID, q)] = c
		}
	}
	return out
}

// inHand says that the story had best, the answer of q, when q was raised: the fact
// itself, the one q grew from, or another page telling that one again.
func inHand(q store.Question, best store.Fact) bool {
	if best.ID == q.From || best.ID <= q.Had {
		return true
	}
	if q.Grew.Words == "" {
		return false
	}
	return strings.Contains(best.Quote, q.Grew.Words) || madeOf(q, best.Words()) ||
		graph.Compare(graph.Take(graph.Fact{Words: q.Grew.Words}), graph.Take(graph.Fact{Words: best.Words(), Given: best.Given}), nil).Is == graph.Same
}

// madeOf says words tell nothing beyond the sentence q was made of: every word of them
// that says anything stands in it. A question asks for what that sentence leaves open, so
// it cannot answer it, on whatever page it stands, and what does has to say more. Yet it
// lies nearest to the question of all: of the 6 questions of two stories of 30 December
// 2026 the language model picked it for 4, each surer than 0.99. It stays a fact of the
// file, for the drafts.
func madeOf(q store.Question, words string) bool {
	if q.Grew.Words == "" {
		return false
	}
	// Nearly every passage of a run ends here, at a word or two: a look at the whole of
	// each takes over twenty times as long.
	grew := strings.ToLower(q.Grew.Words)
	for rest := words; ; {
		at := saidWords.FindStringIndex(rest)
		if at == nil {
			break
		}
		if w := strings.ToLower(rest[at[0]:at[1]]); !little[w] && !strings.Contains(grew, stem(w)) {
			return false
		}
		rest = rest[at[1]:]
	}
	in := telling(grew)
	for w := range telling(words) {
		if !in[w] {
			return false
		}
	}
	return true
}

// unanswered is c where nobody had the answer.
func (c Came) unanswered() Came {
	c.Paid, c.Nobody, c.Known, c.Counts = false, true, false, cameNobody
	return c
}

// Said is c once the user said something of it on Memory: that the question itself is
// a bad one, which stands over all, or how near sentences come to answering it, the
// grade of each by its ID. One that answers it makes the question worth asking, but
// for one the story had the answer of, and a No to the answer the app had leaves it
// without one.
func (c Came) Said(bad bool, of map[string]int) Came {
	if bad {
		c.Paid, c.Nobody, c.Known, c.Counts = false, false, false, cameSaid
		return c
	}
	best := store.GradeLeft
	for _, grade := range of {
		best = max(best, grade)
	}
	switch {
	case best > store.GradeLeft && c.Known:
		c.Counts = cameSaid
	case best > store.GradeLeft:
		c.Paid, c.Nobody, c.Counts = true, false, cameSaid
	case slices.ContainsFunc(c.By, func(id string) bool { return of[id] < store.GradeLeft }):
		return c.unanswered()
	}
	return c
}

func kindAsked(q store.Question) string {
	if q.Parts != nil {
		return q.Parts.Kind
	}
	return grammar.Apart(q.Text).Kind
}

// raisedCase is one question that was asked and of which something is known.
type raisedCase struct {
	weigh.Case
	kind string
}

// RaisingOf is what the choices of briefs teach, came what came of each question.
// Only a question that was asked teaches anything, so a sign that kept good ones
// from ever being asked would never show here. The weights are used only once they
// chose better than the start on briefs they never saw: of two questions of one
// choice, one that paid off and one that did not, which they put first. A story
// counts as one case however many such pairs it has.
func RaisingOf(briefs [][]store.Choice, came map[string]Came) Raising {
	r := Raising{kinds: map[string]paidOff{}, Briefs: make([]RaisedIn, len(briefs))}
	seen := map[string]bool{}
	chosen := make([][][]raisedCase, len(briefs))
	lessons := make([][]weigh.Case, len(briefs))
	for b, all := range briefs {
		for _, c := range all {
			if c.Kind != store.ChoiceWorth || c.Way != raisingWay || len(c.Hints) != len(c.Of) {
				continue
			}
			var of []raisedCase
			for _, at := range c.Took {
				if at < 1 || at > len(c.Of) || len(c.Hints[at-1]) != len(raisingStart.Spread) {
					continue
				}
				name := c.Of[at-1]
				is, known := came[name]
				if !known || is.Counts == 0 || seen[name] {
					continue
				}
				seen[name] = true
				switch in := &r.Briefs[b]; {
				case is.Nobody:
					in.Nobody++
				case is.Paid:
					in.Paid++
					in.Asked++
				default:
					in.Asked++
				}
				of = append(of, raisedCase{weigh.Case{Hints: c.Hints[at-1], Right: is.Paid, Counts: is.Counts}, is.Kind})
			}
			for _, one := range of {
				lessons[b] = append(lessons[b], one.Case)
				p := r.kinds[one.kind]
				p.of += one.Counts
				if one.Right {
					p.paid += one.Counts
				}
				r.kinds[one.kind] = p
				r.Lessons++
			}
			chosen[b] = append(chosen[b], of)
		}
	}
	var trial weigh.Trial
	for b, held := range chosen {
		if r.Lessons-len(lessons[b]) < raisingLeast {
			continue
		}
		w := raisingStart.Learn(slices.Concat(slices.Concat(lessons[:b]...), slices.Concat(lessons[b+1:]...)))
		for _, of := range held {
			tryRaised(&trial, w, of)
		}
	}
	r.Tried, r.Right, r.Start = trial.Tried, trial.Right, trial.Start
	if trial.Won() {
		r.Weights, r.Learned = raisingStart.Learn(slices.Concat(lessons...)), true
	}
	return r
}

// tryRaised adds to trial how w and the start order the questions of one choice.
func tryRaised(trial *weigh.Trial, w weigh.Weights, of []raisedCase) {
	type pair struct{ paid, not raisedCase }
	var pairs []pair
	for _, a := range of {
		for _, b := range of {
			if a.Right && !b.Right {
				pairs = append(pairs, pair{a, b})
			}
		}
	}
	first := func(w weigh.Weights, p pair) bool { return w.Sum(p.paid.Hints) > w.Sum(p.not.Hints) }
	for _, p := range pairs {
		trial.Add(first(w, p), first(raisingStart.Weights, p), min(1, p.paid.Counts, p.not.Counts)/float64(len(pairs)))
	}
}

// raisedOne is a question the plan raises, before it is one of the story's.
type raisedOne struct {
	store.Question
	links []int
	// place is where whoever made it put it among their own, from 0, and once those of
	// both stand in one list the place there, see together.
	place int
	hints []float64
}

// pointed says that q names whom or what it asks about: a name, or beside what it asks
// for a thing the story tells of, its posts, its facts or the sentence q was made of. "Why
// did this happen?" and "How much was stolen?" could be asked of any story, so no page is
// found by their words and no answer can be held to them. It holds for all that is raised,
// by the language model and by a gap. The app's own questions for the day the news
// happened and the chain a hack was on are asked in fixed words beside the news itself, see
// stories.WhenQuestion and stories.HackQuestion.
func (st *state) pointed(q store.Question) bool {
	if len(graph.Ask("", q.Text, time.Time{}).Nodes) > 0 {
		return true
	}
	var story strings.Builder
	story.WriteString(st.headline + "\n" + st.said + "\n" + q.Grew.Words)
	for _, f := range st.res.Facts {
		story.WriteString("\n" + f.Words())
	}
	told, p := telling(story.String()), grammar.Apart(q.Text)
	for _, part := range append([]string{p.Of, p.Doer, p.Object}, p.Rest...) {
		if len(stories.Days(part)) > 0 {
			continue
		}
		for w := range telling(part) {
			if told[w] && strings.ContainsFunc(w, unicode.IsLetter) {
				return true
			}
		}
	}
	return false
}

// raise takes of what the plan raises, own, the best there is room for, and keeps
// the others and the choice itself, but for those that name nothing, see pointed. link
// gives the link the plan numbered so.
func (r Run) raise(st *state, own []raisedOne, link func(n int) (string, bool)) {
	free := ownOpen - st.ownOpen()
	if own = slices.DeleteFunc(slices.Clone(own), func(o raisedOne) bool { return !st.pointed(o.Question) }); len(own) == 0 {
		return
	}
	for i := range own {
		own[i].hints = st.raisedHints(r, own[i].Question, own[i].place)
	}
	order := make([]int, len(own))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(r.Raising.speaks(own[b].hints), r.Raising.speaks(own[a].hints))
	})
	for i := range own {
		own[i].ID = st.raisedID(own[i].Text, i)
	}
	choice := store.Choice{Kind: store.ChoiceWorth, About: st.id, Way: raisingWay, Sure: 1, By: store.ChosenByWeights, At: r.now()}
	for _, o := range own {
		choice.Of, choice.Hints = append(choice.Of, store.AskedOf(st.id, o.Question)), append(choice.Hints, o.hints)
	}
	for n, at := range order {
		o := own[at]
		o.Had = st.lastFact
		st.res.Passed = slices.DeleteFunc(st.res.Passed, func(q store.Question) bool { return q.ID == o.ID })
		if n >= free {
			st.res.Passed = append(st.res.Passed, o.Question)
			continue
		}
		choice.Took = append(choice.Took, at+1)
		if o.Gap != "" {
			st.gapsAsked++
		}
		st.res.Questions = append(st.res.Questions, o.Question)
		for _, l := range o.links {
			if to, ok := link(l); ok {
				st.forLead(to, o.ID)
			}
		}
	}
	st.res.Passed = st.res.Passed[max(0, len(st.res.Passed)-passedMost):]
	// With no room nothing was chosen.
	if len(choice.Took) > 0 {
		choice.Best = choice.Took[0]
		st.chose = append(st.chose, choice)
	}
}

// raisedID is the number of a question the plan raises at the place at: the one it
// had if it was passed over before, so both choices name one question.
func (st *state) raisedID(text string, at int) int {
	if i := slices.IndexFunc(st.res.Passed, func(q store.Question) bool { return q.Text == text }); i >= 0 {
		return st.res.Passed[i].ID
	}
	return st.nextQuestion() + at
}

// raisedHints is what is known of q before anybody looks for its answer, the place
// at which the plan raised it: whether it asks for a forecast or an opinion, how far the
// story answers it already, how many words it shares with a question asked anyway, its
// place, whether it names nobody it is about, see graph.Whom, and how often questions of
// its kind paid off. One that names nobody, "How much was stolen?", finds no page by its
// words, and no later story can tell that it was asked before.
func (st *state) raisedHints(r Run, q store.Question, at int) []float64 {
	foresees, near, nameless := 0.0, 0.0, 0.0
	if asksToForesee(q.Text) {
		foresees = 1
	}
	for _, o := range st.res.Questions {
		near = max(near, sharedWords(o.Text, q.Text))
	}
	if !r.Archive.Knows().Whom(graph.Ask("", q.Text, time.Time{})) {
		nameless = 1
	}
	ofPlace, ofName := 0.0, 0.0
	switch q.Gap {
	case store.GapPlace:
		ofPlace = 1
	case store.GapName:
		ofName = 1
	}
	return []float64{foresees, st.knows(q, r.now()), near, float64(at), nameless, ofPlace, ofName, r.Raising.kind(kindAsked(q))}
}

// The words by which a question asks for what no page states as a fact: what will
// be, or what somebody thinks of it. asksDay is one that asks for a day, a number or
// a name all the same: "When will the fork go live?"
var (
	asksDay     = regexp.MustCompile(`(?i)^(?:when|what (?:is|are|was) the (?:\w+ ){0,3}(?:date|day|deadline|timeline|schedule)|what (?:date|day|time)|how (?:many|much)|who|which)\b`)
	asksFuture  = regexp.MustCompile(`(?i)\b(?:will|would|could|might|may|expected|likely|potential|potentially|future)\b`)
	asksOpinion = regexp.MustCompile(`(?i)\b(?:impact|affect|influence|implications?|consequences?|significance|should|better|important|importance|risks?|benefits?|improve|threaten|matter)\w*\b`)
)

// asksToForesee says question asks for a forecast or an opinion. Of 33 such that a
// reader marked among 100 it finds 30, and it is wrong on 8 of the 67 others.
func asksToForesee(question string) bool {
	return !asksDay.MatchString(question) && (asksFuture.MatchString(question) || asksOpinion.MatchString(question))
}

// knows is how far the story answers q already, 0 to 1: whole where one of its facts
// holds the part q asks for, see graph.Fills, else as far as it states the guess. It was
// asked on day.
func (st *state) knows(q store.Question, day time.Time) float64 {
	asked := graph.Ask("", q.Text, day)
	if slices.ContainsFunc(st.res.Facts, func(f store.Fact) bool {
		return graph.Compare(asked, graph.Take(graph.Fact{Words: f.Words(), Given: f.Given}), nil).Is == graph.Fills
	}) {
		return 1
	}
	return stated(q, st.said+"\n"+q.Grew.Words)
}

// statedLeast is how many letters a word has to be counted by stated: shorter ones
// stand in every text. A number counts however short, since it is the whole answer to
// "How many networks are on the map?".
const statedLeast = 4

// stated is how much of the guess at the answer of q stands in said already, of the
// words the question itself does not have, 0 to 1. Where it does, the story answers
// the question: of 100 pairs of questions raised since 26 December 2026, one the
// story answers and one it does not, the first has more of it in 79, and in 71 when
// numbers were left out.
func stated(q store.Question, said string) float64 {
	words := func(s string) map[string]bool {
		out := map[string]bool{}
		for _, w := range stories.Words(s) {
			if len([]rune(w)) >= statedLeast || w[0] >= '0' && w[0] <= '9' {
				out[w] = true
			}
		}
		return out
	}
	asked, there := words(q.Text), words(said)
	all, has := 0, 0
	for w := range words(q.Guess) {
		if asked[w] {
			continue
		}
		all++
		if there[w] {
			has++
		}
	}
	if all == 0 {
		return 0
	}
	return float64(has) / float64(all)
}

// together is what the plan raised and what was made of gaps in one list. A question both
// ask is there once, in the words of the plan, which say more, and as one of a gap too.
// Their places are counted in turn, the plan's first, so neither stands before the other
// for having fewer. With nothing learned the first of each go first, and of two as good
// the plan's.
func together(made, planned []raisedOne) []raisedOne {
	planned, made = slices.Clone(planned), slices.Clone(made)
	made = slices.DeleteFunc(made, func(m raisedOne) bool {
		at := slices.IndexFunc(planned, func(p raisedOne) bool { return alike(m.Text, p.Text) })
		if at >= 0 {
			planned[at].Gap = m.Gap
		}
		return at >= 0
	})
	var out []raisedOne
	for i := range max(len(planned), len(made)) {
		for _, all := range [][]raisedOne{planned, made} {
			if i < len(all) {
				all[i].place = len(out)
				out = append(out, all[i])
			}
		}
	}
	return out
}

// raisedOf is what the plan raised as questions, in its order: each short, with the one of
// facts it grew from, and none twice or asked before. fixed is how many research questions
// of Settings there are to serve.
func (st *state) raisedOf(got asked, facts []store.Fact, fixed int) []raisedOne {
	var out []raisedOne
	for _, o := range got.Own[:min(len(got.Own), raisedFor*ownOpen)] {
		from := slices.IndexFunc(facts, func(f store.Fact) bool { return f.ID == o.From })
		if o.Serves < 1 || o.Serves > fixed || from < 0 {
			continue
		}
		whole := raised(oneLine(o.Text, 300))
		// Held against what was asked before and against the others the plan raised,
		// but not the halves of one against each other: two halves built alike are two
		// questions.
		before := out
		for _, text := range grammar.Short(whole) {
			if text == "" || st.asked(text) || slices.ContainsFunc(before, func(b raisedOne) bool { return alike(b.Text, text) }) {
				continue
			}
			q := store.Question{Text: text, Serves: o.Serves, Own: true, From: o.From, Grew: facts[from].Sentence(), Guess: oneLine(o.Guess, 300), State: store.QuestionOpen}
			if text != whole {
				q.Whole = whole
			}
			out = append(out, raisedOne{Question: q, links: o.Links, place: len(out)})
		}
	}
	return out
}
