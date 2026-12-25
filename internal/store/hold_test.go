package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Issue 220: while Publish holds a brief, no act reaches it, Reject and
// Queue through UpdateUnsent as much as the rest through UpdateOpen, and
// work in the background takes the refusal for a brief that went out.
// Released, the brief takes acts again.
func TestAHeldBriefTakesNoAct(t *testing.T) {
	s, _, c := open(t)
	b, err := s.OpenBrief(c.now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	release, err := s.Hold(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Hold(b.ID); !errors.Is(err, ErrSending) {
		t.Fatalf("a second hold answered %v, want ErrSending", err)
	}
	act := func(*Brief) error { return nil }
	for name, update := range map[string]func(string, func(*Brief) error) error{"UpdateOpen": s.UpdateOpen, "UpdateUnsent": s.UpdateUnsent} {
		err := update(b.ID, act)
		if !errors.Is(err, ErrSending) || !errors.Is(err, ErrOut) {
			t.Errorf("%s on a held brief answered %v, want ErrSending, an ErrOut", name, err)
		}
	}
	release()
	for name, update := range map[string]func(string, func(*Brief) error) error{"UpdateOpen": s.UpdateOpen, "UpdateUnsent": s.UpdateUnsent} {
		if err := update(b.ID, act); err != nil {
			t.Errorf("%s on a brief released answered %v", name, err)
		}
	}
}

// Issue 563: work refused while Publish sends its brief is run again once
// the send has its answer, on a brief open again and on one that went
// out. The refusal is one of the send also once the brief says it is on
// its way, since that send may still fail.
func TestWorkGoesOnAfterTheSend(t *testing.T) {
	for _, c := range []struct {
		name string
		step string
		want error
	}{
		{"the send failed", StepDraft, nil},
		{"it went out", StepSent, ErrOut},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, _, now := open(t)
			b, err := s.OpenBrief(now.now())
			if err != nil {
				t.Fatal(err)
			}
			step := func(to string) {
				t.Helper()
				if err := s.UpdateBrief(b.ID, func(b *Brief) error { b.Step = to; return nil }); err != nil {
					t.Fatal(err)
				}
			}
			release, err := s.Hold(b.ID)
			if err != nil {
				t.Fatal(err)
			}
			step(StepSending)
			var tries []error
			err = AfterSend(t.Context(), func() error {
				err := s.UpdateOpen(b.ID, func(*Brief) error { return nil })
				if tries = append(tries, err); len(tries) == 1 {
					// The send gets its answer while the work waits.
					step(c.step)
					release()
				}
				return err
			})
			if len(tries) != 2 || !errors.Is(tries[0], ErrSending) {
				t.Fatalf("the work was answered %v, want ErrSending and once more", tries)
			}
			if !errors.Is(err, c.want) || errors.Is(err, ErrSending) {
				t.Errorf("after the send the work was answered %v, want %v", err, c.want)
			}
		})
	}
}

// Work that waits for a send ends with its context, and a refusal that is
// no send's is never waited for.
func TestAfterSendWaitsForASendAlone(t *testing.T) {
	s, _, now := open(t)
	b, err := s.OpenBrief(now.now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Hold(b.ID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := AfterSend(ctx, func() error { return s.Free(b.ID) }); !errors.Is(err, context.Canceled) {
		t.Errorf("work stopped while it waited was answered %v, want context.Canceled", err)
	}
	for _, refused := range []error{ErrOut, ErrSending, ErrEarlier, nil} {
		tries := 0
		if err := AfterSend(t.Context(), func() error { tries++; return refused }); tries != 1 || err != refused { //nolint:errorlint // the very error comes back
			t.Errorf("work answered %v ran %d times and ended with %v, want once with the same", refused, tries, err)
		}
	}
}

// Issue 563: a collection cannot tell which brief it adds to while the
// newest is being sent. Taken for one that went out, it was followed by the
// next brief, and one whose send then failed could never be sent.
func TestNoBriefBeginsWhileTheLastIsBeingSent(t *testing.T) {
	s, _, now := open(t)
	b, err := s.OpenBrief(now.now())
	if err != nil {
		t.Fatal(err)
	}
	release, err := s.Hold(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	step := func(to string) {
		t.Helper()
		if err := s.UpdateBrief(b.ID, func(b *Brief) error { b.Step = to; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	step(StepSending)
	if _, opened, err := s.BriefToCollect(now.now()); opened || !errors.Is(err, ErrSending) {
		t.Fatalf("a collection during the send opened a brief %v, %v, want ErrSending", opened, err)
	}
	step(StepDraft)
	release()
	if got, opened, err := s.BriefToCollect(now.now()); err != nil || opened || got.ID != b.ID {
		t.Errorf("a collection after the send failed got %s, opened %v, %v, want %s", got.ID, opened, err, b.ID)
	}
}
