package review

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// mergeMark is the story Gone put into the story the act names, when In
// says so, and taken out of it again when not, see Review.Merge. Undo
// needs the rest: the story that went as it was, the items it gave, and
// what the story that kept them was before, see unmerge.
type mergeMark struct {
	Gone string `json:"gone"`
	In   bool   `json:"in,omitempty"`
	// Story is the story that went as it was, at its index in the
	// brief's stories, Index. Its headline is left out, since an item
	// gave it, see stories.Head, and what research found, since that
	// quotes pages, so the log keeps no words of a post, see issues 111
	// and 467. Head is the item that gave it, which heads the story again
	// with Undo, "" when none did. What research found
	// goes to the story that kept the items when it had none, Took, and
	// back with Undo. Otherwise it is lost, and Research finds it again.
	Story *store.Story `json:"story,omitempty"`
	Head  string       `json:"head,omitempty"`
	Index int          `json:"index,omitempty"`
	// Items is the items the story that went gave the one that kept them.
	Items []string `json:"items,omitempty"`
	Took  bool     `json:"took,omitempty"`
	// State, Done, Began, Landed, Note, Apart, Merged, Score, Reach,
	// NoEvent, Judged, Parted and Again are the story that kept them,
	// before.
	State  string   `json:"state,omitempty"`
	Done   bool     `json:"done,omitempty"`
	Began  int64    `json:"began,omitempty"`
	Landed int64    `json:"landed,omitempty"`
	Note   string   `json:"note,omitempty"`
	Apart  []string `json:"apart,omitempty"`
	Merged []string `json:"merged,omitempty"`
	Score  int      `json:"score,omitempty"`
	Judged string   `json:"judged,omitempty"`

	Reach   int  `json:"reach,omitempty"`
	NoEvent bool `json:"no_event,omitempty"`

	Parted []string `json:"parted,omitempty"`

	Again *store.Again `json:"again,omitempty"`
	// Order and Hand are the brief's order and its lists' hand orders,
	// before.
	Order []string            `json:"order,omitempty"`
	Hand  map[string][]string `json:"hand,omitempty"`
}

// rank is how good a group of Today's list is for a story: the brief
// first, then Queued, then Rejected.
func rank(group string) int {
	switch group {
	case GroupBrief:
		return 0
	case GroupQueued:
		return 1
	}
	return 2
}

