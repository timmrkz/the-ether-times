package stories

import (
	"slices"
	"testing"
	"time"

	"ethertimes/internal/store"
)

var day = time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)

func item(id, url, title, text string, links ...string) store.Item {
	return store.Item{ID: id, URL: url, Title: title, Text: text, Links: links, At: day, Kind: "post"}
}

// continued is it as a reply of its author to their own post at post.
func continued(it store.Item, post string) store.Item {
	it.Continues = post
	return it
}

// grouped puts a and b into a brief and says whether they became one
// story.
func grouped(t *testing.T, a, b store.Item) bool {
	t.Helper()
	b.At = a.At.Add(time.Minute)
	br := &store.Brief{Items: []store.Item{a, b}}
	Apply(br, Plan(br, nil, nil).Joinings)
	return len(br.Stories) == 1
}

// Item pairs group as expected, see the spec's Build batches.
func TestItemPairsGroupAsExpected(t *testing.T) {
	t.Parallel()
	release := "https://github.com/ethereum/go-ethereum/releases/tag/v1.17.0"
	cases := []struct {
		name string
		a, b store.Item
		one  bool
	}{
		{"the same page", item("a", "https://blog.ethereum.org/2026/12/10/fusaka", "Fusaka", ""),
			item("b", "https://blog.ethereum.org/2026/12/10/fusaka/", "", "Read this"), true},
		{"a post that links the page", item("a", release, "Geth v1.17.0", ""),
			item("b", "https://x.com/alice/status/1", "", "Geth shipped", release), true},
		{"a quote of a post", item("a", "https://x.com/alice/status/77", "", "The devnet is live"),
			item("b", "https://x.com/bob/status/78", "", "Big", "https://x.com/i/status/77"), true},
		{"a post that shares a cast", item("a", "https://explorer.neynar.com/0x1a2b3c4d5e6f708192a3b4c5d6e7f80912345678", "", "Fault proofs are live"),
			item("b", "https://x.com/bob/status/9", "", "Look", "https://farcaster.xyz/jessepollak/0x1a2b3c4d"), true},
		{"two casts of one account", item("a", "https://explorer.neynar.com/0x1a2b3c4d5e6f708192a3b4c5d6e7f80912345678", "", "One", "https://farcaster.xyz/jessepollak"),
			item("b", "https://explorer.neynar.com/0x9f3a6b1c2d4e5f60718293a4b5c6d7e8f9012345", "", "Two", "https://farcaster.xyz/jessepollak"), false},
		{"two posts that link an account named like a hash", item("a", "https://x.com/alice/status/1", "", "Follow", "https://farcaster.xyz/0xdeadbeef"),
			item("b", "https://x.com/bob/status/2", "", "Also follow", "https://farcaster.xyz/0xdeadbeef"), false},
		{"two posts of one forum thread", item("a", "https://ethresear.ch/t/shorter-slots/23001", "Shorter slots", ""),
			item("b", "https://ethresear.ch/t/shorter-slots/23001/4", "", "A reply"), true},
		{"an EIP's title and its page", item("a", "https://x.com/alice/status/1", "", "EIP-7702 moves to final"),
			item("b", "https://github.com/ethereum/EIPs/pull/9", "Move EIP-7702 to Final", "", "https://eips.ethereum.org/EIPS/eip-7702"), true},
		{"nearly the same words", item("a", "https://a.example/1", "", "Lending market pauses after an oracle misprices collateral on mainnet today"),
			item("b", "https://b.example/2", "", "Lending market pauses after the oracle misprices collateral on mainnet"), true},
		{"two pages of one site's front page", item("a", "https://a.example/one", "", "One", "https://ethereum.org/"),
			item("b", "https://b.example/two", "", "Two", "https://ethereum.org"), false},
		{"two posts of one account", item("a", "https://x.com/alice/status/1", "", "One", "https://x.com/alice"),
			item("b", "https://x.com/alice/status/2", "", "Two", "https://x.com/alice"), false},
		{"a post and its author's reply under it", item("a", "https://x.com/alice/status/1", "", "The audit of our core contracts is complete"),
			continued(item("b", "https://x.com/alice/status/2", "", "Find the report here", "https://github.com/alice/core/tree/main/audits"), "https://x.com/alice/status/1"), true},
		{"a text that names a few EIPs", item("a", "https://a.example/1", "", "EIP-1 and EIP-2 compared"),
			item("b", "https://b.example/2", "", "EIP-1 again"), true},
		{"a roundup of many EIPs", item("a", "https://a.example/1", "", "This week: EIP-1, EIP-2, EIP-3 and EIP-4"),
			item("b", "https://b.example/2", "", "EIP-1 again"), false},
		{"two articles whose texts name a standard in passing", item("a", "https://a.example/1", "Bridge moves its token to a new contract", "The ERC-20 token keeps its name"),
			item("b", "https://b.example/2", "Exchange ends deposits from one rollup", "Any ERC-20 sent after Friday is lost"), false},
		{"an article whose text names the EIP a post is about", item("a", "https://a.example/1", "Wallet maker asks for a faster signature", "It would sign for accounts under EIP-8141"),
			item("b", "https://x.com/alice/status/1", "", "EIP-8141 is in the next fork"), true},
		{"two articles whose texts name an EIP in passing", item("a", "https://a.example/1", "Wallet maker asks for a faster signature", "It would sign for accounts under EIP-8141"),
			item("b", "https://b.example/2", "Block builders agree on a new limit", "The limit leaves room for EIP-8141"), false},
		{"an article whose text names an EIP beside another", item("a", "https://a.example/1", "Breakout call one", "On the agenda: EIP-8571, then EIP-8141"),
			item("b", "https://x.com/alice/status/1", "", "EIP-8141 is in the next fork"), false},
		{"a title on tokens and an article that names their standard", item("a", "https://a.example/1", "ERC-20 approvals may outlive a change of keys", ""),
			item("b", "https://b.example/2", "Bridge moves its token to a new contract", "The ERC-20 token keeps its name"), false},
		{"an article whose title names the EIP a post is about", item("a", "https://a.example/1", "What EIP-8141 changes for wallets", ""),
			item("b", "https://x.com/alice/status/1", "", "EIP-8141 is in the next fork"), true},
		{"one repository's release", item("a", "https://github.com/ethereum/consensus-specs/releases/tag/v1.7.0", "v1.7.0", ""),
			item("b", "https://x.com/carol/status/5", "", "Spec release is out", "https://github.com/ethereum/consensus-specs/commit/4630"), true},
		{"a pull request and a release of one repository", item("a", "https://github.com/ethereum/consensus-specs/pull/4630", "Add the fork choice for shorter slots", ""),
			item("b", "https://x.com/carol/status/5", "", "Spec release is out", "https://github.com/ethereum/consensus-specs/releases/tag/v1.7.0"), false},
		{"the same news in other words", item("a", "https://a.example/1", "", "Lido pauses staking on Arbitrum, Optimism, Base and Linea for maintenance"),
			item("b", "https://b.example/2", "", "Staking through Lido on Base, Linea, Optimism and Arbitrum is paused while the team does maintenance"), true},
		{"unrelated", item("a", "https://a.example/1", "", "Rollup turns on fault proofs on its testnet for everyone this week"),
			item("b", "https://b.example/2", "", "DAO votes to hold part of its treasury in stablecoins from next month"), false},
	}
	for _, c := range cases {
		if got := grouped(t, c.a, c.b); got != c.one {
			t.Errorf("%s: one story %v, want %v", c.name, got, c.one)
		}
	}
}

