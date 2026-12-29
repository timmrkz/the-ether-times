package data

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The prop AMMs on Ethereum are a list of their own, by DefiLlama's tag
// for them, as Tim asked on 12 December 2026, and so is every kind of DEX
// with enough of them: the DEXs of a kind by their volume, and the kinds
// by the volume of their DEXs, with nothing on them that is no DEX.
func TestTheDEXsOfAKindAreAListOfTheirOwn(t *testing.T) {
	boards, err := llamaDexKinds(fixture(t, llamaDexsOverview), fixture(t, llamaTagged))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]board{}
	for _, b := range boards {
		by[b.Key] = b
	}
	prop, ok := by["llama-dexs:Prop AMM"]
	if !ok || prop.Name != "Prop AMM volume on Ethereum" {
		t.Fatalf("boards %v, want one of the prop AMMs", slices.Collect(func(yield func(string) bool) {
			for _, b := range boards {
				yield(b.Key)
			}
		}))
	}
	var names []string
	week := 0.0
	for _, r := range prop.Rows {
		names = append(names, r.Name)
		week += r.Week
	}
	slices.Sort(names)
	want := []string{"FermiSwap", "Goliath AMM", "Kaliber", "Kipseli", "Metric V1", "Stelaxis", "TaurusFi", "Tempest", "bopAMM"}
	if !slices.Equal(names, want) {
		t.Errorf("the prop AMMs are %q, want %q", names, want)
	}
	titles := ""
	for _, f := range prop.Leaders("https://defillama.com", recordedAt) {
		titles += f.item.Title + "\n"
		// The DEX's own page counts every chain it runs on, the list's
		// page its volume on Ethereum, the number the finding tells.
		if f.item.URL != llamaDexsPage {
			t.Errorf("%q links to %s, want the list of DEX volume on Ethereum", f.item.Title, f.item.URL)
		}
	}
	// A list of fewer than 20 says how many its top holds.
	if strings.Contains(titles, "top 20") {
		t.Errorf("a list of %d says top 20:\n%s", len(prop.Rows), titles)
	}
	if !strings.Contains(titles, "Metric V1 passes FermiSwap to lead Prop AMM volume on Ethereum") {
		t.Errorf("the prop AMMs tell\n%s", titles)
	}

	kinds, ok := by["llama-dexs-kinds"]
	if !ok {
		t.Fatal("no board of the kinds of DEX")
	}
	var sum *row
	for i, r := range kinds.Rows {
		if r.Name == "Prop AMM" {
			sum = &kinds.Rows[i]
		}
		if r.Name == "Private Credit" || r.Name == "Stocks & ETFs" {
			t.Errorf("%q, the tag of no DEX, is a kind of DEX", r.Name)
		}
	}
	if sum == nil || sum.Week != week {
		t.Errorf("the prop AMMs together: %+v, want their week of %v", sum, week)
	}
	// A kind's volume is a sum no page shows, so its finding says so.
	told := kinds.Leaders("https://defillama.com", recordedAt)
	if len(told) == 0 {
		t.Fatal("the kinds of DEX tell nothing to check")
	}
	for _, f := range told {
		if !strings.Contains(f.item.Text, " A kind's volume is the app's own sum of the DEXs DefiLlama tags that way, a total its page does not show.") {
			t.Errorf("%q does not say its total is the app's: %s", f.item.Title, f.item.Text)
		}
	}
}

// A map of DefiLlama has a place for the list of every kind of DEX with
// enough of them, the prop AMMs among them, and one for the kinds.
func TestTheMapHasAPlaceForTheProps(t *testing.T) {
	a := serve(t)
	res, err := read(t, a.reader(1), llama.Address, nil, 30)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, p := range res.Map.Places {
		switch p.Kind {
		case "dexs-kind":
			kinds = append(kinds, p.Subject+": "+p.Name)
		case "dexs-kinds":
			kinds = append(kinds, p.Name)
		}
	}
	want := []string{"AMM: AMM volume on Ethereum", "CLMM: CLMM volume on Ethereum", "DEX volume on Ethereum by kind of DEX", "Prop AMM: Prop AMM volume on Ethereum"}
	slices.Sort(kinds)
	if !slices.Equal(kinds, want) {
		t.Errorf("places %q, want %q", kinds, want)
	}
}

