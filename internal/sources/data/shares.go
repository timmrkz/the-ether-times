package data

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// How much of each part of the industry runs on Ethereum, which the
// judge, research and the drafts read news of the whole industry by, see
// store.Share and the decision record
// 2026-12-22-ethereums-share-of-the-industry.md. DefiLlama counts them
// all in answers of its own: what every chain holds, the stablecoins on
// every chain, and what every protocol holds on each chain, which the
// reader reads about once a day already for the kinds of DEX.
//
// Perpetual futures and options are not among them. DefiLlama counts the
// $5.4 billion on Hyperliquid's exchange as a bridge, so its category of
// derivatives, $1.5 billion on 22 December 2026, would have Solana lead
// it, and one protocol held 93 % of options.
//
// Tokenized stocks, funds and gold are not either. DefiLlama serves
// what each chain holds of them only to paying readers, and its category
// RWA counted $2.2 billion on 22 December 2026, of about $50 billion, so
// its share would say something wrong. Research looks for that one, see
// stories.ShareQuestion.
const (
	// llamaHeldPage is the page of DefiLlama that shows what every chain
	// holds, and llamaStablePage the one of the stablecoins on each.
	llamaHeldPage   = "https://defillama.com/chains"
	llamaStablePage = "https://defillama.com/stablecoins/chains"
	llamaStableHeld = "https://stablecoins.llama.fi/stablecoinchains"
	// sharesServe is how long an answer kept is read for the shares while
	// DefiLlama cannot be: a share moves by a point or two a month.
	sharesServe = 7 * 24 * time.Hour
	// heldLeast is the least all chains hold of a subject, in dollars,
	// for its share to be told: under it one protocol is the subject.
	heldLeast = 50e6
	// chainsMost is the most chains an answer may list, 460 in December
	// 2026.
	chainsMost = 5000
)

// llamaSubjects is the subject of each category of DefiLlama a share is
// worked out for.
var llamaSubjects = map[string]string{
	"Lending":           store.ShareLending,
	"Dexs":              store.ShareExchanges,
	"Liquid Staking":    store.ShareStaking,
	"Prediction Market": store.SharePredictions,
}

// held is what each chain holds of one thing, in dollars, by its name.
type held map[string]float64

// llamaShares is Ethereum's shares by DefiLlama's answers, each read
// through get: every chain's value, the stablecoins, the list of every
// protocol and the index that says which chains run on Ethereum. The
// first two are asked at once, and a walk has read the last two before.
// What one answer lacks leaves its shares out, and why names the first
// that could not be read.
func llamaShares(get func(address string) ([]byte, error)) (out []store.Share, why error) {
	index, err := get(llamaChains)
	if err != nil {
		return nil, err
	}
	on, err := sources.ParseChains(index)
	if err != nil {
		return nil, err
	}
	chains, stable, err := both(get, llamaChainTokens, llamaStableHeld)
	add := func(subject, page string, of held) {
		if s, ok := partOf(of, on); ok {
			s.Subject, s.By, s.Page = subject, "DefiLlama", page
			out = append(out, s)
		}
	}
	var all held
	if chains != nil {
		var e error
		if all, e = readChains(chains); e != nil {
			err = errors.Join(err, e)
		}
		add(store.ShareDeFi, llamaHeldPage, all)
	}
	if stable != nil {
		of, e := readChains(stable)
		if e != nil {
			err = errors.Join(err, e)
		}
		add(store.ShareStablecoins, llamaStablePage, of)
	}
	list, e := get(llamaTagged)
	if e != nil {
		return out, errors.Join(err, e)
	}
	v, e := readTagged(list)
	if e != nil {
		return out, errors.Join(err, e)
	}
	// A list kept by a build before the shares still serves while
	// DefiLlama is down.
	if len(v.Held) == 0 {
		return out, errors.Join(err, errors.New("the list of protocols says nothing of what each category holds"))
	}
	for _, category := range slices.Sorted(maps.Keys(v.Held)) {
		subject, ok := llamaSubjects[category]
		if !ok {
			continue
		}
		// The list names sums beside the chains, "borrowed" and "pool2",
		// so only the names of the list of chains count.
		of := held{}
		for name, usd := range v.Held[category] {
			if _, chain := all[name]; chain {
				of[name] = usd
			}
		}
		add(subject, llamaHeldPage, of)
	}
	return out, err
}

