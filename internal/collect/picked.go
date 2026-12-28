package collect

import (
	"slices"

	"ethertimes/internal/store"
)

// Picked are sources picked for Tim on 21 December 2026, when Collect gave
// too few good stories of the ecosystem and of what happens on chain.
// Each was checked that day: a feed or forum by reading it, an X account
// by the account DefiLlama lists for a protocol or chain with money on
// Ethereum, but for the on-chain watchers, whose names are the ones they
// are known by. None was among Tim's sources in any state that day. Each is among the starting sources of its kind, see
// Readers, so AddStarting adds each one the app has in no state: a folder
// gets them once, and one Tim removes stays removed.
//
// X reads are paid, inside the month's budget in Settings, so the X
// accounts are those Tim took when he merged the list.
var Picked = []store.Source{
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
	// happen, those that post most about Ethereum and in English.
	{Kind: store.KindX, Address: "https://x.com/lookonchain"},
	{Kind: store.KindX, Address: "https://x.com/OnchainLens"},
	{Kind: store.KindX, Address: "https://x.com/zachxbt"},
	{Kind: store.KindX, Address: "https://x.com/CyversAlerts"},
	// Free and primary: essays, compiler bugs, audits and disclosures.
	{Kind: store.KindFeed, Address: "https://vitalik.eth.limo/feed.xml"},
	{Kind: store.KindFeed, Address: "https://www.soliditylang.org/feed.xml"},
	{Kind: store.KindFeed, Address: "https://www.openzeppelin.com/news/rss.xml"},
	{Kind: store.KindFeed, Address: "https://blog.arbitrum.io/rss/"},
	// Flashbots' own articles, which Tim asked for on 24 December 2026.
	// Its forum is another site, a source of its own.
	{Kind: store.KindFeed, Address: "https://writings.flashbots.net/rss.xml"},
	// The regulators in their own words, which Tim asked for on 28 December
	// 2026: "it's great to actually get news from the source in terms of
	// regulation. SEC, CFTC, etc." Seven of the eight stories on regulation in
	// his briefs of 14 to 27 December came from wires alone. Most of what
	// these give is not about crypto and is set aside, see silent in
	// internal/stories/aside.go. The Federal Register prints the rules of
	// every agency of the United States, so it is asked for those whose text
	// names crypto, in any of the agencies' words for it: with the first five
	// alone the order against the exchange MEXC of 8 December was not among
	// them, which speaks of virtual currency. ESMA is the regulator behind MiCA, and the OCC licenses
	// the banks that issue stablecoins.
	{Kind: store.KindFeed, Address: "https://www.sec.gov/news/pressreleases.rss"},
	{Kind: store.KindFeed, Address: "https://www.sec.gov/news/statements.rss"},
	{Kind: store.KindFeed, Address: "https://www.cftc.gov/RSS/RSSGP/rssgp.xml"},
	{Kind: store.KindFeed, Address: "https://www.cftc.gov/RSS/RSSST/rssst.xml"},
	{Kind: store.KindFeed, Address: "https://www.federalregister.gov/api/v1/documents.rss?conditions%5Bterm%5D=stablecoin+%7C+%22crypto+asset%22+%7C+%22digital+asset%22+%7C+blockchain+%7C+ethereum+%7C+bitcoin+%7C+tokenized+%7C+tokenization+%7C+%22virtual+currency%22+%7C+%22distributed+ledger%22+%7C+%22decentralized+finance%22+%7C+%22digital+commodity%22&order=newest"},
	{Kind: store.KindFeed, Address: "https://www.esma.europa.eu/rss.xml"},
	{Kind: store.KindFeed, Address: "https://www.occ.gov/rss/occ_news.xml"},
	// Governance forums of the protocols and layer 2s above that have one
	// the app did not read.
	{Kind: store.KindForum, Address: "https://forum.safefoundation.org"},
	{Kind: store.KindForum, Address: "https://forum.ssv.network"},
	{Kind: store.KindForum, Address: "https://forum.scroll.io"},
	{Kind: store.KindForum, Address: "https://community.starknet.io"},
}

// picked are the sources of Picked of kind k, the starting sources the
// table gives that kind.
func picked(k store.SourceKind) []store.Source {
	var out []store.Source
	for _, s := range Picked {
		if s.Kind == k {
			out = append(out, s)
		}
	}
	return slices.Clip(out)
}
