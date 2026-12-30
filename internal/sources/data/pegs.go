package data

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// A coin held at a dollar, a stablecoin, that trades away from its dollar
// further than its own history makes usual is news, as Tim asked on 18
// December 2026, issue #239. Each exchange that trades such a coin
// against the dollar reads it as a place of the kind peg, its days and
// hours kept and read as an asset's are, and what stands out in them is
// how far a close is from the dollar, not how far it moved, see the
// decision record 2026-12-18-prices-read-from-exchanges.md, Later: a coin
// off its peg. Binance prices every coin in USDT, a coin held at a dollar
// itself, so it reads none: a close there would hold two pegs at once.

// The coins read: those DefiLlama counts as held at the dollar with
// pegSupply or more of them on Ethereum. A close is off its peg pegLeast
// of a dollar or more away from it: 0.5 % at first, until USDS at $1.0140
// for an hour on 24 December 2026. "Like there is just normal arbitrage
// going on. This shouldn't be a story unless it's maybe three or five
// percent in difference. Because then there's a dislocation that actually
// means something."
const (
	pegSupply = 500_000_000
	pegLeast  = 0.03
)

// pegsMost is the most of DefiLlama's list of stablecoins read, 0.6 MB on
// 20 December 2026.
const pegsMost = 8 << 20

// A pegged coin is a stablecoin of DefiLlama's list held at the dollar,
// by its symbol, with its CoinGecko ID and its supply on Ethereum.
type pegged struct {
	Symbol string  `json:"symbol"`
	Gecko  string  `json:"gecko_id,omitempty"`
	Name   string  `json:"name"`
	Supply float64 `json:"supply"`
}

// pegsCut is what a site keeps of DefiLlama's list of stablecoins: each
// held at the dollar with pegSupply or more on Ethereum, by its symbol,
// CoinGecko ID, name and supply there.
func pegsCut(doc []byte) ([]byte, error) {
	var v struct {
		Assets []struct {
			Symbol  string  `json:"symbol"`
			Name    string  `json:"name"`
			Gecko   *string `json:"gecko_id"`
			PegType string  `json:"pegType"`
			Chains  struct {
				Ethereum *struct {
					Current struct {
						USD float64 `json:"peggedUSD"`
					} `json:"current"`
				} `json:"Ethereum"`
			} `json:"chainCirculating"`
		} `json:"peggedAssets"`
	}
	if err := json.Unmarshal(doc, &v); err != nil {
		return nil, err
	}
	out := []pegged{}
	for _, a := range v.Assets {
		e := a.Chains.Ethereum
		if a.PegType != "peggedUSD" || e == nil || !(e.Current.USD >= pegSupply) || e.Current.USD > maxValue {
			continue
		}
		out = append(out, pegged{Symbol: a.Symbol, Gecko: or(a.Gecko), Name: a.Name, Supply: e.Current.USD})
	}
	if len(out) == 0 {
		return nil, errors.New("it lists no stablecoin held at the dollar")
	}
	return json.Marshal(out)
}

// pegName is a coin's symbol as its issuer writes it, USDe, and as it
// can be put in a title.
var pegName = regexp.MustCompile(`^[A-Za-z0-9]{1,15}$`)

// pegPlaces is a place of the kind peg for each coin of the cut list
// doc that the venue's quotes trade against the dollar, by the symbol
// the exchange gives it, named as its issuer writes it. A coin new to
// the map is read only within priceTolerance of the dollar, so a token
// that shares a coin's symbol is never read for it. A coin of had, the
// products the map read as coins before, is kept however far off it
// trades, since a coin far off its peg is the news.
func pegPlaces(doc []byte, quotes map[string]quote, had func(product string) bool) ([]store.Place, error) {
	var coins []pegged
	if err := decode(doc, &coins); err != nil {
		return nil, err
	}
	var out []store.Place
	for _, c := range coins {
		name := strings.TrimSpace(c.Symbol)
		symbol := strings.ToUpper(name)
		q, ok := quotes[symbol]
		if !ok || !pegName.MatchString(name) || !symbolOK.MatchString(symbol) || math.Abs(q.last-1) > priceTolerance && !had(q.product) || slices.ContainsFunc(out, func(p store.Place) bool { return p.Subject == q.product }) {
			continue
		}
		p := store.Place{Kind: "peg", Subject: q.product, Name: name}
		if gecko.MatchString(c.Gecko) {
			p.Page = geckoPage(c.Gecko)
		}
		out = append(out, p)
	}
	return out, nil
}

