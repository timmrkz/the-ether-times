package stories

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"io"
	"slices"
	"strconv"
	"sync"

	"ethertimes/internal/store"
)

// StoryCountMin and StoryCountMax are the settings of how many stories
// a brief aims for, which its checks read.
const (
	StoryCountMin = "story_count_min"
	StoryCountMax = "story_count_max"
)

// InBrief says a story is in the brief: Tim took it in, or the app did
// after a Collect, see ToTakeIn.
func InBrief(s store.Story) bool {
	return s.State == store.StateAccept || s.State == store.StateBrief
}

// Better orders two stories out of the brief, the better first: a hack
// put forward, see forward, then one in which something happened before
// one that only talks, then the one that touches more people, see
// reachScale, then the judge's higher score, then the one told by more
// items. items is every item of the brief by its ID. It is the
// order of Rejected on Today, and the best of a Collect's news is the
// first of it.
//
// A hack goes first since the judge gives two dozen stories of a day the
// same 4, and Tim said on 19 December 2026 that he could not tell which
// was the best, and that hacks are one of the most important things. Over
// his 8 briefs of 14 to 21 December, of the news the judge proposed, the
// first story was one he kept in the brief on 1 day and is on 3 with
// hacks first, and the first 8 held 14 of the 37 he kept and hold 19.
// How many sources told a story, how new it is and what kind of source
// it came from told his picks no better than chance. Neither did the
// model, measured on 23 December 2026 with Gemma 4 26B: not how sure it
// was of its score, and not when it thought about the stories of a day
// side by side and named the best, which would have cost a Collect 25 s.
func Better(items map[string]store.Item) func(a, b *store.Story) int {
	return new(Hacks).Better(items)
}

// Hacks remembers which stories are hacks put forward, see forward, from
// one Better to the next. Today is drawn at every act, and reading the
// words of two hacks for a chain again each time was about a third of
// drawing Tim's brief of 22 December 2026. The answer is kept with the print of
// what it was read from, so a story that gained an item or a fact is
// read again. The zero Hacks is ready, and one is safe to share. It
// keeps a few bytes for each story whose headline speaks of a hack.
type Hacks struct {
	mu   sync.Mutex
	seen map[string]hackSeen
}

// hackSeen is whether a story is put forward, by the print of its words.
type hackSeen struct {
	print   [32]byte
	forward bool
}

// Better is the order Better gives, asking h.
func (h *Hacks) Better(items map[string]store.Item) func(a, b *store.Story) int {
	hacks := map[string]bool{}
	hack := func(s *store.Story) int {
		if !Proposed(*s) {
			return 0
		}
		is, known := hacks[s.ID]
		if !known {
			is = h.forward(*s, items)
			hacks[s.ID] = is
		}
		return boolInt(is)
	}
	return func(a, b *store.Story) int {
		if first := cmp.Compare(hack(b), hack(a)); first != 0 {
			return first
		}
		return cmp.Or(cmp.Compare(eventful(*b), eventful(*a)), cmp.Compare(b.Reach, a.Reach), cmp.Compare(b.Score, a.Score), cmp.Compare(len(b.Told()), len(a.Told())))
	}
}

// eventful is how a story stands by whether something happened in it: 2
// for one of the day's stories in which something did, or of which the
// judge was not asked, like a dashboard's number, 1 for one that only
// talks, and 0 for a story scored lower, which is asked neither.
func eventful(s store.Story) int {
	switch {
	case s.Score < proposedScore:
		return 0
	case s.NoEvent:
		return 1
	}
	return 2
}

// forward is the function forward, reading the words of s only when they
// are not those it read before.
func (h *Hacks) forward(s store.Story, items map[string]store.Item) bool {
	if !Proposed(s) || !speaksOfHack(s, items) {
		return false
	}
	sum := hackPrint(s, items)
	h.mu.Lock()
	seen, ok := h.seen[s.ID]
	h.mu.Unlock()
	if ok && seen.print == sum {
		return seen.forward
	}
	is := forward(s, items)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seen == nil {
		h.seen = map[string]hackSeen{}
	}
	h.seen[s.ID] = hackSeen{sum, is}
	return is
}

