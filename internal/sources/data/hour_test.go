package data

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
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
	week := windows{hour(21, 0), hour(14, 0), 7 * 24 * time.Hour, 1}
	for _, tc := range []struct {
		name   string
		in     func(time.Time) float64
		w      windows
		up     bool
		began  time.Time
		change float64
	}{
		{"a rise that stayed", from(hour(23, 9), 1000, 3000), week, true, hour(23, 9), 2},
		{"a fall that stayed", from(hour(23, 9), 3000, 1000), windows{week.now, week.before, week.long, -0.5}, false, hour(23, 9), -2. / 3},
		{"one day", from(hour(23, 9), 1000, 3000), windows{hour(23, 0), hour(16, 0), 24 * time.Hour, 1}, true, hour(23, 9), 2},
		{"in the last hours before the day", from(hour(22, 20), 1000, 3000), windows{hour(23, 0), hour(16, 0), 24 * time.Hour, 2}, true, hour(22, 20), 2},
		{"busy hours of every day", func(t time.Time) float64 {
			if t.Hour() >= 12 {
				return 3000
			}
			return 1000
		}, week, true, time.Time{}, 0},
		{"bit by bit", func(t time.Time) float64 { return 1000 + 10*t.Sub(hour(14, 0)).Hours() }, week, true, time.Time{}, 0},
		{"over after six hours", func(t time.Time) float64 {
			if t.Before(hour(23, 9)) || !t.Before(hour(23, 15)) {
				return 1000
			}
			return 5000
		}, week, true, time.Time{}, 0},
		{"the other way", from(hour(23, 9), 3000, 1000), week, true, time.Time{}, 0},
		{"after the days of the finding", from(hour(23, 9), 1000, 3000), windows{hour(15, 0), hour(8, 0), 7 * 24 * time.Hour, 1}, true, time.Time{}, 0},
	} {
		w, ok := jumpIn(hoursTo28(tc.in), tc.w, tc.up)
		if ok == tc.began.IsZero() || !w.now.Equal(tc.began) && ok {
			t.Errorf("%s: it began at %v, %v, want %v", tc.name, w.now, ok, tc.began)
			continue
		}
		if want := (windows{tc.began, tc.began.AddDate(0, 0, -1), 6 * time.Hour, w.change}); ok && (w != want || w.change-tc.change > 1e-9 || tc.change-w.change > 1e-9) {
			t.Errorf("%s: reads %+v, want %+v with a change of %v", tc.name, w, want, tc.change)
		}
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
	hours, err := hoursOf(func(address string) ([]byte, error) {
		if address != "https://api.growthepie.com/v1/metrics/chains/ink/txcount.json" {
			t.Errorf("it asked %s", address)
		}
		return doc, nil
	}, "ink")
	if err != nil {
		t.Fatal(err)
	}
	it := store.Item{Title: "Weekly transactions on Ink up 106 % in a week", At: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)}
	w, ok := jumpIn(hours, windowsOf(it, Course{}), true)
	if want := time.Date(2026, 12, 22, 6, 0, 0, 0, time.UTC); !ok || !w.now.Equal(want) {
		t.Errorf("it began at %v, %v, want %v", w.now, ok, want)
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
	return Breakdown(context.Background(), breakdownClient(a), it)
}

