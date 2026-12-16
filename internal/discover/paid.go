package discover

import (
	"time"

	"ethertimes/internal/store"
)

// room is how many more sources of each paid API a run may suggest, so
// what Find sources suggests is held to the budgets in Settings: what
// the month's budget leaves once the month runs on course, see
// store.OnCourse, over what one source of it the app reads spends in a
// month on course, the average of those that spent this month, less
// the suggestions of it still waiting on Sources. While none has spent
// yet, it has room for one, so the first is tried. A budget spent, or
// none set, has room for none. What a source added then gives is
// judged by its life, store.Data.Age: a source on probation in none of
// its briefs, or one whose stories are mostly weak, is retired.
func (k kinds) room(d *store.Data, now time.Time) map[string]int {
	out := map[string]int{}
	for _, api := range store.Paid {
		left := d.BudgetOf(api) - store.OnCourse(d.SpentIn(api, now), d.OnceIn(api, now), now)
		var sum, n int64
		waiting := 0
		for _, s := range d.Sources {
			switch {
			case k.Kinds[s.Kind].Paid != api:
			case s.State == store.Suggested:
				waiting++
			case s.Due() && s.SpentIn(now) > 0:
				sum += store.OnCourse(s.SpentIn(now), s.Spent.Once, now)
				n++
			}
		}
		switch {
		case left <= 0:
		case n == 0 || sum == 0:
			out[api] = max(0, 1-waiting)
		default:
			out[api] = max(0, int(left*n/sum)-waiting)
		}
	}
	return out
}