// Merge puts the story gone into the story keep, as a row of Today's
// list dropped on the sources of the story open on the pane does, which
// Tim asked for and chose on 15 December 2026, issue 117: the
// counterpart of Split, for what grouping did not join. keep takes
// gone's items and its note, and what research found on gone when it
// has none of its own. It keeps its own headline, drafts and main item,
// and stands in the better list of the two, the brief before Queued
// before Rejected, where gone stood when that was better. gone leaves
// the brief. The two are never kept apart again, and keep stays apart
// from what either was split from. The judge reads keep again, since its
// items changed. Undo gives gone back as it was, Redo merges it again. A
// story of Tim's own has no items to merge. On the newest brief after it
// went out, two stories it did not send still merge, as Tim asked on 15
// December 2026, since the next brief starts with what is queued, see
// store.UpdateUnsent. A story it sent is refused with store.ErrOut.
func (r *Review) Merge(brief, keep, gone string) error {
	if keep == gone {
		return errors.New("a story cannot be merged into itself")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := r.Store.Brief(brief)
	if err != nil {
		return err
	}
	k, err := story(&b, keep)
	if err != nil {
		return err
	}
	g, err := story(&b, gone)
	if err != nil {
		return err
	}
	if k.Own() || g.Own() {
		return errors.New("a story of your own has no sources to merge")
	}
	if k.State == store.StateRemoved || g.State == store.StateRemoved {
		return fmt.Errorf("%s: %w", gone, ErrNoStory)
	}
	if b.Out() && (!Unsent(&b, *k) || !Unsent(&b, *g)) {
		return store.ErrOut
	}
	// A note or a wording typed and not logged yet goes into the log
	// first, while both stories are there for it, so the merge is the
	// last line and Undo takes back the merge.
	prop := proposalOf(&b, k)
	for _, s := range []*store.Story{k, g} {
		if err := r.noteDone(brief, *s, proposalOf(&b, s)); err != nil {
			return err
		}
		if err := r.typed(brief, s.ID, proposalOf(&b, s)); err != nil {
			return err
		}
	}
	var before mark
	err = r.Store.UpdateUnsent(brief, func(b *store.Brief) error {
		k, err := story(b, keep)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == gone })
		if i < 0 {
			return fmt.Errorf("%s: %w", gone, ErrNoStory)
		}
		was := b.Stories[i]
		was.Items = slices.Clone(was.Items)
		head := headedBy(b, was)
		was.Headline, was.Research = "", nil
		var gave []string
		for _, id := range was.Items {
			if !slices.Contains(k.Items, id) {
				gave = append(gave, id)
			}
		}
		before = mark{Merge: &mergeMark{
			Gone: gone, Story: &was, Head: head, Index: i, Items: gave, Took: k.Research == nil && b.Stories[i].Research != nil,
			State: k.State, Done: k.Done, Began: k.Began, Landed: k.Landed, Note: k.Note, Apart: slices.Clone(k.Apart), Merged: slices.Clone(k.Merged), Score: k.Score, Reach: k.Reach, NoEvent: k.NoEvent, Judged: k.Judged, Parted: slices.Clone(k.Parted), Again: k.Again,
			Order: slices.Clone(b.Order), Hand: cloneHands(b.Hand),
		}}
		return merge(b, keep, gone)
	})
	if err != nil {
		return err
	}
	after := mark{Merge: &mergeMark{Gone: gone, In: true}}
	return r.log(store.Decision{Act: store.ActMerge, Brief: brief, Story: keep}, prop, before, after)
}

// merge puts the story gone into the story keep of b, see Review.Merge.
func merge(b *store.Brief, keep, gone string) error {
	k, err := story(b, keep)
	if err != nil {
		return err
	}
	g, err := story(b, gone)
	if err != nil {
		return err
	}
	// An item that told other news than gone tells other news here too.
	// One keep has already stays what it was here.
	told := g.Told()
	for _, id := range g.Items {
		if slices.Contains(k.Items, id) {
			continue
		}
		k.Items, k.Came = append(k.Items, id), append(k.Came, id)
		if !slices.Contains(told, id) {
			k.Beside = append(k.Beside, id)
		}
	}
	k.Parted = slices.DeleteFunc(append(k.Parted, g.Parted...), func(id string) bool { return id == keep || id == gone })
	k.Note = bothNotes(k.Note, g.Note)
	if k.Research == nil {
		k.Research = g.Research
	}
	// News of its own in either is news of its own in both.
	if g.Again == nil {
		k.Again = nil
	}
	for _, id := range g.Apart {
		if !slices.Contains(k.Apart, id) {
			k.Apart = append(k.Apart, id)
		}
	}
	k.Apart = slices.DeleteFunc(k.Apart, func(id string) bool { return id == keep || id == gone })
	// The mark the brief keeps of the merge, so grouping counts keep as
	// touched however the log was read, see store.Brief.Touched.
	// What gone took in before goes with it, so a story is found under
	// every ID it had, see store.Brief.WentAsCopied.
	for _, id := range append([]string{gone}, g.Merged...) {
		if !slices.Contains(k.Merged, id) {
			k.Merged = append(k.Merged, id)
		}
	}
	from, to := Group(*k), Group(*g)
	// placed says keep stands among the stories done of its list once
	// merged: it did already, or takes the place there of gone, done.
	placed := k.Done
	if rank(to) < rank(from) {
		placed = g.Done
	}
	// keep takes the place gone had, in the brief's order or in its
	// list's hand order, when gone's list is the better one.
	if rank(to) < rank(from) {
		k.State = g.State
		if at := slices.Index(b.Order, gone); at >= 0 {
			b.Order[at] = keep
		}
		if list := b.Hand[to]; slices.Contains(list, gone) {
			list[slices.Index(list, gone)] = keep
		}
		if slices.Contains(b.Hand[from], keep) {
			setHand(b, from, slices.DeleteFunc(slices.Clone(b.Hand[from]), func(id string) bool { return id == keep }))
		}
	}
	// Done is Tim's own mark, so the story is done when either was, and
	// its work began and landed when the later of the two did.
	k.Done = k.Done || g.Done
	k.Began, k.Landed = max(k.Began, g.Began), max(k.Landed, g.Landed)
	for grp, list := range b.Hand {
		if slices.Contains(list, gone) {
			setHand(b, grp, slices.DeleteFunc(slices.Clone(list), func(id string) bool { return id == gone }))
		}
	}
	b.Stories = slices.DeleteFunc(b.Stories, func(s store.Story) bool { return s.ID == gone })
	b.Order = slices.DeleteFunc(b.Order, func(id string) bool { return id == gone })
	stories.Order(b)
	// A story done by the merge, or that came done to the place of one
	// that was not, goes with the stories done, which stand on top.
	if k, err = story(b, keep); err == nil && k.Done && !placed {
		under(b, k)
	}
	return nil
}