// dated is shares with the day each was read: the oldest of the answers
// kept they are worked out from, so one read while DefiLlama cannot be
// says the day it is of.
func dated(shares []store.Share, kept map[string]store.Kept, now time.Time) []store.Share {
	at := now
	for _, address := range []string{llamaChainTokens, llamaStableHeld, llamaTagged} {
		if k, ok := kept[address]; ok && k.At.Before(at) {
			at = k.At
		}
	}
	for i := range shares {
		shares[i].At = at
	}
	return shares
}

// partOf is Ethereum's share of what the chains of of hold, on being the
// chains that run on Ethereum, itself among them, in order. It has none
// where they hold too little, or hold no sum at all.
func partOf(of held, on []string) (store.Share, bool) {
	var s store.Share
	all, next := 0.0, 0.0
	for _, name := range slices.Sorted(maps.Keys(of)) {
		usd := of[name]
		all += usd
		_, ours := slices.BinarySearch(on, name)
		switch {
		case name == "Ethereum":
			s.Ethereum = usd
		case ours:
			s.Layer2 += usd
		case usd > next:
			next, s.Next = usd, chainSaid(name)
		}
	}
	if all < heldLeast || math.IsInf(all, 0) {
		return store.Share{}, false
	}
	s.Ethereum, s.Layer2, s.NextShare = percentOf(s.Ethereum, all), percentOf(s.Layer2, all), percentOf(next, all)
	return s, true
}

// chainSaid is a chain's name as the news writes it, where DefiLlama's
// is its own.
func chainSaid(name string) string {
	switch name {
	case "BSC":
		return "BNB Chain"
	case "Hyperliquid L1":
		return "Hyperliquid"
	}
	return cleanName(name)
}

// percentOf is part of all in percent, to a tenth.
func percentOf(part, all float64) float64 { return math.Round(1000*(part/all)) / 10 }

// readChains reads what each chain holds from DefiLlama's list of chains,
// their tvl, or its list of the stablecoins on each, the sum of every
// peg in dollars.
func readChains(doc []byte) (held, error) {
	var v []struct {
		Name   string              `json:"name"`
		TVL    *float64            `json:"tvl"`
		Stable map[string]*float64 `json:"totalCirculatingUSD"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	if len(v) > chainsMost {
		return nil, fmt.Errorf("it lists %d chains, more than %d", len(v), chainsMost)
	}
	out := held{}
	for _, c := range v {
		usd := or0(c.TVL)
		for _, peg := range c.Stable {
			usd += or0(peg)
		}
		if c.Name != "" && usd > 0 {
			out[c.Name] += usd
		}
	}
	if len(out) == 0 {
		return nil, errors.New("it lists no chain that holds anything")
	}
	return out, nil
}

// heldCut is what the reader keeps of an answer readChains reads: each
// chain's name and what it holds.
func heldCut(doc []byte) ([]byte, error) {
	of, err := readChains(doc)
	if err != nil {
		return nil, err
	}
	type chain struct {
		Name string  `json:"name"`
		TVL  float64 `json:"tvl"`
	}
	out := make([]chain, 0, len(of))
	for _, name := range slices.Sorted(maps.Keys(of)) {
		out = append(out, chain{name, math.Round(of[name])})
	}
	return json.Marshal(out)
}

// heldByCategory is what the protocols of each category of llamaSubjects
// hold on each chain, by the names DefiLlama's list of every protocol
// gives, but for those with a hyphen, "Ethereum-borrowed", which are
// parts of a chain's sum.
func heldByCategory(protocols []wholeProtocol) map[string]held {
	out := map[string]held{}
	for _, p := range protocols {
		if _, ok := llamaSubjects[p.Category]; !ok {
			continue
		}
		of := out[p.Category]
		if of == nil {
			of = held{}
			out[p.Category] = of
		}
		for name, c := range p.On {
			if c != nil && or0(c.Now) > 0 && !strings.Contains(name, "-") {
				of[name] += or0(c.Now)
			}
		}
	}
	for _, of := range out {
		for name, usd := range of {
			of[name] = math.Round(usd)
		}
	}
	return out
}
