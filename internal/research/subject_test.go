package research

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// What a story is about is read from its headline, whatever way that is
// written, and a story whose headline names nothing has no subject.
func TestAStoryIsAboutTheNamesOfItsHeadline(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		headline, text string
		finding        bool
		want           []string
	}{
		{headline: "57.76%: Kleros to put half its work into AI from 2027",
			text: "The vote of the Kleros cooperative passed.", want: []string{"Kleros"}},
		// Names side by side are one name, and general ones none alone.
		{headline: "Ethereum Foundation Warning Spurs $118M Tornado Cash Outflow",
			text: "A warning sent users of Tornado Cash running. The Ethereum Foundation spoke of a flaw.",
			want: []string{"Tornado Cash", "Tornado", "Cash"}},
		// The first word is a name unless the items write it small.
		{headline: "Panoptic V2 hacked: $404,500 lost on Ethereum",
			text: "Lost to a flaw in its accounting.", finding: true, want: []string{"Panoptic V2", "Panoptic"}},
		{headline: "Suspected flaw found in the vaults of Morpho",
			text: "A suspected flaw in Morpho was found.", want: []string{"Morpho"}},
		{headline: "X Layer enters the top 10 of value secured by layer 2s",
			text: "The value secured by X Layer passed that of Ink.", finding: true, want: []string{"X Layer"}},
		// A small letter first, and capitals inside.
		{headline: "bopAMM up 289 % in a week", text: "Volume of bopAMM rose.", finding: true, want: []string{"bopAMM"}},
		{headline: "Sky\u2019s vault lost $2.66B", text: "The vault of Sky lost deposits.", want: []string{"Sky"}},
		// News of a thing with no name is about what it opens with.
		{headline: "Tokenized money market funds cross $3 billion in SEC-tracked data",
			text: "The tokenized money market funds grew. Such money market funds file with the SEC.",
			want: []string{"SEC", "money market", "market funds"}},
		// What a dashboard counts is counted of every chain.
		{headline: "Weekly transactions on Ink up 30 % in a week",
			text: "The weekly transactions on Ink rose. No other weekly transactions did.", finding: true, want: []string{"Ink"}},
		// What opens a post is no name.
		{headline: "UPDATE: This whale swapped its bitcoin for ether", text: "UPDATE: This whale swapped its bitcoin for ether.", want: nil},
		{headline: "UK stablecoin rules cap issuance", text: "The stablecoin rules of the UK are out.", want: nil},
		// A first word is a guess, so it is never the only name.
		{headline: "Paying the validators costs more than it brings", text: "The validators are paid more.", want: nil},
		{headline: "", text: "", want: nil},
	} {
		if got := subjectOf(c.headline, c.text, c.finding, nil); !slices.Equal(got.names, c.want) || got.none() != (c.want == nil) {
			t.Errorf("%q is about %q, want %q", c.headline, got.names, c.want)
		}
	}
}

// written is how the 4,383 items of the user's report of 22 December
// 2026 write a word: in how many in small letters and in how many with a
// capital.
func written(word string) ways {
	n := map[string][2]int32{
		"world": {96, 32}, "swarm": {5, 2}, "another": {295, 21}, "sells": {22, 7}, "largest": {170, 6}, "creditor": {6, 1},
		"genesis": {70, 11}, "trading": {364, 75}, "median": {38, 11}, "digital": {212, 87}, "galaxy": {0, 21}, "bitgo": {0, 12},
		"base": {246, 171}, "curve": {108, 25}, "panoptic": {0, 5}, "tokenized": {144, 66}, "gold": {29, 14}, "pauses": {31, 2},
		"lighter": {3, 5}, "paying": {43, 5}, "russian": {0, 17}, "duma": {0, 7}, "prison": {10, 3}, "terms": {175, 5}, "rattle": {5, 19},
		"draft": {111, 47}, "adjusts": {4, 6}, "pools": {120, 22}, "twocrypto": {0, 4}, "flaw": {40, 6}, "withdrawal": {60, 20}, "verifiable": {15, 3}, "inference": {11, 4}, "llamalend": {4, 6},
	}[strings.ToLower(word)]
	return ways{small: n[0], capital: n[1]}
}

// article is text as an article has it, whose end is the headlines of other
// news.
func article(text string) string {
	return strings.Repeat("The price rose and then it fell. ", 50) + text
}

