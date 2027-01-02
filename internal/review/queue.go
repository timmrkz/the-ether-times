package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Queued is what AutoQueue did: the data story it queued, "" for none,
// the stories that can wait it queued, the hacks the brief had no room
// for it queued, the stories it took back to Rejected, and the ones it
// took into the brief by the judge's score.
type Queued struct {
	Numbers string
	Waits   []string
	Hacks   []string
	Out     []string
	Brief   []string
}

// AutoQueue is what the app does to Queued by itself after a Collect,
// as Tim chose on 16 December 2026. First it takes back to Rejected
// each story that waited store.FreshDays in Queued, or whose news began
// that long before, see waited, ActAutoUnqueue, so the queue holds what
// is still news and makes room for a better story. Then it queues the data story that
// stands out most, stories.NumbersToQueue, and the stories that can
// wait the judge scored highest, as many as fill Queued up to its five,
// stories.WaitsToQueue, each ActAutoQueue. Last it takes the judge's
// best news of the rest into the brief, up to the least stories
// Settings asks for, hacks first, stories.ToTakeIn, each ActAutoTakeIn,
// as Tim chose on 19 December 2026, under those he bookmarked, which are
// in the brief already, see TakeBookmarked, and queues each hack left
// over, ActAutoQueue.
// All are the app's acts, and Z takes each back. No item of a story the
// log names, in brief or in the briefs before it back counts, is queued
// by itself again, so a story Tim took back or acted on stays where he
// left it, also as Queued goes along into the next brief. A brief that
// went out changes nothing, and one being sent is waited for, since a
// send that fails leaves it open. The review's lock is held from the picks to
// the acts, so no act of Tim's comes between them. See
// docs/decisions/2026-12-16-data-stories-queued-by-themselves.md. A post that
// grouping took out of such a story, since it told another event, stands in a
// story the log does not name, which may be queued or taken in, see
// stories.Moved.
func (r *Review) AutoQueue(brief string, back int) (q Queued, err error) {
	err = afterSend(func() error { return r.autoQueue(brief, back, &q) })
	return q, err
}

