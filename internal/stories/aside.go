package stories

import (
	"iter"
	"regexp"
	"strings"
	"unicode"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Items not about crypto are set aside before grouping, as Tim asked on
// 16 December 2026: the wires bring news of Ethereum and with it news of
// anything, a flaw in a web server, a central bank's rate, a fintech's
// round. An item set aside is a story of its own, never grouped and
// never judged, at the foot of Rejected, see store.Story.Aside. Taking it
// in makes it a story like any other. But for a regulator's, nothing is set
// aside without the embedding model, and an item is set aside only when every
// check says it is not about crypto, see setAside. Measured on 1,314 items of
// Tim's report of 16 December 2026, labelled by hand: about 60 % of the items
// not about crypto were set aside, and none of the items about Ethereum or
// another chain. See
// docs/decisions/2026-12-16-items-not-about-crypto-set-aside.md.

// strongWords are words and names that are about crypto wherever they
// stand: one is enough. Ethereum is more than its name, so its layer 2s,
// its protocols, its clients, its upgrades and the words of the EVM are
// here, and so are other chains, whose news the judge sends to the foot
// of Rejected itself, see Elsewhere. Words that are everyday English as
// well, base, safe, scroll, near, sky, are not alone, but are in the
// phrases crypto names them with, Base chain, Safe wallet, as the user
// pointed out on 16 December 2026.
var strongWords = words(`
crypto cryptocurrency cryptocurrencies cryptoasset cryptoassets blockchain blockchains
onchain on-chain offchain off-chain tokenized tokenised tokenization tokenisation tokenomics
tokenize tokenise tokenizes tokenises tokenizing tokenising
stablecoin stablecoins stable_coin stable_coins stable_value_coin stable_value_coins
altcoin altcoins memecoin memecoins meme_coin meme_coins airdrop airdrops web3 dapp dapps
defi dex dexs nft nfts rwa rwas
ethereum eth gwei evm solidity vyper zkevm zkvm erc20 erc721 calldata blobspace
smart_contract smart_contracts smart_account smart_accounts account_abstraction
rollup rollups l2 l2s layer_2 layer-2 layer_1 layer-1 layer_2s superchain op_stack
mainnet testnet testnets devnet devnets hardfork hard_fork beacon_chain
execution_layer consensus_layer all_core_devs acdc acde acdt peerdas focil epbs verkle
restaking liquid_staking mev mempool mempools multisig self-custody seed_phrase
hardware_wallet cold_wallet hot_wallet hashrate hash_rate
zk zkp snark snarks zk-snark zk-stark zero-knowledge
sepolia holesky hoodi dencun pectra fusaka glamsterdam hegota hegotá pqai
geth nethermind besu erigon reth prysm teku grandine
arbitrum zksync starknet linea taiko unichain zora celo
megaeth berachain soneium eigenlayer eigenda celestia
aave lido uniswap makerdao sparklend morpho pendle ethena etherfi ether.fi rocket_pool
chainlink metamask rabby opensea polymarket etherscan blockscout flashbots gitcoin
tornado_cash railgun 1inch cowswap curve_finance convex_finance compound_finance
consensys vitalik buterin
usdc usdt usde usds pyusd usd1 eurc
coinbase binance okx bybit bitget upbit bitfinex kucoin
bitcoin bitcoins satoshi satoshis solana xrp cardano avax bnb tron zcash monero
litecoin dogecoin aptos hyperliquid polkadot kaspa
cbdc cbdcs e-cny e-hkd digital_yuan digital_euro digital_pound genius_act
digital_asset digital_assets digital_commodity digital_commodities digital_currency digital_currencies
virtual_asset virtual_assets virtual_currency virtual_currencies distributed_ledger distributed_ledgers
dlt decentralized_finance decentralised_finance decentralized_exchange decentralized_exchanges
digital_token digital_tokens token_offering token_offerings
coin_offering coin_offerings token_safe_harbor token_taxonomy innovation_exemption clarity_act
e-money_token e-money_tokens asset-referenced_token asset-referenced_tokens casp casps vasp vasps
proof-of-work proof-of-stake protocol_staking staking_activities staking_services staking_rewards
hosted_wallet hosted_wallets unhosted_wallet unhosted_wallets self-hosted_wallet self-hosted_wallets
paxos grayscale hedera hbar jitosol mexc huione
base_chain base_network base_mainnet base_sepolia base_app base_l2 base_builders
safe_wallet safe_wallets safe_multisig safe_account safe_accounts safe_smart_account
op_mainnet op_labs op_sepolia optimism_collective optimism_superchain retropgf
polygon_pos polygon_labs polygon_cdk polygon_agglayer agglayer gnosis_chain gnosis_pay
mantle_network aztec_network aztec_labs aztec_foundation monad_mainnet scroll_mainnet
near_protocol near_intents near_blockchain avalanche_c-chain sky_protocol sky_dollar
lighthouse_client nimbus_client lodestar_client`)

// weakWords are words crypto shares with other fields, a token of an
// API, a wallet of leather, a validator of a form: two different ones
// are enough.
var weakWords = words(`
token tokens wallet wallets validator validators staking staked stakers slashing
mining miner miners halving custody custodian stake ether ens dao daos
exchange exchanges contract contracts consensus ledger signature signatures
post-quantum quantum btc sol dai kraken mica attestation attestations
finality proposer proposers sequencer sequencers blob blobs gas_fee gas_fees
optimism polygon mantle gnosis monad aztec avalanche tether lighthouse nimbus lodestar`)

// numbered is an EIP, an ERC or a RIP by its number, and an address of
// Ethereum: each about crypto alone.
var numbered = regexp.MustCompile(`(?i)\b(?:eip|erc|rip)-?\d{2,5}\b|\b0x[0-9a-f]{40}\b`)

// mayBeNumbered says a word starts the way an EIP, an ERC, a RIP or an
// address does, so numbered is worth asking, which is slow beside the
// words.
func mayBeNumbered(words []string) bool {
	for _, w := range words {
		for _, p := range []string{"eip", "erc", "rip", "0x"} {
			if strings.HasPrefix(w, p) {
				return true
			}
		}
	}
	return false
}

// cashtag is a ticker as posts write it, $ETH or $AAVE, a weak word,
// since shares are written so too.
var cashtag = regexp.MustCompile(`(?:^|[^\w$])\$[A-Z]{2,6}\b`)

// wordList is a list of words and phrases, each held as its words in
// lower case with one space between them, and how many words the
// longest has.
type wordList struct {
	phrases map[string]bool
	longest int
}

// words is the list, written with _ for a space. A hyphen or a dot in a
// word parts it as a space does, so on-chain is found in "on chain" and
// "on-chain" alike, and eth in "eth-hw-signer".
func words(list string) wordList {
	w := wordList{phrases: map[string]bool{}}
	for _, f := range strings.Fields(list) {
		parts := Words(f)
		w.phrases[strings.Join(parts, " ")] = true
		w.longest = max(w.longest, len(parts))
	}
	return w
}

// plainWords is the words of t as Words finds them, but for a word
// written right after a $, a ticker, which is left out: $ETH is a
// cashtag, a weak word, not the strong word eth.
func plainWords(t string) []string {
	var out []string
	start, dollar := -1, false
	for i, r := range t + " " {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if start < 0 {
				start, dollar = i, i > 0 && t[i-1] == '$'
			}
			continue
		}
		if start >= 0 && !dollar {
			out = append(out, strings.ToLower(t[start:i]))
		}
		start = -1
	}
	return out
}