// An offPeg is a close of a coin away from its dollar: the moment it
// closed, the close, whether it is a close of an hour or of a day, and
// on how many days of the year before a close as far off came the same
// way, of how many days of closes.
type offPeg struct {
	at       time.Time
	close    float64
	hourly   bool
	days, of int
	// least is how far off a close must be to be told, pegLeast for a
	// coin's.
	least float64
}

// off is how far the close is from the dollar, under it below 0.
func (o offPeg) off() float64 { return o.close - 1 }

// stands is how strongly the close stands out, as a move of a price
// does: the powers of ten of one in how many days of the year before a
// close as far off came, counting this one, so the first in a year
// stands 2.56, and the distance adds itself. With fewer than
// historyLeast days before it, the distance alone counts.
func (o offPeg) stands() float64 {
	far := min(math.Abs(o.off()), 1)
	if o.of < historyLeast {
		return far
	}
	return math.Log10(float64(o.of)/float64(o.days+1)) + far
}

// strongestOff is the close of s, of hours or of days, from the moment
// from on, least or more from the dollar, that stands out most, the
// farthest on its day, leaving out one told already. An hour's close is
// counted against the closes of the days of daily while they cover
// more days of the year before than the hours do: an exchange that
// gives a month of hours, as Kraken does, keeps a year of them only
// after a year.
func strongestOff(s, daily store.Series, from time.Time, least float64, told func(offPeg) bool) (offPeg, bool) {
	hourly := s.Step == time.Hour
	if s.Step != 0 && !hourly {
		return offPeg{}, false
	}
	v := s.Values
	var best offPeg
	most, found := 0.0, false
	for i := len(v) - 1; i >= 0; i-- {
		at := s.Day(i)
		if hourly {
			// An hour closes at its end.
			at = s.Day(i + 1)
		}
		// The day from falls on is read, and an hour from closes after.
		if hourly && !at.After(from) || !hourly && at.Before(day(from)) {
			break
		}
		d := v[i] - 1
		if math.Abs(d) < least || farther(s, i, d) {
			continue
		}
		o := offPeg{at: at, close: v[i], hourly: hourly, least: least}
		o.days, o.of = offDays(s, day(at), d)
		if hourly {
			if days, of := offDays(daily, day(at), d); of > o.of {
				o.days, o.of = days, of
			}
		}
		if told(o) {
			continue
		}
		if x := o.stands(); !found || x > most {
			best, most, found = o, x, true
		}
	}
	return best, found
}

// farther says another close of the same day as i of s is farther from
// the dollar the same way than d, or as far and earlier: the day is told
// at its farthest.
func farther(s store.Series, i int, d float64) bool {
	today := day(s.Day(i))
	for j := i - 1; j >= 0 && day(s.Day(j)).Equal(today); j-- {
		if p := s.Values[j] - 1; (p > 0) == (d > 0) && math.Abs(p) >= math.Abs(d) {
			return true
		}
	}
	for j := i + 1; j < len(s.Values) && day(s.Day(j)).Equal(today); j++ {
		if p := s.Values[j] - 1; (p > 0) == (d > 0) && math.Abs(p) > math.Abs(d) {
			return true
		}
	}
	return false
}

// offDays is on how many days of the year before the day today a close
// of s came as far from the dollar as d the same way, and how many days
// of closes that year holds.
func offDays(s store.Series, today time.Time, d float64) (days, of int) {
	start := today.AddDate(0, 0, -year)
	seen, all := map[time.Time]bool{}, map[time.Time]bool{}
	for j := len(s.Values) - 1; j >= 0; j-- {
		at := day(s.Day(j))
		if at.Before(start) {
			break
		}
		if !at.Before(today) {
			continue
		}
		all[at] = true
		if p := s.Values[j] - 1; (p > 0) == (d > 0) && math.Abs(p) >= math.Abs(d) {
			seen[at] = true
		}
	}
	return len(seen), len(all)
}

// pegStepsMost is the most times a distance from the dollar doubles from
// the least told: 2⁸ × 0.5 % is past the whole dollar.
const pegStepsMost = 8

// step is how many times the close's distance from the dollar doubled
// from o.least, 0 from 3 % to 6 %, 1 to 12 % and so on.
func (o offPeg) step() int {
	return min(max(int(math.Floor(math.Log2(math.Abs(o.off())/o.least))), 0), pegStepsMost)
}