// autoQueue is AutoQueue once, which adds to q what it did. A send that
// begins between two of its acts refuses the next, and it is run again
// after it: the log then names what was done, so nothing is done twice.
func (r *Review) autoQueue(brief string, back int, q *Queued) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.Store.Free(brief); err != nil {
		return err
	}
	b, err := r.Store.Brief(brief)
	if err != nil || b.Out() {
		return err
	}
	ids, err := r.Store.Briefs()
	if err != nil {
		return err
	}
	at := slices.Index(ids, brief)
	if at < 0 {
		return fmt.Errorf("%s: no such brief", brief)
	}
	all, err := r.Store.Decisions().All()
	if err != nil {
		return err
	}
	app := queuedByApp(&b, all)
	for _, id := range waited(&b) {
		if err := r.autoMove(brief, id, store.ActAutoUnqueue, ""); err != nil {
			return err
		}
		q.Out = append(q.Out, id)
	}
	if len(q.Out) > 0 {
		if b, err = r.Store.Brief(brief); err != nil {
			return err
		}
		if all, err = r.Store.Decisions().All(); err != nil {
			return err
		}
		for _, id := range q.Out {
			delete(app, id)
		}
	}
	acted, err := r.actedOn(ids[max(0, at-back+1):at+1], all)
	if err != nil {
		return err
	}
	// The two picks never name the same story, since a data story never
	// waits, so both are made from the brief as it was read.
	// Each is said in q only once it is in Queued, so a move that
	// failed is never told as done.
	waits := stories.WaitsToQueue(&b, acted, app)
	if id := stories.NumbersToQueue(&b, acted, app); id != "" && q.Numbers == "" {
		if err := r.autoMove(brief, id, store.ActAutoQueue, store.StateQueued); err != nil {
			return err
		}
		q.Numbers = id
	}
	for _, id := range waits {
		if err := r.autoMove(brief, id, store.ActAutoQueue, store.StateQueued); err != nil {
			return err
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
	// The best is taken in first, under the stories done and what Tim
	// bookmarked, and each next under the one before, so Z takes back the
	// app's lowest pick first.
	picks := byBookmark(&b, all)
	in, hacks := stories.ToTakeIn(&b, acted, skip, least)
	for _, id := range in {
		if err := r.autoTakeIn(brief, id, store.ActAutoTakeIn, slices.Concat(picks, q.Brief)); err != nil {
			return err
		}
		q.Brief = append(q.Brief, id)
	}
	for _, id := range hacks {
		if err := r.autoMove(brief, id, store.ActAutoQueue, store.StateQueued); err != nil {
			return err
		}
		q.Hacks = append(q.Hacks, id)
	}
	return nil
}

// TakeBookmarked takes each story of brief with a post Tim bookmarked on
// X, store.Item.Bookmarked, into the brief, ActBookmark, wherever it
// stands, under the stories done in the order its posts were collected,
// as he asked on 22 December 2026, and gives the ones it took. It needs
// the items grouped into stories and no judgement, so the app calls it
// before the judge starts: a bookmark is Tim's own pick, and he looks
// for it as soon as the sources are read, as he asked the same day.
// The marks of a story go in the same write, one already in the
// brief too, so a bookmark counts once and a story he takes out stays
// out. A post in no story yet keeps its mark for the next Collect. A
// brief that went out changes nothing, and one being sent is waited for.
func (r *Review) TakeBookmarked(brief string) (in []string, err error) {
	err = afterSend(func() error { return r.takeBookmarked(brief, &in) })
	return in, err
}

// takeBookmarked is TakeBookmarked once, which adds to in the stories it
// took, run again after a send that began between two of them, as
// autoQueue is: a story taken has no mark any more.
func (r *Review) takeBookmarked(brief string, in *[]string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.Store.Free(brief); err != nil {
		return err
	}
	b, err := r.Store.Brief(brief)
	if err != nil || b.Out() {
		return err
	}
	marked := map[string]bool{}
	for _, it := range b.Items {
		if it.Bookmarked {
			marked[it.ID] = true
		}
	}
	if len(marked) == 0 {
		return nil
	}
	for _, s := range b.Stories {
		if !slices.ContainsFunc(s.Items, func(id string) bool { return marked[id] }) {
			continue
		}
		if stories.InBrief(s) {
			err := r.Store.UpdateOpen(b.ID, func(b *store.Brief) error {
				unmark(b, s.Items)
				return nil
			})
			if err != nil {
				return err
			}
			continue
		}
		if err := r.autoTakeIn(b.ID, s.ID, store.ActBookmark, *in); err != nil {
			return err
		}
		*in = append(*in, s.ID)
	}
	return nil
}

// Bookmarks is which of ids, stories of brief, have a post Tim bookmarked on
// X, by the kind their rows wear, see stories.KindOf.
func (r *Review) Bookmarks(brief string, ids []string) ([]string, error) {
	b, err := r.Store.Brief(brief)
	if err != nil {
		return nil, err
	}
	from := r.sources()
	var out []string
	for _, s := range b.Stories {
		if !slices.Contains(ids, s.ID) {
			continue
		}
		var items []*store.Item
		for i := range b.Items {
			if slices.Contains(s.Items, b.Items[i].ID) {
				items = append(items, &b.Items[i])
			}
		}
		if stories.KindOf(&s, items, func(source int64) bool { return from[source].bookmarks }) == stories.KindBookmark {
			out = append(out, s.ID)
		}
	}
	return out, nil
}

// byBookmark is the stories in the brief of b that a bookmark brought
// and no line of the log names since: Tim did nothing with them yet, so
// they stand where TakeBookmarked put them.
func byBookmark(b *store.Brief, all []store.Decision) []string {
	last := map[string]string{}
	for _, d := range all {
		last[d.Story] = d.Act
	}
	var out []string
	for _, id := range b.Order {
		if last[id] == store.ActBookmark {
			out = append(out, id)
		}
	}
	return out
}

// unmark takes the marks of Tim's bookmarks off the items of b in ids,
// each of which keeps that it had one.
func unmark(b *store.Brief, ids []string) {
	for i := range b.Items {
		if b.Items[i].Bookmarked && slices.Contains(ids, b.Items[i].ID) {
			b.Items[i].Bookmarked, b.Items[i].ByBookmark = false, true
		}
	}
}

// autoTakeIn takes the story id of brief into the brief as the app's own
// act, under the lowest story done, and one not done under those of over
// too, which were taken in before it. Called with r.mu held.
func (r *Review) autoTakeIn(brief, id, act string, over []string) error {
	return r.actHeld(r.Store.UpdateOpen, brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := stand(b, s)
		s.State = store.StateBrief
		unmark(b, s.Items)
		b.Order = slices.Insert(b.Order, stories.Under(b, b.Order, func(o store.Story) bool {
			return o.Done || !s.Done && slices.Contains(over, o.ID)
		}), id)
		return before, stand(b, s), nil
	})
}

