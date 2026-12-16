package events

import (
	"context"
	"embed"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

//go:embed testdata
var testdata embed.FS

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// llama answers as DefiLlama's API did on 16 December 2026: its list of
// hacks from 1 December on, with a 304 when asked for the version the app
// has, and its index of chains, cut to which chain each runs on. A path
// in down answers 503.
type llama struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
	down  map[string]bool
}

const etag = `W/"6b2293ca-cd0d6"`

func serve(t testing.TB) *llama {
	t.Helper()
	l := &llama{down: map[string]bool{}}
	docs := map[string][]byte{"/hacks": fixture(t, "llama-hacks.json"), "/config": fixture(t, "llama-config.json")}
	l.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.asked = append(l.asked, "https://"+r.Header.Get("X-Asked-Host")+r.URL.RequestURI())
		down := l.down[r.URL.Path]
		l.mu.Unlock()
		doc, ok := docs[r.URL.Path]
		switch {
		case down:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		case !ok:
			w.WriteHeader(http.StatusNotFound)
			return
		case r.URL.Path == "/hacks":
			w.Header().Set("ETag", etag)
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		_, _ = w.Write(doc)
	}))
	t.Cleanup(l.Close)
	return l
}

// to sends every request to the server, saying which host it was for.
type to struct{ server *httptest.Server }

func (t to) RoundTrip(r *http.Request) (*http.Response, error) {
	u, _ := url.Parse(t.server.URL)
	r = r.Clone(r.Context())
	r.Header.Set("X-Asked-Host", r.URL.Host)
	r.URL.Host, r.Host = u.Host, u.Host
	return t.server.Client().Transport.RoundTrip(r)
}

// recordedAt is when the answers were recorded.
var recordedAt = time.Date(2026, 12, 16, 14, 0, 0, 0, time.UTC)

func (l *llama) readAt(src store.Source, since, now time.Time) (sources.Result, error) {
	c := sources.Client()
	c.Transport = to{l.Server}
	return Reader{Client: c, Now: func() time.Time { return now }}.Read(context.Background(), sources.Request{Source: src, Since: since})
}

func (l *llama) read(t *testing.T, src store.Source, since time.Time) sources.Result {
	t.Helper()
	res, err := l.readAt(src, since, recordedAt)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (l *llama) took() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.asked
	l.asked = nil
	return out
}

func hacks() store.Source { return store.Source{Kind: store.KindEvents, Address: Hacks} }

func titles(items []store.Item) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Title)
	}
	return out
}

// A brief whose window starts on 9 December gets the hacks DefiLlama
// dated from the 2nd on, since it lists a hack up to days late, on
// Ethereum and the chains on it: the newest first, each saying what was
// lost and where, linking to the page of what was hacked. Celo is a
// layer 2 of Ethereum since 2025. A hack on Solana, Kaspa or a chain of
// its own is no news here, and neither is
// PEAKDEFI's $33,820 on Ethereum, under the floor, nor Bebop's, which
// names no chain.
func TestTheHacksOnEthereumAreNews(t *testing.T) {
	l := serve(t)
	res := l.read(t, hacks(), time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC))
	want := []string{
		"PoolTogether V3 hacked: $157,000 lost on Ethereum",
		"Dory hacked: $2,314,164 lost on Arbitrum",
		"Hegic hacked: $1,880,000 lost on Arbitrum",
		"TokenWorks hacked on Ethereum",
		"Moola Market hacked on Celo",
		"ApeChain Bridge hacked: $9,870,000 lost on ApeChain and Ethereum",
	}
	if got := titles(res.Items); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := l.took(); !slices.Equal(got, []string{"https://api.llama.fi/config", "https://api.llama.fi/hacks"}) {
		t.Errorf("asked %q, want DefiLlama's chains and its hacks", got)
	}
	pt := res.Items[0]
	if pt.URL != "https://defillama.com/protocol/pooltogether-v3" || pt.Kind != "event" || !pt.At.Equal(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)) ||
		!strings.HasPrefix(pt.Text, "What failed: Access Control, Improper Access Control. What was hit: DeFi Protocol. On December 15, 2026, legacy PoolTogether v2 Pod contracts") {
		t.Errorf("PoolTogether's hack is %+v", pt)
	}
	if got := res.Items[1].URL; got != Hacks {
		t.Errorf("a hack DefiLlama has no page of links to %q, want its list of hacks", got)
	}
	if got := res.Items[2].URL; got != "https://defillama.com/protocol/hegic" {
		t.Errorf("a protocol DefiLlama numbers links to %q, want its page by its name", got)
	}
	if res.Items[1].ID == res.Items[2].ID {
		t.Errorf("two hacks of one day are one item: %q", res.Items[1].ID)
	}
}

