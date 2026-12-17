package review

import (
	"fmt"
	"slices"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Queued is what AutoQueue did: the data story it queued, "" for none,
// the stories that can wait it queued, and the stories it took back to
// Rejected.
type Queued struct {
	Numbers string
	Waits   []string
	Out     []string
}

// AutoQueue is what the app does to Queued by itself after a Collect,
// as Tim chose on 16 December 2026. First it takes back to Rejected
// each story it queued back or more briefs before brief that nobody
// touched since, ActAutoUnqueue, so a week the queue was left alone
// does not block a better story. Then it queues the data story that
// stands out most, stories.NumbersToQueue, and the stories that can
// wait the judge scored highest, as many as fill Queued up to its five,
// stories.WaitsToQueue, each ActAutoQueue.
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
	byApp := queuedByApp(&b, all)
	for _, id := range stale(byApp, ids[:at+1], back) {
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
			delete(byApp, id)
		}
	}
	acted, err := r.actedOn(ids[max(0, at-back+1):at+1], all)
	if err != nil {
		return q, err
	}
	app := map[string]bool{}
	for id := range byApp {
		app[id] = true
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
	return q, nil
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
// on, undid or did again. Each maps to the brief it was queued in. A
// story keeps its ID as Queued carries it into the next brief, so the
// log names it across briefs.
func queuedByApp(b *store.Brief, all []store.Decision) map[string]string {
	out := map[string]string{}
	for _, s := range b.Stories {
		if s.State != store.StateQueued {
			continue
		}
		queuedIn, tims := "", false
		for _, d := range all {
			if d.Story != s.ID {
				continue
			}
			if !appAct(d.Act) {
				tims = true
				break
			}
			if d.Act == store.ActAutoQueue {
				queuedIn = d.Brief
			}
		}
		if !tims && queuedIn != "" {
			out[s.ID] = queuedIn
		}
	}
	return out
}

// stale is the stories of byApp queued back or more briefs before the
// last of briefs, in the order of their IDs.
func stale(byApp map[string]string, briefs []string, back int) []string {
	var out []string
	for id, in := range byApp {
		if i := slices.Index(briefs, in); i >= 0 && len(briefs)-1-i >= back {
			out = append(out, id)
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
