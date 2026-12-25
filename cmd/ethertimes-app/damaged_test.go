package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	istore "ethertimes/internal/store"
)

// An old brief cut short and a wrong byte in the first line of the decision
// log cost a Collect, Today, Undo and Publish nothing, whether the app finds
// them as it starts or had read both before, and the user is told of the
// brief once. Before, each of the two stopped all of it, issue 560.
func TestADamagedFileStopsNothing(t *testing.T) {
	for name, readBefore := range map[string]bool{"found as the app starts": false, "damaged while the app runs": true} {
		t.Run(name, func(t *testing.T) {
			s, idle, _ := todayWith(t)
			files := s.store.files
			// The app as it ran four days before.
			then, err := istore.Open(files, "/app", func() time.Time { return testNow.AddDate(0, 0, -4) })
			if err != nil {
				t.Fatal(err)
			}
			old, err := then.OpenBrief(then.Now())
			if err != nil {
				t.Fatal(err)
			}
			if err := then.UpdateBrief(old.ID, func(b *istore.Brief) error { b.Step = istore.StepSent; return nil }); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if _, err := then.Decisions().Append(istore.Decision{Act: istore.ActNote, Brief: old.ID}); err != nil {
					t.Fatal(err)
				}
			}
			if readBefore {
				if _, err := s.store.data.Brief(old.ID); err != nil {
					t.Fatal(err)
				}
				if _, err := s.store.data.Decisions().All(); err != nil {
					t.Fatal(err)
				}
			}
			for path, damage := range map[string]func([]byte) []byte{
				"/app/briefs/" + old.ID + "/brief.json": func(raw []byte) []byte { return raw[:len(raw)/2] },
				"/app/decisions.jsonl":                  func(raw []byte) []byte { raw[0] = 'x'; return raw },
			} {
				raw, err := afero.ReadFile(files, path)
				if err != nil {
					t.Fatal(err)
				}
				if err := afero.WriteFile(files, path, damage(raw), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var toasts []string
			s.damage.tell = func(text string) { toasts = append(toasts, text) }
			s.store.data.HearDamage(s.damage.heard)
			ghost := &fakeGhost{}
			s.service = ghost
			emailing(t, s)
			s.getLink = func(context.Context, string) error { return nil }

			collected(t, s, idle)
			td, err := s.Today()
			if err != nil || len(td.InBrief) == 0 {
				t.Fatalf("Today has %d stories in the brief, %v", len(td.InBrief), err)
			}
			if _, err := s.Accept(td.InBrief[0].ID); err != nil {
				t.Errorf("Done answered %v", err)
			}
			if _, err := s.UndoAct(); err != nil {
				t.Errorf("Undo answered %v", err)
			}
			if _, err := s.Publish("", seen(t, s)); err != nil || ghost.sends != 1 {
				t.Errorf("Publish answered %v and Ghost sent %d", err, ghost.sends)
			}
			if len(toasts) != 1 || !strings.HasPrefix(toasts[0], "The brief of 12 December 2026 is damaged") {
				t.Errorf("the user was told %q, want the brief of 12 December once", toasts)
			}
		})
	}
}

// The brief Today shows is damaged as the app starts. Today shows the one
// before it at the first ask, and what was found before the window listened
// is said once it does.
func TestTodayShowsTheBriefBeforeADamagedOne(t *testing.T) {
	s, _, _ := todayWith(t)
	var ids []string
	for _, day := range []int{-2, -1} {
		b, err := s.store.data.NewBrief(testNow.AddDate(0, 0, day), testNow.AddDate(0, 0, day-1))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
	}
	if err := afero.WriteFile(s.store.files, "/app/briefs/"+ids[1]+"/brief.json", []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var toasts []string
	s.damage.tell = func(text string) { toasts = append(toasts, text) }
	s.store.data.HearDamage(s.damage.heard)
	if _, err := s.store.data.Brief(ids[1]); err == nil {
		t.Fatal("a damaged brief was read")
	}
	if len(toasts) != 0 {
		t.Errorf("told a window that does not listen yet: %q", toasts)
	}
	for range 2 {
		td, err := s.Today()
		if err != nil || td.Brief != ids[0] {
			t.Fatalf("Today shows %q, %v, want %s", td.Brief, err, ids[0])
		}
	}
	if len(toasts) != 1 {
		t.Errorf("told %q, want the brief once", toasts)
	}
	if ids, _ := s.store.data.EveryBrief(); !slices.Contains(ids, ids[1]) {
		t.Errorf("a report would not carry it, only %v", ids)
	}
}
