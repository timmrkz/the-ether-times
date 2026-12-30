// Package review is Tim's review of the day's stories on Today: what he
// decides of a story, accept or reject, its place in the brief, and his
// note, each written into the brief and as a line of the decision log at
// once, and each undone and done again by a line of its own, see the
// spec's Notes, dictation and the decision log. It is the one writer of
// a story's State and Note and of the brief's order, see stories.Order.
// What the model makes of a story is internal/stories'.
//
// It also says how Today shows the brief, Today and Story, so the window
// shows what Go sends and decides nothing of its own.
//
// The acts are adding and removing a story of the user's own, accept,
// reject, move, place and note a story, Research or Write pressed, Work, pick a draft, word it by hand,
// ask for a redraft and retitle the brief, each logged with what the
// model proposed, and the app's own acts after a Collect, a data story
// and a story that can wait queued and one taken out of Queued a week
// later, AutoQueue, which Z takes back the same.
// Undo and Redo are read back from the log. Today shows the brief with
// the briefs before and after it, Story a story with its checks,
// Preview the email, and Days the calendar in the head of Today.
// A story of the user's own, Add, has no items and its links are those
// of its note, and it is taken back when it is left empty, Leave. The
// rule of the order is stories.Order, only adding under the stories done
// and taking out, and a story moved into Queued or Rejected goes under
// those done there, arrived. Done, Research, Write and the drafts landing put a story under
// those done in its list too, under. See
// docs/decisions/2026-12-13-a-story-of-your-own.md.
package review

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Review takes Tim's acts on the stories of a brief. One act at a time,
// so an undo always finds the act it takes back as it was written.
type Review struct {
	Store *store.Store
	// OnX says whether the brief is posted on X, switched on in Settings
	// and connected, which the app knows. nil goes by the switch alone.
	OnX func() bool
	// Said is how near the user said on Memory each sentence comes to the question
	// about, by the sentence's ID, and under none the question itself to being worth
	// asking, see store.AskedOf and Guided. nil says nothing.
	Said func(about string) map[string]int
	mu   sync.Mutex
	// books is what Undo and Redo of each brief take from, read from the
	// log once and then kept as this writes the log, so a key on Today
	// does not read the whole log. Review is the one writer of the acts
	// on a story, so the log and the books never part.
	books map[string]*book
	// typing is what a story, or the brief for "", was before the
	// wording now being typed into it, by brief/story, logged with the
	// wording once it is done, see Edit.
	typing map[string]mark
	// hacks remembers which stories of Rejected are hacks put forward, so
	// Today, drawn at every act, does not read their words each time.
	hacks stories.Hacks
}

// book is the acts of one brief done, oldest first, and undone, the
// last undone last, see stacks.
type book struct {
	done, undone []store.Decision
	// sent is the line of the log that says the brief went out, 0 until
	// it is found, see after.
	sent int64
}

// after is the line of the log an act on brief must come after for Undo
// and Redo to reach it, and whether any can: 0 for a brief that has not
// gone out, the line Publish logged for one that did, since what was done
// before it stays as it went, and none while the brief is still on its
// way and that line is not written yet, or an earlier one. b is the brief as the caller
// read it, nil to read it here. Called with r.mu held.
func (r *Review) after(brief string, b *store.Brief, bk *book) (int64, bool, error) {
	if b == nil {
		read, err := r.Store.Brief(brief)
		if err != nil {
			return 0, false, err
		}
		b = &read
	}
	if r.Store.Newest(brief) != nil {
		// An earlier brief has nothing to take back, which is no failure.
		return 0, false, nil
	}
	if !b.Out() {
		return 0, true, nil
	}
	if bk.sent > 0 {
		return bk.sent, true, nil
	}
	all, err := r.Store.Decisions().All()
	if err != nil {
		return 0, false, err
	}
	for _, d := range all {
		if d.Act == store.ActPublish && d.Brief == brief {
			bk.sent = d.Seq
			return d.Seq, true, nil
		}
	}
	return 0, false, nil
}

// reach is the acts done and undone on brief that Undo and Redo reach,
// see after, which b is handed to. One of a running story changes no brief, so
// the last act is reached on every brief when it is one. Called with r.mu held.
func (r *Review) reach(brief string, b *store.Brief) (bk *book, undo, redo bool, err error) {
	if bk, err = r.bookOf(brief); err != nil {
		return nil, false, false, err
	}
	from, ok, err := r.after(brief, b, bk)
	if err != nil {
		return bk, false, false, err
	}
	reached := func(acts []store.Decision) bool {
		if len(acts) == 0 {
			return false
		}
		last := acts[len(acts)-1]
		return ok && last.Seq > from || ofRunning(last.Act)
	}
	return bk, reached(bk.done), reached(bk.undone), nil
}

// bookOf is the book of brief, read from the log the first time. Called
// with r.mu held.
func (r *Review) bookOf(brief string) (*book, error) {
	if bk := r.books[brief]; bk != nil {
		return bk, nil
	}
	all, err := r.Store.Decisions().All()
	if err != nil {
		return nil, err
	}
	done, undone := stacks(all, brief)
	if r.books == nil {
		r.books = map[string]*book{}
	}
	bk := &book{done: done, undone: undone}
	r.books[brief] = bk
	return bk, nil
}

// ErrNoStory is an act on a story the brief does not have.
var ErrNoStory = errors.New("the brief has no such story")

// mark is what an act changed of one story, before or after it, as the
// log keeps it: its state, its place in the brief's order, -1 for none,
// and its note. A part an act did not change is left out, so undoing it
// leaves that part alone.
type mark struct {
	State *string `json:"state,omitempty"`
	// Done is the story's mark of Tim's own, see store.Story.Done, kept
	// beside every State. A line written before it had none: there
	// StateAccept alone was done.
	Done *bool `json:"done,omitempty"`
	// Began and Landed are when the work on the story began and when
	// its drafts landed, see store.Story.Began.
	Began  *int64  `json:"began,omitempty"`
	Landed *int64  `json:"landed,omitempty"`
	At     *int    `json:"at,omitempty"`
	Note   *string `json:"note,omitempty"`
	// The drafts: the round shown, the draft picked, whether Tim's own
	// wording goes in instead, and his wording.
	Round  *int      `json:"round,omitempty"`
	Picked *int      `json:"picked,omitempty"`
	Mine   *bool     `json:"mine,omitempty"`
	Edit   *editMark `json:"edit,omitempty"`
	// The brief's own title and opening line as Tim typed them, for an
	// act on the brief as a whole.
	Title *string `json:"title,omitempty"`
	// Main is the item the headline links to, chosen by hand, "" for
	// the one brief.Main picks.
	Main *string `json:"main,omitempty"`
	// Hand is the order of a list outside the brief as Tim dragged it,
	// see store.Brief's Hand, or as an act that took a story out of it
	// left it.
	Hand *handMark `json:"hand,omitempty"`
	// Into is the order of the list outside the brief an act moved the
	// story into, which puts it on top, see arrived, or placed it in,
	// under the stories done, see under. A line written
	// before 17 December 2026 has none.
	Into *handMark `json:"into,omitempty"`
	// Split is an item taken out of a story into the story the act
	// names, or put back.
	Split *splitMark `json:"split,omitempty"`
	// Merge is a story put into the story the act names, or taken out
	// again.
	Merge *mergeMark `json:"merge,omitempty"`
	// Aside says whether what research found on the story is set aside,
	// see store.Research.Aside.
	Aside *bool `json:"aside,omitempty"`
	// Link is the link of an item of the story, as collected or as Tim
	// fixed it, see FixLink.
	Link *linkMark `json:"link,omitempty"`
	// Running is what the user said of the story and others of the running
	// story it is in, see Connect. It is kept beside the briefs, never in one.
	Running *runningMark `json:"running,omitempty"`
}

