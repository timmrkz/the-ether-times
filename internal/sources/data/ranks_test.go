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
// 2026, one number a day, 0 for none, and the prices of six of them.
type ranksYear struct {
	First  string               `json:"first"`
	Names  map[string]string    `json:"names"`
	Caps   map[string][]float64 `json:"caps"`
	Prices map[string][]float64 `json:"prices"`
}

// markets answers as CoinGecko, CoinMarketCap and Coin Metrics do, at noon
// of the day now, from the record: both lists hold what the tokens closed
// at the day before. gecko and capped change what each has of a token, and
// down are the hosts that answer nothing.
type markets struct {
	t             testing.TB
	rec           ranksYear
	first, now    time.Time
	gecko, capped func(ticker string, x float64) float64
	down          []string
	asked         []string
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
	for ticker, caps := range m.rec.Caps {
		if x := changed(ticker, caps[yesterday]*1e6); x > 0 {
			out = append(out, listedAs{ticker, x})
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
	m.asked = append(m.asked, host)
	if slices.Contains(m.down, host) {
		return http.StatusServiceUnavailable, "", true
	}
	var rows []string
	switch host {
	case "api.coingecko.com":
		for i, l := range m.list(m.gecko) {
			rows = append(rows, fmt.Sprintf(`{"symbol":%q,"name":%q,"market_cap":%.0f,"market_cap_rank":%d}`, l.ticker, m.rec.Names[l.ticker], l.cap, i+1))
		}
		return 0, "[" + strings.Join(rows, ",") + "]", true
	case "pro-api.coinmarketcap.com":
		for i, l := range m.list(m.capped) {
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
				if at.Before(from) || at.After(m.now) || x == 0 {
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
		"30 Aug: ZEC enters CoinGecko's top 10 tokens by market cap, DOGE falls out",
		"8 Sep: ZEC passes HYPE to become the 9th largest token by market cap",
		"17 Sep: USDe enters CoinGecko's top 20 tokens by market cap, BCH falls out",
		"19 Sep: UNI enters CoinGecko's top 20 tokens by market cap",
		"28 Sep: NEAR enters CoinGecko's top 20 tokens by market cap, UNI falls out",
		"5 Dec: USDT passes ETH to become the 2nd largest token by market cap",
		"5 Dec: USDC passes BNB to become the 4th largest token by market cap",
	}
	if !slices.Equal(got, want) {
		t.Errorf("told\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if checked != 6 {
		t.Errorf("CoinMarketCap was asked on %d days, want the 6 with a swap", checked)
	}
}

// One token that falls out is one story, however many came past it.
func TestATokenThatFallsOutIsToldOnce(t *testing.T) {
	t.Parallel()
	res := newMarkets(t, noon(time.January, 13)).collect(serve(t), map[string]bool{})
	if want := []string{"HYPE falls out of CoinGecko's top 20 tokens by market cap, USDe takes its place"}; !slices.Equal(titles(res.Items), want) {
		t.Errorf("told %q, want %q", titles(res.Items), want)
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
		"CoinMarketCap has them the other way round": {func(m *markets) { m.capped = times("bnb", 1.24) }, "CoinMarketCap has USDC not past BNB"},
		"CoinMarketCap counts one far otherwise":     {func(m *markets) { m.capped = times("usdc", 1.5) }, "CoinMarketCap counts USDC or BNB otherwise"},
		"CoinMarketCap does not list one":            {func(m *markets) { m.capped = times("bnb", 0) }, "CoinMarketCap does not list both USDC and BNB"},
		"CoinGecko has them the other way round":     {func(m *markets) { m.gecko = times("bnb", 1.23) }, "CoinGecko has USDC no longer past BNB"},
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
	for _, down := range []string{"api.coingecko.com", "community-api.coinmetrics.io", "pro-api.coinmarketcap.com"} {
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
		b := fixture(f, address)
		f.Add(b[:min(len(b), 4096)])
	}
	f.Add([]byte(`[{"symbol":"a","market_cap":2,"market_cap_rank":1},{"symbol":"B","name":"b B","market_cap":1e14,"market_cap_rank":1}]`))
	f.Add([]byte(`{"data":[{"symbol":"A","cmc_rank":1,"quote":[{"symbol":"USD","market_cap":2}]}]}`))
	f.Add([]byte(`{"data":[{"asset":"a","time":"2026-12-10T00:00:00Z","CapMrktEstUSD":"2","PriceUSD":"NaN"},{"asset":"b","time":"2026-12-10T00:00:00Z","CapMrktEstUSD":"1e14"}]}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		lists := [][]token{{{ticker: "a", cap: 2, place: 1}, {ticker: "b", cap: 1, place: 2}}}
		if l, err := parseGeckoTokens(doc); err == nil {
			lists = append(lists, l)
		}
		if l, err := parseCapTokens(doc); err == nil {
			lists = append(lists, l)
		}
		of, _ := parseCloses(doc, december(12))
		for _, l := range lists {
			for _, k := range l {
				if !(k.cap > 0) || math.IsInf(k.cap, 0) || k.place < 1 || strings.ContainsAny(k.title(), " \n") {
					t.Fatalf("read %+v", k)
				}
			}
			o := orderOf(l, of, december(12))
			_ = o.swaps()
			if len(l) > 1 {
				s := swap{mover: 0, passed: 1, before: o.days - 2, settled: o.days - 1}
				_ = s.doubted(o, l)
				if it := s.item(o, l, of); it.Title == "" || strings.Contains(it.Text, "NaN") || strings.Contains(it.Text, "Inf") {
					t.Fatalf("item %+v", it)
				}
			}
		}
	})
}