// A post on one EIP, a forum topic that names it beside another, and an
// article that names only that other one are three pieces of news: no chain
// of names given in passing ties the article to the post.
func TestNamesInPassingChainNoStories(t *testing.T) {
	t.Parallel()
	br := &store.Brief{Items: []store.Item{
		item("post", "https://x.com/alice/status/1", "", "A bad signer could empty every account", "https://eips.ethereum.org/EIPS/eip-8571"),
		item("topic", "https://forum.example/t/breakout-one/9", "Breakout call one", "On the agenda: EIP-8571, then EIP-8141"),
		item("article", "https://a.example/1", "Wallet maker asks for a faster signature", "It would sign for accounts under EIP-8141"),
	}}
	Apply(br, Plan(br, nil, nil).Joinings)
	if len(br.Stories) != 3 {
		t.Fatalf("three pieces of news make %d stories", len(br.Stories))
	}
}

// A recap thread, its author's replies each linking another piece of
// news, does not pull them all into one story: its posts stand apart,
// each with the news it links, as the review of 16 December 2026 found.
func TestARecapThreadKeepsItsNewsApart(t *testing.T) {
	t.Parallel()
	release := "https://github.com/ethereum/go-ethereum/releases/tag/v1.17.0"
	forum := "https://governance.aave.com/t/raise-the-supply-cap/24001"
	br := &store.Brief{Items: []store.Item{
		item("head", "https://x.com/alice/status/1", "", "What happened this week, a thread"),
		continued(item("geth", "https://x.com/alice/status/2", "", "Geth shipped", release), "https://x.com/alice/status/1"),
		continued(item("aave", "https://x.com/alice/status/3", "", "Aave votes", forum), "https://x.com/alice/status/2"),
		item("release", release, "Geth v1.17.0", ""),
		item("topic", forum, "Raise the supply cap", ""),
	}}
	Apply(br, Plan(br, nil, nil).Joinings)
	for _, s := range br.Stories {
		if slices.Contains(s.Items, "release") && slices.Contains(s.Items, "topic") {
			t.Fatalf("the thread joined two pieces of news into one story: %v", s.Items)
		}
	}
	if len(br.Stories) != 3 {
		t.Errorf("%d stories, want the thread's first post, the release and the vote", len(br.Stories))
	}
}