// splitMark is the item Item of the story From, in a story of its own
// when Out says so, and back in From when not, see Review.Split. At is
// its place among From's items. Titled says From was headed by the
// item's own title, which the split took off it and Undo gives back from
// the item, so the log keeps no words of a post, see issue 111.
// Headline is From's headline as a line written before that kept it,
// read only for such a line. Again is From's mark of news told before,
// which the split takes off it, since the item may be all of it that was.
// State is what the item's own story becomes, by the list the item was let go
// over. Mained says the item was picked as From's main one. Told is From's
// drafts as they were, where the split took some of them away, and Untold says
// that it did, see untold. Aside says it set aside what research found of From.
type splitMark struct {
	From     string `json:"from"`
	Item     string `json:"item"`
	Out      bool   `json:"out,omitempty"`
	At       int    `json:"at,omitempty"`
	Titled   bool   `json:"titled,omitempty"`
	Headline string `json:"headline,omitempty"`
	State    string `json:"state,omitempty"`
	Mained   bool   `json:"mained,omitempty"`

	Told   *toldMark `json:"told,omitempty"`
	Untold bool      `json:"untold,omitempty"`
	Aside  bool      `json:"aside,omitempty"`

	Again *store.Again `json:"again,omitempty"`
}

// toldMark is the drafts of a story, all of them, the round shown and the one
// picked, as a split that took some away gives them back.
type toldMark struct {
	Drafts []store.Draft `json:"drafts"`
	Round  int           `json:"round"`
	Picked int           `json:"picked"`
}

// handMark is the order of the list Group, by ID, empty for the order
// its list gives it.
type handMark struct {
	Group string   `json:"group"`
	Order []string `json:"order"`
}

// editMark is Tim's own wording of a story, D, nil for none, and the
// draft it started from, Of.
type editMark struct {
	D  *store.Draft `json:"d"`
	Of *int         `json:"of,omitempty"`
	// Edits is his wording on every other card, store.Story.Edits, nil
	// on a line written before a story kept more than one.
	Edits *[]store.Edit `json:"edits,omitempty"`
}

// editNow is Tim's wording on the cards of s as it stands, every card's,
// for a mark.
func editNow(s *store.Story) *editMark {
	edits := slices.Clone(s.Edits)
	if edits == nil {
		edits = []store.Edit{}
	}
	m := &editMark{Edits: &edits}
	if s.HandEdit != nil {
		d := *s.HandEdit
		m.D = &d
	}
	if s.EditOf != nil {
		of := *s.EditOf
		m.Of = &of
	}
	return m
}

// proposed is what the app proposed of a story at the moment of an act:
// the judge's score. Logs of a build before the simulations were removed
// also hold the default their votes gave it and how many picked it.
type proposed struct {
	Score int `json:"score,omitempty"`
	// Elsewhere says the judge found the story is not about Ethereum,
	// so an act that takes it in can later be counted against the judge.
	Elsewhere bool `json:"elsewhere,omitempty"`
	// Aside says grouping set the story aside as not about crypto, so
	// an act that takes it up can be counted against that check.
	Aside bool `json:"aside,omitempty"`
	// Again says grouping found the story tells the news of a recent
	// brief again, so an act that takes it in can be counted against
	// that check.
	Again bool `json:"again,omitempty"`
	// Code says the story is of changes to code alone, which the judge
	// does not read until Tim takes it up, see stories.Code, so an act
	// that takes it up is counted against keeping code apart.
	Code bool `json:"code,omitempty"`
	// Draft is the model's draft that was picked when Tim worded a story
	// by hand, what his own wording took the place of.
	Draft *store.Draft `json:"draft,omitempty"`
}

// proposalOf is what the app proposed of s, a story of b.
func proposalOf(b *store.Brief, s *store.Story) proposed {
	return proposed{Score: s.Score, Elsewhere: s.Elsewhere, Aside: s.Aside, Again: s.Again != nil, Code: stories.CodeIn(b, *s)}
}

func ptr[T any](v T) *T { return &v }

// place is where id stands in the brief's order, -1 for nowhere.
func place(b *store.Brief, id string) int { return slices.Index(b.Order, id) }

// story is the story id of b.
func story(b *store.Brief, id string) (*store.Story, error) {
	for i := range b.Stories {
		if b.Stories[i].ID == id {
			return &b.Stories[i], nil
		}
	}
	return nil, fmt.Errorf("%s: %w", id, ErrNoStory)
}

// keepsLater is the order of m, as an act on the story id left it, with
// the stories done that came into the list since, as the app takes one
// back to Rejected between Z and Shift Z, still among those done, and under
// them the old news the app moved there since, see RejectOld.
func keepsLater(b *store.Brief, id string, m handMark) []string {
	order := slices.Clone(m.Order)
	var old []string
	for _, o := range b.Hand[m.Group] {
		if o == id || slices.Contains(order, o) {
			continue
		}
		s, err := story(b, o)
		if err != nil || Group(*s) != m.Group {
			continue
		}
		if s.Done {
			order = slices.Insert(order, stories.Under(b, order, stories.Done), o)
		} else if b.Old(s.HappenedOn()) {
			old = append(old, o)
		}
	}
	return slices.Insert(order, stories.Under(b, order, stories.Done), old...)
}

// apply puts m on the story id of b, or on the brief itself for "".
func apply(b *store.Brief, id string, m mark) error {
	if m.Hand != nil {
		setHand(b, m.Hand.Group, m.Hand.Order)
	}
	if m.Into != nil {
		setHand(b, m.Into.Group, keepsLater(b, id, *m.Into))
	}
	if id == "" {
		if m.Note != nil {
			b.Note = *m.Note
		}
		if m.Title != nil {
			b.Title = *m.Title
		}
		return nil
	}
	if m.Split != nil {
		return split(b, id, *m.Split)
	}
	if m.Merge != nil {
		if m.Merge.In {
			return merge(b, id, m.Merge.Gone)
		}
		return unmerge(b, id, *m.Merge)
	}
	s, err := story(b, id)
	if err != nil {
		return err
	}
	if m.Round != nil {
		s.Round = *m.Round
	}
	if m.Picked != nil {
		s.Picked = *m.Picked
	}
	if m.Mine != nil {
		s.Mine = *m.Mine
	}
	if m.Edit != nil {
		s.HandEdit, s.EditOf = m.Edit.D, m.Edit.Of
		if m.Edit.Edits != nil {
			s.Edits = slices.Clone(*m.Edit.Edits)
			if len(s.Edits) == 0 {
				s.Edits = nil
			}
		}
	}
	if m.State != nil {
		s.State = *m.State
		if m.Done == nil {
			s.Done = *m.State == store.StateAccept
		}
	}
	if m.Done != nil {
		s.Done = *m.Done
	}
	if m.Began != nil {
		s.Began = *m.Began
	}
	if m.Landed != nil {
		s.Landed = *m.Landed
	}
	if m.Note != nil {
		s.Note = *m.Note
	}
	if m.Link != nil {
		setLink(b, *m.Link)
	}
	if m.Main != nil {
		s.Main = *m.Main
	}
	if m.Aside != nil && s.Research != nil {
		s.Research.Aside = *m.Aside
	}
	if m.At != nil {
		b.Order = slices.DeleteFunc(b.Order, func(o string) bool { return o == id })
		if at := *m.At; at >= 0 && stories.InBrief(*s) {
			b.Order = slices.Insert(b.Order, min(at, len(b.Order)), id)
		}
	}
	stories.Order(b)
	return nil
}

// act changes the story id of brief by change, which says what it
// changed, before and after, and logs it as act, which change may name
// otherwise. A change that changes
// nothing is not logged.
func (r *Review) act(brief, id string, act *string, change func(b *store.Brief, s *store.Story) (before, after mark, err error), asked ...string) error {
	return r.actIn(r.Store.UpdateOpen, brief, id, act, change, asked...)
}

// landing is act for what work on a story writes, its drafts as they
// land, which reach the story where it is by then, in the brief that went
// out without it or in the next one, see store.UpdateWork. The line is
// logged on the brief that holds it.
func (r *Review) landing(brief, id, act string, change func(b *store.Brief, s *store.Story) (before, after mark, err error), asked ...string) error {
	update := func(brief string, fn func(*store.Brief) error) error { return r.Store.UpdateWork(brief, id, fn) }
	return afterSend(func() error { return r.actIn(update, brief, id, &act, change, asked...) })
}

