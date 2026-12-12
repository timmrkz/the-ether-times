package sources

import (
	"net/url"
	"strings"
)

// Retellers are the sites where news surfaces after it started: X and
// Farcaster, where it is mostly reposted, and the sites that retell
// news. A page there is never where a story started, so a search for
// the start leaves them out, and so does the start a story's own links
// show. Tim asked for sources where the news starts on 12
// December 2026.
var Retellers = []string{
	"x.com", "twitter.com", "farcaster.xyz", "warpcast.com",
	"reddit.com", "youtube.com", "linkedin.com", "facebook.com", "t.me",
	"theblock.co", "coindesk.com", "cointelegraph.com", "decrypt.co",
	"blockworks.co", "thedefiant.io", "cryptoslate.com", "beincrypto.com",
	"bitcoinist.com", "newsbtc.com", "ambcrypto.com", "u.today",
	"crypto.news", "cryptonews.com", "coinmarketcap.com", "coingecko.com",
	"binance.com", "cryptopolitan.com", "coinpedia.org", "dailyhodl.com",
	"thecryptobasic.com", "coinspeaker.com", "crypto.com", "kraken.com",
	"bankless.com", "dlnews.com", "unchainedcrypto.com", "protos.com",
	"cryptobriefing.com", "finbold.com", "investing.com", "yahoo.com",
	"forbes.com", "bloomberg.com", "reuters.com", "fortune.com",
}

// Retold says whether link is a page of a site in Retellers, or of one
// under it, and a link that cannot be read is taken as one.
func Retold(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return true
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	for _, d := range Retellers {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}
