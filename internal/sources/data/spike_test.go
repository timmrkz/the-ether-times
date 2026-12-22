package data

import (
	"context"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// spikeClient asks the recorded APIs, the base fee's hours of the 30
// days to 21 December 2026 among them.
func spikeClient(t *testing.T) *apis {
	t.Helper()
	a := serve(t)
	b, err := testdata.ReadFile("testdata/ultrasound-base-fee-hours.json")
	if err != nil {
		t.Fatal(err)
	}
	hours := string(b)
	a.instead = func(address string) (int, string, bool) {
		if address == ultrasoundFees {
			return 0, hours, true
		}
		return 0, "", false
	}
	return a
}

// The base fee's spike of 4 December 2026 is read with its hours side by
// side: the hours over ten times the usual hour, ETH on Coinbase in each,
// the day's trading on the DEXs, and what burned the most, as the user
// asked on 21 December 2026 that the app link them itself. The page
// says what happened when, never why.
func TestASpikeIsReadWithItsHours(t *testing.T) {
	t.Parallel()
	a := spikeClient(t)
	it := store.Item{Kind: "finding", Place: "base_fee/ethereum", URL: "https://ultrasound.money", At: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)}
	page, ok := lastPage(Breakdown(context.Background(), breakdownClient(a), it))
	if !ok {
		t.Fatal("no breakdown of the spike")
	}
	if page.URL != ultrasoundPage || page.Title != "The hours of the base fee's spike on 4 December 2026" {
		t.Errorf("the breakdown links %s titled %q", page.URL, page.Title)
	}
	for _, want := range []string{
		"it was over 10 times its usual hour, the median of the last 30 days, 0.12 gwei, in 10 hours: 18:00 1.89 gwei,",
		"23:00 192 gwei, 00:00 on 5 December 23.5 gwei, 01:00 on 5 December 27.2 gwei, 02:00 on 5 December 10.3 gwei, 03:00 on 5 December 3.44 gwei. Its highest, 192 gwei in the hour from 23:00, was 1,631 times its usual hour.",
		"ETH on Coinbase in those hours, from the close of the hour before: 18:00 -0.7 % to $1,539.05,",
		"22:00 -6.3 % to $1,405.73, 23:00 +0.6 % to $1,413.68, 00:00 on 5 December -1.5 % to $1,392.50,",
		"Its largest move in an hour from 00:00 on 4 December to 04:00 on 5 December was -6.3 % in the hour from 22:00, one of the hours of the spike.",
		"Trading volume of the DEXs on Ethereum on 4 December 2026, on DefiLlama: $3.8 billion, 2.47 times the median day of the 30 days before, $1.54 billion.",
		"Of the blocks that burned the most ETH in the last 30 days, on ultrasound.money, 10 were mined on 4 December 2026: block 26559992 at 23:10, 17.6 ETH,",
		"What burned the most over the whole of the last 30 days, not only the hours of the spike: 1. Tether: USDT Stablecoin (0xdac17f958d2ee523a2206206994597c13d831ec7),",
		"The contract 0x3727c31d4d4c5270290ffb20c4c358c84c0792c9, which it does not name",
	} {
		if !strings.Contains(page.Text, want) {
			t.Errorf("the breakdown does not say %q:\n%s", want, page.Text)
		}
	}
	for _, never := range []string{"because", "caused", "due to"} {
		if strings.Contains(strings.ToLower(page.Text), never) {
			t.Errorf("the breakdown says %q, a cause no page shows:\n%s", never, page.Text)
		}
	}
}

// When Coinbase does not answer, ETH's hours come from Kraken, so no one
// exchange decides whether the page says how ETH moved, as the user
// asked on 21 December 2026 that no source be the only one.
func TestASpikeReadsETHOnKrakenWhenCoinbaseFails(t *testing.T) {
	t.Parallel()
	a := spikeClient(t)
	hours := a.instead
	a.instead = func(address string) (int, string, bool) {
		if strings.HasPrefix(address, "https://api.exchange.coinbase.com/") {
			return 503, "", true
		}
		return hours(address)
	}
	it := store.Item{Kind: "finding", Place: "base_fee/ethereum", URL: "https://ultrasound.money", At: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)}
	page, ok := lastPage(Breakdown(context.Background(), breakdownClient(a), it))
	if !ok {
		t.Fatal("no breakdown of the spike")
	}
	if !strings.Contains(page.Text, "ETH on Kraken in those hours, from the close of the hour before: 18:00 ") {
		t.Errorf("the breakdown does not read ETH on Kraken:\n%s", page.Text)
	}
}

// One hour over the line, within its day, is said as one hour, and ETH's
// largest move as that day's, as on 13 December 2026.
func TestASpikeOfOneHour(t *testing.T) {
	t.Parallel()
	a := spikeClient(t)
	it := store.Item{Kind: "finding", Place: "base_fee/ethereum", URL: "https://ultrasound.money", At: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}
	page, ok := lastPage(Breakdown(context.Background(), breakdownClient(a), it))
	if !ok {
		t.Fatal("no breakdown of 13 December")
	}
	for _, want := range []string{" in 1 hour: ", " Its largest move in an hour that day was "} {
		if !strings.Contains(page.Text, want) {
			t.Errorf("the breakdown does not say %q:\n%s", want, page.Text)
		}
	}
}

// A spike older than the base fee's 30 days of hours has no hours to
// lay out, so research goes on without a breakdown, as it did before.
func TestASpikeOutOfTheHoursHasNoBreakdown(t *testing.T) {
	t.Parallel()
	a := spikeClient(t)
	it := store.Item{Kind: "finding", Place: "base_fee/ethereum", URL: "https://ultrasound.money", At: time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC)}
	if page, ok := lastPage(Breakdown(context.Background(), breakdownClient(a), it)); ok {
		t.Errorf("a breakdown of a day out of the hours: %+v", page)
	}
}

// What ultrasound.money, Coinbase and DefiLlama answer is untrusted: an
// answer of any shape reads as a part of the page or as none, and never
// panics.
func FuzzSpikeAnswers(f *testing.F) {
	for _, name := range []string{"ultrasound-base-fee-hours.json", "ultrasound-grouped.json"} {
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add([]byte(`{"d30":[{"timestamp":"2026-12-04T23:00:00Z","wei":1e300}]}`))
	f.Add([]byte(`{"totalDataChart":[[1796342400,-1],[1e300,5]]}`))
	f.Add([]byte(`[[1796342400,1,2,3,4,5],[1796346000,1,2,3,0,5]]`))
	f.Add([]byte(`{"leaderboards":{"leaderboard7d":[{"name":"\u0000x","address":"0xZZ","fees":1e30}]},"burnRecords":{"d7":[{"minedAt":"2026-12-04T23:10:23Z","baseFeeSum":1e18,"blockNumber":1}]}}`))
	day := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, body []byte) {
		hours, usual := spikeHours(body, day)
		if len(hours) > 0 {
			_ = feeHoursText(hours, usual, day)
		}
		hours = []point{{At: day.Add(23 * time.Hour), Value: 192}}
		closes, _ := ethHours(body, func(string) ([]byte, error) { return body, nil }, day)
		_ = ethHoursText(closes, "Kraken", hours, day)
		_ = dexDayText(body, day)
		_ = burnersText(body, day)
	})
}
