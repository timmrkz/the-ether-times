package data

import (
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// asked is the change of a number somebody asks about: the days it took, and
// what was told of it. What the app looks up behind a number is handed one, and
// never the finding, so a story of the news can ask for the same as one a
// dashboard gave: until 29 December 2026 each lookup read the change out of a
// finding's headline by itself, and a bookmarked post about a layer 2 could
// reach none of them.
type asked struct {
	// at is the last day of it, and days how many it took.
	at   time.Time
	days int
	// now is when the dashboards are asked what is behind it: a sum of DefiLlama
	// ends then, whatever day the finding is of.
	now time.Time
	// told says a source gave the change, which is share, 0.5 for half as much
	// again and below 0 for a fall. A record or a round number passed has none.
	told  bool
	share float64
	// up says the number rose, also where no change was told.
	up bool
	// row says it is of one row of a list, and tells how much that moved, not the
	// place it took or its share.
	row bool
	// chain is the chain's name as it was told, "" where none was.
	chain string
	// series is the days of a level, nil where they are to be asked for.
	series *store.Series
}

// askedOf is what the finding it tells. Its title is read here and nowhere
// else.
func askedOf(it store.Item) asked {
	m := asked{at: it.At, days: week, up: !it.Quiet, series: it.Series}
	for _, over := range moves {
		// The title of a row of a list goes on with what the list counts.
		row := strings.Contains(it.Title, " % in "+over.name+" in ")
		if row || strings.HasSuffix(it.Title, " in "+over.name) {
			m.days = over.days
			m.row = row && (strings.Contains(it.Title, " up ") || strings.Contains(it.Title, " down "))
			break
		}
	}
	if t := changeTold.FindStringSubmatch(it.Title); t != nil {
		m.up = t[1] == "up"
		if f, err := strconv.ParseFloat(strings.ReplaceAll(t[2], ",", ""), 64); err == nil {
			if m.told, m.share = true, f/100; !m.up {
				m.share = -m.share
			}
		}
	}
	if c := chainTold.FindStringSubmatch(it.Title); c != nil {
		m.chain = c[1]
	}
	return m
}
