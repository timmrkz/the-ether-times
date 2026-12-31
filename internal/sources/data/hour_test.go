package data

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// hoursTo28 is the hours from the 14 December 2026 to the 28th, each as many as in
// gives of it.
func hoursTo28(in func(t time.Time) float64) []point {
	var out []point
	for t := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC); t.Before(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)); t = t.Add(time.Hour) {
		out = append(out, point{t, in(t)})
	}
	return out
}

// The hour a chain's number jumped is found where one made the change, and
// neither the busy hours of every day, nor a rise bit by bit, nor a jump that
// made little of the change or was over soon is taken for one.
func TestTheHourAMoveBeganIsFound(t *testing.T) {
	t.Parallel()
	hour := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.UTC) }
	from := func(at time.Time, before, after float64) func(time.Time) float64 {
		return func(t time.Time) float64 {
			if t.Before(at) {
				return before
			}
			return after
		}
	}
	// The week to 27 December against the one before it.
	week := windows{now: hour(21, 0), before: hour(14, 0), long: 7 * 24 * time.Hour, change: 1}
	for _, tc := range []struct {
		name  string
		in    func(time.Time) float64
		w     windows
		up    bool
		began time.Time
		// days is how many days before it is held against.
		days   int
		change float64
	}{
		{"a rise that stayed", from(hour(23, 9), 1000, 3000), week, true, hour(23, 9), 5, 2},
		{"a fall that stayed", from(hour(23, 9), 3000, 1000), windows{now: week.now, before: week.before, long: week.long, change: -0.5}, false, hour(23, 9), 5, -2. / 3},
		{"one day", from(hour(23, 9), 1000, 3000), windows{now: hour(23, 0), before: hour(16, 0), long: 24 * time.Hour, change: 1}, true, hour(23, 9), 1, 2},
		{"in the last hours before the day", from(hour(22, 20), 1000, 3000), windows{now: hour(23, 0), before: hour(16, 0), long: 24 * time.Hour, change: 2}, true, hour(22, 20), 2, 2},
		{"busy hours of every day", func(t time.Time) float64 {
			if t.Hour() >= 12 {
				return 3000
			}
			return 1000
		}, week, true, time.Time{}, 0, 0},
		{"bit by bit", func(t time.Time) float64 { return 1000 + 10*t.Sub(hour(14, 0)).Hours() }, week, true, time.Time{}, 0, 0},
		{"over after six hours", func(t time.Time) float64 {
			if t.Before(hour(23, 9)) || !t.Before(hour(23, 15)) {
				return 1000
			}
			return 5000
		}, week, true, time.Time{}, 0, 0},
		{"the other way", from(hour(23, 9), 3000, 1000), week, true, time.Time{}, 0, 0},
		{"after the days of the finding", from(hour(23, 9), 1000, 3000), windows{now: hour(15, 0), before: hour(8, 0), long: 7 * 24 * time.Hour, change: 1}, true, time.Time{}, 0, 0},
	} {
		w, ok := jumpIn(hoursTo28(tc.in), tc.w, tc.up)
		if ok == tc.began.IsZero() || !w.now.Equal(tc.began) && ok {
			t.Errorf("%s: it began at %v, %v, want %v", tc.name, w.now, ok, tc.began)
			continue
		}
		end := tc.w.now.Add(tc.w.long)
		if want := (windows{now: tc.began, before: tc.began.AddDate(0, 0, -tc.days), long: end.Sub(tc.began), change: w.change, by: w.by, cut: true}); ok && (w != want || w.change-tc.change > 1e-9 || tc.change-w.change > 1e-9) {
			t.Errorf("%s: reads %+v, want %+v with a change of %v", tc.name, w, want, tc.change)
		}
	}
	if w, _ := jumpIn(hoursTo28(from(hour(23, 9), 1000, 3000)), week, true); w.by != 111*2000 {
		t.Errorf("it rose by %v, want 111 hours of 2,000 more", w.by)
	}
	gap := hoursTo28(from(hour(23, 9), 1000, 3000))
	if w, ok := jumpIn(append(gap[:9*24], gap[10*24:]...), week, true); ok {
		t.Errorf("with the day of the jump missing it began at %v", w.now)
	}
}