// hackPrint is the print of all that headlineHack and namesChain read of
// s: the items it is told from, in their order, and what research found. Each text goes
// in after its length, so no two stories run together to one print.
func hackPrint(s store.Story, items map[string]store.Item) (sum [32]byte) {
	w := sha256.New()
	put := func(texts ...string) {
		for _, t := range texts {
			fmt.Fprintf(w, "%d:", len(t))
			_, _ = io.WriteString(w, t)
		}
	}
	for _, id := range s.Told() {
		it := items[id]
		put(string(it.Kind), it.Title, it.Text, strconv.FormatBool(it.Code))
	}
	if res := s.Found(); res != nil {
		put(ResearchFile(res))
		for _, f := range res.Facts {
			put(strconv.Itoa(f.ID), f.Words())
		}
		for _, q := range res.Questions {
			put(q.Text, q.State, fmt.Sprint(q.Answer))
		}
	}
	w.Sum(sum[:0])
	return sum
}

// forward says s is a hack the app puts before any other news: one the
// judge proposed, by its headline, see headlineHack, whose chain
// something names, see chainlessHack.
func forward(s store.Story, items map[string]store.Item) bool {
	return Proposed(s) && headlineHack(s, items) && namesChain(s, items)
}

// Items is every item of b by its ID.
func Items(b *store.Brief) map[string]store.Item {
	items := make(map[string]store.Item, len(b.Items))
	for _, it := range b.Items {
		items[it.ID] = it
	}
	return items
}

// Code says every item of s is a change to code, see store.Item.Code,
// by items, every item of the brief by its ID. Such a story is not
// judged until Tim takes it up, see takenUp, and stands under the news
// in Rejected: across six briefs he took none of them, and on 16
// December 2026 they were about half the stories the judge read.
func Code(s store.Story, items map[string]store.Item) bool {
	if len(s.Items) == 0 {
		return false
	}
	for _, id := range s.Items {
		if it, ok := items[id]; !ok || !it.Code {
			return false
		}
	}
	return true
}

// CodeIn is Code of s in b, for one story: it reads b's items once and
// builds no map of them.
func CodeIn(b *store.Brief, s store.Story) bool {
	if len(s.Items) == 0 {
		return false
	}
	want := make(map[string]bool, len(s.Items))
	for _, id := range s.Items {
		want[id] = true
	}
	found := 0
	for _, it := range b.Items {
		if want[it.ID] {
			if !it.Code {
				return false
			}
			found++
		}
	}
	return found == len(want)
}

// Order keeps the brief's order to the stories in the brief: what is in
// it stays where it is, what is in it no more goes, and what newly is
// goes under the lowest story done, or at the top, the better first, so
// a story Tim takes in is seen arriving, as a story moved into Queued or
// Rejected is, as he asked on 17 December 2026, and the stories he
// marked done stay on top of every list, as he asked on 21 December.
func Order(b *store.Brief) {
	byID := map[string]*store.Story{}
	for i := range b.Stories {
		byID[b.Stories[i].ID] = &b.Stories[i]
	}
	kept := []string{}
	placed := map[string]bool{}
	for _, id := range b.Order {
		if s := byID[id]; s != nil && InBrief(*s) && !placed[id] {
			kept = append(kept, id)
			placed[id] = true
		}
	}
	var fresh []*store.Story
	for i := range b.Stories {
		if s := &b.Stories[i]; InBrief(*s) && !placed[s.ID] {
			fresh = append(fresh, s)
		}
	}
	if len(fresh) > 1 {
		slices.SortStableFunc(fresh, Better(Items(b)))
	}
	b.Order = slices.Insert(kept, Under(b, kept, Done), idsOf(fresh)...)
}

// Done says Tim marked the story done.
func Done(s store.Story) bool { return s.Done }

