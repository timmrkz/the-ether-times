package store

import (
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
