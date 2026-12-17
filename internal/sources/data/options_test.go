package data

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// llamaOptionsDays is DefiLlama's overview of options with each venue's
// volume day by day, recorded on 17 December 2026 at 17:47 UTC and cut
// to the last 430 days of the venues on Ethereum. The reader never asks
// for it, so it is no answer of the recorded map.
const llamaOptionsDays = "llama-options-days.json"

func must(t testing.TB) func([]byte, error) []byte {
	return func(b []byte, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
}

// The options venues on Ethereum are those whose every chain is Ethereum
// or runs on it, by DefiLlama's index of chains: in the answers recorded
// on 17 December 2026, Derive V3, CallPut on Base and Robinhood Chain,
// Aevo, Panoptic V2 and Deri V4 on Deri Chain, a layer 3 on Arbitrum.
// Paradex on its own chain, Rysk V12 on Hyperliquid and Ethereum, and
// the venues off chain or on Solana are not. Nothing stands out among
// them that day, and the move of Derive's week, -62 %, is too common
// for it to be brought.
func TestTheOptionsVenuesOnEthereumAreAList(t *testing.T) {
	boards, err := llamaOptions(fixture(t, llamaOptionsOverview), fixture(t, llamaChains))
	if err != nil || len(boards) != 1 {
		t.Fatalf("%+v, %v", boards, err)
	}
	b := boards[0]
	var names []string
	for _, r := range b.Rows {
		names = append(names, r.Name)
	}
	for _, want := range []string{"Derive V3 Options", "CallPut", "Aevo Options", "Panoptic V2", "Deri V4"} {
		if !slices.Contains(names, want) {
			t.Errorf("%s is not on the list %q", want, names)
		}
	}
	for _, not := range []string{"Paradex Options", "Rysk V12", "Hypercall", "Pacifica Options", "Hypersurface", "Olive Exchange Options", "HedgeHood Stock Yield"} {
		if slices.Contains(names, not) {
			t.Errorf("%s, not on Ethereum, is on the list", not)
		}
	}
	if got := b.Leaders("https://defillama.com", time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)); len(got) != 0 {
		t.Errorf("told %+v", got)
	}
}

// Derive's three listings, V1, V2 and V3, are one row, named for V3,
// which has the most volume, so DefiLlama moving Derive from V2 to V3 in
// October 2026 is not read as V2 falling and V3 coming up.
func TestDerivesListingsAreOneRow(t *testing.T) {
	boards, err := llamaOptions(fixture(t, llamaOptionsOverview), fixture(t, llamaChains))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Protocols []struct {
			Name   string  `json:"name"`
			Parent string  `json:"parentProtocol"`
			Month  float64 `json:"total30d"`
		} `json:"protocols"`
	}
	if err := json.Unmarshal(fixture(t, llamaOptionsOverview), &v); err != nil {
		t.Fatal(err)
	}
	month := 0.0
	for _, p := range v.Protocols {
		if p.Parent == "parent#lyra" {
			month += p.Month
		}
	}
	var derive []row
	for _, r := range boards[0].Rows {
		if strings.HasPrefix(r.Name, "Derive") {
			derive = append(derive, r)
		}
	}
	if len(derive) != 1 || derive[0].Name != "Derive V3 Options" || derive[0].Slug != "derive-v3-options" || derive[0].Month != month {
		t.Errorf("Derive's rows %+v, want one, Derive V3 Options, of %.0f", derive, month)
	}
}

