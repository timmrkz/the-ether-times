package stories

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"ethertimes/internal/store"
)

// A data story, a story told from a dashboard's numbers alone, its
// items all findings, is scored by how strongly they stand out,
// Item.Stands, which the reader that found them worked out from their
// history, and is never asked of the language model, as Tim chose on 16
// December 2026: a number's history says more of it than the model's
// read of a chart, in microseconds rather than a second a story. See
// docs/decisions/2026-12-16-numbers-scored-by-their-history.md.

// standsFor are the least Stands of each score a data story gets, the
// highest first: a move seen once in a hundred weeks, a doubling seen
// once in ten, or a new leader is one of the day's stories, a newcomer
// to a top ten or a move seen once in twenty weeks that breaks out of
// its month is worth a line, and a large move a series often makes is
// news that changes little, as scoreScale has a 2. No number alone is
// the story of the day.
var standsFor = []struct {
	stands float64
	score  int
}{{2, 4}, {1.2, 3}, {0.5, 2}}

// quietMost is the most a quiet finding stands out by, see
// store.Item.Quiet: a score of 2, under what the app queues by itself.
const quietMost = 0.5

// saysLess is a title of a finding of less going on, for the findings a build
// before Item.Quiet kept, and saysEither one of a number of which less is no
// worse news, see kind.either in internal/sources/data. A finding is offered
// for store.FreshDays, so both can go once those are over.
var (
	saysLess   = regexp.MustCompile(` down [0-9.,]+ %| falls back under | at its lowest in a year| at a record low | shrinks `)
	saysEither = regexp.MustCompile(`^ETH (waiting to exit staking|supply) `)
)

// less says the finding it is of less going on, or of an older version of
// an app.
func less(it store.Item) bool {
	return it.Quiet || saysLess.MatchString(it.Title) && !saysEither.MatchString(it.Title)
}

// stands is how strongly the finding it stands out as a story.
func stands(it store.Item) float64 {
	if less(it) {
		return min(it.Stands, quietMost)
	}
	return it.Stands
}

// numberScore is the score of a data story whose findings stand out by most.
func numberScore(most float64) int {
	for _, f := range standsFor {
		if most >= f.stands {
			return f.score
		}
	}
	return 1
}

// numberSection is the section of a data story whose findings an older
// build wrote, which name none.
const numberSection = "defi"

// DataStory says every item of s is a finding.
func DataStory(s store.Story, items map[string]store.Item) bool {
	return len(s.Told()) > 0 && !slices.ContainsFunc(s.Told(), func(id string) bool { return items[id].Kind != "finding" })
}

// Finding is the finding s is told from: the newest of the place its
// headline names, as Tim sees it on Today, or else the newest of all.
// Zero for a story with none. One story may hold findings of two places
// on one board, Weighted Pool AMM's rise of 235 % and Hook-based AMM's
// fall of 53 %, all of one day, report of 18 December 2026, and its
// headline says which it tells. A tie keeps the one the headline names.
func Finding(s store.Story, items map[string]store.Item) store.Item {
	return newestOf(s, items, namedFinding(s, items))
}

// newestOf is the newest finding of s of the place of named, or of any
// place when named is zero, and named on a tie.
func newestOf(s store.Story, items map[string]store.Item, named store.Item) store.Item {
	var newest store.Item
	for _, id := range s.Told() {
		it, ok := items[id]
		if !ok || it.Kind != "finding" || named.ID != "" && it.Place != named.Place {
			continue
		}
		if newest.ID == "" || it.At.After(newest.At) || it.ID == named.ID && !it.At.Before(newest.At) {
			newest = it
		}
	}
	return newest
}

// namedFinding is the first finding of s whose title is its headline,
// zero when the headline names none.
func namedFinding(s store.Story, items map[string]store.Item) store.Item {
	for _, id := range s.Told() {
		if it, ok := items[id]; ok && it.Kind == "finding" && strings.TrimSpace(it.Title) != "" && Headline(it) == s.Headline {
			return it
		}
	}
	return store.Item{}
}

// followFinding heads s with the newest finding of the place its
// headline names, once a newer one is in it. A headline was set once,
// from the item that opened the story, so Goliath AMM's row said 3rd
// from the finding of 17 December when the one of 18 December in the
// same story said 4th, issue 287. A headline that names no finding stays
// as it is.
func followFinding(s *store.Story, items map[string]store.Item) {
	named := namedFinding(*s, items)
	if named.ID == "" {
		return
	}
	if f := newestOf(*s, items, named); f.ID != named.ID {
		s.Headline = Headline(f)
	}
}

// Head is the headline the items of s give it, as grouping heads a
// story: its first item's, see Headline, or when that is a finding, the
// newest finding of its place in s, see followFinding. Split and merge
// read it to tell a headline the items gave from one given since.
func Head(s store.Story, items map[string]store.Item) string {
	if len(s.Told()) == 0 {
		return ""
	}
	first, ok := items[s.Told()[0]]
	if !ok {
		return ""
	}
	if first.Kind == "finding" {
		return Headline(newestOf(s, items, first))
	}
	return Headline(first)
}

