package data

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A protocol's chart counts every chain it runs on, and every protocol with
// one trade on Ethereum is on DefiLlama's list of Ethereum. So "Weekly volume
// on Ave.ai up 135 % in a week" stood in Queued with 2 % of it on Ethereum
// and 91 % on BSC, and "Weekly fees of Aave V3 down" said nothing of
// Aave V4, which they had gone to. The answer to both is one call more for a
// finding about to be told: where the number came from, chain by chain, and
// what the whole project did, whose part the protocol is. See the decision
// record 2026-12-16-numbers-scored-by-their-history.md, Later: a number told
// whole.

const (
	// mostlyLeast is the least share of a protocol's number that must come
	// from Ethereum and the chains on it for a finding to be about them.
	mostlyLeast = 0.5
	// allLeast is the share from which it is all of it, and nothing is said.
	allLeast = 0.995
	// splitDays is the days the share is counted over, so one trade on
	// another chain does not decide it.
	splitDays = 30
	// wholeFell is the least part of a protocol's fall its whole project
	// must have fallen by. Under it, the money went to another part.
	wholeFell = 0.5
	// movedThere is the least part of a protocol's move its number on
	// Ethereum and the chains on it must have made.
	movedThere = 0.5
)

// splitAddress is the address of a protocol's number of every day by chain.
func splitAddress(kind, subject string) string {
	return strings.TrimSuffix(protocolAddress(kind, subject), "?excludeTotalDataChartBreakdown=true")
}

// split is what DefiLlama says of where a protocol's number comes from: how
// much of it came from Ethereum and the chains on it in the last splitDays
// days, a share, and the slug of the project it is a part of, "" for none.
type split struct {
	share  float64
	parent string
	// linked is the names of the parts of that project, by DefiLlama.
	linked []string
	// days is what came from Ethereum and the chains on it each day.
	days []point
}

// parseSplit reads a split from DefiLlama's summary of a protocol, on being
// Ethereum and the chains on it.
func parseSplit(doc []byte, on []string) (split, error) {
	var v struct {
		Parent string            `json:"parentProtocol"`
		Linked []string          `json:"linkedProtocols"`
		Days   []json.RawMessage `json:"totalDataChartBreakdown"`
	}
	if err := decode(doc, &v); err != nil {
		return split{}, err
	}
	var all, ours float64
	var days []point
	for i, raw := range v.Days {
		var row []json.RawMessage
		if err := json.Unmarshal(raw, &row); err != nil {
			return split{}, err
		}
		if len(row) != 2 {
			return split{}, fmt.Errorf("a day has %d parts and not 2", len(row))
		}
		var at float64
		if err := json.Unmarshal(row[0], &at); err != nil {
			return split{}, err
		}
		if at != math.Trunc(at) || math.Abs(at) > 1e11 {
			return split{}, fmt.Errorf("%v is no time", at)
		}
		var chains map[string]map[string]float64
		if err := json.Unmarshal(row[1], &chains); err != nil {
			return split{}, err
		}
		today, here := 0.0, 0.0
		for name, parts := range chains {
			for _, x := range parts {
				// A refund counts as none, as in parseLlamaOverview.
				x = min(max(x, 0), maxValue)
				today += x
				if slices.Contains(on, name) {
					here += x
				}
			}
		}
		days = append(days, point{At: time.Unix(int64(at), 0).UTC(), Value: min(here, maxValue)})
		if i >= len(v.Days)-splitDays {
			all, ours = all+today, ours+here
		}
	}
	if all <= 0 {
		return split{}, errNoSeries
	}
	days, err := checked(days)
	if err != nil {
		return split{}, err
	}
	out := split{share: ours / all, linked: v.Linked, days: days}
	if p, ok := strings.CutPrefix(v.Parent, "parent#"); ok && slug.MatchString(p) {
		out.parent = p
	}
	return out, nil
}

// tellWhole says in the text of the finding f, about the protocol p, how
// much of its number is Ethereum's and what the project it is a part of did,
// and gives why f is not to be told when it is not Ethereum's, or a fall that
// is none of the project. A place of a kind with no split is told as it is,
// and one whose split cannot be read is not told, as prove tells no price.
func (st site) tellWhole(fetch func(address string) ([]byte, error), p store.Place, f *found) (untold string) {
	k := st.kinds[p.Kind]
	if k.split == nil || f.of == nil {
		return ""
	}
	index, err := fetch(llamaChains)
	if err != nil {
		return short("the chains on Ethereum could not be read: " + err.Error())
	}
	on, err := sources.ParseChains(index)
	if err != nil {
		return short("the chains on Ethereum could not be read: " + err.Error())
	}
	doc, err := fetch(k.split(p.Subject))
	if err != nil {
		return short("where it comes from could not be read: " + err.Error())
	}
	s, err := parseSplit(doc, on)
	if err != nil {
		return short("where it comes from could not be read: " + err.Error())
	}
	if s.share < mostlyLeast {
		return percent(s.share) + " of it is on Ethereum and the layer 2s on it"
	}
	if why := f.of.elsewhere(st.series(p).series(s.days)); why != "" {
		return why
	}
	if s.share < allLeast {
		f.item.Text += fmt.Sprintf(" In the last %d days %s of it was on Ethereum and the layer 2s on it.", splitDays, percent(s.share))
	}
	quiet := f.item.Quiet
	if v := newest(p.Name, s.linked); v != "" {
		f.item.Text += " Its newest version is " + v + "."
		f.item.Quiet = true
	}
	if s.parent == "" || s.parent == p.Subject {
		return ""
	}
	// The project says more, and a protocol is told without it when it
	// cannot be read: not every project has a chart of its own.
	doc, err = fetch(k.address(s.parent))
	if err != nil {
		return ""
	}
	points, err := k.parse(doc)
	if err != nil {
		return ""
	}
	all := st.series(p).series(points)
	if f.of.mostOf(all) {
		f.item.Quiet = quiet
	}
	kept := parts{f.item.Numbers}
	name := keyName(s.parent, "-")
	whole, untold := f.of.whole(all, name, kept.of(name, k.name(name)), kept.days())
	f.item.Text, f.item.Numbers = f.item.Text+whole, kept.numbers
	return untold
}

