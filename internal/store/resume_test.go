package store

import (
	"slices"
	"testing"
)

// The research a Relaunch ended is marked on its stories, outlives the
// app's quitting, and is given back once, in the order it was begun, as the
// app comes back, issue 392. A story removed meanwhile is left out.
func TestResearchARelaunchEndedIsGivenBackOnce(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateOpen(b.ID, func(b *Brief) error {
		b.Stories = []Story{{ID: "a"}, {ID: "b"}, {ID: "c"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	marks := map[string]Resume{"c": {Taken: true, ByApp: true, Nth: 2}, "a": {Nth: 3}, "gone": {}}
	if err := s.MarkResume(b.ID, marks); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	ids, got, err := reopened.TakeResumes(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, []string{"c", "a"}) || !slices.Equal(got, []Resume{{Taken: true, ByApp: true, Nth: 2}, {Nth: 3}}) {
		t.Errorf("given %v %+v, want c the app's own, then a", ids, got)
	}
	ids, _, err = reopened.TakeResumes(b.ID)
	if err != nil || len(ids) != 0 {
		t.Errorf("given again %v %v, want nothing", ids, err)
	}
}

// Stories taken in one after another while something the app needs is missing
// are researched in that order, and after those marked before them.
func TestResearchThatWaitedKeepsItsOrder(t *testing.T) {
	t.Parallel()
	s, _, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateOpen(b.ID, func(b *Brief) error {
		b.Stories = []Story{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, marks := range []map[string]Resume{{"d": {Nth: 1}}, {"c": {Waited: true, Nth: 1}}, {"b": {Waited: true, Nth: 1}, "a": {Waited: true, Nth: 2}}} {
		if err := s.MarkResume(b.ID, marks); err != nil {
			t.Fatal(err)
		}
	}
	if ids, _, err := s.TakeResumes(b.ID); err != nil || !slices.Equal(ids, []string{"d", "c", "b", "a"}) {
		t.Errorf("given %v, %v, want them as they were taken in", ids, err)
	}
}

// A brief that went out has no research to start again, and asking
// is no failure: every start after Publish asks.
func TestABriefThatWentOutGivesNoResearchBack(t *testing.T) {
	t.Parallel()
	s, _, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBrief(b.ID, func(b *Brief) error {
		b.Stories = []Story{{ID: "a"}}
		b.Order = []string{"a"}
		b.Step = StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if ids, _, err := s.TakeResumes(b.ID); err != nil || len(ids) != 0 {
		t.Errorf("a brief that went out gave %v, %v, want nothing", ids, err)
	}
}

// Research a Relaunch ends on a story in Queued starts again after its
// brief went out too, issue 494, also from the next brief, which takes
// the story on with its mark. The story sent is left out.
func TestResearchOfAQueuedStoryIsGivenBackAfterItsBriefWentOut(t *testing.T) {
	t.Parallel()
	for _, next := range []bool{false, true} {
		s, _, c := open(t)
		b := queuedBrief(t, s, c.now())
		out := func() {
			if err := s.UpdateBrief(b.ID, func(b *Brief) error { b.Step = StepSent; return nil }); err != nil {
				t.Fatal(err)
			}
		}
		// The mark is made while Publish still sends it, or after.
		if next {
			release, err := s.Hold(b.ID)
			if err != nil {
				t.Fatal(err)
			}
			sent := out
			out = func() {
				sent()
				release()
			}
		} else {
			out()
		}
		if err := s.MarkResume(b.ID, map[string]Resume{"told": {}, "waiting": {Taken: true}}); err != nil {
			t.Fatal(err)
		}
		if next {
			out()
		}
		if next {
			var err error
			if b, err = s.OpenBrief(c.now().AddDate(0, 0, 1)); err != nil {
				t.Fatal(err)
			}
		}
		ids, got, err := s.TakeResumes(b.ID)
		if err != nil || !slices.Equal(ids, []string{"waiting"}) || !slices.Equal(got, []Resume{{Taken: true}}) {
			t.Errorf("next brief %v: given %v %+v, %v, want the queued story", next, ids, got, err)
		}
	}
}