// Ink's hours as growthepie gave them on 28 December 2026: the week to the 27th
// was up 106 %, and most of it began on the 22nd at 06:00 UTC.
func TestTheHourInkRoseIsReadFromGrowthepie(t *testing.T) {
	t.Parallel()
	doc, err := testdata.ReadFile("testdata/growthepie-txcount-ink-hours.json")
	if err != nil {
		t.Fatal(err)
	}
	_, hours, err := countsOf(func(address string) ([]byte, error) {
		if address != "https://api.growthepie.com/v1/metrics/chains/ink/txcount.json" {
			t.Errorf("it asked %s", address)
		}
		return doc, nil
	}, "ink")
	if err != nil {
		t.Fatal(err)
	}
	it := store.Item{Title: "Weekly transactions on Ink up 106 % in a week", At: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)}
	w, ok := jumpIn(hours, windowsOf(askedOf(it), Course{}), true)
	if want := time.Date(2026, 12, 22, 6, 0, 0, 0, time.UTC); !ok || !w.now.Equal(want) {
		t.Errorf("it began at %v, %v, want %v", w.now, ok, want)
	}
	if before := time.Date(2026, 12, 16, 6, 0, 0, 0, time.UTC); w.long != 138*time.Hour || !w.before.Equal(before) || math.Round(100*w.change) != 97 {
		t.Errorf("it is read as %+v, want 138 hours up 97 %% on those from %v", w, before)
	}
}

// readHours is what Breakdown says of Fraxtal's rise of the week to 17 December
// where growthepie has it jump from the hour on.
func readHours(t *testing.T, c madeUp, jump time.Time) Behind {
	t.Helper()
	a := serveChain(t, c)
	says := a.instead
	a.instead = func(address string) (int, string, bool) {
		if address != "https://api.growthepie.com/v1/metrics/chains/fraxtal/txcount.json" {
			return says(address)
		}
		var rows [][]float64
		for h := jump.AddDate(0, 0, -10); h.Before(madeNewest); h = h.Add(time.Hour) {
			many := 1800.
			if !h.Before(jump) {
				many = 5400
			}
			rows = append(rows, []float64{float64(h.UnixMilli()), many})
		}
		b, err := json.Marshal(rows)
		if err != nil {
			t.Error(err)
		}
		return 0, `{"details":{"timeseries":{"hourly":{"types":["unix","value"],"data":` + string(b) + `}}}}`, true
	}
	it := store.Item{Kind: "finding", Place: "txcount/fraxtal", URL: "https://www.growthepie.com/fundamentals/transaction-count", Title: "Weekly transactions on Fraxtal up 100 % in a week", At: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}
	return breakdownOf(context.Background(), breakdownClient(a), it, askedOn)
}

