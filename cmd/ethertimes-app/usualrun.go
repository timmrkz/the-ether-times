package main

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	istore "ethertimes/internal/store"
)

// usualRun is how long a research usually takes, from its turn to its
// drafts: the middle of the last ones that wrote drafts. The tabs of Today
// say from it how many minutes the research running and waiting still
// takes, as Tim asked on 28 December 2026. Tried on 55 researches of his
// Mac it was a minute off in the middle, and nine times in ten at most
// three.
//
// The runs are kept in the briefs already, see store.Ran, and this keeps
// nothing of its own but what it made of each brief until that is written
// again, see store.PerBrief. It is worked out as the turn of a research
// comes, so once every few minutes. Its zero value is ready.
type usualRun struct {
	mu   sync.Mutex
	kept istore.PerBrief[[]istore.Ran]
	// said is the middle in seconds, read with no lock, since the place in
	// the line is told under the turn's.
	said atomic.Int64
	// told stands in for it in a walk, whose researches take no time.
	told atomic.Int64
}

const (
	// usualRuns is how many of the last runs say what is usual.
	usualRuns = 20
	// usualFrom is how few runs say nothing yet.
	usualFrom = 5
)

// ranBriefs is where usualRun reads the runs of the briefs: the store.
type ranBriefs interface {
	istore.BriefReader
	Briefs() ([]string, error)
}

// seconds is how long a research usually takes, as last read, 0 while too
// few ran.
func (u *usualRun) seconds() int {
	if told := u.told.Load(); told > 0 {
		return int(told)
	}
	return int(u.said.Load())
}

// read works out what is usual from the last runs, the newest brief first,
// until it has enough of them. A brief that cannot be read is left out.
func (u *usualRun) read(st ranBriefs) {
	u.mu.Lock()
	defer u.mu.Unlock()
	ids, err := st.Briefs()
	if err != nil {
		return
	}
	var runs []istore.Ran
	first := len(ids)
	for first > 0 && len(runs) < usualRuns {
		first--
		made, err := u.kept.Of(st, ids[first], ranOf)
		if err != nil {
			continue
		}
		// A story queued for the next brief takes its research there and
		// leaves it in the one before too, so a run in both counts once.
		for _, r := range made {
			if !slices.ContainsFunc(runs, func(o istore.Ran) bool { return o.Start.Equal(r.Start) && o.Drafted.Equal(r.Drafted) }) {
				runs = append(runs, r)
			}
		}
	}
	u.kept.Keep(ids[first:])
	u.said.Store(int64(middleOf(runs) / time.Second))
}

// ranOf is the runs of b that wrote drafts. One that wrote none ended early
// and says nothing of the others.
func ranOf(b istore.Brief) []istore.Ran {
	var runs []istore.Ran
	for _, s := range b.Stories {
		if s.Research == nil {
			continue
		}
		for _, r := range s.Research.Ran {
			if !r.Start.IsZero() && r.Drafted.After(r.Start) {
				runs = append(runs, istore.Ran{Start: r.Start, Drafted: r.Drafted})
			}
		}
	}
	return runs
}

// middleOf is how long the middle one of the last of runs took, 0 for too
// few to say.
func middleOf(runs []istore.Ran) time.Duration {
	if len(runs) < usualFrom {
		return 0
	}
	slices.SortFunc(runs, func(a, b istore.Ran) int { return b.Drafted.Compare(a.Drafted) })
	var took []time.Duration
	for _, r := range runs[:min(len(runs), usualRuns)] {
		took = append(took, r.Drafted.Sub(r.Start))
	}
	slices.Sort(took)
	n := len(took)
	return (took[(n-1)/2] + took[n/2]) / 2
}
