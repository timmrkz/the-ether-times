package data

import (
	"context"
	"embed"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The answers of the three APIs, recorded from a cloud session on 12
// December 2026 and cut to their last 1100 days and the fields the reader
// reads, so the repository does not carry megabytes of them. Read from the
// test binary, not the disk.
//
//go:embed testdata
var testdata embed.FS

// recorded is the file of each series' recorded answer.
var recorded = map[string]string{
	"https://api.llama.fi/v2/historicalChainTvl/Ethereum":                             "llama-tvl.json",
	"https://stablecoins.llama.fi/stablecoincharts/Ethereum":                          "llama-stablecoins.json",
	"https://api.llama.fi/overview/dexs/ethereum?excludeTotalDataChartBreakdown=true": "llama-dexs.json",
	"https://api.llama.fi/overview/fees/ethereum?excludeTotalDataChartBreakdown=true": "llama-fees.json",
	"https://api.growthepie.com/v1/metrics/chains/ethereum/txcount.json":              "growthepie-txcount.json",
	"https://api.growthepie.com/v1/metrics/chains/ethereum/daa.json":                  "growthepie-daa.json",
	"https://api.ethbeat.org/v1/tvs?range=max":                                        "ethbeat-tvs.json",
	"https://api.ethbeat.org/v1/activity?range=max":                                   "ethbeat-activity.json",
}

func fixture(t testing.TB, address string) []byte {
	t.Helper()
	b, err := testdata.ReadFile("testdata/" + recorded[address])
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// apis answers every API the reader knows from the recorded answers, by
// the address it was asked, with an ETag, and 304 to a request that sends
// it back. asked counts the answers it sent whole.
type apis struct {
	*httptest.Server
	asked int
}

const etag = `"recorded"`

func serve(t testing.TB) *apis {
	t.Helper()
	a := &apis{}
	a.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		name, ok := recorded["https://"+r.Header.Get("X-Asked-Host")+r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		a.asked++
		w.Header().Set("ETag", etag)
		_, _ = w.Write(b)
	}))
	t.Cleanup(a.Close)
	return a
}

// to sends every request to the test's server, saying which host it was
// for, since the reader only asks the hosts it knows.
type to struct {
	server *httptest.Server
}

func (t to) RoundTrip(r *http.Request) (*http.Response, error) {
	u, _ := url.Parse(t.server.URL)
	r = r.Clone(r.Context())
	r.Header.Set("X-Asked-Host", r.URL.Host)
	r.URL.Host, r.Host = u.Host, u.Host
	return t.server.Client().Transport.RoundTrip(r)
}

func (a *apis) reader() Reader {
	c := sources.Client()
	c.Transport = to{a.Server}
	return Reader{Client: c, Now: func() time.Time { return recordedAt }}
}

// recordedAt is when the answers in testdata were recorded.
var recordedAt = time.Date(2026, 12, 12, 21, 0, 0, 0, time.UTC)

// The brief the recorded answers are read for: its window began at noon on
// 8 December 2026, so a finding about a day from 5 December on is its own.
var since = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func read(t *testing.T, a *apis, address, cursor string) (sources.Result, error) {
	t.Helper()
	src := store.Source{Kind: store.KindData, Address: address, Cursor: cursor}
	return a.reader().Read(context.Background(), sources.Request{Source: src, Since: since})
}

// Each recorded series gives the finding a person reading its dashboard
// on 8 December 2026 would see, or none, and every finding is an item a
// brief can hold: a line of title, its dashboard's page, a year of the
// series at most.
func TestEachSeriesGivesWhatStandsOutInItsWeek(t *testing.T) {
	want := map[string]string{
		"https://api.llama.fi/v2/historicalChainTvl/Ethereum":                             "DeFi TVL on Ethereum down 15 % in a week",
		"https://api.llama.fi/overview/dexs/ethereum?excludeTotalDataChartBreakdown=true": "Weekly DEX volume on Ethereum up 108 % in a week",
		"https://api.llama.fi/overview/fees/ethereum?excludeTotalDataChartBreakdown=true": "Weekly fees paid on Ethereum up 80 % in 30 days",
	}
	a := serve(t)
	for _, s := range known {
		t.Run(s.Name, func(t *testing.T) {
			res, err := read(t, a, s.Address, "")
			if err != nil {
				t.Fatal(err)
			}
			if res.Cursor == "" {
				t.Error("no cursor to ask again with")
			}
			var got string
			for _, it := range res.Items {
				got = it.Title
				if it.URL != s.Page || it.Kind != "finding" || it.Series == nil || len(it.Series.Values) > Kept || len(it.Series.Values) == 0 {
					t.Errorf("item %+v is no finding of %s", it, s.Name)
				}
				if strings.ContainsAny(it.Title+it.Text, "\n\t") || !strings.HasPrefix(it.Text, s.Name+" was ") {
					t.Errorf("text %q", it.Text)
				}
				if last := it.Series.Day(len(it.Series.Values) - 1); !last.Equal(it.At) {
					t.Errorf("series ends %s, finding is about %s", last, it.At)
				}
			}
			if len(res.Items) > 1 {
				t.Errorf("%d findings, want one at most", len(res.Items))
			}
			if got != want[s.Address] {
				t.Errorf("found %q, want %q", got, want[s.Address])
			}
		})
	}
}

