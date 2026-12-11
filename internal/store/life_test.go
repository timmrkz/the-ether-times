package store

import (
	"testing"
	"time"
)

// A source on probation that reaches a brief stays, one that does not
// is retired after its 30 days, and an active one in no brief for 60
// days goes back on probation. What the user keeps by hand, suggested,
// paused or retired, the app never moves.
func TestASourceLivesByItsYield(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	cases := []struct {
		name  string
		src   Source
		last  time.Time
		want  SourceState
		since bool
	}{
		{"on probation, in a brief since", Source{State: Probation, Since: now.Add(-10 * day)}, now.Add(-2 * day), Active, true},
		{"on probation, in a brief only before it began", Source{State: Probation, Since: now.Add(-10 * day)}, now.Add(-11 * day), Probation, false},
		{"on probation 29 days, in none", Source{State: Probation, Since: now.Add(-29 * day)}, time.Time{}, Probation, false},
		{"on probation 30 days, in none", Source{State: Probation, Since: now.Add(-30 * day)}, time.Time{}, Retired, true},
		{"active, in a brief 59 days ago", Source{State: Active, Since: now.Add(-200 * day)}, now.Add(-59 * day), Active, false},
		{"active, in a brief 60 days ago", Source{State: Active, Since: now.Add(-200 * day)}, now.Add(-60 * day), Probation, true},
		{"active 59 days, never in a brief", Source{State: Active, Since: now.Add(-59 * day)}, time.Time{}, Active, false},
		{"active from before Since was kept, added 61 days ago", Source{State: Active, Added: now.Add(-61 * day)}, time.Time{}, Probation, true},
		{"suggested long ago", Source{State: Suggested, Since: now.Add(-300 * day)}, time.Time{}, Suggested, false},
		{"paused long ago", Source{State: Paused, Since: now.Add(-300 * day)}, time.Time{}, Paused, false},
		{"retired long ago", Source{State: Retired, Since: now.Add(-300 * day)}, time.Time{}, Retired, false},
		{"removed long ago", Source{State: Removed, Since: now.Add(-300 * day)}, time.Time{}, Removed, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := c.src
			src.ID = 7
			d := &Data{Sources: []*Source{&src}}
			counts := map[int64]SourceCount{}
			if !c.last.IsZero() {
				counts[7] = SourceCount{InBriefs: 1, Last: c.last}
			}
			moved := d.Age(now, counts)
			if src.State != c.want {
				t.Fatalf("state %s, want %s", src.State, c.want)
			}
			if c.want == c.src.State {
				if len(moved) != 0 || src.Since != c.src.Since {
					t.Errorf("unmoved, yet %d moved and since %v", len(moved), src.Since)
				}
				return
			}
			if len(moved) != 1 || moved[0].Before.State != c.src.State || moved[0].After.State != c.want {
				t.Errorf("moved %+v", moved)
			}
			if c.since && !src.Since.Equal(now) {
				t.Errorf("since %v, want now", src.Since)
			}
			if (c.want == Active) != (src.Why == "") {
				t.Errorf("why %q", src.Why)
			}
		})
	}
}

func TestTheUserMovesASource(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	began := now.Add(-5 * 24 * time.Hour)
	d := &Data{Sources: []*Source{
		{ID: 1, State: Suggested, Why: "Linked from 2 stories in briefs"},
		{ID: 2, State: Probation, Since: began},
		{ID: 3, State: Removed},
		{ID: 4, State: Retired, Why: "In no brief in its 30 days on probation"},
	}}
	before, after, err := d.Live(1, LifeAdd, now)
	if err != nil || before.State != Suggested || after.State != Probation || !after.Since.Equal(now) || after.Why != "" {
		t.Fatalf("add: %+v %+v %v", before, after, err)
	}
	if err := d.TakeBack(1, before, after.State); err != nil {
		t.Fatal(err)
	}
	if src := d.Source(1); src.State != Suggested || src.Why != before.Why {
		t.Errorf("undoing an add gave %s %q, want the suggestion with its reason", src.State, src.Why)
	}
	if _, _, err := d.Live(2, LifePause, now); err != nil {
		t.Fatal(err)
	}
	src := d.Source(2)
	if src.State != Paused || src.Resumed() != Probation {
		t.Errorf("paused %s, resumes to %s, want back on probation", src.State, src.Resumed())
	}
	// Ten days paused do not count on probation: it has the 25 days it
	// had left when it was paused.
	later := now.Add(10 * 24 * time.Hour)
	if _, _, err := d.Live(2, LifeResume, later); err != nil || src.State != Probation || src.Resumes != "" {
		t.Errorf("resumed %s, resumes %q, %v", src.State, src.Resumes, err)
	}
	if left := src.ProbationLeft(later); left != 25 {
		t.Errorf("%d days left on probation after a pause, want 25", left)
	}
	if _, _, err := d.Live(2, LifeAdd, later); err == nil {
		t.Error("a source on probation was added")
	}
	if _, _, err := d.Live(2, LifeResume, later); err == nil {
		t.Error("a source that is not paused was resumed")
	}
	if _, _, err := d.Live(3, LifePause, now); err == nil {
		t.Error("a removed source was paused")
	}
	if _, _, err := d.Live(1, LifePause, now); err == nil {
		t.Error("a suggested source was paused, which is not read")
	}
	if b, a, err := d.Live(4, LifeBringBack, now); err != nil || a.State != Probation || a.Why != "" || !a.Since.Equal(now) {
		t.Errorf("bring back: %+v %+v %v", b, a, err)
	}
	if err := d.TakeBack(4, Source{State: Retired}, Active); err == nil {
		t.Error("an act was taken back on a source that has moved since")
	}
	if (Source{State: Paused}).Resumed() != Active {
		t.Error("a paused source whose state before is not known resumes as active")
	}
}

