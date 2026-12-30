package memory

import (
	"cmp"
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

// Which posts tell one event, learned. A handful of weights say of every pair in
// doubt, see stories.Pair, how likely it is one event, in place of a line drawn
// through one number. In every Collect the language model is asked about those
// they are least sure of, and what it answers, and what the user puts right,
// teaches them what each hint is worth. What they learned is used only once it did
// better on briefs it never saw than the weights they start with.
//
// The weights never teach themselves: a pair they settled is kept as theirs, and
// no lesson, and the model may be asked of it later. One in checkOne of those
// asked is one they are sure of, so they go on being held to it. What the user
// says stands over both: two posts they split into two stories, or merged into
// one, are a lesson that counts for asMuchAs. That a story was left as it is
// teaches nothing, since nobody may have looked.

// eventWay is the way stories.PairHints are worked out, counted up whenever one
// changes. One added at their end is 0 in the lessons kept before, which were all of
// one day and of no post told before.
const eventWay = 1

// eventStart is where the weights begin and what they are held to, fitted to
// what the language model said of 61 pairs of 21 to 28 December 2026. What lies
// between the posts and what a brief told weigh nothing until lessons say so.
var eventStart = weigh.Start{
	Weights:   weigh.Weights{Of: []float64{13.7, 1, 1.2, 3.1, 0, 0}, Usual: -11.9},
	Spread:    []float64{0.04, 0.15, 0.2, 0.2, 0.3, 0.5},
	Pull:      8,
	HoldUsual: true,
}

const (
	// eventLeast is the fewest answers of other briefs what was learned is tried
	// with.
	eventLeast = 100
	// inDoubt is the chance of the less likely answer from which the model may be
	// asked, and checkOne how many are asked to one the weights are sure of.
	inDoubt  = 0.1
	checkOne = 10
	// asMuchAs is how many answers of the model one of the user's counts for.
	// nearAs is that for a press on Memory beside the middle, half of it.
	asMuchAs, nearAs = 5, 2.5
	// askedMost is how many pairs of one Collect the model is asked about. With a
	// third of 61 asked, the ones in most doubt, and the weights settling the rest,
	// as many came out right as with all of them asked.
	askedMost = 40
	// toldMost is how many beside a post an earlier brief told it is asked about, on
	// top, so they take no question from the grouping of the day.
	toldMost = 10
)

// besideTold says a lesson's hints are of a pair with a post an earlier brief told.
func besideTold(hints []float64) bool { return hints[len(hints)-1] > 0 }

// Events is what the choices taught of which posts tell one event.
type Events struct {
	// Weights is what the hints are worth: what was learned once Learned says it
	// did better, and else the weights learning starts with.
	Weights weigh.Weights
	Learned bool
	// Answers is how many there were to learn from. Tried is how many of those
	// what the other briefs taught was tried on, Right how many of them it said as
	// they were answered, and Start how many the starting weights did. One of the
	// user's counts for asMuchAs.
	Answers             int
	Tried, Right, Start float64
}

// Says is whether a pair with these hints is one event, and the chance of the one
// it is not.
func (e Events) Says(hints []float64) (one bool, doubt float64) {
	chance := e.Weights.Chance(hints)
	return chance >= 0.5, min(chance, 1-chance)
}

// standing is where an item of a brief stands: its story, the ones that was split
// from, and whether a merge by hand brought it.
type standing struct {
	story string
	apart []string
	came  bool
}

// standingOf is where each item of b stands.
func standingOf(b store.Brief) map[string]standing {
	out := map[string]standing{}
	for _, s := range b.Stories {
		for _, id := range s.Items {
			out[id] = standing{story: s.ID, apart: s.Apart, came: slices.Contains(s.Came, id)}
		}
	}
	return out
}

// eventLessons is what the choices made for a brief teach, by what the user made of
// its stories since. A merge says something of a post on either side of it alone.
func eventLessons(in map[string]standing, chosen []store.Choice, graded map[store.Press]int) []weigh.Case {
	var out []weigh.Case
	at := map[[2]string]int{}
	for _, c := range chosen {
		if c.Kind != store.ChoiceEvent || c.Way != eventWay || len(c.Of) != 1 || len(c.Hints) != 1 || len(c.Hints[0]) == 0 || len(c.Hints[0]) > len(eventStart.Spread) {
			continue
		}
		hints := make([]float64, len(eventStart.Spread))
		copy(hints, c.Hints[0])
		one := c.Best == 1
		s, there := in[c.About]
		t, there2 := in[c.Of[0]]
		lesson := weigh.Case{Hints: hints, Right: one}
		switch {
		case there && there2 && s.story != t.story && (slices.Contains(s.apart, t.story) || slices.Contains(t.apart, s.story)):
			lesson.Right, lesson.Counts = false, asMuchAs
		case there && there2 && s.story == t.story && s.came != t.came:
			lesson.Right, lesson.Counts = true, asMuchAs
		case c.By == store.ChosenByUser:
			lesson.Counts = asMuchAs
		case graded[store.Press{Kind: c.Kind, About: c.About, Of: c.Of[0]}] != store.GradeLeft:
			lesson.Right, lesson.Counts = graded[store.Press{Kind: c.Kind, About: c.About, Of: c.Of[0]}] > 0, nearAs
		case c.By == store.ChosenByWeights:
			continue
		}
		// A pair the weights settled first and the model answered since is one
		// lesson, the last.
		pair := [2]string{c.About, c.Of[0]}
		if i, there := at[pair]; there {
			out[i] = lesson
			continue
		}
		at[pair] = len(out)
		out = append(out, lesson)
	}
	return out
}

// eventsFrom is what the lessons of each brief teach. Each brief is tried on what
// the others taught, so nothing is tried on what it learned from. The posts of a day
// and those beside what was told are one choice, and what was learned is used only
// where it did worse on neither: one may not get better at the other's cost.
func eventsFrom(cases [][]weigh.Case) Events {
	all := slices.Concat(cases...)
	e := Events{Weights: eventStart.Weights, Answers: len(all)}
	var trial weigh.Trial
	kinds := map[bool]*weigh.Trial{false: {}, true: {}}
	for i, held := range cases {
		others := slices.Concat(slices.Concat(cases[:i]...), slices.Concat(cases[i+1:]...))
		if len(held) == 0 || len(others) < eventLeast {
			continue
		}
		w := eventStart.Learn(others)
		for _, c := range held {
			learned, start := (w.Chance(c.Hints) >= 0.5) == c.Right, (eventStart.Weights.Chance(c.Hints) >= 0.5) == c.Right
			trial.Add(learned, start, max(c.Counts, 1))
			kinds[besideTold(c.Hints)].Add(learned, start, max(c.Counts, 1))
		}
	}
	e.Tried, e.Right, e.Start = trial.Tried, trial.Right, trial.Start
	if trial.Won() && kinds[false].Right >= kinds[false].Start && kinds[true].Right >= kinds[true].Start {
		e.Weights, e.Learned = eventStart.Learn(all), true
	}
	return e
}

// Events is what every brief's choices taught so far.
func (m *Memory) Events() (Events, error) {
	over, err := m.Settled()
	if err != nil {
		return Events{}, err
	}
	return m.events(over)
}

func (m *Memory) events(over Settled) (Events, error) {
	ids, err := m.Store.Briefs()
	if err != nil {
		return Events{}, err
	}
	ids = ids[max(0, len(ids)-store.LessonBriefs):]
	var cases [][]weigh.Case
	for _, id := range ids {
		chosen, err := over.Choices(id)
		if err != nil {
			return Events{}, err
		}
		if len(chosen) == 0 {
			continue
		}
		in, err := m.stood.Of(m.Store, id, standingOf)
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return Events{}, err
		}
		cases = append(cases, eventLessons(in, chosen, over.graded))
	}
	m.stood.Keep(ids)
	return eventsFrom(cases), nil
}