// ItemsOf is the items of b that s holds, by ID.
func ItemsOf(b *store.Brief, s store.Story) map[string]store.Item {
	items := make(map[string]store.Item, len(s.Items))
	for _, it := range b.Items {
		if slices.Contains(s.Items, it.ID) {
			items[it.ID] = it
		}
	}
	return items
}

// dataScore is the section and score of a data story: the score of the
// finding that stands out most, and the newest one's section.
func dataScore(s store.Story, items map[string]store.Item) (string, int) {
	most := 0.0
	var newest store.Item
	for _, id := range s.Told() {
		it := items[id]
		most = max(most, stands(it))
		if newest.ID == "" || it.At.After(newest.At) {
			newest = it
		}
	}
	section := numberSection
	if SectionName(newest.Section) != "" {
		section = newest.Section
	}
	return section, numberScore(most)
}

// ranBefore says a finding of the data story s is of a place a brief
// held in the last store.Carried briefs, ran, sent or not, see
// store.RanPlaces: a new number of what was reported already. It is scored 1, the least, so it
// stands at the foot of the data stories and is never queued by itself.
// Aligned ran on 16 December 2026, and its new week came the next day
// as a story of its own, report of 18 December 2026.
func ranBefore(s store.Story, items map[string]store.Item, ran map[string]bool) bool {
	return slices.ContainsFunc(s.Told(), func(id string) bool { return ran[items[id].Place] })
}

// byNumbers scores each data story of todo, writes it as the judge's
// score would be written, and gives back the stories left for the judge.
// One of a place that ran lately is scored the least, see ranBefore.
func (e *Editor) byNumbers(ctx context.Context, id string, todo []store.Story, items map[string]store.Item, brief string, r *Result) ([]store.Story, error) {
	type scored struct {
		section string
		score   int
		fp      string
	}
	found := map[string]scored{}
	rest := todo[:0:0]
	var ran map[string]bool
	for _, s := range todo {
		if !DataStory(s, items) {
			rest = append(rest, s)
			continue
		}
		if ran == nil {
			var err error
			if ran, err = e.Store.RanPlaces(id, store.Carried); err != nil {
				return rest, err
			}
		}
		section, score := dataScore(s, items)
		if ranBefore(s, items, ran) {
			score = 1
		}
		found[s.ID] = scored{section, score, Judged(s, brief)}
	}
	if len(found) == 0 {
		return rest, nil
	}
	return rest, e.update(ctx, id, func(b *store.Brief) error {
		for k := range b.Stories {
			st := &b.Stories[k]
			f, ok := found[st.ID]
			// A story Tim split or merged since it was read is scored
			// by the next run, as the judge leaves it.
			if !ok || Judged(*st, brief) != f.fp {
				continue
			}
			st.Section, st.Score, st.Elsewhere, st.Unlisted, st.Share, st.Judged = f.section, f.score, false, false, nil, f.fp
			st.Reach, st.NoEvent, st.Beside = 0, false, nil
			r.Numbered++
		}
		return nil
	})
}

// The data story the app queues by itself, as Tim chose on 16 December
// 2026: a week's number that stands out is news for the whole week, so
// after each Collect the one that stands out most goes into Queued,
// where it waits for a day with room. queueScore is the least score of
// one, and queuedMost how many data stories wait in Queued at most, so
// a queue Tim does not use stops filling. The stories that can wait
// the app queues count apart, see WaitsToQueue, up to as many, all at
// once. The
// queueing itself is review.AutoQueue. See
// docs/decisions/2026-12-16-data-stories-queued-by-themselves.md.
const (
	queueScore = store.WorthALine
	queuedMost = 5
)

// NumbersToQueue is the data story of b that the app queues by itself
// after a Collect, "" for none: of those scored queueScore or more that
// nobody acted on in b, with no finding in acted, the findings of
// stories Tim or the app acted on before, and about nothing a data story
// in Queued is about, store.PlaceAbout, the one whose finding stands out
// most, a quiet one never, see store.Item.Quiet, and whose numbers are not store.FreshDays old, store.Brief.Aged.
// None while queuedMost of the stories the app queued, byApp,
// wait in Queued already: the ones Tim queued himself do not count.
func NumbersToQueue(b *store.Brief, acted, byApp map[string]bool) string {
	items := make(map[string]store.Item, len(b.Items))
	for _, it := range b.Items {
		items[it.ID] = it
	}
	queued, about := 0, map[string]bool{}
	for _, s := range b.Stories {
		if s.State == store.StateQueued && DataStory(s, items) {
			if byApp[s.ID] {
				queued++
			}
			for _, id := range s.Told() {
				about[store.PlaceAbout(items[id].Place)] = true
			}
		}
	}
	if queued >= queuedMost {
		return ""
	}
	old := b.Aged()
	best, most := "", 0.0
	for i := range b.Stories {
		s := &b.Stories[i]
		if s.Score < queueScore || !untouched(b, s, acted) || !DataStory(*s, items) || old[s.ID] {
			continue
		}
		out, skip := 0.0, false
		for _, id := range s.Told() {
			out = max(out, stands(items[id]))
			skip = skip || about[store.PlaceAbout(items[id].Place)]
		}
		// A story scored by an older build may be quiet with a high score.
		if !skip && numberScore(out) >= queueScore && (best == "" || out > most || out == most && s.ID < best) {
			best, most = s.ID, out
		}
	}
	return best
}
