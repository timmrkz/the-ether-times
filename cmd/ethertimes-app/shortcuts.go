package main

import istore "ethertimes/internal/store"

// Shortcuts are the keys chosen in Settings in place of the ones Today's
// acts came with, act to key, see store.SetShortcuts. The acts and their
// own keys are the window's, frontend/src/lib/shortcuts.ts.
func (s *EtherTimes) Shortcuts() map[string]string {
	var keys map[string]string
	s.store.data.Read(func(d *istore.Data) { keys = d.ShortcutsChosen() })
	return keys
}

// SetShortcuts keeps the keys chosen, all of them at once, and gives back
// what is kept. A key that moved from one act to another, which leaves
// that one with none, moves in one write, and an empty map gives every
// act its own key back.
func (s *EtherTimes) SetShortcuts(keys map[string]string) (map[string]string, error) {
	if err := s.store.data.Update(func(d *istore.Data) error { return d.SetShortcuts(keys) }); err != nil {
		return nil, err
	}
	return s.Shortcuts(), nil
}
