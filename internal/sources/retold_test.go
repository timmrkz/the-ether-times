package sources

import "testing"

func TestRetoldTakesTheSiteAndWhatIsUnderIt(t *testing.T) {
	for link, want := range map[string]string{
		"https://x.com/a/status/1":            "x.com",
		"https://www.coindesk.com/a":          "coindesk.com",
		"https://markets.cointelegraph.com/a": "cointelegraph.com",
		"https://notx.com/a":                  "",
		"https://blog.ethereum.org/a":         "",
	} {
		site, retold := Retold(link, Leave(nil))
		if site != want || retold != (want != "") {
			t.Errorf("Retold(%s) is %q, %v", link, site, retold)
		}
	}
	if _, retold := Retold("::", nil); !retold {
		t.Error("a link that cannot be read is taken as retold")
	}
}

func TestTheUsersListTakesThePlaceOfTheRetellers(t *testing.T) {
	if _, retold := Retold("https://x.com/a", []string{}); retold {
		t.Error("an empty list the user kept leaves nothing out")
	}
	if _, retold := Retold("https://mirror.xyz/a", Leave([]string{"mirror.xyz"})); !retold {
		t.Error("a site the user added is left out")
	}
}

func TestASiteToLeaveOutIsItsHost(t *testing.T) {
	for typed, want := range map[string]string{
		"Mirror.xyz":                     "mirror.xyz",
		" https://www.coindesk.com/a/b ": "coindesk.com",
		"news.example.org":               "news.example.org",
		"":                               "",
		"words with spaces":              "",
		"localhost":                      "",
		"https://user@site.com":          "",
		"bad_host.com":                   "",
	} {
		site, ok := Excluded(typed)
		if site != want || ok != (want != "") {
			t.Errorf("Excluded(%q) is %q, %v", typed, site, ok)
		}
	}
}
