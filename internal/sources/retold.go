package sources

import (
	"net/url"
	"slices"
	"strings"
)

// Retellers are the sites where news surfaces after it started: X and
// Farcaster, where it is mostly reposted, Farcaster's casts read on
// Neynar's explorer too, and the sites that retell
// news. A page there is never where a story started, so a search for
// the start leaves them out, and so does the start a story's own links
// show. Tim asked for sources where the news starts on 12
// December 2026. A post on X is the exception, where news can start,
// see collect.Kind.Post and
// docs/decisions/2026-12-16-posts-on-x-where-news-starts.md.
var Retellers = append(slices.Clone(Social),
	"theblock.co", "coindesk.com", "cointelegraph.com", "decrypt.co",
	"blockworks.co", "thedefiant.io", "cryptoslate.com", "beincrypto.com",
	"bitcoinist.com", "newsbtc.com", "ambcrypto.com", "u.today",
	"crypto.news", "cryptonews.com", "coinmarketcap.com", "coingecko.com",
	"binance.com", "cryptopolitan.com", "coinpedia.org", "dailyhodl.com",
	"thecryptobasic.com", "coinspeaker.com", "crypto.com", "kraken.com",
	"bankless.com", "dlnews.com", "unchainedcrypto.com", "protos.com",
	"cryptobriefing.com", "finbold.com", "investing.com", "yahoo.com",
	"forbes.com", "bloomberg.com", "reuters.com", "fortune.com",
)

// Social are the sites where people post. A search for the answer to a
// question leaves out these alone: a news site that tells the answer
// tells it as well as the page it started on, as the user agreed on 24
// December 2026.
var Social = []string{
	"x.com", "twitter.com", "farcaster.xyz", "warpcast.com", "explorer.neynar.com",
	"reddit.com", "youtube.com", "linkedin.com", "facebook.com", "t.me",
}

// Retold gives the site of leave that link is a page of, or of one under
// it, and whether there is one. leave is the sites the user leaves out,
// store.Exclusions.Leave of Retellers. A link that cannot be read is taken as
// one, of no site.
func Retold(link string, leave []string) (string, bool) {
	u, err := url.Parse(link)
	if err != nil {
		return "", true
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	for _, d := range leave {
		// host is d or a host under it, told without a new string.
		if n := len(host) - len(d); host == d || (n > 0 && host[n-1] == '.' && host[n:] == d) {
			return d, true
		}
	}
	return "", false
}

// Excluded is the site the user typed to leave out, as Retold reads it:
// the host of a link, or the name of a site, lower case and with no
// www., and whether it is one.
func Excluded(typed string) (string, bool) {
	typed = strings.ToLower(strings.TrimSpace(typed))
	if !strings.Contains(typed, "://") {
		typed = "https://" + typed
	}
	u, err := url.Parse(typed)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return "", false
	}
	host := strings.TrimPrefix(u.Hostname(), "www.")
	if !strings.Contains(host, ".") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.ContainsAny(host, " _") {
		return "", false
	}
	return host, true
}