// A story keeps its ID and items: grouping again only adds, and an item
// of a later collection joins the story it belongs to.
func TestGroupingOnlyAdds(t *testing.T) {
	t.Parallel()
	br := &store.Brief{Items: []store.Item{item("a", "https://a.example/1", "One", "")}}
	Apply(br, Plan(br, nil, nil).Joinings)
	first := br.Stories[0]
	if first.ID != StoryID(br.Items[0]) || first.Headline != "One" {
		t.Fatalf("story %+v", first)
	}
	br.Stories[0].State = store.StateAccept
	br.Items = append(br.Items, item("b", "https://x.com/c/status/9", "", "Look", "https://a.example/1"),
		item("c", "https://c.example/3", "Three", ""))
	changed := Apply(br, Plan(br, nil, nil).Joinings)
	if len(br.Stories) != 2 || br.Stories[0].ID != first.ID || br.Stories[0].State != store.StateAccept ||
		len(br.Stories[0].Items) != 2 || len(changed) != 2 {
		t.Errorf("stories %+v, changed %v", br.Stories, changed)
	}
	if g := Plan(br, nil, nil); len(g.Joinings) != 0 || len(g.Joins) != 0 {
		t.Errorf("grouping again gave %+v, want nothing", g)
	}
}

// sentBrief is a brief that went out with the story of it.
func sentBrief(id string, it store.Item) store.Brief {
	b := store.Brief{ID: id, Items: []store.Item{it}, Link: "https://paragraph.com/p/1"}
	b.Stories = []store.Story{{ID: StoryID(it), Items: []string{it.ID}}}
	b.Order = []string{b.Stories[0].ID}
	return b
}

func TestHeadline(t *testing.T) {
	t.Parallel()
	if h := Headline(item("a", "u", "  A title ", "text")); h != "A title" {
		t.Errorf("headline %q", h)
	}
	if h := Headline(item("a", "u", "", "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen")); h != "one two three four five six seven eight nine ten eleven twelve thirteen fourteen …" {
		t.Errorf("headline %q", h)
	}
}

func FuzzKeys(f *testing.F) {
	f.Add("https://x.com/a/status/1", "EIP-1 title", "text EIP-2")
	f.Add("https://ethresear.ch/t/x/1/2", "", "")
	f.Add("::", "", "")
	f.Fuzz(func(t *testing.T, url, title, text string) {
		for _, k := range keys(store.Item{URL: url, Title: title, Text: text, Links: []string{url}}, nil) {
			if k == "" {
				t.Error("an empty key")
			}
		}
	})
}

