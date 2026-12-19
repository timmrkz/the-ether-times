package collect

import (
	"sync"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Budgets holds the month of every paid API for the whole app, made
// once and handed to the collection and to Find sources, so two runs at
// once never both spend the last of a month. The zero value with Store
// set is ready.
type Budgets struct {
	Store *store.Store
	mu    sync.Mutex
	by    map[string]*budget
}

// of is the month of api, the same one every time.
func (b *Budgets) of(api string) *budget {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.by == nil {
		b.by = map[string]*budget{}
	}
	if b.by[api] == nil {
		b.by[api] = &budget{store: b.Store, api: api}
	}
	return b.by[api]
}

// Of is the month of api, held with every other reader of it, for one
// that is no source: the brief's thread on X, see publish.Share.
func (b *Budgets) Of(api string) sources.Budget { return &spending{budget: b.of(api)} }

// budget is one paid API's month, shared by every reader of it in the
// app. What a reader holds is set aside here until it spends, so two
// sources read at once never both spend the last of the month.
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
	// out is what it holds and has not spent yet.
	out int64
}

// Hold sets aside up to most for one call.
func (s *spending) Hold(most int64) int64 {
	got := s.budget.hold(most)
	s.mu.Lock()
	s.out += got
	s.mu.Unlock()
	return got
}

// release gives back what a reader held and never spent, as one that
// panicked between its Hold and its Spend, since the app's one holder
// lives as long as the app and would keep it from the month till then.
func (s *spending) release() {
	s.mu.Lock()
	out := s.out
	s.out = 0
	s.mu.Unlock()
	if out > 0 {
		_ = s.budget.spend(out, 0, false)
	}
}

// Spend counts what the call cost. When ethertimes.json cannot be
// written, the month misses it, and the source's own cost still has it.
func (s *spending) Spend(held, spent int64) { s.count(held, spent, false) }

// Once counts what a call paid once cost, like an account looked up.
func (s *spending) Once(held, spent int64) { s.count(held, spent, true) }

func (s *spending) count(held, spent int64, once bool) {
	spent = min(max(spent, 0), held)
	_ = s.budget.spend(held, spent, once)
	s.mu.Lock()
	s.out -= held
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