// Under is the place in list, IDs of stories of b, under the lowest
// story that over says, or on top when none is. Whatever comes into a
// list goes there with Done for over, so the stories done stand first
// and only a drag or a key of Tim's puts one over them.
func Under(b *store.Brief, list []string, over func(store.Story) bool) int {
	at := 0
	for _, s := range b.Stories {
		if over(s) {
			at = max(at, slices.Index(list, s.ID)+1)
		}
	}
	return at
}

// Proposed says the judge thinks the story belongs in a brief: a score
// of 4 or 5, about Ethereum. With the simulations gone it stands in for
// what their votes picked or left open: taking in a story it does not
// propose is a pull in, and Find sources asks where a proposed story
// Tim has not acted on started.
func Proposed(s store.Story) bool { return s.Score >= proposedScore && !s.Elsewhere }

// proposedScore is the least score of a story the judge proposes, one of
// the day's stories, as scoreScale has it.
const proposedScore = 4

// ToTakeIn is the stories of b the app takes into the brief by itself
// after a Collect, the best first, as Tim chose on 19 December 2026:
// the brief starts with the day's best news, and Z takes each back. Of
// the stories in Rejected nobody acted on, see untouched, the judge
// proposed, see Proposed, with none of skip, they are the best by
// Better, as many as bring the brief up to least, Settings' fewest
// stories. A story of changes to code alone is never one, nor a data
// story or one the judge says can wait, which go to Queued by their own
// rules, see NumbersToQueue and WaitsToQueue, nor one whose news is
// past, store.Brief.Aged, since the brief is the day's news, nor a hack
// no source names the chain of, see chainlessHack, nor one whose items
// hold no words, see Wordless. The taking in itself is
// review.AutoQueue.
//
// queue is the hacks among the rest, for which the brief had no room, or
// that can wait and found Queued full, see forward: they go to Queued, so
// such a hack is put before Tim and not left in Rejected, as he asked on
// 19 December 2026.
func ToTakeIn(b *store.Brief, acted, skip map[string]bool, least int) (in, queue []string) {
	items := Items(b)
	room := least
	for _, s := range b.Stories {
		if InBrief(s) {
			room--
		}
	}
	old := b.Aged()
	var best []*store.Story
	for i := range b.Stories {
		s := &b.Stories[i]
		if s.State != "" || !untouched(b, s, acted) || !Proposed(*s) || skip[s.ID] || old[s.ID] || Code(*s, items) || DataStory(*s, items) || chainlessHack(*s, items) || Wordless(*s, items) {
			continue
		}
		if CanWait(*s) {
			if forward(*s, items) {
				queue = append(queue, s.ID)
			}
			continue
		}
		best = append(best, s)
	}
	slices.SortStableFunc(best, Better(items))
	room = min(len(best), max(0, room))
	for _, s := range best[room:] {
		if forward(*s, items) {
			queue = append(queue, s.ID)
		}
	}
	return idsOf(best[:room]), queue
}

// untouched says the judge judged s and nobody acted on it since: not
// about another chain, set aside or news of a recent brief told again,
// see store.Story.Again, not Tim's own, no act on it in b,
// and no item in acted, the items of stories Tim or the app acted on in
// the briefs before. The app only ever moves a story by itself that
// passes, see ToTakeIn, WaitsToQueue and NumbersToQueue.
func untouched(b *store.Brief, s *store.Story, acted map[string]bool) bool {
	return s.Judged != "" && !s.Elsewhere && !s.Aside && s.Again == nil && !s.Own() && !b.Touched(s.ID) &&
		!slices.ContainsFunc(s.Items, func(id string) bool { return acted[id] })
}

// CanWait says the judge's latest judgement of s says it can wait a
// day, see store.Wait.
func CanWait(s store.Story) bool {
	return s.Wait != nil && s.Wait.Would && s.Wait.Of == s.Judged && s.Judged != ""
}

// idsOf is the IDs of stories, in their order.
func idsOf(stories []*store.Story) []string {
	out := make([]string, 0, len(stories))
	for _, s := range stories {
		out = append(out, s.ID)
	}
	return out
}