// Two hacks DefiLlama lists with no page of their own both link to its
// page of hacks, and are two stories all the same. A post that links to
// the same page is not about either.
func TestEventsJoinNothingByTheirLink(t *testing.T) {
	t.Parallel()
	hack := func(id, title string) store.Item {
		return store.Item{ID: id, Source: 7, Kind: "event", At: day, URL: "https://defillama.com/hacks", Title: title}
	}
	if grouped(t, hack("a", "Bebop hacked: $5,300,000 lost"), hack("b", "Dory hacked: $2,314,164 lost on Arbitrum")) {
		t.Error("two hacks became one story")
	}
	says := " What failed: Protocol Logic. What was hit: DeFi Protocol. An attacker drained the lending pools on Solana through unauthorized withdrawals, and the team paused the protocol."
	omni, lava := hack("o", "Omnipair hacked: $165,000 lost on Solana"), hack("l", "Lavarage hacked: $262,000 lost on Solana")
	omni.Text, lava.Text = omni.Title+says, lava.Title+says
	if grouped(t, omni, lava) {
		t.Error("two hacks told in alike words became one story")
	}
	omni.Kind = "article"
	if !grouped(t, omni, lava) {
		t.Error("the words of the two hacks are not alike enough to show anything")
	}
	post := store.Item{ID: "p", Source: 8, Kind: "post", At: day, URL: "https://x.com/a/status/1", Links: []string{"https://defillama.com/hacks"}, Text: "This year's hacks"}
	if grouped(t, hack("a", "Bebop hacked: $5,300,000 lost"), post) {
		t.Error("a post linking to the list of hacks joined a hack")
	}
}

// Findings join only the findings of their own place: two chains of one
// chart, a list and its chart, read the same words with other numbers and
// link one page, and are each a story of their own. Two findings of one
// place are one story.
func TestFindingsJoinOnlyByTheirPlace(t *testing.T) {
	t.Parallel()
	finding := func(id, place, title string) store.Item {
		return store.Item{ID: id, Source: 7, Kind: "finding", Place: place, At: day,
			URL: "https://www.growthepie.com/fundamentals/transaction-count", Title: title,
			Text: title + ". A week before it was lower, the highest in a year, the series below the items says how it went over the year."}
	}
	base := finding("a", "txcount/base", "Weekly transactions on Base at a record 12 million")
	arb := finding("b", "txcount/arbitrum", "Weekly transactions on Arbitrum One at a record 13 million")
	if grouped(t, base, arb) {
		t.Error("findings of two chains became one story")
	}
	again := finding("c", "txcount/base", "Weekly transactions on Base passes 10 million")
	if !grouped(t, base, again) {
		t.Error("two findings of one place are two stories")
	}
}

