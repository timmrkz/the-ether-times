package data

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Under 15 million ETH on exchanges is told once it held for a day, as a
// story of the protocol that is no quiet one and links the chart it can
// be checked on. The low is since February 2016 and no record: hardly
// any ETH was on exchanges when Ethereum began, which only the whole
// history says. The answer is asked once and read from the map after.
func TestCoinMetricsTellsWhenLittleETHIsLeftOnExchanges(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	all, err := parseCoinmetrics(fixture(t, coinmetricsHeld))
	if err != nil {
		t.Fatal(err)
	}
	asOf, err := json.Marshal(coinmetricsRows(all, now))
	if err != nil {
		t.Fatal(err)
	}
	a := serve(t)
	a.instead = func(address string) (int, string, bool) { return 0, string(asOf), address == coinmetricsHeld }
	r := a.reader(1)
	r.Now = func() time.Time { return now }
	req := sources.Request{Source: store.Source{Kind: store.KindData, Address: coinmetrics.Address}, Since: now.AddDate(0, 0, -1), Briefs: 3}
	res, err := r.Read(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("%d findings, want 1: %+v", len(res.Items), res.Items)
	}
	it := res.Items[0]
	if it.Title != "ETH on the exchanges Coin Metrics counts falls back under 15 million ETH" || it.Section != "protocol" || it.Quiet {
		t.Errorf("told %q in %s, quiet %v", it.Title, it.Section, it.Quiet)
	}
	if want := "ETH on the exchanges Coin Metrics counts was 15 million ETH on 14 November 2026. A year before: 17.9 million ETH, -16 %. The lowest since February 2016."; !strings.HasPrefix(it.Text, want) {
		t.Errorf("says %q, want it to start with %q", it.Text, want)
	}
	if it.URL != coinmetricsPage {
		t.Errorf("links %q, want the chart", it.URL)
	}
	req.Map = res.Map
	r.Now = func() time.Time { return now.Add(time.Hour) }
	if _, err := r.Read(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.asked, []string{coinmetricsHeld}) {
		t.Errorf("asked %q, want the answer once", a.asked)
	}
}

// coinmetricsRows is points as an answer of Coin Metrics on the day of
// now, whose newest day is the one before.
func coinmetricsRows(points []point, now time.Time) map[string]any {
	var rows []map[string]string
	for _, p := range points {
		if p.At.Before(day(now)) {
			rows = append(rows, map[string]string{"asset": "eth", "time": p.At.Format(time.RFC3339Nano), "SplyExNtv": amountString(p.Value)})
		}
	}
	return map[string]any{"data": rows}
}

func amountString(x float64) string {
	b, err := json.Marshal(x)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// Read every day of 2026, the count is told seven times: each low of a
// year a month or more after the last, and each whole million fallen
// under. Not told are its week, the 6 % it grew over 30 days to 14
// December, seen four times in the two years before, and the days it
// grew over 30 days again, like 8 October.
func TestCoinMetricsTellsAFewTimesAYear(t *testing.T) {
	t.Parallel()
	all, err := parseCoinmetrics(fixture(t, coinmetricsHeld))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i, p := range all {
		if p.At.Year() < 2026 {
			continue
		}
		read := p.At.Add(26 * time.Hour)
		found, week, err := coinmetrics.chart(coinmetrics.fixed[0], all[:i+1], p.At.AddDate(0, 0, -1), read)
		if err != nil {
			t.Fatal(err)
		}
		if week != nil {
			t.Fatalf("on %s a walk brings the week", p.At.Format(time.DateOnly))
		}
		for _, f := range found {
			got = append(got, f.item.At.Format(time.DateOnly)+strings.TrimPrefix(f.item.Title, "ETH on the exchanges Coin Metrics counts"))
		}
	}
	want := []string{
		"2026-01-25 at its lowest in a year, 17.5 million ETH",
		"2026-03-18 at its lowest in a year, 17.1 million ETH",
		"2026-03-31 falls back under 17 million ETH",
		"2026-06-28 at its lowest in a year, 16.4 million ETH",
		"2026-07-21 falls back under 16 million ETH",
		"2026-10-31 at its lowest in a year, 15.2 million ETH",
		"2026-11-14 falls back under 15 million ETH",
	}
	if !slices.Equal(got, want) {
		t.Errorf("told %q, want %q", got, want)
	}
}

// A month the count fell as it had not in two years is told: July 2025.
func TestCoinMetricsTellsARareMonth(t *testing.T) {
	t.Parallel()
	all, err := parseCoinmetrics(fixture(t, coinmetricsHeld))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2025, 7, 30, 12, 0, 0, 0, time.UTC)
	n := slices.IndexFunc(all, func(p point) bool { return !p.At.Before(day(now)) })
	found, _, err := coinmetrics.chart(coinmetrics.fixed[0], all[:n], now.AddDate(0, 0, -lag), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].item.Title != "ETH on the exchanges Coin Metrics counts down 5 % in 30 days" {
		t.Errorf("found %+v, want the fall of 30 days", found)
	}
}

