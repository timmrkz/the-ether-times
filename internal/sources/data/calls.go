package data

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// calls counts what one read asks the network for, and is the reader's
// side of the circuit breaker on it, sources.Request.Calls: a read that
// has asked as much as its cut-off begins no more places. A place begun
// is read to its end, so a cut always leaves whole places read and the
// next collection goes on from there. A site's index is not held to it,
// see start. See the decision record
// 2026-12-19-a-cut-off-for-every-source.md, Later: a cut-off on calls.
type calls struct {
	most int64 // 0 for no cut-off
	made atomic.Int64
}

// errCallsSpent is a place not begun, since the read has asked as much
// as its cut-off. It is left for the next collection and fails nothing.
var errCallsSpent = errors.New("the read's cut-off is spent")

// start begins the count, once the site's index is read, and holds it to
// most, 0 for no cut-off. The index is left out: it is read seldom, in a
// number of calls written in the code, and half of it is no map, so
// counted it would look like a burst each time and never be read again.
func (c *calls) start(most int) {
	c.most = int64(most)
	c.made.Store(0)
}

// atLeast raises a cut-off that is lower than n, the calls that keep the
// site up to date on an ordinary day, so a few quiet collections never
// cut the day's own work.
func (c *calls) atLeast(n int) {
	if c.most > 0 {
		c.most = max(c.most, int64(n))
	}
}

// spent says the read has asked as much as its cut-off.
func (c *calls) spent() bool { return c.most > 0 && c.made.Load() >= c.most }

// fits says n calls more keep within the cut-off, planned being the ones
// asked and planned before.
func (c *calls) fits(planned, n int) bool { return c.most == 0 || int64(planned+n) <= c.most }

// fetch asks the network and counts it.
func (c *calls) fetch(ctx context.Context, client *http.Client, call sources.Call) (sources.Answer, error) {
	c.made.Add(1)
	return sources.Fetch(ctx, client, call)
}

// turns is the order the places are read in, so which of them a cut-off
// leaves is no chance: ether first, whose moves matter most to the
// brief, then the rest as they stand on the map.
func turns(places []store.Place) []int {
	out := make([]int, 0, len(places))
	for i, p := range places {
		if p.Name == "ETH" {
			out = append(out, i)
		}
	}
	for i, p := range places {
		if p.Name != "ETH" {
			out = append(out, i)
		}
	}
	return out
}

// begun is fetch for one place whose turn was given with the cut-off
// spent or not: once spent, all it asks is refused with errCallsSpent,
// so the place is read whole or not at all. A place that has nothing to
// ask is never refused. Spent is asked where the turns are given, in
// their order, never on the place's own goroutine: one that runs late
// would find the cut-off spent by places whose turn came after it.
func begun(spent bool, fetch func(address string) ([]byte, error)) func(address string) ([]byte, error) {
	if !spent {
		return fetch
	}
	return func(string) ([]byte, error) { return nil, errCallsSpent }
}