// The blocks from the hour a rise began say which contract appeared and since
// when it is there, though no source has a name for it, and how few accounts made
// all of it: that is who a draft can tell.
func TestWhatAppearedSinceTheHourIsSaid(t *testing.T) {
	t.Parallel()
	jump := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	from := func(added func(n int64) []madeTx) func(int64, time.Time) []madeTx {
		return func(n int64, at time.Time) []madeTx {
			if at.Before(jump) {
				return []madeTx{usual(n)}
			}
			return append([]madeTx{usual(n)}, added(n)...)
		}
	}
	two := from(func(n int64) []madeTx {
		return []madeTx{{from: account("3", n), to: account("b", 2), input: "0x33334444"}, {from: account("3", n), to: account("b", 3), input: "0x33334444"}}
	})
	// crowd is a rise few accounts made a small part of, or many all of.
	crowd := func(accounts, part int64) madeUp {
		return madeUp{in: from(func(n int64) []madeTx {
			txs := []madeTx{{from: account("a", n%accounts), to: account("4", n), input: "0x33334444"}}
			for i := range part {
				txs = append(txs, madeTx{from: account("5", 10*n+i), to: account("6", 10*n+i), input: "0x33334444"})
			}
			return txs
		})}
	}
	b2, b3 := account("b", 2), account("b", 3)
	fresh := map[string]time.Time{account("a", 0): jump.Add(time.Hour), account("a", 1): jump.Add(48 * time.Hour), account("a", 2): jump.AddDate(0, 0, -4)}
	const began = " of the rise that began on 14 December at about 09:00 UTC"
	for _, tc := range []struct {
		name      string
		chain     madeUp
		want, not string
	}{
		{"made since", madeUp{in: two, since: map[string]time.Time{b2: jump.Add(30 * time.Minute), b3: jump.Add(50 * time.Hour)}},
			" transactions, nearly all" + began + ", went to 2 contracts, 0xb000…0002 and 0xb000…0003. Nearly none of them moved a token. Each contract was made on 14 December or later.", "together"},
		{"of two ages", madeUp{in: two, since: map[string]time.Time{b2: jump.AddDate(0, 0, -3), b3: jump.Add(time.Hour)}},
			began + ", went to the contract 0xb000…0002. Nearly none of them moved a token. The contract was made on 7 December or later.", "2 contracts"},
		{"older than a month", madeUp{in: two, since: map[string]time.Time{b2: jump.AddDate(0, 0, -40), b3: jump.AddDate(0, 0, -20)}},
			began + ", went to the contract 0xb000…0003. Nearly none of them moved a token. The contract was made on 14 November or later.", "0002. Nearly none of them moved a token. The contract"},
		{"a node that forgets", madeUp{in: two, since: map[string]time.Time{b2: jump}, forgets: true},
			began + ", went to the contract 0xb000…0002. Nearly none of them moved a token.", "made on"},
		{"one that is no contract", madeUp{in: from(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("e", 1), input: "0x33334444", moves: [][2]string{{account("d", n), account("e", 5)}}}}
		})}, began + ", went to the address 0xe000…0001. Most of them moved frxUSD.", "contract"},
		{"one account", madeUp{in: from(func(n int64) []madeTx {
			return []madeTx{{from: account("a", 1), to: b2, input: "0x33334444"}}
		}), since: map[string]time.Time{b2: jump.Add(time.Hour)}}, "0xb000…0002. Nearly all of them came from one account, 0xa000…0001. Nearly none of them moved a token. The contract was made on 14 December or later.", "The account"},
		// Four of five calls of the contract came from it, so the contract's line
		// does not name it, and its own does.
		{"most of the calls from one account", madeUp{in: from(func(n int64) []madeTx {
			one := madeTx{from: account("a", 1), to: b2, input: "0x33334444"}
			if n%5 == 0 {
				one.from = account("3", n)
			}
			return []madeTx{one}
		}), since: map[string]time.Time{b2: jump.Add(time.Hour)}}, "The account 0xa000…0001 sent about ", "came from one"},
		{"one that sends and is sent", madeUp{in: from(func(n int64) []madeTx {
			return []madeTx{{from: account("a", 2), to: account("a", 2), input: "0x33334444", moves: [][2]string{{account("d", n), account("e", 5)}}}}
		}), since: map[string]time.Time{account("a", 2): jump.Add(time.Hour)}}, began + ". It sent its first transaction on 14 December or later. It gathered tokens from many addresses into one, 0xe000…0005.", "went to"},
		{"one of no known age and little of it", madeUp{in: from(func(n int64) []madeTx {
			txs := []madeTx{{from: account("a", n), to: account("b", 9), input: "0x33334444"}}
			for i := range int64(4) {
				txs = append(txs, madeTx{from: account("5", 10*n+i), to: account("6", 10*n+i), input: "0x33334444"})
			}
			return txs
		}), forgets: true}, "", "0xb000"},
		{"a few accounts", withSince(crowd(3, 0), fresh),
			"3 accounts together sent about 160k transactions, nearly all" + began + ". Nearly none of them moved a token. 2 of the accounts sent their first transaction on 14 December or later.", "The account"},
		{"a few accounts on a node that forgets", withForgets(crowd(3, 0)), "3 accounts together sent ", "first transaction"},
		{"a few accounts there for long", crowd(3, 0), "3 accounts together sent ", "first transaction"},
		{"a few that made little of it", crowd(3, 4), "", "together"},
		{"more than a few", crowd(fewMost+5, 0), "", "together"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := readHours(t, tc.chain, jump)
			if b.Senders != "read, from the hour it began" || !strings.Contains(b.Who, tc.want) || (tc.want == "") != (b.Who == "") || strings.Contains(b.Who, tc.not) {
				t.Errorf("it ended %q, nobody %q, want %q without %q, and says\n%s", b.Senders, b.Nobody, tc.want, tc.not, b.Who)
			}
			const page = "The rise began on 14 December 2026 at about 09:00 UTC. This is about the time from then on, held against as long before it. Fraxtal had about "
			if !strings.HasPrefix(b.Pages[0].Text, page) {
				t.Errorf("the page begins otherwise:\n%s", b.Pages[0].Text)
			}
		})
	}
}

