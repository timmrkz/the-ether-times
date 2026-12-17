package review

import (
	"fmt"
	"slices"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// QueueByNumbers is what the app does to Queued by itself after a
// Collect, as Tim chose on 16 December 2026. First it takes back to
// Rejected each data story it queued back or more briefs before brief
// that nobody touched since, ActAutoUnqueue, so a week the queue was
// left alone does not block a bigger move. Then it queues the data
// story that stands out most, stories.NumbersToQueue, ActAutoQueue. Both
// are the app's acts, and Z takes them back. No finding of a story the
// log names, in brief or in the briefs before it back counts, is queued
// by itself again, so a story Tim took back or acted on stays where he
// left it while its finding is carried from brief to brief. A brief that
// went out changes nothing. The review's lock is held from the pick to
// the acts, so no act of Tim's comes between them. It says the story it
// queued, "" for none, and those it took out. See
// docs/decisions/2026-12-16-data-stories-queued-by-themselves.md.
func (r *Review) QueueByNumbers(brief string, back int) (queued string, out []string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := r.Store.Brief(brief)
	if err != nil || b.Out() {
		return "", nil, err
	}
	ids, err := r.Store.Briefs()
	if err != nil {
		return "", nil, err
	}
	at := slices.Index(ids, brief)
	if at < 0 {
		return "", nil, fmt.Errorf("%s: no such brief", brief)
	}
	all, err := r.Store.Decisions().All()
	if err != nil {
		return "", nil, err
	}
	byApp := queuedByApp(&b, all)
	for _, id := range stale(byApp, ids[:at+1], back) {
		act := store.ActAutoUnqueue
		err := r.actHeld(r.Store.UpdateOpen, brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
			before := mark{State: ptr(s.State), At: ptr(place(b, id))}
			s.State = ""
			return before, mark{State: ptr(s.State), At: ptr(place(b, id))}, nil
		})
		if err != nil {
			return "", out, err
		}
		out = append(out, id)
	}
	if len(out) > 0 {
		if b, err = r.Store.Brief(brief); err != nil {
			return "", out, err
		}
		if all, err = r.Store.Decisions().All(); err != nil {
			return "", out, err
		}
		for _, id := range out {
			delete(byApp, id)
		}
	}
	acted, err := r.actedOn(ids[max(0, at-back+1):at+1], all)
	if err != nil {
		return "", out, err
	}
	app := map[string]bool{}
	for id := range byApp {
		app[id] = true
	}
	id := stories.NumbersToQueue(&b, acted, app)
	if id == "" {
		return "", out, nil
	}
	act := store.ActAutoQueue
	return id, out, r.actHeld(r.Store.UpdateOpen, brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := mark{State: ptr(s.State), At: ptr(place(b, id))}
		s.State = store.StateQueued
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