// headedBy is the item of s whose title heads it, "" for none.
func headedBy(b *store.Brief, s store.Story) string {
	for _, it := range b.Items {
		if slices.Contains(s.Items, it.ID) && stories.Headline(it) == s.Headline {
			return it.ID
		}
	}
	return ""
}

// bothNotes is the note of a story that noted note and took in one that
// noted more: both, or note alone when it says more already.
func bothNotes(note, more string) string {
	if more = strings.TrimSpace(more); more == "" || strings.Contains(note, more) {
		return note
	}
	return strings.TrimSpace(strings.TrimSpace(note) + "\n\n" + more)
}

// unmerge takes the story of m back out of the story keep of b, as it
// was, see Review.Merge. Items grouping put into keep since stay there.
// Undo takes back the acts after the merge first, so keep's main item is
// none of the merged story's.
func unmerge(b *store.Brief, keep string, m mergeMark) error {
	if m.Story == nil {
		return errors.New("the merge keeps no story to give back")
	}
	if _, err := story(b, m.Gone); err == nil {
		return fmt.Errorf("%s is in the brief already", m.Gone)
	}
	k, err := story(b, keep)
	if err != nil {
		return err
	}
	given := func(id string) bool { return slices.Contains(m.Items, id) }
	k.Items, k.Beside, k.Came = slices.DeleteFunc(k.Items, given), slices.DeleteFunc(k.Beside, given), slices.DeleteFunc(k.Came, given)
	k.State, k.Done, k.Began, k.Landed, k.Note, k.Apart, k.Merged, k.Score, k.Judged = m.State, m.Done || m.State == store.StateAccept, m.Began, m.Landed, m.Note, slices.Clone(m.Apart), slices.Clone(m.Merged), m.Score, m.Judged
	k.Again, k.Reach, k.NoEvent, k.Parted = m.Again, m.Reach, m.NoEvent, slices.Clone(m.Parted)
	g := *m.Story
	g.Items = slices.Clone(g.Items)
	if m.Took {
		g.Research, k.Research = k.Research, nil
	}
	if at := slices.IndexFunc(b.Items, func(it store.Item) bool { return it.ID == m.Head }); at >= 0 {
		g.Headline = stories.Headline(b.Items[at])
	}
	if g.Headline == "" && len(g.Items) > 0 {
		g.Headline = headOf(b, g)
	}
	onlyIn(b, g.ID, keep, g.Items...)
	b.Stories = slices.Insert(b.Stories, min(max(m.Index, 0), len(b.Stories)), g)
	b.Order = slices.Clone(m.Order)
	b.Hand = nil
	for grp, list := range maps.All(m.Hand) {
		setHand(b, grp, list)
	}
	stories.Order(b)
	return nil
}
