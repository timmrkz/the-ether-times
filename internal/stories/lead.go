package stories

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// Grouping errs toward too much, so a story of many items often tells
// several events. It was named after its oldest item, and the judge and
// the drafts read its eight oldest, so the largest event in it was lost:
// on 18 December 2026 the developers' cut of Hegotá's proposals was items
// 108 and 110 of 120 in a story headed by Circle's deadline for USDC.
// Tim said on 23 December 2026 how it should be: the story tells its most
// important event, and what else is in it is context or left out.
//
// So the judge of a story of leadItems items or more reads a line of each
// of them, and names the event it judges, the lead, by its items. The
// story is headed by one of them and is told from them alone, see
// store.Story.Told. Splitting every story into all its events was tried
// first and split single pieces of news in two, which are the duplicates
// Tim does not want. See
// docs/decisions/2026-12-23-a-story-tells-its-biggest-event.md.

// leadItems is the fewest items of a story asked for its lead. Fewer are
// mostly one piece of news, and the judge reads all of them.
const leadItems = 4

// leadRead is the most items of a story read for its lead, the newest,
// and leadLetters about how many letters of them together, so the
// largest ask is no longer than the judge's of eight items with their
// pages.
const (
	leadRead    = 150
	leadLetters = 11000
)

// leadNamed is the most items an event names, eventsMost the most other
// events the judge names, and eventMost the most letters of an event's
// headline.
const (
	leadNamed  = 12
	eventsMost = 3
	eventMost  = 120
)

// leadAsk is what the judge is asked of a story of many items, before
// them. It is in the user's turn, not in judgeFormat, so the model reads
// one system turn for every story of a run and keeps it, see JudgeAsk.
// The judge writes each event's headline before its items since naming
// it is how it tells them apart. Nothing shows the headline: the story is
// headed by an item, in its source's own words.
const leadAsk = "These items were put together because they share words, and they often tell several events. " +
	"An event is one thing that happened: one decision, one launch, one hack, one report. Items that tell it in other words, or add a detail or a reaction to it, belong to it. Two hacks, two launches or two votes are two events, also when they share a day or a topic, and a headline never adds them up. Answer first:\n\n" +
	"lead: the one event the readers of the brief most need to know today. Not the oldest, and not the one with the most items. An event about another chain alone is never the lead when one about Ethereum is there. " +
	"Give a headline of at most 12 words that names who and what, the numbers of every item that tells it, first reports and later ones alike, and as title the number of the one of them whose title says best what happened.\n" +
	"others: at most 3 further events about Ethereum that would each deserve a story of their own today, told the same way, each with its score. Empty when the rest is only detail, reaction, talk or small news.\n\n" +
	"Then judge the lead alone, as if its items were the whole story: chain, section, score and the rest are the lead's.\n\n"

// pickedAsk names the item Tim bookmarked, whose event is the lead.
const pickedAsk = "The editor picked item %d by hand, so the lead is the event that item tells.\n\n"

// leadSchema is the judge's answer for a story of many items: its events
// first, then what judgeSchema asks.
func leadSchema() string {
	items := `"items":{"type":"array","minItems":1,"maxItems":` + strconv.Itoa(leadNamed) + `,"items":{"type":"integer","minimum":1,"maximum":` + strconv.Itoa(leadRead) + `}}`
	headline := `"headline":{"type":"string","maxLength":` + strconv.Itoa(eventMost) + `}`
	lead := `"lead":{"type":"object","additionalProperties":false,"required":["headline","items","title"],"properties":{` + headline + `,` + items + `,"title":{"type":"integer","minimum":1,"maximum":` + strconv.Itoa(leadRead) + `}}}`
	others := `"others":{"type":"array","maxItems":` + strconv.Itoa(eventsMost) + `,"items":{"type":"object","additionalProperties":false,"required":["headline","items","score"],"properties":{` + headline + `,` + items + `,"score":{"type":"integer","minimum":1,"maximum":5}}}}`
	return judgeSchema(lead+","+others+",", `"lead","others",`)
}

// Lead is what the judge says of a story of many items: the judgement of
// its lead, the places of the lead's items among those read, from 0, the
// one whose title heads the story, -1 for none, and the events beside it.
type Lead struct {
	Judgement
	Items  []int
	Title  int
	Others []Event
}

// Event is a further event of a story, its items' places and its score.
type Event struct {
	Items []int
	Score int
}