// id is the ID of the close as a finding of the coin of ser, at the
// distance step: the page, the day, the way it is off and the step, so
// one day off the peg is one item however often it is read, by its days
// or its hours, until it is twice as far off.
func (o offPeg) id(ser series, step int) string {
	sum := sha256.Sum256([]byte(ser.Address + "\npeg\n" + o.way() + "\n" + day(o.at).Format(time.DateOnly) + "\n" + strconv.Itoa(step)))
	return "data:" + hex.EncodeToString(sum[:12])
}

// toldAt says the close was told already, at its distance or farther
// the same day, by seen.
func (o offPeg) toldAt(ser series, seen func(id string) bool) bool {
	for step := o.step(); step <= pegStepsMost; step++ {
		if seen(o.id(ser, step)) {
			return true
		}
	}
	return false
}

// pricePeg says a coin's close to the hundredth of a cent, $0.9871, so a
// close a fraction of a cent off never reads $1.00.
func pricePeg(x float64) string { return fmt.Sprintf("$%.4f", x) }

// way is the side of its peg the close is on.
func (o offPeg) way() string {
	if o.off() < 0 {
		return "under"
	}
	return "over"
}

// claim is what the close says of the coin whose page on CoinGecko is page.
func (o offPeg) claim(page string) *claim {
	to := o.at
	if !o.hourly {
		// A day closes at its end.
		to = to.AddDate(0, 0, 1)
	}
	return &claim{gecko: geckoOf(page), to: to, before: 1, after: o.close, least: o.least, unit: PricePeg, daily: !o.hourly}
}

// item is the close as a finding of the coin of the series ser on the
// exchange named venue, keeping the daily closes, daily, up to the day
// before it, said to the hundredth of a cent, see id for its ID.
func (o offPeg) item(ser series, venue string, daily store.Series) store.Item {
	daily.Unit = PricePeg
	when := "on " + o.at.Format("2 January 2006")
	if o.hourly {
		when = "in the hour to " + o.at.Format("15:04") + " UTC on " + o.at.Format("2 January 2006")
	}
	share := fmt.Sprintf("%.2f %%", 100*math.Abs(o.off()))
	var p parts
	return o.finding(ser, daily, &p,
		fmt.Sprintf("%s at %s, %s %s its dollar peg", ser.Name, pricePeg(o.close), share, o.way()),
		fmt.Sprintf("%s closed at %s on %s %s, %s %s the dollar it is held at.", ser.Name, p.of(ser.About, ser.Name+" on "+venue).on(pricePeg(o.close), o.at, 0), venue, when, share, o.way()))
}

// finding is the close as a finding of ser that says title and text, whose
// numbers are those of p, and
// after it how rare it is, keeping the days of daily up to the day before
// it.
func (o offPeg) finding(ser series, daily store.Series, p *parts, title, text string) store.Item {
	end := len(daily.Values)
	for end > 0 && !daily.Day(end-1).Before(day(o.at)) {
		end--
	}
	from := max(end-Kept, 0)
	kept := store.Series{Unit: daily.Unit, First: daily.Day(from), Values: slices.Clone(daily.Values[from:end])}
	if o.of >= historyLeast {
		text += fmt.Sprintf(" A close this far %s came on %s of the %d days before.", o.way(), daysName(o.days), o.of)
	}
	it := store.Item{
		ID:     o.id(ser, o.step()),
		Author: ser.Name,
		At:     o.at,
		URL:    ser.Page,
		Title:  title,
		Text:   text,
		Kind:   "finding",
		Stands: o.stands(),

		Numbers: p.numbers,
	}
	if len(kept.Values) > 0 {
		it.Series = &kept
	}
	return it
}

// pegFound is the close of a coin's days, s, or of its hours, h, from
// the day from on and the hour told on, that stands out most and
// priceBar or more, as a finding of ser on the exchange named venue,
// and whether there is one. seen says an item was told already.
func pegFound(s, h store.Series, from, told time.Time, ser series, venue string, seen func(id string) bool) (found, bool) {
	var best *offPeg
	for _, c := range []struct {
		s    store.Series
		from time.Time
	}{{s, from}, {h, told}} {
		if len(c.s.Values) == 0 {
			continue
		}
		o, ok := strongestOff(c.s, s, c.from, pegLeast, func(o offPeg) bool { return o.toldAt(ser, seen) })
		if ok && o.stands() >= priceBar && (best == nil || o.stands() > best.stands()) {
			best = &o
		}
	}
	if best == nil {
		return found{}, false
	}
	return found{item: best.item(ser, venue, s), weight: ruleWeight[RuleMove], claim: best.claim(ser.Page)}, true
}
