package data

import (
	"context"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// chainsClient is the recorded APIs, with growthepie's fundamentals as
// they were on 22 December 2026 at 13:07 UTC, cut to every chain's
// transactions of the days the findings below compare and to the value
// each secured on 6 and 13 December.
func chainsClient(t testing.TB) *apis {
	a := serve(t)
	b, err := testdata.ReadFile("testdata/growthepie-chains.json")
	if err != nil {
		t.Fatal(err)
	}
	a.instead = func(address string) (int, string, bool) {
		return 0, string(b), address == growthepieQuarter
	}
	return a
}

// A finding of a chain is read with the apps that moved its number and
// the other chains that moved the same way over its own days: the drafts
// of Arbitrum One's fall and Ink's rise only said the number again,
// report of 21 December 2026, issue 344.
func TestAChainsFindingIsReadWithWhatMovedIt(t *testing.T) {
	t.Parallel()
	const metric, apps = "https://www.growthepie.com/fundamentals/transaction-count", "https://www.growthepie.com/applications"
	a := chainsClient(t)
	for _, tc := range []struct {
		name, place, url, title string
		day                     int
		// says is what each page says, by its address, and no other page
		// of growthepie is given.
		says map[string]string
	}{
		{"a chain whose apps growthepie knows", "txcount/base", metric, "Weekly transactions on Base up 13 % in a week", 20, map[string]string{
			apps: "Transactions on Base by app in the last 7 days, against the 7 days before, for the apps growthepie knows, together 28.4 million, 21.9 million the week before, +30 %. The apps that changed the most, up or down:" +
				" 1. ETH (Native Transfer), 9.02 million, 4.18 million the week before, +116 %." +
				" 2. Metric (Oracle), 6.74 million, 5.82 million the week before, +16 %.",
			metric: "Weekly transactions on Base on 20 December 2026 against a week before, by growthepie's numbers: 83.5 million, +13 %. Of the 24 other chains it follows, 6 went up by 7 % or more over the same days, and 5 went the other way by as much. The largest that went up too: 1. OP Mainnet, 15 million, +31 %.",
		}},
		{"a fall most chains shared, of a finding of ETHBEAT older than the apps' week", "project-activity/arbitrum", "https://ethbeat.org/scaling/projects/arbitrum", "Weekly operations on Arbitrum One down 51 % in a week", 16, map[string]string{
			metric: "Weekly transactions on Arbitrum One on 16 December 2026 against a week before, by growthepie's numbers: 8.86 million, -51 %. Of the 24 other chains it follows, 14 went down by 10 % or more over the same days, and 3 went the other way by as much. The largest that went down too: 1. Base, 73.7 million, -26 %. 2. Robinhood Chain, 30.6 million, -34 %.",
		}},
		{"a move of 30 days", "txcount/fraxtal", metric, "Weekly transactions on Fraxtal up 124 % in 30 days", 17, map[string]string{
			metric: "Weekly transactions on Fraxtal on 17 December 2026 against 30 days before, by growthepie's numbers: 335k, +124 %.",
		}},
		{"a level, whose chain ETHBEAT calls by the same name", "project-tvs/unichain", "https://ethbeat.org/scaling/projects/unichain", "Value secured by Unichain up 24 % in a week", 13, map[string]string{
			"https://www.growthepie.com/fundamentals/total-value-secured": "Value secured on Unichain on 13 December 2026 against a week before, by growthepie's numbers: $122 million, +24 %. Of the 23 other chains it follows, 2 went up by 10 % or more over the same days, and 1 went the other way by as much. The largest that went up too: 1. Ink, $836 million, +21 %. 2. Mode Network, $4.79 million, +11 %.",
		}},
		{"a chain ETHBEAT has another key for", "project-activity/roninnetwork", "https://ethbeat.org/scaling/projects/ronin", "Weekly operations on Ronin up 4 % in a week", 18, map[string]string{
			metric: "Weekly transactions on Ronin on 18 December 2026 against a week before, by growthepie's numbers: 866k, +3 %.",
		}},
		{"a chain growthepie does not follow", "project-activity/abstract", "https://ethbeat.org/scaling/projects/abstract", "Weekly operations on Abstract down 29 % in a week", 17, nil},
	} {
		it := store.Item{Kind: "finding", Place: tc.place, URL: tc.url, Title: tc.title, At: time.Date(2026, 12, tc.day, 0, 0, 0, 0, time.UTC)}
		got := map[string]string{}
		for _, l := range Breakdown(context.Background(), breakdownClient(a), it) {
			if strings.HasPrefix(l.URL, growthepiePages) {
				got[l.URL] = l.Text
			}
		}
		for page, want := range tc.says {
			if !strings.HasPrefix(got[page], want) {
				t.Errorf("%s: %s says %q, want it to begin %q", tc.name, page, got[page], want)
			}
			delete(got, page)
		}
		if len(got) > 0 {
			t.Errorf("%s: it is also given %q", tc.name, got)
		}
	}
}

// Only growthepie answering for the apps, or only for the chains, gives
// the page it answers for, and an address counted for every app it uses
// is never summed over the apps.
func TestWhatGrowthepieDoesNotAnswerIsLeftOut(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	answers := map[string]string{
		growthepieApps: `{"data":{"types":["owner_project","origin_key","daa","prev_daa"],"data":[
			["new-app","base",900,0],["old-app","base",100,400],["elsewhere","ink",5,1],["short"]]},"last_updated_utc":"2026-12-22 05:30:11"}`,
	}
	got := movers(func(address string, _ int64) ([]byte, error) {
		if b, ok := answers[address]; ok {
			return []byte(b), nil
		}
		return nil, errNoSeries
	}, "daa", "base", store.Item{Kind: "finding", At: day})
	want := "Active addresses on Base by app in the last 7 days, against the 7 days before, for the apps growthepie knows. The apps that changed the most, up or down: 1. New App, 900, none the week before. 2. Old App, 100, 400 the week before, -75 %."
	if len(got) != 1 || got[0].Text != want {
		t.Errorf("the pages are %+v, want one that says %q", got, want)
	}
}

// What growthepie answers is untrusted: an answer of any shape reads as
// the movers of a chain or as none, and never panics.
func FuzzMoversAnswers(f *testing.F) {
	for _, name := range []string{"growthepie-apps.json", "growthepie-projects.json"} {
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add([]byte(`[{"metric_key":"tvl","origin_key":"base","date":"2026-12-13","value":2},{"metric_key":"tvl","origin_key":"base","date":"2026-12-06","value":1},{"metric_key":"tvl","origin_key":"ink","date":"2026-12-13","value":1e12},{"metric_key":"tvl","origin_key":"ink","date":"2026-12-06","value":0.1}]`))
	f.Add([]byte(`{"chains":{"base":{"name":" "}},"data":{"types":["owner_project","origin_key","txcount","prev_txcount"],"data":[["-","base",1e308,1e308]]},"last_updated_utc":"2026-12-13 00:00:00"}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		it := store.Item{Kind: "finding", Title: "x in a week", At: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}
		for _, kind := range []string{"txcount", "tvl"} {
			for _, l := range movers(func(string, int64) ([]byte, error) { return body, nil }, kind, "base", it) {
				if l.URL == "" || l.Text == "" || strings.ContainsAny(l.Text, "\n") {
					t.Errorf("a page with no link or text, or a line of the answer's own: %+v", l)
				}
			}
		}
	})
}