// ParseLead reads the judge's answer for a story of which it read n
// items. An item named that is not there is left out, and one the lead
// names is no other event's, so what is left of each is sound: a lead
// with no item left names the whole story.
func ParseLead(answer string, n int) (Lead, error) {
	var raw struct {
		Lead *struct {
			Headline string `json:"headline"`
			Items    []int  `json:"items"`
			Title    int    `json:"title"`
		} `json:"lead"`
		Others []struct {
			Headline string `json:"headline"`
			Items    []int  `json:"items"`
			Score    int    `json:"score"`
		} `json:"others"`
		rawJudgement
	}
	if err := decode(answer, &raw); err != nil {
		return Lead{}, err
	}
	if raw.Lead == nil {
		return Lead{}, errors.New("it left out the lead")
	}
	j, err := raw.judgement()
	if err != nil {
		return Lead{}, err
	}
	taken := map[int]bool{}
	places := func(named []int) []int {
		var out []int
		for _, k := range named[:min(len(named), leadNamed)] {
			if k >= 1 && k <= n && !taken[k] {
				taken[k] = true
				out = append(out, k-1)
			}
		}
		slices.Sort(out)
		return out
	}
	l := Lead{Judgement: j, Items: places(raw.Lead.Items), Title: -1}
	if t := raw.Lead.Title - 1; slices.Contains(l.Items, t) {
		l.Title = t
	}
	if len(l.Items) == 0 {
		return l, nil
	}
	for _, o := range raw.Others[:min(len(raw.Others), eventsMost)] {
		if o.Score < 1 || o.Score > 5 {
			return Lead{}, errors.New("an event's score is not from 1 to 5")
		}
		if at := places(o.Items); len(at) > 0 {
			l.Others = append(l.Others, Event{Items: at, Score: o.Score})
		}
	}
	return l, nil
}

// leadIDs is the items of s the judge reads for its lead, the newest
// leadRead that the brief still has, in the story's order.
func leadIDs(s store.Story, items map[string]store.Item) []string {
	var out []string
	for _, id := range s.Items {
		if _, ok := items[id]; ok {
			out = append(out, id)
		}
	}
	return out[max(0, len(out)-leadRead):]
}

// LeadAsk is the question that judges a story of many items by its lead:
// JudgeAsk, with leadAsk before the items and every item in it, a line
// each. picked is the place of the item Tim bookmarked, -1 for none.
func LeadAsk(s store.Story, brief, decisions string, shares []store.Share, today time.Time, items map[string]store.Item, names map[int64]Source, picked int) Ask {
	ask := leadAsk
	if picked >= 0 {
		ask += fmt.Sprintf(pickedAsk, picked+1)
	}
	a := judgeAsk(brief, decisions, shares, today, ask+"The items:\n\n"+leadText(leadIDs(s, items), items, names))
	a.Name, a.Schema, a.MaxTokens = "the lead of a story", leadSchema(), 500
	return a
}

