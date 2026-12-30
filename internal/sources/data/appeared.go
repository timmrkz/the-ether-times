package data

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A contract nobody has a name for is not nobody: of the two that took 44 % of
// Fraxtal's rise of 22 December 2026 neither was there when it began, and nearly
// none of their calls moved a token. Both are read from the chain, whatever a
// contract is called. So of whoever made partSeen of a
// change or more, senders says how old it was and what came of its
// transactions, and that is enough to tell it, see whoSaid.

// partSeen is how much of a change one with no name made, or several of one age
// together, that is told once something is known of it.
const partSeen = 0.15

// chainReader is how senders reads a chain: get asks the sources of names, ask
// the chain's node, and receipts the one asked what became of a transaction.
type chainReader struct {
	get           func(string) ([]byte, error)
	ask, receipts nodeAsk
	c             chainNode
	newest        mined
}

// seen is what the chain says of one that made a part of a change: the day since
// when it has been there, and what came of its transactions, a sentence, each ""
// where that is not known. code says it is a contract.
type seen struct {
	since, did string
	code       bool
}

// said is seen as sentences.
func (s seen) said() string {
	switch {
	case s.since == "":
		return s.did
	case s.code:
		return strings.TrimSpace("It was made on " + s.since + " or later. " + s.did)
	}
	return strings.TrimSpace("It sent its first transaction on " + s.since + " or later. " + s.did)
}

// seenOf is what is known of the contracts and the accounts told, by their
// address. s is the sample of the side of w that had more of them, and up says
// that was the later one: how old one was says nothing of a fall.
func (r chainReader) seenOf(w windows, s sampled, up bool, contracts, accounts []part) map[string]*seen {
	type one struct {
		address, method string
		by              func(sent) string
	}
	var of []one
	for _, a := range contracts {
		of = append(of, one{a.address, "eth_getCode", called})
	}
	for _, a := range accounts {
		of = append(of, one{a.address, "eth_getTransactionCount", sender})
	}
	out := map[string]*seen{}
	if len(of) == 0 {
		return out
	}
	var then []mined
	if up {
		then = r.blocksBefore(w.now)
	}
	got := make([]seen, len(of))
	together(len(of), sampleAtOnce, func(i int) {
		a := of[i]
		var there bool
		got[i].since, there = sinceWhen(r.ask, then, a.method, a.address)
		got[i].code = there && a.method == "eth_getCode"
		var own []sent
		for _, t := range s.txs {
			if a.by(t) == a.address {
				own = append(own, t)
			}
		}
		got[i].did = r.cameOfThem(own)
	})
	for i, a := range of {
		out[a.address] = &got[i]
	}
	return out
}

// ages is how long before a change the chain is asked whether one was there.
var ages = []time.Duration{0, 24 * time.Hour, week * 24 * time.Hour, monthDays * 24 * time.Hour}

// blocksBefore is a block about each of ages before t, as far back as the chain
// gives them.
func (r chainReader) blocksBefore(t time.Time) []mined {
	at, found := make([]mined, len(ages)), make([]bool, len(ages))
	together(len(ages), len(ages), func(i int) {
		at[i].at = t.Add(-ages[i])
		at[i].number, found[i] = blockMadeAt(r.ask, r.newest, at[i].at)
	})
	if i := slices.Index(found, false); i >= 0 {
		at = at[:i]
	}
	return at
}

// sinceWhen is the day a contract was made, or an account sent its first
// transaction, or one after it: that of the last of the blocks, the newest
// first, its code or the count of its transactions was not there at. It is ""
// for one older than all of them and where the node keeps nothing that old: the
// public ones of Ethereum, Arbitrum and Robinhood Chain do not. there says it is
// there now, which an address that is no contract has no code to be.
func sinceWhen(ask nodeAsk, blocks []mined, method, address string) (since string, there bool) {
	params := []string{fmt.Sprintf(`[%s,"latest"]`, jsonText(address))}
	for _, b := range blocks {
		params = append(params, fmt.Sprintf(`[%s,"0x%x"]`, jsonText(address), b.number))
	}
	got := ask(method, params)
	if there, _ = wasThere(got[0]); !there {
		return "", false
	}
	for i, raw := range got[1:] {
		switch before, ok := wasThere(raw); {
		case !ok:
			return "", true
		case !before:
			return dayOf(blocks[i]), true
		}
	}
	return "", true
}

