package timings

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"ethertimes/engine/trace"
)

// Kind is which way something stands out.
type Kind string

const (
	// Held is a source that kept a Collect waiting after nearly every
	// other source was read.
	Held Kind = "held"
	// Slowest is a source that is the slowest of most Collects.
	Slowest Kind = "slowest"
	// Line is a story that waited in line for longer than it was worked on.
	Line Kind = "line"
	// Slot is an ask that waited long for a slot of the language model.
	Slot Kind = "slot"
	// Far is a run far slower than is usual, by the measure Name.
	Far Kind = "far"
	// Failed and Ended are runs that failed, and runs the end of the app
	// cut off.
	Failed Kind = "failed"
	Ended  Kind = "cut"
)

// Outlier is one thing that stands out, with the worst of the times it
// happened.
type Outlier struct {
	Kind Kind `json:"kind"`
	// Name is the run, what the ask waited behind, or the measure, by the
	// kind, and Source the source.
	Name   string `json:"name"`
	Source int64  `json:"source"`
	// MS is how long it cost at its worst, of the Of it was part of, and
	// Usual what is usual. Of is how many Collects there were for Slowest.
	MS    int64 `json:"ms"`
	Of    int64 `json:"of"`
	Usual int64 `json:"usual"`
	// Times is how often it happened, Run the worst of them and At when
	// that began.
	Times int    `json:"times"`
	Run   string `json:"run"`
	At    int64  `json:"at"`
	// lost is what all the times cost together, which the list is in the
	// order of.
	lost int64
}

const (
	// heldFrom is how long a source has to hold up a Collect to be named,
	// and heldPart how much of the reading, one part in heldPart.
	heldFrom = 5 * time.Second
	heldPart = 4
	// lineFrom and slotFrom are how long a wait has to be to be named.
	lineFrom = 2 * time.Minute
	slotFrom = 30 * time.Second
	// heldFew is how many sources that go on after the others still count
	// as holding up a Collect, rather than being its ordinary end.
	heldFew = 3
	// slowestFrom is how many Collects a source has to be the slowest of,
	// beside being it in more than half of them.
	slowestFrom = 3
	// shownOut is how many things stand out at most. A list of everything
	// is no list of what matters.
	shownOut = 6
)

// notice keeps what stands out in a run.
func (r *Reading) notice(run Run, steps []line) {
	switch run.End {
	case trace.Failed:
		r.stands(run, Outlier{Kind: Failed, Name: run.Name, MS: run.MS})
	case Cut:
		r.stands(run, Outlier{Kind: Ended, Name: run.Name, MS: run.MS})
	}
	var read []line
	for _, s := range steps {
		switch s.Name {
		case readSource:
			if s.Source != 0 && run.Name == collecting {
				read = append(read, s)
			}
		case waitInLine:
			if rest := run.MS - s.MS; s.MS >= lineFrom.Milliseconds() && s.MS > rest {
				r.stands(run, Outlier{Kind: Line, MS: s.MS, Of: run.MS})
			}
		case waitForSlot:
			if s.MS >= slotFrom.Milliseconds() {
				r.stands(run, Outlier{Kind: Slot, Name: r.waitedBehind(s), MS: s.MS})
			}
		}
	}
	r.heldUp(run, read)
}

// heldUp keeps the source that held up a collection, and which source was
// its slowest. The sources are read beside each other, so one holds it up
// by going on after the others: the reading is over when the last one is.
// A few that go on together are one wait, which the longest of them made.
func (r *Reading) heldUp(run Run, read []line) {
	if len(read) < 2*heldFew {
		return
	}
	slices.SortFunc(read, func(a, b line) int { return b.ended().Compare(a.ended()) })
	slow := func(of []line) line {
		return slices.MaxFunc(of, func(a, b line) int { return cmp.Compare(a.MS, b.MS) })
	}
	r.collects++
	if one := slow(read); one.MS >= heldFrom.Milliseconds() {
		r.slowest[one.Source] = append(r.slowest[one.Source], Point{At: run.Began, Value: float64(one.MS), Run: run.Key})
	}

	first := slices.MinFunc(read, func(a, b line) int { return a.Began.Compare(b.Began) }).Began
	last := read[0].ended()
	few, gap := 0, time.Duration(0)
	for i := range heldFew {
		if g := read[i].ended().Sub(read[i+1].ended()); g > gap {
			few, gap = i+1, g
		}
	}
	if few == 0 {
		return
	}
	held := last.Sub(read[few].ended())
	if held < heldFrom || held*heldPart < last.Sub(first) {
		return
	}
	r.held[run.Key] = true
	r.stands(run, Outlier{Kind: Held, Source: slow(read[:few]).Source, MS: held.Milliseconds(), Of: last.Sub(first).Milliseconds()})
}

// stands keeps s of run, the worst of those of its kind about one thing,
// with how often there was one.
func (r *Reading) stands(run Run, s Outlier) {
	key := string(s.Kind) + "/" + s.Name + "/" + strconv.FormatInt(s.Source, 10)
	was := r.out[key]
	if was == nil {
		was = &Outlier{}
		r.out[key] = was
	}
	times, lost := was.Times+1, was.lost+cmp.Or(s.lost, s.MS)
	if s.MS > was.MS || times == 1 {
		*was = s
		was.Run, was.At = run.Key, run.Began
	}
	was.Times, was.lost = times, lost
}

// outliers are what stands out, what failed first and then what cost the
// most. measures are the page's.
func (r *Reading) outliers(measures []Measure) []Outlier {
	for _, m := range measures {
		// A day is far by many runs, and the measures of the language model
		// say it on their own cards.
		if m.Daily || m.Unit != Millis {
			continue
		}
		for _, p := range m.Points {
			// A source that held up the run is named already, and is why its
			// reading was slow.
			if !p.Far || m.Key == "read" && r.held[p.Run] {
				continue
			}
			lost := int64(p.Value - m.Usual)
			if m.Key == "judge" {
				lost *= int64(p.Of)
			}
			r.stands(Run{Key: p.Run, Began: p.At}, Outlier{Kind: Far, Name: m.Key, MS: int64(p.Value), Usual: int64(m.Usual), lost: lost})
		}
	}
	for source, times := range r.slowest {
		if len(times) < slowestFrom || 2*len(times) <= r.collects {
			continue
		}
		for _, p := range times {
			r.stands(Run{Key: p.Run, Began: p.At}, Outlier{Kind: Slowest, Source: source, MS: int64(p.Value)})
		}
		r.out[string(Slowest)+"//"+strconv.FormatInt(source, 10)].Of = int64(r.collects)
	}
	out := make([]Outlier, 0, len(r.out))
	for _, s := range r.out {
		out = append(out, *s)
	}
	broke := func(s Outlier) int {
		if s.Kind == Failed || s.Kind == Ended {
			return 0
		}
		return 1
	}
	slices.SortFunc(out, func(a, b Outlier) int {
		return cmp.Or(cmp.Compare(broke(a), broke(b)), cmp.Compare(b.lost, a.lost), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Source, b.Source))
	})
	return out[:min(len(out), shownOut)]
}
