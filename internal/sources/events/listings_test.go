package events

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

func listingsSource() store.Source { return store.Source{Kind: store.KindEvents, Address: Listings} }

// listedAt is when the protocols were recorded, 21 December 2026.
var listedAt = time.Date(2026, 12, 21, 10, 31, 0, 0, time.UTC)

// A brief whose window starts on 20 December gets the protocols DefiLlama
// listed from the 13th on that hold $10 million or more on Ethereum and
// the chains on it, the newest first: Native's bridge, most of it on
// Morph, and Obex, all on Ethereum. Gum's bridge holds about $1 million
// there, Allez Labs is on Solana, Brasil Bitcoin is an exchange, Looputo
// was listed on the 8th and Aave V3 in 2022, so none of them is news.
func TestAProtocolListedWithRealMoneyIsNews(t *testing.T) {
	l := serve(t)
	res, err := l.readAt(listingsSource(), time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC), listedAt)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Native Core Bridge listed on DefiLlama with $12.5 million on Morph and Ethereum",
		"Obex listed on DefiLlama with $229 million on Ethereum",
	}
	if got := titles(res.Items); !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := l.took(); !slices.Equal(got, []string{"https://api.llama.fi/config", "https://api.llama.fi/protocols"}) {
		t.Errorf("asked %q, want DefiLlama's chains and its protocols", got)
	}
	obex := res.Items[1]
	if obex.URL != "https://defillama.com/protocol/obex" || obex.Kind != "event" || !obex.At.Equal(time.Unix(1797477154, 0)) ||
		obex.Text != "Listed on DefiLlama on 17 December 2026. What it is: Onchain Capital Allocator. Obex has a $2.5B mandate to incubate institutional grade stablecoin projects that bring innovative and diversified yield to the Sky Ecosystem." {
		t.Errorf("Obex is %+v", obex)
	}
	if want := []store.Given{
		{Of: "Obex", What: "value locked", Is: "$229 million", To: obex.At},
		{Of: "Obex", What: "what it is", Is: "Onchain Capital Allocator", To: obex.At},
		{Of: "Obex", What: "runs on", Is: "Ethereum", To: obex.At},
	}; !slices.Equal(obex.Given, want) {
		t.Errorf("Obex is given %+v, want %+v", obex.Given, want)
	}
	if got := res.Items[0].Text; !strings.Contains(got, "What it is: Bridge. Its site: https://native.org/ ") {
		t.Errorf("Native's text %q, want its kind and its site", got)
	}
	if res.Items[0].ID == obex.ID || obex.ID != sources.ItemID("listed", "obex") {
		t.Errorf("the listings' IDs are %q and %q", res.Items[0].ID, obex.ID)
	}
}

// The list of every protocol is read once a day, not at every
// collection, as Tim asked on 21 December 2026 of large reads: a read
// within Relist of the last asks nothing. The next sends the version it
// has, and an unchanged list, a 304, gives nothing.
func TestTheListOfProtocolsIsReadOnceADay(t *testing.T) {
	l := serve(t)
	src := listingsSource()
	since := time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC)
	first, err := l.readAt(src, since, listedAt)
	if err != nil {
		t.Fatal(err)
	}
	l.took()
	src.Cursor = first.Cursor
	soon, err := l.readAt(src, since, listedAt.Add(Relist-time.Minute))
	if err != nil || !soon.Unchanged || len(soon.Items) != 0 {
		t.Fatalf("a read within a day gave %+v, %v, want nothing, unchanged", soon, err)
	}
	if got := l.took(); len(got) != 0 {
		t.Errorf("a read within a day asked %q, want nothing", got)
	}
	src.Cursor = soon.Cursor
	again, err := l.readAt(src, since, listedAt.Add(Relist))
	if err != nil || !again.Unchanged || len(again.Items) != 0 {
		t.Fatalf("the read a day later gave %+v, %v, want nothing, unchanged", again, err)
	}
	if got := l.took(); !slices.Equal(got, []string{"https://api.llama.fi/protocols"}) {
		t.Errorf("the read a day later asked %q, want only the protocols", got)
	}
}

// An exchange's own wallets are no protocol on chain, and what a
// protocol lent, borrowed or staked is no money locked there, so neither
// makes a listing news.
func TestAnExchangeOrMoneyLentIsNoListing(t *testing.T) {
	doc := []byte(`[{"name":"Big Exchange","slug":"big-exchange","category":"CEX","listedAt":1797477154,"chainTvls":{"Ethereum":5e7}},
		{"name":"Lender","slug":"lender","category":"Lending","listedAt":1797477154,"chainTvls":{"Ethereum":1e6,"Ethereum-borrowed":5e7,"borrowed":5e7,"staking":5e7}},
		{"name":"Vault","slug":"vault","category":"Yield","listedAt":1797477154,"chainTvls":{"Ethereum":2e7}}]`)
	items, err := listedItems(doc, []string{"Ethereum"}, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(items); !slices.Equal(got, []string{"Vault listed on DefiLlama with $20 million on Ethereum"}) {
		t.Errorf("got %q, want the vault alone", got)
	}
}

// What a protocol lent, borrowed or staked, and its own token, is no
// money locked on a chain, so only the plain chains count.
func TestOnlyWhatIsLockedOnAChainCounts(t *testing.T) {
	got, err := ParseListings([]byte(`[{"name":"A","slug":"a","listedAt":1797477154,"chainTvls":{"Ethereum":5e6,"Ethereum-borrowed":9e6,"staking":9e6,"OwnTokens":9e6,"Base":"x","Arbitrum":null}}]`))
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if on := got[0].On([]string{"Ethereum", "Base", "Arbitrum"}); on != 5e6 {
		t.Errorf("on Ethereum's chains %v, want 5 million", on)
	}
}

func FuzzParseListings(f *testing.F) {
	f.Add(string(fixture(f, "llama-protocols.json")))
	f.Add(`[{"name":"A B","slug":"../x","listedAt":1797477154,"chainTvls":{"Ethereum":2e7}},{"name":"x","slug":"x","listedAt":99999999999999}]`)
	f.Add(`[{"name":"été","slug":"x","listedAt":1797477154,"url":"javascript:alert(1)","chainTvls":{"Ethereum":1e20,"Base":-1,"Linea":2e7}}]`)
	chains := []string{"Ethereum", "Base", "Linea"}
	f.Fuzz(func(t *testing.T, doc string) {
		listings, err := ParseListings([]byte(doc))
		if err != nil {
			return
		}
		if len(listings) > MaxProtocols {
			t.Fatalf("%d listings", len(listings))
		}
		for _, l := range listings {
			if l.On(chains) < Locked {
				continue
			}
			it := l.Item(chains)
			if l.Name == "" || !isSlug(l.Slug) || !l.At.IsZero() && l.At.Year() < 2010 || l.At.Year() > 3000 || len(l.Locked) > maxLocked {
				t.Fatalf("listing %+v", l)
			}
			if !strings.HasPrefix(it.URL, "https://defillama.com/protocol/") || strings.ContainsAny(it.URL[len("https://defillama.com/protocol/"):], "/?#") || strings.Contains(it.URL, "..") {
				t.Fatalf("link %q", it.URL)
			}
			if l.Site != "" && !strings.HasPrefix(l.Site, "https://") {
				t.Fatalf("site %q", l.Site)
			}
			if len([]rune(it.Title)) > sources.MaxTitle || len([]rune(it.Text)) > sources.MaxText || strings.ContainsAny(it.Title+it.Text, "\n\r\x00") {
				t.Fatalf("item %+v", it)
			}
		}
	})
}