// noneThere is a contract's code or an account's count where there is none, or
// the code that hands an account of a person to a contract, EIP-7702: an account
// that has it was not made then, and is no contract. Of the 50 addresses called
// the most on Gnosis Chain on 28 December 2026 three were such.
var noneThere = regexp.MustCompile(`(?i)^0x(0*|ef0100[0-9a-f]{40})$`)

// wasThere says a node gave an address code or a count of transactions above
// none, and whether it gave either.
func wasThere(raw json.RawMessage) (there, ok bool) {
	var s string
	if raw == nil || json.Unmarshal(raw, &s) != nil || !strings.HasPrefix(s, "0x") {
		return false, false
	}
	return !noneThere.MatchString(s), true
}

// seenRead is how many transactions of one are looked up, and seenLeast the
// fewest that say what came of them.
const (
	seenRead  = 60
	seenLeast = 20
	// mostOf is how many of those are told as most of them, more than half since
	// they are a few of many.
	mostOf = 0.6
)

// cameOfThem is what came of most of txs, "" where no one thing did.
func (r chainReader) cameOfThem(txs []sent) string {
	of, read := receiptsOf(r.receipts, r.c, txs, r.c.enough(seenRead))
	if len(read) < seenLeast {
		return ""
	}
	outs, tokens := outcomesOf(of, read, eventsOf(r.get, read))
	most := func(share float64, outcomes ...string) bool {
		n := 0
		for _, o := range outcomes {
			n += outs[o]
		}
		return float64(n) >= share*float64(len(read))
	}
	switch {
	case most(mostOf, outFailed):
		return "Most of them failed."
	case most(nearlyAll, outFailed, outNone):
		return "Nearly none of them moved a token."
	case most(mostOf, outTraded):
		return "Most of them traded on an exchange" + r.tokensSaid(", in ", tokens, len(read)) + "."
	case most(mostOf, outEther):
		return "Most of them only sent the chain's own coin."
	case most(mostOf, outTokens):
		if said := r.tokensSaid("", tokens, len(read)); said != "" {
			return "Most of them moved " + said + "."
		}
		return "Most of them moved tokens."
	}
	return ""
}

// tokensSaid is the names of the tokens that moved in most of the read
// transactions, the most first, after before, "" where none has a name.
func (r chainReader) tokensSaid(before string, tokens map[string]int, read int) string {
	list := mostFirst(tokens)
	list = list[:min(len(list), traceTokens)]
	symbols, _ := tokenSymbols(r.get, r.c.coins, list)
	var said []string
	for _, a := range list {
		if s := symbols[a]; s != "" && !slices.Contains(said, s) && float64(tokens[a]) >= mostOf*float64(read) {
			said = append(said, s)
		}
	}
	if len(said) == 0 {
		return ""
	}
	return before + andList(said)
}

// byAge is the contracts no source has a name for that are told, see seen,
// those made at one time together, since neither of the two behind most of OP
// Mainnet's rise of 24 December 2026 is it alone.
func byAge(n calledNames, m said, contracts, accounts []part, of func(part) seen) [][]part {
	var groups [][]part
	for _, a := range contracts {
		k := of(a)
		// One that sent as much as it was sent is told as an account.
		sends := slices.ContainsFunc(accounts, func(b part) bool { return b.address == a.address })
		if n.named(a.address) || sends || k.said() == "" {
			continue
		}
		i := slices.IndexFunc(groups, func(g []part) bool { return k.since != "" && of(g[0]).since == k.since })
		if i < 0 {
			i, groups = len(groups), append(groups, nil)
		}
		groups[i] = append(groups[i], a)
	}
	return slices.DeleteFunc(groups, func(g []part) bool {
		least := partSeen
		if of(g[0]).since == "" {
			least = aloneMuch
		}
		return m.share(allOf(g)) < least
	})
}

// fewMost is the most accounts told as the few that made a change together.
const fewMost = 30

// fewOf is what is told of all the accounts that surely sent more, or fewer:
// "" for one, for many, and where they made less than aloneMuch of the change
// together. Two weeks of transactions by a handful of accounts are no crowd, and
// often none of them is much alone: 28 accounts made the rise of
// Fraxtal that began on 22 December 2026, 24 of them new. s is the sample of the
// side of w that had more of them.
func (r chainReader) fewOf(w windows, s sampled, m said, up bool, accounts []part) string {
	all := allOf(accounts)
	if len(accounts) < 2 || len(accounts) > fewMost || m.share(all) < aloneMuch {
		return ""
	}
	var own []sent
	of := addressesOf(accounts)
	for _, t := range s.txs {
		if slices.Contains(of, t.From) {
			own = append(own, t)
		}
	}
	var did, since string
	atOnce(func() { did = r.cameOfThem(own) }, func() {
		if up {
			since = r.newSaid(r.blocksBefore(w.now), of)
		}
	})
	line := fmt.Sprintf("%s together sent %s, %s%s.", accountsSaid(len(of)), m.briefly(all), m.made(all), m.began)
	return sentences(slices.DeleteFunc([]string{line, did, since}, func(s string) bool { return s == "" }), " ")
}

