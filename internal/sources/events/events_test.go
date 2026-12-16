package events

import (
	"context"
	"embed"
	"net/http"
	"net/http/httptest"
	"net/url"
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

// llama answers as DefiLlama's API did on 16 December 2026, with its list
// of hacks from 1 December on, and with a 304 when asked for the version
// the app has.
type llama struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
}

const etag = `W/"6b2293ca-cd0d6"`

func serve(t testing.TB) *llama {
	t.Helper()
	l := &llama{}
	doc := fixture(t, "llama-hacks.json")
	l.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.asked = append(l.asked, "https://"+r.Header.Get("X-Asked-Host")+r.URL.RequestURI())
		l.mu.Unlock()
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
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

func (l *llama) read(t *testing.T, src store.Source, since time.Time) sources.Result {
	t.Helper()
	c := sources.Client()
	c.Transport = to{l.Server}
	res, err := Reader{Client: c}.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func titles(items []store.Item) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Title)
	}
	return out
}

// A brief whose window starts on 15 December gets the hacks DefiLlama
// dated from the 8th on, since it lists a hack up to days late: the
// newest first, each saying what was lost and where, linking to the page
// of what was hacked. Those of a few thousand dollars, NiftyConnect's
// $12,900 and Choice Exchange's $36,800, are no news, and MSTFinance's of
// the 7th is too old.
func TestTheHacksOfTheWindowAreNews(t *testing.T) {
	l := serve(t)
	res := l.read(t, store.Source{Kind: store.KindEvents, Address: Hacks}, time.Date(2026, 12, 15, 13, 0, 0, 0, time.UTC))
	want := []string{
		"PoolTogether V3 hacked: $157,000 lost on Ethereum",
		"Dymension hacked: $379,000 lost on Dymension",
		"Omnipair hacked: $165,000 lost on Solana",
		"Lavarage hacked: $262,000 lost on Solana",
		"Bitpanda hacked: $37,000,000 lost on Kaspa",
		"Hylo Protocol hacked: $5,190,000 lost on Solana",
		"Skate AMM hacked on Skate",
	}
	if got := titles(res.Items); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(l.asked) != 1 || l.asked[0] != "https://api.llama.fi/hacks" {
		t.Errorf("asked %q, want only DefiLlama's list of hacks", l.asked)
	}
	pt := res.Items[0]
	if pt.URL != "https://defillama.com/protocol/pooltogether-v3" || pt.Kind != "event" || !pt.At.Equal(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)) ||
		!strings.HasPrefix(pt.Text, "What failed: Access Control, Improper Access Control. What was hit: DeFi Protocol. On December 15, 2026, legacy PoolTogether v2 Pod contracts") {
		t.Errorf("PoolTogether's hack is %+v", pt)
	}
	if got := res.Items[1].URL; got != "https://defillama.com/chain/dymension" {
		t.Errorf("a chain hacked links to %q, want its chain's page", got)
	}
	if res.Items[1].ID == res.Items[2].ID {
		t.Errorf("two hacks of one day are one item: %q", res.Items[1].ID)
	}
	if got := res.Items[4].URL; got != Hacks {
		t.Errorf("a hack DefiLlama has no page of links to %q, want its list of hacks", got)
	}
	if got := res.Items[5].URL; got != "https://defillama.com/protocol/hylo-protocol" {
		t.Errorf("a protocol DefiLlama numbers links to %q, want its page by its name", got)
	}
	if res.Cursor == "" {
		t.Error("no cursor, so the next read asks for the whole list again")
	}
}

// A hack whose loss is not known yet is read, since it may be the
// largest, while those under the floor are not, here from the 2nd on.
func TestAHackOfAnUnknownLossIsNews(t *testing.T) {
	l := serve(t)
	res := l.read(t, store.Source{Kind: store.KindEvents, Address: Hacks}, time.Date(2026, 12, 9, 13, 0, 0, 0, time.UTC))
	got := strings.Join(titles(res.Items), "\n")
	for _, want := range []string{"Skate AMM hacked on Skate", "Hylo Protocol hacked: $5,190,000 lost on Solana", "IOTA EVM hacked on IOTA EVM"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	for _, small := range []string{"DorkFi", "Astroport"} {
		if strings.Contains(got, small) {
			t.Errorf("a hack under %s is news:\n%s", Money(Floor), got)
		}
	}
}

// A list that did not change since the last read costs nothing and gives
// nothing, and the next read still asks only for something newer.
func TestAnUnchangedListGivesNothing(t *testing.T) {
	l := serve(t)
	src := store.Source{Kind: store.KindEvents, Address: Hacks}
	since := time.Date(2026, 12, 15, 13, 0, 0, 0, time.UTC)
	src.Cursor = l.read(t, src, since).Cursor
	again := l.read(t, src, since)
	if !again.Unchanged || len(again.Items) != 0 || again.Cursor != src.Cursor {
		t.Errorf("the second read gave %+v, want nothing, unchanged, with its cursor", again)
	}
}

// Only the lists the reader knows are read, and only their pages are
// known as one when Tim types or pastes them.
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
