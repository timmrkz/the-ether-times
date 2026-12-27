package research

import (
	"context"
	"fmt"
	"slices"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// whenWords is what the day the news happened answers, in the history of
// research.
const whenWords = "When did it happen?"

// when finds out whether the news of s is old: a post may tell as new what
// happened months ago, and the pages research read then say when it was, see
// stories.DatesToAsk. Found once it stays, so a run after it asks nothing.
// A data story's numbers have days of their own, and the user's own story is
// what he says it is. An answer that does not fit leaves the story as it is,
// and c says so.
func (r Run) when(ctx context.Context, st *state, s store.Story, items []store.Item, c *Counts) error {
	if st.res.Happened != nil || st.core != "" || s.Own() || len(s.Told()) == 0 {
		return nil
	}
	i := slices.IndexFunc(items, func(it store.Item) bool { return it.ID == s.Told()[0] })
	if i < 0 {
		return nil
	}
	day := r.Day
	if day.IsZero() {
		day = r.now()
	}
	facts := st.res.OwnNews().Facts
	// DefiLlama's own item of a hack, an event, has its day.
	if r.Hacks != nil && items[i].Kind != "event" && stories.LossInHeadline(items[i]) {
		old := stories.OldHacks(items[i], r.Hacks(ctx), day)
		c.OldHacks = len(old)
		facts = slices.Concat(old, facts)
	}
	dates := stories.DatesToAsk(items[i], facts, day)
	if len(dates) == 0 {
		return nil
	}
	c.Dates = len(dates)
	r.doing(StepSorting, "")
	a := stories.HappenedAsk(items[i], st.res.Core, dates)
	read := func(answer string) (*store.Happened, error) { return stories.ParseHappened(answer, dates, day) }
	for try := range tries {
		answer, err := r.Model(ctx, stories.Fitted(a, try+1, read))
		if err != nil {
			return err
		}
		if st.res.Happened, err = read(answer); err == nil {
			return nil
		}
	}
	c.WhenFailed = true
	return nil
}

// whenStep is the day the news happened for the history of research, last,
// so it stands over all else the run came to: it is why the app moved the
// story to Rejected. None for news that is news.
func (st *state) whenStep() []store.Step {
	h := st.res.Happened
	if h == nil {
		return nil
	}
	return []store.Step{{What: store.StepWhen, Words: whenWords, Found: true, Answer: h.Words, Short: fmt.Sprintf("%s, old news", h.On.Format("2 January 2006")), Link: h.Page, At: st.res.At}}
}
