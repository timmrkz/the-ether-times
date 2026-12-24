package discover

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/exa"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// gapPages is how many pages a gap's search gives research, each of a
// site of its own: the two pages a question is read for.
const gapPages = 2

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
// nothing. The questions of Settings, like "Compared to what?", ask for
// context any page may give, and those of Tim's note stay on his Mac.
func gap(q store.Question) bool {
	return unanswered(q) && strings.TrimSpace(q.Text) != "" && q.State != store.QuestionOpen
}

// unanswered says the story raised q and its answer is still wanted: a
// gap, or one a later run opened again and ended before it was answered.
func unanswered(q store.Question) bool {
	return q.Own && !q.Note && q.State != store.QuestionAnswered && q.State != store.QuestionAside
}

// Sought is what looking for an answer on the web gave.
type Sought struct {
	// Question is the ID of the question looked for, 0 when none was, and
	// Links the pages to read for it, the closest first.
	Question int
	Links    []string
	// At is when it was searched, the day its answer counts on, see
	// store.Data.OpenAnswered, Spent what that cost in millionths of a
	// dollar, and Kept says an earlier run of research paid for it and
	// ended before it read the pages.
	At    time.Time
	Spent int64
	Kept  bool
	// Held is why nothing was searched, one of the reasons below or
	// store.Data.OpenHeld's.
	Held string
}

// Why nothing is searched for a story, besides the money.
const (
	// HeldAsked is a story searched for once whose question no page
	// answered: another would cost as much and bring as little.
	HeldAsked = "one was searched for, and is not answered"
	// HeldNone is a story none of whose questions a page would answer, as
	// the language model reads them.
	HeldNone = "no page would answer one"
)

// Seeking is what a run of research looks for on the web, see
// research.Run.Seek: the questions it raised on Story and could not
// answer, Open, with what it Found so far. News is when the story's news
// began, and Fresh says research has not read a link yet.
type Seeking struct {
	Story store.Story
	News  time.Time
	Found store.Research
	Open  []store.Question
	Fresh func(link string) bool
}

// Seek looks on the web for a page that answers one of the questions of
// s. m picks the one the drafts need most that a page can state, and
// writes the opening Exa is asked with.
//
// The limits are hard, as the user asked on 23 December 2026: one search
// a story, the next only once its question is answered, inside the
// searches' own share of the month, and hardly any while hardly any are
// answered, see store.Data.OpenHeld. seekMu is held from that check until
// what was spent is written, so two runs of research never both spend
// the last of a day.
func (f *Finder) Seek(ctx context.Context, m stories.Model, s Seeking) (Sought, error) {
	if m == nil || f.Keys == nil || f.Budgets == nil || len(s.Open) == 0 || !f.Kinds.CanSearch(f.Keys) {
		return Sought{}, nil
	}
	var had Sought
	f.Store.Read(func(d *store.Data) { had = soughtBefore(d, s) })
	if had.Held != "" || had.Question != 0 {
		return had, nil
	}
	// The month is asked before the model, which takes seconds, and again
	// once the search is about to be paid.
	if why := f.openHeld(); why != "" {
		return Sought{Held: why}, nil
	}
	var texts []string
	for _, q := range s.Open {
		texts = append(texts, q.Text)
	}
	headline := headlineOf(&s.Story, store.Item{})
	gap, err := stories.PickGap(ctx, m, texts, headline, s.Found.Core)
	if err != nil {
		return Sought{}, err
	}
	if gap.Question < 0 {
		return Sought{Held: HeldNone}, nil
	}
	f.seekMu.Lock()
	defer f.seekMu.Unlock()
	if why := f.openHeld(); why != "" {
		return Sought{Held: why}, nil
	}
	now, news := f.Store.Now(), s.News
	if news.IsZero() {
		news = now
	}
	var leave []string
	f.Store.Read(func(d *store.Data) { leave = d.Excluded.Leave(sources.Retellers) })
	got, cost, err := f.Kinds.Origins(ctx, f.Keys, f.Budgets, false, gap.Lines, news.Add(-gapBefore), now, leave)
	q := s.Open[gap.Question]
	out := Sought{Question: q.ID, At: now, Spent: cost, Links: gapLinks(got, s.Fresh)}
	kept := store.Search{Key: gapKey(s.Story.ID, q), Way: store.SearchGap, Opening: gap.Lines, Maker: gap.Maker,
		Pages: len(got), Links: out.Links, Data: gap.Kind == stories.Dashboard}
	if err != nil {
		kept.Failed = err.Error()
	}
	// One Exa was not paid for is no search: the next research of the
	// story asks it again, and Searches says why it failed.
	paid := err == nil || cost > 0
	if kerr := f.Store.Update(func(d *store.Data) error {
		d.Asked(kept, now)
		if paid {
			if d.Looked == nil {
				d.Looked = map[string]time.Time{}
			}
			d.Looked[originKey(kept.Key)] = now
			d.OpenSearched(cost, now)
		}
		return nil
	}); kerr != nil {
		err = errors.Join(err, kerr)
	}
	if err != nil {
		out.Links = nil
	}
	return out, err
}

// openHeld is why no open question may be searched for now, see
// store.Data.OpenHeld.
func (f *Finder) openHeld() (why string) {
	now := f.Store.Now()
	f.Store.Read(func(d *store.Data) { why = d.OpenHeld(store.PaidExa, exa.SearchCost, now) })
	return why
}

// soughtBefore is what the searches of story so far leave to do: held
// when the question of one is not answered, or the pages of one no
// research read yet, which a run stopped before its turn left, and the
// zero Sought when the story may be searched for. A search Exa was never
// paid for does not count.
func soughtBefore(d *store.Data, of Seeking) Sought {
	held, story, questions := Sought{}, of.Story.ID, of.Found.Questions
	for _, s := range d.Searches {
		at, asked := d.Looked[originKey(s.Key)]
		if s.Way != store.SearchGap || !asked || !strings.HasPrefix(s.Key, "gap "+story+" ") {
			continue
		}
		i := slices.IndexFunc(questions, func(q store.Question) bool { return q.Own && !q.Note && gapKey(story, q) == s.Key })
		if i >= 0 && questions[i].State == store.QuestionAnswered {
			continue
		}
		held.Held = HeldAsked
		if i < 0 || !unanswered(questions[i]) {
			continue
		}
		if links := slices.DeleteFunc(slices.Clone(s.Links), func(l string) bool { return !of.Fresh(l) }); len(links) > 0 {
			return Sought{Question: questions[i].ID, Links: links[:min(len(links), gapPages)], At: at, Kept: true}
		}
	}
	return held
}

// gapLinks is the pages of got research reads for the question they were
// searched for, the closest to it first, one of a site and gapPages at
// most, none it read already. The answer is on the page closest to the
// question, not on the earliest of a year.
func gapLinks(got []sources.Origin, fresh func(link string) bool) []string {
	got = slices.DeleteFunc(slices.Clone(got), func(o sources.Origin) bool { return !fresh(o.Link) })
	slices.SortStableFunc(got, func(a, b sources.Origin) int { return cmp.Compare(a.Rank, b.Rank) })
	var out []string
	for _, o := range pages(got, gapPages, func(o sources.Origin) string { return siteOf(o.Link) }) {
		out = append(out, o.Link)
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
