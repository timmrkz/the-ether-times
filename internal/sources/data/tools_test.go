package data

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

func toolNamed(t *testing.T, a *apis, name string, now time.Time) Tool {
	t.Helper()
	all := toolsOf(breakdownClient(a), someNames(t), func() time.Time { return now })
	i := slices.IndexFunc(all, func(x Tool) bool { return x.Name == name })
	if i < 0 {
		t.Fatalf("there is no tool %q", name)
	}
	return all[i]
}

// A chain a story names is asked for its transactions with no finding of a
// dashboard anywhere, and the last day, which is not over, is left out.
func TestAnyStoryCanAskForAChainsTransactions(t *testing.T) {
	t.Parallel()
	a := serve(t)
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	got := toolNamed(t, a, "transactions of a chain", now).Ask(t.Context(), Question{About: Thing{Chain, "ethereum", "Ethereum"}})
	if got.Outcome != Said || len(got.Says) != 2 {
		t.Fatalf("it said %+v", got)
	}
	s := got.Says[0]
	if !strings.HasPrefix(s.Text, "Weekly transactions on Ethereum: ") || !strings.Contains(s.Text, "in the 7 days to 11 December 2026") ||
		s.By != "growthepie" || !s.Day.Equal(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)) || s.URL == "" {
		t.Errorf("it said %+v", s)
	}
}

// A source that knows no such thing says there is nothing, and one that did not
// answer says nothing of that, so what is learned from tools never learns from
// a site that was down.
func TestAToolThatWasRefusedIsNotOneWithNothingToSay(t *testing.T) {
	t.Parallel()
	about := Thing{App, "aave", "Aave"}
	address := protocolAddress("dexs", "aave")
	for status, want := range map[int]string{http.StatusBadRequest: Nothing, http.StatusForbidden: Nothing, http.StatusInternalServerError: NotRead, http.StatusTooManyRequests: NotRead} {
		a := serve(t)
		a.broken = map[string]int{address: status}
		got := toolNamed(t, a, "trades on an app", time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)).Ask(t.Context(), Question{About: about})
		if got.Outcome != want || (got.Why != "") != (want == NotRead) || got.Says != nil {
			t.Errorf("after %d it said %+v, want %q", status, got, want)
		}
	}
}

// What a number says stands by itself: how much, of when, against when, how it
// got there, and how it stood on the day the question begins.
func TestANumberIsToldWithItsDays(t *testing.T) {
	t.Parallel()
	first := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	days := make([]float64, 58)
	for i := range days {
		days[i] = 1_000_000
	}
	days[55] = 5_000_000 // 26 December
	now := time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)
	s := store.Series{Unit: Count, First: first, Values: days}
	k := growthepieKinds["txcount"]
	about := Thing{Chain, "ink", "Ink"}
	texts := func(a Answer) string {
		var out []string
		for _, s := range a.Says {
			out = append(out, s.Text)
			keptApart(t, s.Text, s.Numbers)
		}
		return strings.Join(out, "\n")
	}
	got := numberSaid(k, Question{About: about, From: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}, s, "growthepie", now)
	want := `Weekly transactions on Ink: 11 million in the 7 days to 28 December 2026, against 7 million a week before, +57 %. One day made most of this rise: 26 December 2026, with 5 million, against 1 million on a usual day of the four weeks before. With a usual day in its place there would be no change.
Weekly transactions on Ink went from 7 million in the 7 days to 1 December 2026 to 11 million in the 7 days to 28 December 2026, +57 %.
Transactions on Ink: 1 million on 28 December 2026 alone, against 1 million on a usual day of the four weeks before.`
	if texts(got) != want {
		t.Errorf("it said\n%s\nwant\n%s", texts(got), want)
	}
	// A question about days gone by is answered as of then.
	got = numberSaid(k, Question{About: about, To: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)}, s, "growthepie", now)
	if !strings.HasPrefix(texts(got), "Weekly transactions on Ink: 7 million in the 7 days to 20 December 2026, against 7 million a week before, +0 %.\n") {
		t.Errorf("it said %s", texts(got))
	}
	// A chart that stopped is no answer about today.
	if got := numberSaid(k, Question{About: about}, s, "growthepie", now.AddDate(0, 0, 5)); got.Outcome != Nothing {
		t.Errorf("a chart that stopped said %+v", got)
	}
}

// What is locked in a project is the sum of its parts, and it is known of today
// alone.
func TestWhatIsLockedInAnApp(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)
	locked := toolNamed(t, serve(t), "value locked in an app", now)
	got := locked.Ask(t.Context(), Question{About: Thing{App, "aave", "Aave"}})
	if want := "Value locked in Aave on every chain it runs on: $14.1 billion on 29 December 2026, against $13.5 billion a week before, +4 %, and $16 billion a month before, -12 %."; got.Outcome != Said || got.Says[0].Text != want {
		t.Errorf("it said %+v, want %q", got, want)
	}
	keptApart(t, got.Says[0].Text, got.Says[0].Numbers)
	if got := locked.Ask(t.Context(), Question{About: Thing{App, "aave", "Aave"}, To: now.AddDate(0, 0, -9)}); got.Outcome != NotRead {
		t.Errorf("of a day gone by it said %+v", got)
	}
	if got := locked.Ask(t.Context(), Question{About: Thing{App, "foundation", "Foundation"}}); got.Outcome != Nothing {
		t.Errorf("of an app that locks nothing it said %+v", got)
	}
}

