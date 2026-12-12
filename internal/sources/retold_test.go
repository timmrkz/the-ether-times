package sources

import "testing"

func TestRetoldTakesTheSiteAndWhatIsUnderIt(t *testing.T) {
	for link, want := range map[string]bool{
		"https://x.com/a/status/1":            true,
		"https://www.coindesk.com/a":          true,
		"https://markets.cointelegraph.com/a": true,
		"https://notx.com/a":                  false,
		"https://blog.ethereum.org/a":         false,
		"::":                                  true,
	} {
		if Retold(link) != want {
			t.Errorf("Retold(%s) is %v", link, !want)
		}
	}
}
