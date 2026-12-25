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

	"ethertimes/engine/trace"
	"ethertimes/internal/research"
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
// context any page may give. One Tim's note asks is a gap like them. The
// one for a story's reason is none: most news never says why, and
// every such story would point to its maker.
func gap(q store.Question) bool {
	return unanswered(q) && !q.Reason && strings.TrimSpace(q.Text) != "" && q.State != store.QuestionOpen
}

// unanswered says q is the story's own and its answer is still wanted: a
// gap, or one a later run opened again and ended before it was answered.
func unanswered(q store.Question) bool {
	return q.OfStory() && q.State != store.QuestionAnswered && q.State != store.QuestionAside
}

// Sought is what looking for an answer on the web gave.
type Sought struct {
	// Question is the ID of the question looked for, 0 when none was, Key
	// the search's, which Finder.Answered counts by, and Links the pages to
	// read for it, the closest first.
	Question int
	Key      string
	Links    []string
	// Spent is what it cost in millionths of a dollar, and Kept says an
	// earlier run of research paid for it and ended before it read the
	// pages.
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
	// HeldOwn is a story of the user's own: its words are their note, and
	// what the model writes from them would go to Exa.
	HeldOwn = "the story is your own, and its note stays on this Mac"
	// HeldKey is no key of an API to search with.
	HeldKey = "no key to search with is saved"
)

// Seeking is what a run of research looks for on the web, see
// research.Run.Seek: the questions it raised on Story and could not
// answer, Open, with what it Found so far. News is when the story's news
// began, and Fresh says research has not read a link yet. Asks hears that
// the web is about to be searched, never for a question that is held.
type Seeking struct {
	Story store.Story
	News  time.Time
	Found store.Research
	Open  []store.Question
	Fresh func(link string) bool
	Asks  func()
}

// Seek looks on the web for a page that answers one of the questions of
// s. m picks the one the drafts need most that a page can state, and
// writes the opening Exa is asked with. One of the note is asked as it
// stands.
//
// The limits are hard, as the user asked on 23 December 2026: one search
// a story and one for what its note asks, the next only once its question is
// answered, inside the searches' own share of the month, and hardly any
// while hardly any are answered, see mayAsk.
func (f *Finder) Seek(ctx context.Context, m stories.Model, s Seeking) (Sought, error) {
	switch {
	case m == nil || f.Keys == nil || f.Budgets == nil || len(s.Open) == 0:
		return Sought{}, nil
	case s.Story.Own():
		return Sought{Held: HeldOwn}, nil
	case !f.Kinds.CanSearch(f.Keys):
		return Sought{Held: HeldKey}, nil
	}
	// The one search a story has may be spent before Tim writes his note,
	// so what the note asks has one of its own, however it is worded
	// again, and neither takes the other's. Pages one of them found that
	// no research read yet are read before anything is asked.
	var note, own Sought
	f.Store.Read(func(d *store.Data) { note, own = soughtBefore(d, s, true), soughtBefore(d, s, false) })
	for _, had := range []Sought{note, own} {
		if had.Question != 0 {
			return had, nil
		}
	}
	s.Open = slices.DeleteFunc(slices.Clone(s.Open), func(q store.Question) bool {
		return note.Held != "" && q.Asked() || own.Held != "" && !q.Asked()
	})
	if len(s.Open) == 0 {
		return Sought{Held: HeldAsked}, nil
	}
	// The limits count the questions answered.
	if err := f.recount(); err != nil {
		return Sought{}, err
	}
	// The month is asked before the model, which takes seconds, and again
	// once the search is about to be paid.
	if why := f.openHeld(); why != "" {
		return Sought{Held: why}, nil
	}
	gap, err := s.pick(ctx, m)
	if err != nil {
		return Sought{}, err
	}
	if gap.Question < 0 {
		return Sought{Held: HeldNone}, nil
	}
	why, asked := f.mayAsk()
	if why != "" {
		return Sought{Held: why}, nil
	}
	defer func() { _ = asked(func() error { return nil }) }()
	if s.Asks != nil {
		s.Asks()
	}
	now, news := f.Store.Now(), s.News
	if news.IsZero() {
		news = now
	}
	// What the note asks goes as the question itself. The opening is what
	// the model makes up of a page that would answer it, its answer
	// guessed, and a second wording between the user's words and the
	// search, which nobody could hold to them.
	q := s.Open[gap.Question]
	if q.Asked() {
		gap.Lines = q.Text
	}
	var leave []string
	f.Store.Read(func(d *store.Data) { leave = d.Excluded.Leave(sources.Social) })
	at, searching := trace.Start(ctx, "search the web")
	got, cost, err := f.Kinds.Origins(at, f.Keys, f.Budgets, false, gap.Lines, news.Add(-gapBefore), now, leave)
	searching.End(err)
	// One Exa was not paid for is no search: the next research of the
	// story asks it again, and its row keeps why it failed, unless it was
	// stopped or the money ran out just now, which is no fault of it.
	paid := err == nil || cost > 0
	if !paid && (errors.Is(err, store.ErrOverBudget) || ctx.Err() != nil) {
		if ctx.Err() != nil {
			return Sought{}, err
		}
		return Sought{Held: store.OpenMonthSpent}, nil
	}
	out := Sought{Question: q.ID, Key: gapKey(s.Story.ID, q), Spent: cost, Links: gapLinks(got, s.Fresh)}
	kept := store.Search{Key: out.Key, Way: store.SearchGap, Note: q.Asked(), Opening: gap.Lines, Maker: gap.Maker,
		Pages: len(got), Links: out.Links, Data: gap.Kind == stories.Dashboard}
	if err != nil {
		kept.Failed = err.Error()
	}
	if kerr := asked(func() error {
		return f.Store.Update(func(d *store.Data) error {
			if paid {
				d.OpenAsked(kept, cost, now)
			} else {
				d.Asked(kept, now)
			}
			return nil
		})
	}); kerr != nil {
		err = errors.Join(err, kerr)
	}
	if err != nil {
		out.Links = nil
	}
	return out, err
}