// The pages of the user's report of 22 December 2026: research read some
// 40 of other news, since a word of the headline stood somewhere in
// them, and drafts told them, 7 of 8 on Swarm. It left out pages on
// mining in Russia for a story of the Russian Duma. Each story is here
// with the pages it got wrong and one it needs.
func TestAnEverydayWordOfAHeadlineIsNoName(t *testing.T) {
	t.Parallel()
	type page struct {
		title, link, text string
		want              bool
	}
	for _, c := range []struct {
		headline, text string
		finding        bool
		more           []store.Item
		pages          []page
	}{
		{headline: "Value secured by World Chain up 27 % in a week", text: "The value secured by World Chain was $248 million.", finding: true, pages: []page{
			{"USD1 Supply Drops 63%", "https://news.example/usd1", "World Liberty Financial cut the supply of USD1. World Liberty said the world changed.", false},
			{"World Chain users shrink", "https://news.example/wc", "Fewer people use it.", true},
			{"Total value secured", "https://growthepie.example/tvs", "Behind it stand Ink and World Chain.", true},
		}},
		{headline: "It's official: Swarm is coming home to @ethereum.", text: "It's official: Swarm is coming home to @ethereum. In summer 2027, Swarm's postage batch contracts will move.", pages: []page{
			{"ERC-8568: Swarm Entropy Framework", "https://forum.example/t/erc-8568-swarm-entropy-framework", "The Swarm Entropy Framework measures how swarms allocate work.", false},
			{"A post", "https://x.com/a/status/1", "Over the weekend, a swarm of agents wrote a parser. The agent swarm proved it.", false},
			{"Storage on Ethereum", "https://news.example/storage", "Files are kept by Swarm, which pays with postage.", true},
			{"Docs", "https://docs.swarm.example/postage", "Buy a batch.", true},
			{"Swarm to move its contracts", "https://news.example/move", "They leave Gnosis.", true},
			{"Drones", "https://news.example/drones", "It is called the Drone Swarm by all.", false},
			{"Where files go", "https://news.example/files", article("More news: Swarm comes home"), false},
		}},
		{headline: "GENESIS TRADING'S LARGEST CREDITOR SELLS ANOTHER $14.71M IN ETH The creditor deposited another 9,950",
			text: "GENESIS TRADING'S LARGEST CREDITOR SELLS ANOTHER $14.71M IN ETH The creditor deposited another 9,950 of them today, likely for sale, as it did in the week before.", pages: []page{
				{"Metaplanet Bitcoin Transfers", "https://news.example/metaplanet", "The largest holder moved another 100 BTC. It is the largest move.", false},
				{"erigon: refuse a beacon node", "https://github.com/erigontech/erigon/pull/28008", "Another client checks the genesis block.", false},
				{"A post", "https://x.com/a/status/2", "The largest creditor of Genesis Trading keeps selling.", true},
			}},
		{headline: "Median L2 transaction costs dropped to $0.0008", text: "Median L2 transaction costs dropped to $0.0008.", pages: []page{
			{"Bill Gates Warns of Weekly AI Cyberattacks", "https://news.example/gates", "The median firm takes a day. Median losses rose.", false},
			{"L2 fees", "https://news.example/fees", "The median L2 now costs less than a cent.", true},
		}},
		{headline: "Galaxy Digital Ordered to Pay BitGo $100M", text: "A court ordered Galaxy Digital to pay BitGo.", pages: []page{
			{"Virtual currencies", "https://news.example/virtual", "Digital money is digital. Digital coins are too.", false},
			{"The merger", "https://news.example/merger", "Galaxy had walked away from it.", true},
		}},
		// The items write the sign only first, and it is the only name.
		{headline: "RARI up 41 % in a day", text: "RARI was $0.1105 on 21 December 2026.", finding: true, pages: []page{
			{"Bitcoin Miner Revenue Falls to $20M", "https://news.example/miners", "Miners earned less.", false},
			{"Rarible price", "https://prices.example/rarible", "RARI trades at $0.11.", true},
		}},
		// A name other news knows, though the items write it only first.
		{headline: "Panoptic pauses V2 markets after a security incident", text: "Panoptic paused its markets.", pages: []page{
			{"Sei proposal pairs keys", "https://news.example/sei", "A proposal of Sei.", false},
			{"Panoptic halts", "https://news.example/panoptic", "It lost $405,000.", true},
		}},
		// A headline with no name is about what its items' titles name.
		{headline: "Out of extra precautions, new borrows have been paused on ...", text: "Out of extra precautions, new borrows have been paused on selected llamalend markets, the curve team said.",
			more: []store.Item{{ID: "b", Title: "Curve Finance pauses LlamaLend loans", Text: "It paused LlamaLend. The team of Curve spoke."},
				{ID: "c", Title: "The Conflux chain halts", Text: "It paused."}}, pages: []page{
				{"30-Hour Conflux Finality Halt Ended", "https://news.example/conflux", "Out of caution the chain was paused.", false},
				{"86 pools changed after a flaw", "https://news.example/pools", "The emergency DAO of Curve changed them.", true},
			}},
		// An everyday word is a name beside others too.
		{headline: "Curve Adjusts 86 Ethereum Pools After Twocrypto Withdrawal Flaw", text: "The team of Curve changed pools after a flaw in Twocrypto.", pages: []page{
			{"Fees raised", "https://news.example/fees", "The emergency DAO of Curve raised them.", true},
			{"Bonds", "https://news.example/bonds", "The yield curve rose. The Yield Curve Report says so.", false},
		}},
		{headline: "Weekly operations on Lighter down 23 % in a week", text: "On Lighter they were 1.2 billion.", finding: true, pages: []page{
			{"Blobs", "https://news.example/blobs", "A lighter client keeps fewer of them.", false},
			{"Perps", "https://news.example/perps", "Traders leave Lighter.", true},
		}},
		// Kinds of a thing are on nearly every page.
		{headline: "PancakeSwap AMM up 1024 % in a week in AMM volume on Ethereum", text: "The PancakeSwap AMM grew.", finding: true, pages: []page{
			{"Ekubo", "https://github.example/ekubo", "Ekubo is an AMM.", false},
			{"PancakeSwap fees", "https://news.example/cake", "They fell.", true},
		}},
		{headline: "Coinbase and Kraken join U.S. stock trading", text: "Coinbase and Kraken join U.S. stock trading, said Coinbase and Kraken.", pages: []page{
			{"A bakery", "https://bakery.example", "Call us, or write to us.", false},
			{"Kraken grows", "https://news.example/kraken", "It adds stocks.", true},
		}},
		// What a headline without a name repeats is no name of its story.
		{headline: "The fastest path to pqai consensus: pq-orbit", text: "The fastest path to pqai consensus: pq-orbit. We think pqai consensus is the way.", pages: []page{
			{"EIP-8302: Post-Quantum Orbit Consensus", "https://eips.example/8302", "Orbits sign blocks.", true},
		}},
		// The chain a hack was on is not what it is about.
		{headline: "DexFi Aggregator hacked: $1,200,000 lost on Base and Arbitrum", text: "The attacker took the keys.", finding: true, pages: []page{
			{"Base DEX volume", "https://defillama.com/dexs/chain/base", "Volume on Base was $899 million. Base leads.", false},
			{"Arbitrum DEX volume", "https://defillama.com/dexs/chain/arbitrum", "Volume on Arbitrum. Arbitrum follows.", false},
			{"DexFi Aggregator", "https://defillama.com/protocol/dexfi-aggregator", "Fees.", true},
		}},
		// Unless it names nothing else.
		{headline: "Fees triple on Base", text: "Fees on Base tripled.", pages: []page{
			{"Base DEX volume", "https://news.example/base", "Volume on Base was $899 million.", true},
			{"Gas on Scroll", "https://news.example/scroll", "It fell.", false},
		}},
		{headline: "Russian Duma Passes Bill Establishing 5-Year Prison Terms for Illegal Crypto Mining", text: "The Russian Duma passed a bill on mining.", pages: []page{
			{"Biggest Bitcoin miner BitRiver headed for bankruptcy", "https://news.example/russias-biggest-bitcoin-miner-bitriver", "Its head is detained.", true},
			{"KuCoin challenges a ban", "https://news.example/kucoin", "The sanctions are on Russia.", true},
			// The site's list of other news at the end of the page.
			{"Cardano's Leios reaches its first release", "https://news.example/leios", article("Dec 22, 2026 Russian Duma passes crypto mining bill"), false},
			{"The bill in full", "https://news.example/bill", article("The Duma voted. The Duma sends it on."), true},
		}},
		{headline: "Tokenized Stocks Nearly Catch Tokenized Gold on Market Cap", text: "The tokenized stocks grew. All tokenized stocks are worth nearly as much as Tokenized Gold.", pages: []page{
			{"Voting", "https://news.example/voting", "Holders of tokenized stocks may vote.", true},
			{"Tokenized assets hit $50 billion", "https://news.example/assets", "They grew.", true},
			{"Gold prices slide", "https://news.example/gold", "The price of gold fell. Stocks fell too.", false},
		}},
		{headline: "Today, with @SuccinctLabs, we're introducing Draft ERC-8551", text: "Today, with @SuccinctLabs, we're introducing Draft ERC-8551.", pages: []page{
			{"TRC-3009 Draft Enables Sponsored Gas Fees", "https://news.example/tron", "The Draft is on Tron.", false},
			{"Partner with us", "https://forms.example/1", "Succinct proves programs.", true},
		}},
	} {
		s := store.Story{ID: "s", Items: []string{"a"}, Headline: c.headline}
		items := append([]store.Item{{ID: "a", URL: "https://own.example/a", Text: c.text}}, c.more...)
		if c.finding {
			items[0].Kind, items[0].Title = "finding", c.headline
		}
		st := newState(&store.Research{}, s, items, nil, written)
		for _, p := range c.pages {
			if got := st.aboutStory(store.Lead{Link: p.link}, Page{Title: p.title, Text: p.text}); got != p.want {
				t.Errorf("%q is about %+v: page %q is the story's: %v, want %v", c.headline, st.subject, p.title, got, p.want)
			}
		}
	}
}

// A post's headline is only its first words, so one cut before it names
// anything says nothing of what the post is about, and what the items
// name does: the title of an item, or the post's own words and the
// account it was posted by. A name given as an example is not the news.
func TestAPostCutBeforeItsNamesIsAboutWhatItGoesOnToName(t *testing.T) {
	t.Parallel()
	const node = "Node operators run client software and trust that it matches its source. Right now they cannot check that. "
	post := func(text string) store.Item {
		return store.Item{URL: "https://x.com/builders_fund/status/1", Kind: "post", Author: "@builders_fund", Name: "Builders Fund", Text: text}
	}
	for _, c := range []struct {
		says     string
		headline string
		items    []store.Item
		want     []string
	}{
		{"the accounts it names, not the examples", "Node operators run client software and trust that it matches …",
			[]store.Item{post(node + "@ada_xyz works with 12 clients, including Geth, Lighthouse, and Prysm, on it. More: https://t.co/2SX. @ethereumfndn pays.")},
			[]string{"Builders Fund", "ada_xyz"}},
		{"a name in small letters by its parts and number", "last week we launched a network with 24k validators. next up: …",
			[]store.Item{post("last week we launched a network with 24k validators. next up: orb-devnet-1 with 75k, a layer-2 of 1-in-10.")},
			[]string{"Builders Fund", "orb-devnet-1"}},
		{"the title of the first item", "We dealt with 87 incidents over the past week …",
			[]store.Item{{URL: "https://radar.example/week", Kind: "article", Author: "Ada Byron", Title: "SEAL weekly stats", Text: "We dealt with 87 incidents over the past week."}},
			[]string{"SEAL"}},
		{"the title of another that names who posted it", "We dealt with 87 incidents over the past week …",
			[]store.Item{
				{URL: "https://x.com/_SEAL_Org/status/1", Kind: "post", Author: "@_SEAL_Org", Text: "We dealt with 87 incidents over the past week."},
				{URL: "https://radar.example/week", Kind: "article", Title: "SEAL weekly stats", Text: "We dealt with 87 incidents over the past week."},
			},
			[]string{"SEAL"}},
		{"an article's text, never who wrote it", "Migrating the state live, on half the hardware",
			[]store.Item{{URL: "https://forum.example/1", Kind: "topic", Author: "Ada Byron", Title: "Migrating the state live, on half the hardware", Text: "Work is underway to replace the tree with PBT. The change needs a migration."}},
			[]string{"PBT"}},
		{"never the link it was cut at", "We dealt with the worst week so far https://t.co/2SXa",
			[]store.Item{post("We dealt with the worst week so far https://t.co/2SXa @ada_xyz")},
			[]string{"Builders Fund", "ada_xyz"}},
		{"a name after a like that lists nothing", "it all went down so fast today …",
			[]store.Item{post("it all went down so fast today. it looks like KelpDAO was hit, unlike others, like MorphoLabs.")},
			[]string{"Builders Fund", "KelpDAO"}},
	} {
		text := ""
		for _, it := range c.items {
			text += it.Title + "\n" + it.Text + "\n"
		}
		if got := subjectIn(c.headline, c.items, text, false, written); !slices.Equal(got.names, c.want) {
			t.Errorf("%s: about %q, want %q", c.says, got.names, c.want)
		}
	}
}

