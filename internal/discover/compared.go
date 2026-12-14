package discover

import (
	"ethertimes/internal/store"
)

// The one comparison of Find sources, which the user asked for on 13
// December 2026 before the model's searches ship, see
// docs/decisions/2026-12-13-the-model-in-find-sources.md. The first run
// with the model asks up to MaxCompared stories both ways: with the
// opening the model writes, its pages judged and its sites read, and
// with the story's headline, the earliest page taken unread, as before.
// Suggested does not say which search found a source, so the user judges
// each on its own, and the line under Find sources counts what they
// added of each, see store.Data.Comparison. It counts only from a run
// that asked it whole, see Find. It runs once, and goes with the next
// step of the engine once the user has judged it.

// MaxCompared is how many stories the comparison asks both ways, about
// 40 searches, near 40 cents.
const MaxCompared = 20

// compareAsk is ask with every story asked both ways.
func compareAsk(ask []asking) []asking {
	for i := range ask {
		ask[i].compare = true
	}
	return ask
}

// bothWays is what a source found by the comparison's searches a and b
// was found by: both when they differ and neither is none.
func bothWays(a, b string) string {
	switch {
	case a == "" || a == b:
		return b
	case b == "":
		return a
	}
	return store.CompareBoth
}