// A map an earlier build made, without the lists of the kinds of DEX, is
// read again at the next Collect, not 20 briefs later, so the prop AMMs
// are walked from the first Collect after the update.
func TestAMapOfAnEarlierBuildIsReadAgain(t *testing.T) {
	a := serve(t)
	res, err := read(t, a.reader(1), llama.Address, nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	old := *res.Map
	old.Version = 0
	old.Places = slices.DeleteFunc(slices.Clone(old.Places), func(p store.Place) bool {
		return p.Kind == "dexs-kinds" || p.Kind == "dexs-kind"
	})
	res, err = read(t, a.reader(2), llama.Address, &old, 4)
	if err != nil {
		t.Fatal(err)
	}
	if res.Map.Mapped != 4 || !slices.ContainsFunc(res.Map.Places, func(p store.Place) bool { return p.Subject == "Prop AMM" }) {
		t.Errorf("the old map was not read again: mapped at %d", res.Map.Mapped)
	}
	// Once it has them, it waits for remap briefs again.
	again, err := read(t, a.reader(3), llama.Address, res.Map, 5)
	if err != nil {
		t.Fatal(err)
	}
	if again.Map.Mapped != 4 {
		t.Errorf("the map was read again at %d", again.Map.Mapped)
	}
}

// The prop AMMs and the options venues are read on every Collect,
// beside the places the walk draws, as Tim chose and asked on 17
// December 2026, and the rest of the map is still walked by chance.
func TestEveryWalkReadsTheProps(t *testing.T) {
	a := serve(t)
	res, err := read(t, a.reader(1), llama.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	m := res.Map
	for briefs := 1; briefs <= 5; briefs++ {
		res, err := read(t, a.reader(uint64(briefs)+10), llama.Address, m, briefs)
		if err != nil {
			t.Fatal(err)
		}
		walked := map[string]bool{}
		for _, v := range res.Walk {
			walked[v.Place] = true
			if v.Failed != "" {
				t.Errorf("brief %d: %s failed: %s", briefs, v.Place, v.Failed)
			}
		}
		if !walked["dexs-kind/Prop AMM"] || !walked["dexs-kinds/"] || !walked["options-list/"] || len(walked) < 3+walkSize {
			t.Errorf("brief %d walked %v, want the prop AMMs, the options venues and %d more", briefs, walked, walkSize)
		}
		m = res.Map
	}
	for _, f := range llama.followed {
		if !slices.ContainsFunc(m.Places, func(p store.Place) bool { return p.Key() == f }) {
			t.Errorf("%s, followed, is no place on the map", f)
		}
	}
}

// DefiLlama's list of every protocol is read about once a day, however
// many times Tim collects, as he asked on 17 December 2026: the map keeps
// what the reader reads of it, the tagged protocols, and later Collects
// read the prop AMMs from there. A day later it is read again, and when
// it cannot be, the one kept serves.
func TestTheTaggedListIsReadAboutOnceADay(t *testing.T) {
	a := serve(t)
	at := recordedAt
	r := a.reader(1)
	r.Now = func() time.Time { return at }
	asked := func() int {
		n := 0
		for _, u := range a.asked {
			if u == llamaTagged {
				n++
			}
		}
		return n
	}
	res, err := read(t, r, llama.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	kept, ok := res.Map.Kept[llamaTagged]
	// The recorded list is cut already: what is kept of it is as small.
	if asked() != 1 || !ok || !kept.At.Equal(at) || len(kept.Body) > 200<<10 {
		t.Fatalf("the first Collect asked %d times and kept %v, %d bytes", asked(), kept.At, len(kept.Body))
	}
	m := res.Map
	for i, later := range []time.Duration{time.Hour, 6 * time.Hour, 19 * time.Hour} {
		at = recordedAt.Add(later)
		res, err := read(t, r, llama.Address, m, i+1)
		if err != nil {
			t.Fatal(err)
		}
		if asked() != 1 {
			t.Errorf("%v later the list was asked again", later)
		}
		for _, v := range res.Walk {
			if v.Place == "dexs-kind/Prop AMM" && v.Failed != "" {
				t.Errorf("%v later the prop AMMs failed: %s", later, v.Failed)
			}
		}
		m = res.Map
	}
	at = recordedAt.Add(21 * time.Hour)
	res, err = read(t, r, llama.Address, m, 4)
	if err != nil {
		t.Fatal(err)
	}
	if asked() != 2 || !res.Map.Kept[llamaTagged].At.Equal(at) {
		t.Errorf("21 hours later the list was asked %d times, kept at %v", asked(), res.Map.Kept[llamaTagged].At)
	}
	a.broken = map[string]int{llamaTagged: http.StatusBadGateway}
	at = recordedAt.Add(48 * time.Hour)
	res, err = read(t, r, llama.Address, res.Map, 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range res.Walk {
		if v.Place == "dexs-kind/Prop AMM" && v.Failed != "" {
			t.Errorf("with the list down, the prop AMMs failed: %s", v.Failed)
		}
	}
	if !res.Map.Kept[llamaTagged].At.Equal(recordedAt.Add(21 * time.Hour)) {
		t.Errorf("a list that failed replaced the one kept: %v", res.Map.Kept[llamaTagged].At)
	}
}

// When DefiLlama's list of every protocol cannot be read, its map is
// still made from the overviews, every DEX and fee a place, only without
// the lists of the kinds of DEX, and it waits remap briefs as any map.
func TestAMapIsMadeWithoutTheTaggedList(t *testing.T) {
	a := serve(t)
	a.broken = map[string]int{llamaTagged: http.StatusBadGateway}
	res, err := read(t, a.reader(1), llama.Address, nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, p := range res.Map.Places {
		kinds[p.Kind]++
	}
	if res.Map.Mapped != 3 || res.Map.Unmapped != "" || kinds["protocol-volume"] < 50 || kinds["protocol-fees"] < 300 || kinds["dexs-kind"] != 0 {
		t.Errorf("with the tagged list down, the map is mapped %d, %q, %v", res.Map.Mapped, res.Map.Unmapped, kinds)
	}
}

// DefiLlama's list of every protocol, the one answer that carries its
// tags, is about 7 MB, more than a source may answer, and a visit of the
// prop AMMs still reads it.
func TestTheTaggedListIsReadThoughItIsLarge(t *testing.T) {
	var big bytes.Buffer
	big.WriteString(`{"protocols":[`)
	for big.Len() <= sources.MaxAnswer {
		big.WriteString(`{"name":"A protocol of no tag","category":"Lending","chains":["Ethereum","Arbitrum","Base"],"tvl":1000000,"tvlPrevDay":1000000,"tvlPrevWeek":1000000},`)
	}
	tagged := fixture(t, llamaTagged)
	big.Write(tagged[len(`{"protocols":[`):])
	overview := fixture(t, llamaDexsOverview)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch "https://" + r.Header.Get("X-Asked-Host") + r.URL.RequestURI() {
		case llamaDexsOverview:
			_, _ = w.Write(overview)
		case llamaTagged:
			_, _ = w.Write(big.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	c := sources.Client()
	c.Transport = to{server}
	r := Reader{Client: c, Now: func() time.Time { return recordedAt }, Rand: rand.New(rand.NewPCG(1, 1)), Wait: noWait}
	m := &store.Map{Mapped: 0, Version: llama.version, Places: []store.Place{{Kind: "dexs-kind", Subject: "Prop AMM", Name: "Prop AMM volume on Ethereum", Core: true}}}
	src := store.Source{Kind: store.KindData, Address: llama.Address}
	res, err := r.Read(context.Background(), sources.Request{Source: src, Since: since, Map: m, Briefs: 1})
	if err != nil {
		t.Fatal(err)
	}
	if p := res.Map.Places[0]; !p.Visited || p.Failed != "" {
		t.Errorf("the prop AMMs read from an answer of %d bytes: %+v", big.Len(), p)
	}
	if len(res.Items) == 0 || !strings.Contains(res.Items[0].Title, "Prop AMM volume on Ethereum") {
		t.Errorf("the prop AMMs told %+v", res.Items)
	}
	// The map keeps the tagged protocols alone, not the whole answer.
	if n := len(res.Map.Kept[llamaTagged].Body); n == 0 || n > 200<<10 {
		t.Errorf("the map keeps %d bytes of an answer of %d", n, big.Len())
	}
}

// Every number a list of fees tells is a protocol's own, as the overview
// DefiLlama's page of fees on Ethereum is drawn from gives it. On 18
// December 2026 a list of categories, each the sum of its protocols,
// told Lending's fees over 30 days, a total Tim could not find on the
// page the finding linked. The lists of a category's protocols stay.
func TestTheListsOfFeesTellOnlyWhatEachProtocolEarned(t *testing.T) {
	doc := fixture(t, llamaFeesOverview)
	rows, err := llamaProtocols(doc)
	if err != nil {
		t.Fatal(err)
	}
	own := map[string]row{}
	for _, r := range rows {
		own[r.Name] = r
	}
	boards, err := llamaFees(doc)
	if err != nil {
		t.Fatal(err)
	}
	if boards[0].Lag != llamaLag {
		t.Errorf("its sums end %d days before they are read, want %d", boards[0].Lag, llamaLag)
	}
	lending := false
	for _, b := range boards {
		lending = lending || b.Key == "llama-fees:Lending"
		if b.Of != "protocols" || len(b.Rows) == 0 {
			t.Errorf("%s lists %d %s", b.Key, len(b.Rows), b.Of)
		}
		for _, r := range b.Rows {
			if o, ok := own[r.Name]; !ok || o.Month != r.Month || o.Week != r.Week || o.MonthBefore != r.MonthBefore || o.WeekBefore != r.WeekBefore {
				t.Errorf("%s tells %q with %+v, no protocol's own numbers", b.Key, r.Name, r)
			}
		}
	}
	if !lending {
		t.Error("no list of the protocols of Lending")
	}
	// A protocol's own page counts every chain it runs on, so a finding
	// of a list of Ethereum's links the list's page, which shows each
	// protocol's numbers on Ethereum. The same for the DEXs.
	dexs, err := llamaDexs(fixture(t, llamaDexsOverview))
	if err != nil {
		t.Fatal(err)
	}
	links := map[string]string{"llama-fees": "https://defillama.com/fees/chain/ethereum", "llama-dexs": "https://defillama.com/dexs/chain/ethereum"}
	told := 0
	for _, b := range append(boards, dexs...) {
		want := links[strings.Split(b.Key, ":")[0]]
		for _, f := range b.Leaders("https://defillama.com", recordedAt) {
			told++
			if f.item.URL != want {
				t.Errorf("%q of %s links to %s, want %s", f.item.Title, b.Key, f.item.URL, want)
			}
		}
	}
	if told == 0 {
		t.Error("the lists of fees and DEX volume tell nothing to check")
	}
	a := serve(t)
	res, err := read(t, a.reader(1), llama.Address, nil, 30)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Map.Places {
		if p.Kind == "fees-categories" {
			t.Errorf("the map has a place of every category, %+v", p)
		}
	}
}

// What each protocol holds on Ethereum is a board of its own, from the
// list of every protocol the map keeps, as Tim chose on 21 December
// 2026: the recorded list of that day has Sky Lending at $4.34 billion,
// up from $2.31 billion a month before, into the top 10. Its finding
// links DefiLlama's page of Ethereum, since a protocol's own page counts
// every chain it runs on. No exchange is on the board.
func TestWhatEachProtocolHoldsOnEthereumIsABoard(t *testing.T) {
	a := serve(t)
	m := &store.Map{Version: llama.version, Places: []store.Place{{Kind: "tvl-list", Name: "TVL on Ethereum by protocol", Core: true}}}
	src := store.Source{Kind: store.KindData, Address: llama.Address}
	res, err := a.reader(1).Read(context.Background(), sources.Request{Source: src, Since: since, Map: m, Briefs: 1})
	if err != nil {
		t.Fatal(err)
	}
	if p := res.Map.Places[0]; !p.Visited || p.Failed != "" {
		t.Fatalf("the place %+v", p)
	}
	if len(res.Items) != 1 || res.Items[0].Title != "Sky Lending enters the top 10 of value locked on Ethereum, from 14th" ||
		res.Items[0].URL != llamaTVLPage || !strings.HasPrefix(res.Items[0].Text, "Sky Lending: $4.34 billion on 12 December 2026, 7th of 388 protocols on the board. Sky Lending a month before: $2.31 billion, 14th.") {
		t.Errorf("the board told %+v", res.Items)
	}
	boards, err := llamaTVLs(fixture(t, llamaTagged))
	if err != nil || len(boards) != 1 {
		t.Fatalf("boards %+v, %v", boards, err)
	}
	for _, r := range boards[0].Rows {
		if r.Name == "Binance CEX" || r.Week < tvlLeast {
			t.Errorf("row %+v", r)
		}
	}
}

// The list the map kept is cut to what a version of the app reads, so a
// list cut by another version is asked for again, after an update or a
// switch back to main and here again, rather than give the board of what
// each protocol holds on Ethereum nothing to read for a day.
func TestAListKeptByAnotherVersionIsAskedForAgain(t *testing.T) {
	a := serve(t)
	m := &store.Map{Mapped: 1, Version: llama.version, Places: []store.Place{{Kind: "tvl-list", Name: "TVL on Ethereum by protocol", Core: true}},
		Kept: map[string]store.Kept{llamaTagged: {At: recordedAt, Version: llama.version - 1, Body: []byte(`{"protocols":[{"name":"Uniswap V3","tags":["CLMM"]}]}`)}}}
	src := store.Source{Kind: store.KindData, Address: llama.Address}
	res, err := a.reader(1).Read(context.Background(), sources.Request{Source: src, Since: since, Map: m, Briefs: 1})
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	asked := slices.Contains(a.asked, llamaTagged)
	a.mu.Unlock()
	if !asked {
		t.Error("the list kept by an older version was not asked for again")
	}
	if p := res.Map.Places[0]; !p.Visited || p.Failed != "" {
		t.Errorf("the place %+v", p)
	}
	if k := res.Map.Kept[llamaTagged]; k.Version != llama.version {
		t.Errorf("the list was kept again as of version %d, want %d", k.Version, llama.version)
	}
}

// The fees of a protocol are whatever DefiLlama counts as such, what borrowers
// pay or the yield holders receive, so a finding says it in DefiLlama's words,
// as a whole sentence, and never that they were paid.
func TestAListOfFeesSaysWhatIsCounted(t *testing.T) {
	t.Parallel()
	fund := `{"name":"Fund","slug":"fund","category":"RWA","total30d":3e6,"total60dto30d":2e6,"total7d":7e5,"total14dto7d":7e5,"methodology":%s}`
	for _, c := range []struct{ name, methodology, want string }{
		{"a sentence", `{"Fees":"The yield its holders receive.\n","Revenue":"A tenth."}`, "What DefiLlama counts as its fees: The yield its holders receive."},
		{"a dot in a sentence", `{"Fees":"Yield of U.S. Treasuries. Counted daily."}`, "What DefiLlama counts as its fees: Yield of U.S. Treasuries. Counted daily."},
		{"the first sentence of a long one", `{"Fees":"The yield its holders receive. ` + strings.Repeat("yield ", 60) + `"}`, "What DefiLlama counts as its fees: The yield its holders receive."},
		{"too long to say whole", `{"Fees":"` + strings.Repeat("yield ", 60) + `"}`, ""},
		{"none", `null`, ""},
		{"of another shape", `"yield"`, ""},
		{"a number", `{"Fees":7}`, ""},
	} {
		boards, err := llamaFees([]byte(`{"protocols":[` + fmt.Sprintf(fund, c.methodology) + `]}`))
		if err != nil || len(boards) != 1 {
			t.Fatalf("%s: %d boards, %v", c.name, len(boards), err)
		}
		if got := boards[0].Rows[0].About; got != c.want || strings.Contains(boards[0].Name, "paid") {
			t.Errorf("%s: on %q it says %q, want %q", c.name, boards[0].Name, got, c.want)
		}
	}
}
