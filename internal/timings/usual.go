package timings

import (
	"bytes"
	"io"
	"slices"
	"time"

	"ethertimes/engine/trace"
)

// Usual is how long each kind of run usually takes: the middle of the last
// ones that were done, without what they waited in line. The window says from
// it how long the work it shows still takes, always and in one way for every
// kind, as Tim asked on 30 December 2026: "just have like one estimation
// somewhere and it's always there no matter what's happening". One run is
// enough to say it.
//
// Tried on his timings of 26 to 30 December 2026, each run against those
// before it, it was 40 seconds off in the middle and 127 at most nine times
// in ten for 95 researches, 38 and 100 for 12 Collects, and 35 and 78 for 14
// runs of finding sources.
//
// It is not safe to use from several goroutines at once. Its zero value knows
// nothing.
type Usual struct {
	// took is how long the last runs of each kind took, the latest last.
	took map[string][]time.Duration
}

// usualRuns is how many of the last runs say what is usual.
const usualRuns = 20

// Took is a run that was done.
func (u *Usual) Took(kind string, took time.Duration) {
	if u.took == nil {
		u.took = map[string][]time.Duration{}
	}
	last := append(u.took[kind], took)
	u.took[kind] = last[max(0, len(last)-usualRuns):]
}

// Then is u with the runs of later after its own.
func (u *Usual) Then(later Usual) {
	for kind, took := range later.took {
		for _, t := range took {
			u.Took(kind, t)
		}
	}
}

// Millis is what is usual for every kind that ran, in milliseconds.
func (u *Usual) Millis() map[string]int64 {
	out := make(map[string]int64, len(u.took))
	for kind, took := range u.took {
		sorted := slices.Sorted(slices.Values(took))
		n := len(sorted)
		out[kind] = ((sorted[(n-1)/2] + sorted[n/2]) / 2).Milliseconds()
	}
	return out
}

// ReadUsual takes in the runs of the files read is handed one after the
// other, the oldest first, but none of app, the start of the app that runs
// now, which hears of its own runs as they end. Of a run's thousands of steps
// only its wait in line is decoded.
func ReadUsual(app string, files func(read func(io.Reader) error) error) (Usual, error) {
	var u Usual
	waited := map[string]int64{}
	add := func(l line) {
		switch {
		case l.App == app:
		case l.In != "":
			if l.Name == waitInLine {
				waited[l.key()] += l.MS
			}
		case l.End != trace.Running:
			if l.End == trace.Done {
				u.Took(l.Name, time.Duration(max(0, l.MS-waited[l.key()]))*time.Millisecond)
			}
			delete(waited, l.key())
		}
	}
	err := files(func(r io.Reader) error { return someLines(r, ofRuns, add) })
	return u, err
}

// ofRuns says whether a line may be a run's own, or its wait in line.
func ofRuns(b []byte) bool {
	return !bytes.Contains(b, []byte(`"in":"`)) || bytes.Contains(b, []byte(waitInLine))
}