// afterSend is store.AfterSend for what the app writes by itself, which
// takes the review's lock inside work, so Tim's acts are answered while
// it waits. A send always gets its answer, so nothing need end the wait.
func afterSend(work func() error) error { return store.AfterSend(context.Background(), work) }

// actUnsent is act for Queue, Reject and their take back, which also
// reach a story a brief that went out did not send, see Unsent and
// store.UpdateUnsent.
func (r *Review) actUnsent(brief, id string, act *string, change func(b *store.Brief, s *store.Story) (before, after mark, err error)) error {
	return r.actIn(r.Store.UpdateUnsent, brief, id, act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		if b.Out() && !Unsent(b, *s) {
			return mark{}, mark{}, store.ErrOut
		}
		return change(b, s)
	})
}

// Unsent says the story s of the brief b still takes Queue and Reject,
// and their take back, after b went out, as Tim asked on 15 December
// 2026: a story b did not send, so one he finds in Rejected after
// Publish is queued for the next brief, which starts with it. Not a
// story of his own, which Queue again would take into the brief. The
// store takes such an act only on the newest brief, see
// store.UpdateUnsent, and Today marks the rows it reaches, Row.Unsent.
func Unsent(b *store.Brief, s store.Story) bool {
	return b.Out() && !slices.Contains(b.Order, s.ID) && !s.Own()
}

// actIn is act with the store's update it changes the brief through.
func (r *Review) actIn(update func(string, func(*store.Brief) error) error, brief, id string, act *string, change func(b *store.Brief, s *store.Story) (before, after mark, err error), asked ...string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.actHeld(update, brief, id, act, change, asked...)
}

// actHeld is actIn, called with r.mu held.
func (r *Review) actHeld(update func(string, func(*store.Brief) error) error, brief, id string, act *string, change func(b *store.Brief, s *store.Story) (before, after mark, err error), asked ...string) error {
	var before, after mark
	var prop proposed
	var noted store.Story
	changed := false
	err := update(brief, func(b *store.Brief) error {
		// The brief that holds the story, which work may find carried
		// into the next one, see landing.
		brief = b.ID
		s, err := story(b, id)
		if err != nil {
			return err
		}
		prop = proposalOf(b, s)
		noted = *s
		was, _ := json.Marshal(b)
		hands := cloneHands(b.Hand)
		from := Group(*s)
		if before, after, err = change(b, s); err != nil {
			return err
		}
		before, after = pruned(b, hands, before, after)
		if !appAct(*act) || *act == store.ActAutoReject || s.Done {
			before, after = arrived(b, id, from, hands, before, after)
		}
		stories.Order(b)
		now, _ := json.Marshal(b)
		// An act that sets research aside on Undo is logged even when
		// its drafts were shown already, so Undo always reaches it.
		changed = string(was) != string(now) || before.Aside != nil
		if s, err := story(b, id); err == nil && changed {
			// Undo takes back the act and leaves the story listed.
			s.Unlisted = false
		}
		return nil
	})
	if err != nil || !changed {
		return err
	}
	// A note or a wording kept and not logged yet goes into the log
	// before the act, so the act is the last line and Undo takes back the
	// act, not the note.
	if err := r.noteDone(brief, noted, prop); err != nil {
		return err
	}
	if err := r.typed(brief, id, prop); err != nil {
		return err
	}
	return r.log(store.Decision{Act: *act, Brief: brief, Story: id, Note: strings.Join(asked, " ")}, prop, before, after)
}

func (r *Review) log(d store.Decision, prop proposed, before, after mark) error {
	_, err := r.line(d, prop, before, after)
	return err
}

// line is log, and gives the number of the line.
func (r *Review) line(d store.Decision, prop proposed, before, after mark) (int64, error) {
	var err error
	if d.Proposed, err = json.Marshal(prop); err != nil {
		return 0, err
	}
	if d.Before, err = json.Marshal(before); err != nil {
		return 0, err
	}
	if d.After, err = json.Marshal(after); err != nil {
		return 0, err
	}
	bk, err := r.bookOf(d.Brief)
	if err != nil {
		return 0, err
	}
	logged, err := r.Store.Decisions().Append(d)
	if err != nil {
		// The line may be in the log though its flush failed, and the
		// act is in the brief: the book is read from the log again, so
		// Z takes back the act Tim saw, not the one before it, issue 233.
		delete(r.books, d.Brief)
		return 0, err
	}
	d = logged
	bk.done = append(bk.done, d)
	if forgetsUndone(d.Act) {
		bk.undone = nil
	}
	return d.Seq, nil
}

// forgetsUndone says an act forgets what was undone, so Redo has nothing
// left: every act of Tim's, and never the app's own, which would take
// his Redo away while he looks elsewhere.
func forgetsUndone(act string) bool { return !appAct(act) }

// appAct says the act is the app's own, not Tim's.
func appAct(act string) bool {
	return act == store.ActAutoQueue || act == store.ActAutoUnqueue || act == store.ActAutoTakeIn || act == store.ActAutoReject || act == store.ActAutoRedraft || act == store.ActBookmark
}

// Accept marks the story done and leaves it in its list, Brief, Queued
// or Rejected, since Done is Tim's own mark and says nothing of where a
// story goes, as he chose on 19 December 2026. It puts the story under
// the lowest story marked done in its list, or on top of the list when
// none is, so the stories done stand first in the order he marked them,
// see under. A story done before keeps its place.
func (r *Review) Accept(brief, id string) error {
	return r.act(brief, id, ptr(store.ActAccept), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := stand(b, s)
		var was, now *handMark
		if !s.Done {
			was, now = under(b, s)
		}
		s.Done = true
		if stories.InBrief(*s) {
			s.State = store.StateAccept
		}
		after := stand(b, s)
		before.Into, after.Into = was, now
		return before, after, nil
	})
}

// TakeIn takes the story into the brief as a drop on Brief's tab and A
// do, and keeps its Done. Done stays Tim's own mark that the work on a
// story is done, so a story just taken in is not done until he says so,
// unless he said so before it moved. A story
// in the brief already stays as it is, and one the judge did not propose
// or Tim rejected is logged as a pull in, since the source behind a missed
// story counts double.
func (r *Review) TakeIn(brief, id string) error {
	act := store.ActTakeIn
	return r.act(brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := stand(b, s)
		if stories.InBrief(*s) {
			return before, before, nil
		}
		if takeIn(b, s) {
			act = store.ActPullIn
		}
		return before, stand(b, s), nil
	})
}

// takeIn puts the story into the brief, keeping its Done, as A and a
// drop on Brief's tab take one in, and says whether it was missed, a
// pull in.
func takeIn(b *store.Brief, s *store.Story) (pulled bool) {
	pulled = missed(*s)
	s.State = store.StateBrief
	stories.Order(b)
	return pulled
}

// missed says the judge did not propose the story, or Tim rejected it:
// what a pull in takes in, see stories.Proposed. A story Tim queued is
// not missed.
func missed(s store.Story) bool {
	return s.State == store.StateReject || s.State == "" && !stories.Proposed(s)
}

// Work is Research or Write pressed on a story, and says whether it
// changed anything. It marks the story worked on and leaves it in its
// list, Brief, Queued or Rejected, as Tim chose on 19 December 2026,
// when a press there stopped taking a story into the brief. It puts the
// story under the lowest story done in its list, or on top of the list
// when none is, whatever else is worked on there, as he asked on 21
// December, see under. Every press does, a story worked on before too. A
// story done keeps its place.
func (r *Review) Work(brief, id string) (bool, error) {
	changed := false
	err := r.act(brief, id, ptr(store.ActWork), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := stand(b, s)
		if s.Done {
			return before, before, nil
		}
		before.Began = ptr(s.Began)
		was, now := under(b, s)
		s.Began = tick(b)
		after := stand(b, s)
		after.Began = ptr(s.Began)
		before.Into, after.Into = was, now
		changed = true
		return before, after, nil
	})
	return changed, err
}

