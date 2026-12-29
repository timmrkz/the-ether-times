package memory

import (
	"context"
	"errors"
	"hash/fnv"
	"slices"
	"sync/atomic"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
	"ethertimes/internal/weigh"
)

// Which posts tell one event, learned. The language model answers for the pairs
// in doubt, see stories.Pair, and every answer teaches a handful of weights what
// each hint is worth. Once those weights say on briefs they never saw what the
// model said, they settle the clear pairs themselves in no time, and the model
// is asked only about the rest. So a Collect asks less the more it has seen, and
// what it learned can be held to the model's answers at any time.
//
// The weights never teach themselves: a pair they settled is kept as theirs, and
// no lesson. One in checkOne of those is asked all the same, so they go on being
// held to it. What the user says stands over both: two posts they split into two
// stories, or merged into one, are a lesson that counts for asMuchAs.

// eventWay is the way stories.PairHints are worked out, counted up whenever one
// changes.
const eventWay = 1

// eventStart is where the weights begin and what they are held to, fitted to
// what the language model said of 61 pairs of 21 to 28 December 2026.
var eventStart = weigh.Start{
	Weights:   weigh.Weights{Of: []float64{13.7, 1, 1.2, 3.1}, Usual: -11.9},
	Spread:    []float64{0.04, 0.15, 0.2, 0.2},
	Pull:      8,
	HoldUsual: true,
}

const (
	// eventLeast is the fewest answers of other briefs the weights need before
	// they settle anything, and eventAgree how many of a hundred they have to
	// settle as the model did.
	eventLeast = 100
	eventAgree = 0.95
	// checkOne is how many pairs settled by the weights there are to one asked.
	checkOne = 10
	// asMuchAs is how many answers of the model one of the user's counts for.
	asMuchAs = 5
	// eventBriefs is how many briefs, the newest, they learn from.
	eventBriefs = 60
)

// surest are the chances from which the weights may settle a pair, tried from
// the widest: 0.8 settles one of 0.8 or more as one event, and of 0.2 or less as
// two.
var surest = []float64{0.8, 0.85, 0.9, 0.95, 0.98}

// Events is what the choices taught of which posts tell one event.
type Events struct {
	Weights weigh.Weights
	// From is the chance from which they settle a pair, 0 while they settle none.
	From float64
	// Answers is how many they learned from. Settled is how many of those they
	// would have settled when taught by the other briefs alone, and Agreed how
	// many as the model did.
	Answers, Settled, Agreed int
}

// Settles says whether a pair with these hints is one event, and false where the
// weights are not sure enough to say.
func (e Events) Settles(hints []float64) (same, sure bool) {
	if e.From == 0 {
		return false, false
	}
	chance := e.Weights.Chance(hints)
	return chance >= e.From, chance >= e.From || chance <= 1-e.From
}

// eventLessons is what the choices made for b teach, by what became of them.
func eventLessons(b store.Brief, chosen []store.Choice) []weigh.Case {
	in := map[string]*store.Story{}
	for i := range b.Stories {
		for _, id := range b.Stories[i].Items {
			in[id] = &b.Stories[i]
		}
	}
	var out []weigh.Case
	for _, c := range chosen {
		if c.Kind != store.ChoiceEvent || c.Way != eventWay || len(c.Of) != 1 || len(c.Hints) != 1 || len(c.Hints[0]) != len(eventStart.Spread) {
			continue
		}
		one := c.Best == 1
		s, t := in[c.About], in[c.Of[0]]
		switch {
		case one && s != nil && t != nil && s != t && (slices.Contains(s.Apart, t.ID) || slices.Contains(t.Apart, s.ID)),
			!one && s != nil && s == t && len(s.Merged) > 0:
			out = append(out, weigh.Case{Hints: c.Hints[0], Right: !one, Counts: asMuchAs})
		case b.Step == store.StepSent && s != nil && t != nil && s != t && s.State == store.StateBrief && t.State == store.StateBrief:
			// The user sent both, so they are two whatever the app chose.
			out = append(out, weigh.Case{Hints: c.Hints[0], Counts: asMuchAs})
		case c.By != store.ChosenByWeights:
			out = append(out, weigh.Case{Hints: c.Hints[0], Right: one})
		}
	}
	return out
}

// eventsFrom is what the lessons of each brief teach.
func eventsFrom(cases [][]weigh.Case) Events {
	all := slices.Concat(cases...)
	e := Events{Weights: eventStart.Learn(all), Answers: len(all)}
	type told struct {
		chance float64
		right  bool
	}
	// Each brief is judged by what the others taught, so nothing is tried on what
	// it learned from.
	var unseen []told
	for i, held := range cases {
		others := []weigh.Case{}
		for j, c := range cases {
			if j != i {
				others = append(others, c...)
			}
		}
		if len(held) == 0 || len(others) < eventLeast {
			continue
		}
		w := eventStart.Learn(others)
		for _, c := range held {
			unseen = append(unseen, told{w.Chance(c.Hints), c.Right})
		}
	}
	for _, from := range surest {
		settled, agreed := 0, 0
		for _, t := range unseen {
			if t.chance >= from || t.chance <= 1-from {
				settled++
				if (t.chance >= from) == t.right {
					agreed++
				}
			}
		}
		if settled > 0 && float64(agreed) >= eventAgree*float64(settled) {
			e.From, e.Settled, e.Agreed = from, settled, agreed
			break
		}
	}
	return e
}

