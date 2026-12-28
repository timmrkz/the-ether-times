package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// The life of a source, see the spec's Finding new sources and
// docs/decisions/2026-12-11-finding-new-sources.md. A source the app
// finds is suggested, and one the user adds from there is on probation:
// read every collection for ProbationBriefs briefs that went out, active
// once a story of it is in one of them, else retired. An active source in
// none of QuietBriefs briefs in a row goes back on probation. A source
// added by hand, or one the app started with, is active from the start.
// The life counts briefs, not days, so days with no brief, a holiday,
// age nothing. With a brief every day they are 20 and 40 days. A source
// whose last WeakStories judged stories or more were mostly weak, not
// Ethereum or scored lowest, is a news wire, as the user's report of 15
// December 2026 showed. One of a free kind becomes a wire, see Wire: its
// stories still come to Today, where the judge ranks them, and Find
// sources follows its links. One that costs money to read is retired. A
// wire stays one: whether its links lead anywhere is not known before
// Find sources reads them, and its stories are the user's to judge.
const (
	ProbationBriefs = 20
	QuietBriefs     = 40
	WeakStories     = 20
)

// Moved is a source the app moved on by itself, as it was and as it is.
type Moved struct {
	Before, After Source
}

// Age moves every source on by its yield: sent is when each brief that
// went out ended its window, the oldest first, see Store.Sent, and counts
// is what each source gave in the last QuietBriefs of them, see
// Store.SourceCounts and Quiet. A source on probation that was in a brief
// since its probation began is active, and one that was not after
// ProbationBriefs briefs is retired. An active source in none of the last
// QuietBriefs briefs goes back on probation, unless quiet says it gives
// nothing of Ethereum most days and is well all the same, like a series of a
// dashboard's numbers or a regulator, kept until the user removes it. wire
// says a source of weak stories may be a wire, one that costs nothing to
// read, nil for none. It gives what it moved, for the app's log.
func (d *Data) Age(now time.Time, counts map[int64]SourceCount, sent []time.Time, quiet func(Source) bool, wire func(Source) bool) []Moved {
	var out []Moved
	for _, src := range d.Sources {
		// The newest item of a suggestion was only for Suggested to show.
		if src.State != Suggested {
			src.Newest = nil
		}
		before := *src
		since, last := src.since(), counts[src.ID].Last
		if src.Due() && src.State != Wire && (quiet == nil || !quiet(*src)) {
			if judged, weak := counts[src.ID].weakIn(since); judged >= WeakStories && 2*weak > judged {
				src.State, src.Since, src.Why = Retired, now, fmt.Sprintf("%d of its last %d stories were not Ethereum or scored lowest", weak, judged)
				if wire != nil && wire(*src) {
					src.State, src.Why = Wire, src.Why+", so its links are followed instead"
				}
				out = append(out, Moved{Before: before, After: *src})
				continue
			}
		}
		switch src.State {
		case Probation:
			switch {
			case !last.IsZero() && !last.Before(since):
				src.State, src.Since, src.Why = Active, now, ""
			case after(sent, since) >= ProbationBriefs:
				src.State, src.Since, src.Why = Retired, now, fmt.Sprintf("In none of its %d briefs on probation", ProbationBriefs)
			}
		case Active:
			if quiet != nil && quiet(*src) {
				break
			}
			if last.After(since) {
				since = last
			}
			if after(sent, since) >= QuietBriefs {
				src.State, src.Since, src.Why = Probation, now, fmt.Sprintf("In none of the last %d briefs", QuietBriefs)
			}
		}
		if src.State != before.State {
			out = append(out, Moved{Before: before, After: *src})
		}
	}
	return out
}

// Quiet is where the counts Age needs begin: the end of the window of the
// brief before the last QuietBriefs that went out, zero while there are
// not that many.
func Quiet(sent []time.Time) time.Time { return lastOf(sent, QuietBriefs) }

// Proven is where the counts Costly needs begin, the same for the last
// ProbationBriefs briefs, so a paid source is judged over the time of a
// probation, as the user asked on 12 December 2026.
func Proven(sent []time.Time) time.Time { return lastOf(sent, ProbationBriefs) }

// lastOf is the end of the window of the brief before the last n of
// sent, zero while there are not that many.
func lastOf(sent []time.Time, n int) time.Time {
	if len(sent) <= n {
		return time.Time{}
	}
	return sent[len(sent)-n-1]
}

// SentSince is how many briefs of sent ended their window after t, the
// count a wait in briefs is measured in, see ProbationBriefs.
func SentSince(sent []time.Time, t time.Time) int { return after(sent, t) }

// after counts the briefs of sent that ended their window after t.
func after(sent []time.Time, t time.Time) int {
	i, _ := slices.BinarySearchFunc(sent, t, func(a, b time.Time) int {
		if a.After(b) {
			return 1
		}
		return -1
	})
	return len(sent) - i
}

// LifeAct is an act of the user on a source's life on Sources.
type LifeAct string