// Began marks a story the app researches by itself, one taken into the
// brief with no drafts, worked on once its research begins, and puts
// it under the stories done, as Research pressed would, see Work, since what Tim sees on the list is the same
// work. It is no act, as its drafts are none: Z goes on taking back
// what he did, and the taking in. So it moves a story in the brief
// alone, whose order keeps each act's own place, see apply: in Queued
// and Rejected, Z gives a list back whole as an act left it, and would
// take a place the log never held. It says whether it changed anything.
// A story done keeps its place, and so does one the app took in by
// itself, byApp: it put its stories under those done with the best
// first, and each landing on top of the one before turned that order
// upside down, so the story of the day ended last.
func (r *Review) Began(brief, id string, byApp bool) (bool, error) {
	return r.placed(brief, id, func(b *store.Brief, s *store.Story) bool {
		if s.Done {
			return false
		}
		if Group(*s) == GroupBrief && !byApp {
			under(b, s)
		}
		s.Began = tick(b)
		return true
	})
}

// Ended marks the drafts of a story the app researched by itself
// landed, and puts it as landed does, as Tim asked on 19 December 2026
// when the first story researched stayed at the foot of Brief. It is
// no act, and one the app took in keeps its place, see Began. It says
// whether it changed anything.
func (r *Review) Ended(brief, id string, byApp bool) (bool, error) {
	return r.placed(brief, id, func(b *store.Brief, s *store.Story) bool {
		if !running(*s) {
			return false
		}
		if Group(*s) != GroupBrief || byApp {
			s.Landed = tick(b)
			return true
		}
		var before, after mark
		landed(b, s, &before, &after)
		return true
	})
}

// Halted marks a story no longer worked on whose work ended with no
// drafts, stopped, failed, or ended by Z taking back its taking in, so
// drafts landing on it later are not taken for that work's. It
// stays where it stands. It is no act, and says whether it changed
// anything.
func (r *Review) Halted(brief, id string) (bool, error) {
	return r.placed(brief, id, func(_ *store.Brief, s *store.Story) bool {
		if !running(*s) {
			return false
		}
		s.Began = s.Landed
		return true
	})
}

// onWork writes what work on story id of brief found with no line in the
// log, wherever the story is by then, see store.UpdateWork, once a send
// under way has its answer.
func (r *Review) onWork(brief, id string, fn func(b *store.Brief) error) error {
	return afterSend(func() error {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.Store.UpdateWork(brief, id, fn)
	})
}

// placed changes the place of story id of brief by change, which says
// whether it did, with no line in the log, wherever the story is by
// then, see store.UpdateWork.
func (r *Review) placed(brief, id string, change func(b *store.Brief, s *store.Story) bool) (bool, error) {
	changed := false
	err := r.onWork(brief, id, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		if changed = change(b, s); changed {
			stories.Order(b)
		}
		return nil
	})
	return changed, err
}

// Queue puts the story in Queued, out of the brief, as Q, the Queue
// button and a drop on Queued's tab do, whatever the judge says of it.
// It waits there, and the next brief starts with it once this one went
// out or its day is over, see store.Store.OpenBrief. Queue pressed again takes it back, Reopen.
// Queue, Reject and Reopen also reach a story the newest brief did not
// send once it went out, so a story found in Rejected after Publish is
// queued for the next brief, as Tim asked on 15 December 2026, see
// store.Store.UpdateUnsent.
func (r *Review) Queue(brief, id string) error {
	return r.settle(brief, id, store.ActQueue, store.StateQueued)
}

// Reopen takes back a Reject or a Queue pressed again. It leaves the
// story in Rejected, under those done when it comes from Queued, see arrived,
// where nothing is decided of it and where the judge alone puts a story
// since the simulations were removed, and keeps its Done, Tim's own
// mark. A story in the brief stays where it
// stands: Done pressed again is Undone. Z takes it back to where it was.
func (r *Review) Reopen(brief, id string) error {
	act := store.ActReopen
	return r.actUnsent(brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := stand(b, s)
		switch {
		case stories.InBrief(*s):
			// It stays where it stands, done or not: Done pressed again
			// is Undone.
		case s.Own():
			// A story of Tim's own is never judged: Queue pressed again
			// takes it into the brief, Reject pressed again leaves it in
			// Queued, where he keeps it.
			if s.State == store.StateQueued {
				s.State = store.StateBrief
			} else {
				s.State = store.StateQueued
			}
		default:
			s.State = ""
		}
		stories.Order(b)
		return before, stand(b, s), nil
	})
}

// Undone takes the Done mark off a story, Done pressed again, and leaves
// it in its list, the brief, Queued or Rejected, since Done is Tim's own
// mark and says nothing of where a story goes, as he asked on 16
// December 2026. With a story done under it, it goes under the lowest of
// them, since the stories done stand on top, always, as he said on 21
// December. It is logged as a Reopen, which takes back a Done.
func (r *Review) Undone(brief, id string) error {
	return r.act(brief, id, ptr(store.ActReopen), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := stand(b, s)
		s.Done = false
		if s.State == store.StateAccept {
			s.State = store.StateBrief
		}
		var was, now *handMark
		list := orderOf(b, Group(*s))
		if at := slices.Index(list, id); at >= 0 && stories.Under(b, list, stories.Done) > at {
			was, now = under(b, s)
		}
		stories.Order(b)
		after := stand(b, s)
		before.Into, after.Into = was, now
		return before, after, nil
	})
}

// stand is where the story stands, its State, its Done and its place in
// the brief, as an act marks it before and after.
func stand(b *store.Brief, s *store.Story) mark {
	return mark{State: ptr(s.State), Done: ptr(s.Done), At: ptr(place(b, s.ID))}
}

// settle gives the story the state, logged as act.
func (r *Review) settle(brief, id, act, state string) error {
	return r.actUnsent(brief, id, &act, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := stand(b, s)
		s.State = state
		stories.Order(b)
		return before, stand(b, s), nil
	})
}

// Add makes a story of Tim's own at the end of the group of Today's
// list he added it under, the brief or Queued, and gives its ID. It
// has no items and nothing but its note says what it is: Write drafts
// it from the note and the pages its links lead to, as Tim asked on 13
// December 2026, see store.Story.Own. Undo takes it back, a story
// removed, and Redo brings it back as it was.
func (r *Review) Add(brief, group string) (string, error) {
	state := store.StateBrief
	switch group {
	case GroupBrief:
	case GroupQueued:
		state = store.StateQueued
	default:
		return "", fmt.Errorf("a story of your own goes in the brief or in Queued, not in %q", group)
	}
	var key [6]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "", err
	}
	id := store.OwnPrefix + hex.EncodeToString(key[:])
	r.mu.Lock()
	defer r.mu.Unlock()
	var before, after mark
	err := r.Store.UpdateOpen(brief, func(b *store.Brief) error {
		before = mark{State: ptr(store.StateRemoved), At: ptr(-1)}
		b.Stories = append(b.Stories, store.Story{ID: id, Items: []string{}, State: state})
		// It stands at the end of its list, where New story was pressed,
		// not on top, where a story moved into the list goes.
		if group == GroupQueued {
			was := slices.Clone(b.Hand[group])
			list := slices.DeleteFunc(listIDs(queued(b, new(stories.Hacks))), func(o string) bool { return o == id })
			list = append(list, id)
			setHand(b, group, list)
			before.Hand = &handMark{Group: group, Order: was}
			after.Hand = &handMark{Group: group, Order: list}
		} else {
			b.Order = append(b.Order, id)
		}
		stories.Order(b)
		after.State, after.At = ptr(state), ptr(place(b, id))
		return nil
	})
	if err != nil {
		return "", err
	}
	return id, r.log(store.Decision{Act: store.ActAddStory, Brief: brief, Story: id}, proposed{}, before, after)
}