// A story whose headline names nothing took every page the archive gave
// that shares a word with it: 26 of the 30 facts of one about the
// releases of Ethereum's clients were of other news, and closed every
// question of Settings, report of 24 December 2026, issue 553.
func TestAPostCutBeforeItsNamesTakesNoOtherNews(t *testing.T) {
	t.Parallel()
	const link, own = "https://x.com/builders_fund/status/1", "@ada_xyz works with 12 clients, including Geth, to make their releases reproducible."
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: "Node operators run client software and trust that it matches its source …"}
	items := []store.Item{{ID: "a", URL: link, Kind: "post", Author: "@builders_fund", Name: "Builders Fund",
		Text: "Node operators run client software and trust that it matches its source. " + own}}
	read := pages{
		link:                            {Text: own},
		"https://github.com/a/docs/1":   {Title: "Fix the docs of client software", Text: "Geth uses the gas limit of the block, client software of Geth does."},
		"https://news.example/zcash":    {Title: "Client software of Zcash is out", Text: "Zcash asks operators to run new client software."},
		"https://news.example/releases": {Title: "Releases anyone can check", Text: "The work of ada_xyz on client software began in May."},
	}
	archive := ArchiveFrom(slices.Values(briefs([]store.Item{
		{URL: "https://github.com/a/docs/1", Title: read["https://github.com/a/docs/1"].Title, Text: read["https://github.com/a/docs/1"].Text},
		{URL: "https://news.example/zcash", Title: read["https://news.example/zcash"].Title, Text: read["https://news.example/zcash"].Text},
		{URL: "https://news.example/releases", Title: read["https://news.example/releases"].Title, Text: read["https://news.example/releases"].Text},
	})), nil)
	res, given := aboutIn(t, s, items, read, nil, 0, archive)
	if want := []string{link, "https://news.example/releases"}; !slices.Equal(given, want) {
		t.Errorf("the model read %q, want the post and the page on its news, %q", given, want)
	}
	for _, f := range res.Facts {
		if strings.Contains(f.Quote, "gas limit") || strings.Contains(f.Quote, "Zcash") {
			t.Errorf("kept %q, a fact of other news", f.Quote)
		}
	}
	if len(res.Facts) != 2 {
		t.Errorf("%d facts, want the story's own two", len(res.Facts))
	}
}

// A page about other news that names the story's subject is read, and
// what it says of its own news is kept with its bridge, the page's own
// sentence that joins it to the story, so a draft can say how the two
// belong together. Without one it never enters the file. It closes no
// question of Settings, only one the story raised, or the note. Every
// fact of a page the story leads to is the story's own, and so is every
// one of a short page, a post, that names what the story is about.
func TestAFactOfOtherNewsKeepsItsBridge(t *testing.T) {
	t.Parallel()
	const own, settings = 1, 2
	const joins = "The fund is larger than Kleros is."
	// Two pages that begin alike are one, so each begins its own way.
	long := func(begins, text string) string { return strings.Repeat(begins+" ", 100) + "\n" + text }
	s, items := kleros()
	items[0].Links = []string{"https://news.example/budget"}
	s.Research = &store.Research{Questions: []store.Question{{ID: own, Text: "Who else does?", Own: true, State: store.QuestionOpen}}}
	read := pages{
		items[0].URL: {Title: "The vote", Text: long("The hall was full.", "The cooperative of Kleros voted to put half its work into AI."),
			Links: []string{"https://news.example/franklin", "https://news.example/jurors", "https://x.com/ada/status/1", "https://github.com/court/rules", "https://news.example/prices"}},
		"https://news.example/budget":    {Title: "Budget", Text: long("The count took an hour.", "It passed with 57.76 % of the votes.")},
		"https://news.example/franklin":  {Title: "Franklin leads", Text: long("Markets were quiet.", "Its fund holds $3.2 billion.\nIt began in 2021.\nIts rival did so in May.\nThe fund is larger than Kleros is.\nMore news: Kleros votes.")},
		"https://news.example/jurors":    {Title: "What Kleros pays", Text: long("Courts are slow.", "A juror earns PNK.")},
		"https://x.com/ada/status/1":     {Title: "A post by Ada", Text: "I am a juror of Kleros.\nIt pays well."},
		"https://news.example/prices":    {Title: "Prices", Text: long("It was a slow day.", "Its price fell 3 %.\nKleros votes.\nMore: Kleros pays.")},
		"https://github.com/court/rules": {Title: "Rules", Text: long("This is the text of the rules.", "A ruling takes three jurors.")},
	}
	// Each sentence the model notes, and the question it says it answers.
	notes := []struct {
		quote   string
		answers int
		bridge  string
		want    bool
	}{
		{"The cooperative of Kleros voted to put half its work into AI.", 0, "", true},
		{"It passed with 57.76 % of the votes.", 0, "", true},
		{"Its fund holds $3.2 billion.", settings, joins, true},
		{"It began in 2021.", 0, joins, true},
		{"Its rival did so in May.", own, joins, true},
		{joins, settings, "", true},
		{"Its price fell 3 %.", settings, "", false},
		{"A juror earns PNK.", 0, "", true},
		{"It pays well.", 0, "", true},
		{"A ruling takes three jurors.", 0, "", true},
	}
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		var facts []string
		for _, n := range notes {
			if strings.Contains(user, n.quote) {
				facts = append(facts, fmt.Sprintf(`{"quote":%q,"answers":[%d]}`, n.quote, n.answers))
			}
		}
		return `{"facts":[` + strings.Join(facts, ",") + `],"links":[{"n":1,"for":[1]},{"n":2,"for":[1]},{"n":3,"for":[1]},{"n":4,"for":[1]},{"n":5,"for":[1]}],"note":"a page"}`
	}}
	strayed, beside := 0, 0
	res, c, err := Run{Model: m.ask, Read: read.read, Questions: []string{"Compared to what?", "Why this way?", "Since when?"}, Told: func(t Turn) { strayed, beside = strayed+t.Strayed, beside+t.Beside }}.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		i := slices.IndexFunc(res.Facts, func(f store.Fact) bool { return strings.Contains(f.Quote, n.quote) })
		if (i >= 0) != n.want {
			t.Errorf("%q is in the file: %v, want %v", n.quote, i >= 0, n.want)
			continue
		}
		if i < 0 {
			continue
		}
		if res.Facts[i].Beside != n.bridge {
			t.Errorf("%q has beside it %q, want %q", n.quote, res.Facts[i].Beside, n.bridge)
		}
		if n.answers == 0 || n.bridge != "" && n.answers == settings {
			continue
		}
		q := res.Questions[slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.ID == n.answers })]
		if !slices.Equal(q.Answer, []int{res.Facts[i].ID}) {
			t.Errorf("%q is answered by %v, want only %q", q.Text, q.Answer, n.quote)
		}
	}
	if c.Strayed != 1 || strayed != 1 {
		t.Errorf("%d facts of other news left out, %d by turn, want 1", c.Strayed, strayed)
	}
	// The history of the run says it on the row of the page.
	onPages := 0
	for _, p := range res.Trail {
		onPages += p.Strayed
	}
	if onPages != 1 {
		t.Errorf("the pages read say %d facts of other news were left out, want 1", onPages)
	}
	if c.Beside != 3 || beside != 3 {
		t.Errorf("%d facts of other news kept with a bridge, %d by turn, want 3", c.Beside, beside)
	}
}

// The sorting reads the facts of other news apart from the story's own,
// under what joins them, and what it answers cannot mix the two: a fact
// of the story never gives way to one of other news, a side of the story
// rests on none, and they leave the file first when it is full.
func TestTheSortingKeepsOtherNewsBesideTheStory(t *testing.T) {
	t.Parallel()
	const joins = "The fund is larger than Kleros is."
	s, items := kleros()
	res := store.Research{Facts: []store.Fact{{ID: 1, Quote: "A fund holds money.", Page: "https://news.example/fund", Beside: joins}}}
	for i := range maxFacts - 1 {
		res.Facts = append(res.Facts, store.Fact{ID: i + 2, Quote: fmt.Sprintf("Own fact %d.", i), Page: "https://news.example/own"})
	}
	st := newState(&res, s, items, nil, nil)
	pool := []store.Fact{
		{ID: 50, Quote: "The vote passed.", Page: "https://news.example/vote"},
		{ID: 51, Quote: "Its fund grew.", Page: "https://news.example/fund", Beside: joins},
	}
	var asked string
	r := Run{Model: func(_ context.Context, a stories.Ask) (string, error) {
		asked = a.User
		return `{"drop":[],"same":[{"id":50,"as":1}]}`, nil
	}}
	if _, err := r.narrow(t.Context(), st, pool, map[int][]int{}); err != nil {
		t.Fatal(err)
	}
	if own, other := strings.Index(asked, "50. The vote passed."), strings.Index(asked, "Of other news, beside the story: \""+joins+"\"\n51. Its fund grew."); own < 0 || other < own {
		t.Errorf("the sorting reads\n%s\nwant the fact of other news after the story's own, under what joins it", asked)
	}
	has := func(id int) bool {
		return slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return f.ID == id })
	}
	if len(res.Facts) != maxFacts || !has(50) || has(51) || has(1) {
		t.Errorf("the file kept the story's new fact: %v, those of other news: %v and %v, %d facts in all", has(50), has(1), has(51), len(res.Facts))
	}
}

