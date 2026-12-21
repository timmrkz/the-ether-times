package store

import (
	"slices"
	"testing"
)

// The research a Relaunch ended is marked on its stories, outlives the
// app's quitting, and is given back once, in the brief's order, as the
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
	marks := map[string]Resume{"c": {Taken: true, ByApp: true}, "a": {}, "gone": {}}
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
	if !slices.Equal(ids, []string{"a", "c"}) || !slices.Equal(got, []Resume{{}, {Taken: true, ByApp: true}}) {
		t.Errorf("given %v %+v, want a, then c the app's own", ids, got)
	}
	ids, _, err = reopened.TakeResumes(b.ID)
	if err != nil || len(ids) != 0 {
		t.Errorf("given again %v %v, want nothing", ids, err)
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
