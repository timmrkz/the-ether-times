package discover

import (
	"fmt"
	"strings"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// MaxGaps is how many of research's gaps one run asks Exa about at
// most, of its MaxOrigins, so a run still costs at most 12 searches.
const MaxGaps = 3

// NoPageFails is what Searches says of a gap the model read as one no
// page would answer, an opinion or a guess, which no search was paid for.
const NoPageFails = "No page would answer it"

// gapBefore is how far before a story's first item a gap's search
// looks: the answer to a question research could not find, a number
// over time or a maker's own page, may be older than the news.
const gapBefore = 365 * 24 * time.Hour

// gapKey is the key of the search for a page that answers question q of
// story, see store.Search.Key, the one spelling of it.
func gapKey(story string, q int) string { return fmt.Sprintf("gap %s %d", story, q) }

// A gap is a question research on a story asked and could not answer:
// no page had a lead to it, or the pages read for it gave nothing. Each
// is a source the app lacks, so it is searched for, as Tim asked on 21
// December 2026: research feeds the sources, and the sources research.
func gap(q store.Question) bool {
	return q.State == store.QuestionUnfound || q.State == store.QuestionDead
}

// gapAsk is the gaps of the kept stories that were never asked, the
// newest brief first, at most room, but those the user paused on
// Searches. Each asks Exa for the page that would answer it, its
// opening written by the model, see stories.GapAsk, and what it finds
// goes through the same checks as every find.
func gapAsk(ks []keptStory, looked map[string]time.Time, paused map[string]bool, now time.Time, room int) []asking {
	var out []asking
	for _, k := range ks {
		res := k.story.Found()
		if res == nil || k.first.ID == "" {
			continue
		}
		headline := headlineOf(k.story, k.first)
		for _, q := range res.Questions {
			if len(out) >= room {
				return out
			}
			key := gapKey(k.story.ID, q.ID)
			if _, ok := looked[originKey(key)]; ok || paused[key] || !gap(q) || strings.TrimSpace(q.Text) == "" {
				continue
			}
			ask := stories.GapAsk(q.Text, headline, res.Core)
			out = append(out, asking{story: key, brief: k.brief, words: q.Text, made: headline, way: store.SearchGap,
				from: k.first.At.Add(-gapBefore), to: now, out: k.out, many: 1,
				why: fmt.Sprintf("Answers “%s”, which research on “%s” could not", q.Text, headline), opening: &ask})
		}
	}
	return out
}

// gapMakers is the makers of the kept stories research left a gap on,
// by makerKey, so the field asks their homes before the biggest names:
// a maker's own blog or forum is where the answer most often is.
func gapMakers(ks []keptStory) map[string]bool {
	out := map[string]bool{}
	for _, k := range ks {
		res := k.story.Found()
		if res == nil || makerKey(res.Maker) == "" {
			continue
		}
		for _, q := range res.Questions {
			if gap(q) {
				out[makerKey(res.Maker)] = true
				break
			}
		}
	}
	return out
}
