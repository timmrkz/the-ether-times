package store

import (
	"encoding/json"
	"errors"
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

// LifeAct is an act of the user on a source's life on Sources.
type LifeAct string

// The acts on a source's life: Add takes a suggested source in, on
// probation, Pause and Resume stop and start one, and Bring back puts a
// retired one on probation.
const (
	LifeAdd       LifeAct = "add"
	LifePause     LifeAct = "pause"
	LifeResume    LifeAct = "resume"
	LifeBringBack LifeAct = "bring_back"
)

// Live does the user's act on the life of the listed source id at now,
// and gives the source before and after. Each act has the one state it
// starts from, see LifeAct. A source paused keeps the state it had, and
// its time there stands still until it is resumed.
func (d *Data) Live(id int64, act LifeAct, now time.Time) (before, after Source, err error) {
	src := d.Source(id)
	if src == nil || src.State == Removed {
		return Source{}, Source{}, fmt.Errorf("there is no source %d", id)
	}
	before = *src
	switch {
	case act == LifeAdd && src.State == Suggested, act == LifeBringBack && src.State == Retired:
		src.State, src.Since, src.Why = Probation, now, ""
	case act == LifePause && src.Due():
		src.Resumes, src.Paused, src.State = src.State, now, Paused
	case act == LifeResume && src.State == Paused:
		src.State = src.Resumed()
		if !src.Paused.IsZero() && !src.Since.IsZero() {
			src.Since = src.Since.Add(now.Sub(src.Paused))
		} else {
			src.Since = now
		}
		src.Resumes, src.Paused = "", time.Time{}
	default:
		return Source{}, Source{}, fmt.Errorf("a %s source cannot take %s", src.State, act)
	}
	return before, *src, nil
}

// TakeBack undoes an act on the life of the listed source id: is is the
// state the act left it in, and was the source before it. The source
// takes its life back as it was, its state, why, and time there, while it
// is still as the act left it.
func (d *Data) TakeBack(id int64, was Source, is SourceState) error {
	src := d.Source(id)
	if src == nil || src.State != is {
		return errors.New("the source has changed since, so there is nothing to undo")
	}
	src.State, src.Since, src.Why, src.Resumes, src.Paused = was.State, was.Since, was.Why, was.Resumes, was.Paused
	return nil
}

// Resumed is the state a paused source takes when the user resumes it:
// the one it had, active when that is not known.
func (s Source) Resumed() SourceState {
	switch s.Resumes {
	case Probation, Active:
		return s.Resumes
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

// Logged is the source as the decision log keeps it for an act on it:
// what it is and its life, never its health, cost or note.
func (s Source) Logged() json.RawMessage {
	b, _ := json.Marshal(logged{s.Kind, s.Address, s.State, s.Replies, s.Since, s.Why, s.Resumes, s.Paused})
	return b
}

type logged struct {
	Kind    SourceKind  `json:"kind"`
	Address string      `json:"address"`
	State   SourceState `json:"state"`
	Replies bool        `json:"replies,omitempty"`
	Since   time.Time   `json:"since,omitzero"`
	Why     string      `json:"why,omitempty"`
	Resumes SourceState `json:"resumes,omitempty"`
	Paused  time.Time   `json:"paused,omitzero"`
}

func unlogged(raw json.RawMessage) (Source, error) {
	var l logged
	if err := json.Unmarshal(raw, &l); err != nil {
		return Source{}, err
	}
	return Source{Kind: l.Kind, Address: l.Address, State: l.State, Replies: l.Replies, Since: l.Since, Why: l.Why, Resumes: l.Resumes, Paused: l.Paused}, nil
}

// UndoLife takes back the last act on the life of source id that is not
// taken back yet, Add, Pause, Resume or Bring back, while the source is
// still as that act left it, see Data.TakeBack, and logs the undo as a
// line of its own. A removal is put back by PutBackSource.
func (s *Store) UndoLife(id int64) error {
	all, err := s.log.All()
	if err != nil {
		return err
	}
	undone := map[int64]bool{}
	for _, d := range all {
		if d.Act == ActUndo {
			undone[d.Undoes] = true
		}
	}
	var last Decision
	for i := len(all) - 1; i >= 0; i-- {
		if d := all[i]; d.Act == ActSource && d.Source == id && d.Before != nil && d.After != nil && !undone[d.Seq] {
			last = d
			break
		}
	}
	nothing := errors.New("there is nothing to undo on this source")
	if last.Seq == 0 {
		return nothing
	}
	was, err1 := unlogged(last.Before)
	is, err2 := unlogged(last.After)
	if err1 != nil || err2 != nil || was.State == is.State {
		return nothing
	}
	if err := s.Update(func(d *Data) error { return d.TakeBack(id, was, is.State) }); err != nil {
		return err
	}
	_, err = s.log.Undo(last.Seq, "")
	return err
}
