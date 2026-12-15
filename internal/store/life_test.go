package store

import (
	"slices"
	"testing"
	"time"
)

// daily is a brief that went out every day at noon, from days ago to
// the day before now, the oldest first.
func daily(now time.Time, days int) []time.Time {
	var out []time.Time
	for n := days; n >= 1; n-- {
		out = append(out, now.Add(-time.Duration(n)*24*time.Hour))
	}
	return out
}

// judgedOf is n stories the judge scored after t, the first weak of
// them weak.
func judgedOf(t time.Time, n, weak int) []Judged {
	var out []Judged
	for i := range n {
		out = append(out, Judged{At: t.Add(time.Duration(i+1) * time.Hour), Weak: i < weak})
	}
	return out
}

// A source whose last 20 judged stories or more were mostly weak, not
// Ethereum or scored lowest, is retired, on probation or active, even
// with a story in a brief, as the news wires of the user's report of 15
// December 2026 were. Half is not most, fewer than 20 say too little, a
// story from before its time in its state does not count, and a quiet
// kind is never retired for it.
func TestASourceOfMostlyWeakStoriesIsRetired(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	since := now.Add(-5 * 24 * time.Hour)
	cases := []struct {
		name   string
		src    Source
		judged []Judged
		want   SourceState
	}{
		{"on probation, 11 of 20 weak", Source{State: Probation, Since: since}, judgedOf(since, 20, 11), Retired},
		{"active, 11 of 20 weak", Source{State: Active, Since: since}, judgedOf(since, 20, 11), Retired},
		{"on probation, 10 of 20 weak, active by its brief", Source{State: Probation, Since: since}, judgedOf(since, 20, 10), Active},
		{"active, 19 of 19 weak", Source{State: Active, Since: since}, judgedOf(since, 19, 19), Active},
		{"active, 20 weak before its time", Source{State: Active, Since: since}, judgedOf(since.Add(-48*time.Hour), 20, 20), Active},
		{"a quiet kind, 20 of 20 weak", Source{State: Active, Kind: KindData, Since: since}, judgedOf(since, 20, 20), Active},
		{"paused, 20 of 20 weak", Source{State: Paused, Since: since}, judgedOf(since, 20, 20), Paused},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := c.src
			src.ID = 7
			d := &Data{Sources: []*Source{&src}}
			counts := map[int64]SourceCount{7: {InBriefs: 1, Last: now.Add(-time.Hour), Judged: c.judged}}
			moved := d.Age(now, counts, daily(now, 30), func(k SourceKind) bool { return k == KindData }, nil)
			if src.State != c.want {
				t.Fatalf("state %s, want %s", src.State, c.want)
			}
			if c.want != Retired {
				return
			}
			if len(moved) != 1 || !src.Since.Equal(now) || src.Why != "11 of its last 20 stories were not Ethereum or scored lowest" {
				t.Errorf("moved %d, since %v, why %q", len(moved), src.Since, src.Why)
			}
		})
	}
}

