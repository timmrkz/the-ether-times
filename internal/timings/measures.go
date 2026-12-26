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
	// line there is, not only the days the page looks at. 0 until there
	// are enough to say, see usualFrom.
	Usual  float64 `json:"usual"`
	Points []Point `json:"points"`

	// runs are the runs themselves of the days the page looks at, each
	// against what is usual for one, for what stands out. None are for a
	// measure of the language model or the Mac, which says it on its own
	// card, nor for the line, whose waits are looked at each on its own,
	// nor for Dictate, whose worst is a part of a second.
	runs  []Point
	usual float64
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
	// Build is the build a run was of, "" for a day, which may have many.
	Build string `json:"build,omitempty"`
}

// What is measured. One of the language model has a day a point, since an
// ask alone says little, and so has the work on one story, which takes as
// long as the story has pages. So have Dictate, pressed many times a day,
// and what the app takes of the Mac.
var measured = []Measure{
	{Key: "read", Unit: Millis},
	{Key: "group", Unit: Millis},
	{Key: "judge", Unit: Millis},
	{Key: "find", Unit: Millis},
	{Key: "batch", Unit: Millis},
	{Key: "research", Unit: Millis, Daily: true},
	{Key: "line", Unit: Millis, Daily: true},
	{Key: "write", Unit: Millis, Daily: true},
	{Key: "polish", Unit: Millis, Daily: true},
	{Key: "dictate", Unit: Millis, Daily: true},
	{Key: "speed", Unit: Tokens, Daily: true, More: true},
	{Key: "slot", Unit: Percent, Daily: true},
	{Key: "kept", Unit: Percent, Daily: true, More: true},
	{Key: "load", Unit: Millis},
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
	// points of a percentage it is at least.
	farBy     = 1.5
	farPoints = 10
)

// measure takes in what a run says of the measures. Only what was done to
// its end counts: a read that failed or work that was stopped says nothing
// of how fast it goes.
func (r *Reading) measure(run Run, steps []line) {
	perRun := func(key string, ms int64, of int) {
		// A run is one point: the language model loaded twice in it is the
		// longer of the two.
		if n := len(r.points[key]); n > 0 && r.points[key][n-1].Run == run.Key {
			last := &r.points[key][n-1]
			last.Value = max(last.Value, float64(ms))
			return
		}
		r.points[key] = append(r.points[key], Point{At: run.Began, Value: float64(ms), Run: run.Key, Of: of, Build: run.Build})
	}
	inLine := int64(0)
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
		case waitInLine:
			inLine += s.MS
			// Only a story waits in line, see Run.Behind.
			if run.Name == researching {
				r.daily("line", s.Began, s.MS, run.Key)
			}
		case writeRest:
			r.daily("dictate", run.at, s.MS, run.Key)
		case asking, waitForSlot, readPrompt, writeAnswer:
			r.spoke(s, run.Key)
		}
	}
	if run.End != trace.Done {
		return
	}
	switch run.Name {
	case loading:
		perRun("load", run.MS, 0)
	case findSources:
		// The batch after a Collect does a part of what a press does, so
		// neither says what is usual for the other.
		if run.batch {
			perRun("batch", run.MS, 0)
		} else {
			perRun("find", run.MS, 0)
		}
	case researching:
		perRun("research", run.MS-inLine, 0)
		r.daily("research", run.at, run.MS-inLine, run.Key)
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
// against every one there is.
func (r *Reading) measures() []Measure {
	of := map[string][]Point{}
	for key, days := range r.days {
		for _, d := range days {
			slices.Sort(d.ms)
			of[key] = append(of[key], Point{At: d.at, Value: float64(middle(d.ms)), Run: d.run, Of: len(d.ms)})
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
		m.runs, m.usual = r.judged(*m, r.points[m.Key])
		points := m.runs
		m.Usual = m.usual
		if m.Daily {
			points, m.Usual = r.judged(*m, of[m.Key])
		}
		m.Points = append([]Point{}, points[max(0, len(points)-shownPoints):]...)
	}
	return out
}

// judged are those of the points of m that are of the days the page looks
// at, in their order, with which of them are far from what is usual, and
// what that is, of all of them.
func (r *Reading) judged(m Measure, points []Point) ([]Point, float64) {
	all := slices.SortedStableFunc(slices.Values(points), func(a, b Point) int { return cmp.Compare(a.At, b.At) })
	usual := m.judge(all)
	return slices.DeleteFunc(all, func(p Point) bool { return p.At < r.from.UnixMilli() }), usual
}

// judge says what is usual for the points, 0 for too few, and marks those
// of them that are far from it.
func (m *Measure) judge(all []Point) float64 {
	if len(all) <= usualFrom {
		return 0
	}
	values := func(p []Point) []float64 {
		v := make([]float64, len(p))
		for i := range p {
			v[i] = p[i].Value
		}
		slices.Sort(v)
		return v
	}
	v := values(all)
	usual, low, high := middle(v), v[(len(v)-1)/4], v[(len(v)-1)*3/4]
	for i := range all {
		x := all[i].Value
		if m.More {
			all[i].Far = x < low-1.5*(high-low) && x*farBy <= usual
		} else {
			all[i].Far = x > high+1.5*(high-low) && x >= usual*farBy
		}
		if m.Unit == Percent && max(x-usual, usual-x) < farPoints {
			all[i].Far = false
		}
	}
	return middle(values(all[:len(all)-1]))
}
