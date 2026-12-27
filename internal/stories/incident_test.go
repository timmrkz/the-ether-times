package stories

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// news is items of one story each unless the meaning ties them: a headline and
// under it the sentence that names who it is about.
func news(headlines ...string) []store.Item {
	var out []store.Item
	for i, h := range headlines {
		title, text, _ := strings.Cut(h, "|")
		it := item(fmt.Sprint(i), fmt.Sprintf("https://%d.example/post", i), title, text)
		it.At = day.Add(time.Duration(i) * time.Minute)
		out = append(out, it)
	}
	return out
}

// What came of an event stands in the story of the event, so the user has one
// story to read, research and write rather than two to merge, issue 659. Most
// headlines are of the briefs of 12 to 27 December 2026, each alike in
// meaning as a theme is, which joins nothing by itself.
func TestWhatCameOfAnEventJoinsIt(t *testing.T) {
	t.Parallel()
	const (
		halt    = "Manta Pacific Halts Blocks as Bithumb Freezes MANTA Transfers|Blocks on Manta Pacific stopped, and so did transfers at Bithumb."
		restart = "Manta Pacific restarts block output after network interruption|The team behind Manta Pacific said blocks are back."
		theft   = "Christmas Day Exploit Drains Coinbase of Up to $85.6 Million|Money of the company was taken from Coinbase through a bug."
		freeze  = "Bybit freezes about 604,000 USDC linked to Coinbase exploit|The exchange said that Bybit holds a part of what was taken from Coinbase."
		gala    = "Gala Bridge hacked: $4,630,000 lost on Ethereum|A flaw in the bridge of Gala was used."
		evaa    = "TON Lending Protocol EVAA Halts Pools After $1.21M Exploit|The team of EVAA paused every pool."
		twins   = "Audited DeFi Protocols Panoptic and EVAA Lose $1.5M in Twin Exploits|Audits did not help EVAA."
	)
	panoptic := store.Item{ID: "event", Kind: "event", Title: "Panoptic V2 hacked: $404,500 lost on Ethereum", At: day.Add(-time.Hour)}
	for name, c := range map[string]struct {
		items []store.Item
		meant float32
		want  int
	}{
		"a halt and its restart":           {items: news(halt, restart), meant: 0.70, want: 1},
		"a theft and a freeze of it":       {items: news(theft, freeze), meant: 0.73, want: 1},
		"alike no more than any two":       {items: news(theft, freeze), meant: 0.69, want: 2},
		"a halt and a theft":               {items: news("Coinbase halts withdrawals|Users of Coinbase wait.", theft), meant: 0.73, want: 2},
		"a theft and other news of it":     {items: news("Coinbase lists a token|A new token is on Coinbase.", theft), meant: 0.73, want: 2},
		"a recap of two thefts joins none": {items: append(news(evaa, twins, gala), panoptic), meant: 0.74, want: 4},
		"two thefts one firm told of": {items: news("PeckShield: Butter Router Drained|The firm PeckShield says the router of Butter lost it.",
			"PeckShield: Hylo Exploited|On Solana a flash loan emptied what lenders left at Hylo, by the count of PeckShield."), meant: 0.74, want: 2},
		"two thefts by one country": {items: news("FBI Exposes Fake Companies Behind North Korean Crypto Theft|The agency FBI says that North Korean teams did it.",
			"North Korea Linked to Nearly $8B in Crypto Theft|A report has hackers of North Korea take most of it."), meant: 0.71, want: 2},
		"two thefts on one chain": {items: news("Lending Pool Exploited on Base|A pool on Base lost it.", "Attackers Drain a Base Bridge|A bridge to Base lost it."), meant: 0.74, want: 2},
		"an outage and a halt of a token": {items: news("Coinbase Outage Leaves Users Unable to Trade|For two hours nobody could log in at Coinbase.",
			"Coinbase Halts BLUR Trading|Holders of the token BLUR can still withdraw."), meant: 0.72, want: 2},
		"a theft and a breach of data there": {items: news(theft, "Coinbase Customer Data Stolen in Breach of Support Vendor|Names and addresses of clients of Coinbase are for sale."), meant: 0.71, want: 2},
		"two thefts of crypto":               {items: news("Crypto Fund Hacked|Someone wrote that Crypto was gone.", "Attackers Drain Crypto Wallets|The headline about Crypto was short."), meant: 0.74, want: 2},
		"two thefts of one day":              {items: news("Friday Hack Empties a Pool|It was on Friday at noon.", "Bridge Drained Friday|Everyone left early on Friday."), meant: 0.74, want: 2},
		"two thefts of one month":            {items: news("December Hack Empties a Pool|It was in December at noon.", "Bridge Drained in December|Everyone left early in December."), meant: 0.74, want: 2},
		"two thefts at Christmas": {items: news("1M GNOT Stolen on Christmas Eve Halts Gno.land Transfers|On Christmas Eve GNOT was minted out of nothing.",
			"Christmas Eve Exploit Hits o2 Exchange, Losses Kept to Protocol Liquidity|Late on Christmas Eve someone emptied it."), meant: 0.71, want: 2},
		"two thefts of funds": {items: news("Hackers Move Stolen Funds|He said Funds once, and wrote of funds, more funds and funds again.", "Bridge Attack Leaves Users Without Funds|Users ask for their funds."), meant: 0.74, want: 2},
		"two flaws of one project": {items: news("CVE-2026-146862: Execution API: kwargs stored unencrypted in the metadata database|The CVE has a fix, and so has the API.",
			"CVE-2026-146861: DagWarnings API leaks code the user cannot read|A CVE of the project, in its API."), meant: 0.71, want: 2},
		"two tokens one exchange halts": {items: news("Coinbase Halts BLUR Trading|From January trading of BLUR ends at Coinbase.",
			"Coinbase Halts DOLO Trading|Holders of the lending token DOLO can still withdraw, wrote Coinbase."), meant: 0.78, want: 2},
	} {
		tied, _ := ties(c.items, happenings(c.items), func(int, int) float32 { return c.meant })
		if got := parts(tied); got != c.want {
			t.Errorf("%s: %d stories, want %d, ties %v", name, got, c.want, tied)
		}
	}
}

// parts is into how many stories the ties part the items, chained.
func parts(tied [][]int) int {
	seen, n := make([]bool, len(tied)), 0
	for i := range tied {
		if seen[i] {
			continue
		}
		n++
		for queue := []int{i}; len(queue) > 0; queue = queue[1:] {
			if !seen[queue[0]] {
				seen[queue[0]] = true
				queue = slices.Concat(queue, tied[queue[0]])
			}
		}
	}
	return n
}