// Every tool says what it can answer, in a sentence of its own, and can be asked
// about anything of its kind without falling over.
func TestEveryToolSaysWhatItAnswers(t *testing.T) {
	t.Parallel()
	a := serve(t)
	seen := map[string]bool{}
	for _, tool := range toolsOf(breakdownClient(a), someNames(t), func() time.Time { return time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC) }) {
		if !slices.Contains([]string{Chain, App, Transaction, Address}, tool.Of) || !strings.HasSuffix(tool.Answers, ".") || seen[tool.Name] || seen[tool.Answers] {
			t.Errorf("the tool %+v", tool)
		}
		seen[tool.Name], seen[tool.Answers] = true, true
		for _, key := range []string{"fraxtal", "compound-v3", "../x", ""} {
			got := tool.Ask(t.Context(), Question{About: Thing{tool.Of, key, "X"}})
			if (got.Outcome == Said) != (len(got.Says) > 0) || got.Outcome == NotRead && got.Why == "" {
				t.Errorf("%s of %q said %+v", tool.Name, key, got)
			}
		}
	}
}

// What a tool said of a chain is held for an hour, so Research pressed again asks
// nobody, but for another day, and one that was not read is asked again.
func TestWhatAToolSaidIsHeldForAnHour(t *testing.T) {
	t.Parallel()
	a := serve(t)
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	calls := 0
	client := breakdownClient(a)
	next := client.Transport
	client.Transport = through(func(r *http.Request) (*http.Response, error) { calls++; return next.RoundTrip(r) })
	l := &Lookups{Client: client}
	ask := func(q Question) (Answer, int) {
		calls = 0
		q.About = Thing{Chain, "ethereum", "Ethereum"}
		all := l.Tools(someNames(t), func() time.Time { return now })
		got := all[slices.IndexFunc(all, func(x Tool) bool { return x.Name == "transactions of a chain" })].Ask(t.Context(), q)
		return got, calls
	}
	address := growthepieKinds["txcount"].address("ethereum")
	a.broken = map[string]int{address: http.StatusInternalServerError}
	if got, n := ask(Question{}); got.Outcome != NotRead || n == 0 {
		t.Fatalf("it said %+v after %d calls", got, n)
	}
	a.broken = nil
	first, n := ask(Question{})
	if first.Outcome != Said || n == 0 {
		t.Fatalf("it said %+v after %d calls", first, n)
	}
	if again, n := ask(Question{}); n != 0 || !reflect.DeepEqual(again.Says, first.Says) {
		t.Errorf("asked again it said %+v after %d calls", again, n)
	}
	if _, n := ask(Question{To: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)}); n == 0 {
		t.Error("another day was answered with today's")
	}
	now = now.Add(heardFor)
	if _, n := ask(Question{}); n == 0 {
		t.Error("it was held for longer than an hour")
	}
}

type through func(*http.Request) (*http.Response, error)

func (f through) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A tool is asked only of what it may have something of, by the lists the names are
// from. On 29 December 2026 research asked who had bought into Polymarket and
// Tether, neither a fund, and what is secured on Ethereum and the rent it paid,
// which growthepie counts of layer 2s alone: four of twelve lookups, each in the
// place of one that could have answered.
func TestAToolIsForWhatItMayHaveSomethingOf(t *testing.T) {
	t.Parallel()
	n, err := ReadNames([]byte(`{"chains":{
		"ethereum":{"name":"Ethereum","deployment":"PROD","supported_metrics":["txcount","fees"]},
		"arbitrum":{"name":"Arbitrum","deployment":"PROD","supported_metrics":["txcount","tvl","rent_paid"]},
		"new":{"name":"New","deployment":"PROD"}}}`), []byte(`{"protocols":[
		{"name":"Some Fund","category":"RWA","tvl":5000000},{"name":"Some Market","category":"Prediction Market","tvl":5000000},{"name":"Some Issuer","category":"Stablecoin Issuer"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	all := toolsOf(http.DefaultClient, n, func() time.Time { return time.Date(2026, 12, 29, 17, 0, 0, 0, time.UTC) })
	for tool, want := range map[string]string{
		"transactions of a chain":  "ethereum arbitrum new",
		"value secured on a chain": "arbitrum new",
		"rent a chain paid":        "arbitrum new",
		"what filled the blocks":   "ethereum",
		whoMovedTool:               "ethereum arbitrum new",
		"who bought into a fund":   "some-fund",
		"value locked in an app":   "some-fund some-market",
		"what an app is":           "some-fund some-market some-issuer",
	} {
		i := slices.IndexFunc(all, func(x Tool) bool { return x.Name == tool })
		var got []string
		for _, of := range []Thing{{Chain, "ethereum", ""}, {Chain, "arbitrum", ""}, {Chain, "new", ""}, {App, "some-fund", ""}, {App, "some-market", ""}, {App, "some-issuer", ""}} {
			if all[i].For(of) {
				got = append(got, of.Key)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s is for %q, want %q", tool, got, want)
		}
	}
}
