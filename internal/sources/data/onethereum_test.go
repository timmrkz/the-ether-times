package data

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The three answers DefiLlama gave on 26 December 2026: Ave.ai's volume, of
// which a week's rise stood in Queued, was hardly on Ethereum, and Aave V3's
// fees and Uniswap V2's volume were.
func TestWhereAProtocolsNumberComesFrom(t *testing.T) {
	t.Parallel()
	on, err := sources.ParseChains(fixture(t, llamaChains))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		address, share, parent string
	}{
		{splitAddress("dexs", "ave.ai"), "2 %", ""},
		{splitAddress("fees", "aave-v3"), "94 %", "aave"},
		{splitAddress("dexs", "uniswap-v2"), "99 %", "uniswap"},
	} {
		got, err := parseSplit(fixture(t, tc.address), on)
		if err != nil || percent(got.share) != tc.share || got.parent != tc.parent {
			t.Errorf("%s: %+v, %v, want %s of %q", tc.address, got, err, tc.share, tc.parent)
		}
	}
	for _, doc := range []string{`{}`, `{"totalDataChartBreakdown":[[1]]}`, `{"totalDataChartBreakdown":[[1,{"Ethereum":{"A":-5}}]]}`, `[]`} {
		if got, err := parseSplit([]byte(doc), on); err == nil {
			t.Errorf("%s is read as %+v", doc, got)
		}
	}
}

// curveRead reads DefiLlama with Curve's fees three times as high, and where
// they come from answered with split, and gives Curve's finding, if it was
// told, and why it was not.
func curveRead(t *testing.T, instead func(address string) (int, string, bool)) (it *store.Item, unproved string) {
	t.Helper()
	a := serveLlama(t)
	inner := a.instead
	a.instead = func(address string) (int, string, bool) {
		if status, body, ok := instead(address); ok {
			return status, body, true
		}
		return inner(address)
	}
	res, err := read(t, a.reader(1), llama.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(res.Items, func(it store.Item) bool { return strings.HasPrefix(it.Title, curveUp) }); i >= 0 {
		it = &res.Items[i]
	}
	for _, v := range res.Walk {
		if v.Place == "protocol-fees/curve-dex" {
			unproved = v.Unproved
		}
	}
	return it, unproved
}

// A finding about a protocol says how much of its number is Ethereum's, and
// is not told when that is less than half, or not known.
func TestAProtocolsFindingSaysHowMuchIsOnEthereum(t *testing.T) {
	t.Parallel()
	split := splitAddress("fees", "curve-dex")
	for _, tc := range []struct {
		name, body string
		status     int
		says, why  string
	}{
		{"most of it", string(fixture(t, splitAddress("fees", "aave-v3"))), 0, " In the last 30 days 94 % of it was on Ethereum and the layer 2s on it.", ""},
		{"hardly any", string(fixture(t, splitAddress("dexs", "ave.ai"))), 0, "", "2 % of it is on Ethereum and the layer 2s on it"},
		{"no answer", "", http.StatusBadGateway, "", "where it comes from could not be read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			it, why := curveRead(t, func(address string) (int, string, bool) { return tc.status, tc.body, address == split })
			if (it != nil) != (tc.says != "") || it != nil && !strings.Contains(it.Text, tc.says) {
				t.Errorf("told %+v, want %q", it, tc.says)
			}
			if !strings.HasPrefix(why, tc.why) || (why == "") != (tc.why == "") {
				t.Errorf("the log says %q, want %q", why, tc.why)
			}
		})
	}
}

// A part of a project is told beside the whole of it: its rise with what the
// whole did, and its fall only when the whole fell too, since Aave V3's fees
// can fall because they went to Aave V4.
func TestAPartOfAProjectIsToldBesideTheWhole(t *testing.T) {
	t.Parallel()
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	weeks := func(before, now float64) store.Series {
		return store.Series{Unit: USD, First: first, Values: []float64{before, before, before, before, before, before, before, now}}
	}
	for _, tc := range []struct {
		name          string
		part, project store.Series
		rule          string
		says, why     string
	}{
		{"a rise the whole had less of", weeks(1e6, 2e6), weeks(8e6, 10e6), RuleMove, " Aave as a whole, of which it is a part, had $10 million, +25 %.", ""},
		{"a fall the whole had", weeks(4e6, 2e6), weeks(10e6, 6e6), RuleMove, " Aave as a whole, of which it is a part, had $6 million, -40 %.", ""},
		{"a fall that went to another part", weeks(4e6, 2e6), weeks(10e6, 9.5e6), RuleMove, "", "Aave as a whole, of which it is a part, went -5 %, and not -50 %"},
		{"a record", weeks(1e6, 2e6), weeks(8e6, 10e6), RuleRecord, " Aave as a whole, of which it is a part, had $10 million.", ""},
		{"the only part", weeks(4e6, 2e6), weeks(4e6, 2e6), RuleMove, "", ""},
	} {
		f := Finding{Rule: tc.rule, Day: first.AddDate(0, 0, 7), At: 7, Series: tc.part}
		c, _ := change(tc.part.Values, 7, 7)
		f.Up = c > 0
		if tc.rule == RuleMove {
			f.Change, f.Days = c, 7
		}
		if says, why := f.whole(tc.project, "Aave"); says != tc.says || why != tc.why {
			t.Errorf("%s: says %q, %q, want %q, %q", tc.name, says, why, tc.says, tc.why)
		}
	}
}

// A rebound counts half of what a rise to new heights does, and its title
// and its text say what it follows. A fall back from a spike the same.
func TestAMoveThatTakesBackAnotherSaysSo(t *testing.T) {
	t.Parallel()
	rebound := append(calm(400, 100, 0.01), 40, 40, 40, 40, 40, 40, 40, 80)
	growth := append(calm(400, 40, 0.01), 40, 40, 40, 40, 40, 40, 40, 80)
	of := func(values []float64) Finding {
		s := made(values)
		i := len(values) - 1
		c, _ := change(values, i, 7)
		return Finding{Rule: RuleMove, At: i, Day: s.Day(i), Up: c > 0, Change: c, Days: 7, Series: s}
	}
	back, grown := of(rebound), of(growth)
	if got := back.title("The number"); got != "The number up 100 % in a week, after a fall" {
		t.Errorf("title %q", got)
	}
	if got := back.text("The number"); !strings.Contains(got, " Before that it had fallen from ") {
		t.Errorf("text %q", got)
	}
	if got := grown.title("The number"); got != "The number up 100 % in a week" {
		t.Errorf("title %q", got)
	}
	if got := grown.text("The number"); strings.Contains(got, "Before that") {
		t.Errorf("text %q", got)
	}
	if a, b := back.stands(1), grown.stands(1); a > b/2+0.01 {
		t.Errorf("a rebound stands %.2f, and growth %.2f", a, b)
	}
}

// Whatever a protocol's summary holds, it is read or refused.
func FuzzSplit(f *testing.F) {
	for _, address := range []string{splitAddress("dexs", "ave.ai"), splitAddress("fees", "aave-v3")} {
		f.Add(fixture(f, address))
	}
	f.Add([]byte(`{"parentProtocol":"parent#a/../b","totalDataChartBreakdown":[[1,{"Ethereum":{"A":1}}]]}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		s, err := parseSplit(doc, []string{"Ethereum", "Base"})
		if err == nil && (s.share < 0 || s.share > 1 || s.parent != "" && !slug.MatchString(s.parent)) {
			t.Fatalf("read %+v", s)
		}
	})
}