// exactly is accounts, the largest change first, with how many transactions each
// sent by the chain's own count, which has every one: a few blocks gave an
// account of Linea 4,200 in the week to 24 December 2026, and it sent 7,642. They
// are as sampled where the node keeps nothing that old, and so is one whose count
// never moved, as of what a chain sends in an account's name. One the count has
// moving the other way is left out.
func (r chainReader) exactly(w windows, accounts []part) []part {
	if w.edges == ([4]int64{}) || len(accounts) == 0 {
		return accounts
	}
	of := accounts[:min(len(accounts), fewMost)]
	// The oldest first, which a node that forgets does not have.
	var sent [4][]float64
	read := func(i int) {
		params := make([]string, len(of))
		for j, a := range of {
			params[j] = fmt.Sprintf(`[%s,"0x%x"]`, jsonText(a.address), w.edges[i]-1)
		}
		for _, raw := range r.ask("eth_getTransactionCount", params) {
			if n, ok := countOf(raw); ok {
				sent[i] = append(sent[i], n)
			}
		}
	}
	read(2)
	if len(sent[2]) < len(of) {
		return accounts
	}
	others := []int{0, 1, 3}
	together(len(others), len(others), func(i int) { read(others[i]) })
	if slices.ContainsFunc(sent[:], func(n []float64) bool { return len(n) < len(of) }) {
		return accounts
	}
	var out []part
	for j, a := range of {
		b := a
		b.now, b.before = max(0, sent[1][j]-sent[0][j]), max(0, sent[3][j]-sent[2][j])
		switch {
		case b.now == 0 && b.before == 0:
			out = append(out, a)
		case b.now != b.before && b.rose() == a.rose():
			out = append(out, b)
		}
	}
	slices.SortStableFunc(out, func(a, b part) int { return cmp.Compare(math.Abs(b.now-b.before), math.Abs(a.now-a.before)) })
	return append(out, accounts[len(of):]...)
}

// countOf is the count of an account's transactions a node gave.
func countOf(raw json.RawMessage) (float64, bool) {
	var s string
	if raw == nil || json.Unmarshal(raw, &s) != nil {
		return 0, false
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 64)
	return float64(n), err == nil
}

// newSaid is how many of accounts sent their first transaction since the last of
// blocks, the newest first, that half of them or more were new at, "" for none.
func (r chainReader) newSaid(blocks []mined, accounts []string) string {
	for _, b := range blocks {
		params := make([]string, len(accounts))
		for i, a := range accounts {
			params[i] = fmt.Sprintf(`[%s,"0x%x"]`, jsonText(a), b.number)
		}
		n := 0
		for _, raw := range r.ask("eth_getTransactionCount", params) {
			there, ok := wasThere(raw)
			if !ok {
				return ""
			}
			if !there {
				n++
			}
		}
		if 2*n >= len(accounts) {
			return fmt.Sprintf("%d of the accounts sent their first transaction on %s or later.", n, dayOf(b))
		}
	}
	return ""
}

// dayOf is the day of a block found by its time, which it is off by up to
// blockNear.
func dayOf(b mined) string { return b.at.Add(-blockNear).Format("2 January") }

func addressesOf(parts []part) []string {
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = p.address
	}
	return out
}

// allOf is parts as one.
func allOf(parts []part) part {
	var all part
	for _, p := range parts {
		all.before, all.now = all.before+p.before, all.now+p.now
	}
	return all
}

// mostlyFrom is the account that sent nearly all of a sample's transactions to
// the contracts to, "" for none.
func mostlyFrom(s sampled, to []string) string {
	from, all := map[string]int{}, 0
	for _, t := range s.txs {
		if slices.Contains(to, called(t)) {
			from[t.From]++
			all++
		}
	}
	if all == 0 {
		return ""
	}
	if one := mostFirst(from)[0]; float64(from[one]) >= nearlyAll*float64(all) {
		return one
	}
	return ""
}