func withSince(c madeUp, since map[string]time.Time) madeUp { c.since = since; return c }
func withForgets(c madeUp) madeUp                           { c.forgets = true; return c }

// How many an account sent is the chain's own count where the node has it, and
// what the blocks read gave where it does not.
func TestAnAccountsTransactionsAreCountedByTheChain(t *testing.T) {
	t.Parallel()
	a, b, c := account("a", 1), account("a", 2), account("a", 3)
	sampled := []part{{address: a, before: 100, now: 4200}, {address: b, before: 0, now: 3000}, {address: c, before: 10, now: 2000}}
	w := windows{edges: [4]int64{301, 401, 101, 201}}
	// counts is each account's at the block before each of the edges.
	counts := map[string]map[string]string{
		a: {"0x64": "0x5", "0xc8": "0x215", "0x12c": "0x215", "0x190": "0x1fef"},
		b: {"0x64": "0x7", "0xc8": "0x7", "0x12c": "0x7", "0x190": "0x7"},
		c: {"0x64": "0x0", "0xc8": "0x3e8", "0x12c": "0x3e8", "0x190": "0x3e9"},
	}
	for _, tc := range []struct {
		name    string
		forgets string
		w       windows
		want    []part
		asked   int
	}{
		{"counted", "", w, []part{{address: a, before: 528, now: 7642}, {address: b, before: 0, now: 3000}}, 12},
		{"a node that forgets", "0x64", w, sampled, 3},
		{"a node that answers in part", "0x190", w, sampled, 12},
		{"no blocks known", "", windows{}, sampled, 0},
	} {
		var asked atomic.Int64
		got := chainReader{ask: func(_ string, params []string) []json.RawMessage {
			out := make([]json.RawMessage, len(params))
			for i, p := range params {
				asked.Add(1)
				var of [2]string
				if err := json.Unmarshal([]byte(p), &of); err != nil {
					t.Error(err)
				}
				if of[1] != tc.forgets {
					out[i] = json.RawMessage(`"` + counts[of[0]][of[1]] + `"`)
				}
			}
			return out
		}}.exactly(tc.w, sampled)
		if !slices.Equal(got, tc.want) || int(asked.Load()) != tc.asked {
			t.Errorf("%s: %+v after %d questions, want %+v after %d", tc.name, got, asked.Load(), tc.want, tc.asked)
		}
	}
}