// A source of mostly weak stories is a news wire: one of a free kind
// becomes a wire, read for its links, and one that costs money to read
// is retired. A wire stays one while it links somewhere, and one whose
// 20 items or more since it became a wire link nowhere is retired, see
// docs/decisions/2026-12-15-news-wires-read-for-their-links.md.
func TestAWeakSourceBecomesAWire(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	since := now.Add(-5 * 24 * time.Hour)
	gave := func(t time.Time, n, out int) []Gave {
		var g []Gave
		for i := range n {
			g = append(g, Gave{At: t.Add(time.Duration(i+1) * time.Minute), Out: i < out})
		}
		return g
	}
	cases := []struct {
		name  string
		src   Source
		count SourceCount
		want  SourceState
		why   string
	}{
		{"a feed, 11 of 20 weak", Source{State: Active, Kind: KindFeed, Since: since}, SourceCount{Judged: judgedOf(since, 20, 11)}, Wire,
			"11 of its last 20 stories were not Ethereum or scored lowest, so its links are followed instead"},
		{"an X account, 11 of 20 weak", Source{State: Probation, Kind: KindX, Since: since}, SourceCount{Judged: judgedOf(since, 20, 11)}, Retired,
			"11 of its last 20 stories were not Ethereum or scored lowest"},
		{"a wire, 20 of 20 weak", Source{State: Wire, Kind: KindFeed, Since: since}, SourceCount{Judged: judgedOf(since, 20, 20), Gave: gave(since, 20, 1)}, Wire, ""},
		{"a wire, 20 items, none linking out", Source{State: Wire, Kind: KindFeed, Since: since}, SourceCount{Gave: gave(since, 20, 0)}, Retired,
			"None of its 20 items since it became a wire linked to another site"},
		{"a wire, 19 items, none linking out", Source{State: Wire, Kind: KindFeed, Since: since}, SourceCount{Gave: gave(since, 19, 0)}, Wire, ""},
		{"a wire, 20 items before it became one", Source{State: Wire, Kind: KindFeed, Since: since}, SourceCount{Gave: gave(since.Add(-time.Hour), 20, 0)}, Wire, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := c.src
			src.ID = 7
			d := &Data{Sources: []*Source{&src}}
			moved := d.Age(now, map[int64]SourceCount{7: c.count}, daily(now, 30), nil, func(k SourceKind) bool { return k != KindX })
			if src.State != c.want {
				t.Fatalf("state %s, want %s", src.State, c.want)
			}
			if c.want == c.src.State {
				if len(moved) != 0 {
					t.Errorf("moved %d, want none", len(moved))
				}
				return
			}
			if len(moved) != 1 || !src.Since.Equal(now) || src.Why != c.why {
				t.Errorf("moved %d, since %v, why %q", len(moved), src.Since, src.Why)
			}
		})
	}
	wire := Source{ID: 7, State: Wire, Since: since, Why: "a wire"}
	d := &Data{Sources: []*Source{&wire}}
	if _, after, err := d.Live(7, LifeBringBack, now); err != nil || after.State != Probation || after.Why != "" {
		t.Errorf("brought back %+v, %v, want on probation", after, err)
	}
}

// The user makes a source a wire by hand from any state they read it in,
// paused or retired too, with no why of the app's, and Undo puts it back
// as it was. A suggestion is not theirs yet, and a wire is one already.
func TestTheUserMakesASourceAWire(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	was := now.Add(-48 * time.Hour)
	for _, state := range []SourceState{Active, Probation, Paused, Retired} {
		t.Run(string(state), func(t *testing.T) {
			src := Source{ID: 3, State: state, Since: was, Why: "the app's why", Resumes: "tomorrow", Paused: was}
			d := &Data{Sources: []*Source{&src}}
			before, after, err := d.Live(3, LifeWire, now)
			if err != nil || after.State != Wire || !after.Since.Equal(now) || after.Why != "" || after.Resumes != "" || !after.Paused.IsZero() {
				t.Fatalf("made a wire %+v, %v", after, err)
			}
			if err := d.TakeBack(3, before, after); err != nil || src.State != state || !src.Since.Equal(was) || src.Why != "the app's why" {
				t.Errorf("taken back %+v, %v, want %s as it was", src, err, state)
			}
		})
	}
	for _, state := range []SourceState{Suggested, Wire} {
		t.Run(string(state)+" refused", func(t *testing.T) {
			d := &Data{Sources: []*Source{{ID: 3, State: state, Since: was}}}
			if _, _, err := d.Live(3, LifeWire, now); err == nil {
				t.Errorf("made a %s a wire", state)
			}
		})
	}
}

