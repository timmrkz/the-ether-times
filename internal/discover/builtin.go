package discover

import (
	"slices"
	"time"

	"ethertimes/internal/store"
)

// BuiltIn is the searches the app comes with, on the subjects the user
// asked the briefs to follow on 12 and 13 December 2026: prop AMMs, a
// security researcher's own disclosure, the clients' releases, the data
// dashboards, real-world assets on Ethereum and protocol research, and
// on 16 December 2026 the Ethereum Economic Zone. Each
// is written as the opening of the page it looks for, the way Exa reads
// a search best, and From names its subject. The user pauses or removes
// one on Searches, and only that is kept, store.Search, so the words
// here may be bettered in a later version and reach them.
var BuiltIn = []store.Search{
	{Key: "built prop-amms", From: "Prop AMMs", Words: "A proprietary AMM on Ethereum, where a market maker quotes its own prices onchain and fills trades from its own pool"},
	{Key: "built prop-amm-volume", From: "Prop AMMs", Words: "Prop AMM trading volume on Ethereum, by venue and by day"},
	{Key: "built client-advisories", From: "Security disclosures", Words: "Security advisory for an Ethereum client: the vulnerability, how severe it is, and the version that fixes it"},
	{Key: "built exploit-disclosures", From: "Security disclosures", Words: "A security researcher discloses a vulnerability in an Ethereum smart contract protocol, with proof-of-concept exploit code"},
	{Key: "built post-mortems", From: "Security disclosures", Words: "Post-mortem by the team of an exploit of a DeFi protocol on Ethereum: what happened, the funds lost and the fix"},
	{Key: "built consensus-releases", From: "Client releases", Words: "Release notes of Ethereum consensus clients"},
	{Key: "built execution-releases", From: "Client releases", Words: "Release notes of a new version of an Ethereum execution client"},
	{Key: "built dashboards", From: "Data dashboards", Words: "A dashboard of Ethereum onchain data, updated every day and free to read"},
	{Key: "built real-world-assets", From: "Real-world assets", Words: "A fund or treasury product is tokenized on Ethereum: the issuer, the assets and how much is onchain"},
	{Key: "built protocol-research", From: "Protocol research", Words: "A research post proposing a change to the Ethereum protocol, with the reasoning and open questions"},
	{Key: "built eez", From: "Ethereum Economic Zone", Words: "A rollup or an app joins the Ethereum Economic Zone (EEZ), where it calls Ethereum mainnet and other rollups in one transaction"},
}

func init() {
	for i := range BuiltIn {
		BuiltIn[i].Way = store.SearchBuilt
	}
}

// builtAsk is the built-in searches, in their order, but those the user
// paused or removed, each due, see earns, at most room. Each asks for
// the pages of the last Pushed. Eleven of them leave a first run room
// for one story, and one whose finds gave the user a story is asked again
// store.ProbationBriefs briefs later.
func builtAsk(builtIn, searches []store.Search, looked map[string]time.Time, sent []time.Time, score map[string]int, now time.Time, room int) []asking {
	var out []asking
	for _, b := range builtIn {
		if len(out) >= room {
			break
		}
		if i := slices.IndexFunc(searches, func(s store.Search) bool { return s.Key == b.Key }); i >= 0 && (searches[i].Paused || searches[i].Removed) {
			continue
		}
		if !earns(looked, sent, b.Key, score[b.Key]) {
			continue
		}
		out = append(out, asking{story: b.Key, words: b.Words, made: b.From, way: store.SearchBuilt,
			from: now.Add(-Pushed), to: now, why: builtWhy(b.From), many: MaxLike})
	}
	return out
}

// builtWhy is why a site a built-in search found is suggested.
func builtWhy(subject string) string {
	return "Found by the app's search for " + subject
}

// builtIn is the built-in search of key, with the words this version
// has for it, and whether there is one.
func (f *Finder) builtIn(key string) (store.Search, bool) {
	i := slices.IndexFunc(f.BuiltIn, func(s store.Search) bool { return s.Key == key })
	if i < 0 {
		return store.Search{}, false
	}
	return f.BuiltIn[i], true
}
