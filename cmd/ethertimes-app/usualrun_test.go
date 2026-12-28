package main

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	istore "ethertimes/internal/store"
)

// theseBriefs are briefs by their id, in the order of days, the ids read of
// them and how often each was written.
type theseBriefs struct {
	ids    []string
	held   map[string]istore.Brief
	read   []string
	writes map[string]uint64
}

func (b *theseBriefs) Writes(id string) uint64 { return b.writes[id] }

func (b *theseBriefs) Briefs() ([]string, error) { return b.ids, nil }

func (b *theseBriefs) Brief(id string) (istore.Brief, error) {
	b.read = append(b.read, id)
	if held, ok := b.held[id]; ok {
		return held, nil
	}
	return istore.Brief{}, errors.New("damaged")
}

// ranAt is a run that started minute minutes in and took took, with no
// drafts for a took of 0.
func ranAt(minute int, took time.Duration) istore.Ran {
	at := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC).Add(time.Duration(minute) * time.Minute)
	if took == 0 {
		return istore.Ran{Start: at}
	}
	return istore.Ran{Start: at, Drafted: at.Add(took)}
}

// ranBrief is a brief of a story for each of runs.
func ranBrief(runs ...istore.Ran) istore.Brief {
	var b istore.Brief
	for _, r := range runs {
		b.Stories = append(b.Stories, istore.Story{Research: &istore.Research{Ran: []istore.Ran{r}}})
	}
	return b
}

// What is usual is the middle of the last runs: a run with no drafts counts
// for nothing, a run in two briefs once, a damaged brief is passed over,
// and too few runs say nothing. A brief is read again only once written.
func TestWhatAResearchUsuallyTakes(t *testing.T) {
	t.Parallel()
	carried := ranAt(30, 9*time.Minute)
	st := &theseBriefs{ids: []string{"1", "2"}, writes: map[string]uint64{}, held: map[string]istore.Brief{
		"1": ranBrief(ranAt(0, 2*time.Minute), ranAt(10, 3*time.Minute), carried),
		"2": ranBrief(carried, ranAt(40, 0), istore.Ran{}),
	}}
	var u usualRun
	u.read(st)
	if got := u.seconds(); got != 0 {
		t.Errorf("three runs say %d seconds, want nothing said yet", got)
	}
	st.held["2"] = ranBrief(carried, ranAt(50, 4*time.Minute), ranAt(60, 5*time.Minute))
	st.writes["2"]++
	u.read(st)
	if got := u.seconds(); got != 240 {
		t.Errorf("runs of 2, 3, 4, 5 and 9 minutes say %d seconds, want 240", got)
	}
	if want := []string{"2", "1", "2"}; !slices.Equal(st.read, want) {
		t.Errorf("the briefs read were %v, want %v", st.read, want)
	}
	st.ids = append(st.ids, "damaged")
	u.read(st)
	if got := u.seconds(); got != 240 {
		t.Errorf("beside a damaged brief the usual is %d seconds, want 240", got)
	}
}

// Only the last runs count, so a model that got faster is soon what is
// usual, and no more briefs are read than hold them.
func TestOnlyTheLastResearchesSayWhatIsUsual(t *testing.T) {
	t.Parallel()
	var old, last []istore.Ran
	for i := range usualRuns {
		old = append(old, ranAt(i, time.Hour))
		last = append(last, ranAt(1000+i, 3*time.Minute))
	}
	st := &theseBriefs{ids: []string{"old", "last"}, held: map[string]istore.Brief{"old": ranBrief(old...), "last": ranBrief(last...)}}
	var u usualRun
	u.read(st)
	if got := u.seconds(); got != 180 || len(st.read) != 1 {
		t.Errorf("the usual is %d seconds from the briefs %v, want 180 from the last alone", got, st.read)
	}
	st.held["last"] = ranBrief(last[1:]...)
	st.writes = map[string]uint64{"last": 1}
	u.read(st)
	if got := u.seconds(); got != 180 {
		t.Errorf("with one of 19 runs of 3 minutes from the brief before, the usual is %d seconds, want 180", got)
	}
}

// A research tells the window what is usual from the runs the brief keeps.
func TestAResearchTellsWhatIsUsual(t *testing.T) {
	s, idle, _ := todayWith(t)
	s.Collect()
	ended(t, s, idle)
	now, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	var ran []istore.Ran
	for i := range usualFrom {
		ran = append(ran, ranAt(i, 4*time.Minute))
	}
	if err := s.store.data.UpdateBrief(now.Brief, func(b *istore.Brief) error {
		i := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == now.LeftOut[1].ID })
		b.Stories[i].Research = &istore.Research{Runs: len(ran), Ran: ran}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	usual := map[int]bool{}
	s.tell = emitterFunc(func(name string, data ...any) bool {
		if r, ok := firstOf[Researching](data); ok && name == string(researchEvent) && !r.Done {
			mu.Lock()
			usual[r.Usual] = true
			mu.Unlock()
		}
		return true
	})
	if _, err := s.TakeIn(now.LeftOut[0].ID); err != nil {
		t.Fatal(err)
	}
	s.researchRuns.Wait()
	mu.Lock()
	defer mu.Unlock()
	if !usual[240] {
		t.Errorf("the window was told %v seconds, want 240 among them", usual)
	}
}
