package memory

import (
	"math"
	"slices"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/weigh"
)

// How far the language model's pick is trusted, learned from the user. It says
// how sure it is of every pick, and is as sure of some it gets wrong. Every press
// on Memory says of one pair how near the two are, and a storyline put right on
// Today says it too, so a few weights learn when its word holds: how sure it was,
// and what else was known of the pair, like how close the two lie. They start at
// its own word and are held to that, so with nobody guiding nothing changes, and
// what they learned is used only once it was right more often on briefs it never
// saw, by more than chance gives. A pick they then doubt is kept, see store.Choice.Doubted, and nothing goes
// by it: research looks on for an answer, and the user is shown it first.
//
// Which posts tell one event has weights of its own, see Events, since there the
// model settles only those the weights are least sure of.

// trustSpread is, for each kind the user guides, how far each hint lies apart from
// case to case, the first of them how sure the model was. trustWay is the way the
// others were worked out. An answer's are read by research, which knows its older
// ways too, see research.AnswerHints.
var (
	trustSpread = map[string][]float64{
		store.ChoiceAnswers: {1.5, 0.06, 0.2, 0.5, 0.5, 0.35, 0.25, 0.3, 0.3, 0.35},
		store.ChoiceGoesOn:  {1.5, 0.06, 0.4, 0.4},
		store.ChoiceKnown:   {1.5, 0.06},
	}
	trustWay = map[string]int{store.ChoiceGoesOn: goesOnWay, store.ChoiceKnown: knownWay}
)

// anothersLess is how much less an answer another story brought is gone by from the
// start, on the logistic scale, so the model has to be nearly certain. It is a guess:
// of the answers the user graded by 29 December 2026, 14 of 24 from the pages a run
// read came near, and 4 of 11 from what the app had kept.
const anothersLess = 3

const (
	// trustPull is how many cases the model's own word stands against, and
	// endCounts how many a press on one of the two ends is, where one beside the
	// middle is one.
	trustPull, endCounts = 8, 2
	// trustLeast is the fewest cases of other briefs what was learned is tried
	// with.
	trustLeast = 30
)

// Trust is what the user taught of when to go by the model's pick of one kind.
type Trust struct {
	Kind    string
	Weights weigh.Weights
	// Learned says the weights are used. Of the Tried picks of briefs they had not
	// seen they were right about Right, and the model itself about Start.
	Learned             bool
	Cases               int
	Tried, Right, Start int
}

// Doubts says nobody should go by the pick of c. A choice of none has no pick. Until
// the user taught better, one another story brought is always such a pick.
func (t Trust) Doubts(c store.Choice) bool {
	if c.Kind != t.Kind || c.Best < 1 {
		return false
	}
	if !t.Learned {
		return research.Unproven(c)
	}
	hints := trustHints(c, c.Best-1)
	return hints != nil && t.Weights.Chance(hints) < 0.5
}

// trustHints is what is known of the option at of c, how sure the model was of it
// first, on the logistic scale, nil where c is of another way or has none.
func trustHints(c store.Choice, at int) []float64 {
	if at < 0 || at >= len(c.Hints) || c.By != store.ChosenByModel && c.Kind != store.ChoiceAnswers {
		return nil
	}
	hints := c.Hints[at]
	if c.Kind == store.ChoiceAnswers {
		hints = research.AnswerHints(c, at)
	} else if c.Way != trustWay[c.Kind] {
		return nil
	}
	if len(hints) != len(trustSpread[c.Kind])-1 {
		return nil
	}
	sure := c.Sure
	if c.Best != at+1 {
		// The rest is shared by the others and none.
		sure = (1 - c.Sure) / float64(len(c.Of))
	}
	sure = min(0.99, max(0.01, sure))
	return append([]float64{math.Log(sure / (1 - sure))}, hints...)
}

// lesson is a case and whether it is of the model's pick, the only thing Doubts
// decides, and of a sentence another story brought.
type lesson struct {
	weigh.Case
	pick, anothers bool
}

