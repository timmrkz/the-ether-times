package discover

import (
	"context"
	"net/http"
	"testing"

	"ethertimes/internal/collect"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The page that would answer a question is known by who would know it and the
// kind of page it is, with no search: DefiLlama's for a number, by the whole
// name of a chain, a maker or a protocol or else by the biggest that has it
// in its name, and the latest release of a repository the app reads.
func TestThePageThatWouldAnswerIsKnownByWhoWouldKnow(t *testing.T) {
	t.Parallel()
	list := []byte(`{"chains":["Gnosis","ZKsync Era"],"parentProtocols":[{"id":"parent#curve","name":"Curve Finance"}],"protocols":[
		{"name":"Curve LlamaLend","tvl":82e6,"parentProtocol":"parent#curve","chainTvls":{}},
		{"name":"LlamaLend Clone","tvl":1e3,"chainTvls":{}},
		{"name":"Upshift","tvl":633.5e6,"chainTvls":{}},
		{"name":"Dead End","tvl":null,"chainTvls":{}},
		{"name":"../../hacks","tvl":9e9,"chainTvls":{}}]}`)
	client, asked := makersOf(t, list)
	st, _ := fieldStore(t)
	if err := st.Update(func(d *store.Data) error {
		for _, a := range []string{"https://github.com/NethermindEth/LeanCIL", "https://github.com/NethermindEth/nethermind", "https://github.com/ethereum/pm/issues"} {
			d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindGitHub, Address: a, State: store.Active, Added: now, Since: now})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f := &Finder{Store: st, Kinds: collect.Kinds{}, Client: client, FieldList: "https://api.llama.fi/lite/protocols2"}
	for _, c := range []struct{ who, kind, want string }{
		{"Upshift", stories.Dashboard, "https://defillama.com/protocol/upshift"},
		{"Gnosis Chain", stories.Dashboard, "https://defillama.com/chain/Gnosis"},
		{"ZKsync Era", stories.Dashboard, "https://defillama.com/chain/ZKsync%20Era"},
		{"Curve", stories.Dashboard, "https://defillama.com/protocol/curve-finance"},
		{"the LlamaLend team", stories.Dashboard, "https://defillama.com/protocol/curve-llamalend"},
		{"hacks", stories.Dashboard, ""},
		{"Bank of Japan", stories.Dashboard, ""},
		{"", stories.Dashboard, ""},
		{"Nethermind", "release notes", "https://github.com/NethermindEth/nethermind/releases/latest"},
		{"Nethermind", "repository", "https://github.com/NethermindEth/nethermind"},
		{"Geth", "release notes", ""},
		{"Upshift", "blog post", ""},
	} {
		asks := 0
		s := Seeking{Story: store.Story{ID: "sy0", Headline: "News"}, Open: []store.Question{{ID: 7, Text: "How much?", Own: true, State: store.QuestionOpen}}, Fresh: func(string) bool { return true }}
		m := func(context.Context, stories.Ask) (string, error) {
			asks++
			return `{"kinds":["` + c.kind + `"],"first":1,"who":"` + c.who + `","words":"how much"}`, nil
		}
		got, err := f.Place(t.Context(), m, s)
		if err != nil {
			t.Fatal(err)
		}
		if got.Link != c.want || (got.Question == 7) != (c.want != "") {
			t.Errorf("%s of %q is %+v, want %q", c.kind, c.who, got, c.want)
		}
		s.Fresh = func(string) bool { return false }
		if got, err := f.Place(t.Context(), m, s); err != nil || got.Question != 0 {
			t.Errorf("%s of %q, read already, is %+v, %v", c.kind, c.who, got, err)
		}
		// Nothing of a story of the user's own leaves the Mac.
		s.Story.ID, asks = store.OwnPrefix+"1", 0
		if got, err := f.Place(t.Context(), m, s); err != nil || got.Question != 0 || asks != 0 {
			t.Errorf("for a story of the user's own %+v, %v after %d asks", got, err, asks)
		}
	}
	if n := asked("api.llama.fi"); n != 1 {
		t.Errorf("DefiLlama's list was read %d times, want once", n)
	}
}

// With DefiLlama not answering there is no page, and an error says why.
func TestAPlaceThatCannotBeFoundIsNone(t *testing.T) {
	t.Parallel()
	client, _ := makersOf(t, nil)
	st, _ := fieldStore(t)
	f := &Finder{Store: st, Client: &http.Client{Transport: client.Transport}, FieldList: "https://api.llama.fi/other"}
	got, err := f.Place(t.Context(), func(context.Context, stories.Ask) (string, error) {
		return `{"kinds":["dashboard"],"first":1,"who":"Upshift","words":"how much"}`, nil
	}, Seeking{Story: store.Story{ID: "sy0"}, Open: []store.Question{{ID: 7, Text: "How much?", Own: true}}, Fresh: func(string) bool { return true }})
	if err == nil || got.Question != 0 {
		t.Errorf("got %+v, %v, want no page and why", got, err)
	}
}
