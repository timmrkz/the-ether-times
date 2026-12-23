package collect

import (
	"math"
	"slices"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The cut-off is the circuit breaker Tim asked for on 19 December 2026:
// no source reads, or costs, far more than it usually gives. What it
// usually gives comes from its own last collections, see
// store.KeptCollections, never from a number set by hand. Odds says how
// far is far: in a Collect where every source gives what it usually
// gives, any one of them is cut less than once in Odds Collects, about
// once in three years of daily Collects, however many sources there
// are. See docs/decisions/2026-12-19-a-cut-off-for-every-source.md.
const Odds = 1000

// history is what a source's kept collections say of how much it gives:
// each read that worked and was not cut, the new items it gave and the
// hours it covered, from the read before it. The first read kept has no
// read before it, so it covers hours nobody knows and is left out.
type history struct {
	found, hours float64
	// chi is how far its reads fell from its own rate, each squared over
	// what the rate would give, and df how many reads say so, one fewer
	// than were counted, so a kind's spread is how much each source
	// varies around its own rate, not how busy and quiet sources differ.
	chi, df float64
	// most is the most new items one of those reads gave.
	most int
}

func historyOf(s store.Source) history {
	var h history
	var last time.Time
	var counts, spans []float64
	for _, c := range s.Health {
		if c.Error != "" || c.Skipped != "" {
			continue
		}
		prev := last
		last = c.At
		// A read that was cut says only that the source gave more than
		// its cut-off, not how much: counted, a source that bursts every
		// day would raise its own cut-off day by day.
		if prev.IsZero() || c.Cut > 0 || c.More {
			continue
		}
		span := c.At.Sub(prev).Hours()
		if span <= 0 {
			continue
		}
		h.found += float64(c.Found)
		h.hours += span
		counts = append(counts, float64(c.Found))
		spans = append(spans, span)
		h.most = max(h.most, c.Found)
	}
	if r := h.rate(); r > 0 && len(counts) >= 2 {
		for i, n := range counts {
			e := r * spans[i]
			h.chi += (n - e) * (n - e) / e
		}
		h.df = float64(len(counts) - 1)
	}
	return h
}

// join adds o to h, for the history of a whole kind.
func (h *history) join(o history) {
	h.found += o.found
	h.hours += o.hours
	h.chi += o.chi
	h.df += o.df
	h.most = max(h.most, o.most)
}

// rate is the new items an hour.
func (h history) rate() float64 {
	if h.hours <= 0 {
		return 0
	}
	return h.found / h.hours
}

// spread is how much more the reads vary than steady chance would make
// them, 1 at the least: a source that is bursty by nature gets more
// room than one that gives the same every day.
func (h history) spread() float64 {
	if h.df <= 0 {
		return 1
	}
	return max(h.chi/h.df, 1)
}

// usuals is the history of each kind of source, every source of it
// together, what a source with no history of its own is held to.
func usuals(all []*store.Source) map[store.SourceKind]history {
	out := map[store.SourceKind]history{}
	for _, s := range all {
		h := out[s.Kind]
		h.join(historyOf(*s))
		out[s.Kind] = h
	}
	return out
}

// lastRead is when s was last read with no failure, zero for never.
func lastRead(s store.Source) time.Time {
	for i := len(s.Health) - 1; i >= 0; i-- {
		if c := s.Health[i]; c.Error == "" && c.Skipped == "" {
			return c.At
		}
	}
	return time.Time{}
}

// cutoff is the most new items a read of s at now may give, 0 for no
// limit: the count it would go past less than once in Odds times due
// reads, due the sources the Collect reads, if it gave what it usually
// gives, in the hours since its last read, at most since from, the
// moment it is asked from, see askedFrom. Its usual is its own
// history leaning on its kind's, kind, as if it had read for one
// window at the kind's rate, so a source with little history of its own
// is held to what its kind gives. It is never below the most one of its
// reads gave, nor below fewest, the least its API sells, nor below one,
// so a source is never cut to nothing. A kind with no history at all
// has no cut-off yet.
func cutoff(s store.Source, kind history, from, now time.Time, fewest, due int) int {
	own := historyOf(s)
	if kind.hours <= 0 && own.hours <= 0 {
		return 0
	}
	since := lastRead(s)
	if since.Before(from) {
		since = from
	}
	hours := store.FirstWindow.Hours()
	if !since.IsZero() {
		hours = now.Sub(since).Hours()
	}
	prior := store.FirstWindow.Hours()
	rate := (own.found + kind.rate()*prior) / (own.hours + prior)
	spread := kind.spread()
	if own.df > 0 {
		spread = own.spread()
	}
	tail := 1 / (float64(Odds) * float64(max(due, 1)))
	return max(quantile(rate*max(hours, 0), spread, tail), own.most, fewest, 1)
}

// leastReads is how many reads of a site must be kept before they say
// what it usually asks.
const leastReads = 3

// callsCutoff is the most calls a walk of s may ask before it begins no
// more places, 0 for no limit. It is the cut-off of a kind whose items
// are few whatever it reads, Kind.Most, and goes by the most one of the
// reads kept asked, by the read and not by the hour: the count a source
// that always asked that many would go past less than once in Odds times
// due reads, due the sources the Collect reads. The most and not the
// middle, since an exchange asks a call an asset at the first Collect of
// a day and none at the next, and counted together the two say it is
// bursty and may ask hundreds. The reader raises it to what the site's
// upkeep takes. There is no kind's usual to lean on, an exchange asks a
// hundred calls and a dashboard five, so a site with fewer than
// leastReads kept has no cut-off yet. A read that was cut says nothing,
// as in historyOf, nor does one kept by a build that counted no calls,
// Visited 0.
func callsCutoff(s store.Source, due int) int {
	reads, most := 0, 0
	for _, c := range s.Health {
		if c.Error != "" || c.Skipped != "" || c.More || c.Visited == 0 {
			continue
		}
		reads++
		most = max(most, c.Calls)
	}
	if reads < leastReads {
		return 0
	}
	return max(quantile(float64(most), 1, 1/(float64(Odds)*float64(max(due, 1)))), 1)
}

// quantile is the fewest items k such that a count with this mean and
// spread goes past k with a chance less than tail: a Poisson count when
// the spread is 1, and a negative binomial one, whose variance is spread
// times its mean, when it is more.
func quantile(mean, spread, tail float64) int {
	if mean <= 0 {
		return 0
	}
	var p float64
	var next func(k int, p float64) float64
	if spread <= 1 {
		p = math.Exp(-mean)
		next = func(k int, p float64) float64 { return p * mean / float64(k+1) }
	} else {
		r, q := mean/(spread-1), 1/spread
		p = math.Pow(q, r)
		next = func(k int, p float64) float64 { return p * (float64(k) + r) / float64(k+1) * (1 - q) }
	}
	// A mean so large the first chance rounds to nothing is counted the
	// way a large count is, by its normal curve.
	if p == 0 {
		z := math.Sqrt2 * math.Erfinv(1-2*tail)
		return int(math.Ceil(mean + z*math.Sqrt(mean*max(spread, 1))))
	}
	cdf := 0.0
	for k := 0; ; k++ {
		cdf += p
		p = next(k, p)
		// Past the mean, what is left that rounds to nothing ends it.
		if 1-cdf < tail || (p == 0 && float64(k) > mean) {
			return k
		}
	}
}

// cutBelow is how far back the cuts of s since from, the moment it is
// asked from, reached: the time of the oldest item kept, zero for no
// cut. A source that gives all it has since then on every read, as a
// feed does, gives back what was cut, and it stays left out.
func cutBelow(s store.Source, from time.Time) time.Time {
	var below time.Time
	for _, c := range s.Health {
		if !c.At.Before(from) && c.Kept.After(below) {
			below = c.Kept
		}
	}
	return below
}

// trim keeps of what a read gave no more than most new items, the
// newest, and none from below or before it, what an earlier cut left
// out. It gives how many new items past most it left out, and when the
// oldest it kept is from when it left any out. An item the collection
// has already is no new item and stays, for the writer to drop. most 0
// keeps everything.
func trim(res *sources.Result, most int, below time.Time, seen func(string) bool) (int, time.Time) {
	if most <= 0 {
		return 0, time.Time{}
	}
	var fresh []int
	drop := map[int]bool{}
	once := map[string]bool{}
	for i, it := range res.Items {
		if it.ID == "" || seen(it.ID) || once[it.ID] {
			continue
		}
		once[it.ID] = true
		if !below.IsZero() && !it.At.After(below) {
			drop[i] = true
			continue
		}
		fresh = append(fresh, i)
	}
	cut, kept := 0, time.Time{}
	if len(fresh) > most {
		// The newest first, and of two at the same moment the one given
		// later, as a reader gives them oldest first.
		slices.SortStableFunc(fresh, func(a, b int) int {
			if c := res.Items[b].At.Compare(res.Items[a].At); c != 0 {
				return c
			}
			return b - a
		})
		for _, i := range fresh[most:] {
			drop[i] = true
		}
		cut, kept = len(fresh)-most, res.Items[fresh[most-1]].At
	}
	if len(drop) == 0 {
		return 0, time.Time{}
	}
	left := make([]store.Item, 0, len(res.Items)-len(drop))
	for i, it := range res.Items {
		if !drop[i] {
			left = append(left, it)
		}
	}
	res.Items = left
	return cut, kept
}
