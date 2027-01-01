package timings

import (
	"cmp"
	"slices"
	"time"

	"ethertimes/engine/trace"
)

// Unit is what a measure is counted in.
type Unit string

const (
	Millis    Unit = "ms"
	Tokens    Unit = "tokens"
	Percent   Unit = "percent"
	Megabytes Unit = "mb"
	Words     Unit = "words"
)

// Measure is how one part of the app does, run by run or day by day.
type Measure struct {
	Key  string `json:"key"`
	Unit Unit   `json:"unit"`
	// Daily says each point is a day and not a run, and More that a higher
	// one is a better one.
	Daily bool `json:"daily"`
	More  bool `json:"more"`
	// Usual is the point in the middle of all but the last, over every
	// line there is, not only the days the page looks at, and for a day of a
	// kind of run Kind.Usual. 0 until there are enough to say, see usualFrom.
	Usual  float64 `json:"usual"`
	Points []Point `json:"points"`

	// mixed says how long it takes goes by how much there was to do, so Builds
	// has its parts and not it.
	mixed bool
	// apart says its points are not held against each other, so none is usual and none is far from it: the
	// first pouring of a start takes in everything, and the next a few texts.
	apart bool
}

// Point is one run or one day of a measure.
type Point struct {
	At    int64   `json:"at"`
	Value float64 `json:"value"`
	// Run is the run it is of, on a day the one that was the slowest.
	Run string `json:"run"`
	// Of is how many it counts, the sources read or the stories judged.
	Of int `json:"of"`
	// Far says it is worse than is usual by more than the measure varies.
	Far bool `json:"far"`
	// Why is what a day of Research, Write or Polish took longer for, where it did.
	Why []Cause `json:"why,omitempty"`
	// Build is the build a run was of, "" for a day, which may have many.
	Build string `json:"build,omitempty"`
}

// What is measured. One of the language model has a day a point, since an
// ask alone says little, and so has the work on one story, which takes as
// long as the story has pages. So have Dictate, pressed many times a day,
// and what the app takes of the Mac.
var measured = []Measure{
	{Key: "collect", Unit: Millis, mixed: true},
	{Key: "read", Unit: Millis},
	{Key: "group", Unit: Millis},
	{Key: "judge", Unit: Millis},
	{Key: "find", Unit: Millis},
	{Key: "batch", Unit: Millis},
	{Key: "research", Unit: Millis, Daily: true},
	{Key: "write", Unit: Millis, Daily: true},
	{Key: "polish", Unit: Millis, Daily: true},
	{Key: "dictate", Unit: Millis, Daily: true},
	{Key: "window", Unit: Millis},
	{Key: "speed", Unit: Tokens, Daily: true, More: true},
	{Key: "slot", Unit: Percent, Daily: true},
	{Key: "kept", Unit: Percent, Daily: true, More: true},
	{Key: "load", Unit: Millis},
	{Key: "knows", Unit: Words, More: true, mixed: true, apart: true},
	{Key: "pour", Unit: Millis, mixed: true, apart: true},
	{Key: "learn", Unit: Millis, mixed: true},
	{Key: "light", Unit: Millis},
	{Key: "memory", Unit: Megabytes, Daily: true},
	{Key: "rest", Unit: Percent, Daily: true},
}

const (
	// usualFrom is how many points before the last there have to be until
	// one of them can be called usual.
	usualFrom = 3
	// shownPoints is how many points of a measure the page draws, as many
	// as stand beside each other on a card.
	shownPoints = 24
	// judgedFrom is how many stories a judging needs until its time for
	// one story means something: the first ask reads the whole prompt.
	judgedFrom = 5
	// farBy is how many times the usual something is to be far from it,
	// beside lying outside of what the measure varies by, the fence of a
	// box plot, one and a half times the middle half. farPoints is how many
	// points of a percentage it is at least, and farMillis how much longer a
	// time, since nobody sees less.
	farBy     = 1.5
	farPoints = 10
	farMillis = 150
)