// Leave is said when Tim leaves the story id, and says whether it took
// it back: a story of his own he added and left as it came, with no
// note and no draft, is taken back as Z would take it back, so a New
// story pressed and left does not stay in the list with no words. Its
// add need not be the last act, since New story pressed again, or the
// next act's call, may come before Leave does: only no later act may
// name it, for then it is his to undo.
func (r *Review) Leave(brief, id string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := r.Store.Brief(brief)
	if err != nil {
		return false, err
	}
	s, err := story(&b, id)
	if err != nil || !s.Own() || s.State == store.StateRemoved || strings.TrimSpace(s.Note) != "" || len(s.Drafts) > 0 {
		return false, nil
	}
	bk, err := r.bookOf(brief)
	if err != nil {
		return false, err
	}
	at := -1
	for i, d := range bk.done {
		if d.Story == id {
			at = i
		}
	}
	if at < 0 || bk.done[at].Act != store.ActAddStory {
		return false, nil
	}
	_, err = r.undoAt(brief, bk, at)
	return true, err
}

// Split takes item out of the story id into a story of its own, as a
// source dragged out of the pills on the story's pane does, and gives
// the act, whose Story is the new one. The two are kept apart, so grouping never puts
// them together again, as Tim asked on 15 December 2026 in place of
// joining stories by hand: grouping joins generously, and he splits what
// it joined wrong. Undo puts the item back, Redo takes it out again.
//
// to is the list the source was let go over, a group of Today's list, and the
// new story goes there as any story moved there does, on top under those done,
// so it is seen arriving. "" is over no list: it goes on top of Rejected with
// nothing decided of it. It stood where the judge put it before, far down
// Rejected, and on 29 December 2026 nobody could say where the source had gone.
//
// The main source is taken out like any other, and the next one leads. What was
// told from the source goes with it, see untold, and so does what research
// found, looked for from the source too, where drafts went, none is left, or
// work runs on the story, working, which begins again without the source.
func (r *Review) Split(brief, id, item, to string, working bool) (Step, error) {
	state := ""
	switch to {
	case "":
	case GroupLeftOut:
		state = store.StateReject
	case GroupQueued:
		state = store.StateQueued
	case GroupBrief:
		state = store.StateBrief
	default:
		return Step{}, fmt.Errorf("a source goes in the brief, in Queued or in Rejected, not in %q", to)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var fresh string
	var noted store.Story
	var prop proposed
	var before, after mark
	err := r.Store.UpdateOpen(brief, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		if !slices.Contains(s.Items, item) {
			return fmt.Errorf("%s is not an item of this story", item)
		}
		if len(s.Items) < 2 {
			return errors.New("a story of one source has nothing to split from")
		}
		at := slices.IndexFunc(b.Items, func(it store.Item) bool { return it.ID == item })
		if at < 0 {
			return fmt.Errorf("the brief has no item %s", item)
		}
		prop, noted = proposalOf(b, s), *s
		fresh = stories.FreeID(b, b.Items[at])
		m := splitMark{From: id, Item: item, At: slices.Index(s.Items, item), Titled: s.Headline == stories.Headline(b.Items[at]), Again: s.Again, Mained: s.Main == item}
		was := toldMark{Drafts: slices.Clone(s.Drafts), Round: s.Round, Picked: s.Picked}
		out := splitMark{From: m.From, Item: m.Item, Out: true, At: m.At, State: state, Untold: true}
		hands := cloneHands(b.Hand)
		if err := split(b, fresh, out); err != nil {
			return err
		}
		if s, err = story(b, id); err != nil {
			return err
		}
		if out.Untold = len(s.Drafts) < len(was.Drafts); out.Untold {
			m.Untold, m.Told = true, &was
		}
		if found := s.Found(); found != nil && (out.Untold || working || len(s.Drafts) == 0) {
			found.Aside, m.Aside, out.Aside = true, true, true
		}
		before, after = mark{Split: &m}, mark{Split: &out}
		before, after = arrived(b, fresh, GroupNone, hands, before, after)
		stories.Order(b)
		return nil
	})
	if err != nil {
		return Step{}, err
	}
	if err := r.noteDone(brief, noted, prop); err != nil {
		return Step{}, err
	}
	if err := r.typed(brief, id, prop); err != nil {
		return Step{}, err
	}
	d := store.Decision{Act: store.ActSplit, Brief: brief, Story: fresh}
	if d.Seq, err = r.line(d, proposed{}, before, after); err != nil {
		return Step{}, err
	}
	return stepOf(d, after), nil
}

// untold takes the drafts told from gone, an item about to leave the story s of
// b, away from s, and says whether there were any, see stories.ToldFrom. The
// newest round with a draft left is shown, so drafts of before gone came in are
// back at once. A story with none left is drafted as one that never was. A
// story marked done, or with words of Tim's own on a card, keeps all: they are
// his to change. On 29 December 2026 a story kept four drafts of a source taken
// out of it, and was taken for that source and rejected in its place.
func untold(b *store.Brief, s *store.Story, gone store.Item) bool {
	if s.Done || len(s.Worded()) > 0 {
		return false
	}
	told := stories.ToldFrom(*s, gone, b.Items)
	picked, round := -1, -1
	var left []store.Draft
	for i, d := range s.Drafts {
		if told(d) {
			continue
		}
		if i == s.Picked {
			picked = len(left)
		}
		round = max(round, d.Round)
		left = append(left, d)
	}
	if len(left) == len(s.Drafts) {
		return false
	}
	if slices.ContainsFunc(left, func(d store.Draft) bool { return d.Round == s.Round }) {
		round = s.Round
	}
	if picked < 0 || left[picked].Round != round {
		picked = max(0, slices.IndexFunc(left, func(d store.Draft) bool { return d.Round == round }))
	}
	s.Drafts, s.Round, s.Picked = left, max(0, round), picked
	return true
}

// split puts the item of m in the story id of its own, made when it is
// not there, and keeps it apart from the story it came from. When m is
// not Out it puts the item back in its place, with the headline the
// story had, and takes the story id away when that item was all it
// held: a story grouping joined into it since keeps its items there.
func split(b *store.Brief, id string, m splitMark) error {
	from, err := story(b, m.From)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(b.Items, func(it store.Item) bool { return it.ID == m.Item })
	if at < 0 {
		return fmt.Errorf("the brief has no item %s", m.Item)
	}
	if !m.Out {
		// The headline the split took, the item's own title, is given
		// back, and one written since is kept.
		was := m.Headline
		if m.Titled {
			was = stories.Headline(b.Items[at])
		}
		if was != "" && len(from.Items) > 0 && from.Headline == headOf(b, *from) {
			from.Headline = was
		}
		if !slices.Contains(from.Items, m.Item) {
			from.Items = slices.Insert(from.Items, min(max(m.At, 0), len(from.Items)), m.Item)
		}
		from.Apart = slices.DeleteFunc(from.Apart, func(a string) bool { return a == id })
		from.Again = m.Again
		if m.Mained {
			from.Main = m.Item
		}
		if m.Told != nil {
			from.Drafts, from.Round, from.Picked = slices.Clone(m.Told.Drafts), m.Told.Round, m.Told.Picked
		}
		if m.Aside && from.Research != nil {
			from.Research.Aside = false
		}
		if s, err := story(b, id); err == nil {
			s.Items = slices.DeleteFunc(s.Items, func(i string) bool { return i == m.Item })
			s.Apart = slices.DeleteFunc(s.Apart, func(a string) bool { return a == m.From })
			if s.Main == m.Item {
				s.Main = ""
			}
			if len(s.Items) == 0 {
				b.Stories = slices.DeleteFunc(b.Stories, func(s store.Story) bool { return s.ID == id })
				b.Order = slices.DeleteFunc(b.Order, func(o string) bool { return o == id })
			}
		}
		stories.Order(b)
		return nil
	}
	onlyIn(b, id, m.From, m.Item)
	if from, err = story(b, m.From); err != nil {
		return err
	}
	if m.Untold {
		untold(b, from, b.Items[at])
	}
	if m.Aside && from.Research != nil {
		from.Research.Aside = true
	}
	from.Items = slices.DeleteFunc(from.Items, func(i string) bool { return i == m.Item })
	from.Again = nil
	if from.Main == m.Item {
		from.Main = ""
	}
	// A headline that was the split source's own title goes with it, and
	// the story is headed as its items left head it, see stories.Head:
	// split from the newest finding of a place, it is headed by the
	// newest left, never back by the first, issue 287.
	if len(from.Items) > 0 && from.Headline == stories.Headline(b.Items[at]) {
		from.Headline = headOf(b, *from)
	}
	if !slices.Contains(from.Apart, id) {
		from.Apart = append(from.Apart, id)
	}
	if s, err := story(b, id); err == nil {
		if !slices.Contains(s.Items, m.Item) {
			s.Items = append(s.Items, m.Item)
		}
		if !slices.Contains(s.Apart, m.From) {
			s.Apart = append(s.Apart, m.From)
		}
	} else {
		b.Stories = append(b.Stories, store.Story{ID: id, Items: []string{m.Item}, Headline: stories.Headline(b.Items[at]), Apart: []string{m.From}, State: m.State})
	}
	stories.Order(b)
	return nil
}

