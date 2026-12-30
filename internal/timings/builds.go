package timings

import (
	"cmp"
	"math"
	"slices"
)

// Builds is how the parts of the app do over its builds: every run of them,
// of Research the first of each story, see Run.Before, and where the time they take moved.
type Builds struct {
	// Build is the build of the last run there is, the one looked at now.
	Build string `json:"build"`
	// Parts are the parts whose every run is timed, in the order of
	// measured, without the ones that never ran.
	Parts []Part `json:"parts"`
	// Changes are where a time moved in the days the page looks at, and how
	// the build looked at now does so far, the newest first.
	Changes []Change `json:"changes"`
}

// Part is every run of one part of the app in the days the page looks at,
// the oldest first.
type Part struct {
	Key string `json:"key"`
	// Runs is how many of its runs a move was looked for among, also those
	// older than the days the page looks at. Under twice movedRuns none can
	// be found.
	Runs int `json:"runs"`
	// Points are its runs, manyRuns at most, each far or not by the level it
	// is on.
	Points []Point `json:"points"`
	// Levels are the stretches in which its time stayed about the same.
	Levels []Level `json:"levels"`
}

// Level is a stretch of runs whose time stayed about the same.
type Level struct {
	// First is the place of its first run in Points, which it goes on from
	// to the next level's.
	First int `json:"first"`
	// Usual is the time in the middle of all its runs, also of those older
	// than the days the page looks at.
	Usual float64 `json:"usual"`
}

// Change is what a part took before and after a moment.
type Change struct {
	// Key is the part, Run the first run after and At when that began.
	Key string `json:"key"`
	Run string `json:"run"`
	At  int64  `json:"at"`
	// From is the build of the last run before, and Build that of the first
	// run after, the same where no other build came in there.
	From  string `json:"from"`
	Build string `json:"build"`
	// Before and After are the times in the middle, in ms, of so many runs
	// each. Spread is how far the runs before lie from theirs, in percent
	// of it: nine in ten of them lie no further off.
	Before     float64 `json:"before"`
	After      float64 `json:"after"`
	Spread     float64 `json:"spread"`
	RunsBefore int     `json:"runs_before"`
	RunsAfter  int     `json:"runs_after"`
	// Moved says the time went to another level and stayed there. Without
	// it this is only how the newest build does so far.
	Moved bool `json:"moved"`
}

const (
	// movedRuns is how many runs a level has at least. The user changes the
	// build several times a day and collects two or three times, so nearly
	// every Collect has a build of its own, and one run of each says nothing.
	movedRuns = 5
	// movedBy is how much of the variation has to be gone once the runs are
	// split in two, in runs: as if so many of them had stood as far off as
	// one of them usually does. Of runs that only vary, one in a hundred
	// lists is split by that, see TestTimesThatOnlyVaryDoNotMove.
	movedBy = 8
	// movedPart is how much the middle has to move at least.
	movedPart = 0.1
	// movedMost is how many times a part is said to have moved at most, and
	// manyRuns over how many of its last runs that is looked for, about two
	// weeks of the part that runs the most, Research.
	movedMost = 8
	manyRuns  = 500
)

// builds works out the Builds. A part is looked at over every run there is,
// also those older than the days the page looks at.
func (r *Reading) builds() Builds {
	out := Builds{Parts: []Part{}, Changes: []Change{}}
	last := int64(0)
	for _, points := range r.points {
		for _, p := range points {
			if p.At > last {
				last, out.Build = p.At, p.Build
			}
		}
	}
	from := r.from.UnixMilli()
	for _, m := range measured {
		all := slices.SortedStableFunc(slices.Values(r.points[m.Key]), func(a, b Point) int { return cmp.Compare(a.At, b.At) })
		if m.mixed || len(all) == 0 || all[len(all)-1].At < from {
			continue
		}
		all = all[max(0, len(all)-manyRuns):]
		starts := append([]int{0}, moves(logs(all))...)
		old := 0
		for old < len(all) && all[old].At < from {
			old++
		}
		part := Part{Key: m.Key, Runs: len(all)}
		for i, a := range starts {
			b := len(all)
			if i+1 < len(starts) {
				b = starts[i+1]
			}
			m.judge(all[a:b])
			if b > old {
				part.Levels = append(part.Levels, Level{First: max(0, a-old), Usual: middleOf(all[a:b])})
			}
			if i > 0 && a >= old {
				c := changed(m.Key, all[starts[i-1]:a], all[a:b])
				c.Moved = true
				out.Changes = append(out.Changes, c)
			}
		}
		if c, ok := newest(m.Key, all[starts[len(starts)-1]:], out.Build); ok {
			out.Changes = append(out.Changes, c)
		}
		part.Points = all[old:]
		out.Parts = append(out.Parts, part)
	}
	slices.SortStableFunc(out.Changes, func(a, b Change) int { return cmp.Compare(b.At, a.At) })
	return out
}

