package store

import (
	"slices"
	"sync"
)

// PerBrief keeps in memory what a package makes of each brief until the
// brief is written again, so work that runs again reads only what
// changed: the parts of research's archive, research.Shelf, the briefs
// finding sources reads, discover.Finder, what the briefs count for
// Performance, quality.Counts, and how long their researches took, usualRun
// of the app. A brief is read whole
// for it once after the app opens and once after each write. Its zero
// value is ready to use, and it is safe from several goroutines at once.
// What it gives is shared, so nobody writes into it. See the decision
// record 2026-12-23-what-is-made-of-a-brief-kept-until-it-changes.md.
type PerBrief[T any] struct {
	mu   sync.Mutex
	made map[string]madeOf[T]
}

// madeOf is what was made of a brief as it was at its writes.
type madeOf[T any] struct {
	writes uint64
	made   T
}

// BriefReader is where a PerBrief reads the briefs: the Store.
type BriefReader interface {
	Brief(id string) (Brief, error)
	// Writes is how often the brief was written since the app started.
	Writes(id string) uint64
}

// Of is what from makes of the brief id, as kept, or made and kept again
// when the brief was written since. The brief is from's to change.
func (p *PerBrief[T]) Of(st BriefReader, id string, from func(Brief) T) (T, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// The writes are counted before the brief is read, so a write in
	// between has it made once more and never kept as it was.
	writes := st.Writes(id)
	if k, ok := p.made[id]; ok && k.writes == writes {
		return k.made, nil
	}
	b, err := st.Brief(id)
	if err != nil {
		var none T
		return none, err
	}
	if p.made == nil {
		p.made = map[string]madeOf[T]{}
	}
	made := from(b)
	p.made[id] = madeOf[T]{writes, made}
	return made, nil
}

// Keep lets go of every brief but ids, so memory holds none nobody asks
// for again.
func (p *PerBrief[T]) Keep(ids []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id := range p.made {
		if !slices.Contains(ids, id) {
			delete(p.made, id)
		}
	}
}