// The chart's link carries the asset and the number the reader reads.
func TestCoinMetricsLinksItsOwnChart(t *testing.T) {
	t.Parallel()
	_, cfg, ok := strings.Cut(coinmetricsPage, "#cfg:")
	if !ok {
		t.Fatalf("the link %q carries no chart", coinmetricsPage)
	}
	doc, err := base64.StdEncoding.DecodeString(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Version int
		Extra   struct {
			ChartOptions struct {
				Data struct {
					InitialData []struct{ Code string }
				}
			}
		}
	}
	if err := json.Unmarshal(doc, &c); err != nil {
		t.Fatal(err)
	}
	if d := c.Extra.ChartOptions.Data.InitialData; c.Version != 7 || len(d) != 1 || d[0].Code != "ETH.SplyExNtv" {
		t.Errorf("the link asks for %+v", c)
	}
}

// Each day is read with its value, what is kept of an answer reads the
// same, to the whole ETH, and an answer that is not this one is refused.
func TestCoinMetricsReadsItsDays(t *testing.T) {
	t.Parallel()
	doc := []byte(`{"data":[{"asset":"eth","time":"2026-12-25T00:00:00.000000000Z","SplyExNtv":"15817869.1031286","SplyExNtv-status":"flash"},
		{"asset":"eth","time":"2026-12-26T00:00:00.000000000Z","SplyExNtv":null},
		{"asset":"eth","time":"2026-12-27T00:00:00.000000000Z","SplyExNtv":"15820206.75","SplyExNtv-status":"flash"}]}`)
	kept, err := coinmetricsCut(doc)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		doc  []byte
		want []point
	}{
		"the answer":         {doc, []point{{december(25), 15817869.1031286}, {december(27), 15820206.75}}},
		"what is kept of it": {kept, []point{{december(25), 15817869}, {december(27), 15820207}}},
	} {
		if got, err := parseCoinmetrics(tc.doc); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: read %v, %v, want %v", name, got, err, tc.want)
		}
	}
	for name, doc := range map[string]string{
		"another coin":     `{"data":[{"asset":"btc","time":"2026-12-25T00:00:00Z","SplyExNtv":"1"}]}`,
		"no number":        `{"data":[{"asset":"eth","time":"2026-12-25T00:00:00Z","SplyExNtv":"many"}]}`,
		"a day under zero": `{"data":[{"asset":"eth","time":"2026-12-25T00:00:00Z","SplyExNtv":"-1"}]}`,
		"no date":          `{"data":[{"asset":"eth","time":"yesterday","SplyExNtv":"1"}]}`,
		"no days":          `{"data":[]}`,
		"no value at all":  `{"data":[{"asset":"eth","time":"2026-12-25T00:00:00Z"}]}`,
		"more pages":       `{"data":[{"asset":"eth","time":"2026-12-25T00:00:00Z","SplyExNtv":"1"}],"next_page_token":"0.MjAx"}`,
		"an error":         `{"error":{"type":"forbidden","message":"Requested metric is not available."}}`,
	} {
		if got, err := parseCoinmetrics([]byte(doc)); err == nil {
			t.Errorf("%s: read %v, want it refused", name, got)
		}
		if _, err := coinmetricsCut([]byte(doc)); err == nil {
			t.Errorf("%s: kept, want it refused", name)
		}
	}
}
