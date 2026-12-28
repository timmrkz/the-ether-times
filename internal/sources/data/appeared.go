package data

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A contract nobody has a name for is not nobody: the one that made 62 % of
// Ink's jump of 23 December 2026 was made in that very hour, and in the 14
// hours after not one of its calls looked up moved a token. Both are read from
// the chain, whatever a contract is called. So of whoever made partSeen of a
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

// seen is what the chain says of one that made a part of a change: how old it
// was, by the words of ages, and what came of its transactions, a sentence,
// each "" where that is not known. code says it is a contract.
type seen struct {
	age, did string
	code     bool
}

// said is seen as sentences.
func (s seen) said() string {
	switch {
	case s.age == "":
		return s.did
	case s.code:
		return strings.TrimSpace("It was made " + s.age + ". " + s.did)
	}
	return strings.TrimSpace("It sent its first transaction " + s.age + ". " + s.did)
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
	var then []int64
	if up {
		then = r.blocksBefore(w.now)
	}
	got := make([]seen, len(of))
	together(len(of), sampleAtOnce, func(i int) {
		a := of[i]
		var there bool
		got[i].age, there = ageOf(r.ask, then, a.method, a.address)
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

// ages is how long before a change the chain is asked whether one was there,
// and what is said of one that was not.
var ages = []struct {
	before time.Duration
	said   string
}{
	{0, "in that time"},
	{24 * time.Hour, "less than a day before"},
	{week * 24 * time.Hour, "less than a week before"},
	{monthDays * 24 * time.Hour, "less than 30 days before"},
}

// blocksBefore is the block made at each of ages before t, as far back as the
// chain gives them.
func (r chainReader) blocksBefore(t time.Time) []int64 {
	at, found := make([]int64, len(ages)), make([]bool, len(ages))
	together(len(ages), len(ages), func(i int) { at[i], found[i] = blockMadeAt(r.ask, r.newest, t.Add(-ages[i].before)) })
	if i := slices.Index(found, false); i >= 0 {
		at = at[:i]
	}
	return at
}

// ageOf is when a contract was made, or an account sent its first transaction,
// by the words of ages: whether its code, or the count of its transactions, was
// there at each of the blocks. It is "" for one older than all of them and where
// the node keeps nothing that old: the public ones of Arbitrum, Mantle and
// Robinhood Chain do not. there says it is there now, which an address that is
// no contract has no code to be.
func ageOf(ask nodeAsk, blocks []int64, method, address string) (age string, there bool) {
	params := []string{fmt.Sprintf(`[%q,"latest"]`, address)}
	for _, b := range blocks {
		params = append(params, fmt.Sprintf(`[%q,"0x%x"]`, address, b))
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
			return ages[i].said, true
		}
	}
	return "", true
}

// noneThere is a contract's code or an account's count where there is none.
var noneThere = regexp.MustCompile(`^0x0*$`)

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
	const half = 0.5
	switch {
	case most(half, outFailed):
		return "Most of them failed."
	case most(nearlyAll, outFailed, outNone):
		return "Nearly none of them moved a token."
	case most(half, outTraded):
		return "Most of them traded on an exchange" + r.tokensSaid(", in ", tokens, len(read)) + "."
	case most(half, outEther):
		return "Most of them only sent the chain's own coin."
	case most(half, outTokens):
		if said := r.tokensSaid("", tokens, len(read)); said != "" {
			return "Most of them moved " + said + "."
		}
		return "Most of them moved tokens."
	}
	return ""
}

// tokensSaid is the names of the tokens that moved in a quarter of the read
// transactions or more, the most first, after before, "" where none has a name.
func (r chainReader) tokensSaid(before string, tokens map[string]int, read int) string {
	list := mostFirst(tokens)
	list = list[:min(len(list), traceTokens)]
	symbols, _ := tokenSymbols(r.get, r.c.coins, list)
	var said []string
	for _, a := range list {
		if s := symbols[a]; s != "" && !slices.Contains(said, s) && 4*tokens[a] >= read {
			said = append(said, s)
		}
	}
	if len(said) == 0 {
		return ""
	}
	return before + andList(said)
}

// byAge is the contracts no source has a name for that are told, see seen,
// those made at one time together: four of them took 58 % of Ink's rise of 22
// December 2026, and none more than 20 %.
func byAge(n calledNames, contracts, accounts []part, of func(part) seen) [][]part {
	var groups [][]part
	for _, a := range contracts {
		k := of(a)
		// One that sent as much as it was sent is told as an account.
		sends := slices.ContainsFunc(accounts, func(b part) bool { return b.address == a.address })
		if n.named(a.address) || sends || k.said() == "" {
			continue
		}
		i := slices.IndexFunc(groups, func(g []part) bool { return k.age != "" && of(g[0]).age == k.age })
		if i < 0 {
			i, groups = len(groups), append(groups, nil)
		}
		groups[i] = append(groups[i], a)
	}
	return slices.DeleteFunc(groups, func(g []part) bool {
		least := partSeen
		if of(g[0]).age == "" {
			least = aloneMuch
		}
		return allOf(g).share < least
	})
}

// allOf is parts as one.
func allOf(parts []part) part {
	var all part
	for _, p := range parts {
		all.before, all.now, all.share = all.before+p.before, all.now+p.now, all.share+p.share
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