// onlyIn takes items out of every story of b but the two an act is about, and
// takes away one left with none. A Collect may have moved them between an act
// taken back and its Redo, see stories.Moved, and a post stands in one story.
func onlyIn(b *store.Brief, one, other string, items ...string) {
	gone := func(id string) bool { return slices.Contains(items, id) }
	b.Stories = slices.DeleteFunc(b.Stories, func(s store.Story) bool {
		return s.ID != one && s.ID != other && len(s.Items) > 0 && !slices.ContainsFunc(s.Items, func(id string) bool { return !gone(id) })
	})
	for i := range b.Stories {
		s := &b.Stories[i]
		if s.ID == one || s.ID == other || !slices.ContainsFunc(s.Items, gone) {
			continue
		}
		headed := gone(headedBy(b, *s))
		s.Items, s.Beside = slices.DeleteFunc(slices.Clone(s.Items), gone), slices.DeleteFunc(slices.Clone(s.Beside), gone)
		if gone(s.Main) {
			s.Main = ""
		}
		if headed {
			s.Headline = headOf(b, *s)
		}
	}
}

// headOf is the headline the items of s in b give it, see
// stories.Head, "" for none.
func headOf(b *store.Brief, s store.Story) string {
	return stories.Head(s, stories.ItemsOf(b, s))
}

// SetMain chooses the item the story's headline links to, one of its
// own items on the web.
func (r *Review) SetMain(brief, id, item string) error {
	return r.act(brief, id, ptr(store.ActMain), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		if !slices.Contains(s.Items, item) {
			return mark{}, mark{}, fmt.Errorf("%s is not an item of this story", item)
		}
		before := mark{Main: ptr(s.Main)}
		s.Main = item
		return before, mark{Main: ptr(s.Main)}, nil
	})
}

// Reject leaves the story out of the brief.
func (r *Review) Reject(brief, id string) error {
	return r.actUnsent(brief, id, ptr(store.ActReject), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := stand(b, s)
		s.State = store.StateReject
		stories.Order(b)
		return before, stand(b, s), nil
	})
}

// Remove takes a story of Tim's own away, to no list: Remove on its
// pane, in place of Reject, since a story he wrote is no verdict on what
// the app found, as he asked on 13 December 2026. Z brings it back as it
// was, with its note and drafts.
func (r *Review) Remove(brief, id string) error {
	return r.act(brief, id, ptr(store.ActRemoveStory), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		if !s.Own() {
			return mark{}, mark{}, errors.New("only a story of your own is removed, the others are rejected")
		}
		before := stand(b, s)
		s.State = store.StateRemoved
		stories.Order(b)
		return before, mark{State: ptr(s.State), Done: ptr(s.Done), At: ptr(-1)}, nil
	})
}

// Move moves a story of the brief up, by -1, or down, by 1, past the
// next story. A story at the top moved up goes to the foot, and one at
// the foot moved down to the top, as J and K go round, which Tim asked
// for on 14 December 2026. A story alone in the brief stays. A story of
// Queued moves the same way in its list, see moveInList.
func (r *Review) Move(brief, id string, by int) error {
	if by != -1 && by != 1 {
		return fmt.Errorf("a story moves by one, not %d", by)
	}
	return r.act(brief, id, ptr(store.ActMove), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		from := place(b, id)
		if from < 0 {
			return moveInList(b, *s, by)
		}
		shown := InOrder(b)
		if len(shown) < 2 {
			return mark{At: ptr(from)}, mark{At: ptr(from)}, nil
		}
		// Past an end it goes after the last or before the first, which
		// is where taking it out and putting it in at the place of that
		// story leaves it, as for a step of one.
		next := (slices.Index(shown, id) + by + len(shown)) % len(shown)
		to := place(b, shown[next])
		b.Order = slices.Delete(b.Order, from, from+1)
		b.Order = slices.Insert(b.Order, to, id)
		return mark{At: ptr(from)}, mark{At: ptr(to)}, nil
	})
}

// moveInList moves a story of Queued one place up or down in its hand
// order, as Shift K and Shift J do in the brief, round from either end,
// which Tim asked for on 14 December 2026. Rejected takes no hand order
// but the stories moved there, see leftOut, and a key there changes
// nothing, as at the edge of a section.
func moveInList(b *store.Brief, s store.Story, by int) (mark, mark, error) {
	if Group(s) != GroupQueued {
		return mark{}, mark{}, nil
	}
	list := listIDs(queued(b, new(stories.Hacks)))
	if len(list) < 2 {
		return mark{}, mark{}, nil
	}
	at := slices.Index(list, s.ID)
	rest := slices.Delete(slices.Clone(list), at, at+1)
	// Past an end it goes before the first or after the last, as in the
	// brief.
	before := ""
	switch to := at + by; {
	case to >= len(list):
		before = rest[0]
	case to >= 0 && to < len(rest):
		before = rest[to]
	}
	return placeInList(b, s, before)
}

// Place puts a story before the story before in its list, or at the
// list's end for "", as a drag puts it: in the brief's order for a story
// of the brief, and in the hand order of Queued for one of Queued, Tim's
// ask, 13 December 2026. Rejected takes no place, see leftOut.
func (r *Review) Place(brief, id, before string) error {
	return r.act(brief, id, ptr(store.ActMove), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		from := place(b, id)
		if from < 0 {
			return placeInList(b, *s, before)
		}
		b.Order = slices.Delete(b.Order, from, from+1)
		to := len(b.Order)
		if before != "" {
			if to = place(b, before); to < 0 {
				return mark{}, mark{}, fmt.Errorf("%s is not in the brief", before)
			}
		}
		b.Order = slices.Insert(b.Order, to, id)
		return mark{At: ptr(from)}, mark{At: ptr(to)}, nil
	})
}

// Note keeps Tim's note on a story as it is typed or dictated, at once,
// and logs nothing: the note goes into the log once it is done, see
// NoteDone, not once a letter.
func (r *Review) Note(brief, id, text string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Store.UpdateOpen(brief, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		s.Note = text
		return nil
	})
}

// NoteDone logs the note on a story as it stands, when it differs from
// the note the log last has for it: Tim left the field, or moved to
// another story.
func (r *Review) NoteDone(brief, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := r.Store.Brief(brief)
	if err != nil {
		return err
	}
	s, err := story(&b, id)
	if err != nil {
		return err
	}
	return r.noteDone(brief, *s, proposalOf(&b, s))
}

// noteDone logs the note of s, a story of brief, unless the log has it
// already. Called with r.mu held.
func (r *Review) noteDone(brief string, s store.Story, prop proposed) error {
	// An earlier brief takes no act, see store.UpdateOpen, and a note done
	// is one though it changes nothing in the brief.
	if err := r.Store.Newest(brief); err != nil {
		return err
	}
	logged, err := r.logged(brief, s)
	if err != nil || s.Note == logged {
		return err
	}
	d := store.Decision{Act: store.ActNote, Brief: brief, Story: s.ID, Note: s.Note}
	return r.log(d, prop, mark{Note: ptr(logged)}, mark{Note: ptr(s.Note)})
}

// logged is the note the log has for s, a story of brief, now, "" when
// it has none. A story that waited in Queued came with the note it had,
// so where brief has no line of it, the briefs it waited in say it, the
// last one first: a note is logged once, however many briefs its story
// waits in, issue 497. Called with r.mu held.
func (r *Review) logged(brief string, s store.Story) (string, error) {
	for _, b := range slices.Backward(append(slices.Clone(s.WaitedIn), brief)) {
		bk, err := r.bookOf(b)
		if err != nil {
			return "", err
		}
		if note, ok := noteLogged(bk.done, s.ID); ok {
			return note, nil
		}
	}
	return "", nil
}

