package data

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// Blobscan is read from one answer, every day of every blob since 13
// March 2024, for its three places, all visited on every walk. In the
// answer recorded on 21 December 2026 the blobs of a week fell 22 % to
// 284k in the week to 11 December, and the ETH blob fees burned rose
// from 1.26 ETH a week to 10.9 ETH in the 30 days to 5 December, both
// told in the brief whose window began on 8 December, as stories of the
// protocol that link Blobscan's statistics. The share of the target
// used did nothing new, and is told nothing.
func TestBlobscanTellsWhatBlobsDo(t *testing.T) {
	a := serve(t)
	r := a.reader(1)
	r.Now = func() time.Time { return time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) }
	res, err := read(t, r, blobscan.Address, nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.asked) != 1 {
		t.Errorf("asked %q, want Blobscan's days once", a.asked)
	}
	if len(res.Map.Places) != 3 {
		t.Fatalf("the map is %+v, want its three places", res.Map.Places)
	}
	for _, p := range res.Map.Places {
		if !p.Visited || p.Failed != "" {
			t.Errorf("%+v", p)
		}
	}
	if !slices.Contains(res.Map.Unread, "Blobs by rollup") {
		t.Errorf("unread %q", res.Map.Unread)
	}
	want := map[string]string{
		"Weekly blobs posted to Ethereum down 22 % in a week": "Weekly blobs posted to Ethereum was 284k on 11 December 2026. A week before: 364k, -22 %.",
		"Weekly ETH burned by blob fees up 771 % in 30 days":  "Weekly ETH burned by blob fees was 10.9 ETH on 5 December 2026. 30 days before: 1.26 ETH, +771 %.",
	}
	if len(res.Items) != len(want) {
		t.Errorf("%d findings, want %d", len(res.Items), len(want))
	}
	for _, it := range res.Items {
		text, ok := want[it.Title]
		if !ok || !strings.HasPrefix(it.Text, text) || it.URL != "https://blobscan.com/stats" || it.Section != "protocol" || it.Kind != "finding" {
			t.Errorf("finding %+v", it)
		}
	}
}