// found is the different phrases of the list among words, each once.
// Where phrases overlap the longest is taken and the words in it are
// not read again, so post-quantum is one word, not post-quantum and
// quantum.
func (w wordList) found(words []string) map[string]bool {
	var out map[string]bool
	for match := range w.in(words) {
		if out == nil {
			out = map[string]bool{}
		}
		out[match] = true
	}
	return out
}

// in is the phrases of the list among words in their order, each as often
// as it stands there, see found.
func (w wordList) in(words []string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for i := 0; i < len(words); {
			match, phrase, n := "", words[i], 1
			for ; n <= w.longest && i+n <= len(words); n++ {
				if n > 1 {
					phrase += " " + words[i+n-1]
				}
				if w.phrases[phrase] {
					match = phrase
				}
			}
			if match == "" {
				i++
				continue
			}
			if !yield(match) {
				return
			}
			i += len(strings.Fields(match))
		}
	}
}

// wordText is all an item says that the words are looked for in: its
// title, its text and what its links lead to.
func wordText(it store.Item) string {
	var b strings.Builder
	b.WriteString(it.Title)
	b.WriteByte('\n')
	b.WriteString(it.Text)
	for _, l := range it.Linked {
		b.WriteByte('\n')
		b.WriteString(l.Title)
		b.WriteByte('\n')
		b.WriteString(l.Text)
	}
	return b.String()
}

