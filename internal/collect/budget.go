package collect

import (
	"sync"

	"ethertimes/internal/store"
)

// budget is one paid API's month, shared by every source of it in one
// collection. What a reader holds is set aside here until it spends, so
// two sources read at once never both spend the last of the month.
type budget struct {
	store *store.Store
	api   string
	mu    sync.Mutex
	held  int64
}

// hold sets aside up to most, as much as the month has room for.
func (b *budget) hold(most int64) int64 {
	if most <= 0 {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var room int64
	b.store.Read(func(d *store.Data) {
		room = d.BudgetOf(b.api) - d.SpentIn(b.api, b.store.Now()) - b.held
	})
	take := min(most, max(room, 0))
	b.held += take
	return take
}

// spend counts spent against the month and gives back what was held,
// as paid once when once is true. spent fits, since it is never more
// than what was held.
func (b *budget) spend(held, spent int64, once bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.held -= held
	spent = min(max(spent, 0), held)
	if spent == 0 {
		return nil
	}
	return b.store.Update(func(d *store.Data) error {
		if once {
			return d.SpendOnce(b.api, spent, b.store.Now())
		}
		return d.Spend(b.api, spent, b.store.Now())
	})
}

// spending is the budget as one source's reader holds it, sources.Budget,
// counting what that source cost.
type spending struct {
	budget     *budget
	mu         sync.Mutex
	cost, once int64
}

// Hold sets aside up to most for one call.
func (s *spending) Hold(most int64) int64 { return s.budget.hold(most) }

// Spend counts what the call cost. When ethertimes.json cannot be
// written, the month misses it, and the source's own cost still has it.
func (s *spending) Spend(held, spent int64) { s.count(held, spent, false) }

// Once counts what a call paid once cost, like an account looked up.
func (s *spending) Once(held, spent int64) { s.count(held, spent, true) }

func (s *spending) count(held, spent int64, once bool) {
	spent = min(max(spent, 0), held)
	_ = s.budget.spend(held, spent, once)
	s.mu.Lock()
	s.cost += spent
	if once {
		s.once += spent
	}
	s.mu.Unlock()
}

// total is what the source cost, and the part of it paid once.
func (s *spending) total() (cost, once int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cost, s.once
}
