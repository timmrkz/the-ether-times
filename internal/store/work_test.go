package store

import (
	"errors"
	"testing"
	"time"
)

// drafted is what work on a story writes: a draft of it.
func drafted(id string) func(b *Brief) error {
	return func(b *Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == id {
				b.Stories[i].Drafts = append(b.Stories[i].Drafts, Draft{Headline: "found", Blurb: "It was found."})
			}
		}
		return nil
	}
}

// draftsOf is how many drafts story id of brief has, -1 when the brief
// does not hold it.
func draftsOf(t *testing.T, s *Store, brief, id string) int {
	t.Helper()
	b, err := s.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range b.Stories {
		if st.ID == id {
			return len(st.Drafts)
		}
	}
	return -1
}

// queuedBrief is a brief with one story in it and one queued.
func queuedBrief(t *testing.T, s *Store, now time.Time) Brief {
	t.Helper()
	b, err := s.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateOpen(b.ID, func(b *Brief) error {
		b.Stories = []Story{
			{ID: "told", State: StateBrief, Drafts: []Draft{{Headline: "Told", Blurb: "It is told."}}},
			{ID: "waiting", State: StateQueued},
		}
		b.Order = []string{"told"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return b
}

// Work on a story writes to it while its brief is sent and once it is,
// for a story the brief does not send, and never for one it does: what
// goes out stays as it is, issue 494.
func TestWorkReachesAStoryItsBriefDidNotSend(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		sent    func(t *testing.T, s *Store, brief string)
		refused error
	}{
		"going out": {func(t *testing.T, s *Store, brief string) {
			if _, err := s.Hold(brief); err != nil {
				t.Fatal(err)
			}
		}, ErrSending},
		"gone out": {func(t *testing.T, s *Store, brief string) {
			if err := s.UpdateBrief(brief, func(b *Brief) error { b.Step = StepSent; return nil }); err != nil {
				t.Fatal(err)
			}
		}, ErrOut},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, _, c0 := open(t)
			b := queuedBrief(t, s, c0.now())
			c.sent(t, s, b.ID)
			if err := s.UpdateWork(b.ID, "waiting", drafted("waiting")); err != nil {
				t.Errorf("work on the queued story answered %v", err)
			}
			if err := s.UpdateWork(b.ID, "told", drafted("told")); !errors.Is(err, c.refused) {
				t.Errorf("work on the story sent answered %v, want %v", err, c.refused)
			}
			if w, to := draftsOf(t, s, b.ID, "waiting"), draftsOf(t, s, b.ID, "told"); w != 1 || to != 1 {
				t.Errorf("the queued story has %d drafts and the one sent %d, want 1 and its own 1", w, to)
			}
		})
	}
}

// A story queued goes with every next brief, and so does the work on it,
// however many began since. A story that stayed on its day takes no work
// once the next brief began.
func TestWorkFollowsAStoryIntoTheNextBriefs(t *testing.T) {
	t.Parallel()
	s, _, c := open(t)
	first := queuedBrief(t, s, c.now())
	last := first
	for day := 1; day <= 2; day++ {
		next, err := s.OpenBrief(c.now().AddDate(0, 0, day))
		if err != nil || next.ID == last.ID {
			t.Fatalf("day %d opened %s, %v", day, next.ID, err)
		}
		last = next
	}
	if got := s.Home(first.ID, "waiting"); got != last.ID {
		t.Errorf("the queued story is in %s, want %s", got, last.ID)
	}
	if got := s.Home(first.ID, "told"); got != first.ID {
		t.Errorf("the story of the first brief is in %s, want it where it was", got)
	}
	var on string
	if err := s.UpdateWork(first.ID, "waiting", func(b *Brief) error { on = b.ID; return drafted("waiting")(b) }); err != nil {
		t.Fatal(err)
	}
	if on != last.ID || draftsOf(t, s, last.ID, "waiting") != 1 || draftsOf(t, s, first.ID, "waiting") != 0 {
		t.Errorf("the work wrote to %s, want the story in %s alone", on, last.ID)
	}
	if err := s.UpdateWork(first.ID, "told", drafted("told")); !errors.Is(err, ErrEarlier) {
		t.Errorf("work on a story that stayed on its day answered %v, want ErrEarlier", err)
	}
}