// The acts on a source's life: Add takes a suggested source in, on
// probation, Pause and Resume stop and start one, Bring back puts a
// retired one or a wire on probation, Wire makes one the user reads, has
// paused or retired a wire, whose links Find sources follows, and Keep removes
// the app's suggestion to remove one for its cost, so it is not
// suggested again for ProbationBriefs briefs.
const (
	LifeAdd       LifeAct = "add"
	LifePause     LifeAct = "pause"
	LifeResume    LifeAct = "resume"
	LifeBringBack LifeAct = "bring_back"
	LifeKeep      LifeAct = "keep"
	LifeWire      LifeAct = "wire"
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
	case act == LifeAdd && src.State == Suggested, act == LifeBringBack && (src.State == Retired || src.State == Wire):
		// What it was found by stays, for the log. Its newest item was
		// only for Suggested to show, and is a person's words, so Age
		// lets it go, not the act: an Undo of Add shows it again, and the
		// log, which keeps no person's words, could not give it back.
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
	case act == LifeWire && src.State != Wire && (src.Due() || src.State == Paused || src.State == Retired):
		// By hand, so with no why of the app's.
		src.State, src.Since, src.Why, src.Resumes, src.Paused = Wire, now, "", "", time.Time{}
	case act == LifeKeep && src.Due():
		src.Kept = now
	default:
		return Source{}, Source{}, fmt.Errorf("a %s source cannot take %s", src.State, act)
	}
	return before, *src, nil
}

// TakeBack undoes an act on the life of the listed source id: is is the
// source as the act left it, and was the source before it. The source
// takes its life back as it was, its state, why, time there and the
// time it was kept, while it is still as the act left it.
func (d *Data) TakeBack(id int64, was, is Source) error {
	src := d.Source(id)
	if src == nil || src.State != is.State || !src.Kept.Equal(is.Kept) {
		return errors.New("the source has changed since, so there is nothing to undo")
	}
	src.State, src.Since, src.Why, src.Resumes, src.Paused, src.Kept = was.State, was.Since, was.Why, was.Resumes, was.Paused, was.Kept
	return nil
}

// Resumed is the state a paused source takes when the user resumes it:
// the one it had, active when that is not known.
func (s Source) Resumed() SourceState {
	switch s.Resumes {
	case Probation, Active, Wire:
		return s.Resumes
	}
	return Active
}

// kept says whether the user removed the suggestion to remove src
// fewer than ProbationBriefs briefs ago, of sent, see Age.
func kept(src Source, sent []time.Time) bool {
	return !src.Kept.IsZero() && after(sent, src.Kept) < ProbationBriefs
}

// ProbationLeft is how many briefs the source has left on probation,
// of sent, see Age, 0 for one that is not on probation.
func (s Source) ProbationLeft(sent []time.Time) int {
	if s.State != Probation {
		return 0
	}
	return max(0, ProbationBriefs-after(sent, s.since()))
}

// Costly says which sources the user might remove at now: a source read
// for ProbationBriefs briefs of sent or more, in no brief that went out
// in counts, which is the last ProbationBriefs, see Proven, and costing
// more this month than the average read
// source of its kind that costs anything. See the spec's Cost per
// account: "An account that costs a lot and yields nothing is suggested
// for removal."
func (d *Data) Costly(now time.Time, counts map[int64]SourceCount, sent []time.Time) map[int64]bool {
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
		if k == nil || spent == 0 || !src.Due() || after(sent, src.Added) < ProbationBriefs || counts[src.ID].InBriefs > 0 || kept(*src, sent) {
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
// what it is and its life, never its health or cost.
func (s Source) Logged() json.RawMessage {
	b, _ := json.Marshal(logged{s.Kind, s.Address, s.Name, s.State, s.Since, s.Why, s.Resumes, s.Paused, s.Kept})
	return b
}

type logged struct {
	Kind    SourceKind  `json:"kind"`
	Address string      `json:"address"`
	Name    string      `json:"name,omitempty"`
	State   SourceState `json:"state"`
	Since   time.Time   `json:"since,omitzero"`
	Why     string      `json:"why,omitempty"`
	Resumes SourceState `json:"resumes,omitempty"`
	Paused  time.Time   `json:"paused,omitzero"`
	Kept    time.Time   `json:"kept,omitzero"`
}

func unlogged(raw json.RawMessage) (Source, error) {
	var l logged
	if err := json.Unmarshal(raw, &l); err != nil {
		return Source{}, err
	}
	return Source{Kind: l.Kind, Address: l.Address, Name: l.Name, State: l.State, Since: l.Since, Why: l.Why, Resumes: l.Resumes, Paused: l.Paused, Kept: l.Kept}, nil
}

// UndoLife takes back the last act on the life of source id that is not
// taken back yet, Add, Pause, Resume, Bring back, Wire or Keep, while the source is
// still as that act left it, see Data.TakeBack, and logs the undo as a
// line of its own. A removal is put back by PutBackSource, and a name
// typed over a source is no act on its life, so it stands in the way of
// no undo.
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
	nothing := errors.New("there is nothing to undo on this source")
	var last Decision
	var was, is Source
	for i := len(all) - 1; i >= 0; i-- {
		d := all[i]
		if d.Act != ActSource || d.Source != id || d.Before == nil || d.After == nil || undone[d.Seq] {
			continue
		}
		var err1, err2 error
		was, err1 = unlogged(d.Before)
		is, err2 = unlogged(d.After)
		if err1 != nil || err2 != nil {
			return nothing
		}
		if was.State != is.State || !was.Kept.Equal(is.Kept) {
			last = d
			break
		}
	}
	if last.Seq == 0 {
		return nothing
	}
	if err := s.Update(func(d *Data) error { return d.TakeBack(id, was, is) }); err != nil {
		return err
	}
	_, err = s.log.Undo(last.Seq, "")
	return err
}
