package review

import (
	"fmt"
	"slices"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// QueueByNumbers puts in Queued the data story the app queues by itself
// after a Collect, stories.NumbersToQueue, and says which, "" for none.
// It is logged as the app's act, ActAutoQueue, so Z takes it back. No
// finding of a story the log names, in brief or in the briefs before it
// back counts, is queued by itself again, so a story Tim took back or
// acted on stays where he left it while its finding is carried from
// brief to brief. A brief that went out queues nothing. The review's
// lock is held from the pick to the act, so no act of Tim's comes
// between them. See
// docs/decisions/2026-12-16-data-stories-queued-by-themselves.md.
func (r *Review) QueueByNumbers(brief string, back int) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := r.Store.Brief(brief)
	if err != nil || b.Out() {
		return "", err
	}
	acted, err := r.actedOn(brief, back)
	if err != nil {
		return "", err
	}
	id := stories.NumbersToQueue(&b, acted)
	if id == "" {
		return "", nil
	}
	act := store.ActAutoQueue
	return id, r.actHeld(r.Store.UpdateOpen, brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := mark{State: ptr(s.State), At: ptr(place(b, id))}
		s.State = store.StateQueued
		return before, mark{State: ptr(s.State), At: ptr(place(b, id))}, nil
	})
}

// actedOn is the items of every story a line of the log names, in brief
// and in the briefs before it, back counted with brief. Called with r.mu
// held.
func (r *Review) actedOn(brief string, back int) (map[string]bool, error) {
	ids, err := r.Store.Briefs()
	if err != nil {
		return nil, err
	}
	at := slices.Index(ids, brief)
	if at < 0 {
		return nil, fmt.Errorf("%s: no such brief", brief)
	}
	window := ids[max(0, at-back+1) : at+1]
	all, err := r.Store.Decisions().All()
	if err != nil {
		return nil, err
	}
	named := map[string]map[string]bool{}
	for _, d := range all {
		if d.Story == "" || !slices.Contains(window, d.Brief) {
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
