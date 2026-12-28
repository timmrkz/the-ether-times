package research

import (
	"errors"
	"slices"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// theseBriefs are briefs by their id, in the order of days, the ids read of
// them and how often each was written.
type theseBriefs struct {
	ids    []string
	held   map[string]store.Brief
	read   []string
	writes map[string]uint64
}

func (b *theseBriefs) Writes(id string) uint64 { return b.writes[id] }

func (b *theseBriefs) Briefs() ([]string, error) { return b.ids, nil }

func (b *theseBriefs) Brief(id string) (store.Brief, error) {
	b.read = append(b.read, id)
	if held, ok := b.held[id]; ok {
		return held, nil
	}
	return store.Brief{}, errors.New("damaged")
}

// ranAt is a run that started minute minutes in and took took, with no
// drafts for a took of 0.
func ranAt(minute int, took time.Duration) store.Ran {
	at := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC).Add(time.Duration(minute) * time.Minute)
	if took == 0 {
		return store.Ran{Start: at}
	}
	return store.Ran{Start: at, Drafted: at.Add(took)}
}

// ranBrief is a brief of a story for each of runs.
func ranBrief(runs ...store.Ran) store.Brief {
	var b store.Brief
	for _, r := range runs {
		b.Stories = append(b.Stories, store.Story{Research: &store.Research{Ran: []store.Ran{r}}})
	}
	return b
}

// What is usual is the middle of the last runs: a run with no drafts counts
// for nothing, a run in two briefs once, a damaged brief is passed over,
// and too few runs say nothing. A brief is read again only once written.
func TestWhatAResearchUsuallyTakes(t *testing.T) {
	t.Parallel()
	carried := ranAt(30, 9*time.Minute)
	st := &theseBriefs{ids: []string{"1", "2"}, writes: map[string]uint64{}, held: map[string]store.Brief{
		"1": ranBrief(ranAt(0, 2*time.Minute), ranAt(10, 3*time.Minute), carried),
		"2": ranBrief(carried, ranAt(40, 0), store.Ran{}),
	}}
	var u Usual
	u.Read(st)
	if got := u.Seconds(); got != 0 {
		t.Errorf("three runs say %d seconds, want nothing said yet", got)
	}
	st.held["2"] = ranBrief(carried, ranAt(50, 4*time.Minute), ranAt(60, 5*time.Minute))
	st.writes["2"]++
	u.Read(st)
	if got := u.Seconds(); got != 240 {
		t.Errorf("runs of 2, 3, 4, 5 and 9 minutes say %d seconds, want 240", got)
	}
	if want := []string{"2", "1", "2"}; !slices.Equal(st.read, want) {
		t.Errorf("the briefs read were %v, want %v", st.read, want)
	}
	st.ids = append(st.ids, "damaged")
	u.Read(st)
	if got := u.Seconds(); got != 240 {
		t.Errorf("beside a damaged brief the usual is %d seconds, want 240", got)
	}
}

// Only the last runs count, so a model that got faster is soon what is
// usual, and no more briefs are read than hold them.
func TestOnlyTheLastResearchesSayWhatIsUsual(t *testing.T) {
	t.Parallel()
	var old, last []store.Ran
	for i := range usualRuns {
		old = append(old, ranAt(i, time.Hour))
		last = append(last, ranAt(1000+i, 3*time.Minute))
	}
	st := &theseBriefs{ids: []string{"old", "last"}, held: map[string]store.Brief{"old": ranBrief(old...), "last": ranBrief(last...)}}
	var u Usual
	u.Read(st)
	if got := u.Seconds(); got != 180 || len(st.read) != 1 {
		t.Errorf("the usual is %d seconds from the briefs %v, want 180 from the last alone", got, st.read)
	}
	st.held["last"] = ranBrief(last[1:]...)
	st.writes = map[string]uint64{"last": 1}
	u.Read(st)
	if got := u.Seconds(); got != 180 {
		t.Errorf("with one of 19 runs of 3 minutes from the brief before, the usual is %d seconds, want 180", got)
	}
}
