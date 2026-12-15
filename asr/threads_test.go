package asr

import "testing"

// The one copy hears with the threads measured to help it.
func TestThreadsFollowTheMachine(t *testing.T) {
	for _, c := range []struct {
		name    string
		m       Machine
		threads int
	}{
		// Measured: one copy heard fastest on the 8 performance cores.
		{"M2 Max", Machine{Cores: 12, Fast: 8}, 8},
		{"M1, 4 performance cores", Machine{Cores: 8, Fast: 4}, 4},
		// Where the system does not tell the cores apart, every core.
		{"M1 runner, 3 cores", Machine{Cores: 3}, 3},
		{"cloud, 4 cores", Machine{Cores: 4}, 4},
		// Never more threads than measured, never a machine with none.
		{"a big one", Machine{Cores: 32, Fast: 24}, 8},
		{"nothing known", Machine{}, 1},
	} {
		if got := Threads(c.m); got != c.threads {
			t.Errorf("%s: %d threads, want %d", c.name, got, c.threads)
		}
	}
}