// Research learns which words are everyday ones from the app's archive.
func TestResearchLeavesOutAnotherWorldThanTheStorys(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: "World Chain gains users"}
	items := []store.Item{{ID: "a", URL: "https://news.example/a", Text: "More people use World Chain. Users of World Chain doubled.",
		Links: []string{"https://news.example/other"}}}
	read := pages{
		"https://news.example/a":          {Text: "More people use World Chain."},
		"https://news.example/other":      {Text: "How the users are counted.", Links: []string{"https://news.example/usd1", "https://news.example/worldchain"}},
		"https://news.example/usd1":       {Title: "USD1 supply drops", Text: "World Liberty Financial cut the supply."},
		"https://news.example/worldchain": {Title: "Growth", Text: "World Chain had 2,000 users."},
	}
	archive := ArchiveFrom(slices.Values([]store.Brief{{Items: []store.Item{
		{URL: "https://old.example/1", Text: "The world watched."},
		{URL: "https://old.example/2", Text: "All over the world it rained."},
	}}}), nil)
	_, given := aboutIn(t, s, items, read, nil, 4, archive)
	if slices.Contains(given, "https://news.example/usd1") || !slices.Contains(given, "https://news.example/worldchain") {
		t.Errorf("the model read %q, want the page on World Chain and not the one on World Liberty Financial", given)
	}
}

// A word of a sentence is a name by itself only with no name at its side,
// none it is of and no number on it.
func TestANameStandsByItselfOrIsAPartOfAnother(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text string
		want string
	}{
		{"This draft builds on ERC-8004 and on another ERC for agents.", "ERC:no ERC:no"},
		{"In the vote the Senate rejected the CLARITY Act in September.", "Senate:yes CLARITY:no Act:no September:yes"},
		{"A pilot by the Bank of Japan and the Bank of the West runs now.", "Bank:no Japan:yes Bank:no West:yes"},
		{"It runs on Base, Arbitrum and Optimism's mainnet since May.", "Base:yes Arbitrum:yes Optimism:yes May:yes"},
		// A headline has every word with a capital, and too short a line says
		// nothing either, nor does the first word of a sentence.
		{"Bank Of Japan Links Its Ledger", ""},
		{"See the ERC page.", ""},
		{"Coinbase will open it next week.", ""},
	} {
		var got []string
		for name, alone := range namesIn(c.text) {
			got = append(got, name+":"+map[bool]string{true: "yes", false: "no"}[alone])
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%q names %q, want %q", c.text, got, c.want)
		}
	}
}

// ercs is an archive whose items name ERC as the items of the report of 27
// December 2026 do, nearly always with a number, and Kleros by itself.
func ercs() *Archive {
	var out []store.Item
	for n := range 30 {
		out = append(out, store.Item{ID: fmt.Sprint("e", n), URL: fmt.Sprintf("https://news.example/%d", n), Title: "A look at standards",
			Text: fmt.Sprintf("Its authors say that ERC-%d helps wallets. They wrote that the court of Kleros could use it.", 8000+n)})
	}
	return ArchiveFrom(slices.Values(briefs(out)), nil)
}

// How often a word stands by itself says whether it is more than a part of
// names, and one post says it once, however often it writes the word. A word
// few pages name says nothing yet.
func TestAWordHardlyEverAloneIsLoose(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		alone, named int32
		want         bool
	}{{0, 20, true}, {0, 19, false}, {9, 60, true}, {10, 60, false}, {0, 0, false}} {
		if got := usage(func(string) ways { return ways{alone: c.alone, named: c.named} }).loose("ERC"); got != c.want {
			t.Errorf("a name by itself on %d of %d pages is loose: %v, want %v", c.alone, c.named, got, c.want)
		}
	}
	post := store.Item{ID: "p", URL: "https://news.example/post", Title: "A post", Text: strings.Repeat("They say that ERC is good. ", 40) + "It is, says Kleros, by ERC-8000. "}
	a := ercs()
	a.parts = append(a.parts, ItemsOf(store.Brief{Items: []store.Item{post}}))
	if got := a.usage("ERC"); got.named != 31 || got.alone != 1 || !usage(a.usage).loose("ERC") {
		t.Errorf("after a post that says ERC 40 times it is written %+v, want it once by itself on 31 pages", got)
	}
	// A page that says it now and then is not one that has it by itself.
	a.parts = append(a.parts, ItemsOf(store.Brief{Items: []store.Item{{ID: "q", URL: "https://news.example/q", Title: "A page", Text: "They say that ERC-1 is good. They say that ERC-2 is good. They say that ERC is good."}}}))
	if got := a.usage("ERC"); got.named != 32 || got.alone != 1 {
		t.Errorf("after a page that says ERC by itself once in three it is written %+v, want it by itself on 1 of 32", got)
	}
}

// A word that is only ever a part of names tells no page of the story: for
// one draft ERC every page on any ERC was read, and the drafts told why
// another was written as the reason of this one, report of 27 December
// 2026. A story that has no name but such a word keeps it.
func TestAPartOfNamesTellsNoPageOfTheStory(t *testing.T) {
	t.Parallel()
	const own, other = "https://forum.example/t/swarm-meeting-protocol", "https://news.example/erc-8547"
	it := store.Item{ID: "a", URL: own, Title: "Draft ERC: Swarm Meeting Protocol for open meetings", Text: "This draft ERC says how agents hold a meeting. The Swarm Meeting Protocol keeps its minutes."}
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}
	read := pages{
		own:   {Title: it.Title, Text: it.Text, Links: []string{other}},
		other: {Title: "ERC-8547: Attestations of agents", Text: "ERC-8004 gives agents an identity, but no standard way to prove their own history."},
	}
	for _, c := range []struct {
		archive *Archive
		want    []string
	}{
		{ercs(), []string{own}},
		// Nothing says how others write ERC, so it may be the story's name.
		{nil, []string{own, other}},
	} {
		res, given := aboutIn(t, s, []store.Item{it}, read, nil, 1, c.archive)
		if !slices.Equal(given, c.want) {
			t.Errorf("the model read %q, want %q", given, c.want)
		}
		if told := slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return f.Page == other }); told != (len(c.want) > 1) {
			t.Errorf("facts %+v, want one of the other ERC: %v", res.Facts, len(c.want) > 1)
		}
	}
	for _, c := range []struct{ headline, text, names, beside string }{
		{"Every ERC gets a number", "Now every ERC gets a number.", "ERC", ""},
		{"Kleros writes an ERC", "The court of Kleros writes an ERC.", "Kleros", ""},
		// The chain it is on does not take the place of the loose name.
		{"An ERC for agents goes live on Base", "It is an ERC for agents. The ERC is live on Base now.", "ERC", ""},
		// Nor does the word come back as one of the names beside.
		{"Kleros writes an ERC", "Kleros writes an ERC. The ERC needs Solidity. It is an ERC with Solidity, and Solidity is short.", "Kleros", "Solidity"},
	} {
		if got := subjectOf(c.headline, c.text, false, ercs().usage); strings.Join(got.names, " ") != c.names || strings.Join(got.beside, " ") != c.beside {
			t.Errorf("%q is about %q beside %q, want %q beside %q", c.headline, got.names, got.beside, c.names, c.beside)
		}
	}
	if got := subjectOfTerms([]string{"Kleros", "ERC"}, ercs().usage); !slices.Equal(got.names, []string{"Kleros"}) {
		t.Errorf("a question on Kleros and an ERC is about %q, want Kleros", got.names)
	}
	if got := subjectOfTerms([]string{"ERC"}, ercs().usage); !slices.Equal(got.names, []string{"ERC"}) {
		t.Errorf("a question on ERC alone is about %q, want ERC", got.names)
	}
}