// pick is the question of s to search for, by its place in s.Open, where
// those of the user's note come first, then the one for the story's reason,
// part of the design they picked on 24 December 2026, and then the others.
// Each kind is asked about only when no page would answer the ones before.
func (s Seeking) pick(ctx context.Context, m stories.Model) (stories.Gap, error) {
	headline := headlineOf(&s.Story, store.Item{})
	ask := func(from int, open []store.Question) (stories.Gap, error) {
		texts := make([]string, len(open))
		for i, q := range open {
			texts[i] = q.Text
		}
		gap, err := stories.PickGap(ctx, m, texts, headline, s.Found.Core)
		if err == nil && gap.Question >= 0 {
			gap.Question += from
		}
		return gap, err
	}
	kind := func(q store.Question) int {
		switch {
		case q.Asked():
			return 0
		case q.Reason:
			return 1
		}
		return 2
	}
	for from := 0; ; {
		to := from + 1
		for to < len(s.Open) && kind(s.Open[to]) == kind(s.Open[from]) {
			to++
		}
		gap, err := ask(from, s.Open[from:to])
		if err != nil || gap.Question >= 0 || to == len(s.Open) {
			return gap, err
		}
		from = to
	}
}

// mayAsk says why no search may be paid now, or takes the money for one
// and gives what lets go of it as it writes what the search cost, so no
// other run counts it twice or misses it. Only its first call does
// anything. The searches at Exa now count as spent, so runs of research at
// once never spend the last of a day twice, and none waits for another's
// search: Stop ends each at once.
func (f *Finder) mayAsk() (why string, asked func(write func() error) error) {
	f.seekMu.Lock()
	defer f.seekMu.Unlock()
	if why = f.heldBeside(f.seeking); why != "" {
		return why, nil
	}
	f.seeking++
	going := true
	return "", func(write func() error) error {
		f.seekMu.Lock()
		defer f.seekMu.Unlock()
		if !going {
			return nil
		}
		going = false
		f.seeking--
		return write()
	}
}

// openHeld is why no open question may be searched for now, see
// store.Data.OpenHeld.
func (f *Finder) openHeld() string {
	f.seekMu.Lock()
	defer f.seekMu.Unlock()
	return f.heldBeside(f.seeking)
}

