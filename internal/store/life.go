package store

import (
	"fmt"
	"time"
)

// The life of a source, see the spec's Finding new sources and
// docs/decisions/2026-12-11-finding-new-sources.md. A source the app
// finds is suggested, and one the user adds from there is on probation:
// read every collection for ProbationFor, active once a story of it is in a
// brief that went out, else retired. An active source that is in no brief
// for QuietFor goes back on probation. A source added by hand, or one the
// app started with, is active from the start.
const (
	ProbationFor = 30 * 24 * time.Hour
	QuietFor     = 60 * 24 * time.Hour
)

// Moved is a source the app moved on by itself, as it was and as it is.
type Moved struct {
	Before, After Source
}

// Age moves every source on by its yield at now: counts is what each
// source gave from QuietFor before now on, see Store.SourceCounts. A source
// on probation that was in a brief since its probation began is active,
// and one that was not after ProbationFor is retired. An active source that
// was in no brief for QuietFor goes back on probation. It gives what it
// moved, for the app's log.
func (d *Data) Age(now time.Time, counts map[int64]SourceCount) []Moved {
	var out []Moved
	for _, src := range d.Sources {
		before := *src
		since, last := src.since(), counts[src.ID].Last
		switch src.State {
		case Probation:
			switch {
			case !last.IsZero() && !last.Before(since):
				src.State, src.Since, src.Why = Active, now, ""
			case now.Sub(since) >= ProbationFor:
				src.State, src.Since, src.Why = Retired, now, fmt.Sprintf("In no brief in its %d days on probation", ProbationFor/(24*time.Hour))
			}
		case Active:
			if last.After(since) {
				since = last
			}
			if now.Sub(since) >= QuietFor {
				src.State, src.Since, src.Why = Probation, now, fmt.Sprintf("In no brief for %d days", QuietFor/(24*time.Hour))
			}
		}
		if src.State != before.State {
			out = append(out, Moved{Before: before, After: *src})
		}
	}
	return out
}

// Move puts the listed source id in the state to, as the user's act on
// Sources does: Add on a suggested source puts it on probation, Pause and
// Resume stop and start it, Bring back puts a retired one on probation,
// and Undo takes one of them back. A source paused keeps the state it
// had, which Resume gives it again. A source moved to probation or active
// starts its time there at now. It gives the source before and after.
func (d *Data) Move(id int64, to SourceState, now time.Time) (before, after Source, err error) {
	src := d.Source(id)
	if src == nil || src.State == Removed {
		return Source{}, Source{}, fmt.Errorf("there is no source %d", id)
	}
	switch to {
	case Suggested, Probation, Active, Retired, Paused:
	default:
		return Source{}, Source{}, fmt.Errorf("a source cannot be moved to %q", to)
	}
	if src.State == to {
		return Source{}, Source{}, fmt.Errorf("the source is %s already", to)
	}
	before = *src
	if to == Paused {
		src.Was = src.State
	} else {
		src.Was = ""
	}
	src.State, src.Why = to, ""
	if to == Probation || to == Active {
		src.Since = now
	}
	return before, *src, nil
}

// Resumed is the state a paused source takes when the user resumes it:
// the one it had, active when that is not known.
func (s Source) Resumed() SourceState {
	switch s.Was {
	case Probation, Active:
		return s.Was
	}
	return Active
}

// ProbationLeft is how long the source has left on probation at now,
// rounded up to whole days, 0 for one that is not on probation.
func (s Source) ProbationLeft(now time.Time) int {
	if s.State != Probation {
		return 0
	}
	left := s.since().Add(ProbationFor).Sub(now)
	if left <= 0 {
		return 0
	}
	return int((left + 24*time.Hour - 1) / (24 * time.Hour))
}

// Costly says which sources the user might remove at now: a source read
// for ProbationFor or more, in no brief that went out in counts, which is
// the last ProbationFor, and costing more this month than the average read
// source of its kind that costs anything. See the spec's Cost per
// account: "An account that costs a lot and yields nothing is suggested
// for removal."
func (d *Data) Costly(now time.Time, counts map[int64]SourceCount) map[int64]bool {
	type sum struct {
		micros int64
		n      int64
	}
	kinds := map[SourceKind]*sum{}
	for _, src := range d.Sources {
		if spent := src.SpentIn(now); spent > 0 && src.Due() {
			k := kinds[src.Kind]
			if k == nil {
				k = &sum{}
				kinds[src.Kind] = k
			}
			k.micros += spent
			k.n++
		}
	}
	out := map[int64]bool{}
	for _, src := range d.Sources {
		k := kinds[src.Kind]
		spent := src.SpentIn(now)
		if k == nil || spent == 0 || !src.Due() || now.Sub(src.Added) < ProbationFor || counts[src.ID].InBriefs > 0 {
			continue
		}
		// More than the average, spent > micros / n, without dividing.
		if spent*k.n > k.micros {
			out[src.ID] = true
		}
	}
	return out
}
