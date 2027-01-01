package timings

import (
	"cmp"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/trace"
)

// Page is what the Performance page shows of the days it looks at. Times
// are in ms, moments in ms since 1970.
type Page struct {
	// Runs are the runs of those days, the newest first.
	Runs []Run `json:"runs"`
	// Kinds are the kinds of those runs with what is usual for each, by their
	// keys.
	Kinds []Kind `json:"kinds"`
	// Measures are how each part of the app does, in the order of
	// measured.
	Measures []Measure `json:"measures"`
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
	// Memory is the memory of words beside the language model.
	Memory MemoryModel `json:"memory_model"`
}

// Run is one run: a Collect, a Research, a Write.
type Run struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Kind is the key of its Kind.
	Kind  string `json:"kind"`
	Began int64  `json:"began"`
	// MS is how long it was worked on. What it stood in line while others had
	// their turn is no part of it: a queue is no problem of its own, it is gone
	// through sooner when each run is quicker.
	MS int64 `json:"ms"`
	// Took is how long the user waits for what it does: MS, but for Dictate,
	// of which that is the time from Stop to the words.
	Took  int64         `json:"took"`
	End   trace.Outcome `json:"end"`
	Build string        `json:"build"`
	Story string        `json:"story"`
	// Sources is how many sources it read, Found how many items they gave,
	// Judged how many stories it judged, and Pages how many pages it took notes
	// of in how many Turns.
	Sources int `json:"sources"`
	Found   int `json:"found"`
	Judged  int `json:"judged"`
	Pages   int `json:"pages"`
	Turns   int `json:"turns"`
	// Again is how many answers of the language model did not fit and were
	// asked for again, and AgainMS how long those took.
	Again   int   `json:"again"`
	AgainMS int64 `json:"again_ms"`
	// Held is the source that kept a Collect waiting after nearly every other
	// was read, 0 for none, and HeldMS for how long.
	Held   int64 `json:"held"`
	HeldMS int64 `json:"held_ms"`
	// Behind is the names of the runs an ask of it waited behind, that of the
	// longest wait, where it waited for long.
	Behind string `json:"behind"`
	// Updated says it is the first start of a build.
	Updated bool `json:"updated"`
	// Before says it is research done to its end, of a story that was researched
	// to the end before. It often has fewer pages left to read, so what is usual, the
	// days and the builds go by the first research of each story alone.
	Before bool `json:"before"`
	// Far says it took far longer than is usual for its kind, Why what it took
	// longer for, and Parts what its time went into.
	Far bool    `json:"far"`
	Why []Cause `json:"why"`
	// Stuck says it failed and none of its kind was done since, so what is
	// wrong is wrong still.
	Stuck bool    `json:"stuck"`
	Parts []Spent `json:"parts"`

	// at is Began where the Mac was, whose day it counts to.
	at time.Time
}