func (f *Finder) heldBeside(going int) (why string) {
	now := f.Store.Now()
	f.Store.Read(func(d *store.Data) { why = d.OpenHeld(store.PaidExa, exa.SearchCost, going, now) })
	return why
}

// Answered says on the search of key that a page it found answered its
// question, and Told that a draft told the answer, which Searches counts,
// see store.Data.OpenAsked. Each is said once a search, also when
// research set aside finds the same pages again.
func (f *Finder) Answered(key string) error {
	return f.Store.Update(func(d *store.Data) error {
		if s := d.Search(key); s != nil {
			s.Answered = true
		}
		return nil
	})
}

// Told is Answered's second half.
func (f *Finder) Told(key string) error {
	return f.Store.Update(func(d *store.Data) error {
		if s := d.Search(key); s != nil {
			s.Told = true
		}
		return nil
	})
}

// recount finds out again what became of the questions whose row a build
// of the app older than the numbers wrote, see store.Data.OpenLost. It
// kept the row and its pages and dropped whether they answered it, and
// the user moves between such builds to try them. The story's own file
// still says it: the question is answered by a fact of a page the search
// found, and a draft tells it. Each row is found out once, and with none
// lost no brief is read.
func (f *Finder) recount() error {
	var lost []store.Search
	var since time.Time
	f.Store.Read(func(d *store.Data) { lost, since = d.OpenLost() })
	if len(lost) == 0 {
		return nil
	}
	// A story in Queued was researched for an earlier brief than the day's.
	briefs, err := f.briefsFrom(since.AddDate(0, 0, -recountBefore))
	if err != nil {
		return err
	}
	answered, told := map[string]bool{}, map[string]bool{}
	for _, b := range briefs {
		for _, st := range b.Stories {
			if st.Research == nil {
				continue
			}
			for _, q := range st.Research.Questions {
				key := gapKey(st.ID, q)
				i := slices.IndexFunc(lost, func(s store.Search) bool { return s.Key == key })
				if i < 0 {
					continue
				}
				answer := research.AnswerFrom(*st.Research, q, lost[i].Links)
				answered[key] = answered[key] || len(answer) > 0
				told[key] = told[key] || len(answer) > 0 && slices.ContainsFunc(st.Drafts, func(d store.Draft) bool { return stories.Reached(st, d.Round, answer) })
			}
		}
	}
	return f.Store.Update(func(d *store.Data) error {
		for _, s := range lost {
			d.OpenFound(s.Key, answered[s.Key], told[s.Key])
		}
		return nil
	})
}

// recountBefore is how many days before its search the brief of a
// question's story may be: a story waits in Queued for five at most.
const recountBefore = 6

// soughtBefore is what the searches of story so far leave to do, those for
// what its note asks or the others: held when the question of one is not
// answered, or is gone since the note was worded again, the pages of one
// no research read yet, which a run stopped before its turn left, and the
// zero Sought when the story may be searched for. A search Exa was never
// paid for does not count.
func soughtBefore(d *store.Data, of Seeking, note bool) Sought {
	held, story, questions := Sought{}, of.Story.ID, of.Found.Questions
	for _, s := range d.Searches {
		_, asked := d.Looked[originKey(s.Key)]
		if s.Way != store.SearchGap || s.Note != note || !asked || !strings.HasPrefix(s.Key, "gap "+story+" ") {
			continue
		}
		i := slices.IndexFunc(questions, func(q store.Question) bool { return q.OfStory() && gapKey(story, q) == s.Key })
		if i >= 0 && questions[i].State == store.QuestionAnswered {
			continue
		}
		held.Held = HeldAsked
		if i < 0 || !unanswered(questions[i]) {
			continue
		}
		if links := slices.DeleteFunc(slices.Clone(s.Links), func(l string) bool { return !of.Fresh(l) }); len(links) > 0 {
			return Sought{Question: questions[i].ID, Key: s.Key, Links: links[:min(len(links), gapPages)], Kept: true}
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
			if q.OfStory() {
				out[gapKey(k.story.ID, q)] = store.Search{Words: q.Text, From: headlineOf(k.story, k.first), Data: unanswered(q)}
			}
		}
	}
	return out
}
