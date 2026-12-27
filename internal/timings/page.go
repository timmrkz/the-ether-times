package timings

import (
	"cmp"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/engine/trace"
)

// Page is what the Performance page shows of the days it looks at. Times
// are in ms, moments in ms since 1970.
type Page struct {
	// Runs are the runs of those days, the newest first.
	Runs []Run `json:"runs"`
	// Measures are how each part of the app does, in the order of
	// measured.
	Measures []Measure `json:"measures"`
	// Out is what stands out in those days, what cost the most first.
	Out []Outlier `json:"out"`
	// Steps are the steps by name, the one that took the longest
	// altogether first.
	Steps []Sum `json:"steps"`
	// Asks is what the language model's time went into, by which ask it
	// was: the reading and the writing alone, with no wait.
	Asks []Sum `json:"asks"`
	// Work is the same time by the run it was asked in: a Research, a
	// Write, a Collect.
	Work []Sum `json:"work"`
	// Behind is what the asks that waited for a slot waited for, by the
	// name of the run that held it.
	Behind []Sum `json:"behind"`
	// Starts are the starts of the app in those days with what each took
	// of the Mac, the newest first.
	Starts []Start `json:"starts"`
	// Builds is how the parts do over the builds of the app.
	Builds Builds `json:"builds"`
}

// Run is one run: a Collect, a Research, a Write.
type Run struct {
	Key   string        `json:"key"`
	Name  string        `json:"name"`
	Began int64         `json:"began"`
	MS    int64         `json:"ms"`
	End   trace.Outcome `json:"end"`
	Build string        `json:"build"`
	Story string        `json:"story"`
	// Sources is how many sources it read, Found how many items they gave
	// and Judged how many stories it judged.
	Sources int `json:"sources"`
	Found   int `json:"found"`
	Judged  int `json:"judged"`
	// Updated says it is the first start of a build.
	Updated bool `json:"updated"`
	// Model is how much of it the language model worked, and Waited how
	// much more of it something waited while the model did nothing for it.
	// What is left is everything else.
	Model  int64 `json:"model"`
	Waited int64 `json:"waited"`
	// Behind is how long the run stood in line while others had their turn.
	// A queue is no problem of its own: it is gone through sooner when each
	// run is quicker. So that is no waiting and in none of the other
	// numbers, MS neither, which is how long the run was worked on.
	Behind int64 `json:"behind"`

	// batch says it is the batch of Find sources after a Collect.
	batch bool
	// at is Began where the Mac was, whose day it counts to.
	at time.Time
}

// Sum is a step, or a part of one, over the days the page looks at.
type Sum struct {
	Name string `json:"name"`
	// Source is the source it is about, 0 for none.
	Source int64 `json:"source"`
	Times  int   `json:"times"`
	// Usual is the time in the middle, High what one in ten took longer
	// than, Most the longest and All every time together.
	Usual int64 `json:"usual"`
	High  int64 `json:"high"`
	Most  int64 `json:"most"`
	All   int64 `json:"all"`
	// Failed is how many of the times it failed, for an ask an answer
	// that did not fit too.
	Failed int `json:"failed"`
	// Parts are the sources of reading a source and the asks of asking.
	Parts []Sum `json:"parts"`
}

// Reading reads the lines from the oldest to the newest and keeps what the
// page needs of them.
type Reading struct {
	// app is the start of the app that runs now, whose runs without an end
	// are still going, and from the first moment the page looks at.
	app  string
	from time.Time

	open map[string]*going
	// names is every run's name, for the ones an ask waited behind.
	names  map[string]string
	runs   []Run
	steps  map[string]*tally
	asks   map[string]*tally
	work   map[string]*tally
	behind map[string]*tally
	// points are the measures of a run, by the measure.
	points map[string][]Point
	// days are the measures of a day, by the measure and the day.
	days  map[string]map[string]*day
	speed map[string]*spoken
	out   map[string]*Outlier
	// slowest is how often each source was the slowest of a Collect, and
	// collects of how many.
	slowest  map[int64][]slowed
	collects int
	// held are the runs a source held up, and holders those sources.
	held    map[string]bool
	holders map[int64]bool
	// waited is how long the asks of a run waited that are named for it.
	waited map[string]int64
	// starts are the readings of the Mac by the start of the app, most the
	// most memory of each day, quiet what each used while nothing ran, and
	// kept the runs that left memory behind, see mac.go.
	starts map[string]*Start
	most   map[string]*Point
	quiet  map[string]*rests
	kept   []Outlier
}