// What the number itself moved by is counted by growthepie, where it has every
// one of the days.
func TestWhatTheNumberMovedByIsGrowthepies(t *testing.T) {
	t.Parallel()
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	var days []point
	for d := 1; d <= 27; d++ {
		days = append(days, point{day(d), float64(100 * d)})
	}
	for _, tc := range []struct {
		name string
		w    windows
		want float64
	}{
		{"a week", windows{now: day(21), before: day(14), long: 7 * 24 * time.Hour}, 4900},
		{"a day", windows{now: day(21), before: day(14), long: 24 * time.Hour}, 700},
		{"a fall", windows{now: day(14), before: day(21), long: 24 * time.Hour}, 700},
		{"days it does not have", windows{now: day(22), before: day(15), long: 7 * 24 * time.Hour}, 0},
	} {
		if got := movedBy(days, tc.w); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A fall says who was gone, and not how old they were.
func TestAFallSaysNoAge(t *testing.T) {
	t.Parallel()
	b2 := account("b", 2)
	w := windows{now: moveBegan, long: time.Hour}
	got := chainReader{ask: func(method string, params []string) []json.RawMessage {
		if len(params) != 1 {
			t.Errorf("it asked %s of %q, want only whether it is there now", method, params)
		}
		return []json.RawMessage{json.RawMessage(`"0x60"`)}
	}}.seenOf(w, sampled{}, false, []part{{address: b2}}, nil)
	if k := got[b2]; k == nil || *k != (seen{code: true}) {
		t.Errorf("it is known as %+v", k)
	}
}

// Code that hands an account to a contract makes no contract of it, and no node
// that says something else says anything.
func TestAnAccountHandedToAContractIsNone(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string][2]bool{
		`"0x"`:     {false, true},
		`"0x0"`:    {false, true},
		`"0x6080"`: {true, true},
		`"0xef0100` + strings.Repeat("aB", 20) + `"`:   {false, true},
		`"0xef0100` + strings.Repeat("ab", 20) + `00"`: {true, true},
		`null`: {false, false},
		`12`:   {false, false},
		`"no"`: {false, false},
	} {
		if there, ok := wasThere(json.RawMessage(raw)); there != want[0] || ok != want[1] {
			t.Errorf("%s: there %v, ok %v, want %v", raw, there, ok, want)
		}
	}
}

// One of the few accounts is told alone only where it made half of the change,
// and one that rose by more than the whole chain is told beside that.
func TestOneOfTheFewIsToldWithThem(t *testing.T) {
	t.Parallel()
	const few = "3 accounts together sent about 900 transactions, nearly all of the rise."
	m := said{thing: "transactions", moved: "rise", more: "more", by: 1000}
	for _, tc := range []struct {
		name  string
		first float64
		moved []string
		want  string
	}{
		{"a part", 190, []string{"It gathered tokens.", "It handed out tokens."}, few + " One of them, 0xa000…0001, sent about 190 transactions. It gathered tokens."},
		{"the second alone is known", 190, []string{"", "It handed out tokens."}, few + " One of them, 0xa000…0002, sent about 100 transactions. It handed out tokens."},
		{"most of it", 600, []string{"It gathered tokens.", ""}, few + "\nThe account 0xa000…0001 sent about 600 transactions, about 60 % of the rise. It gathered tokens."},
		{"nothing known", 190, []string{"", ""}, few},
		{"more than the chain", 2000, []string{"It gathered tokens.", ""}, few + "\nThe account 0xa000…0001 sent about 2,000 transactions, a larger rise than the whole chain's of about 1,000. It gathered tokens."},
	} {
		if got := whoSaid(calledNames{}, sampled{}, m, nil, []part{{address: account("a", 1), now: tc.first}, {address: account("a", 2), now: 100}}, tc.moved, few, nil); got != tc.want {
			t.Errorf("%s: it says %q, want %q", tc.name, got, tc.want)
		}
	}
}

// What came of the transactions is said of contracts told together only where it
// is true of each.
func TestWhatCameOfTwoIsSaidOnlyWhereItIsOfBoth(t *testing.T) {
	t.Parallel()
	a, b := part{address: account("b", 2), now: 600, share: 0.6}, part{address: account("b", 3), now: 400, share: 0.4}
	for other, want := range map[string]bool{"Most of them failed.": true, "Most of them moved frxUSD.": false, "": false} {
		known := map[string]*seen{
			a.address: {since: "14 December", did: "Most of them failed.", code: true},
			b.address: {since: "14 December", did: other, code: true},
		}
		got := whoSaid(calledNames{}, sampled{}, said{thing: "transactions", moved: "rise", more: "more", by: 1000}, []part{a, b}, nil, nil, "", known)
		if !strings.Contains(got, "2 contracts, 0xb000…0002 and 0xb000…0003.") || strings.Contains(got, "failed") != want {
			t.Errorf("beside %q it says %q", other, got)
		}
	}
}

// What most of one's transactions came to is said, and nothing where no one
// thing did or few were looked up.
func TestWhatCameOfThemIsSaid(t *testing.T) {
	t.Parallel()
	const swap = "0xc42079f94a6350d7e6235f29174924f928cc2ac818eb64fed8004e115fbcca67"
	log := func(topics ...string) string {
		return `{"address":"` + account("c", 7) + `","topics":["` + strings.Join(topics, `","`) + `"]}`
	}
	one := "0x" + strings.Repeat("0", 63) + "1"
	moved := log(transferEvent, one, one)
	for _, tc := range []struct {
		name  string
		most  string
		rest  string
		every int
		txs   int
		want  string
	}{
		{"failed", `{"status":"0x0"}`, `{"status":"0x1","logs":[` + moved + `]}`, 3, 60, "Most of them failed."},
		{"half failed", `{"status":"0x0"}`, `{"status":"0x1","logs":[` + moved + `]}`, 2, 60, ""},
		{"to no end", `{"status":"0x1"}`, `{"status":"0x1","logs":[` + moved + `]}`, 20, 60, "Nearly none of them moved a token."},
		{"some to no end", `{"status":"0x1"}`, `{"status":"0x1","logs":[` + moved + `]}`, 3, 60, ""},
		{"traded", `{"status":"0x1","logs":[` + moved + `,` + log(swap) + `]}`, `{"status":"0x0"}`, 3, 60, "Most of them traded on an exchange, in frxUSD."},
		{"moved", `{"status":"0x1","logs":[` + moved + `]}`, `{"status":"0x0"}`, 3, 60, "Most of them moved frxUSD."},
		{"moved one of two tokens", `{"status":"0x1","logs":[` + moved + `]}`, `{"status":"0x1","logs":[` + strings.ReplaceAll(moved, account("c", 7), account("c", 8)) + `]}`, 2, 60, "Most of them moved tokens."},
		{"few", `{"status":"0x0"}`, `{"status":"0x0"}`, 2, 19, ""},
	} {
		ask := func(_ string, params []string) []json.RawMessage {
			out := make([]json.RawMessage, len(params))
			for i, p := range params {
				var n int
				if _, err := fmt.Sscanf(p, `["0x%x"]`, &n); err != nil {
					t.Error(err)
				}
				if out[i] = json.RawMessage(tc.most); n%tc.every == 0 {
					out[i] = json.RawMessage(tc.rest)
				}
			}
			return out
		}
		get := func(address string) ([]byte, error) {
			if strings.HasPrefix(address, llamaPrices) {
				return []byte(`{"coins":{"fraxtal:` + account("c", 7) + `":{"symbol":"frxUSD"}}}`), nil
			}
			return []byte(`{"ok":true,"result":{"event":{"` + swap + `":[{"name":"Swap(address)","hasVerifiedContract":true}],"` + transferEvent + `":[{"name":"Transfer(address,address,uint256)","hasVerifiedContract":true}]}}}`), nil
		}
		var txs []sent
		for i := range tc.txs {
			txs = append(txs, sent{Hash: fmt.Sprintf("0x%064x", i+1), Input: "0x33334444", Value: "0x0"})
		}
		if got := (chainReader{get: get, receipts: ask, c: chainNodes["fraxtal"]}).cameOfThem(txs); got != tc.want {
			t.Errorf("%s: it says %q, want %q", tc.name, got, tc.want)
		}
	}
}