// A source on probation that reaches a brief stays, one that does not is
// retired after its 20 briefs, and an active one in none of 40 briefs
// goes back on probation. Days with no brief age nothing. What the user
// keeps by hand, suggested, paused or retired, the app never moves.
func TestASourceLivesByItsYield(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	// A brief each day, and briefs that stopped 60 days ago, a holiday.
	every, holiday := daily(now, 300), daily(now.Add(-60*day), 240)
	cases := []struct {
		name  string
		src   Source
		last  time.Time
		sent  []time.Time
		want  SourceState
		since bool
	}{
		{"on probation, in a brief since", Source{State: Probation, Since: now.Add(-10 * day)}, now.Add(-2 * day), every, Active, true},
		{"on probation, in a brief only before it began", Source{State: Probation, Since: now.Add(-10 * day)}, now.Add(-11 * day), every, Probation, false},
		{"on probation 19 briefs, in none", Source{State: Probation, Since: now.Add(-20*day + time.Hour)}, time.Time{}, every, Probation, false},
		{"on probation 20 briefs, in none", Source{State: Probation, Since: now.Add(-21*day + time.Hour)}, time.Time{}, every, Retired, true},
		{"on probation 50 days of holiday", Source{State: Probation, Since: now.Add(-50 * day)}, time.Time{}, holiday, Probation, false},
		{"active, in the 40th brief back", Source{State: Active, Since: now.Add(-200 * day)}, now.Add(-40 * day), every, Active, false},
		{"active, in the 41st brief back", Source{State: Active, Since: now.Add(-200 * day)}, now.Add(-41 * day), every, Probation, true},
		{"active, in a brief before 30 days of briefs and a holiday", Source{State: Active, Since: now.Add(-200 * day)}, now.Add(-90 * day), holiday, Active, false},
		{"active 39 briefs, never in one", Source{State: Active, Since: now.Add(-39*day - time.Hour)}, time.Time{}, every, Active, false},
		{"active from before Since was kept, added 41 days ago", Source{State: Active, Added: now.Add(-41 * day)}, time.Time{}, every, Probation, true},
		{"a quiet kind, active 41 briefs, never in one", Source{State: Active, Kind: KindData, Added: now.Add(-41 * day)}, time.Time{}, every, Active, false},
		{"suggested long ago", Source{State: Suggested, Since: now.Add(-300 * day)}, time.Time{}, every, Suggested, false},
		{"paused long ago", Source{State: Paused, Since: now.Add(-300 * day)}, time.Time{}, every, Paused, false},
		{"retired long ago", Source{State: Retired, Since: now.Add(-300 * day)}, time.Time{}, every, Retired, false},
		{"removed long ago", Source{State: Removed, Since: now.Add(-300 * day)}, time.Time{}, every, Removed, false},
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
			moved := d.Age(now, counts, c.sent, func(k SourceKind) bool { return k == KindData }, nil)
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

// The counts Age needs reach back to the brief before the last 40.
func TestQuietBeginsBeforeTheLastFortyBriefs(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	if !Quiet(daily(now, QuietBriefs)).IsZero() {
		t.Error("with 40 briefs the counts do not reach back to the first")
	}
	sent := daily(now, 100)
	if got := Quiet(sent); !got.Equal(sent[len(sent)-QuietBriefs-1]) {
		t.Errorf("quiet from %v", got)
	}
}

func TestTheUserMovesASource(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	began := now.Add(-5 * 24 * time.Hour)
	d := &Data{Sources: []*Source{
		{ID: 1, State: Suggested, Why: "Linked from 2 stories in briefs", Newest: &Newest{Title: "v1.2", At: now}},
		{ID: 2, State: Probation, Since: began},
		{ID: 3, State: Removed},
		{ID: 4, State: Retired, Why: "In no brief in its 30 days on probation"},
	}}
	before, after, err := d.Live(1, LifeAdd, now)
	if err != nil || before.State != Suggested || after.State != Probation || !after.Since.Equal(now) || after.Why != "" {
		t.Fatalf("add: %+v %+v %v", before, after, err)
	}
	if err := d.TakeBack(1, before, after); err != nil {
		t.Fatal(err)
	}
	if src := d.Source(1); src.State != Suggested || src.Why != before.Why || src.Newest == nil {
		t.Errorf("undoing an add gave %s %q %v, want the suggestion with its reason and newest item", src.State, src.Why, src.Newest)
	}
	if _, _, err := d.Live(2, LifePause, now); err != nil {
		t.Fatal(err)
	}
	src := d.Source(2)
	if src.State != Paused || src.Resumed() != Probation {
		t.Errorf("paused %s, resumes to %s, want back on probation", src.State, src.Resumed())
	}
	// Ten days paused do not count on probation: it has the 15 briefs it
	// had left when it was paused, of a brief each day.
	later := now.Add(10 * 24 * time.Hour)
	if _, _, err := d.Live(2, LifeResume, later); err != nil || src.State != Probation || src.Resumes != "" {
		t.Errorf("resumed %s, resumes %q, %v", src.State, src.Resumes, err)
	}
	if left := src.ProbationLeft(daily(later.Add(time.Hour), 60)); left != 15 {
		t.Errorf("%d briefs left on probation after a pause, want 15", left)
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
	if err := d.TakeBack(4, Source{State: Retired}, Source{State: Active}); err == nil {
		t.Error("an act was taken back on a source that has moved since")
	}
	if (Source{State: Paused}).Resumed() != Active {
		t.Error("a paused source whose state before is not known resumes as active")
	}
}

func TestProbationLeftCountsBriefs(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	sent := daily(now, 60)
	for _, c := range []struct {
		since time.Duration
		want  int
	}{{0, 20}, {time.Hour, 20}, {24*time.Hour + time.Hour, 19}, {19*24*time.Hour + time.Hour, 1}, {20*24*time.Hour + time.Hour, 0}, {40 * 24 * time.Hour, 0}} {
		src := Source{State: Probation, Since: now.Add(-c.since)}
		if got := src.ProbationLeft(sent); got != c.want {
			t.Errorf("on probation for %v: %d briefs left, want %d", c.since, got, c.want)
		}
	}
	if (Source{State: Active, Since: now}).ProbationLeft(sent) != 0 {
		t.Error("an active source has briefs of probation left")
	}
}

// An X account read for ProbationBriefs briefs that costs more than the
// average account and reached none of them is suggested for removal.
// One that reached a brief, one read for fewer briefs, or one that
// costs less, is not. Days with no brief age nothing, as on probation.
func TestACostlySourceThatYieldsNothingIsSuggestedForRemoval(t *testing.T) {
	now := time.Date(2027, 3, 20, 12, 0, 0, 0, time.UTC)
	old := now.Add(-(ProbationBriefs + 5) * 24 * time.Hour)
	sent := daily(now, ProbationBriefs)
	month := monthOf(now)
	x := func(id int64, micros int64, added time.Time) *Source {
		return &Source{ID: id, Kind: KindX, State: Active, Added: added, Spent: Spend{Month: month, Micros: micros}}
	}
	d := &Data{Sources: []*Source{
		x(1, 3_000_000, old),                       // costly, in no brief
		x(2, 3_000_000, old),                       // costly, in a brief
		x(3, 500_000, old),                         // cheap
		x(4, 3_000_000, now.Add(-10*24*time.Hour)), // read for 9 briefs
		{ID: 5, Kind: KindFeed, State: Active, Added: old},
		{ID: 6, Kind: KindX, State: Paused, Added: old, Spent: Spend{Month: month, Micros: 9_000_000}},
	}}
	got := d.Costly(now, map[int64]SourceCount{2: {InBriefs: 1}}, sent)
	if len(got) != 1 || !got[1] {
		t.Errorf("costly %v, want only 1", got)
	}
	// Read for a long time with one brief fewer is not judged yet.
	if got := d.Costly(now, nil, sent[1:]); len(got) != 0 {
		t.Errorf("costly %v after %d briefs", got, ProbationBriefs-1)
	}
	// Spent last month is not this month's cost.
	d.Sources[0].Spent.Month = monthOf(now.AddDate(0, -1, 0))
	if got := d.Costly(now, nil, sent); got[1] {
		t.Errorf("costly %v counted last month's spending", got)
	}
}

func TestAnUndoGivesASourceItsLifeBackAndIsALineOfItsOwn(t *testing.T) {
	s, _, c := open(t)
	if err := s.Update(func(d *Data) error {
		d.Sources = append(d.Sources, &Source{ID: d.NewID(), Kind: KindFeed, Address: "https://a.example/feed", State: Suggested, Why: "Linked from 2 stories in briefs",
			Newest: &Newest{Title: "v1.2", At: c.now()}})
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
		if src := d.Source(1); src.State != Suggested || src.Why != before.Why || src.Newest == nil {
			t.Errorf("after the undo %s %q %v, want suggested with its reason and its latest post", src.State, src.Why, src.Newest)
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

// A source the app suggests removing for its cost whose suggestion the
// user removes is not suggested again for ProbationBriefs briefs, the
// time of probation, and is judged again after them. Keep is undone like
// any act on its life, through the log.
func TestAKeptSourceIsNotSuggestedForRemovalAgainForAProbation(t *testing.T) {
	s, _, c := open(t)
	now := c.now()
	if err := s.Update(func(d *Data) error {
		for range 2 {
			d.Sources = append(d.Sources, &Source{ID: d.NewID(), Kind: KindX, Address: "a", State: Active, Added: now.Add(-(ProbationBriefs + 5) * 24 * time.Hour)})
		}
		d.Sources[0].Spent = Spend{Month: monthOf(now), Micros: 3_000_000}
		d.Sources[1].Spent = Spend{Month: monthOf(now), Micros: 500_000}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// briefs is n briefs sent after now, a minute apart.
	briefs := func(n int) (sent []time.Time) {
		for i := range n {
			sent = append(sent, now.Add(time.Duration(i+1)*time.Minute))
		}
		return sent
	}
	// The account was read for a probation before now.
	proven := daily(now, ProbationBriefs)
	costly := func(sent []time.Time) (got bool) {
		s.Read(func(d *Data) { got = d.Costly(now, nil, append(slices.Clone(proven), sent...))[1] })
		return got
	}
	if !costly(nil) {
		t.Fatal("the costlier account is not suggested for removal")
	}
	var before, after Source
	if err := s.Update(func(d *Data) (err error) {
		before, after, err = d.Live(1, LifeKeep, now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if costly(briefs(ProbationBriefs - 1)) {
		t.Errorf("a kept account is suggested for removal again after %d briefs", ProbationBriefs-1)
	}
	if !costly(briefs(ProbationBriefs)) {
		t.Errorf("a kept account is not judged again after %d briefs", ProbationBriefs)
	}
	if _, err := s.Decisions().Append(Decision{Act: ActSource, Source: 1, Before: before.Logged(), After: after.Logged()}); err != nil {
		t.Fatal(err)
	}
	if err := s.UndoLife(1); err != nil {
		t.Fatal(err)
	}
	if !costly(nil) {
		t.Error("Undo did not bring the suggestion back")
	}
}

// A suggestion's latest post is only for Suggested to show, so Age lets
// it go once the source is no longer suggested, and keeps it while it is.
func TestAgeLetsTheLatestPostOfASourceTakenInGo(t *testing.T) {
	now := time.Date(2027, 3, 20, 12, 0, 0, 0, time.UTC)
	post := &Newest{Title: "v1.2", At: now}
	d := &Data{Sources: []*Source{
		{ID: 1, State: Suggested, Newest: post},
		{ID: 2, State: Probation, Since: now, Newest: post},
	}}
	d.Age(now, nil, nil, nil, nil)
	if d.Sources[0].Newest == nil || d.Sources[1].Newest != nil {
		t.Errorf("after Age the suggestion's post is %v and the added source's %v, want kept and gone", d.Sources[0].Newest, d.Sources[1].Newest)
	}
}
