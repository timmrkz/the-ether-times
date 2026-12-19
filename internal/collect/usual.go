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
// far is far: a source that gives what it usually gives goes past its
// cut-off less than once in Odds reads, about once in three years of
// daily Collects. See docs/decisions/2026-12-19-a-cut-off-for-every-source.md.
const Odds = 1000

// history is what a source's kept collections say of how much it gives:
// each read that worked and was not cut, the new items it gave and the
// hours it covered, from the read before it. The first read kept has no
// read before it, so it covers hours nobody knows and is left out.
type history struct {
	found, hours float64
	counts       []float64
	spans        []float64
	// most is the most new items one of those reads gave.
	most int
}

func historyOf(s store.Source) history {
	var h history
	var last time.Time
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
		h.counts = append(h.counts, float64(c.Found))
		h.spans = append(h.spans, span)
		h.most = max(h.most, c.Found)
	}
	return h
}

// join adds o to h, for the history of a whole kind.
func (h *history) join(o history) {
	h.found += o.found
	h.hours += o.hours
	h.counts = append(h.counts, o.counts...)
	h.spans = append(h.spans, o.spans...)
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
	r := h.rate()
	if len(h.counts) < 2 || r <= 0 {
		return 1
	}
	var off, want float64
	for i, n := range h.counts {
		e := r * h.spans[i]
		off += (n - e) * (n - e)
		want += e
	}
	return max(off/want, 1)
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
// limit: the count it would go past less than once in Odds reads if it
// gave what it usually gives, in the hours since its last read, at most
// since from, the start of the brief's window. Its usual is its own
// history leaning on its kind's, kind, as if it had read for one
// window at the kind's rate, so a source with little history of its own
// is held to what its kind gives. It is never below the most one of its
// reads gave, nor below fewest, the least its API sells, nor below one,
// so a source is never cut to nothing. A kind with no history at all
// has no cut-off yet.
func cutoff(s store.Source, kind history, from, now time.Time, fewest int) int {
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
	if len(own.counts) >= 2 {
		spread = own.spread()
	}
	return max(quantile(rate*max(hours, 0), spread), own.most, fewest, 1)
}

// quantile is the fewest items k such that a count with this mean and
// spread goes past k less than once in Odds: a Poisson count when the
// spread is 1, and a negative binomial one, whose variance is spread
// times its mean, when it is more.
func quantile(mean, spread float64) int {
	if mean <= 0 {
		return 0
	}
	tail := 1.0 / Odds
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

// trim keeps of what a read gave no more than most new items, the
// newest, and gives how many it left out. An item the collection has
// already is no new item and stays, for the writer to drop. 0 keeps
// everything.
func trim(res *sources.Result, most int, seen func(string) bool) int {
	if most <= 0 {
		return 0
	}
	var fresh []int
	once := map[string]bool{}
	for i, it := range res.Items {
		if it.ID == "" || seen(it.ID) || once[it.ID] {
			continue
		}
		once[it.ID] = true
		fresh = append(fresh, i)
	}
	if len(fresh) <= most {
		return 0
	}
	// The newest first, and of two at the same moment the one given
	// later, as a reader gives them oldest first.
	slices.SortStableFunc(fresh, func(a, b int) int {
		if c := res.Items[b].At.Compare(res.Items[a].At); c != 0 {
			return c
		}
		return b - a
	})
	drop := map[int]bool{}
	for _, i := range fresh[most:] {
		drop[i] = true
	}
	kept := make([]store.Item, 0, len(res.Items)-len(drop))
	for i, it := range res.Items {
		if !drop[i] {
			kept = append(kept, it)
		}
	}
	res.Items = kept
	return len(drop)
}
