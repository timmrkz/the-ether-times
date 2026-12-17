package data

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources/events"
)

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
	day := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	if got := b.Leaders("https://defillama.com", day); len(got) != 0 {
		t.Errorf("told %+v", got)
	}
	if mv := b.Mover("https://defillama.com", day); mv == nil || mv.stands >= moveLeast {
		t.Errorf("the week's move %+v", mv)
	}
}

// A venue on a layer 2 that passes Derive is told, and one that also
// runs on Solana is not on the list at all.
func TestAnOptionsVenueThatPassesTheLeaderIsTold(t *testing.T) {
	venue := func(name, chains string, month, before float64) string {
		return `{"name": "` + name + `", "slug": "` + strings.ToLower(strings.ReplaceAll(name, " ", "-")) + `", "category": "Options", "chains": [` + chains + `], "total30d": ` + ftoa(month) + `, "total60dto30d": ` + ftoa(before) + `, "total7d": ` + ftoa(month/4) + `, "total14dto7d": ` + ftoa(before/4) + `}`
	}
	doc := `{"protocols": [` + strings.Join([]string{
		venue("Derive V3 Options", `"Derive V3"`, 3e9, 4e9),
		venue("Newcomer Options", `"Base"`, 4e9, 1e9),
		venue("Elsewhere Options", `"Base", "Solana"`, 9e9, 1e8),
	}, ", ") + `]}`
	boards, err := llamaOptions([]byte(doc), fixture(t, llamaChains))
	if err != nil {
		t.Fatal(err)
	}
	got := boards[0].Leaders("https://defillama.com", time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC))
	told := false
	for _, f := range got {
		told = told || strings.HasPrefix(f.item.Title, "Newcomer Options passes Derive V3 Options to lead options volume on Ethereum")
		if strings.Contains(f.item.Text, "Elsewhere") {
			t.Errorf("a venue also on Solana is told of: %s", f.item.Text)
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
	whole, err := events.ParseChains(fixture(t, llamaChains))
	if err != nil {
		t.Fatal(err)
	}
	cut, err := llamaChainsCut(fixture(t, llamaChains))
	if err != nil {
		t.Fatal(err)
	}
	kept, err := events.ParseChains(cut)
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
