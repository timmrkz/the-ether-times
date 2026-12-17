package discover

import (
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// MaxLike is how many sites one search for sites like a source suggests
// at most. A search for where a story started takes only its earliest
// page.
const MaxLike = 3

// likeAsk is the wider search, as the user chose on 12 December 2026:
// the room a run has left of MaxOrigins after the stories goes to asking
// Exa for sites like the free sources that proved themselves, one search
// each, in the order they were added, but one the user paused on
// Searches. A
// source asked is noted like a story, and takes its turn again once
// store.ProbationBriefs briefs went out since, see again. Each asks for
// the pages of the last Pushed, so what it finds is still being written.
func (f *Finder) likeAsk(have []store.Source, titles map[int64][]string, looked map[string]time.Time, sent []time.Time, paused map[string]bool, now time.Time, room int) []asking {
	var out []asking
	for _, s := range have {
		if len(out) >= room {
			break
		}
		// A paid source, an X account or an Exa search, is where news is
		// retold, so sites like it are not what the wider search is for.
		// Only an active source has proved itself, by a story in a brief
		// or by the user adding it by hand: one on probation may be a news
		// wire, and sites like it were more wires, as the user's report of
		// 15 December 2026 showed. One whose stories were mostly weak is
		// retired, see store.Data.Age.
		if s.State != store.Active || f.Kinds[s.Kind].Paid != "" {
			continue
		}
		page, _, _ := strings.Cut(f.Kinds.Page(s), "?")
		if page == "" {
			continue
		}
		key := store.LikeKey(s.Kind, s.Address)
		if !again(looked, sent, key) || paused[key] {
			continue
		}
		title := f.Kinds.Title(s)
		a := asking{story: key, words: "Ethereum sources that publish first-hand news, like " + page, made: title, way: store.SearchLike,
			from: now.Add(-Pushed), to: now, why: likeWhy(title), many: MaxLike}
		// With a model, it asks with the opening of a page another maker
		// like the source would publish, written from what the source
		// published, since a search that describes a source finds lists
		// of sources.
		if t := titles[s.ID]; len(t) > 0 {
			opening := stories.LikeAsk(title, t)
			a.opening = &opening
		}
		out = append(out, a)
	}
	return out
}

// again says whether a search that is asked more than once, a wider
// search or one of the user's, is due: never asked, or asked before the
// last store.ProbationBriefs briefs went out. Every wait in the app counts
// in briefs, as the user asked on 12 December 2026, never in days.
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

// likeWhy is why a site found like a source the app reads is suggested.
func likeWhy(title string) string {
	return "Like " + title + ", which you read"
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

// titlesOf is the titles of the items each source gave in briefs, the
// newest first, at most a site's question's worth each, for the wider
// search, see stories.LikeAsk.
func titlesOf(briefs []store.Brief) map[int64][]string {
	type titled struct {
		source int64
		at     time.Time
		title  string
	}
	var all []titled
	for _, b := range briefs {
		for _, it := range b.Items {
			if strings.TrimSpace(it.Title) != "" {
				all = append(all, titled{it.Source, it.At, it.Title})
			}
		}
	}
	slices.SortStableFunc(all, func(a, b titled) int { return b.at.Compare(a.at) })
	out := map[int64][]string{}
	for _, t := range all {
		if have := out[t.source]; len(have) < likeTitles && !slices.Contains(have, t.title) {
			out[t.source] = append(have, t.title)
		}
	}
	return out
}

// likeTitles is how many titles of a source the wider search's opening
// is written from.
const likeTitles = 20
