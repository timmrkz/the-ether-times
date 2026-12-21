package review

import (
	"fmt"
	"slices"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Queued is what AutoQueue did: the data story it queued, "" for none,
// the stories that can wait it queued, the stories it took back to
// Rejected, and the stories it took into the brief.
type Queued struct {
	Numbers string
	Waits   []string
	Out     []string
	Brief   []string
}

// AutoQueue is what the app does to Queued by itself after a Collect,
// as Tim chose on 16 December 2026. First it takes back to Rejected
// each story that waited store.FreshDays in Queued, or whose news began
// that long before, see waited, ActAutoUnqueue, so the queue holds what
// is still news and makes room for a better story.
// Then it queues the data story that
// stands out most, stories.NumbersToQueue, and the stories that can
// wait the judge scored highest, as many as fill Queued up to its five,
// stories.WaitsToQueue, each ActAutoQueue. Last it takes the judge's
// best news of the rest into the brief, up to the least stories
// Settings asks for, stories.ToTakeIn, each ActAutoTakeIn, as Tim chose
// on 19 December 2026.
// All are the app's acts, and Z takes each back. No item of a story the
// log names, in brief or in the briefs before it back counts, is queued
// by itself again, so a story Tim took back or acted on stays where he
// left it while a finding is carried from brief to brief. A brief that
// went out changes nothing. The review's lock is held from the picks to
// the acts, so no act of Tim's comes between them. See
// docs/decisions/2026-12-16-data-stories-queued-by-themselves.md.
func (r *Review) AutoQueue(brief string, back int) (q Queued, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := r.Store.Brief(brief)
	if err != nil || b.Out() {
		return q, err
	}
	ids, err := r.Store.Briefs()
	if err != nil {
		return q, err
	}
	at := slices.Index(ids, brief)
	if at < 0 {
		return q, fmt.Errorf("%s: no such brief", brief)
	}
	all, err := r.Store.Decisions().All()
	if err != nil {
		return q, err
	}
	app := queuedByApp(&b, all)
	for _, id := range waited(&b, all) {
		if err := r.autoMove(brief, id, store.ActAutoUnqueue, ""); err != nil {
			return q, err
		}
		q.Out = append(q.Out, id)
	}
	if len(q.Out) > 0 {
		if b, err = r.Store.Brief(brief); err != nil {
			return q, err
		}
		if all, err = r.Store.Decisions().All(); err != nil {
			return q, err
		}
		for _, id := range q.Out {
			delete(app, id)
		}
	}
	acted, err := r.actedOn(ids[max(0, at-back+1):at+1], all)
	if err != nil {
		return q, err
	}
	// The two picks never name the same story, since a data story never
	// waits, so both are made from the brief as it was read.
	// Each is said in q only once it is in Queued, so a move that
	// failed is never told as done.
	waits := stories.WaitsToQueue(&b, acted, app)
	if id := stories.NumbersToQueue(&b, acted, app); id != "" {
		if err := r.autoMove(brief, id, store.ActAutoQueue, store.StateQueued); err != nil {
			return q, err
		}
		q.Numbers = id
	}
	for _, id := range waits {
		if err := r.autoMove(brief, id, store.ActAutoQueue, store.StateQueued); err != nil {
			return q, err
		}
		q.Waits = append(q.Waits, id)
	}
	// The stories queued now are no longer in Rejected, so they are
	// left out of what is taken in, picked from the brief as it was read.
	skip := map[string]bool{q.Numbers: true}
	for _, id := range waits {
		skip[id] = true
	}
	least := 0
	r.Store.Read(func(d *store.Data) { least = d.Int(stories.StoryCountMin) })
	// The best is taken in first, on top, and each next under the one
	// before, so Z takes back the app's lowest pick first.
	for at, id := range stories.ToTakeIn(&b, acted, skip, least) {
		if err := r.autoTakeIn(brief, id, at); err != nil {
			return q, err
		}
		q.Brief = append(q.Brief, id)
	}
	return q, nil
}

// autoTakeIn takes the story id of brief into the brief, at place at of
// its order, as the app's own act. Called with r.mu held.
func (r *Review) autoTakeIn(brief, id string, at int) error {
	act := store.ActAutoTakeIn
	return r.actHeld(r.Store.UpdateOpen, brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := mark{State: ptr(s.State), At: ptr(place(b, id))}
		s.State = store.StateBrief
		at = min(at, len(b.Order))
		b.Order = slices.Insert(b.Order, at, id)
		return before, mark{State: ptr(s.State), At: ptr(at)}, nil
	})
}

