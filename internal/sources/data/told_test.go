package data

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A finding's series is told in sentences of numbers worked out here:
// where it stands, its moves over a week, a month and a year, its year's
// highest and lowest, and when it last stood this low, the way a person
// told World Chain's fall on 13 December 2026.
func TestToldSaysTheNumbersOfASeries(t *testing.T) {
	first := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	values := make([]float64, 400)
	for i := range values {
		values[i] = 100_000
	}
	values[50] = 125_000
	values[20] = 1_500
	values[399-30] = 3_000
	values[399-7] = 2_600
	values[399] = 2_000
	got := Told("World Chain's daily active addresses", store.Series{Unit: Count, First: first, Values: values})
	for _, want := range []string{
		"On 4 January 2027, World Chain's daily active addresses stood at 2,000.",
		"That is 23 % lower than a week before, on 28 December 2026, when it stood at 2,600.",
		"That is 33 % lower than 30 days before, on 5 December 2026, when it stood at 3,000.",
		"That is 98 % lower than a year before, on 4 January 2026, when it stood at 100,000.",
		"Over the year to 4 January 2027, its highest was 125,000, on 20 January 2026, and its lowest 2,000, on 4 January 2027.",
		"It last stood this low on 21 December 2025.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("told:\n%s\nwant the line %q", got, want)
		}
	}
	if Told("short", store.Series{Unit: Count, First: first, Values: values[:5]}) != "" {
		t.Error("a series of five days was told")
	}
}
