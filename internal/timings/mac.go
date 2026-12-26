package timings

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"ethertimes/engine/trace"
)

// What the app takes of the Mac: its memory and its processor, which a run
// says as it begins, as it ends and between the steps it is made of, see
// Timings in docs/LOGGING.md. The memory is read back over a whole start
// of the app, since what a piece of work leaves behind shows only in what
// comes after it.

const (
	// keepsFrom is how much more memory there has to be after a run than
	// before it, until the app closes, to be named, in MB, and
	// keepsStarts in how many starts of the app, beside being so in more
	// than half of those it ran in.
	keepsFrom   = 200
	keepsStarts = 2
	// keepsAfter is how long after a run its memory still has to be there.
	// The app gives back what a run took within one to three minutes.
	keepsAfter = 5 * time.Minute
	// restFrom is how long nothing has to run until the processor used
	// meanwhile says anything.
	restFrom = 30 * time.Second
)

// Start is one start of the app: what it took of the Mac while it was open.
type Start struct {
	App   string `json:"app"`
	Build string `json:"build"`
	// Taken are its readings, the first one first.
	Taken []Taken `json:"taken"`
	// Rests are the stretches in which no run was going.
	Rests []Rest `json:"rests"`
	// Kept is what runs left behind in memory until the app closed.
	Kept []Kept `json:"kept"`
}

// Taken is one reading, at a run or a step of one.
type Taken struct {
	At int64 `json:"at"`
	// AppMB is the memory of the app itself, and WindowMB that of the page
	// in its window, 0 where the Mac did not say.
	AppMB    int64 `json:"appMB"`
	WindowMB int64 `json:"windowMB"`
	// Name is the run or the step, Begins whether it just began rather
	// than ended, and Run the run it is of.
	Name   string `json:"name"`
	Begins bool   `json:"begins"`
	Run    string `json:"run"`
	// whole says it is the run itself, and appCPU and windowCPU are the
	// processor time used so far, in ms, and awake how long the Mac
	// was awake.
	whole             bool
	appCPU, windowCPU int64
	awake             int64
	// at is At where the Mac was, whose day it counts to.
	at time.Time
}

func (t Taken) mb() int64 { return t.AppMB + t.WindowMB }

// Rest is a stretch in which no run was going, and Percent how much of one
// core of the processor the app and its page used while the Mac was awake in
// it.
type Rest struct {
	From    int64   `json:"from"`
	To      int64   `json:"to"`
	Percent float64 `json:"percent"`
}

// Kept is a run after which the app's own memory never came back down to
// what it was, and by how much.
type Kept struct {
	Run  string `json:"run"`
	Name string `json:"name"`
	At   int64  `json:"at"`
	MB   int64  `json:"mb"`
}

// day is the day a reading counts to.
func (t Taken) day() string { return t.at.Format(time.DateOnly) }

// takes takes in the reading on a line, where there is one.
func (r *Reading) takes(l line) {
	if l.AppMB <= 0 {
		return
	}
	s := r.starts[l.App]
	if s == nil {
		s = &Start{App: l.App, Taken: []Taken{}, Rests: []Rest{}, Kept: []Kept{}}
		r.starts[l.App] = s
	}
	if l.Build != "" {
		s.Build = l.Build
	}
	at := l.ended()
	s.Taken = append(s.Taken, Taken{At: at.UnixMilli(), AppMB: l.AppMB, WindowMB: l.WindowMB, Name: l.Name, Begins: l.End == trace.Running,
		Run: l.key(), whole: l.In == "", appCPU: l.AppCPU, windowCPU: l.WindowCPU, awake: l.Awake, at: at})
}