// CryptoWords says an item says it is about crypto in so many words: a
// strong word, an EIP or an address, or two different weak words.
func CryptoWords(it store.Item) bool {
	t := wordText(it)
	all := plainWords(t)
	if len(strongWords.found(all)) > 0 || mayBeNumbered(all) && numbered.MatchString(t) {
		return true
	}
	weak := len(weakWords.found(all))
	if strings.Contains(t, "$") && cashtag.MatchString(t) {
		weak++
	}
	return weak >= 2
}

// A page is about crypto, as well as naming it, from passageLeast strong
// words on, and as many as one in passageEvery of its words. Tried on the 30
// entries of the CFTC and ESMA of 28 December 2026: of the 23 whose title and
// first lines named nothing of it, 4 are about it, a year's account of the
// CFTC's rules, a speech on tokenizing commodities, the speakers of a
// roundtable on trading around the clock, and one page of ESMA that names it
// only in the list of its other news. Fewer words are a speech that comes to
// crypto in passing, as nearly every one does.
const (
	passageLeast = 3
	passageEvery = 200
)

// CryptoPassage is where page, the text of a whole page, comes to crypto,
// from the sentence that names it first to the page's end, and "" for a page
// that is not about it.
func CryptoPassage(page string) string {
	said, all, from := 0, 0, -1
	for _, s := range Sentences(page) {
		words := plainWords(s)
		all += len(words)
		for range strongWords.in(words) {
			said++
		}
		if said > 0 && from < 0 {
			from = strings.Index(page, s)
		}
	}
	if said < passageLeast || said*passageEvery < all {
		return ""
	}
	return page[from:]
}

// topicLeast is the check of meaning, chosen on the briefs of 10 to 14
// December and tried on the two after, see the decision record: an item
// is about crypto when its point for what it is about is closer to the
// centre of the crypto examples than to the other examples' by more
// than this. Grouping's own point, held to the examples as well, set
// aside fewer items and kept no item about crypto the topic did not.
const topicLeast = 0.02

// asideWords is the fewest words an item set aside has: a post of a few
// words, "Hoodi was indeed goodi", says too little for any check.
const asideWords = 12

// A source vouches for its item unless at least sourceMates of its
// other items are in the brief and fewer than sourceShare of them are
// about crypto: short posts in Ethereum's own words, from the people Tim
// follows for them, read to the checks like anything else, and a source
// with a few items in the brief has not shown what it is.
const (
	sourceMates = 3
	sourceShare = 0.7
)

// cryptoExamples and otherExamples are what the points are held
// against: news about crypto, and news about anything else.
var (
	cryptoExamples = []string{
		"Ethereum core developers schedule the next network upgrade",
		"A DeFi lending protocol on Ethereum loses funds in an exploit",
		"Bitcoin price falls as ETF outflows grow",
		"Stablecoin issuer publishes its reserves",
		"A new EIP proposes a change to gas pricing",
		"Validators and staking withdrawals on the beacon chain",
		"A crypto exchange lists a new token",
		"A layer 2 rollup cuts fees and launches on mainnet",
		"Regulators set rules for crypto asset service providers",
		"Wallet makers patch a flaw that exposed private keys",
		"Tokenized treasury funds grow on public blockchains",
		"A DAO votes on its treasury and token buybacks",
	}
	otherExamples = []string{
		"A software vulnerability lets attackers run code on web servers",
		"The central bank holds interest rates and the currency drifts",
		"A fintech startup raises a Series B round",
		"An AI lab releases a new language model",
		"The government publishes customs tariffs and excise tax rates",
		"Quarterly earnings and revenue beat expectations",
		"A ransomware group attacks hospitals",
		"Congress debates a bill on free speech",
		"A phone update fixes Bluetooth calling",
		"Stocks and bond yields move after inflation data",
		"An opinion about technology founders and culture",
		"A review of a consumer gadget",
	}
)