// Paired is what became of the pairs of one Collect, for the log: how many there
// were, Told of them with a post a brief before told, ToldAsked and ToldOff what Asked
// and Off are of those, Marks how many a story would be called told before by and
// Unmarked how many of these were said to be news, of how many the model or the user had said before, how many
// the weights settled, how many of those they were in doubt of, and how many the model was
// asked about. Off is how many of those it said other than they did, Checked how
// many of those asked they were sure of, and CheckedOff how many of them it said
// otherwise. The rest is of Events: whether what was learned is used, and how it
// did beside the start on briefs it never saw.
type Paired struct {
	Pairs      int     `json:"pairs"`
	Told       int     `json:"told"`
	ToldAsked  int     `json:"told_asked"`
	ToldOff    int     `json:"told_off"`
	Marks      int     `json:"marks"`
	Unmarked   int     `json:"unmarked"`
	Known      int     `json:"known"`
	Settled    int     `json:"settled"`
	InDoubt    int     `json:"in_doubt"`
	Asked      int     `json:"asked"`
	Off        int     `json:"off"`
	Checked    int     `json:"checked"`
	CheckedOff int     `json:"checked_off"`
	Learned    bool    `json:"learned"`
	Answers    int     `json:"answers"`
	Tried      float64 `json:"tried"`
	Right      float64 `json:"right"`
	Start      float64 `json:"start"`
	MS         int64   `json:"ms"`
}

