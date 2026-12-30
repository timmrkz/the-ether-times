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
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A spike of Ethereum's base fee is told as a day's average, and the
// story is why: on 4 December 2026 it rose to 192 gwei in the hour from
// 23:00 UTC, the hour after ETH's largest fall of the day on Coinbase,
// while the DEXs on Ethereum traded 2.47 times their usual day. The user
// asked on 21 December 2026 that the app make that link itself, so
// spikeBreakdown lays the hours side by side for research, as the first
// page of the story, in plain sentences of what each source shows. It
// says when things happened together, never that one caused the other:
// what moved the fee is for research and the drafts to say, from what
// the pages show.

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

// spikeReach is how far past its day a spike's hours are followed, as
// long as each hour is over spikeTimes: the spike of 4 December 2026 ran
// on to 02:00 on the 5th. ETH's hours are asked for the day and this
// much on each side.
const spikeReach = 12 * time.Hour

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
// finding it: the hours over spikeTimes its usual hour, followed past
// the day while they last, ETH's moves in them on Coinbase, or on Kraken
// when Coinbase does not answer, the DEXs' trading on Ethereum that day,
// the blocks of the day that burned the most and what burned the most
// in the days that hold it, and what took the gas of those blocks, see
// traceText, as far as each source answers. trace gives the ways to ask
// for that, within traceWait, and their end. ok is
// false when the day is no longer among the base fee's hours, the 30
// days before now, or none of its hours was a spike's. Every answer is
// untrusted, read by code made for it.
func spikeBreakdown(fetch func(string) ([]byte, error), trace func() (func(string) ([]byte, error), func(string, []byte) ([]byte, error), func()), day time.Time) (store.Linked, bool) {
	day = day.UTC().Truncate(24 * time.Hour)
	from, to := day.Add(-spikeReach-time.Hour), day.Add(24*time.Hour+spikeReach)
	asks := []string{
		ultrasoundFees,
		coinbaseHours(coinbaseETH, from, to),
		llamaDexsOverview,
		ultrasoundGrouped,
	}
	bodies := make([][]byte, len(asks))
	var wg sources.Group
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
	var kept parts
	said := []string{feeHoursText(&kept, hours, usual, day)}
	closes, venue := ethHours(bodies[1], fetch, from)
	if s := ethHoursText(&kept, closes, venue, hours, day); s != "" {
		said = append(said, s)
	}
	if s := dexDayText(&kept, bodies[2], day); s != "" {
		said = append(said, s)
	}
	blocks, board, span := spikeBlocks(bodies[3], day)
	if s := burnersText(&kept, blocks, board, span, day); s != "" {
		said = append(said, s)
	}
	if len(blocks) > 0 {
		get, post, stop := trace()
		s := traceText(get, post, blocks, burnerNames(board), day)
		stop()
		if s != "" {
			said = append(said, s)
		}
	}
	return store.Linked{
		URL:   ultrasoundPage,
		Title: "The hours of the base fee's spike on " + day.Format("2 January 2006"),
		Text:  strings.Join(said, "\n"),

		Numbers: kept.numbers,
	}, true
}

// spikeHours is the hours of day whose base fee was over spikeTimes the
// usual hour, the median of the 30 days of hours the answer holds, and
// the hours over it next to them before and after the day, up to
// spikeReach, each in gwei, and that usual hour.
func spikeHours(body []byte, day time.Time) ([]point, float64) {
	var a struct {
		Hours []spikeHour `json:"d30"`
	}
	if body == nil || json.Unmarshal(body, &a) != nil {
		return nil, 0
	}
	byHour := map[time.Time]float64{}
	var all []float64
	for _, h := range a.Hours {
		if h.Wei == nil || math.IsNaN(*h.Wei) || *h.Wei < 0 || *h.Wei > maxValue {
			continue
		}
		at := h.At.UTC()
		if _, seen := byHour[at]; !seen {
			all = append(all, *h.Wei*1e-9)
		}
		byHour[at] = *h.Wei * 1e-9
	}
	if len(all) < 24 {
		return nil, 0
	}
	usual := median(slices.Sorted(slices.Values(all)))
	if usual <= 0 {
		return nil, 0
	}
	high := func(at time.Time) bool {
		v, ok := byHour[at]
		return ok && v >= spikeTimes*usual
	}
	var in []time.Time
	for h := day; h.Before(day.Add(24 * time.Hour)); h = h.Add(time.Hour) {
		if high(h) {
			in = append(in, h)
		}
	}
	if len(in) == 0 {
		return nil, 0
	}
	first, last := in[0], in[len(in)-1]
	for h := first.Add(-time.Hour); first.Sub(h) <= spikeReach && h.Before(day) && high(h); h = h.Add(-time.Hour) {
		in = append(in, h)
	}
	for h := last.Add(time.Hour); h.Sub(last) <= spikeReach && !h.Before(day.Add(24*time.Hour)) && high(h); h = h.Add(time.Hour) {
		in = append(in, h)
	}
	slices.SortFunc(in, func(a, b time.Time) int { return a.Compare(b) })
	out := make([]point, len(in))
	for i, h := range in {
		out[i] = point{At: h, Value: byHour[h]}
	}
	return out, usual
}