// topicExamples are what an item's point for what it is about is held
// against, see poles.go.
var topicExamples = examples{task: topicTask, yes: cryptoExamples, no: otherExamples}

// about says whether the item is about crypto, by its words or its
// meaning. An item the model gave no point for is, since nothing says
// it is not.
func (m meanings) about(it store.Item, worded bool) bool {
	c := m.centres
	if worded || c == nil {
		return true
	}
	t, ok := m.topic[it.ID]
	return !ok || c.lean(t) > topicLeast
}

// The other checks do not hold for what a regulator says on its own site,
// sources.Official. Its source gives a few items a day, so it vouches for
// them all, its statements can be a title and no text, and one of the
// examples of crypto is rules for it, which any regulator's rules are like.
// But a regulator names what a rule is about in its first lines, or keeps
// naming it further down its page, which the collection reads and gives the
// item, see CryptoPassage. So the words alone say it, tried on the 96 entries
// of six feeds, see
// docs/decisions/2026-12-28-news-from-the-regulators.md. What it does not
// name, others may: an item about crypto grouped with it that links to its
// page vouches for it. One of a later Collect does not bring it back: that
// item's own story tells the news, and research follows its link.

// silent says the item is a regulator's and names nothing of crypto.
func silent(it store.Item) bool { return sources.Official(it.URL) && !CryptoWords(it) }

// linkedByCrypto is the pages the items of b about crypto link to, by
// PageKey.
func linkedByCrypto(b *store.Brief) map[string]bool {
	out := map[string]bool{}
	for _, it := range b.Items {
		if len(it.Links) == 0 || !CryptoWords(it) {
			continue
		}
		for _, l := range it.Links {
			out[PageKey(l)] = true
		}
	}
	delete(out, "")
	return out
}

// setAside is the items of b in no story that are not about crypto: a
// regulator's that names nothing of crypto and no item about crypto links
// to, and any other by every check: no word of crypto, no meaning of it, at
// least asideWords words, and no source that vouches for it. When the
// embedding model gave nothing, only a regulator's are.
func setAside(b *store.Brief, m meanings) map[string]bool {
	in := map[string]bool{}
	for _, s := range b.Stories {
		for _, id := range s.Items {
			in[id] = true
		}
	}
	out := map[string]bool{}
	var linked map[string]bool
	for _, it := range b.Items {
		if in[it.ID] || !silent(it) {
			continue
		}
		if linked == nil {
			linked = linkedByCrypto(b)
		}
		if !linked[PageKey(it.URL)] {
			out[it.ID] = true
		}
	}
	if m.centres == nil {
		return out
	}
	about := map[string]bool{}
	for _, it := range b.Items {
		if it.Kind != "finding" {
			about[it.ID] = m.about(it, CryptoWords(it))
		}
	}
	for _, it := range b.Items {
		if in[it.ID] || it.Kind == "finding" || about[it.ID] || sources.Official(it.URL) || wordCount(it) < asideWords || vouched(b, it, about) {
			continue
		}
		out[it.ID] = true
	}
	return out
}

// vouched says the item's source vouches for it, see sourceMates.
func vouched(b *store.Brief, it store.Item, about map[string]bool) bool {
	mates, yes := 0, 0
	for _, o := range b.Items {
		if o.ID == it.ID || o.Source != it.Source || o.Kind == "finding" {
			continue
		}
		mates++
		if about[o.ID] {
			yes++
		}
	}
	return mates < sourceMates || float64(yes) >= sourceShare*float64(mates)
}

// takenUp says Tim took a story set aside, or one of changes to code
// alone, up, into the brief or into Queued: then it is judged, and a
// story set aside is from then on a story like any other. A reject, a
// note or a split leave it unjudged.
func takenUp(s store.Story) bool {
	switch s.State {
	case store.StateAccept, store.StateBrief, store.StateQueued:
		return true
	}
	return false
}

// link is a link written out in a text, which is no word of it.
var link = regexp.MustCompile(`https?://\S+`)

// wordCount is how many words the item's title and text have, its links
// left out.
func wordCount(it store.Item) int {
	return len(strings.FieldsFunc(link.ReplaceAllString(it.Title+" "+it.Text, " "), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}))
}