// noteLogged is the note the acts done have for a story now, and whether
// one of them says it. A merge into the story says it too: its line has
// both notes, which the story keeps together, see bothNotes.
func noteLogged(done []store.Decision, id string) (string, bool) {
	for _, d := range slices.Backward(done) {
		if d.Story != id {
			continue
		}
		if d.Act == store.ActNote {
			return d.Note, true
		}
		if d.Act != store.ActMerge {
			continue
		}
		var before mark
		if json.Unmarshal(d.Before, &before) == nil && before.Merge != nil && before.Merge.Story != nil {
			return bothNotes(before.Merge.Note, before.Merge.Story.Note), true
		}
	}
	return "", false
}

// isAct says the line is an act of the review, which Undo takes back.
func isAct(act string) bool {
	switch act {
	case store.ActAccept, store.ActReject, store.ActPullIn, store.ActTakeIn, store.ActQueue, store.ActUndecide, store.ActReopen, store.ActMain,
		store.ActMove, store.ActNote, store.ActVariant, store.ActHandEdit, store.ActRedraft, store.ActPolish, store.ActAddStory, store.ActRemoveStory, store.ActSplit, store.ActMerge, store.ActConnect, store.ActDisconnect,
		store.ActFixLink, store.ActAutoQueue, store.ActAutoUnqueue, store.ActAutoTakeIn, store.ActAutoReject, store.ActAutoRedraft, store.ActBookmark, store.ActWork:
		return true
	}
	return false
}

// stacks reads the log of brief into what is done, oldest first, and
// what is undone, the last undone last, as Undo and Redo use them: an
// act is done, an undo moves the act it names to the undone, a redo moves
// it back, and a new act forgets what was undone.
func stacks(all []store.Decision, brief string) (done, undone []store.Decision) {
	for _, d := range all {
		if d.Brief != brief {
			continue
		}
		switch {
		case isAct(d.Act):
			done = append(done, d)
			if forgetsUndone(d.Act) {
				undone = nil
			}
		case d.Act == store.ActUndo:
			if i := slices.IndexFunc(done, func(x store.Decision) bool { return x.Seq == d.Undoes }); i >= 0 {
				undone = append(undone, done[i])
				done = slices.Delete(done, i, i+1)
			}
		case d.Act == store.ActRedo:
			if i := slices.IndexFunc(undone, func(x store.Decision) bool { return x.Seq == d.Undoes }); i >= 0 {
				done = append(done, undone[i])
				undone = slices.Delete(undone, i, i+1)
			}
		}
	}
	return done, undone
}

// Step is the act Undo took back or Redo did again: what it was, the
// store.Act names, the story it names, and for a merge the story that
// went into it, so the app's log can say which act it was without its
// words, see issue 135. Seq is the act's line in the log, and TookOut
// says Undo took the story out of the brief, as it takes back a taking
// in or a merge that brought it there. From is the story a split took a source
// from, or gives it back to, and Untold says its drafts went or came back with
// it, see untold. The zero Step is no act: there
// was none to take.
type Step struct {
	Act     string
	Story   string
	Gone    string
	From    string
	Seq     int64
	TookOut bool
	Untold  bool
}

// Did says whether the step took an act.
func (s Step) Did() bool { return s.Act != "" }

// stepOf is the Step of the act on line d of the log.
func stepOf(d store.Decision, m mark) Step {
	st := Step{Act: d.Act, Story: d.Story, Seq: d.Seq}
	if m.Merge != nil {
		st.Gone = m.Merge.Gone
	}
	if m.Split != nil {
		st.From, st.Untold = m.Split.From, m.Split.Untold
	}
	return st
}

// Undo takes back the last act on brief that is not undone, and says
// which it was.
func (r *Review) Undo(brief string) (Step, error) { return r.step(brief, true) }

// Redo does the last act undone again, and says which it was.
func (r *Review) Redo(brief string) (Step, error) { return r.step(brief, false) }

func (r *Review) step(brief string, undo bool) (Step, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stepHeld(brief, undo)
}

// stepHeld is step, called with r.mu held.
func (r *Review) stepHeld(brief string, undo bool) (Step, error) {
	bk, canUndo, canRedo, err := r.reach(brief, nil)
	if err != nil {
		return Step{}, err
	}
	if undo {
		if !canUndo {
			return Step{}, nil
		}
		return r.undoAt(brief, bk, bk.next())
	}
	if !canRedo {
		return Step{}, nil
	}
	d := bk.undone[len(bk.undone)-1]
	var m mark
	if err := json.Unmarshal(d.After, &m); err != nil {
		return Step{}, fmt.Errorf("line %d of the log cannot be undone: %w", d.Seq, err)
	}
	if m.Running != nil {
		err = r.stand(d, m.Running.Pairs, false)
	} else {
		err = r.Store.UpdateUnsent(brief, func(b *store.Brief) error { return apply(b, d.Story, ownPlace(b, d, m)) })
	}
	if err != nil {
		return Step{}, err
	}
	if _, err := r.Store.Decisions().Redo(d.Seq, ""); err != nil {
		delete(r.books, brief) // read again, see log
		return Step{}, err
	}
	bk.undone = bk.undone[:len(bk.undone)-1]
	bk.done = append(bk.done, d)
	return stepOf(d, m), nil
}

// next is the act Undo takes back, the last one, but for what the app did as
// research it started by itself ended, a story moved to Rejected as old news,
// see RejectOld, or shown with new drafts, see CaughtUp: that research ends at
// any moment, so Z pressed for what the user did on another story just before
// takes that back first, and the app's act after it. Without this the old news
// came back into the brief for good by a Z meant for something else. It steps
// over the app's act once: with an act taken back already, the next Z is for
// what the app did, never for an act older still.
func (bk *book) next() int {
	last := len(bk.done) - 1
	if len(bk.undone) > 0 {
		return last
	}
	i, moved := last, map[string]bool{}
	for ; i >= 0 && (bk.done[i].Act == store.ActAutoReject || bk.done[i].Act == store.ActAutoRedraft); i-- {
		moved[bk.done[i].Story] = true
	}
	if i < 0 || appAct(bk.done[i].Act) || moved[bk.done[i].Story] {
		return last
	}
	return i
}

// undoAt takes back the act at i of the acts done on brief, as an undo
// in the log, which stacks reads back from wherever the act stands.
// Called with r.mu held.
func (r *Review) undoAt(brief string, bk *book, i int) (Step, error) {
	d := bk.done[i]
	var m mark
	if err := json.Unmarshal(d.Before, &m); err != nil {
		return Step{}, fmt.Errorf("line %d of the log cannot be undone: %w", d.Seq, err)
	}
	st := stepOf(d, m)
	if m.Running != nil {
		if err := r.stand(d, m.Running.Pairs, true); err != nil {
			return Step{}, err
		}
	} else if err := r.Store.UpdateUnsent(brief, func(b *store.Brief) error {
		was := inBrief(b, d.Story)
		if err := apply(b, d.Story, ownPlace(b, d, m)); err != nil {
			return err
		}
		st.TookOut = was && !inBrief(b, d.Story)
		return nil
	}); err != nil {
		return Step{}, err
	}
	if _, err := r.Store.Decisions().Undo(d.Seq, ""); err != nil {
		delete(r.books, brief) // read again, see log
		return Step{}, err
	}
	bk.done = slices.Delete(bk.done, i, i+1)
	bk.undone = append(bk.undone, d)
	return st, nil
}

// inBrief says the story id of b is in the brief.
func inBrief(b *store.Brief, id string) bool {
	s, err := story(b, id)
	return err == nil && stories.InBrief(*s)
}

