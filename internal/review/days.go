package review

import (
	"slices"

	thebrief "ethertimes/internal/brief"
)

// Day is one brief as the calendar in the title bar offers it: its ID,
// the day it goes out, or went out, as the title bar says it, and how
// far publishing got. The arrows beside the date step through the same
// briefs, see Today's Prev and Next. Tim asked for them in place of the
// Briefs page, 11 December 2026.
type Day struct {
	ID string `json:"id"`
	// Date is the day in the Mac's own calendar, 2006-01-02.
	Date string `json:"date"`
	Step string `json:"step"`
}

// Days is every brief there is, the oldest first.
func (r *Review) Days() ([]Day, error) {
	ids, err := r.Store.Briefs()
	if err != nil {
		return nil, err
	}
	out := make([]Day, 0, len(ids))
	for _, id := range ids {
		b, err := r.Store.Brief(id)
		if err != nil {
			return nil, err
		}
		out = append(out, Day{ID: id, Date: thebrief.SendDay(r.Store, &b).Format("2006-01-02"), Step: b.Step})
	}
	return out, nil
}

// neighbours are the briefs before and after id, "" at either end, and
// whether id is an earlier brief than the newest.
func (r *Review) neighbours(id string) (prev, next string, earlier bool, err error) {
	ids, err := r.Store.Briefs()
	if err != nil {
		return "", "", false, err
	}
	i := slices.Index(ids, id)
	if i < 0 {
		return "", "", false, nil
	}
	if i > 0 {
		prev = ids[i-1]
	}
	if i < len(ids)-1 {
		next = ids[i+1]
	}
	return prev, next, next != "", nil
}