// going is a run whose end was not read yet, with the steps that ended.
type going struct {
	begin line
	steps []line
}

// day is the times of one day's runs, for the one in the middle, and the
// longest of them with its run.
type day struct {
	at   int64
	ms   []int64
	most int64
	run  string
}

// spoken is what the language model did in a day: the tokens it wrote,
// read and had read before, when it was writing, and how long its asks
// took and waited for a slot, with the run of the longest wait.
type spoken struct {
	at                  int64
	written, read, kept int64
	writing             []span
	asked, waited       int64
	longest             int64
	run                 string
}

// tally is the times of a step.
type tally struct {
	ms     []int64
	failed int
	source int64
	parts  map[string]*tally
}

// New is a Reading for the page as app looks at it, one start of it, of
// the days since from.
func New(app string, from time.Time) *Reading {
	return &Reading{app: app, from: from,
		open: map[string]*going{}, names: map[string]string{}, steps: map[string]*tally{}, asks: map[string]*tally{}, work: map[string]*tally{}, behind: map[string]*tally{},
		points: map[string][]Point{}, days: map[string]map[string]*day{}, speed: map[string]*spoken{}, out: map[string]*Outlier{},
		slowest: map[int64][]slowed{}, held: map[string]bool{}, holders: map[int64]bool{}, waited: map[string]int64{},
		starts: map[string]*Start{}, most: map[string]*Point{}, quiet: map[string]*rests{},
	}
}

// Read reads the lines of one file. The files are read from the oldest to
// the newest.
func (r *Reading) Read(file io.Reader) error {
	return lines(file, func([]byte) bool { return true }, r.add)
}

func (r *Reading) add(l line) {
	r.takes(l)
	key := l.key()
	g := r.open[key]
	if g == nil {
		g = &going{}
		r.open[key] = g
	}
	switch {
	case l.In != "":
		g.steps = append(g.steps, l)
	case l.End == trace.Running:
		g.begin = l
		r.names[key] = l.Name
	default:
		g.begin = l
		r.names[key] = l.Name
		r.ended(key, g)
		delete(r.open, key)
	}
}

// Page is what was read, worked out.
func (r *Reading) Page() Page {
	// What is left has no end. A step whose run's first line was in a file
	// that is gone is of a run nobody can name.
	for _, key := range slices.Sorted(maps.Keys(r.open)) {
		g := r.open[key]
		if g.begin.Name == "" {
			continue
		}
		g.begin.End = Cut
		if g.begin.App == r.app {
			g.begin.End = trace.Running
		}
		for _, s := range g.steps {
			g.begin.MS = max(g.begin.MS, s.ended().Sub(g.begin.Began).Milliseconds())
		}
		r.ended(key, g)
	}
	clear(r.open)
	p := Page{Runs: append([]Run{}, r.runs...), Steps: sums(r.steps), Asks: sums(r.asks), Work: sums(r.work), Behind: sums(r.behind)}
	slices.SortStableFunc(p.Runs, func(a, b Run) int { return cmp.Compare(b.Began, a.Began) })
	p.Starts = r.mac()
	p.Measures = r.measures()
	p.Out = r.outliers(p.Measures)
	p.Builds = r.builds()
	return p
}