// A file from before the app knew a loose word loses every fact of the pages
// only that word let in, once Research is pressed again, and nothing told from
// them stays: the drafts of one draft ERC told the motive of another. A page
// that names the story, one its item, its note or its maker's own page led to,
// and one the file cannot tell about stay.
func TestResearchAgainTakesOutWhatALooseWordLetIn(t *testing.T) {
	t.Parallel()
	const own, other = "https://forum.example/t/swarm-meeting-protocol", "https://news.example/erc-8547"
	const motive = "ERC-8004 gives agents an identity, but no standard way to prove their own history."
	it := store.Item{ID: "a", URL: own, Title: "Draft ERC: Swarm Meeting Protocol for open meetings", Text: "This draft ERC says how agents hold a meeting. The Swarm Meeting Protocol keeps its minutes."}
	fact := func(page, quote, before, beside string) store.Fact {
		return store.Fact{ID: 2, Page: page, Quote: quote, Before: before, Beside: beside, Joins: store.JoinsReason, Kind: KindNews}
	}
	for _, c := range []struct {
		name string
		fact store.Fact
		lead store.Lead
		note string
		// stays says the fact is still in the file.
		stays bool
	}{
		{"another standard", fact(other, motive, "", ""), store.Lead{}, "", false},
		{"its sentence before names the story", fact(other, motive, "The Swarm Meeting Protocol answers this ERC.", ""), store.Lead{}, "", true},
		{"what it stands beside names the story", fact(other, motive, "", "The Swarm Meeting Protocol answers this ERC."), store.Lead{}, "", true},
		{"its link names the story", fact("https://news.example/meeting-protocol", motive, "", ""), store.Lead{}, "", true},
		{"cited by the item", fact("https://github.com/ethereum/ERCs/pull/1", motive, "", ""), store.Lead{From: own}, "", true},
		{"found at its place", fact(other, motive, "", ""), store.Lead{Why: FromPlace}, "", true},
		{"linked in the note", fact(other, motive, "", ""), store.Lead{}, "See " + other, true},
		{"names what the news of the day is of", fact(other, "The ERC was written after Frax asked for it.", "", ""), store.Lead{}, "", true},
		{"nothing says why it was let in", fact("https://news.example/1", "Agents have no way to prove their own history.", "", ""), store.Lead{}, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			before := store.Research{Runs: 1, NoteWay: noteWay, Note: c.note, Core: "Agents hold meetings.",
				Facts:     []store.Fact{{ID: 1, Page: own, Quote: "This draft ERC says how agents hold a meeting.", Kind: KindNews}, c.fact},
				Bridges:   []store.Bridge{{Words: "It is written because agents cannot prove it.", Page: c.fact.Page, Reason: true, Fact: 2}},
				Questions: []store.Question{{ID: 1, Text: "Why did this happen, and why now?", Reason: true, State: store.QuestionAnswered, Answer: []int{2}}, {ID: 2, Text: "Who?", Own: true, State: store.QuestionAnswered, Answer: []int{1, 2}}},
				Trail:     []store.Read{{Link: c.fact.Page, Facts: 1, Lead: &c.lead}}}
			st := newState(&before, store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title, Note: c.note}, []store.Item{it}, nil, ercs().usage)
			st.dayOf = subject{names: []string{"Frax"}}
			st.disown()
			_, why := before.Why()
			if got := len(before.Facts) == 2; got != c.stays || why != c.stays || before.Trail[0].Other == c.stays {
				t.Fatalf("the fact stays: %v, the reason: %v, want %v, in %+v", got, why, c.stays, before)
			}
			if q := before.Questions; (q[0].State == store.QuestionAnswered) != c.stays || q[1].State != store.QuestionAnswered || slices.Contains(q[1].Answer, 2) != c.stays {
				t.Errorf("the questions are %+v", q)
			}
			if file := stories.ResearchFile(&before); strings.Contains(file, c.fact.Quote) != c.stays {
				t.Errorf("the drafts are given\n%s", file)
			}
		})
	}

	// A whole run does it, though it finds nothing new.
	read := pages{own: {Title: it.Title, Text: it.Text, Links: []string{other}}, other: {Title: "ERC-8547: Attestations of agents", Text: motive}}
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}
	was, _ := aboutIn(t, s, []store.Item{it}, read, nil, 1, nil)
	s.Research = &was
	res, given := aboutIn(t, s, []store.Item{it}, read, nil, 1, ercs())
	if before, after := stories.ResearchFile(&was), stories.ResearchFile(&res); !strings.Contains(before, motive) || strings.Contains(after, motive) || slices.Contains(given, other) {
		t.Errorf("researched again with %q read, the drafts are given\n%s", given, after)
	}
}

// A people is its land: with South a loose word, a story on South Korean banks
// lost five pages on the rules of South Korea.
func TestAPeopleIsItsLand(t *testing.T) {
	t.Parallel()
	s := subject{names: []string{"South Korean"}}
	if !s.in("South Korea proposes rules", "https://news.example/1", "Banks would own them.") || s.in("South Africa proposes rules", "https://news.example/2", "Banks would own them.") {
		t.Error("a story on South Korean banks is not about South Korea, or about South Africa")
	}
}

// A question of the note on Swarm and Ethereum is about Swarm: nearly
// every page names Ethereum, and 10 of other news were read for one. One
// on Ethereum alone keeps the pages read for it, and no others.
func TestANoteQuestionIsNotAboutEthereumAlone(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	st := newState(&store.Research{Questions: []store.Question{
		{ID: 1, Text: "How will Swarm store data on Ethereum?", Subject: []string{"Swarm", "Ethereum"}, Note: true, State: store.QuestionOpen},
		{ID: 2, Text: "What does Ethereum do?", Subject: []string{"Ethereum"}, Note: true, State: store.QuestionOpen},
	}}, s, items, nil, written)
	for _, c := range []struct {
		text  string
		asked []int
		want  bool
	}{
		{"Ethereum plans wallets safe from quantum computers.", []int{1}, false},
		{"Ethereum plans wallets safe from quantum computers.", []int{2}, true},
		{"Files are kept by Swarm.", nil, true},
		{"A swarm of agents works on Ethereum.", []int{1}, false},
	} {
		if got := st.aboutStory(store.Lead{Link: "https://news.example/a", For: c.asked}, Page{Text: c.text}); got != c.want {
			t.Errorf("%q read for %v is the story's: %v, want %v", c.text, c.asked, got, c.want)
		}
	}
	if st.about(store.Fact{Quote: "Ethereum plans quantum-safe wallets."}, st.res.Questions[0]) {
		t.Error("a fact that names Ethereum alone answers a question on Swarm")
	}
}

// about is a run on a story about Kleros over pages, the model finding
// one fact on every page it is given. It gives what the run found and
// the links the model was given.
func about(t *testing.T, s store.Story, items []store.Item, read pages, split func(string) string) (store.Research, []string) {
	t.Helper()
	return aboutLinks(t, s, items, read, split, 4)
}

// aboutLinks is about with the model picking the first links of every
// page.
func aboutLinks(t *testing.T, s store.Story, items []store.Item, read pages, split func(string) string, links int) (store.Research, []string) {
	t.Helper()
	return aboutIn(t, s, items, read, split, links, nil)
}

// aboutIn is aboutLinks with the app's archive.
func aboutIn(t *testing.T, s store.Story, items []store.Item, read pages, split func(string) string, links int, archive *Archive) (store.Research, []string) {
	t.Helper()
	var picked []string
	for n := range links {
		picked = append(picked, fmt.Sprintf(`{"n":%d,"for":[1]}`, n+1))
	}
	var given []string
	m := &model{narrow: keepAll, plan: noPlan, split: split, note: func(user string) string {
		_, rest, _ := strings.Cut(user, "\nPage: ")
		link, _, _ := strings.Cut(rest, "\n")
		given = append(given, link)
		_, text, _ := strings.Cut(user, "Text, in numbered lines:\n1. ")
		text, _, _ = strings.Cut(text, "\n")
		return `{"facts":[{"quote":"` + text + `","answers":[]}],"links":[` + strings.Join(picked, ",") + `],"note":"a page"}`
	}}
	run := Run{Model: m.ask, Read: read.read, Archive: archive, Questions: []string{"What exactly happened?", "Compared to what?", "Why this way?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	return res, given
}

func kleros() (store.Story, []store.Item) {
	it := store.Item{ID: "a", URL: "https://news.example/kleros", Title: "Kleros votes on its budget",
		Text: "The cooperative of Kleros voted to put half its work into AI."}
	return store.Story{ID: "s", Items: []string{"a"}, Headline: "Kleros to put half its work into AI"}, []store.Item{it}
}

// A page that names nothing the story is about is left out before the model
// reads it: none of its facts can reach a draft, and none of its links
// is followed. Research read 16 pages of other AI news for one story of
// Kleros, and its drafts told them.
func TestAPageAboutOtherNewsIsNeverNoted(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	read := pages{
		"https://news.example/kleros": {Text: "The cooperative of Kleros voted to put half its work into AI.",
			Links: []string{"https://news.example/coinbase", "https://news.example/court", "https://kleros.example/about", "https://news.example/title"}},
		"https://news.example/coinbase": {Title: "Coinbase bets on AI", Text: "Coinbase lets AI agents trade.", Links: []string{"https://news.example/more"}},
		"https://news.example/court":    {Text: "A juror of Kleros earns PNK for a ruling."},
		"https://kleros.example/about":  {Text: "We rule on disputes with jurors."},
		"https://news.example/title":    {Title: "What Kleros does", Text: "Jurors stake a token to vote."},
	}
	res, given := about(t, s, items, read, nil)
	want := []string{"https://news.example/kleros", "https://news.example/court", "https://kleros.example/about", "https://news.example/title"}
	if slices.Sort(given); !slices.Equal(given, slices.Sorted(slices.Values(want))) {
		t.Errorf("the model read %q, want the pages that name Kleros in their text, link or title, %q", given, want)
	}
	if len(res.Facts) != 4 || slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return strings.Contains(f.Quote, "Coinbase") }) {
		t.Errorf("facts %+v, want one of each page about Kleros and none of Coinbase", res.Facts)
	}
	i := slices.IndexFunc(res.Trail, func(r store.Read) bool { return r.Link == "https://news.example/coinbase" })
	if i < 0 || !res.Trail[i].Other || res.Trail[i].Dead || res.Trail[i].Note == "" {
		t.Errorf("trail %+v, want the page on it, left out with why", res.Trail)
	}
	if slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == "https://news.example/more" }) {
		t.Error("a link of a page about other news was followed")
	}
}