// ownPlace is m, a mark of the line d, as it is put on b. The add of a
// story of Tim's own keeps the whole order of Queued, before and after,
// as every act on a list does, and Z puts that order back. Leave takes
// an add back after later acts, and Shift Z then brings it back, so put
// back whole, the order would undo what those acts did to the rest of
// the list, issue 221. So an add only takes its own story out of the
// list as it stands, or puts it back at the end, where New story put it.
func ownPlace(b *store.Brief, d store.Decision, m mark) mark {
	if d.Act != store.ActAddStory || m.Hand == nil {
		return m
	}
	g := m.Hand.Group
	var order []string
	if m.State != nil && *m.State == store.StateRemoved {
		order = slices.DeleteFunc(slices.Clone(b.Hand[g]), func(o string) bool { return o == d.Story })
	} else {
		order = append(slices.DeleteFunc(listIDs(queued(b, new(stories.Hacks))), func(o string) bool { return o == d.Story }), d.Story)
	}
	m.Hand = &handMark{Group: g, Order: order}
	return m
}

// Steps says whether brief has an act to undo and one to redo.
func (r *Review) Steps(brief string) (undo, redo bool, err error) {
	undo, redo, _, err = r.stepsOf(brief, nil)
	return undo, redo, err
}

// stepsOf is Steps of the brief b as the caller read it, so Today reads
// the brief once, not twice, see issue 225: a busy day's brief is
// 2.4 MB to read and decode. last is the line Undo takes back.
func (r *Review) stepsOf(brief string, b *store.Brief) (undo, redo bool, last int64, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	bk, undo, redo, err := r.reach(brief, b)
	if err == nil && undo {
		last = bk.done[bk.next()].Seq
	}
	return undo, redo, last, err
}

// placeInList puts the story s before the story before in the list
// outside the brief it is in, or at its end for "", and keeps the list's
// order as Tim's hand order.
func placeInList(b *store.Brief, s store.Story, before string) (mark, mark, error) {
	g := Group(s)
	switch g {
	case GroupBrief:
		return mark{}, mark{}, errors.New("a story of the brief moves in the brief's order")
	case GroupLeftOut:
		return mark{}, mark{}, errors.New("a story in Rejected takes no place by hand")
	}
	list := listIDs(queued(b, new(stories.Hacks)))
	list = slices.DeleteFunc(list, func(o string) bool { return o == s.ID })
	to := len(list)
	if before != "" {
		if to = slices.Index(list, before); to < 0 {
			return mark{}, mark{}, fmt.Errorf("%s is not in the list of %s", before, s.ID)
		}
	}
	list = slices.Insert(list, to, s.ID)
	was := slices.Clone(b.Hand[g])
	setHand(b, g, list)
	return mark{Hand: &handMark{Group: g, Order: was}}, mark{Hand: &handMark{Group: g, Order: list}}, nil
}

// setHand keeps order as the hand order of the list g, and forgets it
// for an empty one.
func setHand(b *store.Brief, g string, order []string) {
	if len(order) == 0 {
		delete(b.Hand, g)
		return
	}
	if b.Hand == nil {
		b.Hand = map[string][]string{}
	}
	b.Hand[g] = slices.Clone(order)
}

// pruned takes the stories an act moved out of a list out of that
// list's hand order, so one queued again shows first in Queued, and
// has the act's marks carry the order as it was, so Z puts it back.
// An act moves one story, so at most one list loses one.
func pruned(b *store.Brief, was map[string][]string, before, after mark) (mark, mark) {
	for g, order := range b.Hand {
		kept := slices.DeleteFunc(slices.Clone(order), func(id string) bool {
			s, err := story(b, id)
			return err != nil || Group(*s) != g
		})
		if len(kept) == len(order) {
			continue
		}
		setHand(b, g, kept)
		if before.Hand == nil {
			before.Hand = &handMark{Group: g, Order: was[g]}
			after.Hand = &handMark{Group: g, Order: kept}
		}
	}
	return before, after
}

// arrived puts the story id, which an act of Tim's moved out of the list
// from, on top of the list outside the brief it moved into, Queued or
// Rejected, under the stories done, as the brief puts a story taken in,
// see stories.Order, so wherever a story goes it is seen arriving, as
// Tim asked on 17 December 2026, and the stories done stay on top, as he
// asked on 21 December. Queued keeps its whole order then, so the
// story stands over every other not done, see queued. Rejected keeps
// only the stories Tim moved there, the last first, over the rest in the
// judge's order. The act's marks carry the list's order as it was and as it is,
// so Z puts it back and Shift Z on top again. The app's own acts move a
// story where its list puts it, and one done among the stories done.
func arrived(b *store.Brief, id, from string, hands map[string][]string, before, after mark) (mark, mark) {
	s, err := story(b, id)
	if err != nil {
		return before, after
	}
	g := Group(*s)
	if g == from || (g != GroupQueued && g != GroupLeftOut) {
		return before, after
	}
	order := slices.DeleteFunc(orderOf(b, g), func(o string) bool { return o == id })
	order = slices.Insert(order, stories.Under(b, order, stories.Done), id)
	setHand(b, g, order)
	before.Into = &handMark{Group: g, Order: hands[g]}
	after.Into = &handMark{Group: g, Order: order}
	return before, after
}

// running says the story is worked on now, its work begun after its
// drafts last landed.
func running(s store.Story) bool { return s.Began > s.Landed }

// tick is the next step of the work on the stories of b, see
// store.Story.Began.
func tick(b *store.Brief) int64 {
	var n int64
	for _, s := range b.Stories {
		n = max(n, s.Began, s.Landed)
	}
	return n + 1
}

// landed puts a story worked on under the lowest story done in its list
// again once its drafts land, over all else worked on or finished there,
// so what finished last stands first, as Tim asked on 21 December 2026.
// It keeps that in the marks of the act that shows the drafts, so Z
// takes the place back with them. A story done keeps its place, and so
// does one not worked on now: one taken in and drafted by a run that
// never began, see Began.
func landed(b *store.Brief, s *store.Story, before, after *mark) {
	if !running(*s) {
		return
	}
	before.Landed = ptr(s.Landed)
	if s.Done {
		// Its work ends all the same.
		s.Landed = tick(b)
		after.Landed = ptr(s.Landed)
		return
	}
	before.At = ptr(place(b, s.ID))
	before.Into, after.Into = under(b, s)
	s.Landed = tick(b)
	after.At, after.Landed = ptr(place(b, s.ID)), ptr(s.Landed)
}

// under puts the story s under the lowest story done in its list, or on
// top of the list when none is, as Done, Research, Write and drafts
// landing put a story, in every list alike, as Tim asked on 21 December
// 2026: the stories done stand first, always, and what he did or what
// finished last right under them. Only the press moves a
// story: a drag after it stands. In the brief it moves in the brief's
// order, which the act's At marks. In Queued and Rejected it moves in
// the list's hand order, which it gives back as it was and as it is, for
// the act's Into.
func under(b *store.Brief, s *store.Story) (was, now *handMark) {
	g := Group(*s)
	if g != GroupBrief && g != GroupQueued && g != GroupLeftOut {
		return nil, nil
	}
	list := slices.DeleteFunc(orderOf(b, g), func(id string) bool { return id == s.ID })
	list = slices.Insert(list, stories.Under(b, list, stories.Done), s.ID)
	if g == GroupBrief {
		b.Order = list
		return nil, nil
	}
	was = &handMark{Group: g, Order: slices.Clone(b.Hand[g])}
	setHand(b, g, list)
	return was, &handMark{Group: g, Order: list}
}

// orderOf is a copy of the order an act places a story of the list g in.
// Queued keeps its whole order, see queued. Rejected keeps only the
// stories Tim moved or pressed there, over the rest in the judge's
// order. A story done that the app puts back there is among them, see
// arrived.
func orderOf(b *store.Brief, g string) []string {
	switch g {
	case GroupBrief:
		return slices.Clone(b.Order)
	case GroupQueued:
		return listIDs(queued(b, new(stories.Hacks)))
	}
	return slices.Clone(b.Hand[g])
}

// cloneHands is a copy of hands that changes to b leave as it is.
func cloneHands(hands map[string][]string) map[string][]string {
	out := make(map[string][]string, len(hands))
	for g, order := range hands {
		out[g] = slices.Clone(order)
	}
	return out
}
