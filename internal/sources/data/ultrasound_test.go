package data

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// ultrasoundAsOf is ultrasound.money's recorded answer as it was at
// now: its days up to the one now is in, which is the day so far.
func ultrasoundAsOf(t *testing.T, now time.Time) string {
	t.Helper()
	var v struct {
		Days []json.RawMessage `json:"since_burn"`
	}
	if err := json.Unmarshal(fixture(t, ultrasoundFees), &v); err != nil {
		t.Fatal(err)
	}
	var kept []json.RawMessage
	for _, d := range v.Days {
		var at struct {
			Timestamp time.Time `json:"timestamp"`
		}
		if err := json.Unmarshal(d, &at); err != nil {
			t.Fatal(err)
		}
		if at.Timestamp.After(now) {
			break
		}
		kept = append(kept, d)
	}
	b, err := json.Marshal(map[string]any{"since_burn": kept})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// readUltrasound reads ultrasound.money at noon on day of December
// 2026, for the brief whose window began a day before, from its answer
// as it was then.
func readUltrasound(t *testing.T, day int) (*apis, sources.Result) {
	t.Helper()
	now := time.Date(2026, 12, day, 12, 0, 0, 0, time.UTC)
	a := serve(t)
	asOf := ultrasoundAsOf(t, now)
	a.instead = func(address string) (int, string, bool) {
		if address == ultrasoundFees {
			return 0, asOf, true
		}
		return 0, "", false
	}
	r := a.reader(1)
	r.Now = func() time.Time { return now }
	req := sources.Request{Source: store.Source{Kind: store.KindData, Address: ultrasound.Address}, Since: now.AddDate(0, 0, -1), Briefs: 3}
	res, err := r.Read(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return a, res
}

// The base fee of 3 to 5 December 2026, when gas spiked and ETH fell 6
// % in an hour, is told on the two days after it began: on 4 December
// the day before rose 2425 % from 0.14 gwei, the third rise as large in
// two years, and on 5 December the day before stood 3383 % over its
// week before, at 9.64 gwei, the highest since October 2025. Each is a
// story of the protocol that links ultrasound.money, read from one
// answer.
func TestUltrasoundTellsTheDaysGasSpiked(t *testing.T) {
	for _, tc := range []struct {
		day         int
		title, text string
	}{
		{4, "Base fee on Ethereum, daily average up 2425 % in a day",
			"Base fee on Ethereum, daily average was 3.54 gwei on 3 December 2026. A day before: 0.14 gwei, +2425 %."},
		{5, "Base fee on Ethereum, daily average up 3383 % in a week",
			"Base fee on Ethereum, daily average was 9.64 gwei on 4 December 2026. A week before: 0.28 gwei, +3383 %. The highest since October 2025."},
	} {
		a, res := readUltrasound(t, tc.day)
		if len(a.asked) != 1 || a.asked[0] != ultrasoundFees {
			t.Errorf("%d December: asked %q, want the base fee once", tc.day, a.asked)
		}
		if len(res.Map.Places) != 1 || !res.Map.Places[0].Visited || res.Map.Places[0].Failed != "" {
			t.Errorf("%d December: the map is %+v, want its one place visited", tc.day, res.Map.Places)
		}
		if len(res.Items) != 1 {
			t.Fatalf("%d December: %d findings, want 1: %+v", tc.day, len(res.Items), res.Items)
		}
		it := res.Items[0]
		if it.Title != tc.title || !strings.HasPrefix(it.Text, tc.text) || it.URL != "https://ultrasound.money" || it.Section != "protocol" || it.Kind != "finding" {
			t.Errorf("%d December: finding %+v", tc.day, it)
		}
	}
}

// Only a base fee that rose is news. The week after the spike it fell
// back, 78 % by 20 December, and nothing is told of it, neither as a
// fall nor as the move of a week a walk brings when nothing stands out.
// The rise from 0.059 to 0.31 gwei on 13 December started under a tenth
// of a gwei, and is no move either.
func TestUltrasoundTellsNoFallNorARiseFromNothing(t *testing.T) {
	for _, day := range []int{14, 21} {
		_, res := readUltrasound(t, day)
		for _, it := range res.Items {
			t.Errorf("%d December: told %q", day, it.Title)
		}
	}
}

// The days are read as gwei, each the average of the day starting at
// its midnight, and a day with none, null, is left out. An answer with
// a value that starts no day, which would be read as its day's last, or
// whose list is not one, is not read.
func TestUltrasoundReadsItsDays(t *testing.T) {
	got, err := parseUltrasoundFee([]byte(`{"barrier":13.7,"d1":[{"timestamp":"2026-12-20T12:56:00Z","wei":7.5e7}],
		"since_burn":[{"blob_wei":null,"timestamp":"2026-12-03T00:00:00Z","wei":3538087481.466458},
		{"timestamp":"2026-12-04T00:00:00Z","wei":null},
		{"timestamp":"2026-12-05T00:00:00Z","wei":6056149822}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].At != time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC) || math.Abs(got[0].Value-3.538087481466458) > 1e-12 || got[1].Value != 6.056149822 {
		t.Errorf("read %v, want 3.54 gwei on 3 December and 6.06 on 5 December", got)
	}
	for _, doc := range []string{
		`{"since_burn":[{"timestamp":"2026-12-03T13:00:00Z","wei":1}]}`,
		`{"since_burn":{"timestamp":"2026-12-03T00:00:00Z","wei":1}}`,
		`{"since_burn":[{"timestamp":"2026-12-03T00:00:00Z","wei":"1"}]}`,
		`{"since_burn":[{"timestamp":"2026-12-03T00:00:00Z","wei":-1}]}`,
		`{"since_burn":[]}`,
	} {
		if _, err := parseUltrasoundFee([]byte(doc)); err == nil {
			t.Errorf("read %s", doc)
		}
	}
}
