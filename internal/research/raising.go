package research

import (
	"cmp"
	"regexp"
	"slices"

	"ethertimes/internal/grammar"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
	"ethertimes/internal/weigh"
)

// Which of the questions a story raises are asked. The plan raises twice as many as
// there is room for, and code puts them in order by a few signs and takes the first.
// The whole choice is kept, see store.ChoiceWorth, with the words of those passed
// over in store.Research.Passed, so what came of each question asked teaches what the
// signs are worth, see RaisingOf, and a reader can hold the ones taken against the
// first the language model named. See
// docs/decisions/2026-12-30-the-best-of-six-questions-is-asked.md.
//
// No sign throws a question away: with room for all, all are asked. Of the 29 that
// asked for a forecast or an opinion since 26 December 2026, 5 were good ones, the
// same share as of the others.

const (
	// raisedFor is how many questions the plan may raise for each there is room for.
	raisedFor = 2
	// passedMost is how many questions passed over a story keeps, the newest: what
	// three turns raise at most.
	passedMost = maxTurns * raisedFor * ownOpen
	// raisingWay is the way the hints of a choice of questions are worked out,
	// counted up whenever one changes.
	raisingWay = 1
	// raisingLeast is the fewest lessons of other briefs what was learned is tried
	// with: about three briefs, a rule of thumb. That it is no luck the trial says.
	raisingLeast = 90
	// RaisingNeeds is that number, for the page that says how far it is.
	RaisingNeeds = raisingLeast
)

// What came of a question counts for as many cases as it says something of the
// question itself. What the user says and what a brief told say most. That nobody
// had the answer says little: "that the app did not find it doesn't make it a bad
// question", as they said on 29 December 2026.
const (
	cameSaid   = 2
	cameTold   = 2
	cameKnown  = 1
	cameFound  = 1
	cameNobody = 0.25
)

// raisingStart is where the weights begin, for each hint of raisedHints. That a
// forecast stands last and a guess the story states already counts against its
// question come from 100 pairs of questions a reader marked on 29 December 2026.
// How often questions of the kind paid off counts for nothing until it is learned.
var raisingStart = weigh.Start{
	Weights: weigh.Weights{Of: []float64{-4, -2, -1, -0.2, 0}},
	Spread:  []float64{0.3, 0.3, 0.2, 1.7, 0.1},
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
	// Lessons is how many questions there are to learn from, and Briefs how many of
	// each of the briefs, and how many of those paid off.
	Lessons int
	Briefs  []RaisedIn
	kinds   map[string]paidOff
}

// RaisedIn is how many of the questions asked for a brief something is known of, and
// how many of those paid off.
type RaisedIn struct{ Asked, Paid int }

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
}

// CameOf is what came of each question the stories b ran raised, by the name a
// choice has for it, see store.AskedOf. None while the brief is being made, and
// none of one set aside, of which only the user's word says anything.
func CameOf(b store.Brief) map[string]Came {
	out := map[string]Came{}
	byID := make(map[string]store.Item, len(b.Items))
	for _, it := range b.Items {
		byID[it.ID] = it
	}
	for _, s := range b.Ran() {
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
			c := Came{Counts: cameNobody, Kind: kindAsked(q)}
			at := slices.IndexFunc(found.Facts, func(f store.Fact) bool { return f.ID == q.Best })
			switch {
			case q.State == store.QuestionAside:
				c.Counts = 0
			case q.Best == 0 || at < 0 || q.Unsaid:
			case brought(found.Facts[at].Words()):
				c.Paid, c.Counts = true, cameTold
			case own[found.Facts[at].Page]:
				c.Counts = cameKnown
			default:
				c.Paid, c.Counts = true, cameFound
			}
			out[store.AskedOf(s.ID, q)] = c
		}
	}
	return out
}

// TurnedDown is c once the user said the question is a bad one.
func (c Came) TurnedDown() Came {
	c.Paid, c.Counts = false, cameSaid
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
				of = append(of, raisedCase{weigh.Case{Hints: c.Hints[at-1], Right: is.Paid, Counts: is.Counts}, is.Kind})
			}
			for _, one := range of {
				lessons[b] = append(lessons[b], one.Case)
				p := r.kinds[one.kind]
				p.of += one.Counts
				r.Briefs[b].Asked++
				if one.Right {
					p.paid += one.Counts
					r.Briefs[b].Paid++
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
	hints []float64
}

// raise takes of what the plan raises, own, the best there is room for, and keeps
// the others and the choice itself. link gives the link the plan numbered so.
func (r Run) raise(st *state, own []raisedOne, link func(n int) (string, bool)) {
	free := ownOpen - st.ownOpen()
	if free <= 0 || len(own) == 0 {
		return
	}
	for i := range own {
		own[i].hints = st.raisedHints(r.Raising, own[i].Question, i)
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
		st.res.Passed = slices.DeleteFunc(st.res.Passed, func(q store.Question) bool { return q.ID == o.ID })
		if n >= free {
			st.res.Passed = append(st.res.Passed, o.Question)
			continue
		}
		choice.Took = append(choice.Took, at+1)
		st.res.Questions = append(st.res.Questions, o.Question)
		for _, l := range o.links {
			if to, ok := link(l); ok {
				st.forLead(to, o.ID)
			}
		}
	}
	st.res.Passed = st.res.Passed[max(0, len(st.res.Passed)-passedMost):]
	choice.Best = choice.Took[0]
	st.chose = append(st.chose, choice)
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
// at which the plan raised it among it: whether it asks for a forecast or an
// opinion, how much of the plan's guess at the answer the story states already, how
// many words it shares with a question asked anyway, its place, and how often
// questions of its kind paid off.
func (st *state) raisedHints(r Raising, q store.Question, at int) []float64 {
	foresees, near := 0.0, 0.0
	if asksToForesee(q.Text) {
		foresees = 1
	}
	for _, o := range st.res.Questions {
		near = max(near, sharedWords(o.Text, q.Text))
	}
	return []float64{foresees, stated(q, st.said+"\n"+q.Grew.Words), near, float64(at), r.kind(kindAsked(q))}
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

// raisedOf is what the plan raised as questions, in its order: each short, with the
// fact it grew from, and none twice or asked before. fixed is how many research
// questions of Settings there are to serve.
func (st *state) raisedOf(got asked, fixed int) []raisedOne {
	var out []raisedOne
	for _, o := range got.Own[:min(len(got.Own), raisedFor*ownOpen)] {
		from := slices.IndexFunc(st.res.Facts, func(f store.Fact) bool { return f.ID == o.From })
		if o.Serves < 1 || o.Serves > fixed || from < 0 {
			continue
		}
		whole := raised(oneLine(o.Text, 300))
		// Held against what was asked before and against the others the plan raised,
		// but not the halves of one against each other: two halves built alike are two
		// questions.
		before := out
		for _, text := range grammar.Short(whole, askWords) {
			if text == "" || st.asked(text) || slices.ContainsFunc(before, func(b raisedOne) bool { return alike(b.Text, text) }) {
				continue
			}
			q := store.Question{Text: text, Serves: o.Serves, Own: true, From: o.From, Grew: st.res.Facts[from].Sentence(), Guess: oneLine(o.Guess, 300), State: store.QuestionOpen}
			if text != whole {
				q.Whole = whole
			}
			out = append(out, raisedOne{Question: q, links: o.Links})
		}
	}
	return out
}