// The window reaches 7 days back: from 15 December, the hacks from the
// 8th on, which on Ethereum is PoolTogether's alone. Without the lag,
// or with too short a one, a hack listed late would never be read.
func TestAHackListedLateIsRead(t *testing.T) {
	l := serve(t)
	if got := titles(l.read(t, hacks(), time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)).Items); len(got) != 1 || got[0] != "PoolTogether V3 hacked: $157,000 lost on Ethereum" {
		t.Errorf("got %q, want PoolTogether's alone", got)
	}
	got := titles(l.read(t, hacks(), time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)).Items)
	if !slices.Contains(got, "Dory hacked: $2,314,164 lost on Arbitrum") {
		t.Errorf("from the 13th, the hack of the 6th is not read: %q", got)
	}
}

// The chains on Ethereum are asked for once a week: the next read asks
// only for the hacks, and gets a 304 when nothing changed, which gives
// nothing. A week later it asks for the chains again, and the whole list
// of hacks, since a chain new to the list can bring a hack left out.
func TestTheChainsAreAskedForOnceAWeek(t *testing.T) {
	l := serve(t)
	src := hacks()
	since := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	src.Cursor = l.read(t, src, since).Cursor
	l.took()
	again, err := l.readAt(src, since, recordedAt.Add(Remap-time.Hour))
	if err != nil || !again.Unchanged || len(again.Items) != 0 {
		t.Fatalf("the second read gave %+v, %v, want nothing, unchanged", again, err)
	}
	if got := l.took(); !slices.Equal(got, []string{"https://api.llama.fi/hacks"}) {
		t.Errorf("the second read asked %q, want only the hacks", got)
	}
	src.Cursor = again.Cursor
	week, err := l.readAt(src, since, recordedAt.Add(Remap))
	if err != nil || week.Unchanged || len(week.Items) != 6 {
		t.Fatalf("a week later the read gave %d items, %v, unchanged %v, want the 6 again", len(week.Items), err, week.Unchanged)
	}
	if got := l.took(); !slices.Equal(got, []string{"https://api.llama.fi/config", "https://api.llama.fi/hacks"}) {
		t.Errorf("a week later the read asked %q, want the chains and the hacks", got)
	}
}

// With DefiLlama's index down, a read keeps the chains it learned before,
// and with none learned it fails, saying why, rather than take hacks of
// every chain or of none.
func TestNoChainsLearnedIsAFailure(t *testing.T) {
	l := serve(t)
	l.down["/config"] = true
	since := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	if _, err := l.readAt(hacks(), since, recordedAt); err == nil || !strings.Contains(err.Error(), "which chains run on Ethereum") {
		t.Errorf("with no chains learned the read gave %v, want it to fail", err)
	}
	src := hacks()
	src.Cursor = `{"chains":["Arbitrum","Ethereum"],"asked":"2026-12-01T00:00:00Z"}`
	res, err := l.readAt(src, since, recordedAt)
	if err != nil || len(res.Items) != 5 {
		t.Errorf("with the chains learned before the read gave %d items, %v, want the 5", len(res.Items), err)
	}
}