// The blocks of the hours a rise began in say which contract appeared and when
// it was made, though no source has a name for it: that is who a draft can
// tell. Where those hours name nobody, the days are read as before.
func TestWhatAppearedInTheHourIsSaid(t *testing.T) {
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
	b2, b3 := account("b", 2), account("b", 3)
	const began = " of the rise that began on 14 December at about 09:00 UTC"
	for _, tc := range []struct {
		name      string
		chain     madeUp
		how, want string
		not       string
	}{
		{"made in those hours", madeUp{in: two, since: map[string]time.Time{b2: jump.Add(-time.Minute * 30), b3: jump.Add(-time.Minute * 45)}}, "read, the hours it began in",
			" transactions in 6 hours, nearly all" + began + ", went to 2 contracts made less than a day before, 0xb000…0002 and 0xb000…0003. Nearly none of them moved a token.", "first"},
		{"of two ages", madeUp{in: two, since: map[string]time.Time{b2: jump.AddDate(0, 0, -3), b3: jump.Add(time.Hour)}}, "read, the hours it began in",
			began + ", went to the contract 0xb000…0003, made in that time. Nearly none of them moved a token.", "2 contracts"},
		{"older than a month", madeUp{in: two, since: map[string]time.Time{b2: jump.AddDate(0, 0, -40), b3: jump.AddDate(0, 0, -20)}}, "read, the hours it began in",
			began + ", went to the contract 0xb000…0003, made less than 30 days before.", "0002, made"},
		{"a node that forgets", madeUp{in: two, since: map[string]time.Time{b2: jump}, forgets: true}, "read, the hours it began in",
			began + ", went to the contract 0xb000…0002. Nearly none of them moved a token.", "made"},
		{"one that is no contract", madeUp{in: from(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("e", 1), input: "0x33334444", moves: [][2]string{{account("d", n), account("e", 5)}}}}
		})}, "read, the hours it began in", began + ", went to the address 0xe000…0001. Most of them moved frxUSD.", "contract"},
		{"one account", madeUp{in: from(func(n int64) []madeTx {
			return []madeTx{{from: account("a", 1), to: b2, input: "0x33334444"}}
		}), since: map[string]time.Time{b2: jump.Add(time.Hour)}}, "read, the hours it began in", "0xb000…0002, made in that time. Nearly all of them came from one account, 0xa000…0001. Nearly none of them moved a token.", "The account"},
		{"one that sends and is sent", madeUp{in: from(func(n int64) []madeTx {
			return []madeTx{{from: account("a", 2), to: account("a", 2), input: "0x33334444", moves: [][2]string{{account("d", n), account("e", 5)}}}}
		}), since: map[string]time.Time{account("a", 2): jump.Add(time.Hour)}}, "read, the hours it began in", began + ". It sent its first transaction in that time. It gathered tokens from many addresses into one, 0xe000…0005.", "went to"},
		// The blocks of the hour have none of what growthepie says, and those of the
		// days do.
		{"nobody in those hours", madeUp{in: func(n int64, at time.Time) []madeTx {
			if at.Before(jump.Add(6 * time.Hour)) {
				return []madeTx{usual(n)}
			}
			one := madeTx{from: account("3", n), to: account("b", 1), input: "0x7ccc3ebc"}
			return []madeTx{usual(n), one, one}
		}}, "read", "ScanVault (0xb000…0001) was called by about ", "began"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := readHours(t, tc.chain, jump)
			if b.Senders != tc.how || !strings.Contains(b.Who, tc.want) || strings.Contains(b.Who, tc.not) {
				t.Errorf("it ended %q, nobody %q, want %q with %q and without %q, and says\n%s", b.Senders, b.Nobody, tc.how, tc.want, tc.not, b.Who)
			}
			const page = "This is about the 6 hours the rise began in, held against the same hours the day before, and not about the whole week. Fraxtal had about "
			if hours := strings.HasSuffix(tc.how, sendersHours); hours != strings.HasPrefix(b.Pages[0].Text, page) {
				t.Errorf("the page begins otherwise:\n%s", b.Pages[0].Text)
			}
		})
	}
}

// The days are read after the hours where those name nobody, but not of a node
// that takes its time once the hours were read.
func TestTheDaysAreReadWhereTheHoursNameNobody(t *testing.T) {
	t.Parallel()
	read := store.Linked{Text: "Mantle had"}
	for _, tc := range []struct {
		pace   int
		hours  sendersSaid
		enough bool
	}{
		{0, sendersSaid{page: read, who: "The account"}, true},
		{0, sendersSaid{page: read}, false},
		{35, sendersSaid{page: read}, true},
		{35, sendersSaid{}, false},
	} {
		if got := (chainNode{pace: tc.pace}).enoughSaid(tc.hours); got != tc.enough {
			t.Errorf("pace %d, %+v: %v", tc.pace, tc.hours, got)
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
		{"failed", `{"status":"0x0"}`, `{"status":"0x1","logs":[` + moved + `]}`, 2, 60, "Most of them failed."},
		{"to no end", `{"status":"0x1"}`, `{"status":"0x1","logs":[` + moved + `]}`, 20, 60, "Nearly none of them moved a token."},
		{"some to no end", `{"status":"0x1"}`, `{"status":"0x1","logs":[` + moved + `]}`, 3, 60, ""},
		{"traded", `{"status":"0x1","logs":[` + moved + `,` + log(swap) + `]}`, `{"status":"0x0"}`, 3, 60, "Most of them traded on an exchange, in frxUSD."},
		{"moved", `{"status":"0x1","logs":[` + moved + `]}`, `{"status":"0x0"}`, 3, 60, "Most of them moved frxUSD."},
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