// autoMove moves the story id of brief to state as the app's own act.
// Called with r.mu held.
func (r *Review) autoMove(brief, id, act, state string) error {
	return r.actHeld(r.Store.UpdateOpen, brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := stand(b, s)
		s.State = state
		return before, stand(b, s), nil
	})
}

// RejectOld moves the story id of brief from the brief or Queued to the top
// of Rejected when the pages research read say its news happened FreshDays or
// more days before, see store.Story.HappenedOn, and says whether it did, as
// Tim asked on 25 December 2026 after a post had told a hack of January as
// new. Only a story the app took in or queued by itself: one Tim took in
// stays, or marked done, and its drafts say when it was, since old news that gets its date
// right is still worth telling, as he said on 27 December. In Queued any goes
// at the next Collect, see waited. Z brings it back, after what he did last on
// another story, see book.next, and so does taking it in. Once the log says the app moved it, it never does again, so
// a story he wants all the same stays in the brief, and in Queued until the
// next Collect, see AutoQueue. A brief that went out changes nothing, and
// one being sent is waited for.
func (r *Review) RejectOld(brief, id string) (moved bool, err error) {
	// Asked before anything is waited for: most stories are no old news.
	if old, err := r.oldNews(brief, id); err != nil || !old {
		return false, err
	}
	err = afterSend(func() error {
		r.mu.Lock()
		defer r.mu.Unlock()
		if err := r.Store.Free(brief); err != nil {
			return err
		}
		if old, err := r.oldNews(brief, id); err != nil || !old {
			return err
		}
		all, err := r.Store.Decisions().All()
		if err != nil {
			return err
		}
		if slices.ContainsFunc(all, func(d store.Decision) bool { return d.Story == id && d.Act == store.ActAutoReject }) {
			return nil
		}
		b, err := r.Store.Brief(brief)
		if err != nil {
			return err
		}
		// By who put it in the list it is in: one the app took in and Tim
		// then queued is his.
		if s, err := story(&b, id); err != nil || s.State == store.StateQueued && !queuedByApp(&b, all)[id] || s.State != store.StateQueued && !store.TakenByApp(all)[id] {
			return err
		}
		moved = true
		return r.autoMove(brief, id, store.ActAutoReject, store.StateReject)
	})
	return moved && err == nil, err
}

// oldNews says the story id of brief is in the brief or Queued and not done,
// that the brief is not out, and that research found its news to be old.
func (r *Review) oldNews(brief, id string) (bool, error) {
	b, err := r.Store.Brief(brief)
	if err != nil || b.Out() {
		return false, err
	}
	s, err := story(&b, id)
	if err != nil {
		return false, err
	}
	return b.Old(s.HappenedOn()) && !s.Done && (stories.InBrief(*s) || s.State == store.StateQueued), nil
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
// or more days before the day of b, store.Story.QueuedOn, and one whose
// news began that long before, store.Brief.Aged. None stays, whoever
// queued or wrote it and however often Z brought it back, as Tim asked
// on 21 December 2026: after three days it is gone, and news that is
// still news is found again.
func waited(b *store.Brief) []string {
	today := store.DateOf(b.Day())
	aged := b.Aged()
	var out []string
	for _, s := range b.Stories {
		if s.State != store.StateQueued {
			continue
		}
		// A date alone, so a day is always 24 hours from the next.
		on, err := time.Parse(time.DateOnly, s.QueuedOn)
		if err == nil && today.Sub(on) >= store.FreshDays*24*time.Hour || aged[s.ID] {
			out = append(out, s.ID)
		}
	}
	slices.Sort(out)
	return out
}

// dropped is the stories of brief a Collect took out of Queued, see waited,
// and nobody put in another list since: one Tim queued again or rejected
// himself is where he put it, also once he takes that act back to Rejected.
// The log says it, so the brief keeps nothing of it, and taken back with Z
// the act is no longer in the book.
func (r *Review) dropped(brief string) (map[string]bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	bk, err := r.bookOf(brief)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, d := range bk.done {
		if d.Act == store.ActAutoUnqueue {
			out[d.Story] = true
			continue
		}
		if !out[d.Story] {
			continue
		}
		// By where an act found the story too: a merge that queued it with
		// the story put into it says so only there. A line that does not
		// read moved nothing this can know of.
		for _, raw := range []json.RawMessage{d.Before, d.After} {
			var m mark
			if json.Unmarshal(raw, &m) == nil && m.State != nil && *m.State != "" {
				delete(out, d.Story)
			}
		}
	}
	return out, nil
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
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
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
