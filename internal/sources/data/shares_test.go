package data

import (
	"math"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// llamaCategories is DefiLlama's list of every protocol, recorded on 22
// December 2026 at 16:30 UTC and cut to the protocols of a few categories
// that held $20 million or more, with what each held on every chain where
// it was a million or more.
const llamaCategories = "testdata/llama-categories.json"

func recordedShares(t testing.TB, answers map[string][]byte) ([]store.Share, error) {
	t.Helper()
	list, err := testdata.ReadFile(llamaCategories)
	if err != nil {
		t.Fatal(err)
	}
	return llamaShares(func(address string) ([]byte, error) {
		if b, ok := answers[address]; ok {
			if b == nil {
				return nil, http.ErrServerClosed
			}
			return b, nil
		}
		switch address {
		case llamaTagged:
			return llamaTaggedCut(list)
		case llamaChainTokens, llamaStableHeld:
			return heldCut(fixture(t, address))
		}
		return fixture(t, address), nil
	})
}

// Ethereum's share of each part of the industry is what DefiLlama's
// answers add up to, each worked out beside this test with a script of a
// few lines from the same recordings, never with the code under test.
func TestTheSharesAreWhatTheChainsHold(t *testing.T) {
	t.Parallel()
	got, err := recordedShares(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	share := func(subject, page string, ethereum, layer2 float64, next string, nextShare float64) store.Share {
		return store.Share{Subject: subject, Ethereum: ethereum, Layer2: layer2, Next: next, NextShare: nextShare, By: "DefiLlama", Page: page}
	}
	want := []store.Share{
		share(store.ShareDeFi, llamaHeldPage, 54.6, 11.5, "Solana", 6.8),
		share(store.ShareStablecoins, llamaStablePage, 46.8, 4.2, "Tron", 32.5),
		share(store.ShareExchanges, llamaHeldPage, 33.7, 12, "BNB Chain", 19.4),
		share(store.ShareLending, llamaHeldPage, 55.6, 13.5, "Tron", 6.8),
		share(store.ShareStaking, llamaHeldPage, 76.2, 0, "Solana", 9.3),
		share(store.SharePredictions, llamaHeldPage, 0, 0, "Polygon", 100),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the shares are\n%+v\nwant\n%+v", got, want)
	}
}

// An answer that cannot be read leaves out the shares it gives, says why
// and keeps the rest. Without the list of chains the categories go too,
// since only it says which names are chains.
func TestAnAnswerNotReadLeavesItsSharesOut(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]int{llamaChainTokens: 1, llamaStableHeld: 5, llamaTagged: 2, llamaChains: 0} {
		got, err := recordedShares(t, map[string][]byte{address: nil})
		if err == nil || len(got) != want {
			t.Errorf("without %s it gave %d shares, want %d, and said %v", address, len(got), want, err)
		}
	}
	got, err := recordedShares(t, map[string][]byte{llamaTagged: []byte(`{"protocols":[{"name":"Uniswap V3","tags":["CLMM"]}]}`)})
	if err == nil || len(got) != 2 {
		t.Errorf("with a list kept by a build before the shares it gave %d shares, want 2, and said %v", len(got), err)
	}
}

// A subject the chains hold little of has no share: one protocol would
// be the whole of it.
func TestASubjectTooSmallHasNoShare(t *testing.T) {
	t.Parallel()
	on := []string{"Base", "Ethereum"}
	if _, ok := partOf(held{"Ethereum": 30e6, "Solana": 19e6}, on); ok {
		t.Error("a share was told of $49 million")
	}
	got, ok := partOf(held{"Ethereum": 30e6, "Base": 10e6, "Solana": 60e6}, on)
	if want := (store.Share{Ethereum: 30, Layer2: 10, Next: "Solana", NextShare: 60}); !ok || got != want {
		t.Errorf("the share is %+v, want %+v", got, want)
	}
}

// A Collect gives the shares with what it found, reads the two lists
// that count them about once a day, and says the day they were read when
// DefiLlama cannot be asked again. A failure of the shares fails neither
// the walk nor the source.
func TestACollectGivesTheShares(t *testing.T) {
	t.Parallel()
	a := serve(t)
	at := recordedAt
	r := a.reader(1)
	r.Now = func() time.Time { return at }
	asked := func() int {
		n := 0
		for _, u := range a.asked {
			if u == llamaChainTokens || u == llamaStableHeld {
				n++
			}
		}
		return n
	}
	res, err := read(t, r, llama.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Shares) < 2 || res.Shares[0].Subject != store.ShareDeFi || !res.Shares[0].At.Equal(recordedAt) || asked() != 2 {
		t.Fatalf("the first Collect asked %d times and gave %+v", asked(), res.Shares)
	}
	at = recordedAt.Add(6 * time.Hour)
	if res, err = read(t, r, llama.Address, res.Map, 0); err != nil {
		t.Fatal(err)
	}
	if asked() != 2 || !res.Shares[0].At.Equal(recordedAt) {
		t.Errorf("6 hours later the lists were asked %d times, the shares of %v", asked(), res.Shares[0].At)
	}
	kept := res.Map
	a.broken = map[string]int{llamaChainTokens: http.StatusBadGateway, llamaStableHeld: http.StatusBadGateway}
	at = recordedAt.Add(48 * time.Hour)
	if res, err = read(t, r, llama.Address, kept, 0); err != nil {
		t.Fatal(err)
	}
	if len(res.Shares) < 2 || !res.Shares[0].At.Equal(recordedAt) {
		t.Errorf("with the lists down the shares are %+v, want those of %v", res.Shares, recordedAt)
	}
	if res, err = read(t, r, llama.Address, nil, 0); err != nil {
		t.Fatalf("with no shares the source failed: %v", err)
	}
	last := res.Walk[len(res.Walk)-1]
	if last.Place != "shares/" || !strings.Contains(last.Failed, "502") {
		t.Errorf("the log is not told why there are no shares: %+v", last)
	}
}

// FuzzShares gives every answer the shares are worked out from bytes no
// API would send. What comes out is a share a person could read: each
// part from 0 to 100, no more than the whole together, on one line.
func FuzzShares(f *testing.F) {
	addresses := []string{llamaChainTokens, llamaStableHeld, llamaTagged, llamaChains}
	f.Add(0, []byte(`[{"name":"Ethereum","tvl":6e7},{"name":"A\nchain","tvl":1e308},{"name":"B","tvl":1e308}]`))
	// Found by the fuzzing of 22 December 2026: a sum near the largest
	// number there is, times 1,000 before it was divided, was a share
	// without end.
	f.Add(1, []byte(`[{"name":"B","tvl":1e307}]`))
	f.Add(1, []byte(`[{"name":"Tron","totalCirculatingUSD":{"peggedUSD":8e10,"peggedEUR":null}}]`))
	f.Add(2, []byte(`{"protocols":[{"name":"A","tags":["Prop AMM"],"category":"Lending","chainTvls":{"Ethereum":{"tvl":7e7},"Tron":{"tvl":-5},"borrowed":{"tvl":9e9},"Base":null}}]}`))
	f.Add(3, []byte(`{"chainCoingeckoIds":{"Base":{"parent":{"chain":"Ethereum"}}}}`))
	f.Fuzz(func(t *testing.T, which int, doc []byte) {
		address := addresses[uint(which)%uint(len(addresses))]
		cut := doc
		if k, ok := llama.kept[address]; ok {
			var err error
			if cut, err = k.cut(doc); err != nil {
				return
			}
		}
		got, _ := recordedShares(t, map[string][]byte{address: cut})
		for _, s := range got {
			for _, p := range []float64{s.Ethereum, s.Layer2, s.NextShare, s.Ethereum + s.Layer2 + s.NextShare} {
				if math.IsNaN(p) || p < 0 || p > 100.2 {
					t.Fatalf("a share of %v: %+v", p, s)
				}
			}
			if strings.ContainsAny(s.Next, "\n\r") {
				t.Fatalf("the next chain is on two lines: %+v", s)
			}
		}
	})
}
