package stories

import (
	"testing"
	"time"
)

// A question about a day is asked of that day, though it hardly ever writes the
// year, and of none still to come.
func TestTheDaysAQuestionAsksAbout(t *testing.T) {
	t.Parallel()
	now := on("2026-01-10").Add(12 * time.Hour)
	for question, want := range map[string][2]string{
		"How many transactions does it have?":              {"", ""},
		"How much was traded on 5 January?":                {"", "2026-01-05"},
		"How much was traded on 5 December?":               {"", "2025-12-05"},
		"How much came in since Jan 3?":                    {"2026-01-03", ""},
		"How did it get from 1 December to 5 January?":     {"2025-12-01", "2026-01-05"},
		"What moved it on 3 March 2025?":                   {"", "2025-03-03"},
		"Will it launch on 20 January 2026 as they said?":  {"", ""},
		"What did it hold from 2025-11-02 to 2025-11-09 ?": {"2025-11-02", "2025-11-09"},
	} {
		from, to := DaysAsked(question, now)
		day := func(d time.Time) string {
			if d.IsZero() {
				return ""
			}
			return d.Format("2006-01-02")
		}
		if day(from) != want[0] || day(to) != want[1] {
			t.Errorf("%q asks about %q to %q, want %q", question, day(from), day(to), want)
		}
	}
}