// ended takes in a run whose end is known, and lets go of its steps.
func (r *Reading) ended(key string, g *going) {
	b := g.begin
	run := Run{Key: key, Name: b.Name, Began: b.Began.UnixMilli(), MS: b.MS, End: b.End, Build: b.Build, Story: b.Story, at: b.Began, batch: b.After == true, Updated: b.Updated}
	var model, waits, inLine []span
	if does(b.Name) == Models {
		// The language model loaded ahead of any ask is a run by itself.
		model = append(model, spanOf(b))
	}
	for _, s := range g.steps {
		switch {
		case s.Name == readSources:
			run.Sources += s.Sources
			run.Found += s.Found
		case s.Name == judgeStory:
			run.Judged++
		case does(s.Name) == Models:
			model = append(model, spanOf(s))
		case s.Name == waitInLine:
			inLine = append(inLine, spanOf(s))
		case does(s.Name) == Waits:
			waits = append(waits, spanOf(s))
		}
	}
	run.Model = covered(model)
	run.Waited = covered(append(waits, model...)) - run.Model
	run.Behind = covered(inLine)
	run.MS = max(0, run.MS-run.Behind)
	r.measure(run, g.steps)
	if b.Began.Before(r.from) {
		return
	}
	r.runs = append(r.runs, run)
	r.count(run, b, g.steps)
	r.notice(run, g.steps)
}

// count counts a run, which began as b says, and its steps under their
// names.
func (r *Reading) count(run Run, b line, steps []line) {
	// The reading and the writing of an ask, by the ask.
	worked, whole := map[string]int64{}, int64(0)
	for _, s := range steps {
		if s.Name == readPrompt || s.Name == writeAnswer {
			worked[s.In] += s.MS
			whole += s.MS
		}
	}
	if whole > 0 {
		tallied(r.work, run.Name, line{MS: whole})
	}
	b.MS = run.MS
	tallied(r.steps, run.Name, b)
	for _, s := range steps {
		if s.Name == waitInLine {
			continue
		}
		t := tallied(r.steps, s.Name, s)
		switch s.Name {
		case readSource:
			if s.Source != 0 {
				tallied(t.parts, strconv.FormatInt(s.Source, 10), s).source = s.Source
			}
		case asking:
			tallied(t.parts, s.Ask, s)
			s.MS = worked[s.Span]
			tallied(r.asks, s.Ask, s)
		case waitForSlot:
			tallied(r.behind, r.waitedBehind(s), s)
		}
	}
}

// waitedBehind is the names of the runs a wait for a slot was behind, each
// once, "" when no line says.
func (r *Reading) waitedBehind(s line) string {
	var names []string
	for id := range strings.FieldsSeq(s.Behind) {
		if n := r.names[s.App+"/"+id]; n != "" && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return strings.Join(names, " and ")
}

// tallied counts s under name.
func tallied(in map[string]*tally, name string, s line) *tally {
	t := in[name]
	if t == nil {
		t = &tally{parts: map[string]*tally{}}
		in[name] = t
	}
	t.ms = append(t.ms, s.MS)
	if s.End == trace.Failed || s.Fits != nil && !*s.Fits {
		t.failed++
	}
	return t
}

// sums are the tallies worked out, the one that took the longest
// altogether first.
func sums(of map[string]*tally) []Sum {
	out := make([]Sum, 0, len(of))
	for name, t := range of {
		slices.Sort(t.ms)
		s := Sum{Name: name, Source: t.source, Times: len(t.ms), Usual: middle(t.ms), High: t.ms[(len(t.ms)-1)*9/10],
			Most: t.ms[len(t.ms)-1], Failed: t.failed, Parts: sums(t.parts)}
		for _, ms := range t.ms {
			s.All += ms
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Sum) int { return cmp.Or(cmp.Compare(b.All, a.All), cmp.Compare(a.Name, b.Name)) })
	return out
}

// middle is the one in the middle of sorted, of an even number the lower
// of the two, so it is always a time there was.
func middle[T any](sorted []T) T { return sorted[(len(sorted)-1)/2] }

// span is a stretch of time, in ms since 1970.
type span struct{ from, to int64 }

func spanOf(l line) span { return span{l.Began.UnixMilli(), l.Began.UnixMilli() + l.MS} }

// covered is how long the spans cover together, what two of them share
// counted once.
func covered(spans []span) int64 {
	spans = slices.SortedFunc(slices.Values(spans), func(a, b span) int { return cmp.Compare(a.from, b.from) })
	var all, to int64
	for _, s := range spans {
		if from := max(s.from, to); s.to > from {
			all += s.to - from
			to = s.to
		}
	}
	return all
}
