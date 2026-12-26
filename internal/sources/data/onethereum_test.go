package data

import (
	"encoding/json"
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
		{"a low the whole is not at", weeks(4e6, 2e6), weeks(6e6, 6.4e6), RuleRecord, "", "Aave as a whole, of which it is a part, had $6.4 million and is at no such low"},
		{"a low the whole is at", weeks(4e6, 2e6), weeks(10e6, 6e6), RuleRecord, " Aave as a whole, of which it is a part, had $6 million.", ""},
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

// A year's low and a round number fallen back under are held against the
// whole project the same way, and a move against what happened on Ethereum.
func TestALowOrAMoveElsewhereIsNotTold(t *testing.T) {
	t.Parallel()
	low, high := made(then(calm(400, 4e6, 0), 2e6)), made(then(calm(400, 10e6, 0), 10e6))
	low.Unit, high.Unit = USD, USD
	i := len(low.Values) - 1
	for _, rule := range []string{RuleYear, RuleMilestone} {
		f := Finding{Rule: rule, Day: low.Day(i), At: i, Series: low}
		if says, why := f.whole(high, "Aave"); says != "" || why == "" {
			t.Errorf("%s: says %q, %q while the whole stood still", rule, says, why)
		}
		whole := high
		whole.Values = append(calm(400, 10e6, 0), 6e6)
		if says, why := f.whole(whole, "Aave"); says == "" || why != "" {
			t.Errorf("%s: says %q, %q while the whole fell too", rule, says, why)
		}
	}
	rise := Finding{Rule: RuleMove, Day: high.Day(i), At: i, Up: true, Change: 0.63, Days: 7, Series: high}
	for there, why := range map[float64]string{8.8e6: "on Ethereum and the layer 2s on it, it went -12 % in 7 days, and not +63 %", 12e6: "on Ethereum and the layer 2s on it, it went +20 % in 7 days, and not +63 %", 15e6: ""} {
		ours := made(append(calm(400, 10e6, 0), there))
		if got := rise.elsewhere(ours); got != why {
			t.Errorf("$%.0f there gives %q, want %q", there, got, why)
		}
	}
	// A year's high, a record and a round number are held against it as well,
	// by what led to them in 30 days: $10 million to $16 million in all.
	all := made(append(calm(400, 10e6, 0), 16e6))
	for _, rule := range []string{RuleRecord, RuleYear, RuleMilestone} {
		f := Finding{Rule: rule, Day: all.Day(400), At: 400, Up: true, Series: all}
		for there, why := range map[float64]string{5.3e6: "on Ethereum and the layer 2s on it, it went -12 % in 30 days, and not +60 %", 9e6: ""} {
			if got := f.elsewhere(made(append(calm(400, 6e6, 0), there))); got != why {
				t.Errorf("%s: $%.0f there gives %q, want %q", rule, there, got, why)
			}
		}
	}
}

// Reading DefiLlama, a finding of a part of a project says what the project
// did, and a low is not told when only the part is at one. The chains on
// Ethereum are asked for once, however many findings ask.
func TestTheReaderAsksTheWholeProject(t *testing.T) {
	t.Parallel()
	split := string(fixture(t, splitAddress("fees", "aave-v3")))
	for _, tc := range []struct {
		name           string
		last, project  float64
		says, unproved string
	}{
		{"a high", 30, 40, " Aave as a whole, of which it is a part, had ", ""},
		{"a low", 0.6, 1, "", "Aave as a whole, of which it is a part, had $6.97 million and is at no such low"},
	} {
		// Every protocol has the same finding, so many ask at once.
		chart, project := llamaChart(t, tc.last), llamaChart(t, tc.project)
		a := serve(t)
		asked := 0
		a.instead = func(address string) (int, string, bool) {
			switch {
			case address == llamaChains:
				asked++
			case address == protocolAddress("fees", "aave"):
				return 0, project, true
			case strings.HasPrefix(address, "https://api.llama.fi/summary/fees/") && strings.Contains(address, "?"):
				return 0, chart, true
			case strings.HasPrefix(address, "https://api.llama.fi/summary/fees/"):
				return 0, split, true
			}
			return 0, "", false
		}
		res, err := read(t, a.reader(1), llama.Address, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		text, unproved := "", ""
		for _, it := range res.Items {
			if strings.HasPrefix(it.Title, curveUp) {
				text = it.Text
			}
		}
		for _, v := range res.Walk {
			if v.Place == "protocol-fees/curve-dex" {
				unproved = v.Unproved
			}
		}
		if (text != "") != (tc.says != "") || !strings.Contains(text, tc.says) || unproved != tc.unproved {
			t.Errorf("%s: told %q, not told since %q", tc.name, text, unproved)
		}
		a.mu.Lock()
		if asked != 1 {
			t.Errorf("%s: the chains on Ethereum were asked for %d times", tc.name, asked)
		}
		a.mu.Unlock()
	}
}

// The move a walk brings in the place of what stands out is held against
// Ethereum's part too. It is told when the week there moved as far, and not
// when it did not, nor of a protocol with 2 % of its number there.
func TestAMoveAWalkBringsIsToldWhole(t *testing.T) {
	t.Parallel()
	// Small moves more than any other place the walk visits.
	up := llamaChart(t, 50)
	var there struct {
		Days [][2]json.RawMessage `json:"totalDataChart"`
	}
	if err := json.Unmarshal([]byte(up), &there); err != nil {
		t.Fatal(err)
	}
	for i, d := range there.Days {
		there.Days[i][1] = json.RawMessage(`{"Ethereum":{"Small":` + string(d[1]) + `}}`)
	}
	same, err := json.Marshal(map[string]any{"totalDataChartBreakdown": there.Days})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, split string
		want        bool
	}{
		{"all of it on Ethereum", string(same), true},
		{"a week that stood still there", string(fixture(t, splitAddress("fees", "aave-v3"))), false},
		{"hardly any on Ethereum", string(fixture(t, splitAddress("dexs", "ave.ai"))), false},
	} {
		a := serve(t)
		a.instead = func(address string) (int, string, bool) {
			if address == splitAddress("fees", "small") {
				return 0, tc.split, true
			}
			return 0, up, address == protocolAddress("fees", "small") || address == protocolAddress("fees", "aave")
		}
		m := store.Map{Mapped: 0, Places: []store.Place{
			{Kind: "fees-list", Name: "Fees on Ethereum by protocol", Core: true},
			{Kind: "protocol-fees", Subject: "small", Name: "Small"},
		}, Version: llama.version}
		// With all it found known, the second walk brings a move.
		known, moved := map[string]bool{}, false
		for range 2 {
			res, err := read(t, a.reader(1), llama.Address, &m, 1, func(id string) bool { return known[id] })
			if err != nil {
				t.Fatal(err)
			}
			for _, it := range res.Items {
				known[it.ID] = true
				moved = moved || strings.HasPrefix(it.Title, "Weekly fees paid to Small up ") && strings.HasSuffix(it.Title, " in a week")
			}
		}
		if moved != tc.want {
			t.Errorf("%s: the move is brought %v, want %v", tc.name, moved, tc.want)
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
