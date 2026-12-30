package data

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"
	"time"
)

// One exchange's close is no price. Kraken closed USDS at $1.0290 in one
// hour of 26 December 2026 while every market together had it at $1.0000,
// and a story in Queued told a coin off its dollar that was not: "Once in a
// while there are stories about stablecoin depegs … That's not true." So
// what an exchange's closes say is told only once the price of all markets
// together, as DefiLlama keeps it from CoinGecko for every hour, says it
// too. See the decision record 2026-12-18-prices-read-from-exchanges.md,
// Later: a second price.

// llamaPast is where DefiLlama gives the prices of many coins at many
// moments in one call.
const llamaPast = "https://coins.llama.fi/batchHistorical?searchWidth=1h&coins="

// A claim is what a price's finding says of an asset, by its CoinGecko ID:
// that it went from the price before at the moment from to the price after
// at the moment to. A coin off its dollar has no from, it went from the
// dollar it is held at, and a price that is a record or passed a round
// number has none and before 0, it only stood at after.
type claim struct {
	gecko         string
	from, to      time.Time
	before, after float64
	// least is the least share it must have moved over all markets too, 0
	// for none: a coin off its dollar is pegLeast off there as well.
	least float64
	// unit is what its prices are said in.
	unit string
	// daily says from and to are the ends of days, so a price there is the close
	// of the day before.
	daily bool
}

// The price of all markets backs a move that is at least backs of it, and
// a price told alone that is within backsPrice of it. The title says the
// exchange's own percent, so the two must be near each other.
const (
	backs      = 0.75
	backsPrice = 0.02
)

// held is what the prices past, by CoinGecko ID and moment, say of c:
// whether they back it, the two prices, and whether they were there.
func (c claim) held(past map[string]map[int64]float64) (backed bool, before, after float64, known bool) {
	after, known = past[c.gecko][c.to.Unix()]
	if !known {
		return false, 0, 0, false
	}
	switch {
	case !c.from.IsZero():
		if before, known = past[c.gecko][c.from.Unix()]; !known {
			return false, 0, 0, false
		}
	case c.before > 0:
		before = c.before
	default:
		return math.Abs(after/c.after-1) <= backsPrice, 0, after, true
	}
	said, seen := c.after/c.before-1, after/before-1
	return said*seen > 0 && math.Abs(seen) >= max(backs*math.Abs(said), c.least), before, after, true
}

// text says what the prices of all markets were, in a sentence after those
// of the exchange's own closes, kept apart by all.
func (c claim) text(before, after float64, all counter) string {
	const whose = ", by the prices DefiLlama keeps."
	stood := func(x float64, at time.Time) string {
		if c.daily {
			at = at.AddDate(0, 0, -1)
		}
		return all.on(amount(x, c.unit), at, 0)
	}
	if !c.from.IsZero() {
		return fmt.Sprintf(" Over all markets it went from %s to %s in that time, %s%s", stood(before, c.from), stood(after, c.to), signed(after/before-1), whose)
	}
	return " Over all markets it stood at " + stood(after, c.to) + " then" + whose
}

// pastAddress is the address of the prices claims rest on, "" for none.
func pastAddress(claims []claim) string {
	at := map[string][]int64{}
	for _, c := range claims {
		at[c.gecko] = append(at[c.gecko], c.to.Unix())
		if !c.from.IsZero() {
			at[c.gecko] = append(at[c.gecko], c.from.Unix())
		}
	}
	if len(at) == 0 {
		return ""
	}
	coins := map[string][]int64{}
	for id, moments := range at {
		slices.Sort(moments)
		coins["coingecko:"+id] = slices.Compact(moments)
	}
	b, err := json.Marshal(coins)
	if err != nil {
		return ""
	}
	return llamaPast + url.QueryEscape(string(b))
}

// pastWithin is how far from the moment asked a price may be.
const pastWithin = time.Hour

// parsePast reads DefiLlama's prices of the moments claims rest on, by
// CoinGecko ID and the moment asked, each the price nearest to it within
// pastWithin.
func parsePast(doc []byte, claims []claim) (map[string]map[int64]float64, error) {
	var v struct {
		Coins map[string]struct {
			Prices []struct {
				At    int64   `json:"timestamp"`
				Price float64 `json:"price"`
			} `json:"prices"`
		} `json:"coins"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	out := map[string]map[int64]float64{}
	keep := func(id string, at time.Time) {
		nearest := int64(pastWithin/time.Second) + 1
		for _, p := range v.Coins["coingecko:"+id].Prices {
			if p.At < 0 || p.At > 1e11 || !(p.Price > 0) || p.Price > maxValue {
				continue
			}
			off := p.At - at.Unix()
			if off = max(off, -off); off < nearest {
				nearest = off
				if out[id] == nil {
					out[id] = map[int64]float64{}
				}
				out[id][at.Unix()] = p.Price
			}
		}
	}
	for _, c := range claims {
		keep(c.gecko, c.to)
		if !c.from.IsZero() {
			keep(c.gecko, c.from)
		}
	}
	return out, nil
}

// prove asks for the price of all markets behind every claim of got, in one
// call through fetch, and says it in the text of each finding it backs. The
// others are not to be told, and it gives why, by the finding's ID. A
// finding with no claim is told as it is. One whose price could not be asked
// for is not told either: a false alarm costs more than a move left out,
// which the news tells anyway.
func prove(fetch func(address string) ([]byte, error), got []*found) map[string]string {
	var claims []claim
	for _, f := range got {
		if f.claim != nil && f.claim.gecko != "" {
			claims = append(claims, *f.claim)
		}
	}
	var past map[string]map[int64]float64
	var err error
	if len(claims) > 0 {
		var doc []byte
		if doc, err = fetch(pastAddress(claims)); err == nil {
			past, err = parsePast(doc, claims)
		}
	}
	unproved := map[string]string{}
	for _, f := range got {
		if f.claim == nil {
			continue
		}
		backed, before, after, known := f.claim.held(past)
		switch {
		case err != nil:
			unproved[f.item.ID] = short("the price of all markets could not be read: " + err.Error())
		case !known:
			unproved[f.item.ID] = "all markets together have no price then"
		case !backed:
			unproved[f.item.ID] = fmt.Sprintf("all markets together had it at %g, and not at %g", after, f.claim.after)
		default:
			p := parts{f.item.Numbers}
			f.item.Text += f.claim.text(before, after, p.of(p.whose(), "price over all markets by DefiLlama"))
			f.item.Numbers = p.numbers
		}
	}
	return unproved
}

// geckoOf is the CoinGecko ID in the link of a place, see geckoPage, ""
// for a place that links none, or another page than a coin's own.
func geckoOf(page string) string {
	id, ok := strings.CutPrefix(page, geckoCoins)
	if !ok || !gecko.MatchString(id) {
		return ""
	}
	return id
}