// autoMove moves the story id of brief to state as the app's own act.
// Called with r.mu held.
func (r *Review) autoMove(brief, id, act, state string) error {
	return r.actHeld(r.Store.UpdateOpen, brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := mark{State: ptr(s.State), At: ptr(place(b, id))}
		s.State = state
		return before, mark{State: ptr(s.State), At: ptr(place(b, id))}, nil
	})
}

// queuedByApp is the stories in Queued of b that the app queued and
// that no line of the log but the app's own names since: none Tim acted
// on, undid or did again. A story keeps its ID as Queued carries it
// into the next brief, so the log names it across briefs.
func queuedByApp(b *store.Brief, all []store.Decision) map[string]bool {
	out := map[string]bool{}
	for _, s := range b.Stories {
		if s.State != store.StateQueued {
			continue
		}
		queued, tims := false, false
		for _, d := range all {
			if d.Story != s.ID {
				continue
			}
			if !appAct(d.Act) {
				tims = true
				break
			}
			if d.Act == store.ActAutoQueue {
				queued = true
			}
		}
		if !tims && queued {
			out[s.ID] = true
		}
	}
	return out
}

// waited is the stories of b in Queued the app takes back to Rejected,
// in the order of their IDs: one that went into Queued store.FreshDays
// or more days before the day of b, store.Story.QueuedOn, as Tim asked
// on 18 December 2026, and one whose news began that long before,
// store.Brief.Aged, as he asked on 21 December 2026, unless it was
// queued once its news was that old, which only Tim does, since the
// app queues no such story. A story of Tim's own stays, since he wrote
// it and Remove is what takes it away, and so does one he brought back
// with Z after the app took it to Rejected, as he chose on 16 December
// 2026: the log, all, names that undo, and no redo since.
func waited(b *store.Brief, all []store.Decision) []string {
	unqueued := map[int64]string{}
	kept := map[string]bool{}
	for _, d := range all {
		switch d.Act {
		case store.ActAutoUnqueue:
			unqueued[d.Seq] = d.Story
		case store.ActUndo, store.ActRedo:
			if id, ok := unqueued[d.Undoes]; ok {
				kept[id] = d.Act == store.ActUndo
			}
		}
	}
	const fresh = store.FreshDays * 24 * time.Hour
	today := store.DateOf(b.Day())
	began := b.Began()
	var out []string
	for _, s := range b.Stories {
		if s.State != store.StateQueued || s.Own() || kept[s.ID] {
			continue
		}
		// A date alone, so a day is always 24 hours from the next.
		on, err := time.Parse(time.DateOnly, s.QueuedOn)
		day, told := began[s.ID]
		waitedThere := err == nil && today.Sub(on) >= fresh
		aged := told && today.Sub(day) >= fresh && (err != nil || on.Sub(day) < fresh)
		if waitedThere || aged {
			out = append(out, s.ID)
		}
	}
	slices.Sort(out)
	return out
}

// actedOn is the items of every story a line of the log, all, names in
// the briefs given. Called with r.mu held.
func (r *Review) actedOn(briefs []string, all []store.Decision) (map[string]bool, error) {
	named := map[string]map[string]bool{}
	for _, d := range all {
		if d.Story == "" || !slices.Contains(briefs, d.Brief) {
			continue
		}
		if named[d.Brief] == nil {
			named[d.Brief] = map[string]bool{}
		}
		named[d.Brief][d.Story] = true
	}
	acted := map[string]bool{}
	for id, ss := range named {
		b, err := r.Store.Brief(id)
		if err != nil {
			return nil, err
		}
		for _, s := range b.Stories {
			if ss[s.ID] {
				for _, it := range s.Items {
					acted[it] = true
				}
			}
		}
	}
	return acted, nil
}
