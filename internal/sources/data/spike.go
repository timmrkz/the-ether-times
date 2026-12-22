package data

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/store"
)

// A spike of Ethereum's base fee is told as a day's average, and the
// story is why: on 4 December 2026 it rose to 192 gwei in the hour from
// 23:00 UTC, the hours ETH fell most on Coinbase, while the DEXs on
// Ethereum traded three times their usual day, and contracts research
// could not name burned the most. The user asked on 21 December 2026
// that the app make that link itself, so spikeBreakdown lays the hours
// side by side for research, as the first page of the story, in plain
// sentences of what each source shows. It says when things happened
// together, never that one caused the other: what moved the fee is for
// research and the drafts to say, from what the pages show.

// The addresses spikeBreakdown reads besides the base fee's own, and the
// page that shows the burners.
const (
	ultrasoundGrouped = "https://ultrasound.money/api/fees/grouped-analysis-1"
	coinbaseETH       = "ETH-USD"
)

// spikeTimes is how many times the usual hour, the median of the 30
// days, an hour's base fee is to be an hour of the spike: on 4 December
// 2026 six hours were over it, from 1.9 to 192 gwei, against 0.12.
const spikeTimes = 10

// burnersShown is how many burners and blocks the page names.
const burnersShown = 5

// contractAddress is an address of Ethereum as ultrasound.money gives it.
var contractAddress = regexp.MustCompile(`^0x[0-9a-f]{40}$`)

// spikeHour is an hour of the base fee, its average in wei.
type spikeHour struct {
	At  time.Time `json:"timestamp"`
	Wei *float64  `json:"wei"`
}

// ultrasoundBurner is a row of a leaderboard of ultrasound.money: what
// burned the base fee, a contract, ETH sent from one account to another
// or new contracts made, and how much, in wei.
type ultrasoundBurner struct {
	Name    *string `json:"name"`
	Type    string  `json:"type"`
	Address *string `json:"address"`
	Fees    wei     `json:"fees"`
}

// wei is an amount in wei as ultrasound.money gives it, a number or,
// past what a float holds exactly, the same number as a string. One it
// cannot read is 0, which no list counts.
type wei float64

func (w *wei) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		f = 0
	}
	*w = wei(f)
	return nil
}

// ultrasoundBlock is a block of the most burned, its base fee in wei.
type ultrasoundBlock struct {
	MinedAt time.Time `json:"minedAt"`
	Number  int64     `json:"blockNumber"`
	Burned  wei       `json:"baseFeeSum"`
}

// ultrasoundGroups is what spikeBreakdown reads of the grouped answer:
// the burners of the last 7 and 30 days and the blocks that burned the
// most in each.
type ultrasoundGroups struct {
	Boards struct {
		Week  []ultrasoundBurner `json:"leaderboard7d"`
		Month []ultrasoundBurner `json:"leaderboard30d"`
	} `json:"leaderboards"`
	Blocks struct {
		Week  []ultrasoundBlock `json:"d7"`
		Month []ultrasoundBlock `json:"d30"`
	} `json:"burnRecords"`
}

// spikeBreakdown is the hours of the base fee's spike on the day of the
// finding it: the hours over spikeTimes its usual hour, ETH's moves on
// Coinbase in them, the DEXs' trading on Ethereum that day, and what
// burned the most in the days that hold it, as far as each source
// answers. ok is false when the day is no longer among the base fee's
// hours, the 30 days before now. Every answer is untrusted, read by
// code made for it.
func spikeBreakdown(fetch func(string) ([]byte, error), day time.Time) (store.Linked, bool) {
	day = day.UTC().Truncate(24 * time.Hour)
	asks := []string{
		ultrasoundFees,
		coinbaseHours(coinbaseETH, day.Add(-time.Hour), day.Add(24*time.Hour)),
		llamaDexsOverview,
		ultrasoundGrouped,
	}
	bodies := make([][]byte, len(asks))
	var wg sync.WaitGroup
	for i, address := range asks {
		wg.Go(func() {
			if body, err := fetch(address); err == nil {
				bodies[i] = body
			}
		})
	}
	wg.Wait()
	hours, usual := spikeHours(bodies[0], day)
	if len(hours) == 0 {
		return store.Linked{}, false
	}
	parts := []string{feeHoursText(hours, usual, day)}
	if s := ethHoursText(bodies[1], hours, day); s != "" {
		parts = append(parts, s)
	}
	if s := dexDayText(bodies[2], day); s != "" {
		parts = append(parts, s)
	}
	if s := burnersText(bodies[3], day); s != "" {
		parts = append(parts, s)
	}
	return store.Linked{
		URL:   ultrasoundPage,
		Title: "The hours of the base fee's spike on " + day.Format("2 January 2006"),
		Text:  strings.Join(parts, "\n"),
	}, true
}