// A page on another whale is left out though it reads as if it were the
// story's, one on the same whale and one on whales at large are read: the
// email of 25 December 2026 told two as one investor, issue 653.
func TestAPageOnAnotherWhaleIsNeverNoted(t *testing.T) {
	t.Parallel()
	const post = "https://news.example/whale"
	it := store.Item{ID: "a", URL: post, Kind: "post", Author: "lookonchain", Text: "This mysterious whale has swapped a total of 4,408 $BTC for 142,358 $ETH since Nov 24."}
	read := pages{
		post:                         {Text: it.Text, Links: []string{"https://news.example/other", "https://news.example/same", "https://news.example/none"}},
		"https://news.example/other": {Title: "$30M USDT Buys 18,367 ETH as ICO-Era Whale Reverses", Text: "Lookonchain saw it. Lookonchain says the wallet sold 16,700 ETH in November."},
		"https://news.example/same":  {Title: "Whale swaps $208M of BTC", Text: "Lookonchain counts 4,408 BTC. Lookonchain names nobody."},
		"https://news.example/none":  {Title: "Whales are back", Text: "Lookonchain sees more of them. Lookonchain counts each."},
	}
	res, given := about(t, store.Story{ID: "s", Items: []string{"a"}, Headline: "This mysterious whale has swapped a total of 4,408 $BTC"}, []store.Item{it}, read, nil)
	i := slices.IndexFunc(res.Trail, func(r store.Read) bool { return r.Link == "https://news.example/other" })
	if i < 0 || !res.Trail[i].Other {
		t.Errorf("trail %+v, want the other whale's page on it, left out", res.Trail)
	}
	want := []string{"https://news.example/none", "https://news.example/same", post}
	if slices.Sort(given); !slices.Equal(given, want) {
		t.Errorf("the model read %q, want %q", given, want)
	}
}

// Pages left out as other news say nothing of the question they were
// read for, nor of their site: two dead pages close a question.
func TestPagesOfOtherNewsCloseNoQuestion(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	read := pages{"https://news.example/kleros": {Text: "The cooperative of Kleros voted to put half its work into AI."}}
	first := read["https://news.example/kleros"]
	for _, n := range []string{"a", "b", "c", "d"} {
		first.Links = append(first.Links, "https://news.example/"+n)
		read["https://news.example/"+n] = Page{Text: "Coinbase lets agent " + n + " trade."}
	}
	first.Links = append(first.Links, "https://news.example/court")
	read["https://news.example/kleros"] = first
	read["https://news.example/court"] = Page{Text: "A juror of Kleros earns PNK for a ruling."}
	res, given := aboutLinks(t, s, items, read, nil, 9)
	if !slices.Contains(given, "https://news.example/court") {
		t.Errorf("the model read %q, want the page about Kleros after a turn of other news", given)
	}
	other := 0
	for _, r := range res.Trail {
		if r.Other {
			other++
		}
	}
	if other != 4 {
		t.Errorf("%d pages left out, want 4", other)
	}
	for _, q := range res.Questions {
		if q.Dead != 0 {
			t.Errorf("%q counts %d dead pages, want none", q.Text, q.Dead)
		}
	}
}

// A question of the note that names no subject says not what it is
// about, so the pages read for it are kept.
func TestANoteQuestionWithNoSubjectKeepsItsPages(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	st := newState(&store.Research{Questions: []store.Question{
		{ID: 1, Text: "How do others do it?", Note: true, State: store.QuestionOpen},
		{ID: 2, Text: "And before?", Note: true, State: store.QuestionAside},
		{ID: 3, Text: "Compared to what?", State: store.QuestionOpen},
	}}, s, items, []string{"Compared to what?"}, nil)
	page := Page{Text: "Coinbase lets AI agents trade."}
	for _, c := range []struct {
		asked []int
		want  bool
	}{{[]int{1}, true}, {[]int{2}, false}, {[]int{3}, false}, {nil, false}} {
		if got := st.aboutStory(store.Lead{Link: "https://news.example/coinbase", For: c.asked}, page); got != c.want {
			t.Errorf("a page read for %v is the story's: %v, want %v", c.asked, got, c.want)
		}
	}
	// So the archive may give one for that question.
	for _, l := range slices.Clone(st.res.Frontier) {
		st.drop(l.Link)
	}
	a := ArchiveFrom(slices.Values(briefs([]store.Item{{URL: "https://news.example/aragon", Title: "How others do it", Text: "Aragon settles disputes in a court."}})), nil)
	if n := st.search(a); n != 1 {
		t.Errorf("%d leads from the archive for the note's question, want 1", n)
	}
}

// What an item's own page cites at the source is read whatever it names,
// and what it links to at a news site is not, nor are the other rows of
// a finding's dashboard.
func TestWhatTheStorysPageCitesIsRead(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	finding := store.Item{ID: "f", Kind: "finding", URL: "https://defillama.com/protocol/kleros", Title: "Kleros up 30 %"}
	s.Items = append(s.Items, "f")
	st := newState(&store.Research{}, s, append(items, finding), nil, nil)
	for _, c := range []struct {
		from, link string
		want       bool
	}{
		{"https://news.example/kleros", "https://github.com/court/contracts", true},
		{"https://news.example/kleros", "https://eips.ethereum.org/EIPS/eip-7702", true},
		{"https://news.example/kleros", "https://news.example/coinbase", false},
		{"https://news.example/other", "https://github.com/court/contracts", false},
		{"https://defillama.com/protocol/kleros", "https://defillama.com/protocol/aero", false},
	} {
		if got := st.aboutStory(store.Lead{Link: c.link, From: c.from}, Page{Text: "A contract."}); got != c.want {
			t.Errorf("%s linked from %s is the story's: %v, want %v", c.link, c.from, got, c.want)
		}
	}
	// What the dashboard's own numbers say behind a finding.
	st.given["https://api.defillama.com/overview/dexs"] = true
	if !st.aboutStory(store.Lead{Link: "https://api.defillama.com/overview/dexs"}, Page{Text: "Fees rose 141 %."}) {
		t.Error("the numbers behind the finding are other news")
	}
	// The story's own pages, whatever they say.
	if !st.aboutStory(store.Lead{Link: "https://news.example/kleros"}, Page{Text: "Sign in to read."}) {
		t.Error("the story's own page is other news")
	}
}

// What the story's items and its note link to is read whatever it
// names: a source rarely names the story told of it.
func TestAPageTheItemsOrTheNoteLinkIsAlwaysNoted(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	items[0].Links = []string{"https://forum.example/t/12"}
	s.Note = "See https://court.example/case"
	read := pages{
		"https://news.example/kleros": {Text: "The cooperative of Kleros voted to put half its work into AI."},
		"https://forum.example/t/12":  {Text: "The budget passed with 57.76 % of the votes."},
		"https://court.example/case":  {Text: "The case was closed on Monday."},
	}
	_, given := about(t, s, items, read, nil)
	for link := range read {
		if !slices.Contains(given, link) {
			t.Errorf("the model read %q, want %s", given, link)
		}
	}
}

// A note that asks about something else brings its pages in.
func TestWhatTheNoteAsksAboutIsTheStorysToo(t *testing.T) {
	t.Parallel()
	s, items := kleros()
	s.Note = "How does Aragon do it?"
	read := pages{
		"https://news.example/kleros": {Text: "The cooperative of Kleros voted to put half its work into AI.",
			Links: []string{"https://news.example/aragon", "https://news.example/coinbase"}},
		"https://news.example/aragon":   {Text: "Aragon settles disputes in a court of its own."},
		"https://news.example/coinbase": {Text: "Coinbase lets AI agents trade."},
	}
	_, given := about(t, s, items, read, func(string) string {
		return `{"questions":[{"question":"How does Aragon do it?","subject":["Aragon"]}]}`
	})
	if !slices.Contains(given, "https://news.example/aragon") || slices.Contains(given, "https://news.example/coinbase") {
		t.Errorf("the model read %q, want Aragon's page and not Coinbase's", given)
	}
}

// Two of the names the items write often make a text the story's, the
// coin of a story whose headline names only who spoke of it. One does
// not.
func TestTwoNamesTheItemsWriteOftenAreTheStorysToo(t *testing.T) {
	t.Parallel()
	s := subjectOf("Depeg was no reserve failure, OCC chief tells senators",
		"The OCC spoke. The peg of USD1 broke. Reserves of USD1 are held by BitGo. Holders of USD1 asked BitGo. It said BitGo is whole.", false, nil)
	for text, want := range map[string]bool{
		"USD1 fell to $0.94 while BitGo held its reserves.":    true,
		"BitGo opens in Dubai.":                                false,
		article("More news: BitGo opens in Dubai, USD1 grows"): false,
		"The OCC grants a charter.":                            true,
	} {
		if got := s.in("", "", text); got != want {
			t.Errorf("%q names the story: %v, want %v", text, got, want)
		}
	}
}

// Research of a hack whose items name no chain asks where it happened,
// and only a fact that names a chain answers it. One whose items name it
// is not asked.
func TestResearchOfAHackAsksForItsChain(t *testing.T) {
	t.Parallel()
	hack := func(text, more string) store.Question {
		s := store.Story{ID: "s", Items: []string{"a"}, Headline: "Exploit drains Black Check"}
		items := []store.Item{{ID: "a", URL: "https://news.example/check", Title: "Exploit drains Black Check", Text: text, Links: []string{"https://github.com/check/contract"}}}
		m := &model{narrow: keepAll, plan: func(user string) string {
			return `{"open":[` + answered(user, 1, "The contract is live", "The attacker emptied") + `],"own":[]}`
		}, note: func(user string) string {
			_, page, _ := strings.Cut(user, "Text, in numbered lines:\n1. ")
			page, _, _ = strings.Cut(page, "\n")
			return `{"facts":[{"quote":"` + page + `","answers":[1]}],"links":[],"note":"a page"}`
		}}
		read := pages{"https://github.com/check/contract": {Text: more}}
		res, _, err := Run{Model: m.ask, Read: read.read}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Questions) == 0 || res.Questions[0].Reason {
			return store.Question{}
		}
		return res.Questions[0]
	}
	if q := hack("The attacker emptied the contract and its pool.", "The contract is live on Base since May."); q.Text != stories.HackQuestion || q.State != store.QuestionAnswered {
		t.Errorf("%+v, want the chain asked for and found in the repository", q)
	}
	if q := hack("The attacker emptied the contract and its pool.", "The contract has no administrator."); q.Text != stories.HackQuestion || q.State == store.QuestionAnswered {
		t.Errorf("%+v, want the chain asked for and not found", q)
	}
	if q := hack("The attacker emptied the contract on Ethereum and its pool.", "The contract has no administrator."); q.Text != "" {
		t.Errorf("%+v, want no question, the item names the chain", q)
	}
}