// newest is how build does so far against the runs before it on level, the
// one the part is on now, where there are as many as a level has. A
// level that began with the build has none, and is said as a move.
func newest(key string, level []Point, build string) (Change, bool) {
	first := slices.IndexFunc(level, func(p Point) bool { return p.Build == build })
	if first < movedRuns {
		return Change{}, false
	}
	after := slices.DeleteFunc(slices.Clone(level[first:]), func(p Point) bool { return p.Build != build })
	return changed(key, level[:first], after), true
}

// changed is the change from the runs before to those after, neither empty.
func changed(key string, before, after []Point) Change {
	was := middleOf(before)
	off := make([]float64, len(before))
	for i, p := range before {
		off[i] = math.Abs(p.Value - was)
	}
	slices.Sort(off)
	c := Change{Key: key, Run: after[0].Run, At: after[0].At, From: before[len(before)-1].Build, Build: after[0].Build,
		Before: was, After: middleOf(after), RunsBefore: len(before), RunsAfter: len(after)}
	if was > 0 {
		c.Spread = 100 * off[(9*len(off)+9)/10-1] / was
	}
	return c
}

func middleOf(points []Point) float64 {
	v := make([]float64, len(points))
	for i, p := range points {
		v[i] = p.Value
	}
	slices.Sort(v)
	return middle(v)
}

// logs are the times as logarithms, so twice as long is as far as half as
// long, wherever the times lie.
func logs(points []Point) []float64 {
	v := make([]float64, len(points))
	for i, p := range points {
		v[i] = math.Log(max(p.Value, 1))
	}
	return v
}

// moves are the places in times, in their order, from which on they lie
// around another middle than before. Of every way to split the list in so
// many, the one that leaves the least of the variation is looked at, and
// the list is split further for as long as a split takes enough of it away.
// Two more splits are tried where one more does not, since a time that rose
// and fell back is about the same before and after either. How far a time
// is off counts as it is and not squared, so one Collect held up by a site
// moves nothing.
func moves(times []float64) []int {
	n := len(times)
	left, cuts := splits(times)
	at := 0
	for more := 1; more <= 2 && at+more < len(left); {
		rest := left[at+more]
		if (left[at]-rest)*float64(n) <= float64(more)*movedBy*rest {
			more++
			continue
		}
		at, more = at+more, 1
	}
	return byEnough(times, cuts[at])
}

// byEnough is cuts without those by which the middle hardly moves, the
// smallest of them taken away first.
func byEnough(times []float64, cuts []int) []int {
	for len(cuts) > 0 {
		least, which := math.Inf(1), 0
		for i, c := range cuts {
			from, to := 0, len(times)
			if i > 0 {
				from = cuts[i-1]
			}
			if i+1 < len(cuts) {
				to = cuts[i+1]
			}
			by := math.Exp(middleTime(times[c:to]) - middleTime(times[from:c]))
			if by = math.Abs(by - 1); by < least {
				least, which = by, i
			}
		}
		if least >= movedPart {
			break
		}
		cuts = slices.Delete(cuts, which, which+1)
	}
	return cuts
}

func middleTime(times []float64) float64 { return middle(slices.Sorted(slices.Values(times))) }

// splits are, for no split of times and every number of them up to
// movedMost, how much the runs still vary within the best such split, and
// where it is.
func splits(times []float64) (left []float64, cuts [][]int) {
	n := len(times)
	// best[to] is how little the runs before to vary with the splits so
	// far, and came[k][to] where the last of k splits of them is.
	from := make([][]float64, n)
	for a := range from {
		from[a] = varies(times[a:])
	}
	if n == 0 {
		return []float64{0}, [][]int{nil}
	}
	best := from[0]
	left, cuts = []float64{best[n]}, [][]int{nil}
	came := [][]int{nil}
	for k := 1; k <= movedMost && (k+1)*movedRuns <= n; k++ {
		now, at := make([]float64, n+1), make([]int, n+1)
		for to := range now {
			now[to] = math.Inf(1)
			for a := k * movedRuns; a <= to-movedRuns; a++ {
				if v := best[a] + from[a][to-a]; v < now[to] {
					now[to], at[to] = v, a
				}
			}
		}
		best, came = now, append(came, at)
		where, to := make([]int, k), n
		for i := k; i > 0; i-- {
			to = came[i][to]
			where[i-1] = to
		}
		left, cuts = append(left, best[n]), append(cuts, where)
	}
	return left, cuts
}

// varies is how much the first i of times vary, for every i: how far each
// of them is from the one in their middle, together. One more adds how far
// it is from the middle there was, or from the nearer of the two an even
// number has.
func varies(times []float64) []float64 {
	out := make([]float64, len(times)+1)
	sorted := make([]float64, 0, len(times))
	for i, t := range times {
		if i > 0 {
			low, high := sorted[(i-1)/2], sorted[i/2]
			out[i+1] = out[i] + max(low-t, t-high, 0)
		}
		at, _ := slices.BinarySearch(sorted, t)
		sorted = slices.Insert(sorted, at, t)
	}
	return out
}
