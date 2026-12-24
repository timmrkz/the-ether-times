package discover

import (
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// MaxLike is how many sites one search for sites like the makers of a
// story suggests at most. A search for where a story started takes only
// its earliest page.
const MaxLike = 3

// yield is what a source gave the briefs the runs read: how many stories
// the user took in have an item of it.
type yield map[int64]int

// yieldOf is the yield of every source, by the stories of ks the user
// took in, see tookIn. A story with two items of one source counts once
// for it.
func yieldOf(ks []keptStory) yield {
	out := yield{}
	for _, k := range ks {
		if !tookIn(k) {
			continue
		}
		once := map[int64]bool{}
		for _, id := range k.story.Told() {
			if it, ok := k.items[id]; ok && !once[it.Source] {
				once[it.Source] = true
				out[it.Source]++
			}
		}
	}
	return out
}

// tookIn says the user took the story in: a brief that went out ran it,
// or they marked it done in one that did not. A story only in the brief of
// today may be there because the app put it there after a Collect, which
// says nothing of them.
func tookIn(k keptStory) bool {
	return k.chosen && (k.out || k.story.State == store.StateAccept)
}

// worth is what a search was worth by the sources it found: how many
// stories the user took in from them, and whether one is still on trial.
type worth struct {
	stories int
	trial   bool
}

// worths is what each search was worth, by its key, see firstHand. A
// search is as good as the stories it brought the user, not as what it
// found or they added, as they asked on 19 December 2026: their searches
// should improve by themselves.
func worths(have []store.Source, y yield) map[string]worth {
	out := map[string]worth{}
	for _, s := range have {
		if !firstHand(s) {
			continue
		}
		w := out[s.Search]
		w.stories += y[s.ID]
		w.trial = w.trial || s.State == store.Suggested || s.State == store.Probation
		out[s.Search] = w
	}
	return out
}

// firstHand says a search found s and it tells news of its own. A wire
// retells what others made, so it is in many a story that would have been
// in the brief without it: of the 21 stories the sources found by
// searches had an item of on 22 December 2026, two wires gave all.
func firstHand(s store.Source) bool {
	return s.Search != "" && s.State != store.Wire
}

// weak says the wider search of key had its time and brought the user no
// story: asked before the last store.ProbationBriefs briefs went out, and
// no source it found is still on trial, suggested or on probation, which
// may start long after the search was asked. One a build before 23
// December 2026 wrote for a source, see bySource, had its time already.
func weak(key string, looked map[string]time.Time, sent []time.Time, score map[string]worth) bool {
	if w := score[key]; w.trial || w.stories > 0 {
		return false
	}
	_, asked := looked[originKey(key)]
	return bySource(key) || (asked && again(looked, sent, key))
}

// bySource says key is a wider search's for sites like a source, "like ",
// the source's kind, a zero byte and its address, where one written from
// a story has the story's id.
func bySource(key string) bool {
	return strings.HasPrefix(key, "like ") && strings.Contains(key, "\x00")
}

// strongAsk is the wider searches that brought the user stories, asked
// again in the words Exa was asked, the best first, those due, see again,
// and not paused, at most room. Each asks for the pages of the last
// Pushed, so it finds what was not there the last time.
func strongAsk(searches []store.Search, said map[string]store.Search, looked map[string]time.Time, sent []time.Time, score map[string]worth, now time.Time, room int) []asking {
	var strong []store.Search
	for _, s := range searches {
		if s.Way == store.SearchLike && !s.Paused && s.Opening != "" && score[s.Key].stories > 0 && again(looked, sent, s.Key) {
			strong = append(strong, s)
		}
	}
	slices.SortStableFunc(strong, func(a, b store.Search) int { return score[b.Key].stories - score[a.Key].stories })
	var out []asking
	for _, s := range strong[:min(len(strong), max(room, 0))] {
		made := said[s.Key].From
		out = append(out, asking{story: s.Key, words: s.Opening, made: made, way: store.SearchLike,
			from: now.Add(-Pushed), to: now, why: likeWhy(made), many: MaxLike})
	}
	return out
}

// likeAsk is the wider search: the room a run has left of MaxOrigins goes
// to asking Exa for the makers of such news as the stories the user took
// in, one search a story, once. It asks with the opening of the page
// whoever made that news would write, see stories.OpeningAsk, so Exa gives
// the maker's own site and those of others who publish alike, and the
// searches follow what they pick by themselves.
//
// The model was asked to think of another maker, too. Of five stories the
// user took in Gemma 4 26B then named the likes of a news site and wrote
// what could be anybody's advert, where the maker's own page came out with
// its names and numbers.
//
// A story a found source gave first hand comes first, so a search that worked leads
// to the next one, then the newest brief's. Before 23 December 2026 there
// was one search for each source the app reads, in the order they were
// added, whether it ever gave them a story or not: 43 of them had brought
// them no story yet, see
// docs/decisions/2026-12-23-searches-that-learn-from-the-brief.md.
//
// A story told from a dashboard's numbers names nobody who made news, so
// it has no search. One whose own search has its opening, in searches, is
// asked with that, so the model writes it once.
func likeAsk(ks []keptStory, have []store.Source, searches []store.Search, looked map[string]time.Time, paused map[string]bool, now time.Time, room int) []asking {
	found := map[int64]bool{}
	for _, s := range have {
		found[s.ID] = firstHand(s)
	}
	var from, rest []*keptStory
	for i := range ks {
		k := &ks[i]
		key := store.LikeKey(k.story.ID)
		if _, asked := looked[originKey(key)]; asked || paused[key] || !tookIn(*k) || k.first.ID == "" || stories.DataStory(*k.story, k.items) {
			continue
		}
		if slices.ContainsFunc(k.story.Told(), func(id string) bool { return found[k.items[id].Source] }) {
			from = append(from, k)
		} else {
			rest = append(rest, k)
		}
	}
	// Only those there is room for are written out: a month holds a
	// hundred stories.
	due := append(from, rest...)
	written := map[string]string{}
	for _, s := range searches {
		written[s.Key] = s.Opening
	}
	var out []asking
	for _, k := range due[:min(len(due), max(room, 0))] {
		headline := headlineOf(k.story, k.first)
		a := asking{story: store.LikeKey(k.story.ID), brief: k.brief, words: written[k.story.ID], made: headline, way: store.SearchLike,
			from: now.Add(-Pushed), to: now, out: k.out, why: likeWhy(headline), many: MaxLike}
		if a.words == "" {
			opening := stories.OpeningAsk(*k.story, k.items)
			a.words, a.opening = wordsOf(k.story, k.first), &opening
		}
		out = append(out, a)
	}
	return out
}

// likesSaid is the headline of the story each wider search was written
// from, by its key, since the store keeps no words of a story, see
// store.Search.
func likesSaid(ks []keptStory) map[string]store.Search {
	out := map[string]store.Search{}
	for _, k := range ks {
		if k.first.ID != "" {
			out[store.LikeKey(k.story.ID)] = store.Search{Words: wordsOf(k.story, k.first), From: headlineOf(k.story, k.first)}
		}
	}
	return out
}

// again says whether a search that is asked more than once is due: never
// asked, or asked before the last store.ProbationBriefs briefs went out.
// Every wait in the app counts in briefs, as the user asked on 12 December 2026, never in days.
func again(looked map[string]time.Time, sent []time.Time, key string) bool {
	return waited(looked, sent, originKey(key))
}

// waited says whether what looked notes under key is due again: never
// noted, or noted before the last store.ProbationBriefs briefs of sent
// went out. A search asked more than once and a site asked whether it is
// a source both wait this way, see again and kinds.dueSite.
func waited(looked map[string]time.Time, sent []time.Time, key string) bool {
	at, ok := looked[key]
	return !ok || store.SentSince(sent, at) >= store.ProbationBriefs
}

// yoursAsk is the searches the user added on Searches, in the order they
// were added, those not paused and due, see again, at most room. Each
// asks for the pages of the last Pushed.
func yoursAsk(searches []store.Search, looked map[string]time.Time, sent []time.Time, now time.Time, room int) []asking {
	var out []asking
	for _, s := range searches {
		if len(out) >= room {
			break
		}
		if s.Way != store.SearchYours || s.Paused || s.Removed {
			continue
		}
		if !again(looked, sent, s.Key) {
			continue
		}
		out = append(out, asking{story: s.Key, words: s.Words, way: store.SearchYours,
			from: now.Add(-Pushed), to: now, why: yoursWhy(s.Words), many: MaxLike})
	}
	return out
}

// yoursWhy is why a site a search of the user's found is suggested.
func yoursWhy(words string) string {
	return "Found by your search “" + words + "”"
}

// likeWhy is why a site a wider search found is suggested. The story it
// was written from is gone from the briefs a run reads after a month, and
// a search that still brings stories outlives it.
func likeWhy(headline string) string {
	if headline == "" {
		return "Like a story you took in"
	}
	return "Like “" + headline + "”, which you took in"
}

// pages is the pages of an answer a search takes: the first many, each
// of a site of its own, at least one.
func pages[T any](got []T, many int, site func(T) string) []T {
	var out []T
	var seen []string
	for _, g := range got {
		if len(out) == max(many, 1) {
			break
		}
		s := site(g)
		if slices.Contains(seen, s) {
			continue
		}
		seen = append(seen, s)
		out = append(out, g)
	}
	return out
}