// A headline and an item are anyone's words: whatever they are, no name
// found in them is empty, which every page would hold.
func FuzzSubject(f *testing.F) {
	f.Add("57.76%: Kleros to put half its work into AI from 2027", "The vote of Kleros passed.", false)
	f.Add("bopAMM up 289 % in a week", "Volume of bopAMM rose.", true)
	f.Add("Sky\u2019s vault lost $2.66B", "\xff\u0130 -- \u2019", false)
	f.Fuzz(func(t *testing.T, headline, text string, finding bool) {
		for name := range namesIn(text) {
			if name == "" {
				t.Errorf("%q writes a name of no letters", text)
			}
		}
		// Every other word is an everyday one, and every third is only ever
		// a part of names.
		s := subjectOf(headline, text, finding, func(w string) ways {
			return ways{small: int32(2 * (len(w) % 2)), capital: 2, named: oftenNamed, alone: int32(oftenNamed * (len(w) % 3))}
		})
		if slices.Contains(slices.Concat(s.names, s.plain, s.beside), "") {
			t.Errorf("%q is about nothing named, %q, %q beside %q", headline, s.names, s.plain, s.beside)
		}
		s.in(headline, text, text)
	})
}

// Research of news of tokenized assets, whose share no dashboard counts,
// asks where Ethereum stands, and only a fact that names Ethereum
// answers it: the pages on the tokenized stocks of 17 December 2026 told
// of BNB Chain, and the fact that Ethereum held the most stood in the
// story's own article, where nothing asked for it, issue 451. One
// retelling leaves the question open, so research looks for the count
// itself. News whose share is counted, and any other story, asks nothing
// more.
func TestResearchOfTokenizedAssetsAsksForEthereumsShare(t *testing.T) {
	t.Parallel()
	ask := func(share *store.Share, text string) []store.Question {
		s := store.Story{ID: "s", Items: []string{"a"}, Headline: "Tokenized stocks grow", Share: share}
		items := []store.Item{{ID: "a", URL: "https://news.example/stocks", Title: "Tokenized stocks grow", Text: text}}
		m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
			return `{"facts":[{"quote":"` + text + `","answers":[1]}],"links":[],"note":"a page"}`
		}}
		res, _, err := Run{Model: m.ask, Read: pages{}.read}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(res.Questions, func(q store.Question) bool { return q.Reason })
	}
	tokenized := &store.Share{Subject: "tokenized"}
	if qs := ask(tokenized, "Ethereum still holds the most tokenized assets at $18.8 billion."); len(qs) != 1 || qs[0].Text != stories.ShareQuestion(store.Story{Share: tokenized}) || !slices.Equal(qs[0].Answer, []int{1}) {
		t.Errorf("%+v, want Ethereum's share asked for and the fact kept for it", qs)
	}
	if qs := ask(tokenized, "BNB Chain leads the trading of tokenized stocks."); len(qs) != 1 || len(qs[0].Answer) != 0 {
		t.Errorf("%+v, want Ethereum's share asked for and no fact kept for it", qs)
	}
	for _, share := range []*store.Share{nil, {Subject: store.ShareStablecoins, Ethereum: 47, By: "DefiLlama"}} {
		if qs := ask(share, "Ethereum still holds the most tokenized assets."); len(qs) != 0 {
			t.Errorf("a story with the share %+v asks %+v", share, qs)
		}
	}
}

// What a brief told of other news beside a story is no fact of the story
// for the research of the next one on it.
func TestAnEarlierStoryIsReadWithoutTheOtherNewsBesideIt(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "s", Drafts: []store.Draft{{Headline: "Kleros votes", Blurb: "It chose AI."}}, Research: &store.Research{Facts: []store.Fact{
		{ID: 1, Quote: "Kleros voted.", Page: "https://news.example/vote"},
		{ID: 2, Quote: "Its fund holds $3.2 billion.", Page: "https://news.example/fund", Beside: "The fund is larger than Kleros is."},
	}}}
	ran := StoriesRan(store.Brief{ID: "2026-12-15", Order: []string{"s"}, Stories: []store.Story{s}})
	if len(ran) != 1 || !strings.Contains(ran[0].File, "Kleros voted.") || strings.Contains(ran[0].File, "fund") {
		t.Errorf("the next story reads %+v, want the vote and not the fund", ran)
	}
}

// What research reads off an earlier brief's story keeps the page that first said it, so
// it can be told as that page has it. A dashboard's number was news on its day alone.
func TestAFactOfAnEarlierBriefKeepsThePageItCameFrom(t *testing.T) {
	t.Parallel()
	vote := store.Fact{ID: 1, Quote: "Kleros voted.", Page: "https://news.example/vote", Kind: "news"}
	s := store.Story{ID: "s", Drafts: []store.Draft{{Headline: "Kleros votes", Blurb: "It chose AI."}}, Research: &store.Research{
		Facts: []store.Fact{
			vote, {ID: 2, Quote: "It holds $3 million.", Page: "https://data.example/kleros", Given: []store.Given{{}}},
			// Nobody looked whom this page names, and the next one never names Kleros.
			{ID: 3, Quote: "The court opened in 2018.", Page: "https://news.example/court"},
			{ID: 4, Quote: "The vault lost $4 million.", Page: "https://news.example/vault", Unnamed: []string{"Kleros"}},
		},
		Trail: []store.Read{{Link: vote.Page, Title: "The vote", Day: day}},
	}}
	ran := StoriesRan(store.Brief{ID: "2026-12-15", Order: []string{"s"}, Stories: []store.Story{s}})
	now, items := story()
	st := newState(&store.Research{}, now, items, nil, nil)
	st.earlier(ran)
	want := store.Known{Brief: "2026-12-15", Story: "s", Fact: 1, Quote: vote.Quote, Page: vote.Page, Title: "The vote", Day: day}
	for quote, first := range map[string]*store.Known{"(news) \"Kleros voted.\"": &want, "Kleros voted": &want, "It holds $3 million.": nil, "It chose AI.": nil, "The court opened in 2018.": nil, "The vault lost $4 million.": nil} {
		if f := st.factOf(ran[0].link(), quote); f.Quote != quote || !reflect.DeepEqual(f.First, first) {
			t.Errorf("%q is kept as %+v, first said by %+v, want %+v", quote, f, f.First, first)
		}
	}
	if f := st.factOf("https://news.example/other", vote.Quote); f.First != nil {
		t.Errorf("a page of the web is traced to an earlier brief: %+v", f.First)
	}
}

// A page may name one of the two a story is about and tell of somebody else:
// what the FBI said of another group of hackers. Its facts keep that, and those
// of a page that names both, anywhere in its text or its link, do not.
func TestAFactKeepsWhomItsPageNeverNames(t *testing.T) {
	t.Parallel()
	it := store.Item{ID: "a", URL: "https://news.example/theft", Title: "FBI ties a theft to Facehawk",
		Text: "The FBI ties the theft at an exchange to Facehawk, a group of hackers."}
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}
	read := pages{
		"https://news.example/theft": {Text: it.Text, Links: []string{"https://news.example/other", "https://news.example/both", "https://news.example/far", "https://news.example/facehawk"}},
		"https://news.example/other": {Title: "FBI on fake interviews", Text: "The FBI says Ravenjob ran the operation with fake job interviews."},
		"https://news.example/both":  {Text: "The FBI says Facehawk is not the group of the fake interviews."},
		"https://news.example/far": {Text: "The FBI says the machines of two directors were broken into.",
			Whole: "The FBI says the machines of two directors were broken into. It was Facehawk."},
		"https://news.example/facehawk": {Text: "The FBI says the servers kept a list of whom they had robbed."},
	}
	res, _ := about(t, s, []store.Item{it}, read, nil)
	never := map[string][]string{}
	for _, f := range res.Facts {
		never[strings.TrimPrefix(f.Page, "https://news.example/")] = f.Unnamed
	}
	want := map[string][]string{"theft": nil, "other": {"Facehawk"}, "both": nil, "far": nil, "facehawk": nil}
	if !maps.EqualFunc(never, want, slices.Equal[[]string]) {
		t.Errorf("the pages never name %q, want %q", never, want)
	}
}