// A price's finding joins the same asset's on another exchange, so a fall
// Coinbase and Kraken both show is one story, and never another asset's.
func TestPricesJoinByTheirAssetOnEveryExchange(t *testing.T) {
	t.Parallel()
	price := func(id string, source int64, place, symbol, url string) store.Item {
		title := symbol + " down 12 % in a day"
		return store.Item{ID: id, Source: source, Kind: "finding", Place: place, Author: symbol, At: day, URL: url, Title: title,
			Text: title + ". A fall this large over a day came once in the 730 days before."}
	}
	coinbase := price("a", 7, "price/ETH-USD", "ETH", "https://www.coinbase.com/price/eth")
	// The asset's name is the exchange's, so it is no key: the product is.
	kraken := price("b", 8, "price/ETH-USD", "Ether", "https://www.kraken.com/convert/eth/usd")
	if !grouped(t, coinbase, kraken) {
		t.Error("ETH's fall on two exchanges is two stories")
	}
	aave := price("c", 8, "price/AAVE-USD", "AAVE", "https://www.kraken.com/convert/aave/usd")
	if grouped(t, coinbase, aave) {
		t.Error("ETH's and AAVE's falls became one story")
	}
	gap := price("d", 9, "gap/ETH-USD", "ETH", "https://www.coinbase.com/price/eth")
	gap.Title = "ETH up to 3.0 % cheaper on Kraken than on Coinbase for 3 hours"
	if !grouped(t, kraken, gap) {
		t.Error("ETH's fall and the gap between exchanges beside it are two stories")
	}
	// ETH against bitcoin is an asset of its own, apart from ETH in
	// dollars, and one story on every exchange.
	btc := price("e", 7, "cross/ETH-BTC", "ETH/BTC", "https://www.coinbase.com/converter/eth/btc")
	if grouped(t, coinbase, btc) {
		t.Error("ETH's fall in dollars and in bitcoin became one story")
	}
	if !grouped(t, btc, price("f", 8, "cross/ETH-BTC", "ETH/BTC", "https://www.kraken.com/convert/eth/btc")) {
		t.Error("ETH's fall in bitcoin on two exchanges is two stories")
	}
	// A coin off its peg on two exchanges is one story.
	usdt := price("g", 7, "peg/USDT-USD", "USDT", "https://www.coinbase.com/price/usdt")
	usdt.Title = "USDT at $0.9871, 1.29 % under its dollar peg"
	if !grouped(t, usdt, price("h", 8, "peg/USDT-USD", "USDT", "https://www.kraken.com/convert/usdt/usd")) {
		t.Error("USDT off its peg on two exchanges is two stories")
	}
	// Two tokens of staked ETH off their pegs are one story, apart from
	// ETH's own fall.
	steth := price("i", 9, "staked/steth-eth", "ETH staked as stETH", "https://data.chain.link/feeds/ethereum/mainnet/steth-eth")
	steth.Title = "stETH 1.4 % under the ETH behind it"
	weeth := price("j", 9, "staked/weeth-eth", "ETH staked as weETH", "https://data.chain.link/feeds/ethereum/mainnet/weeth-eth")
	weeth.Title = "weETH 1.7 % under the ETH behind it"
	if !grouped(t, steth, weeth) {
		t.Error("stETH and weETH off their pegs are two stories")
	}
	if grouped(t, coinbase, steth) {
		t.Error("ETH's fall and stETH off its peg became one story")
	}
}

// A measure of data availability joins the same measure on another site,
// so the week of blobs Blobscan and growthepie both show is one story,
// each number confirming the other, and never another measure or chain.
// A place of any other kind stays the place of its own site.
func TestBlobMeasuresJoinOnEverySiteThatReadsThem(t *testing.T) {
	t.Parallel()
	finding := func(id string, source int64, place, url, title string) store.Item {
		return store.Item{ID: id, Source: source, Kind: "finding", Place: place, At: day, URL: url, Title: title,
			Text: title + ". A week before it was higher, the series below the items says how it went over the year."}
	}
	blobscan := finding("a", 7, "da_blob_count/da_ethereum_blobs", "https://blobscan.com/stats",
		"Weekly blobs posted to Ethereum down 22 % in a week")
	growthepie := finding("b", 8, "da_blob_count/da_ethereum_blobs", "https://www.growthepie.com/data-availability/blob-count",
		"Weekly blobs posted to Ethereum down 21 % in a week")
	if !grouped(t, blobscan, growthepie) {
		t.Error("the same week of blobs on two sites is two stories")
	}
	burn := finding("c", 7, "da_fees_paid/da_ethereum_blobs", "https://blobscan.com/stats",
		"Weekly ETH burned by blob fees up 771 % in 30 days")
	if grouped(t, blobscan, burn) {
		t.Error("the blobs and their fees became one story")
	}
	celestia := finding("d", 8, "da_blob_count/da_celestia", "https://www.growthepie.com/data-availability/blob-count",
		"Weekly blobs posted to Celestia down 30 % in a week")
	if grouped(t, growthepie, celestia) {
		t.Error("Ethereum's and Celestia's blobs became one story")
	}
	// A rollup's row joins the one of the same rollup on the other site,
	// whatever each counts, issue 388.
	leads := finding("g", 7, "da_consumers/da_ethereum_blobs/Base", "https://blobscan.com/stats",
		"Base passes Robinhood Chain to lead blobs posted to Ethereum")
	backed := finding("h", 8, "da_consumers/da_ethereum_blobs/Base", "https://www.growthepie.com/data-availability/da-consumers",
		"Base passes Robinhood Chain to lead data posted to Ethereum in blobs")
	if !grouped(t, leads, backed) {
		t.Error("the same rollup's move on two sites is two stories")
	}
	if grouped(t, leads, finding("i", 8, "da_consumers/da_ethereum_blobs/Ink", backed.URL, "Ink up 159 % in a week in data posted to Ethereum in blobs, far from the rest of the top 7")) {
		t.Error("the moves of two rollups became one story")
	}
	other := finding("e", 9, "fees/base", "https://example.com/base", "Weekly fees on Base at a record $2 million")
	if grouped(t, finding("f", 8, "fees/base", "https://www.growthepie.com/fundamentals/fees-paid-by-users", other.Title), other) {
		t.Error("a place of another kind joined across sites")
	}
}

