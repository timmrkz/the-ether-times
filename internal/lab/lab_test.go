package lab

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/research"
	"ethertimes/internal/sources/github"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

var noon = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

const (
	limits = "https://github.com/example/specs/blob/0a1b2c3d/docs/limits.md"
	states = "The sweep threshold may be 2,048 ETH at most."
)

// opened is a store with a brief whose story left question 2 open, and the
// brief's ID.
func opened(t *testing.T) (*store.Store, string) {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return noon })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.NewBrief(noon, noon.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{{ID: "i", URL: "https://news.example/sweep", Title: "The sweep threshold is live", Text: "The sweep threshold is live."}}
		b.Stories = []store.Story{{ID: "s", Headline: "The sweep threshold is live", Items: []string{"i"}, Research: &store.Research{Core: "The sweep threshold is live.", Questions: []store.Question{
			{ID: 2, Text: "What are the limits of the sweep threshold?", Own: true, State: store.QuestionUnfound}}}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return st, b.ID
}

// reader is the web with one page, the limits of the threshold.
func reader(_ context.Context, link string) (research.Page, error) {
	if link != limits {
		return research.Page{}, errors.New("not found")
	}
	return research.Page{Link: link, Title: "Limits", Text: states, Whole: states}, nil
}

// model answers as the language model does: it writes searches, picks the
// page of the limits, and keeps the sentence that states them.
func model(searches string) stories.Model {
	return func(_ context.Context, a stories.Ask) (string, error) {
		switch a.Name {
		case "searches of GitHub":
			return searches, nil
		case "the pages of GitHub to read":
			for l := range strings.Lines(a.User) {
				if n, title, ok := strings.Cut(l, ". "); ok && strings.HasPrefix(title, "example/specs: docs/limits.md") {
					return `{"pages":[` + n + `,99]}`, nil
				}
			}
			return `{"pages":[]}`, nil
		case "the notes of a page":
			return `{"facts":[{"line":1,"answers":[2]}],"links":[]}`, nil
		case "the questions the facts answer":
			return `{"open":[{"question":2,"says":"2,048 ETH","facts":[1]}]}`, nil
		}
		return `{"core":"The sweep threshold is live.","drop":[],"attach":[],"keep":[1]}`, nil
	}
}

func githubWith(t *testing.T, answer func(path, q string) string) github.Reader {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := answer(r.URL.Path, r.URL.Query().Get("q"))
		if body == "" {
			w.Header().Set("X-Ratelimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return github.Reader{Client: srv.Client(), API: srv.URL}
}

const (
	nothing = `{"items":[]}`
	oneFile = `{"items":[{"path":"docs/limits.md","html_url":"` + limits + `","repository":{"full_name":"example/specs"},"text_matches":[{"fragment":"at most"}]}]}`
)

// A question is searched for on GitHub, read on and answered, and the outcome
// says at each step whether the page known to have the answer was there, so a
// report tells a search that missed it from a page that was not picked or not
// understood.
func TestGitHubIsSearchedForAQuestion(t *testing.T) {
	t.Parallel()
	const asks = `{"searches":[{"in":"documents","words":"sweep threshold limits heze eth"}]}`
	known := []string{"https://github.com/example/specs/blob/main/docs/limits.md"}
	for name, c := range map[string]struct {
		pages           []string
		says            string
		answer          func(asked int, q string) string
		came            string
		offered, chosen bool
		searches        []string
		waits           int
		why             string
	}{
		"the answer": {pages: known, says: "2,048", answer: func(int, string) string { return oneFile }, came: Right, offered: true, chosen: true, searches: []string{"sweep threshold limits heze"}},
		"found with fewer words": {pages: known, says: "2,048", answer: func(_ int, q string) string {
			if strings.Contains(q, "limits") {
				return nothing
			}
			return oneFile
		}, came: Right, offered: true, chosen: true, searches: []string{"sweep threshold limits heze", "sweep threshold"}},
		"the limit of searches waited out": {pages: known, says: "2,048", answer: func(n int, _ string) string {
			if n == 1 {
				return ""
			}
			return oneFile
		}, came: Right, offered: true, chosen: true, searches: []string{"sweep threshold limits heze"}, waits: 1},
		"another answer":           {pages: []string{"https://github.com/example/other"}, says: "32 ETH", answer: func(int, string) string { return oneFile }, came: Other, searches: []string{"sweep threshold limits heze"}},
		"an answer nobody knew of": {answer: func(int, string) string { return oneFile }, came: Guess, searches: []string{"sweep threshold limits heze"}},
		"nothing found":            {pages: known, says: "2,048", answer: func(int, string) string { return nothing }, came: Open, searches: []string{"sweep threshold limits heze", "sweep threshold"}},
		"no answer of GitHub's":    {pages: known, says: "2,048", answer: func(int, string) string { return "" }, came: Failed, searches: []string{"sweep threshold limits heze"}, waits: 1, why: "its limit of requests is spent"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, brief := opened(t)
			asked, waits := 0, 0
			l := &Lab{Store: st, Model: model(asks), Read: reader, Key: "k", GitHub: githubWith(t, func(path, q string) string {
				if path != "/search/code" {
					t.Errorf("asked %s", path)
				}
				asked++
				return c.answer(asked, q)
			})}
			// A turn is held while a case is tried, and given back while
			// GitHub's limit is waited out.
			held := 0
			l.Turn = func(context.Context) (func(), error) { held++; return func() { held-- }, nil }
			l.Wait = func(context.Context, time.Duration) error {
				if waits++; held != 0 {
					t.Error("the turn is held while GitHub's limit is waited out")
				}
				return nil
			}
			var says [][]string
			if c.says != "" {
				says = [][]string{{c.says}}
			}
			tests := []Test{{Key: "github", Cases: []Case{{No: 9, Brief: brief, Story: "s", Question: 2, Pages: c.pages, Says: says}}, try: searchGitHub}}
			var last Kept
			if err := l.Run(t.Context(), tests, Kept{}, func(k Kept) { last = k }); err != nil {
				t.Fatal(err)
			}
			if held != 0 {
				t.Errorf("%d turns are held after the run", held)
			}
			if len(last.Came["github"]) != 1 {
				t.Fatalf("came to %+v", last)
			}
			o := last.Came["github"][0]
			if o.Came != c.came || o.Offered != c.offered || o.Chosen != c.chosen || (o.Why == "") != (c.why == "") || !strings.Contains(o.Why, c.why) {
				t.Errorf("came to %+v, want %s, offered %v, chosen %v, why %q", o, c.came, c.offered, c.chosen, c.why)
			}
			var words []string
			for _, s := range o.Searches {
				words = append(words, s.Words)
			}
			if !slices.Equal(words, c.searches) || waits != c.waits {
				t.Errorf("searched for %q after %d waits, want %q after %d", words, waits, c.searches, c.waits)
			}
			if c.came == Right && (len(o.Answer) != 1 || o.Answer[0].Words != states || o.Answer[0].Page != limits) {
				t.Errorf("answered by %+v", o.Answer)
			}
		})
	}
}

// A run stopped goes on with the cases it has nothing of, one that ended
// begins anew, and a story that is gone or a case that goes wrong costs no
// other.
func TestARunGoesOnWhereItWasStopped(t *testing.T) {
	t.Parallel()
	st, brief := opened(t)
	ctx, stop := context.WithCancel(t.Context())
	var tried []int
	tests := []Test{{Key: "a", Cases: []Case{
		{No: 1, Brief: brief, Story: "gone", Question: 2}, {No: 2, Brief: brief, Story: "s", Question: 2}, {No: 3, Brief: brief, Story: "s", Question: 2}, {No: 4, Brief: brief, Story: "s", Question: 2}},
		try: func(ctx context.Context, _ *Lab, _ asked, c Case) (Outcome, error) {
			tried = append(tried, c.No)
			if c.No == 3 {
				stop()
				return Outcome{}, ctx.Err()
			}
			if c.No == 2 {
				return Outcome{}, errors.New("the page burst")
			}
			return Outcome{Came: Open}, nil
		}}}
	l := &Lab{Store: st, Build: "b"}
	came := func() string {
		var out []string
		for _, o := range Last(st).Came["a"] {
			out = append(out, o.Came)
		}
		return strings.Join(out, " ")
	}
	if err := l.Run(ctx, tests, Kept{}, func(Kept) {}); !errors.Is(err, context.Canceled) {
		t.Fatalf("the run stopped gave %v", err)
	}
	if got := came(); got != "gone failed" || Last(st).Left(tests) != 2 {
		t.Fatalf("a run stopped kept %q with %d left", got, Last(st).Left(tests))
	}
	tests[0].try = func(_ context.Context, _ *Lab, _ asked, c Case) (Outcome, error) {
		tried = append(tried, c.No)
		return Outcome{Came: Open}, nil
	}
	for i, want := range []struct {
		came  string
		tried []int
	}{{"gone failed open open", []int{2, 3, 3, 4}}, {"gone open open open", []int{2, 3, 3, 4, 2, 3, 4}}} {
		if got := len(Last(st).Before); got != 0 {
			t.Errorf("before run %d there are %d runs before it", i+1, got)
		}
		if err := l.Run(t.Context(), tests, Last(st), func(Kept) {}); err != nil {
			t.Fatal(err)
		}
		if got := came(); got != want.came || !slices.Equal(tried, want.tried) {
			t.Errorf("run %d kept %q and tried %v, want %q and %v", i+1, got, tried, want.came, want.tried)
		}
	}
	// The runs before the last stay beside it, the latest first, a few of them.
	if had := Last(st).Before; len(had) != 1 || had[0].Came["a"][1].Came != Failed {
		t.Errorf("beside the last run stand %+v", had)
	}
	for range 2 * keptBefore {
		if err := l.Run(t.Context(), tests, Last(st), func(Kept) {}); err != nil {
			t.Fatal(err)
		}
	}
	if had := Last(st).Before; len(had) != keptBefore || had[0].Before != nil {
		t.Errorf("after many runs %d are kept beside the last", len(had))
	}
}

// The last releases of the projects a search finds are offered beside them,
// since a figure may stand in one six releases back.
func TestTheReleasesOfAProjectAreOffered(t *testing.T) {
	t.Parallel()
	st, brief := opened(t)
	l := &Lab{Store: st, Model: model(`{"searches":[{"in":"repositories","words":"client"}]}`), Read: reader, GitHub: githubWith(t, func(path, _ string) string {
		if path == "/repos/example/client/releases" {
			return `[{"tag_name":"2.3.0"},{"tag_name":"2.0.0"}]`
		}
		return `{"items":[{"html_url":"https://github.com/example/client","full_name":"example/client"}]}`
	})}
	const old = "https://github.com/example/client/releases/tag/2.0.0"
	tests := []Test{{Key: "github", Cases: []Case{{No: 1, Brief: brief, Story: "s", Question: 2, Pages: []string{old}, Says: [][]string{{"1.8×"}}}}, try: searchGitHub}}
	if err := l.Run(t.Context(), tests, Kept{}, func(Kept) {}); err != nil {
		t.Fatal(err)
	}
	o := Last(st).Came["github"][0]
	if !o.Offered || len(o.Searches) != 2 || !slices.Contains(o.Searches[1].Gave, old) {
		t.Errorf("came to %+v", o)
	}
}

// An answer counts by what it says, as whole words, and by the page it is from:
// in the test of GitHub's search one research had already is not found there,
// and one from a page research would have left unread says so.
func TestWhatAnAnswerIsWorth(t *testing.T) {
	t.Parallel()
	const found, other = "https://github.com/example/client", "https://news.example/a"
	c := Case{Says: [][]string{{"2.1 TB"}, {"3 TB", "archive"}}}
	for _, w := range []struct {
		words, page string
		c           Case
		found       bool
		aside       bool
		want        string
	}{
		{"It takes 2.1 TB.", found, c, true, false, Right},
		{"It takes 2.1 TB.", found, c, true, true, Aside},
		{"It takes 2.1 TB.", other, c, true, true, Had},
		{"It takes 2.1 TB.", other, c, false, false, Right},
		{"It takes 12.1 TB.", found, c, true, false, Other},
		{"The archive takes 3 TB.", found, c, true, false, Right},
		{"The archive takes 2.3 TB.", found, c, true, false, Other},
		{"The node takes 3 TB.", found, c, true, false, Other},
		{"It takes 2.1 TB.", found, Case{}, true, false, Guess},
		{"It takes 2.1 TB.", other, Case{}, true, false, Had},
	} {
		if got := w.c.judge([]Said{{w.words, w.page}}, []Page{{Link: found, Aside: w.aside}}, w.found); got != w.want {
			t.Errorf("%q of %s is %s, want %s", w.words, w.page, got, w.want)
		}
	}
}

// Every known answer is told from a sentence that only sounds like it.
func TestAWrongAnswerIsNotFound(t *testing.T) {
	t.Parallel()
	said := map[int][2]string{
		5:  {"Until the switch a node applies every block to both trees.", "The migration rebuilds both trees offline on a second machine."},
		6:  {"The tree becomes canonical with a hard fork.", "A hard fork is planned for next year."},
		12: {"The transfer costs 516,808 gas.", "The transfer costs 1,516,808 gas."},
		14: {"Smart Collateral earns the fees of the DEX pool too.", "Isolated pools split the liquidity of a market."},
		20: {"A safe build proves 1.4 times slower.", "The compiler checks each step three times."},
		21: {"Both builds give the same proof, byte for byte.", "The proof is 180 bytes smaller."},
		28: {"The call costs 311,721 gas.", "A transfer costs 21,000 gas."},
		29: {"The proof is ready after 87.4 seconds.", "The model has 187.4 MB."},
		36: {"The EIP needs a fork.", "The EIP was put forward for the fork."},
		37: {"The tail that missed the limit of 3 seconds got smaller.", "A slot may last 3 seconds one day."},
		39: {"The router at 0xEE030ec6F4307411607E55aCD08e628Ae6655B86 was used.", "The router at 0xEE030ec6 was used."},
		51: {"Teku 26.12.1 has the rule.", "A developer of Teku wrote the EIP."},
		9:  {"It lies between MIN_ACTIVATION_BALANCE and MAX_EFFECTIVE_BALANCE_ELECTRA.", "The default is 2,048 ETH."},
		16: {"The signature takes 6,772 bytes.", "It takes 16,772 bytes."},
		17: {"The hash of the transaction omitted l1TxOrigin.", "The first transaction of each block has a hash."},
		43: {"GPT 6.3 Astra leads before Claude Fable 5.2.", "Claude wrote parts of the code."},
		46: {"Blocks are processed 1.80× as fast.", "The archive takes 1.8 TB."},
		47: {"The archive takes 2.1 TB.", "The rescue was outbid, and the ledger grows to 23.43 TB."},
		50: {"With only one sequencer censorship can be very effective.", "The sequencer was down for two hours."},
	}
	for _, test := range Tests {
		for _, c := range test.Cases {
			if len(c.Says) == 0 {
				continue
			}
			for i, want := range []string{Right, Other} {
				if got := c.judge([]Said{{Words: said[c.No][i]}}, nil, false); got != want {
					t.Errorf("case %d: %q is %s, want %s", c.No, said[c.No][i], got, want)
				}
			}
		}
	}
}

// The page of an answer is known at every address it has.
func TestAPageIsKnownAtEveryAddress(t *testing.T) {
	t.Parallel()
	for _, same := range [][2]string{
		{"https://eips.ethereum.org/EIPS/eip-8148", "https://github.com/ethereum/EIPs/blob/0a1b2c/EIPS/eip-8148.md"},
		{"https://github.com/NethermindEth/docs/blob/main/docs/a.md", "https://github.com/nethermindeth/docs/blob/0a1b2c/docs/a.md"},
		{"https://github.com/quantstamp/l2-security-framework", "https://github.com/quantstamp/l2-security-framework/blob/0a1b2c/README.md"},
	} {
		if !(Case{Pages: same[:1]}).known(same[1]) {
			t.Errorf("%s is not known as %s", same[1], same[0])
		}
	}
	if (Case{Pages: []string{"https://github.com/a/b"}}).known("https://github.com/a/b/blob/x/docs/README.md") {
		t.Error("another README of a repository is known as its page")
	}
}
