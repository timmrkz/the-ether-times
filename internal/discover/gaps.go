package discover

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// MaxGaps is how many of research's gaps one run asks Exa about at
// most, of its MaxOrigins, so a run still costs at most 12 searches.
const MaxGaps = 3

// gapBefore is how far before a story's first item a gap's search
// looks: the answer to a question research could not find, a number
// over time or a maker's own page, may be older than the news.
const gapBefore = 365 * 24 * time.Hour

// gapKey is the key of the search for a page that answers question q of
// story, see store.Search.Key, the one spelling of it: by its words, so
// research set aside and run again, which numbers its questions anew,
// never passes for one asked.
func gapKey(story string, q store.Question) string {
	h := fnv.New32a()
	h.Write([]byte(strings.TrimSpace(q.Text)))
	return fmt.Sprintf("gap %s %08x", story, h.Sum32())
}

// A gap is a question the story raised that research asked and could
// not answer: no page had a lead to it, or the pages read for it gave
// nothing. Each is a source the app lacks, so it is searched for, as Tim
// asked on 21 December 2026: research feeds the sources, and the sources
// research. The questions of Settings, like "Compared to what?", ask for
// context any page may give, and those of Tim's note stay on his Mac.
func gap(q store.Question) bool {
	return unanswered(q) && strings.TrimSpace(q.Text) != "" && q.State != store.QuestionOpen
}

// unanswered says the story raised q and its answer is still wanted: a
// gap, or one a later run opened again and ended before it was answered.
func unanswered(q store.Question) bool {
	return q.Own && !q.Note && q.State != store.QuestionAnswered && q.State != store.QuestionAside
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
			key := gapKey(k.story.ID, q)
			if _, ok := looked[originKey(key)]; ok || paused[key] || !gap(q) {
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

// gapPages is how many of the pages a gap's search found its story's
// research may read: the two it reads for a question, and one more for a
// page that cannot be read.
const gapPages = 3

// gapLinks is the pages of got research reads for a gap, the closest to
// its question first, each of a site of its own.
func gapLinks(got []sources.Origin) []string {
	var out []string
	for _, o := range pages(got, gapPages, func(o sources.Origin) string { return siteOf(o.Link) }) {
		out = append(out, o.Link)
	}
	return out
}

// FoundBySearch is why a lead a gap's search gave is on the frontier.
const FoundBySearch = "found by the search for what research could not answer"

// Leads is the pages the searches of story's gaps found, each a lead for
// the question it was searched for, which the story's next research reads
// first of all it has for that question, see research.Run.Leads. So what
// research could not answer comes back to it, as Tim asked on 21
// December 2026. A page read already is no lead, which research knows.
func Leads(d *store.Data, story store.Story) []store.Lead {
	res := story.Found()
	if res == nil {
		return nil
	}
	var out []store.Lead
	for _, q := range res.Questions {
		if !unanswered(q) {
			continue
		}
		s := d.Search(gapKey(story.ID, q))
		if s == nil {
			continue
		}
		for _, link := range s.Links {
			out = append(out, store.Lead{Link: link, Why: FoundBySearch, Step: 1, For: []int{q.ID}})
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

// gapsSaid is the words and the headline of every question the kept
// stories raised, by the key its search as a gap has, since the store
// keeps neither, see store.Search: the brief is their one home. One
// research answered since keeps its words, and its data is no longer
// wanted.
func gapsSaid(ks []keptStory) map[string]store.Search {
	out := map[string]store.Search{}
	for _, k := range ks {
		res := k.story.Found()
		if res == nil || k.first.ID == "" {
			continue
		}
		for _, q := range res.Questions {
			if q.Own && !q.Note {
				out[gapKey(k.story.ID, q)] = store.Search{Words: q.Text, From: headlineOf(k.story, k.first), Data: unanswered(q)}
			}
		}
	}
	return out
}