// mac is the starts of the days the page looks at, the newest first. What
// each day says of the memory and of the rests goes to the measures, and
// what keeps its memory to what stands out.
func (r *Reading) mac() []Start {
	out := []Start{}
	// ran is in how many of these starts each run ran by itself, and kept
	// the most it left behind in each start in which it did.
	ran, kept := map[string]int64{}, map[string][]Kept{}
	for _, app := range slices.Sorted(maps.Keys(r.starts)) {
		s := r.starts[app]
		// Steps beside each other are written as they end, a moment apart.
		slices.SortStableFunc(s.Taken, func(a, b Taken) int { return cmp.Compare(a.At, b.At) })
		alone := r.stretches(s)
		for _, t := range s.Taken {
			if top := r.most[t.day()]; top == nil || float64(t.mb()) > top.Value {
				r.most[t.day()] = &Point{At: t.At, Value: float64(t.mb()), Run: t.Run}
			}
		}
		if s.Taken[len(s.Taken)-1].at.Before(r.from) {
			continue
		}
		s.keeps(alone)
		out = append(out, *s)
		// What the app gives back as it closes is not known of the start
		// that still runs.
		if app == r.app {
			continue
		}
		names := map[string]bool{}
		for _, a := range alone {
			names[s.Taken[a.to].Name] = true
		}
		for name := range names {
			ran[name]++
			of := slices.DeleteFunc(slices.Clone(s.Kept), func(k Kept) bool { return k.Name != name })
			if len(of) > 0 {
				kept[name] = append(kept[name], slices.MaxFunc(of, mostKept))
			}
		}
	}
	for name, in := range kept {
		if times := len(in); times >= keepsStarts && 2*int64(times) > ran[name] {
			worst := slices.MaxFunc(in, mostKept)
			r.kept = append(r.kept, Outlier{Kind: Keeps, Name: name, MB: worst.MB, Of: ran[name], Times: times, Run: worst.Run, At: worst.At})
		}
	}
	slices.SortFunc(out, func(a, b Start) int { return cmp.Compare(b.Taken[0].At, a.Taken[0].At) })
	return out
}

func mostKept(a, b Kept) int { return cmp.Compare(a.MB, b.MB) }

// ranAlone is a run no other was going beside, by the readings as it began
// and as it ended.
type ranAlone struct{ from, to int }

// stretches keeps the rests of s, where no run was going, and gives the
// runs that ran by themselves and had a reading long enough after them: only
// of those is it known what they did to the memory, and whether that
// stayed. Opening the app and loading the language model then are none of
// them: the model is in no reading, and what the app takes as it opens
// stays by its nature.
func (r *Reading) stretches(s *Start) []ranAlone {
	type begun struct {
		at    int
		alone bool
	}
	open := map[string]*begun{}
	var alone []ranAlone
	quiet, last := -1, s.Taken[len(s.Taken)-1].At
	for i, t := range s.Taken {
		if !t.whole {
			continue
		}
		if t.Begins {
			if quiet >= 0 && len(open) == 0 {
				r.rested(s, s.Taken[quiet], t)
			}
			for _, b := range open {
				b.alone = false
			}
			open[t.Run] = &begun{at: i, alone: len(open) == 0}
			continue
		}
		if b := open[t.Run]; b != nil && b.alone && t.Name != loading && t.Name != opening && last-t.At >= keepsAfter.Milliseconds() {
			alone = append(alone, ranAlone{b.at, i})
		}
		delete(open, t.Run)
		quiet = i
	}
	return alone
}

// rested keeps the rest between two readings, long enough to say anything.
// The page's part is left out where the Mac did not say it, or where
// WebKit started its process again in between. The time the Mac slept is
// no part of it.
func (r *Reading) rested(s *Start, from, to Taken) {
	ms := to.At - from.At
	if from.awake > 0 && to.awake >= from.awake {
		ms = min(ms, to.awake-from.awake)
	}
	if ms < restFrom.Milliseconds() || from.appCPU <= 0 || to.appCPU < from.appCPU {
		return
	}
	cpu := to.appCPU - from.appCPU
	if from.windowCPU > 0 && to.windowCPU >= from.windowCPU {
		cpu += to.windowCPU - from.windowCPU
	}
	s.Rests = append(s.Rests, Rest{From: from.At, To: to.At, Percent: 100 * float64(cpu) / float64(ms)})
	d := r.quiet[from.day()]
	if d == nil {
		d = &rests{at: from.At, run: from.Run}
		r.quiet[from.day()] = d
	}
	d.ms += ms
	d.cpu += cpu
}

// rests is all of a day in which no run was going, and the processor time
// used in it, with the run before the first.
type rests struct {
	at, ms, cpu int64
	run         string
}

// keeps finds which of the runs that ran alone left memory behind: the
// least the app held from their end on, against what it held before.
func (s *Start) keeps(alone []ranAlone) {
	least := make([]int64, len(s.Taken))
	for i, t := range slices.Backward(s.Taken) {
		least[i] = t.AppMB
		if i < len(least)-1 {
			least[i] = min(least[i], least[i+1])
		}
	}
	for _, a := range alone {
		ended := s.Taken[a.to]
		if mb := least[a.to] - s.Taken[a.from].AppMB; mb >= keepsFrom {
			s.Kept = append(s.Kept, Kept{Run: ended.Run, Name: ended.Name, At: s.Taken[a.from].At, MB: mb})
		}
	}
}
