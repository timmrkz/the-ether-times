package discover

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/collect"
	"ethertimes/internal/store"
)

func TestTheFieldTakesAMakersProtocolsTogetherTheBiggestFirst(t *testing.T) {
	doc, err := testdata.ReadFile("testdata/protocols2.json")
	if err != nil {
		t.Fatal(err)
	}
	field, err := ParseField(doc)
	if err != nil {
		t.Fatal(err)
	}
	// Lido's maker is missing from the list of makers, so its protocol
	// speaks for itself. Aave V2 and V3 are Aave's, with Aave's site.
	// Sky Lending is Sky's, on Sky's site, not on the app's. PancakeSwap
	// holds too little on Ethereum.
	want := []Actor{
		{Name: "Lido Liquid Staking", Site: "https://lido.fi"},
		{Name: "Aave", Site: "https://aave.com"},
		{Name: "Sky", Site: "https://sky.money"},
	}
	if len(field) != len(want) {
		t.Fatalf("the field has %d names, want %d: %v", len(field), len(want), field)
	}
	for i, w := range want {
		if field[i].Name != w.Name || field[i].Site != w.Site {
			t.Errorf("name %d is %s at %s, want %s at %s", i, field[i].Name, field[i].Site, w.Name, w.Site)
		}
	}
	if got := field[1].Locked; got < 10_478_000_000+55_000_000 || got > 10_478_500_000+55_500_000 {
		t.Errorf("Aave holds %.0f, want its two protocols together", got)
	}
}

func TestADomainIsTheNameAMakerOwns(t *testing.T) {
	for host, want := range map[string]string{
		"app.sky.money":        "sky.money",
		"forum.sky.money.":     "sky.money",
		"LIDO.fi":              "lido.fi",
		"localhost":            "",
		"a..b":                 "",
		"research.lido.fi":     "lido.fi",
		"governance.aave.com":  "aave.com",
		"lido.github.io":       "lido.github.io",
		"tornadocash.eth.limo": "tornadocash.eth.limo",
		"eth.limo":             "eth.limo",
	} {
		if got := domain(host); got != want {
			t.Errorf("domain(%q) = %q, want %q", host, got, want)
		}
	}
}