// inHand is a pair nobody but the weights has said anything of.
type inHand struct {
	pair  stories.Pair
	one   bool
	doubt float64
}

// SameEvent settles every pair of brief, see stories.Same: by what the model or
// the user said of it before, by the model where the weights are least sure, and
// else by the weights. So it settles them all with no model too, or with one that
// stopped halfway, but for one with Marks, which is left out, and what that had said is kept. It is asked slots at once. A
// press of the user beside the middle moves how sure any of them was, see moved.
func (m *Memory) SameEvent(ctx context.Context, model stories.Model, slots int, brief string, pairs []stories.Pair, now func() time.Time) (map[[2]string]bool, Paired, error) {
	did := Paired{Pairs: len(pairs)}
	if len(pairs) == 0 {
		return nil, did, nil
	}
	over, err := m.Settled()
	if err != nil {
		return nil, did, err
	}
	chosen, err := over.Choices(brief)
	if err != nil {
		return nil, did, err
	}
	learned, err := m.events(over)
	if err != nil {
		return nil, did, err
	}
	did.Learned, did.Answers, did.Tried, did.Right, did.Start = learned.Learned, learned.Answers, learned.Tried, learned.Right, learned.Start
	said, err := m.carried(brief, over)
	if err != nil {
		return nil, did, err
	}
	for _, c := range chosen {
		if c.Kind != store.ChoiceEvent || len(c.Of) != 1 {
			continue
		}
		if _, there := said[[2]string{c.Of[0], c.About}]; !there || c.By != store.ChosenByWeights {
			said[[2]string{c.Of[0], c.About}] = c
		}
	}
	out := map[[2]string]bool{}
	var open []inHand
	for _, p := range pairs {
		if p.Told {
			did.Told++
		}
		if p.Marks {
			did.Marks++
		}
		if c, there := said[p.Key()]; there && c.By != store.ChosenByWeights {
			out[p.Key()] = moved(p, c.Best == 1, c.Sure, over.graded)
			did.Known++
			if p.Marks && !out[p.Key()] {
				did.Unmarked++
			}
			continue
		}
		one, doubt := learned.Says(p.Hints)
		if doubt >= inDoubt {
			did.InDoubt++
		}
		open = append(open, inHand{p, one, doubt})
	}
	slices.SortStableFunc(open, func(a, b inHand) int { return cmp.Compare(b.doubt, a.doubt) })
	var ask []inHand
	if model != nil {
		day, before, marks := apartTold(open)
		ask = slices.Concat(marks, toAsk(day, askedMost), toAsk(before, toldMost))
	}
	began := now()
	sures, failed := asked(ctx, model, slots, ask)
	did.MS = now().Sub(began).Milliseconds()
	var fresh []store.Choice
	for _, o := range open {
		one, doubt, by := o.one, o.doubt, store.ChosenByWeights
		if sure, there := sures[o.pair.Key()]; there {
			one, doubt, by = sure >= 0.5, min(sure, 1-sure), store.ChosenByModel
			did.Asked++
			if o.pair.Told {
				did.ToldAsked++
			}
			if one != o.one {
				did.Off++
				if o.pair.Told {
					did.ToldOff++
				}
			}
			if o.doubt < inDoubt {
				did.Checked++
				if one != o.one {
					did.CheckedOff++
				}
			}
			if o.pair.Marks && !one {
				did.Unmarked++
			}
		} else if o.pair.Marks {
			continue
		} else {
			did.Settled++
		}
		out[o.pair.Key()] = moved(o.pair, one, 1-doubt, over.graded)
		if before, there := said[o.pair.Key()]; there && by == store.ChosenByWeights && (before.Best == 1) == one {
			continue
		}
		c := store.Choice{Kind: store.ChoiceEvent, About: o.pair.B.ID, Of: []string{o.pair.A.ID}, Hints: [][]float64{o.pair.Hints}, Way: eventWay, Sure: 1 - doubt, By: by, At: now()}
		if one {
			c.Best = 1
		}
		fresh = append(fresh, c)
	}
	return out, did, errors.Join(failed, m.Store.AddChoices(brief, fresh))
}

