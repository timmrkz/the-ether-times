package data

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// kindSplit is what DefiLlama says of the days of a DEX.
func kindSplit(t *testing.T, name string) string {
	t.Helper()
	body, err := testdata.ReadFile("testdata/llama-split-" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// A kind of DEX is read with the DEXs that moved it, from the days DefiLlama
// had of PancakeSwap X and Textile FX on 27 December 2026, each cut to its last
// 50 days on two chains: RFQ's 219 % of the 24th was one of them, on one day.
// Nothing is said where the days cannot be read or do not add up to the change
// the finding tells, nor of a kind of too many DEXs.
func TestAKindOfDEXIsReadWithTheDEXThatMovedIt(t *testing.T) {
	t.Parallel()
	dex := func(name, slug string) string {
		return fmt.Sprintf(`{"name":%q,"slug":%q,"category":"Dexs","total7d":1,"total14dto7d":1,"total30d":1,"total60dto30d":1}`, name, slug)
	}
	const pancake, textile, quiet = "PancakeSwap X", "Textile FX", "Hashlock Markets"
	days := map[string]string{
		splitAddress("dexs", "pancakeswap-x"):    kindSplit(t, "pancakeswap-x"),
		splitAddress("dexs", "textile-fx"):       kindSplit(t, "textile-fx"),
		splitAddress("dexs", "hashlock-markets"): `{"totalDataChartBreakdown":[[1798070400,{"Ethereum":{"Hashlock Markets":0}}]]}`,
	}
	const up = "RFQ up 219 % in a week in DEX volume on Ethereum"
	for _, tc := range []struct {
		name, title, down string
		more              int
		told              bool
	}{
		{"as it was", up, "", 0, true},
		{"another change", "RFQ up 80 % in a week in DEX volume on Ethereum", "", 0, false},
		{"no change told", "RFQ passes Order Book to 6th in DEX volume on Ethereum", "", 0, false},
		{"days not read", up, "hashlock-markets", 0, false},
		{"too many", up, "", kindMost, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rows := []string{dex(quiet, "hashlock-markets"), dex(textile, "textile-fx"), dex(pancake, "pancakeswap-x"), dex("Uniswap V4", "uniswap-v4")}
			tags := []string{`{"name":"Uniswap V4","tags":["Hook-based AMM"]}`}
			for _, n := range []string{quiet, textile, pancake} {
				tags = append(tags, fmt.Sprintf(`{"name":%q,"tags":["RFQ"]}`, n))
			}
			for i := range tc.more {
				rows = append(rows, dex(fmt.Sprint("More ", i), "hashlock-markets"))
				tags = append(tags, fmt.Sprintf(`{"name":"More %d","tags":["RFQ"]}`, i))
			}
			a := serve(t)
			a.instead = func(address string) (int, string, bool) {
				switch {
				case tc.down != "" && strings.Contains(address, tc.down):
					return http.StatusInternalServerError, "", true
				case address == llamaDexsOverview:
					return 0, `{"protocols":[` + strings.Join(rows, ",") + `]}`, true
				case address == llamaTagged:
					return 0, `{"protocols":[` + strings.Join(tags, ",") + `]}`, true
				}
				body, ok := days[address]
				return 0, body, ok
			}
			b := breakdownOf(context.Background(), breakdownClient(a), store.Item{Kind: "finding", Place: "dexs-kinds//RFQ", URL: "https://defillama.com/dexs/chain/ethereum", Title: tc.title, At: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)}, askedOn)
			if !tc.told {
				if b.Who != "" || b.Nobody != "" || b.Course.Text != "" || len(b.Pages) != 0 {
					t.Errorf("it says %+v", b)
				}
				return
			}
			const who = "PancakeSwap X made nearly all of the rise, with $1.66 million of its volume on one day, 22 December 2026."
			if b.Who != who {
				t.Errorf("it says %q, want %q", b.Who, who)
			}
			if b.Course.Shape != CourseDay || !strings.Contains(b.Course.Text, "22 December 2026, with $1.66 million") || b.Project != "Pancakeswap" {
				t.Errorf("the course is %+v of the project %q", b.Course, b.Project)
			}
			if len(b.Pages) != 1 || b.Pages[0].URL != "https://defillama.com/protocol/pancakeswap-x" || !strings.Contains(b.Pages[0].Text, "market makers") {
				t.Errorf("the pages are %+v", b.Pages)
			}
		})
	}
}

// The DEXs named are those that made half of the change together, three at
// the most, the largest first, and only the ones that moved its way. A change
// no three of them made half of is nobody's.
func TestOnlyTheDEXsThatMadeTheChangeAreNamed(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		moved []float64
		want  []string
		says  string
	}{
		{"one", []float64{-10, 30, 5}, []string{"DEX 1"}, "DEX 1 made more than the whole rise."},
		{"nearly all", []float64{19, 1}, []string{"DEX 0"}, "DEX 0 made nearly all of the rise."},
		{"two of many", []float64{10, 10, 12, 1, 1}, []string{"DEX 2", "DEX 0"}, "DEX 2 made about 35 % of the rise, with $784 in the 7 days to 23 December 2026, against $700 in the 7 days before.\nDEX 0 made about 29 % of the rise, "},
		{"most of it", []float64{20, 10}, []string{"DEX 0"}, "DEX 0 made about 67 % of the rise, with "},
		{"spread over many", []float64{10, 10, 10, 10, 10, 10, 10, 10}, nil, ""},
		{"one against it moved more", []float64{-30, 25, 25}, []string{"DEX 1"}, "DEX 1 made more than the whole rise."},
		{"a fall", []float64{-30, 10}, []string{"DEX 0"}, "DEX 0 made more than the whole fall."},
	} {
		var of []row
		var days []store.Series
		for i, by := range tc.moved {
			v := make([]float64, 2*week)
			for d := range v {
				if v[d] = 100; d >= week {
					v[d] += by
				}
			}
			of, days = append(of, row{Name: fmt.Sprint("DEX ", i)}), append(days, store.Series{Unit: USD, First: at.AddDate(0, 0, 1-2*week), Values: v})
		}
		who, first := dexsMade(of, days, summed(days), at, week, Course{})
		if n := strings.Count(who, " made "); n != len(tc.want) {
			t.Errorf("%s: it names %d, want %d: %s", tc.name, n, len(tc.want), who)
			continue
		}
		if !strings.HasPrefix(who, tc.says) {
			t.Errorf("%s: it says %q, want it to begin %q", tc.name, who, tc.says)
		}
		for i, want := range tc.want {
			if !strings.Contains(who, want+" made ") || i == 0 && (of[first].Name != want || !strings.HasPrefix(who, want)) {
				t.Errorf("%s: it says %q, first %q, want %q", tc.name, who, of[first].Name, tc.want)
			}
		}
	}
}