func FuzzParseField(f *testing.F) {
	doc, err := testdata.ReadFile("testdata/protocols2.json")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(doc)
	f.Add([]byte(`{"protocols":[{"name":"x","url":"https://x.org","chainTvls":{"Ethereum":{"tvl":2e7}}}]}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		field, err := ParseField(doc)
		if err != nil {
			return
		}
		for i, a := range field {
			if a.Name == "" || !strings.HasPrefix(a.Site, "https://") || a.Locked < FieldLeast {
				t.Fatalf("name %d is %+v", i, a)
			}
			if i > 0 && a.Locked > field[i-1].Locked {
				t.Fatalf("name %d holds more than the one before it", i)
			}
		}
	})
}

// makers serves the field and the sites of its makers, by the host
// asked: Lido's site names its feed and Lido has a research forum, Sky's
// site has nothing to read, and Aave's is never to be asked, since the
// app reads Aave's forum already. asked counts the calls to each host.
func makers(t *testing.T) (*http.Client, func(host string) int) {
	t.Helper()
	list, err := testdata.ReadFile("testdata/protocols2.json")
	if err != nil {
		t.Fatal(err)
	}
	return makersOf(t, list)
}

// makersOf is makers with a list of its own.
func makersOf(t *testing.T, list []byte) (*http.Client, func(host string) int) {
	t.Helper()
	read := func(name string) []byte {
		b, err := testdata.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	page, feed, forum := read("testdata/post.html"), read("testdata/feed.xml"), read("testdata/forum-latest.json")
	var mu sync.Mutex
	asked := map[string]int{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked[r.Host]++
		mu.Unlock()
		switch r.Host + r.URL.Path {
		case "api.llama.fi/lite/protocols2":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(list)
		case "lido.fi/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write(page)
		case "lido.fi/feed.xml":
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = w.Write(feed)
		case "research.lido.fi/latest.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(forum)
		case "api.github.com/repos/NethermindEth/nethermind/releases/latest", "api.github.com/repos/ethereum/go-ethereum/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v2.0.0","body":"Full history needs 2.2 TB."}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	// Every host is the test server, which says it is example.com.
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	tr.TLSClientConfig = &tls.Config{RootCAs: tr.TLSClientConfig.RootCAs, ServerName: "example.com", MinVersion: tls.VersionTLS12}
	return &http.Client{Transport: tr}, func(host string) int {
		mu.Lock()
		defer mu.Unlock()
		return asked[host]
	}
}

// fieldStore is a store that reads Aave's forum, and a clock to move.
func fieldStore(t *testing.T) (*store.Store, *time.Time) {
	t.Helper()
	at := now
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	err = st.Update(func(d *store.Data) error {
		d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindForum, Address: "https://governance.aave.com", State: store.Active, Added: now, Since: now})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return st, &at
}

func TestAfterACollectTheHomesOfTheBiggestMakersNotReadAreAdded(t *testing.T) {
	t.Parallel()
	client, asked := makers(t)
	st, _ := fieldStore(t)
	f := &Finder{Store: st, Kinds: collect.Readers(client), Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	res, err := f.Field(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Looked || res.Names != 3 || res.Asked != 2 {
		t.Errorf("looked %v at %d names and asked %d, want the 3 names and 2 asked, Aave's read already", res.Looked, res.Names, res.Asked)
	}
	if n := asked("aave.com") + asked("governance.aave.com"); n != 0 {
		t.Errorf("Aave's site was asked %d times, want none: the app reads its forum", n)
	}
	got := map[string]store.Source{}
	st.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			if s.By == ByField {
				got[string(s.Kind)+" "+s.Address] = *s
			}
		}
	})
	for _, key := range []string{"feed https://lido.fi/feed.xml", "forum https://research.lido.fi"} {
		s, ok := got[key]
		if !ok {
			t.Errorf("%s was not added, got %v", key, got)
			continue
		}
		if s.State != store.Probation || !strings.HasPrefix(s.Why, "Home of Lido Liquid Staking, which holds $14.3") {
			t.Errorf("%s is %s, why %q, want on probation as Lido's home", key, s.State, s.Why)
		}
	}
	if len(got) != 2 || len(res.Added) != 2 {
		t.Errorf("added %d sources, told %d, want 2: %v", len(got), len(res.Added), got)
	}
}

func TestTheListIsReadOnceADayAndAMakerAskedOnceInAWhile(t *testing.T) {
	t.Parallel()
	client, asked := makers(t)
	st, at := fieldStore(t)
	f := &Finder{Store: st, Kinds: collect.Readers(client), Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	if _, err := f.Field(context.Background()); err != nil {
		t.Fatal(err)
	}
	sky, list := asked("sky.money"), asked("api.llama.fi")
	if sky == 0 || list != 1 {
		t.Fatalf("Sky's site was asked %d times and the list read %d, want both", sky, list)
	}
	// A second collection the same day reads the list it has, and asks
	// no name again: Lido is read now, and Sky had no home.
	*at = at.Add(time.Hour)
	res, err := f.Field(context.Background())
	if err != nil || !res.Looked || res.Asked != 0 || asked("api.llama.fi") != list || asked("sky.money") != sky {
		t.Fatalf("an hour later the look asked %d names, read the list %d more times and Sky's site %d, err %v, want nothing read", res.Asked, asked("api.llama.fi")-list, asked("sky.money")-sky, err)
	}
	// The next day the list is read again, and Sky waits its HomeAgain.
	*at = at.Add(FieldEvery)
	if res, err := f.Field(context.Background()); err != nil || asked("api.llama.fi") != list+1 || res.Asked != 0 {
		t.Errorf("the next day the list was read %d more times and %d asked, err %v, want 1 and none", asked("api.llama.fi")-list, res.Asked, err)
	}
	// Once HomeAgain has passed, Sky is asked again.
	*at = at.Add(HomeAgain)
	if res, err := f.Field(context.Background()); err != nil || res.Asked != 1 {
		t.Errorf("after HomeAgain %d were asked, err %v, want Sky alone", res.Asked, err)
	}
}

func TestAHomeTimRemovedIsNotAddedAgain(t *testing.T) {
	t.Parallel()
	client, _ := makers(t)
	st, at := fieldStore(t)
	f := &Finder{Store: st, Kinds: collect.Readers(client), Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	res, err := f.Field(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range res.Added {
		err := st.Update(func(d *store.Data) error {
			_, err := d.RemoveSource(s.ID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	*at = at.Add(HomeAgain + FieldEvery)
	res, err = f.Field(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 0 {
		t.Errorf("added %v again, want nothing Tim removed", res.Added)
	}
}

func TestAStoppedLookAsksTheSameNamesNextTime(t *testing.T) {
	t.Parallel()
	client, _ := makers(t)
	st, _ := fieldStore(t)
	f := &Finder{Store: st, Kinds: collect.Readers(client), Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if res, _ := f.Field(ctx); res.Looked || len(res.Added) > 0 {
		t.Errorf("a stopped look looked %v and added %v, want neither", res.Looked, res.Added)
	}
	res, err := f.Field(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Asked != 2 {
		t.Errorf("the look after a stop asked %d names, want both", res.Asked)
	}
}

func TestAHomeThatGaveNothingLatelyIsLeftOut(t *testing.T) {
	t.Parallel()
	client, _ := makers(t)
	st, at := fieldStore(t)
	// A year on, Lido's feed and forum have said nothing within Read.
	*at = at.AddDate(1, 0, 0)
	f := &Finder{Store: st, Kinds: collect.Readers(client), Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	res, err := f.Field(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 0 || len(res.LeftOut) != 2 {
		t.Errorf("added %v and left out %v, want nothing added and Lido's two homes left out", res.Added, res.LeftOut)
	}
	st.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			if s.By == ByField {
				t.Errorf("%s was added, want it left out", s.Address)
			}
		}
	})
}

// stopAt is a transport that stops the look when a host is first asked.
type stopAt struct {
	http.RoundTripper
	host   string
	cancel context.CancelFunc
}

func (s stopAt) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Hostname() == s.host {
		s.cancel()
	}
	return s.RoundTripper.RoundTrip(r)
}

func TestALookStoppedHalfwayAsksTheNameNotDoneAgainAtOnce(t *testing.T) {
	t.Parallel()
	client, asked := makers(t)
	st, _ := fieldStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	stopping := &http.Client{Transport: stopAt{RoundTripper: client.Transport, host: "sky.money", cancel: cancel}}
	f := &Finder{Store: st, Kinds: collect.Readers(stopping), Client: stopping, FieldList: "https://api.llama.fi/lite/protocols2"}
	res, _ := f.Field(ctx)
	if res.Looked {
		t.Error("a look stopped while Sky was asked says it looked")
	}
	st.Read(func(d *store.Data) {
		if _, ok := d.Looked[homeKey("sky.money")]; ok {
			t.Error("Sky, stopped while asked, was noted as asked")
		}
	})
	// The next collection, the same hour, asks Sky again.
	f = &Finder{Store: st, Kinds: collect.Readers(client), Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	res, err := f.Field(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Looked || res.Asked == 0 || asked("sky.money") < 2 {
		t.Errorf("the next look looked %v and asked %d, Sky's site %d times in all, want a look that asks Sky again", res.Looked, res.Asked, asked("sky.money"))
	}
	st.Read(func(d *store.Data) {
		if _, ok := d.Looked[homeKey("sky.money")]; !ok {
			t.Error("Sky was not asked on the look after the stop")
		}
	})
}

func TestEachCollectAsksTheNextNamesOfTheFieldTheBiggestFirst(t *testing.T) {
	t.Parallel()
	// Two batches and some, each name on a domain of its own, maker N
	// holding more the higher its N.
	type tvl struct {
		TVL float64 `json:"tvl"`
	}
	var list struct {
		Protocols []map[string]any `json:"protocols"`
		Parents   []map[string]any `json:"parentProtocols"`
	}
	list.Parents = []map[string]any{}
	names := 2*FieldHomes + 5
	for i := range names {
		list.Protocols = append(list.Protocols, map[string]any{
			"name": fmt.Sprintf("Maker %d", i), "url": fmt.Sprintf("https://maker%d.example", i), "category": "Lending",
			"chainTvls": map[string]tvl{"Ethereum": {TVL: float64(FieldLeast + i)}},
		})
	}
	body, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	client, asked := makersOf(t, body)
	st, at := fieldStore(t)
	f := &Finder{Store: st, Kinds: collect.Readers(client), Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	res, err := f.Field(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Names != names || res.Asked != FieldHomes {
		t.Errorf("the first look knew %d names and asked %d, want %d and %d", res.Names, res.Asked, names, FieldHomes)
	}
	if asked(fmt.Sprintf("maker%d.example", names-1)) == 0 || asked("maker0.example") != 0 {
		t.Error("the first look did not ask the biggest maker first, and the smallest last")
	}
	// The collections after it ask the rest, a batch each, on the list
	// read once.
	for _, want := range []int{FieldHomes, 5, 0} {
		*at = at.Add(time.Hour)
		if res, err := f.Field(context.Background()); err != nil || res.Asked != want {
			t.Errorf("a later look asked %d, err %v, want %d", res.Asked, err, want)
		}
	}
	if asked("maker0.example") == 0 || asked("api.llama.fi") != 1 {
		t.Errorf("the smallest maker was asked %d times and the list read %d, want both once", asked("maker0.example"), asked("api.llama.fi"))
	}
}

// A maker research left a question open on in the last days is asked
// for its homes in the first look, before bigger names, by the
// collection itself.
func TestALookAsksTheMakerResearchLeftAQuestionOnFirst(t *testing.T) {
	t.Parallel()
	type tvl struct {
		TVL float64 `json:"tvl"`
	}
	var list struct {
		Protocols []map[string]any `json:"protocols"`
		Parents   []map[string]any `json:"parentProtocols"`
	}
	list.Parents = []map[string]any{}
	names := FieldHomes + 5
	for i := range names {
		list.Protocols = append(list.Protocols, map[string]any{
			"name": fmt.Sprintf("Maker %d", i), "url": fmt.Sprintf("https://maker%d.example", i), "category": "Lending",
			"chainTvls": map[string]tvl{"Ethereum": {TVL: float64(FieldLeast + i)}},
		})
	}
	body, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	client, asked := makersOf(t, body)
	st, _ := fieldStore(t)
	b, err := st.NewBrief(now.Add(-time.Hour), now.Add(-25*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = append(b.Items, store.Item{ID: "i", Source: 1, At: now.Add(-2 * time.Hour), Title: "Maker 0 ships"})
		b.Stories = append(b.Stories, store.Story{ID: "s", Items: []string{"i"}, Headline: "Maker 0 ships", State: store.StateBrief,
			Research: &store.Research{Maker: "Maker 0", Questions: []store.Question{{ID: 1, Text: "What did it ship?", State: store.QuestionUnfound, Own: true}}}})
		b.Order = append(b.Order, "s")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &Finder{Store: st, Kinds: collect.Readers(client), Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	if _, err := f.Field(context.Background()); err != nil {
		t.Fatal(err)
	}
	if asked("maker0.example") == 0 || asked("maker1.example") != 0 {
		t.Errorf("the first look asked Maker 0 %d times and Maker 1 %d, want Maker 0, research's, before the small names", asked("maker0.example"), asked("maker1.example"))
	}
}

// faultyAt answers as its function says.
type faultyAt func(r *http.Request) (*http.Response, error)

func (f faultyAt) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A fault in what one name's site answers leaves out that name alone, and
// it counts as asked, so the next Collect goes on to the next names.
func TestAFaultAtOneNamesHomeLeavesOutThatNameAlone(t *testing.T) {
	t.Parallel()
	client, _ := makers(t)
	at := client.Transport
	faulty := &http.Client{Transport: faultyAt(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Host, "sky.money") {
			panic("a parser met an answer it did not expect")
		}
		return at.RoundTrip(r)
	})}
	st, _ := fieldStore(t)
	f := &Finder{Store: st, Kinds: collect.Readers(client), Client: faulty, FieldList: "https://api.llama.fi/lite/protocols2"}
	res, err := f.Field(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Asked != 2 || len(res.Added) != 2 {
		t.Errorf("asked %d and added %d, want 2 and Lido's 2", res.Asked, len(res.Added))
	}
	if f, ok := res.Faults["Sky"]; len(res.Faults) != 1 || !ok || !strings.Contains(f.Stack, "RoundTrip") {
		t.Errorf("the log hears of %v, want the fault at Sky's home and where it was", res.Faults)
	}
	if res, err = f.Field(context.Background()); err != nil || res.Asked != 0 {
		t.Errorf("the next look asked %d again, %v", res.Asked, err)
	}
}
