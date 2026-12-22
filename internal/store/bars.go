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

// barFrom is how many findings of a measure Tim has to have seen before
// they give a bar. He took in one of five moves of a week from 10 to 21
// December 2026, so nine misses in a row can still be chance.
const barFrom = 10

// Bars is what the findings of the briefs that went out since since say
// about the moves Tim takes: the smallest that ran in a brief, or where
// none ran, anything larger than all he passed over. No number is fixed.
// He passed over every share of a top he was shown until 21 December
// 2026, 17 of them, and no week's move he took in was under 14 %.
//
// The findings a bar keeps away are not offered, so nothing is learned
// from them. Once the briefs that showed them are older than since, there
// is no bar, a few are offered again, and he can take one.
func (s *Store) Bars(since time.Time) (Bars, error) {
	type finding struct {
		measure string
		moved   float64
	}
	offered := map[string]finding{}
	ran := map[string]bool{}
	err := s.briefsSince(since, func(x *briefIndex) {
		if !x.out || !x.to.After(since) {
			return
		}
		for _, it := range x.items {
			if it.measure != "" {
				offered[it.id] = finding{it.measure, it.moved}
			}
		}
		for _, story := range x.sent {
			for _, id := range story {
				ran[id] = true
			}
		}
	})
	seen := map[string]int{}
	least, most := map[string]float64{}, map[string]float64{}
	for id, f := range offered {
		seen[f.measure]++
		most[f.measure] = max(most[f.measure], f.moved)
		if l, ok := least[f.measure]; ran[id] && (!ok || f.moved < l) {
			least[f.measure] = f.moved
		}
	}
	bars := Bars{}
	for measure, n := range seen {
		if n < barFrom {
			continue
		}
		if l, ok := least[measure]; ok {
			bars[measure] = l
		} else {
			bars[measure] = math.Nextafter(most[measure], math.Inf(1))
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
// what it moved, see RuleShare in internal/sources/data.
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
