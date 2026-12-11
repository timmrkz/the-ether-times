package main

import (
	"maps"
	"testing"
)

func TestShortcutsChosenInSettingsAreKeptAndGivenBack(t *testing.T) {
	s := &EtherTimes{store: memoryStore()}
	if got := s.Shortcuts(); len(got) != 0 {
		t.Fatalf("before any is chosen the shortcuts are %v", got)
	}
	got, err := s.SetShortcuts(map[string]string{"reject": "j", "next": ""})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"reject": "j", "next": ""}
	if !maps.Equal(got, want) || !maps.Equal(s.Shortcuts(), want) {
		t.Fatalf("after J went to Reject the shortcuts are %v and %v, want %v", got, s.Shortcuts(), want)
	}
	if _, err := s.SetShortcuts(map[string]string{"reject": "j", "next": "j"}); err == nil {
		t.Fatal("one key was kept for two acts")
	}
	if !maps.Equal(s.Shortcuts(), want) {
		t.Fatalf("a refused change left the shortcuts as %v, want %v", s.Shortcuts(), want)
	}
	if got, err := s.SetShortcuts(map[string]string{}); err != nil || len(got) != 0 {
		t.Fatalf("Restore defaults left %v, %v", got, err)
	}
}