// The list of options venues tells only what passes its bar, and brings
// no week's move. Replayed day by day over the year of DefiLlama's daily
// volumes recorded on 17 December 2026, cut to the venues on Ethereum,
// the rules alone tell more than one thing a day, all of them about
// venues of a few million dollars a month or Derive's share of the rest,
// and at the bar the year tells nothing: Derive led every day of it.
func TestTheOptionsVenuesTellOnlyWhatPassesTheBar(t *testing.T) {
	var v struct {
		Protocols []map[string]any     `json:"protocols"`
		Days      [][2]json.RawMessage `json:"totalDataChartBreakdown"`
	}
	if err := json.Unmarshal(must(t)(testdata.ReadFile("testdata/"+llamaOptionsDays)), &v); err != nil {
		t.Fatal(err)
	}
	ats := make([]time.Time, len(v.Days))
	days := make([]map[string]float64, len(v.Days))
	for i, d := range v.Days {
		var at int64
		if err := json.Unmarshal(d[0], &at); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(d[1], &days[i]); err != nil {
			t.Fatal(err)
		}
		ats[i] = time.Unix(at, 0).UTC()
	}
	// sum is a venue's volume over the days from to to days before day i,
	// as DefiLlama's overview adds them up on that day.
	sum := func(name string, i, from, to int) float64 {
		s := 0.0
		for k := i - to; k <= i-from; k++ {
			s += days[k][name]
		}
		return s
	}
	unbarred := llama
	unbarred.kinds = maps.Clone(llama.kinds)
	k := unbarred.kinds["options-list"]
	k.bar = 0
	unbarred.kinds["options-list"] = k
	place := store.Place{Kind: "options-list", Name: "Options volume on Ethereum by venue"}
	byRules, atBar, moves := 0, 0, 0
	for i := len(days) - 365; i < len(days); i++ {
		for _, p := range v.Protocols {
			n := p["name"].(string)
			p["total7d"], p["total14dto7d"] = sum(n, i, 0, 6), sum(n, i, 7, 13)
			p["total30d"], p["total60dto30d"] = sum(n, i, 0, 29), sum(n, i, 30, 59)
		}
		doc, err := json.Marshal(map[string]any{"protocols": v.Protocols})
		if err != nil {
			t.Fatal(err)
		}
		fetch := func(address string) ([]byte, error) {
			if address == llamaChains {
				return fixture(t, llamaChains), nil
			}
			return doc, nil
		}
		now := ats[i].Add(12 * time.Hour)
		all, _, err := unbarred.visit(fetch, place, now.AddDate(0, 0, -7), now)
		if err != nil {
			t.Fatalf("%s: %v", ats[i].Format(time.DateOnly), err)
		}
		told, mv, err := llama.visit(fetch, place, now.AddDate(0, 0, -7), now)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range told {
			t.Logf("%s told %s, stands %.2f", ats[i].Format(time.DateOnly), f.item.Title, f.item.Stands)
		}
		byRules, atBar = byRules+len(all), atBar+len(told)
		if mv != nil {
			moves++
		}
	}
	if byRules < 365 || atBar != 0 || moves != 0 {
		t.Errorf("in the year the rules told %d, the bar let %d through, and %d week's moves were brought", byRules, atBar, moves)
	}
}

// A venue on a layer 2 that passes Derive is told, at the bar, and one
// that also runs on Solana, or names no chain, is not on the list at all.
func TestAnOptionsVenueThatPassesTheLeaderIsTold(t *testing.T) {
	venue := func(name, chains string, month, before float64) string {
		return `{"name": "` + name + `", "slug": "` + strings.ToLower(strings.ReplaceAll(name, " ", "-")) + `", "category": "Options", "chains": [` + chains + `], "total30d": ` + ftoa(month) + `, "total60dto30d": ` + ftoa(before) + `, "total7d": ` + ftoa(month/4) + `, "total14dto7d": ` + ftoa(before/4) + `}`
	}
	doc := `{"protocols": [` + strings.Join([]string{
		venue("Derive V3 Options", `"Derive V3"`, 3e9, 4e9),
		venue("Newcomer Options", `"Base"`, 4e9, 1e9),
		venue("Elsewhere Options", `"Base", "Solana"`, 9e9, 1e8),
		venue("Nowhere Options", ``, 9e9, 1e8),
	}, ", ") + `]}`
	boards, err := llamaOptions([]byte(doc), fixture(t, llamaChains))
	if err != nil {
		t.Fatal(err)
	}
	got := boards[0].Leaders("https://defillama.com", time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC))
	told := false
	for _, f := range got {
		told = told || strings.HasPrefix(f.item.Title, "Newcomer Options passes Derive V3 Options to lead options volume on Ethereum") && f.item.Stands >= llamaOptionsBar
		if strings.Contains(f.item.Text, "Elsewhere") || strings.Contains(f.item.Text, "Nowhere") {
			t.Errorf("a venue also on Solana, or on no chain, is told of: %s", f.item.Text)
		}
	}
	if !told {
		t.Errorf("told %+v", got)
	}
	if _, err := llamaOptions([]byte(`{"protocols": [`+venue("Elsewhere Options", `"Solana"`, 1e9, 1e9)+`]}`), fixture(t, llamaChains)); err == nil {
		t.Error("a list of no venue on Ethereum was read")
	}
}

// What the reader keeps of DefiLlama's index of chains names the same
// chains on Ethereum as the index it was cut from.
func TestTheChainsKeptAreTheChainsOnEthereum(t *testing.T) {
	whole, err := sources.ParseChains(fixture(t, llamaChains))
	if err != nil {
		t.Fatal(err)
	}
	cut, err := llamaChainsCut(fixture(t, llamaChains))
	if err != nil {
		t.Fatal(err)
	}
	kept, err := sources.ParseChains(cut)
	if err != nil || !slices.Equal(kept, whole) {
		t.Errorf("kept %q, %v: want %q", kept, err, whole)
	}
	for _, c := range []string{"Derive V3", "Base", "Robinhood Chain", "Deri Chain"} {
		if !slices.Contains(kept, c) {
			t.Errorf("%s is not kept", c)
		}
	}
	if _, err := llamaChainsCut([]byte(`{"chainCoingeckoIds": {}}`)); err == nil {
		t.Error("an index of no chain on Ethereum was cut")
	}
}

func ftoa(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }
