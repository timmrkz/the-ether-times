package data

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// ranksYear is testdata/ranks-year.json, recorded from Coin Metrics on 28
// December 2026: the market cap in millions of dollars of each token that
// was one of the 26 largest on a day from 5 September 2025 to 27 December
// 2026, one number a day, 0 for none, and the prices of six of them. Gecko
// is the same from CoinGecko, of the two in its top 20 of that day that Coin
// Metrics does not have, from 28 December 2025.
type ranksYear struct {
	First  string               `json:"first"`
	Names  map[string]string    `json:"names"`
	Caps   map[string][]float64 `json:"caps"`
	Prices map[string][]float64 `json:"prices"`
	Gecko  map[string][]float64 `json:"gecko"`
}

// markets answers as CoinGecko, CoinMarketCap and Coin Metrics do, at noon
// of the day now, from the record: both lists hold what the tokens closed
// at the day before, CoinMarketCap's without the ones it leaves out of its
// places. gecko and capped change what each has of a token, and
// down are the hosts that answer nothing.
type markets struct {
	t             testing.TB
	rec           ranksYear
	first, now    time.Time
	gecko, capped func(ticker string, x float64) float64
	down          []string
	// unclosed are the tokens whose close of the day before is not there.
	unclosed map[string]bool
	asked    []string
}

func newMarkets(t testing.TB, now time.Time) *markets {
	t.Helper()
	b, err := testdata.ReadFile("testdata/ranks-year.json")
	if err != nil {
		t.Fatal(err)
	}
	same := func(_ string, x float64) float64 { return x }
	m := &markets{t: t, now: now, gecko: same, capped: same}
	if err := json.Unmarshal(b, &m.rec); err != nil {
		t.Fatal(err)
	}
	if m.first, err = time.Parse(time.DateOnly, m.rec.First); err != nil {
		t.Fatal(err)
	}
	return m
}

type listedAs struct {
	ticker string
	cap    float64
}

// list is every token by its market cap, as changed has it.
func (m *markets) list(changed func(string, float64) float64) []listedAs {
	yesterday := int(m.now.Sub(m.first)/(24*time.Hour)) - 1
	var out []listedAs
	for _, all := range []map[string][]float64{m.rec.Caps, m.rec.Gecko} {
		for ticker, caps := range all {
			// CoinGecko's history leaves out some days its list does not.
			i := yesterday
			for i > 0 && caps[i] == 0 && m.rec.Gecko[ticker] != nil {
				i--
			}
			if x := changed(ticker, caps[i]*1e6); x > 0 {
				out = append(out, listedAs{ticker, x})
			}
		}
	}
	slices.SortFunc(out, func(a, b listedAs) int { return cmp.Compare(b.cap, a.cap) })
	return out
}

func (m *markets) instead(address string) (int, string, bool) {
	u, err := url.Parse(address)
	if err != nil {
		m.t.Errorf("asked %q", address)
		return 0, "", false
	}
	q := u.Query()
	host := u.Hostname()
	if host == "community-api.coinmetrics.io" && q.Get("metrics") != "CapMrktEstUSD" {
		host = "history"
	}
	if strings.HasSuffix(u.Path, "/market_chart") {
		host = "chart"
	}
	m.asked = append(m.asked, host)
	if slices.Contains(m.down, host) {
		return http.StatusServiceUnavailable, "", true
	}
	var rows []string
	switch host {
	case "api.coingecko.com":
		for i, l := range m.list(m.gecko) {
			rows = append(rows, fmt.Sprintf(`{"id":%q,"symbol":%q,"name":%q,"market_cap":%.0f,"market_cap_rank":%d}`, strings.ReplaceAll(l.ticker, "_", "-"), l.ticker, m.rec.Names[l.ticker], l.cap, i+1))
		}
		return 0, "[" + strings.Join(rows, ",") + "]", true
	case "chart":
		ticker := strings.ReplaceAll(strings.Split(u.Path, "/")[4], "-", "_")
		all := m.rec.Gecko[ticker]
		if all == nil {
			all = m.rec.Caps[ticker]
		}
		for i, x := range all {
			if at := m.first.AddDate(0, 0, i+1); at.Before(m.now) && x > 0 {
				rows = append(rows, fmt.Sprintf(`[%d,%.0f]`, at.UnixMilli(), x*1e6))
			}
		}
		return 0, `{"market_caps":[` + strings.Join(rows, ",") + `]}`, true
	case "pro-api.coinmarketcap.com":
		for i, l := range m.list(func(ticker string, x float64) float64 {
			if slices.Contains([]string{"figr_heloc", "wbt", "usds", "usdy"}, ticker) {
				return 0
			}
			return m.capped(ticker, x)
		}) {
			rows = append(rows, fmt.Sprintf(`{"symbol":%q,"name":%q,"cmc_rank":%d,"quote":[{"symbol":"USD","market_cap":%.0f}]}`, strings.ToUpper(l.ticker), m.rec.Names[l.ticker], i+1, l.cap))
		}
		return 0, `{"data":[` + strings.Join(rows, ",") + `]}`, true
	case "community-api.coinmetrics.io", "history":
		from, err := time.Parse(time.DateOnly, q.Get("start_time"))
		if err != nil {
			m.t.Errorf("asked %q", address)
		}
		for _, ticker := range strings.Split(q.Get("assets"), ",") {
			for i, x := range m.rec.Caps[ticker] {
				at := m.first.AddDate(0, 0, i)
				if at.Before(from) || at.After(m.now) || x == 0 || m.unclosed[ticker] && at.Equal(day(m.now).AddDate(0, 0, -1)) {
					continue
				}
				row := fmt.Sprintf(`{"asset":%q,"time":"%sT00:00:00.000000000Z","CapMrktEstUSD":"%.0f"`, ticker, at.Format(time.DateOnly), x*1e6)
				if host == "history" && m.rec.Prices[ticker] != nil {
					row += fmt.Sprintf(`,"PriceUSD":"%v"`, m.rec.Prices[ticker][i])
				}
				rows = append(rows, row+"}")
			}
		}
		return 0, `{"data":[` + strings.Join(rows, ",") + `]}`, true
	}
	return 0, "", false
}

// collect reads the order at m.now for a brief whose news goes back three
// days, with what seen holds told before, and adds what it tells to seen.
func (m *markets) collect(a *apis, seen map[string]bool) sources.Result {
	m.t.Helper()
	a.instead = m.instead
	r := a.reader(1)
	r.Now = func() time.Time { return m.now }
	res, err := r.Read(context.Background(), sources.Request{
		Source: store.Source{Kind: store.KindData, Address: tokens.Address},
		Since:  m.now.AddDate(0, 0, -1), Fresh: m.now.AddDate(0, 0, -3), Briefs: 3,
		Seen: func(id string) bool { return seen[id] },
	})
	if err != nil && len(m.down) == 0 {
		m.t.Fatal(err)
	}
	for _, it := range res.Items {
		seen[it.ID] = true
	}
	return res
}

func noon(month time.Month, d int) time.Time {
	return time.Date(2026, month, d, 12, 0, 0, 0, time.UTC)
}

// usdcOverBNB is what res tells of USDC and BNB, nil for nothing.
func usdcOverBNB(res sources.Result) *store.Item {
	for _, it := range res.Items {
		if it.Place == "rank/tokens/usdc-over-bnb" {
			return &it
		}
	}
	return nil
}

// USDC passed BNB in the first days of December 2026, the swap the user
// saw. It is told once it stood, once, with which of the two moved.
func TestATokenPassingAnotherInTheTopTenIsTold(t *testing.T) {
	t.Parallel()
	a, m, seen := serve(t), newMarkets(t, noon(time.December, 3)), map[string]bool{}
	if it := usdcOverBNB(m.collect(a, seen)); it != nil {
		t.Fatalf("told %q before it happened", it.Title)
	}
	m.now = noon(time.December, 5)
	it := usdcOverBNB(m.collect(a, seen))
	if it == nil {
		t.Fatal("not told that USDC passed BNB")
	}
	if want := "USDC passes BNB to become the 4th largest token by market cap"; it.Title != want {
		t.Errorf("title %q, want %q", it.Title, want)
	}
	want := "USDC has stood above BNB by market cap since the close of 3 December 2026." +
		" On CoinGecko USDC is 4th now with $68.4 billion, and BNB is 5th with $56.4 billion, 18 % less." +
		" In the 30 days to the close of 4 December 2026 USDC went from $70.7 billion to $68.4 billion, down 3 %, with its price about the same and its supply down 3 %," +
		" and BNB went from $94.6 billion to $56.4 billion, down 40 %, with its price down 40 % and its supply about the same. So both fell, BNB more." +
		" Before that USDC last closed above BNB on 30 June 2026, and on one day of the year before." +
		" CoinMarketCap has the two in the same order, USDC 4th with $68.4 billion and BNB 5th with $56.4 billion."
	if it.Text != want {
		t.Errorf("said %q\nwant %q", it.Text, want)
	}
	if it.URL != "https://www.coingecko.com" || it.Section != "defi" || it.Kind != "finding" || it.Stands != 2 || !it.At.Equal(december(5)) {
		t.Errorf("finding %+v", it)
	}
	m.now = noon(time.December, 6)
	if it := usdcOverBNB(m.collect(a, seen)); it != nil {
		t.Errorf("told %q again", it.Title)
	}
}

// What September and the first week of December 2026 would have told, one
// Collect a day: each swap once, and none of the many that did not last.
func TestTheOrderOfSixWeeks(t *testing.T) {
	t.Parallel()
	a, m, seen := serve(t), newMarkets(t, noon(time.August, 28)), map[string]bool{}
	var got []string
	checked := 0
	for ; !m.now.After(noon(time.December, 7)); m.now = m.now.AddDate(0, 0, 1) {
		if m.now.Equal(noon(time.October, 1)) {
			m.now = noon(time.December, 1)
		}
		m.asked = nil
		for _, it := range m.collect(a, seen).Items {
			got = append(got, m.now.Format("2 Jan: ")+it.Title)
		}
		if slices.Contains(m.asked, "pro-api.coinmarketcap.com") {
			checked++
		}
	}
	want := []string{
		"7 Sep: ZEC enters CoinGecko's top 10 tokens by market cap, HYPE falls out",
		"4 Dec: XLM falls out of CoinGecko's top 20 tokens by market cap",
		"5 Dec: USDT passes ETH to become the 2nd largest token by market cap",
		"5 Dec: USDC passes BNB to become the 4th largest token by market cap",
		"5 Dec: DAI enters CoinGecko's top 20 tokens by market cap, NEAR falls out",
	}
	if !slices.Equal(got, want) {
		t.Errorf("told\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if checked != 3 {
		t.Errorf("CoinMarketCap was asked on %d days, want the 3 with a swap", checked)
	}
}

// set changes what a token closed at from the day d on, in billions, for
// every site alike.
func (m *markets) set(ticker string, d time.Time, billions float64) {
	all := m.rec.Caps[ticker]
	if all == nil {
		all = m.rec.Gecko[ticker]
	}
	for i := int(d.Sub(m.first) / (24 * time.Hour)); i < len(all); i++ {
		all[i] = billions * 1e3
	}
}

// What a token that falls does to the places of the others, each told as
// the one story it is. CoinGecko's 8th and 16th, which Coin Metrics does
// not have, hold their places all the while.
func TestATokenThatFallsIsOneStory(t *testing.T) {
	t.Parallel()
	on := december(20)
	for name, c := range map[string]struct {
		fall func(m *markets)
		want []string
	}{
		"ADA drops out of the top 20": {
			func(m *markets) { m.set("ada", on, 3) },
			[]string{"ADA falls out of CoinGecko's top 20 tokens by market cap, DAI takes its place"},
		},
		"one Coin Metrics does not have takes its place": {
			func(m *markets) {
				m.set("wbt", m.first, 4)
				m.set("wbt", on, 4.4)
				m.set("ada", on, 3)
			},
			[]string{"ADA falls out of CoinGecko's top 20 tokens by market cap"},
		},
		"two drop out on one day": {
			func(m *markets) { m.set("ada", on, 3); m.set("link", on, 2.9) },
			[]string{"ADA falls out of CoinGecko's top 20 tokens by market cap", "LINK falls out of CoinGecko's top 20 tokens by market cap"},
		},
		"one Coin Metrics does not have drops out": {
			func(m *markets) { m.set("wbt", on, 1) },
			nil,
		},
		"ADA drops out and Coin Metrics does not have it": {
			func(m *markets) {
				m.set("ada", on, 3)
				m.rec.Gecko["ada"] = m.rec.Caps["ada"]
				delete(m.rec.Caps, "ada")
			},
			nil,
		},
		"one CoinMarketCap does not list falls out": {
			func(m *markets) { m.set("usds", m.first, 20); m.set("usds", on, 5) },
			[]string{"HYPE enters CoinGecko's top 10 tokens by market cap, USDS falls out"},
		},
		"BNB falls under two": {
			func(m *markets) { m.set("bnb", on, 30) },
			[]string{"XRP passes BNB to become the 5th largest token by market cap"},
		},
		"one falls out of the top 10 and the top 20": {
			func(m *markets) { m.set("trx", on, 1) },
			[]string{"TRX falls out of CoinGecko's top 10 tokens by market cap, ZEC takes its place"},
		},
	} {
		a, m, seen := serve(t), newMarkets(t, noon(time.December, 21)), map[string]bool{}
		c.fall(m)
		var got []string
		for range 6 {
			for _, it := range m.collect(a, seen).Items {
				got = append(got, it.Title)
			}
			m.now = m.now.AddDate(0, 0, 1)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: told %q, want %q", name, got, c.want)
		}
	}
}

// ETH passing Bitcoin is the flippening. No chart stands out more, and it
// does not wait for a second close.
func TestTheFlippeningIsTold(t *testing.T) {
	t.Parallel()
	m := newMarkets(t, noon(time.November, 21))
	from := int(m.now.Sub(m.first)/(24*time.Hour)) - 1
	for i := from; i < len(m.rec.Caps["eth"]); i++ {
		m.rec.Caps["eth"][i] = m.rec.Caps["btc"][i] + 5_000
	}
	res := m.collect(serve(t), map[string]bool{})
	if len(res.Items) != 1 {
		t.Fatalf("told %q", titles(res.Items))
	}
	it := res.Items[0]
	keptApart(t, it.Text, it.Numbers)
	if it.Title != "ETH passes BTC to become the largest token by market cap" || !strings.Contains(it.Text, "the flippening") || it.Stands != 4 {
		t.Errorf("finding %+v", it)
	}
}

// A swap not every source agrees on is not told, and is told once they do.
func TestASwapTheSourcesDisagreeOnIsNotTold(t *testing.T) {
	t.Parallel()
	times := func(which string, by float64) func(string, float64) float64 {
		return func(ticker string, x float64) float64 {
			if ticker == which {
				return x * by
			}
			return x
		}
	}
	for name, c := range map[string]struct {
		set func(m *markets)
		why string
	}{
		"CoinMarketCap has them the other way round": {func(m *markets) { m.capped = times("bnb", 1.24) }, "CoinMarketCap has USDC and BNB the other way round"},
		"CoinMarketCap counts one far otherwise":     {func(m *markets) { m.capped = times("usdc", 1.5) }, "CoinMarketCap does not list USDC at that market cap"},
		"CoinMarketCap does not list one":            {func(m *markets) { m.capped = times("bnb", 0) }, "CoinMarketCap does not list BNB at that market cap"},
		"CoinGecko has them the other way round":     {func(m *markets) { m.gecko = times("bnb", 1.23) }, "CoinGecko has USDC no longer above BNB"},
		"a ticker is another token on CoinGecko":     {func(m *markets) { m.gecko = times("usdc", 1.5) }, ""},
	} {
		m, seen, a := newMarkets(t, noon(time.December, 5)), map[string]bool{}, serve(t)
		same := m.gecko
		c.set(m)
		res := m.collect(a, seen)
		if it := usdcOverBNB(res); it != nil {
			t.Errorf("%s: told %q", name, it.Title)
		}
		if len(res.Walk) != 1 || res.Walk[0].Unproved != c.why || res.Walk[0].Failed != "" {
			t.Errorf("%s: %+v, want it unproved for %q", name, res.Walk, c.why)
		}
		m.gecko, m.capped, m.now = same, same, noon(time.December, 6)
		if usdcOverBNB(m.collect(a, seen)) == nil {
			t.Errorf("%s: not told once they agree", name)
		}
	}
}

// A drop-out is told as CoinGecko's page shows it, so ADA back inside since
// the last close is not one, and neither is one CoinMarketCap sees above
// those inside.
func TestADropOutTheListsDoNotShowIsNotTold(t *testing.T) {
	t.Parallel()
	back := func(ticker string, x float64) float64 {
		if ticker == "ada" {
			return x * 1.2
		}
		return x
	}
	for why, set := range map[string]func(m *markets){
		"CoinGecko has ADA 19th now":                        func(m *markets) { m.gecko = back },
		"CoinMarketCap has ADA and XLM the other way round": func(m *markets) { m.capped = back },
	} {
		m := newMarkets(t, noon(time.December, 21))
		m.set("ada", december(20), 3.7)
		set(m)
		if res := m.collect(serve(t), map[string]bool{}); len(res.Items) != 0 || res.Walk[0].Unproved != why {
			t.Errorf("told %q, unproved for %q, want for %q", titles(res.Items), res.Walk[0].Unproved, why)
		}
	}
}

// Coin Metrics closes one token after the other. While most of a day is
// missing, the day before is the newest, and one token with no close yet
// stands as the day before.
func TestADayThatHasNotClosedForAll(t *testing.T) {
	t.Parallel()
	m := newMarkets(t, noon(time.December, 5))
	m.unclosed = map[string]bool{"sol": true}
	if res := m.collect(serve(t), map[string]bool{}); usdcOverBNB(res) == nil {
		t.Errorf("told %q with one close missing, %+v", titles(res.Items), res.Walk)
	}
	// On the 3rd USDC was 0.3 % ahead, on the 4th 21 %.
	m.unclosed = map[string]bool{}
	for ticker := range m.rec.Caps {
		m.unclosed[ticker] = ticker != "usdc" && ticker != "bnb"
	}
	if res := m.collect(serve(t), map[string]bool{}); usdcOverBNB(res) != nil {
		t.Errorf("told %q before the day had closed", titles(res.Items))
	}
}

// The first three places hardly ever change, so a month the other way
// round is enough there, and less is not.
func TestAMonthIsEnoughForTheFirstThree(t *testing.T) {
	t.Parallel()
	for back, want := range map[int]bool{40: true, 20: false} {
		m := newMarkets(t, noon(time.December, 5))
		i := int(m.now.Sub(m.first)/(24*time.Hour)) - back
		m.rec.Caps["usdt"][i] = m.rec.Caps["eth"][i] + 1
		res := m.collect(serve(t), map[string]bool{})
		got := slices.ContainsFunc(res.Items, func(it store.Item) bool { return strings.HasPrefix(it.Title, "USDT passes ETH") })
		if got != want {
			t.Errorf("ahead for a day %d days before: told %v, want %v", back, got, want)
		}
	}
}

// Coin Metrics had a token at many times its size for a day in January
// 2026. Such a day moves nobody's place.
func TestAWrongCloseMovesNobody(t *testing.T) {
	t.Parallel()
	m := newMarkets(t, noon(time.November, 21))
	real := slices.Clone(m.rec.Caps["ltc"])
	yesterday := int(m.now.Sub(m.first)/(24*time.Hour)) - 1
	m.rec.Caps["ltc"][yesterday] = 33_000
	m.gecko = func(ticker string, x float64) float64 {
		if ticker == "ltc" {
			return real[yesterday] * 1e6
		}
		return x
	}
	if res := m.collect(serve(t), map[string]bool{}); len(res.Items) != 0 || res.Walk[0].Unproved != "" {
		t.Errorf("told %q, %+v", titles(res.Items), res.Walk)
	}
}

// Two tokens as close as these pass each other for a day first. That day
// does not hide the swap that stays.
func TestADayAheadBeforeTheSwapDoesNotHideIt(t *testing.T) {
	t.Parallel()
	m := newMarkets(t, noon(time.December, 5))
	i := int(noon(time.November, 20).Sub(m.first) / (24 * time.Hour))
	m.rec.Caps["usdc"][i] = m.rec.Caps["bnb"][i] * 1.01
	if usdcOverBNB(m.collect(serve(t), map[string]bool{})) == nil {
		t.Error("not told")
	}
}

// A swap from before the news of the brief is no news, so the first
// Collect does not tell the last days of the order.
func TestAnOldSwapIsNotTold(t *testing.T) {
	t.Parallel()
	res := newMarkets(t, noon(time.December, 9)).collect(serve(t), map[string]bool{})
	if it := usdcOverBNB(res); it != nil {
		t.Errorf("told %q of 4 December on the 9th", it.Title)
	}
}

// Where a source answers nothing the swap waits, the place says why, and
// the next Collect tells it. Only the closes since 2019 can be left out.
func TestASourceThatIsDown(t *testing.T) {
	t.Parallel()
	for _, down := range []string{"api.coingecko.com", "community-api.coinmetrics.io", "chart", "pro-api.coinmarketcap.com"} {
		a, m, seen := serve(t), newMarkets(t, noon(time.December, 5)), map[string]bool{}
		m.down = []string{down}
		res := m.collect(a, seen)
		if len(res.Items) != 0 || len(res.Walk) != 1 || res.Walk[0].Failed == "" || res.Map.Places[0].Failed == "" {
			t.Errorf("%s down: told %q, walk %+v", down, titles(res.Items), res.Walk)
		}
		m.down, m.now = nil, noon(time.December, 6)
		if usdcOverBNB(m.collect(a, seen)) == nil {
			t.Errorf("%s back: not told", down)
		}
	}
	m := newMarkets(t, noon(time.December, 5))
	m.down = []string{"history"}
	it := usdcOverBNB(m.collect(serve(t), map[string]bool{}))
	if it == nil || strings.Contains(it.Text, "In the 30 days") || strings.Contains(it.Text, "closed above") {
		t.Errorf("without the closes since 2019 told %+v", it)
	}
}

// The lists as the two sites gave them, by hand from their pages.
func TestTheListsOfTokensAreRead(t *testing.T) {
	t.Parallel()
	gecko, err := parseGeckoTokens(fixture(t, geckoLargest))
	if err != nil {
		t.Fatal(err)
	}
	capped, err := parseCapTokens(fixture(t, capLargest))
	if err != nil {
		t.Fatal(err)
	}
	for ticker, places := range map[string][2]int{"btc": {1, 1}, "eth": {2, 2}, "usdc": {4, 4}, "bnb": {5, 5}, "ada": {19, 16}} {
		a, _ := byTicker(gecko, ticker)
		b, _ := byTicker(capped, ticker)
		if a.place != places[0] || b.place != places[1] {
			t.Errorf("%s stands %d and %d, want %v", ticker, a.place, b.place, places)
		}
	}
	if usde, _ := byTicker(gecko, "usde"); usde.title() != "USDe" {
		t.Errorf("a title says %q", usde.title())
	}
	of, err := parseCloses(fixture(t, closesOf), december(11))
	if err != nil || len(of.caps["btc"]) != 2 || of.caps["btc"][1].At != december(10) {
		t.Errorf("the closes before 11 December: %v, %v", of.caps["btc"], err)
	}
}

// FuzzTokens feeds the parsers of the lists and the closes bytes no API
// would send. What they read makes an order and its findings without a
// panic, each number one a title can hold.
func FuzzTokens(f *testing.F) {
	for _, address := range []string{geckoLargest, capLargest, closesOf} {
		f.Add(fixture(f, address))
	}
	f.Add([]byte(`[{"id":"../a","symbol":"a","market_cap":2,"market_cap_rank":1},{"symbol":"B_c","name":"b B","market_cap":1e14,"market_cap_rank":1}]`))
	f.Add([]byte(`{"data":[{"symbol":"A","cmc_rank":1,"quote":[{"symbol":"USD","market_cap":2}]}]}`))
	f.Add([]byte(`{"data":[{"asset":"a","time":"2026-12-10T00:00:00Z","CapMrktEstUSD":"2","PriceUSD":"NaN"},{"asset":"b","time":"2026-12-10T00:00:00Z","CapMrktEstUSD":"1e14"}]}`))
	f.Add([]byte(`{"market_caps":[[1797033600000,5],[1797120000000,null],[1e300,1],[1797120000000,6]]}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		lists := [][]token{{{ticker: "a", cap: 2, place: 1}, {ticker: "b", cap: 1, place: 2}}}
		if l, err := parseGeckoTokens(doc); err == nil {
			lists = append(lists, l)
		}
		if l, err := parseCapTokens(doc); err == nil {
			lists = append(lists, l)
		}
		of, _ := parseCloses(doc, december(12))
		past, pastErr := parseGeckoCaps(doc)
		for _, l := range lists {
			for _, k := range l {
				if !(k.cap > 0) || math.IsInf(k.cap, 0) || k.place < 1 || strings.ContainsAny(k.title(), " \n") || strings.Contains(k.id, ".") {
					t.Fatalf("read %+v", k)
				}
			}
			o := orderOf(l, of, december(12))
			if pastErr == nil {
				o.fill(0, past)
			}
			_ = o.swaps()
			if len(l) < 2 {
				continue
			}
			for _, s := range []swap{{other: 1}, {other: 1, edge: 10}, {other: -1, edge: 20, fell: true}} {
				s.before, s.settled = o.days-2, o.days-1
				by, _ := s.check(o, l)
				if it := s.item(o, by, of); it.Title == "" || strings.Contains(it.Text, "NaN") || strings.Contains(it.Text, "Inf") {
					t.Fatalf("item %+v", it)
				}
			}
		}
	})
}
