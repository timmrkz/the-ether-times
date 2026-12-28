package sources

import (
	"net/url"
	"regexp"
)

// authority is the host of a site only a state or the European Union can
// have: .gov is given to governments in the United States alone, .gov.uk and
// its like by each country, and .europa.eu is the Union's own. A site that
// calls itself gov, as gov.uniswap.org does, is none.
var authority = regexp.MustCompile(`(?:^|\.)(?:gov|gov\.[a-z]{2}|europa\.eu)$`)

// Official says link leads to an authority's own site: a regulator, a
// ministry, a court. What it says there is the news itself, not a retelling
// of it, and most of it is not about crypto: of the 96 entries the
// feeds of the SEC, the CFTC, ESMA and the Federal Register held on 28
// December 2026, 82 named nothing of it. See
// docs/decisions/2026-12-28-news-from-the-regulators.md.
func Official(link string) bool {
	u, err := url.Parse(link)
	return err == nil && authority.MatchString(Site(u.Hostname()))
}
