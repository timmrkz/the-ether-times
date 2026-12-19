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
	// paced is the part of held that a collection's reads hold, which
	// the day's share counts, see store.Data.Share.
	paced int64
	// unsaved is money paid that ethertimes.json could not be written
	// with, once the part of it paid once and day the part a collection
	// paid. It is counted against the month while the app runs and
	// written with the next spend, so a write that failed never lets a
	// call cross the budget, issue 218.
	unsaved, unsavedOnce, unsavedDay int64
}

// hold sets aside up to most, as much as the month has room for, and
// for a collection, paced, as much as the day's share has, see
// store.Data.Share. byDay says the day's share held it to less than
// the month would have.
func (b *budget) hold(most int64, paced bool) (take int64, byDay bool) {
	if most <= 0 {
		return 0, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var room, day int64
	b.store.Read(func(d *store.Data) {
		now := b.store.Now()
		room = d.BudgetOf(b.api) - d.SpentIn(b.api, now) - b.held - b.unsaved
		day = d.Share(b.api, now) - b.paced - b.unsavedDay
	})
	take = min(most, max(room, 0))
	if paced && day < take {
		take, byDay = max(day, 0), true
	}
	b.held += take
	if paced {
		b.paced += take
	}
	return take, byDay
}

// spend counts spent against the month and gives back what was held,
// as paid once when once is true, and against the day's share when a
// collection's read held it, paced. It is counted whatever the budget
// says now, since it is paid: Tim may have lowered the budget while
// the call ran. When ethertimes.json cannot be written, the money waits
// in unsaved for the next spend, and the error, which the source's own
// write meets too, fails the collection.
func (b *budget) spend(held, spent int64, once, paced bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.held -= held
	if paced {
		b.paced -= held
	}
	spent = min(max(spent, 0), held)
	micros, onceMicros, dayMicros := b.unsaved+spent, b.unsavedOnce, b.unsavedDay
	if once {
		onceMicros += spent
	}
	if paced {
		dayMicros += spent
	}
	if micros == 0 {
		return nil
	}
	err := b.store.Update(func(d *store.Data) error {
		now := b.store.Now()
		if err := d.Paid(b.api, micros, onceMicros, now); err != nil {
			return err
		}
		d.Collecting(b.api, dayMicros, now)
		return nil
	})
	if err != nil {
		b.unsaved, b.unsavedOnce, b.unsavedDay = micros, onceMicros, dayMicros
		return err
	}
	b.unsaved, b.unsavedOnce, b.unsavedDay = 0, 0, 0
	return nil
}

// spending is the budget as one source's reader holds it, sources.Budget,
// counting what that source cost.
type spending struct {
	budget *budget
	// paced holds it to the day's share too, for a collection's read.
	paced      bool
	mu         sync.Mutex
	cost, once int64
	// out is what it holds and has not spent yet.
	out int64
	// byDay says the day's share held a call to less than the month
	// would have.
	byDay bool
}

// Hold sets aside up to most for one call.
func (s *spending) Hold(most int64) int64 {
	got, byDay := s.budget.hold(most, s.paced)
	s.mu.Lock()
	s.out += got
	s.byDay = s.byDay || byDay
	s.mu.Unlock()
	return got
}

// paceSpent says the day's share, not the month, held a call back.
func (s *spending) paceSpent() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byDay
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
		_ = s.budget.spend(out, 0, false, s.paced)
	}
}

// Spend counts what the call cost. When ethertimes.json cannot be
// written, the month counts it in memory until a later write takes it,
// and the source's own cost has it, see budget.spend.
func (s *spending) Spend(held, spent int64) { s.count(held, spent, false) }

// Once counts what a call paid once cost, like an account looked up.
func (s *spending) Once(held, spent int64) { s.count(held, spent, true) }

func (s *spending) count(held, spent int64, once bool) {
	spent = min(max(spent, 0), held)
	_ = s.budget.spend(held, spent, once, s.paced)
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