// Blobscan's days are read newest first, a value from the day its
// series starts at on, of the series of every blob together, not of a
// rollup. A fee in wei is a string a float64 would round, read as ETH,
// a share as a percent, and a day with none, null, is left out. An
// answer that is not a day a value, whose values run past its days, or
// that lacks the metric or a value that is a number, is not read.
func TestBlobscanReadsItsDays(t *testing.T) {
	doc := `{"data":{"granularity":"day",
		"timestamps":["2026-12-20T00:00:00.000Z","2026-12-19T00:00:00.000Z","2026-12-18T00:00:00.000Z"],
		"series":[
			{"dimension":{"type":"rollup","name":"base"},"startTimestampIdx":0,"metrics":{"totalBlobBaseFee":["9000000000000000000","9000000000000000000","9000000000000000000"]}},
			{"dimension":{"type":"global"},"startTimestampIdx":1,"metrics":{
				"totalBlobBaseFee":["18792769068466176",null],
				"blobSpaceTargetUtilization":[0.361,0.5]}}]}}`
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	got, err := parseBlobscan("totalBlobBaseFee", 1e-18)([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].At != day(19) || math.Abs(got[0].Value-0.018792769068466176) > 1e-15 {
		t.Errorf("read %v, want 0.0188 ETH on 19 December", got)
	}
	got, err = parseBlobscan("blobSpaceTargetUtilization", 100)([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].At != day(19) || math.Abs(got[0].Value-36.1) > 1e-9 || got[1].At != day(18) || got[1].Value != 50 {
		t.Errorf("read %v, want 36.1 on 19 and 50 on 18 December", got)
	}
	for _, broken := range []string{
		strings.Replace(doc, `"granularity":"day"`, `"granularity":"week"`, 1),
		strings.Replace(doc, `"startTimestampIdx":1`, `"startTimestampIdx":2`, 1),
		strings.Replace(doc, `"startTimestampIdx":1`, `"startTimestampIdx":-1`, 1),
		strings.Replace(doc, `"startTimestampIdx":1`, `"startTimestampIdx":9223372036854775807`, 1),
		strings.Replace(doc, `"18792769068466176"`, `"many"`, 1),
		strings.Replace(doc, `"18792769068466176"`, `"-5"`, 1),
		strings.Replace(doc, `"18792769068466176"`, `true`, 1),
		strings.Replace(doc, `"totalBlobBaseFee":["18792769068466176",null],`, ``, 1),
		strings.Replace(doc, `"type":"global"`, `"type":"category"`, 1),
		doc + `{}`,
	} {
		if got, err := parseBlobscan("totalBlobBaseFee", 1e-18)([]byte(broken)); err == nil {
			t.Errorf("read %v from %s", got, broken)
		}
	}
}

// Blob fees burned near nothing for months, a billionth of an ETH a
// week, so the first week of a few ETH is a rise of billions of
// percent, no news, while a rise from half an ETH a week is held
// against the rises from as much before it, which happened as seldom
// in the 100 days the series was that high. The share of the target
// used halves the day a fork raises the target, which says nothing of
// the demand for blobs: a fall to a record low is no news by
// shareRules, a rise to a year's high is.
func TestBlobMovesAreOnlyThoseThatSaySomething(t *testing.T) {
	first := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	// 400 days of 1e-9 ETH, then 3 ETH, then a last value a dashboard
	// still revises.
	nothing := append(slices.Repeat([]float64{1e-9}, 400), 3, 3)
	if f, ok := move(nothing, 400, dashboard); !ok {
		t.Errorf("a dashboard's rules found %+v, %v: want a move, which is what burnRules guard", f, ok)
	}
	if f, ok := move(nothing, 400, burnRules); ok {
		t.Errorf("a rise from a billionth of an ETH is a move of %v", f.Change)
	}
	// 300 days near nothing, then 100 days between 0.9 and 1.1 ETH, then
	// a week of 5 ETH: a rise of about 400 % from over half an ETH, which
	// the 93 days of weekly moves from that high never came near.
	calm := slices.Repeat([]float64{1e-9}, 300)
	for i := range 100 {
		calm = append(calm, 0.9+0.2*float64(i%2))
	}
	calm = append(calm, 5, 5)
	f, ok := move(calm, 400, burnRules)
	if !ok || f.Days != 7 || !f.Up {
		t.Errorf("a rise to 5 ETH a week from 1 ETH is %+v, %v: want a move over a week", f, ok)
	}
	// 400 days between 60 % and 90 % of the target, then a fork halves
	// the target and the share falls to 35 %, its record low.
	share := make([]float64, 0, 402)
	for i := range 400 {
		share = append(share, 60+30*float64(i%7)/6)
	}
	forked := store.Series{Unit: Percent, First: first, Values: append(slices.Clone(share), 35, 35)}
	if f, ok := notable(forked, first.AddDate(0, 0, 400), dashboard); !ok || f.Up {
		t.Errorf("a dashboard's rules found %+v, %v: want the fall a fork makes", f, ok)
	}
	if f, ok := notable(forked, first.AddDate(0, 0, 400), shareRules); ok {
		t.Errorf("a fall a fork makes is %+v", f)
	}
	// Blobs fill 104 % of the target, the most in the year.
	full := store.Series{Unit: Percent, First: first, Values: append(slices.Clone(share), 104, 104)}
	if f, ok := notable(full, first.AddDate(0, 0, 400), shareRules); !ok || !f.Up || f.Rule == RuleMove {
		t.Errorf("blobs over the target are %+v, %v: want a high", f, ok)
	}
}

// A walk brings the largest move of a week when nothing it visited
// stood out, but only one the place's own rules would measure: a week of
// blob fees from near nothing is a rise of billions of percent, and the
// share of the target never moves, while the blobs of a week that
// doubled are brought.
func TestAWalkBringsNoMoveItsRulesWouldNotMeasure(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"data":{"granularity":"day","timestamps":[`)
	const days = 400
	last := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	for i := range days {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "%q", last.AddDate(0, 0, -i).Format(time.RFC3339))
	}
	b.WriteString(`],"series":[{"dimension":{"type":"global"},"startTimestampIdx":0,"metrics":{`)
	blobs, burned, target := make([]string, days), make([]string, days), make([]string, days)
	for i := range days {
		// The newest 8 days doubled the blobs and the share, and the
		// burn went from a thousandth of an ETH a day to one.
		x, wei := 1.0, "1000000000000000"
		if i < 8 {
			x, wei = 2, "1000000000000000000"
		}
		blobs[i] = fmt.Sprint(20000 * x)
		burned[i] = fmt.Sprintf("%q", wei)
		target[i] = fmt.Sprint(0.3 * x)
	}
	fmt.Fprintf(&b, `"totalBlobs":[%s],"totalBlobBaseFee":[%s],"blobSpaceTargetUtilization":[%s]}}]}}`,
		strings.Join(blobs, ","), strings.Join(burned, ","), strings.Join(target, ","))
	doc := []byte(b.String())
	fetch := func(string) ([]byte, error) { return doc, nil }
	now := last.Add(12 * time.Hour)
	for _, tc := range []struct {
		kind  string
		moved bool
	}{{"da_blob_count", true}, {"da_fees_paid", false}, {"da_target_used", false}} {
		_, mv, err := blobscan.visit(fetch, store.Place{Kind: tc.kind}, now, now)
		if err != nil {
			t.Fatal(err)
		}
		if (mv != nil) != tc.moved {
			t.Errorf("%s brings %+v, want a move %v", tc.kind, mv, tc.moved)
		}
	}
}

// An amount of ETH is said to three figures, and a quiet week's
// fraction of one to two, so it never reads 0, and a share in percent.
func TestETHAndPercentAreSaid(t *testing.T) {
	for _, tc := range []struct {
		x    float64
		unit string
		want string
	}{
		{0.004321, ETH, "0.0043 ETH"},
		{0.0188, ETH, "0.02 ETH"},
		{10.94, ETH, "10.9 ETH"},
		{728.3, ETH, "728 ETH"},
		{1234, ETH, "1,234 ETH"},
		{2_400_000, ETH, "2.4 million ETH"},
		{0, ETH, "0 ETH"},
		{36.1, Percent, "36.1 %"},
		{101.4, Percent, "101 %"},
	} {
		if got := amount(tc.x, tc.unit); got != tc.want {
			t.Errorf("amount(%v, %s) = %q, want %q", tc.x, tc.unit, got, tc.want)
		}
	}
}