// measure takes in what a run says of the measures. Only what was done to
// its end counts: a read that failed or work that was stopped says nothing
// of how fast it goes.
func (r *Reading) measure(run Run, steps []line) {
	var lit []int64
	var learnt []line
	perRun := func(key string, ms int64, of int) {
		// A run is one point: the language model loaded twice in it is the
		// longer of the two.
		if n := len(r.points[key]); n > 0 && r.points[key][n-1].Run == run.Key {
			last := &r.points[key][n-1]
			if float64(ms) > last.Value {
				last.Value, last.Of = float64(ms), of
			}
			return
		}
		r.points[key] = append(r.points[key], Point{At: run.Began, Value: float64(ms), Run: run.Key, Of: of, Build: run.Build})
	}
	for _, s := range steps {
		if s.End != trace.Done {
			continue
		}
		switch s.Name {
		case readSources:
			perRun("read", s.MS, s.Sources)
		case grouping:
			perRun("group", s.MS, 0)
		case judging:
			if run.Judged >= judgedFrom {
				perRun("judge", s.MS/int64(run.Judged), run.Judged)
			}
		case loading:
			perRun("load", s.MS, 0)
		case pouring:
			if s.Knows > 0 && s.Words > 0 {
				perRun("knows", int64(s.Knows), s.OfTexts)
				perRun("pour", s.MS, s.Texts)
			}
		case learning:
			// Until 1 January 2027 it held the pouring and the bubbles too, and said no pages.
			if s.Pages > 0 {
				learnt = append(learnt, s)
			}
		case shining:
			lit = append(lit, s.MS)
		case writeRest:
			r.daily("dictate", run.at, s.MS, run.Key)
		case asking, waitForSlot, readPrompt, writeAnswer:
			r.spoke(s, run.Key)
		}
	}
	// A run of the Laboratory tells many stories, of which the one in the middle says how long one takes.
	if len(learnt) > 0 {
		slices.SortStableFunc(learnt, func(a, b line) int { return cmp.Compare(a.MS, b.MS) })
		one := middle(learnt)
		perRun("learn", one.MS, one.Stories)
	}
	if len(lit) > 0 {
		perRun("light", median(lit), len(lit))
	}
	if run.End != trace.Done || run.Before {
		return
	}
	switch run.Name {
	case collecting:
		perRun("collect", run.MS, run.Judged)
	case opening:
		perRun("window", run.MS, 0)
	case loading:
		perRun("load", run.MS, 0)
	case findSources:
		// The batch after a Collect does a part of what a press does, so
		// neither says what is usual for the other.
		if run.Kind == batch {
			perRun("batch", run.MS, 0)
		} else {
			perRun("find", run.MS, 0)
		}
	case researching:
		perRun("research", run.MS, 0)
		r.daily("research", run.at, run.MS, run.Key)
	case writing:
		perRun("write", run.MS, 0)
		r.daily("write", run.at, run.MS, run.Key)
	case polishing:
		perRun("polish", run.MS, 0)
		r.daily("polish", run.at, run.MS, run.Key)
	}
}

// daily takes in how long something took on the day of at.
func (r *Reading) daily(key string, at time.Time, ms int64, run string) {
	days := r.days[key]
	if days == nil {
		days = map[string]*day{}
		r.days[key] = days
	}
	d := days[at.Format(time.DateOnly)]
	if d == nil {
		d = &day{at: at.UnixMilli()}
		days[at.Format(time.DateOnly)] = d
	}
	d.at = min(d.at, at.UnixMilli())
	d.ms = append(d.ms, ms)
	if ms >= d.most {
		d.most, d.run = ms, run
	}
}

// spoke takes in a step of an ask of the language model.
func (r *Reading) spoke(s line, run string) {
	at := s.Began.UnixMilli()
	d := r.speed[s.Began.Format(time.DateOnly)]
	if d == nil {
		d = &spoken{at: at, run: run}
		r.speed[s.Began.Format(time.DateOnly)] = d
	}
	d.at = min(d.at, at)
	switch s.Name {
	case asking:
		d.asked += s.MS
	case waitForSlot:
		d.waited += s.MS
		if s.MS > d.longest {
			d.longest, d.run = s.MS, run
		}
	case readPrompt:
		d.read += s.Tokens
		d.kept += s.Kept
	case writeAnswer:
		d.written += s.Tokens
		d.writing = append(d.writing, spanOf(s))
	}
}