// What one chain's charts say of one thing is one story: Ink's
// transactions, operations and active addresses all rose in the week to
// 21 December 2026, and Tim merged the three by hand. A chain whose
// addresses rose as its operations fell, another chain, and what its
// token is worth are stories of their own.
func TestWhatOneChainsChartsSayTogetherIsOneStory(t *testing.T) {
	t.Parallel()
	finding := func(id string, source int64, place, title string, was, is float64) store.Item {
		return store.Item{ID: id, Source: source, Kind: "finding", Place: place, At: day, URL: "https://example.com/" + id, Title: title, Text: title + ".", Measure: store.MeasureWeek,
			Series: &store.Series{Unit: "count", First: day.AddDate(0, 0, -7), Values: []float64{was, was, was, was, was, was, was, is}}}
	}
	used := finding("a", 7, "txcount/ink", "Weekly transactions on Ink up 99 % in a week", 6_772_282, 13_461_677)
	operations := finding("b", 8, "project-activity/ink", "Weekly operations on Ink up 99 % in a week", 6_791_907, 13_489_391)
	addresses := finding("c", 7, "daa/ink", "Daily active addresses on Ink, weekly average up 57 % in a week", 7_635, 12_007)
	token := finding("d", 7, "market_cap/ink", "Market cap of Ink's token up 44 % in a week", 10, 14.4)
	diluted := finding("e", 7, "fdv/ink", "Fully diluted value of Ink's token up 44 % in a week", 20, 28.8)
	secured := finding("f", 7, "tvl/ink", "Value secured by Ink down 42 % in a week", 7_479_230, 4_368_392)
	also := finding("g", 8, "project-tvs/ink", "Value secured by Ink down 41 % in a week", 7_479_230, 4_412_746)
	// Down over 30 days, and up a little in the last of its weeks.
	month := finding("m", 8, "project-activity/ink", "Weekly operations on Ink down 40 % in 30 days", 6_000_000, 6_100_000)
	month.Measure = ""
	// The two of 27 December 2026: a round number passed in a week that rose,
	// and a row of the rollups' data, which has no series.
	passes := finding("n", 7, "txcount/ink", "Weekly transactions on Ink passes 20 million for the first time", 8_800_000, 20_100_000)
	passes.Measure = ""
	posted := finding("o", 7, "da_consumers/da_ethereum_blobs/Ink", "Ink up 111 % in a week in data posted to Ethereum in blobs, far from the rest of the top 7", 0, 0)
	posted.Series = nil
	leads := posted
	leads.ID, leads.Measure, leads.Title = "p", "", "Ink passes Base to lead data posted to Ethereum in blobs"
	shrinks := posted
	shrinks.ID, shrinks.Quiet, shrinks.Title = "q", true, "Ink down 60 % in a week in data posted to Ethereum in blobs, far from the rest of the top 7"
	named := func(it store.Item, about string) store.Item {
		it.About = about
		return it
	}
	// growthepie and ETHBEAT have IDs of their own for the chain.
	era := named(finding("r", 7, "txcount/zksync_era", "Weekly transactions on ZKsync Era up 77 % in a week, after a fall", 100, 177), "ZKsync Era")
	era2 := named(finding("s", 8, "project-activity/zksync2", "Weekly operations on ZKsync Era up 78 % in a week", 100, 178), "ZKsync Era")
	for _, tc := range []struct {
		a, b store.Item
		want bool
	}{
		{used, operations, true},
		{used, month, false},
		{passes, posted, true},
		{passes, month, false},
		{passes, leads, false},
		{passes, shrinks, false},
		{era, era2, true},
		{era, named(used, "Ink"), false},
		{used, addresses, true},
		{operations, addresses, true},
		{token, diluted, true},
		{secured, also, true},
		{used, token, false},
		{used, secured, false},
		{operations, finding("h", 8, "project-activity/soneium", "Weekly operations on Soneium up 26 % in a week", 133_188, 179_362), false},
		{finding("i", 7, "daa/soneium", "Daily active addresses on Soneium, weekly average up 38 % in a week", 2_755, 3_809),
			finding("j", 8, "project-activity/soneium", "Weekly operations on Soneium down 26 % in a week", 179_362, 133_188), false},
		// The chart of every layer 2 is of no one chain.
		{finding("k", 8, "tvl/", "DeFi TVL on Ethereum up 9 % in a week", 10, 10.9), finding("l", 9, "tvl/", "TVL on Solana up 9 % in a week", 10, 10.9), false},
	} {
		if got := grouped(t, tc.a, tc.b); got != tc.want {
			t.Errorf("%q and %q in one story: %v, want %v", tc.a.Title, tc.b.Title, got, tc.want)
		}
	}
}