// Sum is what the language model's time went into, or one of the runs it
// was asked in, over the days the page looks at: how often and how long together.
type Sum struct {
	Name  string `json:"name"`
	Times int    `json:"times"`
	All   int64  `json:"all"`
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
	names map[string]string
	// runs are every run there is, also those from before the days looked at,
	// which say what is usual.
	runs   []Run
	asks   map[string]*Sum
	work   map[string]*Sum
	behind map[string]*Sum
	// points are the measures of a run, by the measure.
	points map[string][]Point
	// days are the measures of a day, by the measure and the day.
	days  map[string]map[string]*day
	speed map[string]*spoken
	// starts are the readings of the Mac by the start of the app, most the
	// most memory of each day, and quiet what each used while nothing ran, see
	// mac.go.
	starts map[string]*Start
	most   map[string]*Point
	quiet  map[string]*rests
	// why is why a day of a kind was slow, by the kind and the day.
	why map[string][]Cause
	// researched are the stories researched to the end so far.
	researched map[string]bool
	// memory is what the memory of words took.
	memory remembered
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

// New is a Reading for the page as app looks at it, one start of it, of
// the days since from.
func New(app string, from time.Time) *Reading {
	return &Reading{app: app, from: from,
		open: map[string]*going{}, names: map[string]string{}, asks: map[string]*Sum{}, work: map[string]*Sum{}, behind: map[string]*Sum{},
		points: map[string][]Point{}, days: map[string]map[string]*day{}, speed: map[string]*spoken{},
		starts: map[string]*Start{}, most: map[string]*Point{}, quiet: map[string]*rests{}, why: map[string][]Cause{},
		researched: map[string]bool{},
	}
}

// Read reads the lines of one file. The files are read from the oldest to
// the newest.
func (r *Reading) Read(file io.Reader) error {
	return lines(file, r.add)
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
	p := Page{Runs: []Run{}, Kinds: r.kinds(), Asks: sums(r.asks), Work: sums(r.work), Behind: sums(r.behind)}
	for _, run := range r.runs {
		if !run.at.Before(r.from) {
			p.Runs = append(p.Runs, run)
		}
	}
	slices.SortStableFunc(p.Runs, func(a, b Run) int { return cmp.Compare(b.Began, a.Began) })
	p.Starts = r.mac()
	p.Measures = r.measures(p.Kinds)
	p.Builds = r.builds()
	p.Memory = r.memory.model()
	return p
}

// ended takes in a run whose end is known, and lets go of its steps.
func (r *Reading) ended(key string, g *going) {
	b := g.begin
	run := Run{Key: key, Name: b.Name, Kind: b.Name, Began: b.Began.UnixMilli(), MS: b.MS, End: b.End, Build: b.Build, Story: b.Story, at: b.Began, Updated: b.Updated, Why: []Cause{}}
	if b.Name == findSources && b.After == true {
		run.Kind = batch
	}
	if b.Name == researching && b.Story != "" && b.End == trace.Done {
		run.Before = r.researched[b.Story]
		r.researched[b.Story] = true
	}
	var inLine []span
	rest, longest := int64(0), slotFrom.Milliseconds()
	for _, s := range g.steps {
		switch s.Name {
		case readSources:
			run.Sources += s.Sources
			run.Found += s.Found
		case judgeStory:
			run.Judged++
		case takeTurn:
			run.Turns++
		case notePage:
			run.Pages++
		case waitInLine:
			inLine = append(inLine, spanOf(s))
		case writeRest:
			rest += s.MS
		case asking:
			if s.Fits != nil && !*s.Fits {
				run.Again++
				run.AgainMS += s.MS
			}
		case waitForSlot:
			if s.MS >= longest {
				longest, run.Behind = s.MS, r.waitedBehind(s)
			}
		}
	}
	run.MS = max(0, run.MS-covered(inLine))
	run.Took, run.Parts = run.MS, partsOf(run.MS, g.steps)
	if b.Name == dictating {
		// The rest of its time the user spoke, which is no work of the app.
		run.Took, run.Parts = rest, []Spent{}
	}
	run.Held, run.HeldMS = heldUp(g.steps)
	r.measure(run, g.steps)
	r.runs = append(r.runs, run)
	if !b.Began.Before(r.from) {
		r.count(run, g.steps)
		r.remembers(run, g.steps)
	}
}

// count counts what the language model's time went into in a run.
func (r *Reading) count(run Run, steps []line) {
	// The reading and the writing of an ask, by the ask.
	worked, whole := map[string]int64{}, int64(0)
	for _, s := range steps {
		if s.Name == readPrompt || s.Name == writeAnswer {
			worked[s.In] += s.MS
			whole += s.MS
		}
	}
	if whole > 0 {
		counted(r.work, run.Name, whole)
	}
	for _, s := range steps {
		switch s.Name {
		case asking:
			counted(r.asks, s.Ask, worked[s.Span])
		case waitForSlot:
			counted(r.behind, r.waitedBehind(s), s.MS)
		}
	}
}

const (
	// heldFrom is how long a source has to hold up a Collect to be named,
	// and heldPart how much of the reading, one part in heldPart.
	heldFrom = 5 * time.Second
	heldPart = 4
	// heldFew is how many sources that go on after the others still count
	// as holding up a Collect, rather than being its ordinary end.
	heldFew = 3
	// slotFrom is how long an ask has to wait for the model to be named.
	slotFrom = 30 * time.Second
)

// heldUp is the source that held up a collection, 0 for none, and for how long.
// The sources are read beside each other, so one holds it up by going on after
// the others: the reading is over when the last one is. A few that go on together
// are one wait, which the longest of them made.
func heldUp(steps []line) (source, ms int64) {
	var read []line
	for _, s := range steps {
		if s.Name == readSource && s.Source != 0 {
			read = append(read, s)
		}
	}
	if len(read) < 2*heldFew {
		return 0, 0
	}
	slices.SortFunc(read, func(a, b line) int { return b.ended().Compare(a.ended()) })
	first := slices.MinFunc(read, func(a, b line) int { return a.Began.Compare(b.Began) }).Began
	last := read[0].ended()
	few, gap := 0, time.Duration(0)
	for i := range heldFew {
		if g := read[i].ended().Sub(read[i+1].ended()); g > gap {
			few, gap = i+1, g
		}
	}
	held := last.Sub(read[few].ended())
	if few == 0 || held < heldFrom || held*heldPart < last.Sub(first) {
		return 0, 0
	}
	slow := slices.MaxFunc(read[:few], func(a, b line) int { return cmp.Compare(a.MS, b.MS) })
	return slow.Source, held.Milliseconds()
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

// counted counts one more of name, of ms.
func counted(in map[string]*Sum, name string, ms int64) {
	s := in[name]
	if s == nil {
		s = &Sum{Name: name}
		in[name] = s
	}
	s.Times++
	s.All += ms
}

// sums are the sums, the one that took the longest altogether first.
func sums(of map[string]*Sum) []Sum {
	out := make([]Sum, 0, len(of))
	for _, s := range of {
		out = append(out, *s)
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