// spikeHours is the hours of day whose base fee was over spikeTimes the
// usual hour, the median of the 30 days of hours the answer holds, each
// in gwei, and that usual hour.
func spikeHours(body []byte, day time.Time) ([]point, float64) {
	var a struct {
		Hours []spikeHour `json:"d30"`
	}
	if body == nil || json.Unmarshal(body, &a) != nil {
		return nil, 0
	}
	var all, ofDay []point
	for _, h := range a.Hours {
		if h.Wei == nil || math.IsNaN(*h.Wei) || *h.Wei < 0 || *h.Wei > maxValue {
			continue
		}
		p := point{At: h.At.UTC(), Value: *h.Wei * 1e-9}
		all = append(all, p)
		if !p.At.Before(day) && p.At.Before(day.Add(24*time.Hour)) {
			ofDay = append(ofDay, p)
		}
	}
	if len(all) < 24 || len(ofDay) == 0 {
		return nil, 0
	}
	usual := median(slices.Sorted(func(yield func(float64) bool) {
		for _, p := range all {
			if !yield(p.Value) {
				return
			}
		}
	}))
	if usual <= 0 {
		return nil, 0
	}
	var out []point
	for _, p := range ofDay {
		if p.Value >= spikeTimes*usual {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b point) int { return a.At.Compare(b.At) })
	return out, usual
}

// feeHoursText says the hours of the spike: each with its base fee, and
// the highest against the usual hour.
func feeHoursText(hours []point, usual float64, day time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The base fee on %s by the hour, on ultrasound.money, in UTC: it was over %d times its usual hour, the median of the last 30 days, %s, in %d hours:",
		day.Format("2 January 2006"), spikeTimes, amount(usual, Gwei), len(hours))
	for i, h := range hours {
		sep := ","
		if i == 0 {
			sep = ""
		}
		fmt.Fprintf(&b, "%s %s %s", sep, h.At.Format("15:04"), amount(h.Value, Gwei))
	}
	top := slices.MaxFunc(hours, func(a, b point) int { return cmp.Compare(a.Value, b.Value) })
	fmt.Fprintf(&b, ". Its highest, %s in the hour from %s, was %s times its usual hour.",
		amount(top.Value, Gwei), top.At.Format("15:04"), ratio(top.Value/usual))
	return b.String()
}

// ethHoursText says how ETH moved on Coinbase in each hour of the spike,
// from the close of the hour before, and its largest move of an hour
// that day, and whether that was an hour of the spike.
func ethHoursText(body []byte, hours []point, day time.Time) string {
	if body == nil {
		return ""
	}
	closes, err := parseCoinbaseCandles(body)
	if err != nil {
		return ""
	}
	at := map[time.Time]float64{}
	for _, c := range closes {
		at[c.At] = c.Value
	}
	move := func(h time.Time) (float64, bool) {
		before, ok1 := at[h.Add(-time.Hour)]
		now, ok2 := at[h]
		if !ok1 || !ok2 || before <= 0 {
			return 0, false
		}
		return now/before - 1, true
	}
	var b strings.Builder
	said := 0
	for _, h := range hours {
		if m, ok := move(h.At); ok {
			sep := ","
			if said == 0 {
				sep = "ETH on Coinbase in those hours, from the close of the hour before:"
			}
			fmt.Fprintf(&b, "%s %s %s to %s", sep, h.At.Format("15:04"), signedTenths(m), price(at[h.At]))
			said++
		}
	}
	if said == 0 {
		return ""
	}
	b.WriteString(".")
	bestAt, best := time.Time{}, 0.0
	for h := day; h.Before(day.Add(24 * time.Hour)); h = h.Add(time.Hour) {
		if m, ok := move(h); ok && math.Abs(m) > math.Abs(best) {
			bestAt, best = h, m
		}
	}
	if !bestAt.IsZero() {
		which := "not one of the hours of the spike"
		if slices.ContainsFunc(hours, func(p point) bool { return p.At.Equal(bestAt) }) {
			which = "one of the hours of the spike"
		}
		fmt.Fprintf(&b, " Its largest move in an hour that day was %s in the hour from %s, %s.", signedTenths(best), bestAt.Format("15:04"), which)
	}
	return b.String()
}

