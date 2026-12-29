package data

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/engine/num"
)

// txcounts answers for the transactions of a chain, was a day up to the last
// week before end and is a day from then on.
func txcounts(t *testing.T, a *apis, chain string, end time.Time, was, is float64) {
	t.Helper()
	var rows [][]float64
	for i := range 60 {
		v := was
		if i >= 60-week {
			v = is
		}
		rows = append(rows, []float64{float64(end.AddDate(0, 0, i-59).UnixMilli()), v})
	}
	b, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	says := a.instead
	a.instead = func(address string) (int, string, bool) {
		if address == growthepieKinds["txcount"].address(chain) {
			return 0, `{"details":{"timeseries":{"daily":{"types":["unix","value"],"data":` + string(b) + `}}}}`, true
		}
		if says == nil {
			return 0, "", false
		}
		return says(address)
	}
}

// A story of the news that names a chain can ask who made its transactions rise,
// with no finding of a dashboard: the tool reads the move from the chain's own
// days. Where there was no move it says there is nothing, and reads no block.
func TestAnyStoryCanAskWhoMovedAChain(t *testing.T) {
	t.Parallel()
	end := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	bot := account("3", 1)
	c := madeUp{in: func(n int64, at time.Time) []madeTx {
		if at.Before(moveBegan) {
			return []madeTx{usual(n)}
		}
		return []madeTx{usual(n), {from: bot, to: account("b", 1), input: "0x"}}
	}}
	q := Question{About: Thing{Chain, "fraxtal", "Fraxtal"}}
	a := serveChain(t, c)
	txcounts(t, a, "fraxtal", end, 43_200, 86_400)
	got := toolNamed(t, a, "who moved a chain", end.Add(33*time.Hour)).Ask(t.Context(), q)
	if got.Outcome != Said || !strings.HasPrefix(got.Says[0].Text, "Fraxtal: ") || !strings.Contains(got.Says[0].Text, num.CutAddresses(bot)) || !got.Says[0].Day.Equal(end) {
		t.Errorf("it said %+v", got)
	}
	if busier := (Change{Of: []string{"", "fraxtal"}, Counts: []string{CountsTransactions}, Way: 1, Days: 7}); !got.Says[0].Change.Is(busier) {
		t.Errorf("it explains %+v, which is not %+v", got.Says[0].Change, busier)
	}
	a = serveChain(t, c)
	txcounts(t, a, "fraxtal", end, 43_200, 43_300)
	got = toolNamed(t, a, "who moved a chain", end.Add(33*time.Hour)).Ask(t.Context(), q)
	if got.Outcome != Nothing || len(a.asked) != 1 {
		t.Errorf("of a chain that did not move it said %+v after %q", got, a.asked)
	}
}

// A transaction and an address a story names are asked about like a chain is, one
// at a time, and nodes that give nothing are not taken for a chain with nothing.
func TestAnyStoryCanAskWhatItNamesOnTheChain(t *testing.T) {
	t.Parallel()
	thief, victim := account("a", 1), account("a", 3)
	l := ledger{moves: []ledgerMove{{at: inDecember(9, 10), tx: ledgerTx(1), by: victim, coin: 1, from: victim, to: thief, much: 2_600_000}}}
	words := "It went to " + thief + " in https://etherscan.io/tx/" + ledgerTx(1)
	about := Names{}.In(words)
	if len(about) != 2 || about[0].Kind != Transaction && about[1].Kind != Transaction {
		t.Fatalf("the words name %+v", about)
	}
	now := func() time.Time { return inDecember(28, 12) }
	ask := func(l ledger, of Thing) Answer {
		all := toolsOf(l.serve(t), Names{}, now)
		i := slices.IndexFunc(all, func(x Tool) bool { return x.Of == of.Kind })
		return all[i].Ask(t.Context(), Question{Words: words, About: of, From: inDecember(1, 0)})
	}
	for _, of := range about {
		got := ask(l, of)
		if got.Outcome != Said || !strings.Contains(got.Says[0].Text, "2.6 million USDC") || !strings.HasPrefix(got.Says[0].URL, "https://etherscan.io/") {
			t.Errorf("of %+v it said %+v", of, got)
		}
		l := l
		l.silent = "busy"
		if got := ask(l, of); of.Kind == Address && (got.Outcome != NotRead || got.Why == "") {
			t.Errorf("of %+v a node that is busy said %+v", of, got)
		}
	}
	if got := ask(l, Thing{Address, "ethereum/" + account("a", 8), "x"}); got.Outcome != Nothing {
		t.Errorf("of an address that got nothing it said %+v", got)
	}
}