func TestProbationLeftCountsWholeDaysUp(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		since time.Duration
		want  int
	}{{0, 30}, {time.Hour, 30}, {24 * time.Hour, 29}, {29*24*time.Hour + time.Hour, 1}, {30 * 24 * time.Hour, 0}, {40 * 24 * time.Hour, 0}} {
		src := Source{State: Probation, Since: now.Add(-c.since)}
		if got := src.ProbationLeft(now); got != c.want {
			t.Errorf("on probation for %v: %d days left, want %d", c.since, got, c.want)
		}
	}
	if (Source{State: Active, Since: now}).ProbationLeft(now) != 0 {
		t.Error("an active source has days of probation left")
	}
}

// An X account that costs more than the average account and reached no
// brief in 30 days is suggested for removal. One that reached a brief,
// one too new to judge, or one that costs less, is not.
func TestACostlySourceThatYieldsNothingIsSuggestedForRemoval(t *testing.T) {
	now := time.Date(2027, 3, 20, 12, 0, 0, 0, time.UTC)
	old := now.Add(-40 * 24 * time.Hour)
	month := monthOf(now)
	x := func(id int64, micros int64, added time.Time) *Source {
		return &Source{ID: id, Kind: KindX, State: Active, Added: added, Spent: Spend{Month: month, Micros: micros}}
	}
	d := &Data{Sources: []*Source{
		x(1, 3_000_000, old),                       // costly, in no brief
		x(2, 3_000_000, old),                       // costly, in a brief
		x(3, 500_000, old),                         // cheap
		x(4, 3_000_000, now.Add(-10*24*time.Hour)), // too new
		{ID: 5, Kind: KindFeed, State: Active, Added: old},
		{ID: 6, Kind: KindX, State: Paused, Added: old, Spent: Spend{Month: month, Micros: 9_000_000}},
	}}
	got := d.Costly(now, map[int64]SourceCount{2: {InBriefs: 1}})
	if len(got) != 1 || !got[1] {
		t.Errorf("costly %v, want only 1", got)
	}
	// Spent last month is not this month's cost.
	d.Sources[0].Spent.Month = monthOf(now.AddDate(0, -1, 0))
	if got := d.Costly(now, nil); got[1] {
		t.Errorf("costly %v counted last month's spending", got)
	}
}

func TestAnUndoGivesASourceItsLifeBackAndIsALineOfItsOwn(t *testing.T) {
	s, _, c := open(t)
	if err := s.Update(func(d *Data) error {
		d.Sources = append(d.Sources, &Source{ID: d.NewID(), Kind: KindFeed, Address: "https://a.example/feed", State: Suggested, Why: "Linked from 2 stories in briefs"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var before, after Source
	if err := s.Update(func(d *Data) (err error) {
		before, after, err = d.Live(1, LifeAdd, c.now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	add, err := s.Decisions().Append(Decision{Act: ActSource, Source: 1, Before: before.Logged(), After: after.Logged()})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UndoLife(1); err != nil {
		t.Fatal(err)
	}
	s.Read(func(d *Data) {
		if src := d.Source(1); src.State != Suggested || src.Why != before.Why {
			t.Errorf("after the undo %s %q, want suggested with its reason", src.State, src.Why)
		}
	})
	all, _ := s.Decisions().All()
	if last := all[len(all)-1]; last.Act != ActUndo || last.Undoes != add.Seq {
		t.Errorf("the last line is %+v, want the undo of %d", last, add.Seq)
	}
	if err := s.UndoLife(1); err == nil {
		t.Error("an act was taken back twice")
	}
}
