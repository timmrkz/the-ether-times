package collect

import (
	"errors"
	"os"
	"sync/atomic"
	"testing"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// month is what the month of X spent, in millionths of a dollar.
func month(st *store.Store, c *clock) (spent int64) {
	st.Read(func(d *store.Data) { spent = d.SpentIn(store.PaidX, c.now()) })
	return spent
}

// Money paid is counted though Tim lowered the budget under what the
// month spent while the call ran, issue 218: $30 spent of $40, the
// budget lowered to $20 while a call held $5, which it paid.
func TestMoneyPaidIsCountedThoughTheBudgetWasLowered(t *testing.T) {
	st, c := open(t)
	if err := st.Update(func(d *store.Data) error { return d.SetSetting(store.XBudget, []byte("40"), c.now()) }); err != nil {
		t.Fatal(err)
	}
	b := &Budgets{Store: st}
	s := &spending{budget: b.of(store.PaidX)}
	s.Spend(s.Hold(30*store.Micros), 30*store.Micros)
	held := s.Hold(5 * store.Micros)
	if held != 5*store.Micros {
		t.Fatalf("held %d, want 5000000", held)
	}
	if err := st.Update(func(d *store.Data) error { return d.SetSetting(store.XBudget, []byte("20"), c.now()) }); err != nil {
		t.Fatal(err)
	}
	s.Spend(held, 5*store.Micros)
	if got := month(st, c); got != 35*store.Micros {
		t.Errorf("the month spent %d, want 35000000, every dollar paid", got)
	}
	if got, _ := s.total(); got != 35*store.Micros {
		t.Errorf("the source cost %d, want 35000000", got)
	}
	if got := s.Hold(store.Micros); got != 0 {
		t.Errorf("held %d of a month spent past its budget, want nothing", got)
	}
}

// fullDisk is a disk in memory whose files cannot be replaced while
// fail is set.
type fullDisk struct {
	afero.Fs
	fail atomic.Bool
}

func (f *fullDisk) Rename(from, to string) error {
	if f.fail.Load() {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.New("the disk is full")}
	}
	return f.Fs.Rename(from, to)
}

// Money paid while ethertimes.json cannot be written is still counted
// against the month, so no call crosses the budget, and the next write
// takes it, issue 218.
func TestMoneyPaidWhileTheFileCannotBeWrittenIsKept(t *testing.T) {
	c := &clock{at: start}
	files := &fullDisk{Fs: afero.NewMemMapFs()}
	st, err := store.Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(d *store.Data) error { return d.SetSetting(store.XBudget, []byte("1"), c.now()) }); err != nil {
		t.Fatal(err)
	}
	b := &Budgets{Store: st}
	s := &spending{budget: b.of(store.PaidX)}
	files.fail.Store(true)
	s.Spend(s.Hold(600_000), 600_000)
	if got := month(st, c); got != 0 {
		t.Fatalf("the month spent %d with the file not written, want 0 on the files", got)
	}
	if got := s.Hold(600_000); got != 400_000 {
		t.Errorf("held %d after 60 cents were paid of a dollar, want the 40 cents left", got)
	}
	files.fail.Store(false)
	s.Spend(400_000, 100_000)
	if got := month(st, c); got != 700_000 {
		t.Errorf("the month spent %d once the file was written again, want 700000, both calls", got)
	}
	if got := s.Hold(store.Micros); got != 300_000 {
		t.Errorf("held %d, want the 30 cents left", got)
	}
}
