package data

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// ultrasoundAsOf is ultrasound.money's recorded answer at address as it
// was at now: its days up to the one now is in, which is the day so far.
func ultrasoundAsOf(t *testing.T, address string, now time.Time) string {
	t.Helper()
	var v struct {
		Days []json.RawMessage `json:"since_burn"`
	}
	if err := json.Unmarshal(fixture(t, address), &v); err != nil {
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

// readUltrasound reads ultrasound.money at noon on day, for the brief
// whose window began a day before, from its answer as it was then.
func readUltrasound(t *testing.T, day time.Time) (*apis, sources.Result) {
	t.Helper()
	now := day.Add(12 * time.Hour)
	a := serve(t)
	asOf := map[string]string{
		ultrasoundFees:   ultrasoundAsOf(t, ultrasoundFees, now),
		ultrasoundSupply: ultrasoundAsOf(t, ultrasoundSupply, now),
	}
	a.instead = func(address string) (int, string, bool) {
		doc, ok := asOf[address]
		return 0, doc, ok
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

func december(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }

// The base fee of 3 to 5 December 2026, when gas spiked and ETH fell 6
// % in an hour, is told on the two days after it began: on 4 December
// the day before rose 2425 % from 0.14 gwei, and on 5 December the day
// before was 9.64 gwei, the highest since October 2025. A rise to a fee
// among the highest tenth of the year before is told from however low
// it started: 0.080 to 0.70 gwei on 27 September 2026. Each is a story of
// the protocol that links ultrasound.money, read from one answer.
func TestUltrasoundTellsTheDaysGasSpiked(t *testing.T) {
	for _, tc := range []struct {
		day         time.Time
		title, text string
	}{
		{december(4), "Base fee on Ethereum, daily average up 2425 % in a day",
			"Base fee on Ethereum, daily average was 3.54 gwei on 3 December 2026. A day before: 0.14 gwei, +2425 %."},
		{december(5), "Base fee on Ethereum, daily average at its highest in a year, 9.64 gwei",
			"Base fee on Ethereum, daily average was 9.64 gwei on 4 December 2026. The highest since October 2025."},
		{time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC), "Base fee on Ethereum, daily average up 772 % in a day",
			"Base fee on Ethereum, daily average was 0.7 gwei on 27 September 2026. A day before: 0.080 gwei, +772 %."},
	} {
		a, res := readUltrasound(t, tc.day)
		if len(a.asked) != 2 {
			t.Errorf("%s: asked %q, want the base fee and the supply once each", tc.day.Format(time.DateOnly), a.asked)
		}
		for _, p := range res.Map.Places {
			if !p.Visited || p.Failed != "" || len(res.Map.Places) != 2 {
				t.Errorf("%s: the map is %+v, want its two places visited", tc.day.Format(time.DateOnly), res.Map.Places)
			}
		}
		if len(res.Items) != 1 {
			t.Fatalf("%s: %d findings, want 1: %+v", tc.day.Format(time.DateOnly), len(res.Items), res.Items)
		}
		it := res.Items[0]
		if it.Title != tc.title || !strings.HasPrefix(it.Text, tc.text) || it.URL != "https://ultrasound.money" || it.Section != "protocol" || it.Kind != "finding" {
			t.Errorf("%s: finding %+v", tc.day.Format(time.DateOnly), it)
		}
	}
}

// Only a spike is news. The week after the one of December 2026 the
// base fee fell back, 78 % by 20 December, and nothing is told of it.
// The rise from 0.059 to 0.31 gwei on 13 December ended at a fee paid
// on many days of the year before, and is no news either. A walk brings
// no move of the base fee's week when nothing stands out, as it did "up
// 4 % in a week" on 19 July 2025.
func TestUltrasoundTellsNoFallNorAnEverydayRise(t *testing.T) {
	for _, day := range []time.Time{december(14), december(21), time.Date(2025, 7, 20, 0, 0, 0, 0, time.UTC)} {
		_, res := readUltrasound(t, day)
		for _, it := range res.Items {
			t.Errorf("%s: told %q", day.Format(time.DateOnly), it.Title)
		}
	}
}

// The days are read as gwei, each the average of the day starting at
// its midnight, and a day with none, null, is left out. An answer with
// a value that starts no day, which would be read as its day's last, or
// whose list is not one, is not read.
func TestUltrasoundReadsItsDays(t *testing.T) {
	got, err := parseUltrasound(ultrasoundFee)([]byte(`{"barrier":13.7,"d1":[{"timestamp":"2026-12-20T12:56:00Z","wei":7.5e7}],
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
		if _, err := parseUltrasound(ultrasoundFee)([]byte(doc)); err == nil {
			t.Errorf("read %s", doc)
		}
	}
}

// ultrasound.money's answer is read once a day and kept on the map, cut
// to the time and base fee of each day, which read as the answer does,
// with none of its other parts. A Collect 6 hours later asks
// nothing, and one 21 hours later asks again.
func TestUltrasoundIsAskedOnceADay(t *testing.T) {
	a := serve(t)
	at := time.Date(2026, 12, 21, 13, 0, 0, 0, time.UTC)
	r := a.reader(1)
	r.Now = func() time.Time { return at }
	first, err := read(t, r, ultrasound.Address, nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	kept, ok := first.Map.Kept[ultrasoundFees]
	if len(a.asked) != 2 || !ok || len(first.Map.Kept) != 2 {
		t.Fatalf("the first Collect asked %q and kept %v", a.asked, ok)
	}
	whole, err := parseUltrasound(ultrasoundFee)(fixture(t, ultrasoundFees))
	if err != nil {
		t.Fatal(err)
	}
	cut, err := parseUltrasound(ultrasoundFee)(kept.Body)
	if err != nil || !slices.Equal(cut, whole) {
		t.Errorf("what was kept reads %d days, %v, the answer %d", len(cut), err, len(whole))
	}
	small, err := ultrasoundCut([]byte(`{"d30":[{"timestamp":"2026-12-03T13:00:00Z","wei":1}],"since_burn":[{"blob_wei":5,"block_number":null,"timestamp":"2026-12-03T00:00:00Z","wei":3538087481.46}]}`))
	if err != nil || string(small) != `{"since_burn":[{"timestamp":"2026-12-03T00:00:00Z","wei":3538087481.46}]}` {
		t.Errorf("kept %s, %v, want the day's time and base fee alone", small, err)
	}
	at = at.Add(6 * time.Hour)
	if _, err := read(t, r, ultrasound.Address, first.Map, 3); err != nil {
		t.Fatal(err)
	}
	if len(a.asked) != 2 {
		t.Errorf("6 hours later ultrasound.money was asked again: %q", a.asked)
	}
	at = at.Add(15 * time.Hour)
	if _, err := read(t, r, ultrasound.Address, first.Map, 4); err != nil {
		t.Fatal(err)
	}
	if len(a.asked) != 4 {
		t.Errorf("21 hours later ultrasound.money was asked %d times in all, want 4", len(a.asked))
	}
}

// ETH's supply is told by its level, as the user asked on 21 December
// 2026: a whole million passed, here 122 million on 31 August 2026, and
// the day it shrinks over 30 days after growing over every 30 days
// before, as after the Merge in October 2022, or grows again, as in
// April 2024 after five months of shrinking. Each says its numbers to
// the whole ETH, and links ultrasound.money.
func TestUltrasoundTellsTheSupplysLevel(t *testing.T) {
	for _, tc := range []struct {
		day         time.Time
		title, text string
	}{
		{time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC), "ETH supply passes 122 million ETH for the first time",
			"ETH supply was 122,004,687 ETH on 31 August 2026. Its record: 122,004,687 ETH on 31 August 2026. It was never over 122 million ETH before."},
		{time.Date(2022, 10, 14, 0, 0, 0, 0, time.UTC), "ETH supply shrinks over 30 days",
			"ETH supply was 120,528,717 ETH on 12 October 2022. 30 days before: 120,530,394 ETH, -1,677 ETH. It had grown over every 30 days since 4 September 2021."},
		{time.Date(2024, 4, 21, 0, 0, 0, 0, time.UTC), "ETH supply grows over 30 days again",
			"ETH supply was 120,070,983 ETH on 19 April 2024. 30 days before: 120,070,091 ETH, +892 ETH. The first time it grew over 30 days since November 2023."},
	} {
		_, res := readUltrasound(t, tc.day)
		var told []string
		for _, it := range res.Items {
			if !strings.HasPrefix(it.Title, "ETH supply") {
				continue
			}
			told = append(told, it.Title)
			if it.Title != tc.title || !strings.HasPrefix(it.Text, tc.text) || it.URL != "https://ultrasound.money" || it.Section != "protocol" {
				t.Errorf("%s: finding %+v", tc.day.Format(time.DateOnly), it)
			}
		}
		if len(told) != 1 {
			t.Errorf("%s: told %q of the supply, want %q", tc.day.Format(time.DateOnly), told, tc.title)
		}
	}
}

// ETH's supply is what there was at a moment: the one at midnight is
// the end of the day before, and the last, now, the day so far, which
// the rules leave out.
func TestUltrasoundReadsTheSupplyAtTheEndOfADay(t *testing.T) {
	got, err := parseUltrasound(ultrasoundSupplied)([]byte(`{"since_burn":[
		{"timestamp":"2026-12-20T00:00:00Z","supply":122320415.16},
		{"timestamp":"2026-12-21T00:00:00Z","supply":122322390.0},
		{"timestamp":"2026-12-21T12:55:59Z","supply":122322601.6}]}`))
	if err != nil {
		t.Fatal(err)
	}
	s := Daily(got, ETHWhole)
	if s.First != time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC) || !slices.Equal(s.Values, []float64{122320415.16, 122322390.0, 122322601.6}) {
		t.Errorf("read %v from %s, want 19 to 21 December, the 21st the day so far", s.Values, s.First)
	}
}