// moved is whether p is one event once the user pressed Closer or Farther on it,
// where one is what was said of it, and sure how sure that was. What is kept is what
// was said, so a press taken back leaves the pair as it was.
func moved(p stories.Pair, one bool, sure float64, graded map[store.Press]int) bool {
	by := store.CloserBy
	switch graded[store.Press{Kind: store.ChoiceEvent, About: p.B.ID, Of: p.A.ID}] {
	case store.GradeFarther:
		by = -by
	case store.GradeCloser:
	default:
		return one
	}
	if !one {
		sure = 1 - sure
	}
	return sure+by >= 0.5
}

// carried is what the model or the user said of pairs of posts in the briefs a
// story of brief waited in before, by the pair, the newest over the older. The
// story came along with its posts, and it is grouped again here by what was said
// of them there, see stories.Moved.
func (m *Memory) carried(brief string, over Settled) (map[[2]string]store.Choice, error) {
	out := map[[2]string]store.Choice{}
	b, err := m.Store.Brief(brief)
	if err != nil {
		return nil, err
	}
	var before []string
	for _, s := range b.Stories {
		if len(s.Items) > 1 {
			before = append(before, s.WaitedIn...)
		}
	}
	slices.Sort(before)
	for _, id := range slices.Compact(before) {
		chosen, err := over.Choices(id)
		if err != nil {
			return nil, err
		}
		for _, c := range chosen {
			if c.Kind == store.ChoiceEvent && len(c.Of) == 1 && c.By != store.ChosenByWeights {
				out[[2]string{c.Of[0], c.About}] = c
			}
		}
	}
	return out, nil
}

// apartTold is the pairs of one day, those with a post an earlier brief told, and of
// these the ones a story would be called told before by, which are all asked about,
// each in the order they had.
func apartTold(open []inHand) (day, before, marks []inHand) {
	for _, o := range open {
		switch {
		case o.pair.Marks:
			marks = append(marks, o)
		case o.pair.Told:
			before = append(before, o)
		default:
			day = append(day, o)
		}
	}
	return day, before, marks
}

// toAsk is the pairs of open, those in most doubt first, the model is asked
// about: most of them, of which one in checkOne is one the weights are sure of,
// where there are any.
func toAsk(open []inHand, most int) []inHand {
	n := slices.IndexFunc(open, func(o inHand) bool { return o.doubt < inDoubt })
	if n < 0 {
		return open[:min(most, len(open))]
	}
	// The same ones at every Collect, by their names, so none is picked for what
	// anybody hopes it says.
	sure := slices.Clone(open[n:])
	slices.SortStableFunc(sure, func(a, b inHand) int { return cmp.Compare(lot(a.pair), lot(b.pair)) })
	checks := min(len(sure), max(1, min(n, most)/checkOne))
	return slices.Concat(open[:min(n, most-checks)], sure[:checks])
}

// lot is a number drawn from the names of p alone.
func lot(p stories.Pair) uint32 { return lotOf(p.A.ID, p.B.ID) }

func lotOf(a, b string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(a + " " + b))
	return h.Sum32()
}

// asked is how sure the model is that each of ask is one event, by its key, slots
// asked at once. One whose answer does not fit is left out, and so is every one
// after the model failed, which failed says.
func asked(ctx context.Context, model stories.Model, slots int, ask []inHand) (_ map[[2]string]float64, failed error) {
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
	out := map[[2]string]float64{}
	for i, o := range ask {
		switch err := errs[i]; {
		case err == nil:
			out[o.pair.Key()] = sures[i]
		case failed == nil && !errors.Is(err, stories.ErrNoFit) && !errors.Is(err, errPassedOver):
			failed = err
		}
	}
	return out, failed
}

// errPassedOver is a pair nobody was asked about once the model failed.
var errPassedOver = errors.New("the model failed on an earlier pair")