// Trust is what the user taught of kind so far. Each brief is tried on what the
// others taught.
func (m *Memory) Trust(kind string) (Trust, error) {
	start := weigh.Start{Weights: weigh.Weights{Of: make([]float64, len(trustSpread[kind]))}, Spread: trustSpread[kind], Pull: trustPull, HoldUsual: true}
	t := Trust{Kind: kind, Weights: start.Weights}
	if len(start.Spread) == 0 {
		return t, nil
	}
	start.Weights.Of[0] = 1
	if kind == store.ChoiceAnswers {
		// About the story it is as likely as the model says, and so is one that surely
		// answered this very question before.
		start.Weights.Of[4], start.Weights.Of[len(start.Weights.Of)-1], start.Weights.Usual = anothersLess, anothersLess, -anothersLess
	}
	said, err := m.taught(kind)
	if err != nil || len(said) == 0 {
		return t, err
	}
	ids, err := m.Store.Briefs()
	if err != nil {
		return t, err
	}
	ids = ids[max(0, len(ids)-store.LessonBriefs):]
	var briefs [][]lesson
	for _, id := range ids {
		chosen, err := m.Store.Choices(id)
		if err != nil {
			return t, err
		}
		if l := lessonsOf(kind, chosen, said); len(l) > 0 {
			briefs = append(briefs, l)
			t.Cases += len(l)
		}
	}
	learnt := func(but int) (out []weigh.Case) {
		for b, all := range briefs {
			for _, l := range all {
				if b != but {
					out = append(out, l.Case)
				}
			}
		}
		return out
	}
	var trial weigh.Trial
	for b, held := range briefs {
		if t.Cases-len(held) < trustLeast {
			continue
		}
		w := start.Learn(learnt(b))
		for _, l := range held {
			if !l.pick {
				continue
			}
			// Without what they taught nobody goes by one another story brought.
			trial.Add((w.Chance(l.Hints) >= 0.5) == l.Right, l.Right != l.anothers, 1)
		}
	}
	t.Tried, t.Right, t.Start = int(trial.Tried), int(trial.Right), int(trial.Start)
	if trial.Won() {
		t.Weights, t.Learned = start.Learn(learnt(-1)), true
	}
	return t, nil
}

// lessonsOf is what the user said of the options of the choices of kind, each pair
// once, as it was chosen last.
func lessonsOf(kind string, chosen []store.Choice, said map[store.Press]int) []lesson {
	var out []lesson
	seen := map[store.Press]bool{}
	for _, c := range slices.Backward(chosen) {
		if c.Kind != kind {
			continue
		}
		for i, of := range c.Of {
			pair := store.Press{Kind: kind, About: c.About, Of: of}
			grade, hints := said[pair], trustHints(c, i)
			if seen[pair] || grade == store.GradeLeft || hints == nil {
				continue
			}
			seen[pair] = true
			counts := 1.0
			if grade == store.GradeRight || grade == store.GradeWrong {
				counts = endCounts
			}
			out = append(out, lesson{weigh.Case{Hints: hints, Right: grade > 0, Counts: counts}, c.Best == i+1, research.Unproven(c)})
		}
	}
	return out
}

// taught is what the user said of the pairs of kind: their presses, and of two
// stories what they did on Today with Connect and Take this story out.
func (m *Memory) taught(kind string) (map[store.Press]int, error) {
	said, err := m.graded()
	if err != nil || kind != store.ChoiceGoesOn {
		return said, err
	}
	m.Store.Read(func(d *store.Data) {
		for _, c := range slices.Concat(d.Judged, d.Connected) {
			grade := store.GradeRight
			if c.Apart {
				grade = store.GradeWrong
			}
			// Which of the two is the later one a choice says.
			said[store.Press{Kind: kind, About: c.A, Of: c.B}] = grade
			said[store.Press{Kind: kind, About: c.B, Of: c.A}] = grade
		}
	})
	return said, nil
}

// doubt marks c as one nobody goes by, where what the user taught says so, and
// gives what they taught.
func (m *Memory) doubt(c *store.Choice) (Trust, error) {
	t, err := m.Trust(c.Kind)
	c.Doubted = t.Doubts(*c)
	return t, err
}
