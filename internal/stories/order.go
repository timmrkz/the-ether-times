package stories

import (
	"cmp"
	"slices"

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

// Better orders two stories out of the brief, the better first: the
// judge's higher score, then the one with more items. It is the order
// of Rejected on Today.
func Better(a, b *store.Story) int {
	return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(len(b.Items), len(a.Items)))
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
	slices.SortStableFunc(fresh, Better)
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
func Proposed(s store.Story) bool { return s.Score >= 4 && !s.Elsewhere }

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
// no source names the chain of, see chainlessHack. The taking
// in itself is review.AutoQueue.
func ToTakeIn(b *store.Brief, acted, skip map[string]bool, least int) []string {
	items := make(map[string]store.Item, len(b.Items))
	for _, it := range b.Items {
		items[it.ID] = it
	}
	in := 0
	for _, s := range b.Stories {
		if InBrief(s) {
			in++
		}
	}
	if in >= least {
		return nil
	}
	old := b.Aged()
	var best []*store.Story
	for i := range b.Stories {
		s := &b.Stories[i]
		if s.State != "" || !untouched(b, s, acted) || !Proposed(*s) || skip[s.ID] || old[s.ID] || Code(*s, items) || DataStory(*s, items) || CanWait(*s) || chainlessHack(*s, items) {
			continue
		}
		best = append(best, s)
	}
	slices.SortStableFunc(best, Better)
	return idsOf(best[:min(len(best), least-in)])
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
