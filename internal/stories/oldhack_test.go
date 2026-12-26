package stories

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A post that tells a listed hack is matched by what was hit and what was
// taken together. By one of them alone nearly every match was another hack.
func TestAnOldHackIsFoundByNameAndLoss(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	listed := []ListedHack{
		{Name: "Truebit", On: time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC), Lost: 26_440_000, Page: "https://defillama.com/protocol/truebit"},
		{Name: "Initia", On: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC), Lost: 3_500_000},
		{Name: "Save", On: time.Date(2022, 11, 1, 0, 0, 0, 0, time.UTC), Lost: 1_030_000},
		{Name: "Unknown", On: time.Date(2022, 11, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range []struct {
		title, text string
		found       bool
	}{
		{"A hacker drained $26 million from Truebit", "", true},
		{"Truebit hacked", "The attacker took $26.44M in ETH.", true},
		{"Truebit hacked again", "The attacker took $2 million.", false},
		{"Truebit falls 26 % after a hack", "", false},
		{"Truebitter hacked for $26 million", "", false},
		{"Fourteen attacks in four days", "Among them Truebit, for $26 million.", false},
		{"Initia loses $3.5 million", "", false},
		{"Users save $1.03 million from a hack", "", false},
	} {
		got := OldHacks(store.Item{Title: c.title, Text: c.text}, listed, now)
		if len(got) > 1 || (len(got) == 1) != c.found {
			t.Errorf("%q finds %+v, want one %t", c.title, got, c.found)
		}
		if c.found && (got[0].Page != listed[0].Page || !strings.Contains(got[0].Quote, "8 January 2026")) {
			t.Errorf("%q finds %+v, want the day and the page of the list", c.title, got[0])
		}
	}
}
