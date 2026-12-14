package stories

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A finding, a number that stands out in a dashboard's series, is judged
// with its series a week at a time, and the judge is asked whether it is
// a turn in Ethereum's own history, see
// docs/decisions/2026-12-12-stories-told-by-numbers.md.
func TestTheJudgeReadsAFindingWithItsSeries(t *testing.T) {
	values := make([]float64, 15)
	for i := range values {
		values[i] = 70e9 + float64(i)*1e9
	}
	first := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	finding := store.Item{ID: "f", Kind: "finding", Author: "DeFi TVL on Ethereum", URL: "https://defillama.com/chain/ethereum",
		Title: "DeFi TVL on Ethereum up 20 % in a week", Text: "DeFi TVL on Ethereum was $84 billion on 10 December 2026.",
		Series: &store.Series{Unit: "usd", First: first, Values: values}}
	news := store.Item{ID: "n", Kind: "post", URL: "https://x.com/a/status/1", Text: "TVL is up"}
	items := map[string]store.Item{"f": finding, "n": news}
	today := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)

	ask := JudgeAsk(store.Story{ID: "s", Items: []string{"f"}}, "The brief.", "", Ran{}, "", today, items, nil)
	want := "\nThe series of the newest finding. Its value each week from 26 November 2026: $70.0B, $77.0B, $84.0B.\n"
	if !strings.Contains(ask.User, want) {
		t.Errorf("the judge reads\n%s\nwant the series a week at a time, ending on the finding's day:\n%s", ask.User, want)
	}
	if !strings.Contains(ask.User, findingAsk) {
		t.Errorf("the judge is not asked whether the finding is a turn in Ethereum's history:\n%s", ask.User)
	}

	// A story with an older finding of the series reads only the
	// newest one's series.
	older := finding
	older.ID, older.At = "o", finding.At.AddDate(0, 0, -3)
	older.Series = &store.Series{Unit: "usd", First: first, Values: values[:8]}
	items["o"] = older
	ask = JudgeAsk(store.Story{ID: "s", Items: []string{"o", "f"}}, "The brief.", "", Ran{}, "", today, items, nil)
	if n := strings.Count(ask.User, "each week"); n != 1 || !strings.Contains(ask.User, want) {
		t.Errorf("the judge reads %d series, want the newest finding's once:\n%s", n, ask.User)
	}

	// The drafts word what Go found and read no series to work a
	// number out of.
	draft := DraftAsk(store.Story{ID: "s", Items: []string{"f"}}, "", "", "", Angles[:2], 50, today, items, nil, "", nil)
	if strings.Contains(draft.User+draft.System, "each week") {
		t.Errorf("the drafts read the series:\n%s", draft.User)
	}

	// A finding from a ranking has no series, and is asked of as a
	// finding all the same.
	items["r"] = store.Item{ID: "r", Kind: "finding", Place: "fees-list//Morpho", Title: "Morpho climbs to 4th in fees paid on Ethereum, from 9th"}
	ask = JudgeAsk(store.Story{ID: "s", Items: []string{"r"}}, "The brief.", "", Ran{}, "", today, items, nil)
	if !strings.Contains(ask.User, findingAsk) || strings.Contains(ask.User, "each week") {
		t.Errorf("a finding from a ranking is asked of as:\n%s", ask.User)
	}

	// A story of news alone reads as it did before findings, so no
	// story judged before is judged again.
	ask = JudgeAsk(store.Story{ID: "s", Items: []string{"n"}}, "The brief.", "", Ran{}, "", today, items, nil)
	if strings.Contains(ask.User, findingAsk) || strings.Contains(ask.User, "each week") {
		t.Errorf("a story without a finding is asked of one:\n%s", ask.User)
	}
}

func TestNumbersAreShortForTheJudge(t *testing.T) {
	for _, c := range []struct {
		v    float64
		unit string
		want string
	}{
		{71_234_000_000, "usd", "$71.2B"},
		{1_420_000, "count", "1.42M"},
		{542_982, "count", "543K"},
		{3.5, "count", "3.50"},
		{-2_500_000_000_000, "usd", "-$2.50T"},
	} {
		if got := short(c.v, c.unit); got != c.want {
			t.Errorf("short(%v, %s) = %s, want %s", c.v, c.unit, got, c.want)
		}
	}
}
