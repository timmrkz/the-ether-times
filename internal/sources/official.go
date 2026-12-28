package sources

import (
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Official says link leads to an authority's own site: a regulator, a
// ministry, a court. Its host ends in what only a state or the European Union
// can have: .gov, .gov.uk and its like where the country keeps gov for its
// government, as the public suffix list has it, and .europa.eu. A site that
// calls itself gov, as gov.uniswap.org does, is none. The regulators of
// Britain, Germany, Switzerland and Japan are on hosts that end otherwise,
// fca.org.uk, bafin.de, finma.ch and fsa.go.jp, and are not known here.
//
// What an authority says there is the news itself, not a retelling of it, and
// most of it is not about crypto: of the 96 entries the feeds of the SEC, the
// CFTC, ESMA and the Federal Register held on 28 December 2026, 82 named
// nothing of it. See docs/decisions/2026-12-28-news-from-the-regulators.md.
func Official(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	host := Site(u.Hostname())
	if host == "europa.eu" || strings.HasSuffix(host, ".europa.eu") {
		return true
	}
	suffix, listed := publicsuffix.PublicSuffix(host)
	return listed && (suffix == "gov" || strings.HasPrefix(suffix, "gov."))
}