// hourOf says the hour at in UTC, with its day where it is not day:
// 23:00, 01:00 on 5 December.
func hourOf(at, day time.Time) string {
	if at.Truncate(24 * time.Hour).Equal(day) {
		return at.Format("15:04")
	}
	return at.Format("15:04 on 2 January")
}

// hoursWord is n hours in words: 1 hour, 6 hours.
func hoursWord(n int) string {
	if n == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", n)
}

// feeHoursText says the hours of the spike: each with its base fee, and
// the highest against the usual hour.
func feeHoursText(kept *parts, hours []point, usual float64, day time.Time) string {
	fee := kept.of("Ethereum", "base fee of an hour")
	var b strings.Builder
	fmt.Fprintf(&b, "The base fee on %s by the hour, on ultrasound.money, in UTC: it was over %d times its usual hour, the median of the last 30 days, %s, in %s:",
		day.Format("2 January 2006"), spikeTimes, fee.as("the median of the last 30 days").on(amount(usual, Gwei), day, 0), hoursWord(len(hours)))
	for i, h := range hours {
		sep := ","
		if i == 0 {
			sep = ""
		}
		fmt.Fprintf(&b, "%s %s %s", sep, hourOf(h.At, day), fee.on(amount(h.Value, Gwei), h.At, 0))
	}
	top := slices.MaxFunc(hours, func(a, b point) int { return cmp.Compare(a.Value, b.Value) })
	fmt.Fprintf(&b, ". Its highest, %s in the hour from %s, was %s times its usual hour.",
		fee.on(amount(top.Value, Gwei), top.At, 0), hourOf(top.At, day), ratio(top.Value/usual))
	return b.String()
}

// ethHours is ETH's hourly closes in dollars from from on, as Coinbase
// answered, body, or as Kraken does when Coinbase did not, and the name
// of the exchange, "" when neither answers: no one exchange decides
// whether the page says how ETH moved, as the user asked on 21
// December 2026 that no source be the only one.
func ethHours(body []byte, fetch func(string) ([]byte, error), from time.Time) ([]point, string) {
	if body != nil {
		if closes, err := parseCoinbaseCandles(body); err == nil && len(closes) > 0 {
			return closes, "Coinbase"
		}
	}
	if b, err := fetch(krakenHoursFrom(coinbaseETH, from, time.Time{})); err == nil {
		if closes, err := parseKrakenCandles(b); err == nil && len(closes) > 0 {
			return closes, "Kraken"
		}
	}
	return nil, ""
}

// ethHoursText says how ETH moved on venue in each hour of the spike,
// from the close of the hour before, and its largest move of an hour
// from the start of the day, or of the spike if that is sooner, to the
// end of either, and whether that was an hour of the spike.
func ethHoursText(kept *parts, closes []point, venue string, hours []point, day time.Time) string {
	if len(closes) == 0 {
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
				sep = "ETH on " + venue + " in those hours, from the close of the hour before:"
			}
			fmt.Fprintf(&b, "%s %s %s to %s", sep, hourOf(h.At, day), signedTenths(m), kept.of("ETH", "hourly close of ETH on "+venue).on(price(at[h.At]), h.At, 0))
			said++
		}
	}
	if said == 0 {
		return ""
	}
	b.WriteString(".")
	from, to := day, day.Add(24*time.Hour)
	if first := hours[0].At; first.Before(from) {
		from = first
	}
	if end := hours[len(hours)-1].At.Add(time.Hour); end.After(to) {
		to = end
	}
	bestAt, best := time.Time{}, 0.0
	for h := from; h.Before(to); h = h.Add(time.Hour) {
		if m, ok := move(h); ok && math.Abs(m) > math.Abs(best) {
			bestAt, best = h, m
		}
	}
	if !bestAt.IsZero() {
		which := "not one of the hours of the spike"
		if slices.ContainsFunc(hours, func(p point) bool { return p.At.Equal(bestAt) }) {
			which = "one of the hours of the spike"
		}
		span := "that day"
		if !from.Equal(day) || !to.Equal(day.Add(24*time.Hour)) {
			span = "from " + from.Format("15:04 on 2 January") + " to " + to.Format("15:04 on 2 January")
		}
		fmt.Fprintf(&b, " Its largest move in an hour %s was %s in the hour from %s, %s.", span, signedTenths(best), hourOf(bestAt, day), which)
	}
	return b.String()
}