// Ethereum's layer 2s are on it, and so is a layer 3 on one of them, as
// DefiLlama names them in its hacks, while a chain of its own is not.
func TestTheChainsOnEthereum(t *testing.T) {
	chains, err := ParseChains(fixture(t, "llama-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	for name, on := range map[string]bool{"Ethereum": true, "Arbitrum": true, "Base": true, "Linea": true, "ApeChain": true, "Celo": true,
		"Solana": false, "Kaspa": false, "Dymension": false, "BSC": false, "Initia": false} {
		if slices.Contains(chains, name) != on {
			t.Errorf("%s on Ethereum: %v, want %v", name, !on, on)
		}
	}
}

func TestOnlyTheListsTheReaderKnows(t *testing.T) {
	_, err := Reader{Client: sources.Client()}.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindEvents, Address: "https://example.org/hacks"}})
	if err == nil {
		t.Error("a list the reader does not know was read")
	}
	for link, want := range map[string]string{
		"https://defillama.com/hacks":      Hacks,
		"https://www.defillama.com/hacks/": Hacks,
		"https://defillama.com":            "",
		"https://defillama.com/hacks?a=1":  "",
		"http://defillama.com/hacks":       "",
		"https://example.org/hacks":        "",
	} {
		if got, err := Recognise(link); got != want || err != nil {
			t.Errorf("Recognise(%q) = %q, %v, want %q", link, got, err, want)
		}
	}
}

func TestMoneyIsReadAsAPersonReadsIt(t *testing.T) {
	for x, want := range map[float64]string{0: "$0", 999: "$999", 1000: "$1,000", 157000: "$157,000", 37_000_000: "$37,000,000"} {
		if got := Money(x); got != want {
			t.Errorf("Money(%v) = %q, want %q", x, got, want)
		}
	}
}

// What DefiLlama answers is untrusted: whatever it says, a hack has a
// name and a day, links only to DefiLlama's own pages, and its item is
// held to the sizes of an item.
func FuzzParseHacks(f *testing.F) {
	f.Add(string(fixture(f, "llama-hacks.json")))
	f.Add(`[{"date":1797292800,"name":"A B","amount":-1,"chain":["x","x"],"defillamaId":"chain#../x"}]`)
	f.Add(`[{"date":99999999999999,"name":"a"},{"date":1797292800,"name":"été","defillamaId":"parent#../x"},{"date":1797292800,"name":"../x","defillamaId":"7"}]`)
	f.Fuzz(func(t *testing.T, doc string) {
		hacks, err := ParseHacks([]byte(doc))
		if err != nil {
			return
		}
		if len(hacks) > MaxHacks {
			t.Fatalf("%d hacks", len(hacks))
		}
		for _, h := range hacks {
			it := h.Item()
			if h.Name == "" || h.At.Year() < 2010 || h.At.Year() > 3000 || len(h.Chains) > maxChains {
				t.Fatalf("hack %+v", h)
			}
			if !strings.HasPrefix(it.URL, "https://defillama.com/") || strings.ContainsAny(it.URL[len("https://defillama.com/"):], "?#") || strings.Contains(it.URL, "..") {
				t.Fatalf("link %q", it.URL)
			}
			if len([]rune(it.Title)) > sources.MaxTitle || len([]rune(it.Text)) > sources.MaxText || strings.ContainsAny(it.Title+it.Text, "\n\r\x00") {
				t.Fatalf("item %+v", it)
			}
		}
	})
}

// DefiLlama's index is untrusted: whatever it says, the chains on
// Ethereum hold Ethereum, are held to MaxChains, and each is a name.
func FuzzParseChains(f *testing.F) {
	f.Add(string(fixture(f, "llama-config.json")))
	f.Add(`{"chainCoingeckoIds":{"A":{"parent":{"chain":"B"}},"B":{"parent":{"chain":"A"}},"C":{"parent":{"chain":"Ethereum"}}}}`)
	f.Add(`{"chainCoingeckoIds":{"":{"parent":{"chain":"Ethereum"}},"x\n":{"parent":null}}}`)
	f.Fuzz(func(t *testing.T, doc string) {
		chains, err := ParseChains([]byte(doc))
		if err != nil {
			return
		}
		if !slices.Contains(chains, "Ethereum") || len(chains) > MaxChains || !slices.IsSorted(chains) {
			t.Fatalf("chains %q", chains)
		}
		for _, c := range chains {
			if c == "" || len([]rune(c)) > 60 || strings.ContainsAny(c, "\n\r\x00") {
				t.Fatalf("chain %q", c)
			}
		}
	})
}
