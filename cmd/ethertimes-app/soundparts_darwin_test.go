package main

import "testing"

// Every Mac has audio parts of its own, so one that names none was asked for
// the wrong thing, as in the user's log of 27 December 2026, and the log could
// not tell whether macOS had answered at all.
func TestTheMacNamesItsAudioParts(t *testing.T) {
	t.Parallel()
	if got := askSounds(); got <= 0 {
		t.Errorf("macOS named %d audio parts, want some", got)
	}
}