// dexDayText says what the DEXs on Ethereum traded on day, against the
// median day of the 30 before, from DefiLlama's chart of the chain.
func dexDayText(body []byte, day time.Time) string {
	var ov struct {
		Chart [][2]float64 `json:"totalDataChart"`
	}
	if body == nil || json.Unmarshal(body, &ov) != nil {
		return ""
	}
	var that float64
	var before []float64
	for _, c := range ov.Chart {
		at := time.Unix(int64(c[0]), 0).UTC()
		v := c[1]
		if math.IsNaN(v) || v < 0 || v > maxValue {
			continue
		}
		switch {
		case at.Equal(day):
			that = v
		case at.Before(day) && !at.Before(day.AddDate(0, 0, -30)):
			before = append(before, v)
		}
	}
	if that <= 0 || len(before) < 20 {
		return ""
	}
	usual := median(slices.Sorted(slices.Values(before)))
	if usual <= 0 {
		return ""
	}
	return fmt.Sprintf("Trading volume of the DEXs on Ethereum on %s, on DefiLlama: %s, %s times the median day of the 30 days before, %s.",
		day.Format("2 January 2006"), amount(that, USD), ratio(that/usual), amount(usual, USD))
}

// burnersText says what burned the most ETH in the last 7 days, where
// the blocks that burned the most of them were mined on day, or else in
// the last 30 days, where those were, and the blocks of day among them:
// ultrasound.money lists only the days up to now, so the list that holds
// the spike is the one whose blocks are of its day. Nothing when neither
// is.
func burnersText(body []byte, day time.Time) string {
	var g ultrasoundGroups
	if body == nil || json.Unmarshal(body, &g) != nil {
		return ""
	}
	onDay := func(blocks []ultrasoundBlock) []ultrasoundBlock {
		var out []ultrasoundBlock
		for _, bl := range blocks {
			if bl.MinedAt.UTC().Truncate(24*time.Hour).Equal(day) && bl.Burned > 0 && float64(bl.Burned) <= maxValue*1e18 {
				out = append(out, bl)
			}
		}
		return out
	}
	board, blocks, span := g.Boards.Week, onDay(g.Blocks.Week), "7"
	if len(blocks) == 0 {
		board, blocks, span = g.Boards.Month, onDay(g.Blocks.Month), "30"
	}
	if len(blocks) == 0 {
		return ""
	}
	var b strings.Builder
	var rows []string
	for _, r := range board {
		if len(rows) == burnersShown {
			break
		}
		if r.Fees <= 0 || float64(r.Fees) > maxValue*1e18 {
			continue
		}
		if s := burnerName(r); s != "" {
			rows = append(rows, fmt.Sprintf("%d. %s, %s", len(rows)+1, s, amount(float64(r.Fees)*1e-18, ETH)))
		}
	}
	if len(rows) > 0 {
		fmt.Fprintf(&b, "What burned the most ETH in the last %s days, on ultrasound.money: %s.", span, strings.Join(rows, ". "))
	}
	slices.SortStableFunc(blocks, func(x, y ultrasoundBlock) int { return cmp.Compare(y.Burned, x.Burned) })
	var said []string
	for _, bl := range blocks[:min(len(blocks), burnersShown)] {
		said = append(said, fmt.Sprintf("block %d at %s, %s", bl.Number, bl.MinedAt.UTC().Format("15:04"), amount(float64(bl.Burned)*1e-18, ETH)))
	}
	if b.Len() > 0 {
		b.WriteString(" ")
	}
	fmt.Fprintf(&b, "Of the blocks that burned the most in the last %s days, %d were mined on %s: %s.",
		span, len(blocks), day.Format("2 January 2006"), strings.Join(said, ", "))
	return b.String()
}

// burnerName is what a burner is called: its name on ultrasound.money,
// with its address where it is a contract, or the contract's address
// alone and that the site has no name for it, "" for one it cannot say.
func burnerName(r ultrasoundBurner) string {
	address := ""
	if r.Address != nil && contractAddress.MatchString(*r.Address) {
		address = *r.Address
	}
	name := ""
	if r.Name != nil {
		name = clip(*r.Name)
	}
	switch {
	case name != "" && address != "":
		return name + " (" + address + ")"
	case name != "":
		return name
	case address != "":
		return "The contract " + address + ", which it does not name"
	}
	return ""
}

// signedTenths is a move as a percent to the tenth, with its sign:
// -6.2 %, +0.3 %.
func signedTenths(x float64) string {
	s := fmt.Sprintf("%+.1f %%", 100*x)
	if s == "-0.0 %" {
		s = "+0.0 %"
	}
	return s
}

// ratio is a ratio said to three figures, and from a hundred whole:
// 2.47, 1,631.
func ratio(x float64) string {
	if x >= 99.5 {
		return num.Thousands(int(math.Round(x)))
	}
	return num.Figures(x)
}
