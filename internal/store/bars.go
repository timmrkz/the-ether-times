package store

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// What a finding's move is measured in, see Item.Measure: a row's share
// of the top of a list, and any number against a week before.
const (
	MeasureShare = "share"
	MeasureWeek  = "week"
)

// Bars is how far a finding of each measure must have moved to be worth
// offering, by Item.Measure, worked out from what Tim did with those
// before it. A measure it does not hold has no bar.
type Bars map[string]float64

// barFrom is how many findings of a measure have to have been offered
// before they give a bar. Of the week's moves offered in the briefs of 10
// to 21 December 2026 one in ten ran, so ten in a row passed over can
// still be chance. A bar worked out from those is a small loss: it goes
// once the briefs that offered them are older than Bars' since.
const barFrom = 10

// Bars is what the findings of the briefs that went out say about the
// moves Tim takes: the smallest that ever ran in a brief, or where none
// ever did, anything larger than all he passed over since since. No
// number is fixed. He passed over every share of a top he was shown until
// 21 December 2026, 17 of them, and no week's move he took in was under
// 14 %.
//
// What he took in never grows old. The findings under a bar are not
// offered, so were his smallest pick to age out, the next smallest would
// be the bar, and so on up, until moves he took no longer came. What he
// passed over does: once the briefs that offered it are older than since,
// a kind he never took has no bar, a few are offered again, and he can
// take one.
func (s *Store) Bars(since time.Time) (Bars, error) {
	type finding struct {
		measure string
		moved   float64
		recent  bool
	}
	offered := map[string]finding{}
	ran := map[string]bool{}
	err := s.briefsSince(time.Time{}, func(x *briefIndex) {
		if !x.Out {
			return
		}
		for _, it := range x.Items {
			if it.Measure != "" {
				offered[it.ID] = finding{it.Measure, it.Moved, x.To.After(since)}
			}
		}
		for _, story := range x.sent() {
			for _, id := range story {
				ran[id] = true
			}
		}
	})
	type tally struct {
		all, recent int
		took        bool
		least, most float64
	}
	seen := map[string]*tally{}
	for id, f := range offered {
		t := seen[f.measure]
		if t == nil {
			t = &tally{}
			seen[f.measure] = t
		}
		t.all++
		if f.recent {
			t.recent++
			t.most = max(t.most, f.moved)
		}
		if ran[id] && (!t.took || f.moved < t.least) {
			t.took, t.least = true, f.moved
		}
	}
	bars := Bars{}
	for measure, t := range seen {
		switch {
		case t.took && t.all >= barFrom:
			bars[measure] = t.least
		case !t.took && t.recent >= barFrom:
			bars[measure] = math.Nextafter(t.most, math.Inf(1))
		}
	}
	return bars, err
}

// Under says it is a share of a top that moved less than its bar, so it
// is not offered again in the next brief. A week's move is not held to it
// here: one of a chart may be rare in the chart's own history, which its
// reader knows and the item does not say.
func (b Bars) Under(it Item) bool {
	measure, moved := it.move()
	return measure == MeasureShare && moved < b[measure]
}

// weekMoved reads how far a week's move went from a finding's own title.
var weekMoved = regexp.MustCompile(` (?:up|down) (\d+) % in a week\b`)

// move is what a finding moved in and how far, Measure and Moved. A
// finding written before 22 December 2026 has neither. Its title says a
// week's move, and how strongly a share stands out is half and five times
// what it moved, see RuleShare in internal/sources/data. What Tim took in
// before that day is read by it as long as its brief is kept.
func (it Item) move() (string, float64) {
	if it.Measure != "" || it.Kind != "finding" {
		return it.Measure, it.Moved
	}
	if strings.Contains(it.Title, "'s share of the top ") {
		if it.Stands <= 0.5 {
			return "", 0
		}
		return MeasureShare, (it.Stands - 0.5) / 5
	}
	if m := weekMoved.FindStringSubmatch(it.Title); m != nil {
		if pct, err := strconv.ParseFloat(m[1], 64); err == nil {
			return MeasureWeek, pct / 100
		}
	}
	return "", 0
}