// A series asked again with the cursor of its last answer, which the API
// says did not change, costs nothing and finds nothing again.
func TestASeriesThatDidNotChangeIsNotReadAgain(t *testing.T) {
	a := serve(t)
	address := known[0].Address
	first, err := read(t, a, address, "")
	if err != nil {
		t.Fatal(err)
	}
	again, err := read(t, a, address, first.Cursor)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Unchanged || len(again.Items) > 0 || again.Cursor != first.Cursor || a.asked != 1 {
		t.Errorf("asked again: %+v, %d answers sent whole", again, a.asked)
	}
}

// A source whose address is no series the reader knows is refused before
// anything is asked, so a source can never point the reader at a host of
// somebody else's choosing.
func TestAnAddressTheReaderDoesNotKnowIsNeverAsked(t *testing.T) {
	a := serve(t)
	for _, address := range []string{
		"https://api.llama.fi/v2/historicalChainTvl/Solana",
		"https://example.org/v2/historicalChainTvl/Ethereum",
		"http://api.llama.fi/v2/historicalChainTvl/Ethereum",
		"",
	} {
		if _, err := read(t, a, address, ""); err == nil {
			t.Errorf("%q was read", address)
		}
	}
	if a.asked != 0 {
		t.Errorf("%d asked", a.asked)
	}
}

// An answer that is no series fails the source with why, and keeps the
// cursor it had, so the next collection asks again.
func TestAnAnswerThatIsNoSeriesFailsTheSource(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"down for maintenance"}`))
	}))
	t.Cleanup(srv.Close)
	c := sources.Client()
	c.Transport = to{srv}
	src := store.Source{Kind: store.KindData, Address: known[0].Address, Cursor: "old"}
	res, err := Reader{Client: c}.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err == nil || !strings.Contains(err.Error(), known[0].Name) || res.Cursor != "old" {
		t.Errorf("got %+v, %v", res, err)
	}
}

// A value dated after today is a broken answer, which fails the source,
// rather than one that stretches the series to its day and silences it.
func TestAValueDatedAfterTodayFailsTheSource(t *testing.T) {
	a := serve(t)
	r := a.reader()
	r.Now = func() time.Time { return recordedAt.AddDate(0, 0, -3) }
	src := store.Source{Kind: store.KindData, Address: known[0].Address, Cursor: "old"}
	res, err := r.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err == nil || !strings.Contains(err.Error(), "after today") || res.Cursor != "old" || len(res.Items) != 0 {
		t.Errorf("a series read three days before its last value gave %+v, %v", res, err)
	}
}

// Every series the reader knows is a starting source once, named and with
// a page on the web over https.
func TestEverySeriesStartsOnceWithANameAndAPage(t *testing.T) {
	seen := map[string]bool{}
	for _, src := range Starting() {
		if seen[src.Address] || src.Kind != store.KindData {
			t.Errorf("%+v twice or of another kind", src)
		}
		seen[src.Address] = true
		u, err := url.Parse(Page(src.Address))
		if err != nil || u.Scheme != "https" || u.Host == "" {
			t.Errorf("%s has no page: %q", src.Address, Page(src.Address))
		}
		if Title(src.Address) == src.Address {
			t.Errorf("%s has no name", src.Address)
		}
		if _, ok := recorded[src.Address]; !ok {
			t.Errorf("%s has no recorded answer", src.Address)
		}
	}
	if Title("https://example.org/") != "https://example.org/" || Page("https://example.org/") != "" {
		t.Error("an address the reader does not know is named or paged")
	}
}

// Every parser reads what its API answers, and refuses what is no series
// at all with errNoSeries or a reason, never a panic.
func TestEveryParserReadsItsAnswerAndRefusesOthers(t *testing.T) {
	for _, s := range known {
		points, err := s.parse(fixture(t, s.Address))
		if err != nil || len(points) < 1000 {
			t.Errorf("%s: %d points, %v", s.Name, len(points), err)
		}
		for _, doc := range []string{`[]`, `{}`, `null`, `[1,2]`, `{"a":1} {"b":2}`} {
			if _, err := s.parse([]byte(doc)); err == nil {
				t.Errorf("%s read %s", s.Name, doc)
			}
		}
	}
	if _, err := parseLlamaTVL([]byte(`[]`)); !errors.Is(err, errNoSeries) {
		t.Errorf("empty answer: %v", err)
	}
}

// BenchmarkReadEverySeries times what a collection adds for the series,
// all of them read once from the recorded answers through a local
// server: the parsing and the rules, not the network.
func BenchmarkReadEverySeries(b *testing.B) {
	a := serve(b)
	r := a.reader()
	for b.Loop() {
		for _, s := range known {
			src := store.Source{Kind: store.KindData, Address: s.Address}
			if _, err := r.Read(context.Background(), sources.Request{Source: src, Since: since}); err != nil {
				b.Fatal(err)
			}
		}
	}
}