// dexDayText says what the DEXs on Ethereum traded on day, against the
// median day of the 30 before, from DefiLlama's chart of the chain.
func dexDayText(kept *parts, body []byte, day time.Time) string {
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
	traded := kept.of("Ethereum", "trading volume of the DEXs on Ethereum")
	return fmt.Sprintf("Trading volume of the DEXs on Ethereum on %s, on DefiLlama: %s, %s times the median day of the 30 days before, %s.",
		day.Format("2 January 2006"), traded.on(amount(that, USD), day, 0), ratio(that/usual), traded.as("the median day of the 30 days before").on(amount(usual, USD), day, 0))
}

// spikeBlocks is the blocks of day among those that burned the most
// ETH in the last 7 days, or else in the last 30, the most burned first,
// the burners of the same days, and how many days that is:
// ultrasound.money lists only the days up to now, so the list that holds
// the spike is the one whose blocks are of its day. No blocks when
// neither is.
func spikeBlocks(body []byte, day time.Time) ([]ultrasoundBlock, []ultrasoundBurner, string) {
	var g ultrasoundGroups
	if body == nil || json.Unmarshal(body, &g) != nil {
		return nil, nil, ""
	}
	onDay := func(blocks []ultrasoundBlock) []ultrasoundBlock {
		var out []ultrasoundBlock
		for _, bl := range blocks {
			if bl.MinedAt.UTC().Truncate(24*time.Hour).Equal(day) && bl.Burned > 0 && float64(bl.Burned) <= maxValue*1e18 && bl.Number > 0 {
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
		return nil, nil, ""
	}
	slices.SortStableFunc(blocks, func(x, y ultrasoundBlock) int { return cmp.Compare(y.Burned, x.Burned) })
	return blocks, board, span
}

// burnerNames is the names ultrasound.money gives the contracts of
// board, by address.
func burnerNames(board []ultrasoundBurner) map[string]string {
	out := map[string]string{}
	for _, r := range board {
		if r.Name != nil && r.Address != nil && contractAddress.MatchString(*r.Address) {
			if name := clip(*r.Name); name != "" {
				out[*r.Address] = name
			}
		}
	}
	return out
}

// burnersText says the blocks of the spike's day that burned the most,
// as spikeBlocks gives them, and what burned the most over the same
// span of days. Nothing when there are no blocks.
func burnersText(kept *parts, blocks []ultrasoundBlock, board []ultrasoundBurner, span string, day time.Time) string {
	if len(blocks) == 0 {
		return ""
	}
	var b strings.Builder
	var said []string
	for _, bl := range blocks[:min(len(blocks), burnersShown)] {
		said = append(said, fmt.Sprintf("block %d at %s, %s", bl.Number, bl.MinedAt.UTC().Format("15:04"), kept.of(fmt.Sprintf("block %d", bl.Number), "ETH burned in a block").on(amount(float64(bl.Burned)*1e-18, ETH), bl.MinedAt.UTC(), 0)))
	}
	fmt.Fprintf(&b, "Of the blocks that burned the most ETH in the last %s days, on ultrasound.money, %d were mined on %s: %s.",
		span, len(blocks), day.Format("2 January 2006"), strings.Join(said, ", "))
	spanDays, _ := strconv.Atoi(span)
	var rows []string
	for _, r := range board {
		if len(rows) == burnersShown {
			break
		}
		if r.Fees <= 0 || float64(r.Fees) > maxValue*1e18 {
			continue
		}
		if s := burnerName(r); s != "" {
			// The list ends as it is read, and no answer says when that is.
			rows = append(rows, fmt.Sprintf("%d. %s, %s", len(rows)+1, s, kept.of(s, "ETH burned").on(amount(float64(r.Fees)*1e-18, ETH), time.Time{}, spanDays)))
		}
	}
	if len(rows) > 0 {
		fmt.Fprintf(&b, " What burned the most over the whole of the last %s days, not only the hours of the spike: %s.", span, strings.Join(rows, ". "))
	}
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
