package data

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// ofUSDC is a read's findings of USDC on an exchange and of ETH in
// bitcoin, with the visits that found them.
func ofUSDC() sources.Result {
	return sources.Result{
		Items: []store.Item{
			{Place: "peg/USDC-USD", URL: geckoPage("usd-coin")},
			{Place: "gap/ETH-USD", URL: "https://www.kraken.com/convert/eth/usd", Links: []string{geckoPage("usd-coin"), geckoPage("usd-coin") + "/btc"}},
		},
		Walk: []sources.Visit{{Place: "gap/ETH-USD"}, {Place: "peg/USDC-USD"}},
	}
}

// A link to CoinGecko has the address CoinGecko itself uses, usdc for
// the asset it calls usd-coin, also behind it, and a link elsewhere
// stays. Exchanges that tell of one asset at once ask for it once.
func TestALinkIsTheAddressCoinGeckoUses(t *testing.T) {
	a := serve(t)
	c := sources.Client()
	c.Transport = to{a.Server}
	r := Reader{Client: c, paced: &pacers{}}
	got := make([]sources.Result, 4)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() { got[i] = r.ownPages(context.Background(), ofUSDC()) })
	}
	wg.Wait()
	const usdc = "https://www.coingecko.com/en/coins/usdc"
	for _, res := range got {
		if it := res.Items[0]; it.URL != usdc {
			t.Errorf("USDC links %s", it.URL)
		}
		if it := res.Items[1]; it.URL != "https://www.kraken.com/convert/eth/usd" || !slices.Equal(it.Links, []string{usdc, usdc + "/btc"}) {
			t.Errorf("the gap links %s and %v", it.URL, it.Links)
		}
		if res.Walk[0].Unnamed != "" || res.Walk[1].Unnamed != "" {
			t.Errorf("the visits say %+v", res.Walk)
		}
	}
	if want := []string{geckoCoin("usd-coin")}; !slices.Equal(a.named, want) {
		t.Errorf("CoinGecko was asked %v", a.named)
	}
}

// When CoinGecko's limit is spent a link keeps the address of the
// asset's ID, its visit says why, and nothing more is asked until
// geckoRest has passed.
func TestCoinGeckoIsLeftAloneOnceItsLimitIsSpent(t *testing.T) {
	a := serve(t)
	a.broken = map[string]int{geckoCoin("usd-coin"): http.StatusTooManyRequests}
	c := sources.Client()
	c.Transport = to{a.Server}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	r := Reader{Client: c, Now: func() time.Time { return now }, paced: &pacers{}}
	for range 2 {
		res := r.ownPages(context.Background(), ofUSDC())
		if it := res.Items[0]; it.URL != "https://www.coingecko.com/en/coins/usd-coin" {
			t.Errorf("USDC links %s", it.URL)
		}
		if res.Walk[0].Unnamed == "" || res.Walk[1].Unnamed == "" {
			t.Errorf("the visits say nothing: %+v", res.Walk)
		}
	}
	if len(a.named) != 1 {
		t.Errorf("CoinGecko was asked %d times", len(a.named))
	}
	a.mu.Lock()
	a.broken = nil
	a.mu.Unlock()
	now = now.Add(geckoRest)
	if it := r.ownPages(context.Background(), ofUSDC()).Items[0]; it.URL != "https://www.coingecko.com/en/coins/usdc" {
		t.Errorf("a minute later USDC links %s", it.URL)
	}
}

// An asset CoinGecko does not know keeps the address of its ID, and is
// not asked for again.
func TestAnAssetCoinGeckoDoesNotKnowKeepsItsID(t *testing.T) {
	a := serve(t)
	a.broken = map[string]int{geckoCoin("usd-coin"): http.StatusNotFound}
	c := sources.Client()
	c.Transport = to{a.Server}
	r := Reader{Client: c, paced: &pacers{}}
	for range 2 {
		if it := r.ownPages(context.Background(), ofUSDC()).Items[0]; it.URL != "https://www.coingecko.com/en/coins/usd-coin" {
			t.Errorf("USDC links %s", it.URL)
		}
	}
	if len(a.named) != 1 {
		t.Errorf("CoinGecko was asked %d times", len(a.named))
	}
}

// What CoinGecko says of an asset is read for one word that can stand in
// an address, and only from an answer about that asset.
func FuzzGeckoWord(f *testing.F) {
	f.Add(fixture(f, geckoCoin("usd-coin")))
	f.Add([]byte(`{"id":"usd-coin","web_slug":"../../evil"}`))
	f.Add([]byte(`{"id":"tether","web_slug":"tether"}`))
	f.Add([]byte(`{"id":"usd-coin"}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		if w, err := parseGeckoWord(doc, "usd-coin"); err == nil && !gecko.MatchString(w) {
			t.Fatalf("read the word %q", w)
		}
	})
}