// A story is headed by the newest finding of the place its headline
// names, once grouping puts a newer one in it, by an item joining it or
// by a story joining it. Goliath AMM's row said 3rd from its first
// finding while the newer one in the same story said 4th, report of 18
// December 2026, issue 287. An older finding, one of another place and
// a headline that names no finding change nothing.
func TestADataStoryIsHeadedByItsNewestFinding(t *testing.T) {
	t.Parallel()
	const goliath = "dexs-kinds/Prop AMM/Goliath AMM"
	finding := func(id, place, title string, days int) store.Item {
		return store.Item{ID: id, Kind: "finding", Place: place, At: day.AddDate(0, 0, days), Title: title}
	}
	third := finding("third", goliath, "Goliath AMM climbs to 3rd in Prop AMM volume on Ethereum, from 7th", -1)
	fourth := finding("fourth", goliath, "Goliath AMM climbs to 4th in Prop AMM volume on Ethereum, from 7th", 0)
	fifth := finding("fifth", goliath, "Goliath AMM climbs to 5th in Prop AMM volume on Ethereum, from 7th", -2)
	hook := finding("hook", "dexs-kinds//Hook-based AMM", "Hook-based AMM passes CLMM to lead DEX volume on Ethereum", 1)
	news := store.Item{ID: "news", Kind: "article", At: day, Title: "Goliath AMM opens on Ethereum"}

	b := &store.Brief{Items: []store.Item{third, fourth, fifth, hook, news}}
	Apply(b, []Joining{{Item: "third", Story: "g", New: true}, {Item: "hook", Story: "g"}, {Item: "fifth", Story: "g"}})
	if b.Stories[0].Headline != third.Title {
		t.Errorf("headed %q after an older finding and another place's joined, want %q", b.Stories[0].Headline, third.Title)
	}
	Apply(b, []Joining{{Item: "fourth", Story: "g"}})
	if b.Stories[0].Headline != fourth.Title {
		t.Errorf("headed %q after a newer finding of its place joined, want %q", b.Stories[0].Headline, fourth.Title)
	}

	b = &store.Brief{Items: []store.Item{third, fourth, news}}
	Apply(b, []Joining{{Item: "third", Story: "k", New: true}, {Item: "fourth", Story: "gone", New: true}, {Item: "news", Story: "n", New: true}})
	if !Join(b, "k", "gone", nil) || b.Stories[0].Headline != fourth.Title {
		t.Errorf("headed %q after a story with a newer finding of its place joined it, want %q", b.Stories[0].Headline, fourth.Title)
	}
	if !Join(b, "n", "k", nil) || b.Stories[0].Headline != news.Title {
		t.Errorf("a story headed by news is headed %q after findings joined it, want %q", b.Stories[0].Headline, news.Title)
	}
}