// versioned is the name of an app that says its version, "Uniswap V2".
var versioned = regexp.MustCompile(`^(.+ [Vv])([0-9]{1,2})$`)

// newest is the newest version of the app name among linked, the parts of
// its project, "" when name is it or says no version. Uniswap V2 up 252 % in
// a week stood in Queued for three days in December 2026, and the user asked
// why V2 at all, with V4 the latest.
func newest(name string, linked []string) string {
	own := versioned.FindStringSubmatch(name)
	if own == nil {
		return ""
	}
	was, _ := strconv.Atoi(own[2])
	most := was
	for _, l := range linked {
		if m := versioned.FindStringSubmatch(l); m != nil && strings.EqualFold(m[1], own[1]) {
			n, _ := strconv.Atoi(m[2])
			most = max(most, n)
		}
	}
	if most == was {
		return ""
	}
	return own[1] + strconv.Itoa(most)
}

// elsewhere is why f is not to be told when it did not happen on Ethereum
// and the chains on it, by ours, the part of its series from there. In a week
// of December 2026 Lista DEX rose 63 % in all and fell 12 % there. A record, a
// year's high or low and a round number have no span of their own, so what led
// to them is measured over the quiet days before.
func (f Finding) elsewhere(ours store.Series) string {
	i := int(f.Day.Sub(ours.First) / (24 * time.Hour))
	if i < 0 || i >= len(ours.Values) {
		return ""
	}
	all, days := f.Change, f.Days
	if days == 0 {
		days = quiet
		c, ok := change(f.Series.Values, f.At, days)
		if !ok || c > 0 != f.Up {
			return ""
		}
		all = c
	}
	if c, ok := change(ours.Values, i, days); ok && c*all < movedThere*all*all {
		return fmt.Sprintf("on Ethereum and the layer 2s on it, it went %s in %d days, and not %s", signed(c), days, signed(all))
	}
	return ""
}

// mostOf says f's number is most of what the whole project, all, had that
// day: an older version most people still use is no quiet news. In December
// 2026 Aave V3 took 90 % of Aave's fees, and Uniswap V2 had 2 % of Uniswap's
// volume.
func (f Finding) mostOf(all store.Series) bool {
	i := int(f.Day.Sub(all.First) / (24 * time.Hour))
	return i >= 0 && i < len(all.Values) && f.Series.Values[f.At] >= mostlyLeast*all.Values[i]
}

// lowToo says the whole project, all, is as low on day i as f, a low of one
// of its parts, says of the part.
func (f Finding) lowToo(all []float64, i int) bool {
	switch f.Rule {
	case RuleRecord:
		up, ok := record(all, 0, i)
		return ok && !up
	case RuleYear:
		up, ok := record(all, i-year, i)
		return ok && !up
	}
	// A round number it fell back under: the project fell as well.
	v := f.Series.Values
	part, ok := change(v, f.At, quiet)
	whole, known := change(all, i, quiet)
	return !ok || !known || whole <= wholeFell*part
}

// whole is the sentence that says what the series all, of the project name,
// did over the span of f, one of its parts, and why f is not to be told when
// it is a fall the project did not have. kept keeps the project's number apart,
// days what each day of it adds up.
func (f Finding) whole(all store.Series, name string, kept counter, days int) (says, untold string) {
	i := int(f.Day.Sub(all.First) / (24 * time.Hour))
	if i < 0 || i >= len(all.Values) || all.Values[i] <= f.Series.Values[f.At]/allLeast {
		return "", ""
	}
	now := amount(all.Values[i], all.Unit)
	if f.Days == 0 && !f.Up && !f.lowToo(all.Values, i) {
		// "Weekly fees of Aave V3 at its lowest in a year" was, in the
		// user's words, "only telling half of the truth": Aave V4 had grown.
		return "", fmt.Sprintf("%s as a whole, of which it is a part, had %s and is at no such low", name, now)
	}
	told := func() string { return kept.on(now, all.Day(i), days) }
	c, ok := change(all.Values, i, f.Days)
	if f.Days == 0 || !ok {
		return fmt.Sprintf(" %s as a whole, of which it is a part, had %s.", name, told()), ""
	}
	if !f.Up && c > wholeFell*f.Change {
		return "", fmt.Sprintf("%s as a whole, of which it is a part, went %s, and not %s", name, signed(c), signed(f.Change))
	}
	return fmt.Sprintf(" %s as a whole, of which it is a part, had %s, %s.", name, told(), signed(c)), ""
}
