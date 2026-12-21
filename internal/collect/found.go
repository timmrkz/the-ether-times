package collect

import (
	"slices"

	"ethertimes/internal/store"
)

// Found are sources found for Tim on 21 December 2026, when Collect gave
// too few good stories of the ecosystem and of what happens on chain.
// Each was checked that day: a feed or forum by reading it, an X account
// by the account DefiLlama lists for a protocol or chain with money on
// Ethereum, but for the on-chain watchers, whose names are the ones they
// are known by. Each is among the starting sources of its kind, see
// Readers, so AddStarting adds each one the app has in no state: a folder
// gets them once, and one Tim removes stays removed.
//
// X reads are paid, inside the month's budget in Settings, so the X
// accounts are those Tim took when he merged the list.
var Found = []store.Source{
	// The protocols that hold most of Ethereum's money, in their own words.
	{Kind: store.KindX, Address: "https://x.com/aave"},
	{Kind: store.KindX, Address: "https://x.com/ssv_network"},
	{Kind: store.KindX, Address: "https://x.com/ethena"},
	{Kind: store.KindX, Address: "https://x.com/SkyEcosystem"},
	{Kind: store.KindX, Address: "https://x.com/Morpho"},
	{Kind: store.KindX, Address: "https://x.com/eigencloud"},
	{Kind: store.KindX, Address: "https://x.com/ether_fi"},
	{Kind: store.KindX, Address: "https://x.com/sparkfinance"},
	{Kind: store.KindX, Address: "https://x.com/CurveFinance"},
	{Kind: store.KindX, Address: "https://x.com/Uniswap"},
	{Kind: store.KindX, Address: "https://x.com/Rocket_Pool"},
	{Kind: store.KindX, Address: "https://x.com/0xfluid"},
	{Kind: store.KindX, Address: "https://x.com/pendle_fi"},
	// The layer 2s: launches, upgrades and incidents.
	{Kind: store.KindX, Address: "https://x.com/arbitrum"},
	{Kind: store.KindX, Address: "https://x.com/BuildOnBase"},
	{Kind: store.KindX, Address: "https://x.com/Optimism"},
	{Kind: store.KindX, Address: "https://x.com/Starknet"},
	{Kind: store.KindX, Address: "https://x.com/LineaBuild"},
	{Kind: store.KindX, Address: "https://x.com/zksync"},
	{Kind: store.KindX, Address: "https://x.com/Scroll_ZKP"},
	{Kind: store.KindX, Address: "https://x.com/unichain"},
	{Kind: store.KindX, Address: "https://x.com/inkonchain"},
	{Kind: store.KindX, Address: "https://x.com/megaeth"},
	{Kind: store.KindX, Address: "https://x.com/Lighter_xyz"},
	// On-chain watchers: whale moves, liquidations and exploits as they
	// happen.
	{Kind: store.KindX, Address: "https://x.com/lookonchain"},
	{Kind: store.KindX, Address: "https://x.com/OnchainLens"},
	{Kind: store.KindX, Address: "https://x.com/spotonchain"},
	{Kind: store.KindX, Address: "https://x.com/EmberCN"},
	{Kind: store.KindX, Address: "https://x.com/zachxbt"},
	{Kind: store.KindX, Address: "https://x.com/CyversAlerts"},
	// Free and primary: essays, compiler bugs, audits and disclosures.
	{Kind: store.KindFeed, Address: "https://vitalik.eth.limo/feed.xml"},
	{Kind: store.KindFeed, Address: "https://www.soliditylang.org/feed.xml"},
	{Kind: store.KindFeed, Address: "https://www.openzeppelin.com/news/rss.xml"},
	{Kind: store.KindFeed, Address: "https://blog.arbitrum.io/feed/"},
	// Governance forums of the protocols and layer 2s above that have one
	// the app did not read.
	{Kind: store.KindForum, Address: "https://forum.safefoundation.org"},
	{Kind: store.KindForum, Address: "https://forum.ssv.network"},
	{Kind: store.KindForum, Address: "https://forum.scroll.io"},
	{Kind: store.KindForum, Address: "https://community.starknet.io"},
}

// found are the sources of Found of kind k, the starting sources the
// table gives that kind.
func found(k store.SourceKind) []store.Source {
	var out []store.Source
	for _, s := range Found {
		if s.Kind == k {
			out = append(out, s)
		}
	}
	return slices.Clip(out)
}