// Who a story is about are the two its items write most, by every name of
// each: not an account in small letters, nor the first word of a sentence.
func TestWhomATextNeverNames(t *testing.T) {
	t.Parallel()
	const theft = "The FBI ties Facehawk to it. Facehawk hit Kraken, the FBI says."
	vitalik := []string{"Buterin", "Vitalik", "Vitalik Buterin"}
	for _, c := range []struct {
		names, plain []string
		told, text   string
		want         []string
	}{
		{names: []string{"Kraken", "Facehawk", "FBI"}, told: theft, text: "A page on nobody.", want: []string{"Facehawk", "FBI"}},
		{names: []string{"Kraken", "Facehawk", "FBI"}, told: theft, text: "The FBI on Facehawk."},
		{names: []string{"CFTC Chair Selig", "CFTC"}, told: "CFTC Chair Selig", text: "The CFTC votes."},
		{names: vitalik, told: "Funds by Vitalik Buterin", text: "Buterin paid it."},
		{names: vitalik, told: "Funds by Vitalik Buterin", text: "It was Vitalik."},
		{names: vitalik, told: "Funds by Vitalik Buterin", text: "A page on nobody.", want: []string{"Vitalik Buterin", "Buterin", "Vitalik"}},
		{names: append([]string{"Codex"}, vitalik...), told: "Vitalik Buterin pays the Codex team", text: "It was Vitalik.", want: []string{"Codex"}},
		{names: []string{"Titan", "titanbuilderxyz"}, told: "@titanbuilderxyz of Titan", text: "Titan earns."},
		{names: []string{"dYdX"}, told: "Trades on dYdX", text: "A page on nobody.", want: []string{"dYdX"}},
		{names: []string{"South Korean"}, told: "South Korean banks", text: "Banks of South Korea."},
		{names: []string{"BlackRock"}, plain: []string{"Circle"}, told: "BlackRock and Circle open a fund", text: "BlackRock opens it.", want: []string{"Circle"}},
		{plain: []string{"Curve"}, told: "Yields on Curve", text: "The curve bends.", want: []string{"Curve"}},
		{plain: []string{"Active"}, told: "Active addresses rise. Active accounts too.", text: "A page on nobody."},
		{told: "Markets fall", text: "A page on nobody."},
		{plain: []string{"Bug"}, told: "Kraken Refunds All After a Bug. It found a bug.", text: "A bug of Kraken."},
		{plain: []string{"Bug"}, told: "Kraken Refunds All After a Bug. It found a bug.", text: "A page on nobody.", want: []string{"Bug"}},
		{plain: []string{"Bug"}, told: "Kraken Refunds All After a Bug", text: "A bug of Kraken.", want: []string{"Bug"}},
	} {
		if got := (subject{names: c.names, plain: c.plain}).missing(c.text, c.told); got == nil || !slices.Equal(got, c.want) {
			t.Errorf("of %q and %q, %q never names %q, want %q", c.names, c.plain, c.text, got, c.want)
		}
	}
}

// A story of one on a list of a dashboard is about that one, and a page about it
// need not name the list. One of a whole list is about the list.
func TestAStoryOfAListIsAboutWhomItLeads(t *testing.T) {
	t.Parallel()
	const page = "https://news.example/page"
	for _, c := range []struct {
		kind, author, title, text string
		want                      []string
	}{
		{"finding", "Fees paid on Ethereum in RWA", "Kraken USTB climbs to 5th in fees paid on Ethereum in RWA", "Kraken USTB grew.", []string{}},
		{"finding", "Fees paid on Ethereum in RWA", "Kraken USTB climbs to 5th in fees paid on Ethereum in RWA", "RWA grew.", []string{"Kraken USTB", "Kraken", "USTB"}},
		{"finding", "Weekly fees paid to Kraken", "Weekly fees paid to Kraken up 48 % in a week", "RWA grew.", []string{"Kraken"}},
		{"post", "RWA", "Kraken USTB joins RWA", "Kraken USTB grew.", []string{"RWA"}},
	} {
		it := store.Item{ID: "a", Kind: c.kind, URL: "https://news.example/list", Author: c.author, Title: c.title, Text: c.title + ".", At: day}
		st := newState(&store.Research{}, store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, nil, nil)
		// The page's own words may be of the whole list, under the app's numbers.
		for _, whole := range []string{"", "Every fee there is."} {
			if got := st.neverNamed(page, Page{Text: c.text, Whole: whole}); !slices.Equal(got, c.want) {
				t.Errorf("%q over %q never names %q of %q, want %q", c.text, whole, got, c.title, c.want)
			}
		}
	}
}

// What a run before took for a name, and its page names after all, is taken off
// its facts, so the reason they held back answers its question.
func TestAReasonHeldBackByNoNameIsTold(t *testing.T) {
	t.Parallel()
	const page, reason = "https://news.example/fund", "One account made the whole rise of the fund of Kraken USTB."
	it := store.Item{ID: "a", Kind: "finding", URL: "https://news.example/list", Author: "Fees paid on Ethereum in RWA", Title: "Kraken USTB climbs to 5th in fees paid on Ethereum in RWA", Text: "Kraken USTB climbs.", At: day}
	for text, want := range map[string]bool{reason: true, "One account made it.": false} {
		res := &store.Research{Facts: []store.Fact{{ID: 1, Quote: text, Page: page, Unnamed: []string{"RWA", "USTB"}}},
			Bridges:   []store.Bridge{{Words: "It climbs because one account bought.", Page: page, Reason: true, Fact: 1}},
			Questions: []store.Question{{ID: 1, Text: "What moved the number?", Reason: true, State: store.QuestionUnfound}}}
		st := newState(res, store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, nil, nil)
		st.recall([]store.ResearchPage{{Link: page, Text: text}})
		if got := st.res.Questions[0].State == store.QuestionAnswered; got != want {
			t.Errorf("%q answers why: %v, its page never names %q", text, got, st.res.Facts[0].Unnamed)
		}
	}
}

// A run reads no page again, so the facts of a story researched before the app
// kept whom a page never names learn it from what was kept of the pages, with
// every sentence the file has of them. A fact read since keeps what the whole
// page said, and one whose page was not kept stays not known.
func TestAnotherRunLearnsWhomTheOldPagesNeverName(t *testing.T) {
	t.Parallel()
	const at = "https://news.example/"
	it := store.Item{ID: "a", URL: at + "theft", Title: "FBI ties a theft to Facehawk", Text: "The FBI ties the theft to Facehawk."}
	found := &store.Research{Core: it.Title, Facts: []store.Fact{
		{ID: 1, Quote: "The operation used malicious coding assignments.", Page: at + "other"},
		{ID: 2, Quote: "The servers kept a list.", Page: at + "far"},
		{ID: 3, Quote: "Facehawk kept it.", Page: at + "far"},
		{ID: 4, Quote: "It ran for a year.", Page: at + "whole", Unnamed: []string{}},
		{ID: 5, Quote: "It ended in May.", Page: at + "lost"},
	}}
	s := store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title, Research: found}
	m := &model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` }}
	res, _, err := Run{Model: m.ask, Now: func() time.Time { return day }, Read: pages{it.URL: {Text: it.Text}}.read, Pages: func() []store.ResearchPage {
		return []store.ResearchPage{{Link: at + "other", Text: "The FBI on Ravenjob."}, {Link: at + "far", Text: "The FBI on servers."}, {Link: at + "whole", Text: "The FBI on a year."}}
	}}.Research(t.Context(), s, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"other": {"Facehawk"}, "far": {}, "whole": {}, "lost": nil}
	for _, f := range res.Facts {
		page := strings.TrimPrefix(f.Page, at)
		if w, ok := want[page]; ok && (!slices.Equal(f.Unnamed, w) || (f.Unnamed == nil) != (w == nil)) {
			t.Errorf("the page %s never names %#v, want %#v", page, f.Unnamed, w)
		}
	}
	if !stories.LentOf([]store.Item{it}, &res, "", nil).In("Facehawk used malicious coding assignments.") {
		t.Error("the other group's assignments are still given to Facehawk")
	}
}

// Two pages that say one fact leave out only whom both do, and a page nobody
// knows that of settles nothing.
func TestAFactOfTwoPagesLeavesOutWhomBothDo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ a, b, want []string }{
		{a: []string{"FBI", "Facehawk"}, b: []string{"Facehawk"}, want: []string{"Facehawk"}},
		{a: []string{"Facehawk"}, b: []string{}, want: []string{}},
		{a: []string{"Facehawk"}},
		{b: []string{"Facehawk"}},
	} {
		s, items := story()
		res := store.Research{Facts: []store.Fact{{ID: 1, Quote: "It ran for a year.", Page: "https://a.example", Unnamed: c.a}}}
		st := newState(&res, s, items, nil, nil)
		m := &model{narrow: func(string) string {
			return `{"background":"","drop":[],"same":[{"id":2,"as":1}],"sides":[],"maker":""}`
		}}
		if _, err := (Run{Model: m.ask}).narrow(t.Context(), st, []store.Fact{{ID: 2, Quote: "It lasted a year.", Page: "https://b.example", Unnamed: c.b}}, nil); err != nil {
			t.Fatal(err)
		}
		if got := res.Facts[0].Unnamed; len(res.Facts) != 1 || !slices.Equal(got, c.want) || (got == nil) != (c.want == nil) {
			t.Errorf("of %#v and %#v the fact keeps %#v, want %#v", c.a, c.b, got, c.want)
		}
	}
}
