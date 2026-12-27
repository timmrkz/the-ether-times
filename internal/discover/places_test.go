package discover

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources/github"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The page that would answer a question is known by who would know it and the
// kind of page it is, with no search: DefiLlama's for a number, by the whole
// name of a chain, a maker or a protocol, and the latest release of a
// repository the app reads, by its own address. Another holder that only has
// the name in its own is no place, since its numbers would answer wrongly.
func TestThePageThatWouldAnswerIsKnownByWhoWouldKnow(t *testing.T) {
	t.Parallel()
	list := []byte(`{"chains":["Ethereum","Gnosis","Spark","ZKsync Era"],"parentProtocols":[{"id":"parent#curve","name":"Curve Finance"},{"id":"parent#balancer","name":"Balancer"}],"protocols":[
		{"name":"Curve LlamaLend","tvl":82e6,"parentProtocol":"parent#curve","chainTvls":{}},
		{"name":"LlamaLend","tvl":1e3,"chainTvls":{}},
		{"name":"Upshift","tvl":633.5e6,"chainTvls":{}},
		{"name":"Exponent Strategy Vaults","tvl":5e6,"chainTvls":{}},
		{"name":"Balancer Strategy","tvl":5e6,"parentProtocol":"parent#balancer","chainTvls":{}},
		{"name":"Spark","tvl":5e9,"chainTvls":{}},
		{"name":"Gnosis Protocol","tvl":1e3,"chainTvls":{}},
		{"name":"Coinbase Bridge","tvl":5e9,"chainTvls":{}},
		{"name":"Balancer CoW AMM","tvl":5e6,"parentProtocol":"parent#balancer","chainTvls":{}},
		{"name":"Dead End","tvl":null,"chainTvls":{}},
		{"name":"../../hacks","tvl":9e9,"chainTvls":{}}]}`)
	client, asked := makersOf(t, list)
	st, _ := fieldStore(t)
	if err := st.Update(func(d *store.Data) error {
		for _, a := range []string{"https://github.com/NethermindEth/LeanCIL", "https://github.com/NethermindEth/nethermind", "https://github.com/ethereum/pm/issues", "https://github.com/ethereum/go-ethereum", "https://github.com/a16z/helios"} {
			d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindGitHub, Address: a, State: store.Active, Added: now, Since: now})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f := &Finder{Store: st, Kinds: collect.Kinds{store.KindGitHub: {Follow: github.Reader{Client: client}}}, Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	for _, c := range []struct{ who, kind, want string }{
		{"Upshift", stories.Dashboard, "https://defillama.com/protocol/upshift"},
		{"Gnosis Chain", stories.Dashboard, "https://defillama.com/chain/Gnosis"},
		{"ZKsync Era", stories.Dashboard, "https://defillama.com/chain/ZKsync%20Era"},
		{"Curve", stories.Dashboard, "https://defillama.com/protocol/curve-finance"},
		{"the Curve LlamaLend team", stories.Dashboard, "https://defillama.com/protocol/curve-llamalend"},
		{"LlamaLend", stories.Dashboard, ""},
		{"hacks", stories.Dashboard, ""},
		{"Bank of Japan", stories.Dashboard, ""},
		{"Ethereum", stories.Dashboard, "https://defillama.com/chain/Ethereum"},
		{"Ethereum Foundation", stories.Dashboard, ""},
		{"Gnosis", stories.Dashboard, "https://defillama.com/chain/Gnosis"},
		{"Spark", stories.Dashboard, "https://defillama.com/protocol/spark"},
		{"the Spark Chain", stories.Dashboard, "https://defillama.com/chain/Spark"},
		{"Strategy", stories.Dashboard, ""},
		{"Coinbase", stories.Dashboard, ""},
		{"CoW Protocol", stories.Dashboard, ""},
		{"", stories.Dashboard, ""},
		{"Nethermind", "release notes", "https://github.com/NethermindEth/nethermind/releases/tag/v2.0.0"},
		{"Nethermind", "repository", "https://github.com/NethermindEth/nethermind"},
		{"Geth", "release notes", "https://github.com/ethereum/go-ethereum/releases/tag/v2.0.0"},
		{"Ethereum", "release notes", ""},
		{"Ethereum", "repository", ""},
		{"a16z", "repository", "https://github.com/a16z/helios"},
		{"a16z", "release notes", ""},
		{"Upshift", "blog post", ""},
	} {
		asks := 0
		s := Seeking{Story: store.Story{ID: "sy0", Headline: "News"}, Open: []store.Question{{ID: 7, Text: "How much?", Own: true, State: store.QuestionOpen}}, Fresh: func(string) bool { return true }}
		m := func(context.Context, stories.Ask) (string, error) {
			asks++
			return `{"questions":[{"who":"` + c.who + `","kind":"` + c.kind + `"}],"first":1,"words":"how much"}`, nil
		}
		got, err := f.Place(t.Context(), m, s)
		if err != nil {
			t.Fatal(err)
		}
		if got.Link != c.want || slices.Equal(got.Questions, []int{7}) != (c.want != "") {
			t.Errorf("%s of %q is %+v, want %q", c.kind, c.who, got, c.want)
		}
		s.Fresh = func(string) bool { return false }
		if got, err := f.Place(t.Context(), m, s); err != nil || len(got.Questions) != 0 {
			t.Errorf("%s of %q, read already, is %+v, %v", c.kind, c.who, got, err)
		}
		// Nothing of a story of the user's own leaves the Mac.
		s.Story.ID, asks = store.OwnPrefix+"1", 0
		if got, err := f.Place(t.Context(), m, s); err != nil || len(got.Questions) != 0 || asks != 0 {
			t.Errorf("for a story of the user's own %+v, %v after %d asks", got, err, asks)
		}
	}
	if n := asked("api.llama.fi"); n != 1 {
		t.Errorf("DefiLlama's list was read %d times, want once", n)
	}
}

// A repository nobody read as a source is known from the stories the user
// kept: from a post's links, their note and what research found, by its name
// or as the only one of its owner. One a story left out links to is not, nor
// a page of GitHub's own, and a new install knows where Geth's releases are.
func TestAMakersRepositoryIsKnownFromTheStoriesKept(t *testing.T) {
	t.Parallel()
	client, _ := makersOf(t, nil)
	st, _ := fieldStore(t)
	b := taken("2026-12-09", now.Add(-24*time.Hour), map[string]int64{"post": 1, "note": 1, "research": 1}, "post", "note", "research")
	b.Items[0].Links = []string{"https://github.com/orgs/orgteam/people", "https://github.com/freshteam/prover/pull/12"}
	b.Stories[1].Note = "See https://github.com/noted/wallet, it says why"
	b.Stories[2].Research = &store.Research{Facts: []store.Fact{{Page: "https://github.com/someone/Lighthouse/blob/main/README.md"}}}
	b.Stories = append(b.Stories, store.Story{ID: "out", Items: []string{"out"}, State: store.StateReject})
	b.Items = append(b.Items, store.Item{ID: "out", URL: "https://github.com/leftout/thing", At: now.Add(-25 * time.Hour)})
	open, err := st.NewBrief(b.Window.To, b.Window.From)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(open.ID, func(o *store.Brief) error {
		o.Stories, o.Items, o.Order = b.Stories, b.Items, b.Order
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f := &Finder{Store: st, Kinds: collect.Kinds{store.KindGitHub: {Follow: github.Reader{Client: client}}}, Client: client}
	for who, want := range map[string]string{
		"Freshteam":  "https://github.com/freshteam/prover",
		"Prover":     "https://github.com/freshteam/prover",
		"noted":      "https://github.com/noted/wallet",
		"Lighthouse": "https://github.com/someone/Lighthouse",
		"Geth":       "https://github.com/ethereum/go-ethereum",
		"leftout":    "",
		"orgteam":    "",
	} {
		if got, err := f.repositoryOf(t.Context(), who); err != nil || got != want {
			t.Errorf("the repository of %s is %q, %v, want %q", who, got, err, want)
		}
	}
	if got, err := f.releasesOf(t.Context(), "Geth"); err != nil || got != "https://github.com/ethereum/go-ethereum/releases/tag/v2.0.0" {
		t.Errorf("Geth's latest release is %q, %v", got, err)
	}
}

// With DefiLlama not answering there is no page, and an error says why.
func TestAPlaceThatCannotBeFoundIsNone(t *testing.T) {
	t.Parallel()
	client, _ := makersOf(t, nil)
	st, _ := fieldStore(t)
	f := &Finder{Store: st, Client: &http.Client{Transport: client.Transport}, FieldList: "https://api.llama.fi/other"}
	got, err := f.Place(t.Context(), func(context.Context, stories.Ask) (string, error) {
		return `{"questions":[{"who":"Upshift","kind":"dashboard"}],"first":1,"words":"how much"}`, nil
	}, Seeking{Story: store.Story{ID: "sy0"}, Open: []store.Question{{ID: 7, Text: "How much?", Own: true}}, Fresh: func(string) bool { return true }})
	if err == nil || len(got.Questions) != 0 {
		t.Errorf("got %+v, %v, want no page and why", got, err)
	}
}

// A question a page answers that the app has no place for hides none of
// those after it, and every question the same page would answer is read from
// it. What the model made of them is kept for the search of the web, which
// asks for the first.
func TestAPlaceIsFoundForAnyOfTheQuestions(t *testing.T) {
	t.Parallel()
	client, _ := makersOf(t, []byte(`{"chains":["Gnosis"],"parentProtocols":[],"protocols":[{"name":"Upshift","tvl":633.5e6,"chainTvls":{}}]}`))
	st, _ := fieldStore(t)
	f := &Finder{Store: st, Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	s := Seeking{Story: store.Story{ID: "sy0", Headline: "News"}, Fresh: func(string) bool { return true }, Picked: new(Picked)}
	for id := range 5 {
		s.Open = append(s.Open, store.Question{ID: id + 1, Text: "A question?", Own: true, State: store.QuestionOpen})
	}
	got, err := f.Place(t.Context(), func(context.Context, stories.Ask) (string, error) {
		return `{"questions":[{"who":"Upshift","kind":"blog post"},{"who":"Upshift","kind":"guess"},{"who":"Upshift","kind":"dashboard"},{"who":"Gnosis","kind":"dashboard"},{"who":"the Upshift team","kind":"dashboard"}],"first":1,"words":"why did Upshift grow"}`, nil
	}, s)
	if err != nil || got.Link != "https://defillama.com/protocol/upshift" || !slices.Equal(got.Questions, []int{3, 5}) {
		t.Errorf("got %+v, %v, want the page of the third question, for the fifth too", got, err)
	}
	if id := s.Picked.first(); id != 1 {
		t.Errorf("the web would be asked for question %d, want the first", id)
	}
}
