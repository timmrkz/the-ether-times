package research

import (
	"cmp"
	"context"
	"slices"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// whenWords is what the day the news happened answers, in the history of
// research.
const whenWords = "When did it happen?"

// newsOf is the item that tells the story s, whose news a run may find to be
// old, nil where that is not asked: a data story's numbers have days of their
// own, and the user's own story is what he says it is.
func (st *state) newsOf(s store.Story, items []store.Item) *store.Item {
	if st.core != "" || s.Own() || len(s.Told()) == 0 {
		return nil
	}
	i := slices.IndexFunc(items, func(it store.Item) bool { return it.ID == s.Told()[0] })
	if i < 0 {
		return nil
	}
	return &items[i]
}

// briefDay is the day the news is old by.
func (r Run) briefDay() time.Time {
	if r.Day.IsZero() {
		return r.now()
	}
	return r.Day
}

// askWhen has the run ask on which day the news happened, once its own pages
// say it is old and none says when, see stories.PastDue. The archive and the
// web are then searched for it as for any question of the story's, and before
// any other of them.
func (st *state) askWhen(news *store.Item, day time.Time) {
	if news == nil || st.dayKnown() {
		return
	}
	own := map[string]bool{clean(news.URL): true}
	for _, l := range news.Links {
		own[clean(l)] = true
	}
	facts := slices.DeleteFunc(st.res.OwnNews().Facts, func(f store.Fact) bool { return !own[f.Page] })
	if st.due = stories.PastDue(*news, facts, day); st.due != nil && st.whenQuestion() == nil {
		st.res.Questions = append(st.res.Questions, store.Question{ID: st.nextQuestion(), Text: stories.WhenQuestion, Own: true, State: store.QuestionOpen})
	}
}

// dayKnown says the day itself is found, which no run looks for again.
func (st *state) dayKnown() bool { return st.res.Happened != nil && !st.res.Happened.Latest }

// whenQuestion is the question askWhen put, nil without one.
func (st *state) whenQuestion() *store.Question {
	if i := slices.IndexFunc(st.res.Questions, func(q store.Question) bool { return q.Text == stories.WhenQuestion }); i >= 0 {
		return &st.res.Questions[i]
	}
	return nil
}

// toldOn is the pages of the run found for whenQuestion that came out before
// fresh, for stories.DatesToAsk: one that tells the story's own news was
// written once it had happened. A fresh one says nothing: old news is told
// again, which is how the story came in.
func (st *state) toldOn(fresh time.Time) []stories.Dated {
	q := st.whenQuestion()
	if q == nil {
		return nil
	}
	var out []stories.Dated
	for _, p := range st.had {
		if !p.At.IsZero() && store.DateOf(p.At).Before(fresh) && st.sought[p.Link] && slices.Contains(st.led[p.Link].For, q.ID) {
			says := store.Fact{Quote: cmp.Or(p.Title, oneLine(p.Text, 300)), Page: p.Link}
			out = append(out, stories.Dated{On: store.DateOf(p.At), Facts: []store.Fact{says}, Latest: true})
		}
	}
	return out
}

// when finds out whether the news of s is old: a post may tell as new what
// happened months ago, and the pages research read then say when it was, see
// stories.DatesToAsk. The day found once stays, so a run after it asks
// nothing. Where the model is sure of no day and the story's own page has one
// long gone as still to come, that is the latest it can have been. An answer
// that does not fit leaves the story as it is, and c says so.
func (r Run) when(ctx context.Context, st *state, s store.Story, items []store.Item, c *Counts) error {
	news, day := st.newsOf(s, items), r.briefDay()
	if news == nil || st.dayKnown() {
		return nil
	}
	st.askWhen(news, day)
	c.PastDue = st.due != nil
	on, err := r.dayOf(ctx, st, *news, day, c)
	if err != nil {
		return err
	}
	if on != nil && !on.On.Before(store.FreshFrom(day)) {
		// News of now, whatever an older page of it had to come.
		st.res.Happened = nil
		return nil
	}
	// Each latest day holds, so the first of them says the most.
	for _, by := range []*store.Happened{st.due, st.res.Happened} {
		if by != nil && (on == nil || on.Latest && by.On.Before(on.On)) {
			on = by
		}
	}
	st.res.Happened = on
	return nil
}

// dayOf is the day the model is sure news happened on, of those the pages
// name, nil for none.
func (r Run) dayOf(ctx context.Context, st *state, news store.Item, day time.Time, c *Counts) (*store.Happened, error) {
	facts := st.res.OwnNews().Facts
	// DefiLlama's own item of a hack, an event, has its day.
	if r.Hacks != nil && news.Kind != "event" && stories.LossInHeadline(news) {
		old := stories.OldHacks(news, r.Hacks(ctx), day)
		c.OldHacks = len(old)
		facts = slices.Concat(old, facts)
	}
	dates := stories.DatesToAsk(news, facts, st.toldOn(store.FreshFrom(day)), day)
	if len(dates) == 0 {
		return nil, nil
	}
	c.Dates = len(dates)
	r.doing(StepSorting, "")
	a := stories.HappenedAsk(news, st.res.Core, dates)
	read := func(answer string) (*store.Happened, error) { return stories.ParseHappened(answer, dates) }
	for try := range tries {
		answer, err := r.Model(ctx, stories.Fitted(a, try+1, read))
		if err != nil {
			return nil, err
		}
		if on, err := read(answer); err == nil {
			return on, nil
		}
	}
	c.WhenFailed = true
	return nil, nil
}

// whenStep is the day the news happened for the history of research, last,
// so it stands over all else the run came to: it is why the app moved the
// story to Rejected. None for news that is news.
func (st *state) whenStep() []store.Step {
	h := st.res.Happened
	if h == nil {
		return nil
	}
	short := h.On.Format("2 January 2006") + ", old news"
	if h.Latest {
		short = "by " + short
	}
	return []store.Step{{What: store.StepWhen, Words: whenWords, Found: true, Answer: h.Words, Short: short, Link: h.Page, At: st.res.At}}
}
