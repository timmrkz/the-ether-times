package quality

import (
	"errors"
	"slices"

	"ethertimes/internal/store"
)

// Most is the most days the page looks at, and the days what is usual is
// said over, whichever are shown.
const Most = 30

// Counts keeps what each brief counts between two looks at the page, so
// only one written since is read whole again, see store.PerBrief. Its zero
// value is ready to use, and it is safe from several goroutines at once.
type Counts struct {
	kept store.PerBrief[Brief]
}

// Page is the page of the briefs of the last days days, those that went
// out. One that is damaged is passed over, as wherever several are read, see
// store.Store's Brief.
func (c *Counts) Page(st *store.Store, days int) (Page, error) {
	srcs := map[int64]store.Source{}
	st.Read(func(d *store.Data) {
		for _, src := range d.Sources {
			srcs[src.ID] = *src
		}
	})
	marks := func(source int64) bool { return srcs[source].Kind == store.KindBookmarks }
	all, err := st.BriefDays()
	if err != nil {
		return Page{}, err
	}
	now := st.Now()
	// first is where the briefs of the last days days start.
	first := func(days int) int {
		from := store.DayOf(now.AddDate(0, 0, -days))
		at := slices.IndexFunc(all, func(b store.BriefDay) bool { return store.DayOf(b.Day) >= from })
		if at < 0 {
			return len(all)
		}
		return at
	}
	asked := first(min(max(days, 1), Most))
	from := max(0, first(Most)-Recent)
	var ids []string
	var briefs []Brief
	shown := 0
	for i, b := range all[from:] {
		counted, err := c.kept.Of(st, b.ID, func(b store.Brief) Brief { return Of(&b, marks) })
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return Page{}, err
		}
		ids, briefs = append(ids, b.ID), append(briefs, counted)
		if counted.out && from+i >= asked {
			shown++
		}
	}
	c.kept.Keep(ids)
	return PageOf(briefs, srcs, shown), nil
}