// leadText is the items ids as the judge reads them for a lead: a line
// each, with where it came from, its title and the start of its text, as
// much of it as leadLetters leaves each.
func leadText(ids []string, items map[string]store.Item, names map[int64]Source) string {
	per := min(leadLetters/max(len(ids), 1), judgeItemWords)
	var b strings.Builder
	for i, id := range ids {
		it := items[id]
		from := names[it.Source].Name
		if u, err := url.Parse(it.URL); err == nil && from == "" {
			from = u.Host
		}
		fmt.Fprintf(&b, "%d. %s, a %s:", i+1, cut(from, 40), it.Kind)
		left := per
		if it.Title != "" {
			title := cut(it.Title, min(130, per))
			b.WriteString(" " + title + ".")
			left -= len([]rune(title))
		}
		// A few letters of a text say nothing its title does not.
		if it.Text != "" && left >= 40 {
			b.WriteString(" " + cut(it.Text, left))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// leads says the judge is asked for the lead of s, a story of b: it has
// leadItems items or more and nobody acted on it. The event of a story
// Tim took up, moved or rejected by its headline is his choice, and stays
// what it was. One that a post he bookmarked brought into the brief is
// asked too while it has no drafts and its research has not begun, for the
// event of that post.
func leads(b *store.Brief, s store.Story, items map[string]store.Item, named map[string]bool) bool {
	if len(leadIDs(s, items)) < leadItems || len(s.Drafts) > 0 || s.Research != nil {
		return false
	}
	if !named[s.ID] && !b.Touched(s.ID) {
		return true
	}
	return s.State == store.StateBrief && PickedIn(s, items) != "" && s.Began == 0 && s.Note == "" && s.Main == "" && len(s.Apart) == 0 && len(s.Merged) == 0
}

// picked says Tim bookmarked it, or a reply to it.
func picked(it store.Item) bool { return it.Bookmarked || it.ByBookmark || it.Answered }

// PickedIn is the first item of s Tim bookmarked, "" for none. Where he
// bookmarked a reply it is the post it answers, since what he asks about in
// the reply is the news of that one. It is the event the story tells and its
// main source, see brief.Main.
func PickedIn(s store.Story, items map[string]store.Item) string {
	first := ""
	for _, id := range s.Items {
		if items[id].Answered {
			return id
		}
		if first == "" && picked(items[id]) {
			first = id
		}
	}
	return first
}

// tell makes s tell the lead l, whose places are among read: what is no
// item of it goes beside, see store.Story.Beside, and the item whose
// title says it best heads the story. A post Tim bookmarked is always
// told, since each of them goes into the brief. The judge may leave items
// of the event out: it can name only so many, it reads only so many, and
// of seven items on VanEck's fund on 22 December 2026 it named one. So
// those that tell the event's news by their words and points are told
// too.
func tell(s *store.Story, l Lead, read []string, items map[string]store.Item, points map[string][]float32) {
	s.Beside = nil
	if len(l.Items) == 0 {
		return
	}
	told := make([]string, len(l.Items))
	for i, at := range l.Items {
		told[i] = read[at]
	}
	for _, id := range s.Items {
		if picked(items[id]) && !slices.Contains(told, id) {
			told = append(told, id)
		}
	}
	told = append(told, unnamed(*s, l, told, read, items, points)...)
	for _, id := range s.Items {
		if !slices.Contains(told, id) {
			s.Beside = append(s.Beside, id)
		}
	}
	head := told[0]
	if l.Title >= 0 {
		head = read[l.Title]
	}
	// A title is written to say what happened. The start of a post or a
	// newsletter, cut short, heads the story only when no item of the
	// event has one: the model chose The Ether, December 21 Tom Lee says
	// over three titles of it.
	if items[head].Title == "" {
		if at := slices.IndexFunc(told, func(id string) bool { return items[id].Title != "" }); at >= 0 {
			head = told[at]
		}
	}
	if h := Headline(items[head]); h != "" {
		s.Headline = h
	}
}

// unnamed is the items of s that tell the news of told, the items the
// lead l names, and that the judge named for no event.
func unnamed(s store.Story, l Lead, told, read []string, items map[string]store.Item, points map[string][]float32) []string {
	other := map[string]bool{}
	for _, o := range l.Others {
		for _, at := range o.Items {
			other[read[at]] = true
		}
	}
	var its, of []store.Item
	for _, id := range s.Items {
		it, ok := items[id]
		switch {
		case !ok:
		case slices.Contains(told, id):
			of = append(of, it)
		case !other[id]:
			its = append(its, it)
		}
	}
	var out []string
	for i, same := range tellNewsOf(its, of, points) {
		if same {
			out = append(out, its[i].ID)
		}
	}
	return out
}

// part gives a further event of the story from, by its items ids, a
// story of its own in b, and the new story's ID, "" when it got none: one
// with an item the story tells gets none. The two are never grouped together again,
// see store.Story.Parted, and the judge reads the new one like any other.
func part(b *store.Brief, from string, ids []string) string {
	k := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == from })
	if k < 0 {
		return ""
	}
	first, ok := Items(b)[ids[0]]
	if !ok || slices.ContainsFunc(ids, func(id string) bool { return !slices.Contains(b.Stories[k].Beside, id) }) {
		return ""
	}
	fresh := store.Story{ID: FreeID(b, first), Items: slices.Clone(ids), Headline: Headline(first), Parted: []string{from}}
	s := &b.Stories[k]
	gone := func(id string) bool { return slices.Contains(ids, id) }
	s.Items, s.Beside = slices.DeleteFunc(slices.Clone(s.Items), gone), slices.DeleteFunc(slices.Clone(s.Beside), gone)
	s.Parted = append(slices.Clone(s.Parted), fresh.ID)
	b.Stories = append(b.Stories, fresh)
	return fresh.ID
}