// Events is what every brief's choices taught so far.
func (m *Memory) Events() (Events, error) {
	ids, err := m.Store.Briefs()
	if err != nil {
		return Events{}, err
	}
	var cases [][]weigh.Case
	for _, id := range ids[max(0, len(ids)-eventBriefs):] {
		chosen, err := m.Store.Choices(id)
		if err != nil {
			return Events{}, err
		}
		if len(chosen) == 0 {
			continue
		}
		b, err := m.Store.Brief(id)
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return Events{}, err
		}
		cases = append(cases, eventLessons(b, chosen))
	}
	return eventsFrom(cases), nil
}

// Paired is what became of the pairs of one Collect, for the log: how many there
// were, how many an earlier Collect had answered, how many the weights settled
// and the model, and how many of what the weights would have settled it was asked
// all the same and said otherwise.
type Paired struct {
	Pairs   int     `json:"pairs"`
	Known   int     `json:"known"`
	Settled int     `json:"settled"`
	Asked   int     `json:"asked"`
	Checked int     `json:"checked"`
	Off     int     `json:"off"`
	Left    int     `json:"left"`
	From    float64 `json:"from"`
	Answers int     `json:"answers"`
	MS      int64   `json:"ms"`
}

// askedMost is how many pairs of one Collect the model is asked about, the ones
// in most doubt first. The rest wait for the rules of ties, and for the weights
// of a later Collect.
const askedMost = 150

// SameEvent settles the pairs of brief, see stories.Same. An answer that does not
// fit leaves its pair to the rules of ties. What the model said is kept also when
// it is stopped or fails halfway. It is asked slots at once.
func (m *Memory) SameEvent(ctx context.Context, model stories.Model, slots int, brief string, pairs []stories.Pair, now func() time.Time) (map[[2]string]bool, Paired, error) {
	did := Paired{Pairs: len(pairs)}
	if len(pairs) == 0 {
		return nil, did, nil
	}
	chosen, err := m.Store.Choices(brief)
	if err != nil {
		return nil, did, err
	}
	learned, err := m.Events()
	if err != nil {
		return nil, did, err
	}
	did.From, did.Answers = learned.From, learned.Answers
	said := map[[2]string]bool{}
	for _, c := range chosen {
		if c.Kind == store.ChoiceEvent && len(c.Of) == 1 {
			said[[2]string{c.Of[0], c.About}] = c.Best == 1
		}
	}
	out := map[[2]string]bool{}
	var fresh []store.Choice
	// keep keeps what by made of p.
	keep := func(p stories.Pair, one bool, sure float64, by string) {
		c := store.Choice{Kind: store.ChoiceEvent, About: p.B.ID, Of: []string{p.A.ID}, Hints: [][]float64{p.Hints}, Way: eventWay, Sure: max(sure, 1-sure), By: by, At: now()}
		if one {
			c.Best = 1
		}
		out[p.Key()], fresh = one, append(fresh, c)
	}
	type waiting struct {
		pair       stories.Pair
		same, sure bool
		doubt      float64
	}
	var ask []waiting
	for _, p := range pairs {
		if one, there := said[p.Key()]; there {
			out[p.Key()] = one
			did.Known++
			continue
		}
		same, sure := learned.Settles(p.Hints)
		chance := learned.Weights.Chance(p.Hints)
		if sure && !checks(p) {
			keep(p, same, chance, store.ChosenByWeights)
			did.Settled++
			continue
		}
		ask = append(ask, waiting{p, same, sure, min(chance, 1-chance)})
	}
	slices.SortStableFunc(ask, func(a, b waiting) int {
		switch {
		case a.doubt > b.doubt:
			return -1
		case a.doubt < b.doubt:
			return 1
		}
		return 0
	})
	if model == nil {
		did.Left = len(ask)
		return out, did, m.Store.AddChoices(brief, fresh)
	}
	if len(ask) > askedMost {
		did.Left = len(ask) - askedMost
		ask = ask[:askedMost]
	}
	began := now()
	sures, errs := make([]float64, len(ask)), make([]error, len(ask))
	var next atomic.Int64
	var gone atomic.Bool
	var askers sources.Group
	for range max(1, slots) {
		askers.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(ask); i = int(next.Add(1)) - 1 {
				if gone.Load() {
					errs[i] = errPassedOver
					continue
				}
				sures[i], errs[i] = stories.TellsOneEvent(ctx, model, ask[i].pair)
				if errs[i] != nil && !errors.Is(errs[i], stories.ErrNoFit) {
					gone.Store(true)
				}
			}
		})
	}
	askers.Wait()
	var failed error
	for i, w := range ask {
		if err := errs[i]; err != nil {
			did.Left++
			if failed == nil && !errors.Is(err, stories.ErrNoFit) && !errors.Is(err, errPassedOver) {
				failed = err
			}
			continue
		}
		one := sures[i] >= 0.5
		keep(w.pair, one, sures[i], store.ChosenByModel)
		did.Asked++
		if w.sure {
			did.Checked++
			if w.same != one {
				did.Off++
			}
		}
	}
	did.MS = now().Sub(began).Milliseconds()
	return out, did, errors.Join(failed, m.Store.AddChoices(brief, fresh))
}

// errPassedOver is a pair nobody was asked about once the model failed.
var errPassedOver = errors.New("the model failed on an earlier pair")

// checks says p is one of those the model is asked about though the weights are
// sure, one in checkOne, the same ones at every Collect.
func checks(p stories.Pair) bool {
	h := fnv.New32a()
	_, _ = h.Write([]byte(p.A.ID + " " + p.B.ID))
	return h.Sum32()%checkOne == 0
}
