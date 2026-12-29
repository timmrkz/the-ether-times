package sources

import "testing"

// A site is an authority's by the ending of its host, which only a state or
// the European Union is given. One that writes gov in front, as the forums of
// Uniswap and Optimism do, is anybody's.
func TestOfficial(t *testing.T) {
	t.Parallel()
	for link, want := range map[string]bool{
		"https://www.sec.gov/newsroom/press-releases/2026-136-sec-rescinds-regulation-nms-rules-611-610e": true,
		"https://cftc.gov/PressRoom/PressReleases/9165-26":                                                true,
		"https://www.federalregister.gov/api/v1/documents.rss?order=newest":                               true,
		"https://WWW.OCC.GOV/rss/occ_news.xml":                                                            true,
		"https://www.esma.europa.eu/rss.xml":                                                              true,
		"https://www.mas.gov.sg/news/x":                                                                   true,
		"https://www.gov.uk/government/news/x":                                                            true,
		"https://treasury.gov.au/x":                                                                       true,
		"https://pay.gov.cc/x":                                                                            false,
		"https://gov.uniswap.org/t/x/1":                                                                   false,
		"https://gov.optimism.io/t/x/1":                                                                   false,
		"https://sec.gov.example.com/x":                                                                   false,
		"https://notsec-gov.com/x":                                                                        false,
		"https://neuropa.eu/x":                                                                            false,
		"https://coindesk.com/policy/sec.gov":                                                             false,
		"":                                                                                                false,
		"https://%zz.gov/":                                                                                false,
	} {
		if got := Official(link); got != want {
			t.Errorf("Official(%q) = %v, want %v", link, got, want)
		}
	}
}