// measures are the measures of the days the page looks at, each point
// against every one there is. What is usual for a run of a kind is said once, so
// a day of it goes by the same time as its runs do.
func (r *Reading) measures(kinds []Kind) []Measure {
	of := map[string][]Point{}
	for key, days := range r.days {
		for date, d := range days {
			slices.Sort(d.ms)
			of[key] = append(of[key], Point{At: d.at, Value: float64(middle(d.ms)), Run: d.run, Of: len(d.ms), Why: r.why[key+date]})
		}
	}
	for _, d := range r.speed {
		day := func(key string, part, whole int64, scale float64) {
			if whole > 0 {
				of[key] = append(of[key], Point{At: d.at, Value: scale * float64(part) / float64(whole), Run: d.run})
			}
		}
		day("speed", d.written, covered(d.writing), 1000)
		day("slot", d.waited, d.asked, 100)
		day("kept", d.kept, d.kept+d.read, 100)
	}
	for _, top := range r.most {
		of["memory"] = append(of["memory"], *top)
	}
	for _, d := range r.quiet {
		of["rest"] = append(of["rest"], Point{At: d.at, Value: 100 * float64(d.cpu) / float64(d.ms), Run: d.run})
	}
	out := slices.Clone(measured)
	for i := range out {
		m := &out[i]
		points := r.points[m.Key]
		if m.Daily {
			points = of[m.Key]
		}
		usual := 0.
		if i := slices.IndexFunc(kinds, func(k Kind) bool { return k.Key == m.Key }); i >= 0 && m.Daily && m.Unit == Millis {
			usual = float64(kinds[i].Usual)
		}
		points, m.Usual = r.judged(*m, points, usual)
		m.Points = append([]Point{}, points[max(0, len(points)-shownPoints):]...)
	}
	return out
}

// judged are those of the points of m that are of the days the page looks
// at, in their order, with which of them are far from what is usual, and
// what that is, of all of them, or the one given where it is not 0.
func (r *Reading) judged(m Measure, points []Point, given float64) ([]Point, float64) {
	all := slices.SortedStableFunc(slices.Values(points), func(a, b Point) int { return cmp.Compare(a.At, b.At) })
	usual := 0.
	if !m.apart {
		usual = m.judgeBy(all, all, given)
	}
	return slices.DeleteFunc(all, func(p Point) bool { return p.At < r.from.UnixMilli() }), usual
}

// judge says what is usual for the points, 0 for too few, and marks those
// of them that are far from it.
func (m *Measure) judge(all []Point) float64 { return m.judgeBy(all, all, 0) }

// judgeBy judges all by the points in base, the oldest first, and by given in place of
// the one in their middle where it is not 0, so what is far is far from the very
// time that is shown.
func (m *Measure) judgeBy(all, base []Point, given float64) float64 {
	if len(base) <= usualFrom {
		return given
	}
	values := func(p []Point) []float64 {
		v := make([]float64, len(p))
		for i := range p {
			v[i] = p[i].Value
		}
		slices.Sort(v)
		return v
	}
	v := values(base)
	usual, low, high := cmp.Or(given, middle(v)), v[(len(v)-1)/4], v[(len(v)-1)*3/4]
	for i := range all {
		x := all[i].Value
		if m.More {
			all[i].Far = x < low-1.5*(high-low) && x*farBy <= usual
		} else {
			all[i].Far = x > high+1.5*(high-low) && x >= usual*farBy
		}
		if by := max(x-usual, usual-x); m.Unit == Percent && by < farPoints || m.Unit == Millis && by < farMillis {
			all[i].Far = false
		}
	}
	return cmp.Or(given, middle(values(base[:len(base)-1])))
}
