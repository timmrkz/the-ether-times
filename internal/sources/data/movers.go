package data

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/store"
)

// A finding of a chain's transactions was read with the fees and trades
// of its apps alone, so the drafts of Arbitrum One's fall of 51 % and
// Ink's rise of 30 % only said the number again, report of 21 December
// 2026, issue 344. growthepie says which apps made the transactions, and
// how every other chain moved over the same days, so research can say
// whether the news is the chain's own: on 16 December Arbitrum One's
// transactions fell with Base's and Robinhood Chain's.

// The addresses movers reads besides growthepie's index and its
// fundamentals of the last 90 days, and the page that shows the apps.
const (
	growthepieApps     = "https://api.growthepie.com/v1/apps/app_overview_7d.json"
	growthepieProjects = "https://api.growthepie.com/v1/labels/projects_filtered.json"
	growthepieAppsPage = growthepiePages + "/applications"
)

// alikeLeast is the least another chain moved the same way to be named,
// or half of what the finding's own chain did when that is less: value
// secured is news at 4 % in a week, and a chain's transactions vary by a
// few per cent in any week.
const alikeLeast = 0.10

// appsBehind is how long before growthepie's week of the apps ends a
// finding may be and still be read with them: weeks that end further
// apart may have moved in opposite ways. Base's transactions were down 24 %
// to 15 December 2026 and up 13 % to the 20th.
const appsBehind = 4 * 24 * time.Hour

// A moved is how the movers of a kind of place are read: the kind of
// growthepie's fundamentals its number is, and the apps' share of it, a
// column of growthepieApps, with what the column counts and its unit. A
// number no column of the apps tells, like value secured, has none.
type moved struct{ kind, apps, what, unit string }

// movedKinds is how the movers of each kind of place of growthepie and
// ETHBEAT are read. What moves a chain's gas, and the price of it, is
// the gas its apps pay for.
var movedKinds = map[string]moved{
	"txcount":          {"txcount", "txcount", "Transactions", Count},
	"daa":              {"daa", "daa", "Active addresses", Count},
	"fees":             {"fees", "gas_fees_eth", "Gas fees paid", ETH},
	"txcosts":          {"txcosts", "gas_fees_eth", "Gas fees paid", ETH},
	"throughput":       {"throughput", "gas_fees_eth", "Gas fees paid", ETH},
	"stables_mcap":     {"stables_mcap", "stables_balance_usd", "Stablecoins held", USD},
	"tvl":              {kind: "tvl"},
	"app_revenue":      {kind: "app_revenue"},
	"project-activity": {"txcount", "txcount", "Transactions", Count},
	"project-tvs":      {kind: "tvl"},
}

// ethbeatChains is the key growthepie gives a chain whose ID on ETHBEAT
// is another.
var ethbeatChains = map[string]string{
	"mantapacific": "manta",
	"nova":         "arbitrum_nova",
	"plumenetwork": "plume",
	"polygon-pos":  "polygon_pos",
	"roninnetwork": "ronin",
	"zksync2":      "zksync_era",
}

// movers is what growthepie says behind the finding it of the chain of
// that key: the apps whose part of the number changed the most in the
// last 7 days, for the chains whose apps it knows, and the other chains
// whose number moved the same way over the finding's own days. Each is a
// page of its own, on the page of growthepie that shows it, and is left
// out when its answers cannot be read. The answers are untrusted, read
// by code made for them.
func movers(fetch func(address string, most int64) ([]byte, error), kind, chain string, it store.Item) []store.Linked {
	m, ok := movedKinds[kind]
	if !ok {
		return nil
	}
	asks := []string{growthepieMaster, growthepieQuarter}
	if m.apps != "" {
		asks = append(asks, growthepieApps, growthepieProjects)
	}
	bodies := make([][]byte, 4)
	var wg sync.WaitGroup
	for i, address := range asks {
		wg.Go(func() {
			if body, err := fetch(address, growthepieMost); err == nil {
				bodies[i] = body
			}
		})
	}
	wg.Wait()
	names := chainNames(bodies[0])
	name := cmp.Or(names[chain], keyName(chain, "_"))
	var out []store.Linked
	if text := appsText(m, bodies[2], bodies[3], chain, name, it.At); text != "" {
		out = append(out, store.Linked{URL: growthepieAppsPage, Title: "The apps that moved " + name + " on growthepie", Text: text})
	}
	if text := alikeText(m, bodies[1], names, chain, it); text != "" {
		out = append(out, store.Linked{URL: growthepieKinds[m.kind].page(chain), Title: "The other chains beside " + name + " on growthepie", Text: text})
	}
	return out
}

// chainNames is the name of each chain in growthepie's index, by its key.
func chainNames(doc []byte) map[string]string {
	var v struct {
		Chains map[string]struct {
			Name string `json:"name"`
		} `json:"chains"`
	}
	out := map[string]string{}
	if doc == nil || json.Unmarshal(doc, &v) != nil {
		return out
	}
	for key, c := range v.Chains {
		if name := clip(c.Name); name != "" {
			out[key] = name
		}
	}
	return out
}

// keyName is a key as a name, its words split at sep: aerodrome-finance
// as Aerodrome Finance.
func keyName(key, sep string) string {
	var words []string
	for _, w := range strings.Split(key, sep) {
		if r := []rune(w); len(r) > 0 {
			words = append(words, strings.ToUpper(string(r[:1]))+string(r[1:]))
		}
	}
	return clip(strings.Join(words, " "))
}

// growthepieTable is an answer of growthepie's in columns: the names of
// the columns, then a row of values each.
type growthepieTable struct {
	Data struct {
		Types []string `json:"types"`
		Rows  [][]any  `json:"data"`
	} `json:"data"`
	Updated string `json:"last_updated_utc"`
}

// readTable reads doc and where each of columns stands in its rows, and
// false when it has not all of them.
func readTable(doc []byte, columns ...string) (t growthepieTable, at []int, ok bool) {
	if doc == nil || json.Unmarshal(doc, &t) != nil {
		return t, nil, false
	}
	for _, c := range columns {
		i := slices.Index(t.Data.Types, c)
		if i < 0 {
			return t, nil, false
		}
		at = append(at, i)
	}
	last := slices.Max(at)
	t.Data.Rows = slices.DeleteFunc(t.Data.Rows, func(r []any) bool { return len(r) <= last })
	return t, at, true
}

// appMoved is an app's part of a chain's number in the last 7 days and
// in the 7 before.
type appMoved struct {
	key         string
	now, before float64
}

// appsText says the breakdownApps apps of chain whose part of the number
// changed the most in the last 7 days, up or down, each with the 7 days
// before, and "" when growthepie knows none of its apps or its week is
// not the one of a finding of day, see appsBehind.
func appsText(m moved, doc, projects []byte, chain, name string, day time.Time) string {
	t, at, ok := readTable(doc, "owner_project", "origin_key", m.apps, "prev_"+m.apps)
	if !ok {
		return ""
	}
	if to, err := time.Parse(time.DateTime, t.Updated); err != nil || to.Sub(day) > appsBehind {
		return ""
	}
	var apps []appMoved
	var all appMoved
	for _, r := range t.Data.Rows {
		key, _ := r[at[0]].(string)
		on, _ := r[at[1]].(string)
		now, ok1 := r[at[2]].(float64)
		before, ok2 := r[at[3]].(float64)
		if key == "" || on != chain || !ok1 || !ok2 || now < 0 || before < 0 || now > maxValue || before > maxValue {
			continue
		}
		all.now, all.before = all.now+now, all.before+before
		apps = append(apps, appMoved{key, now, before})
	}
	if all.now <= 0 {
		return ""
	}
	slices.SortStableFunc(apps, func(a, b appMoved) int {
		return cmp.Compare(math.Abs(b.now-b.before), math.Abs(a.now-a.before))
	})
	about := appNames(projects)
	var b strings.Builder
	fmt.Fprintf(&b, "%s on %s by app in the last 7 days, against the 7 days before, for the apps growthepie knows", m.what, name)
	if m.apps != "daa" {
		// One address counts for every app it uses, so no sum of them says
		// how many there were.
		b.WriteString(", together " + amount(all.now, m.unit) + weekBefore(all.now, &all.before, m.unit))
	}
	b.WriteString(". The apps that changed the most, up or down:")
	for i, a := range apps[:min(len(apps), breakdownApps)] {
		fmt.Fprintf(&b, " %d. %s, %s", i+1, cmp.Or(about[a.key], keyName(a.key, "-")), amount(a.now, m.unit))
		if a.before > 0 {
			b.WriteString(weekBefore(a.now, &a.before, m.unit))
		} else {
			b.WriteString(", none the week before")
		}
		b.WriteString(".")
	}
	return b.String()
}

// appNames is what growthepie's list of projects calls each app, by its
// key, with what kind of app it is: Metric (Oracle).
func appNames(doc []byte) map[string]string {
	t, at, ok := readTable(doc, "owner_project", "display_name", "sub_category")
	out := map[string]string{}
	if !ok {
		return out
	}
	for _, r := range t.Data.Rows {
		key, _ := r[at[0]].(string)
		name, _ := r[at[1]].(string)
		kind, _ := r[at[2]].(string)
		if name = clip(name); name == "" {
			continue
		}
		if kind = clip(kind); kind != "" {
			name += " (" + kind + ")"
		}
		out[key] = name
	}
	return out
}

// movedDays is the days the move the finding it tells took, as its title
// says, and a week for one that names none, a record or a round number
// passed.
func movedDays(it store.Item) int {
	for _, m := range moves {
		if strings.HasSuffix(it.Title, " in "+m.name) {
			return m.days
		}
	}
	return week
}

// alikeText says which other chains' number moved the same way as
// chain's over the days of the finding it, the largest first, how many
// did and how many moved as much the other way, and "" when growthepie
// does not follow chain or its number stood still.
func alikeText(m moved, doc []byte, names map[string]string, chain string, it store.Item) string {
	var rows []growthepieRow
	if doc == nil || json.Unmarshal(doc, &rows) != nil {
		return ""
	}
	k := growthepieKinds[m.kind]
	byDay := map[string]map[string]float64{}
	for _, r := range rows {
		if r.Metric != growthepieMetrics[m.kind] || r.Value == nil || *r.Value < 0 || *r.Value > maxValue {
			continue
		}
		if byDay[r.Chain] == nil {
			byDay[r.Chain] = map[string]float64{}
		}
		byDay[r.Chain][r.Date] = *r.Value
	}
	days := movedDays(it)
	to := it.At.UTC()
	type other struct {
		name        string
		now, change float64
	}
	move := func(key string) (other, bool) {
		now, ok1 := weekly(byDay[key], to, k.flow)
		before, ok2 := weekly(byDay[key], to.AddDate(0, 0, -days), k.flow)
		if !ok1 || !ok2 || before <= 0 {
			return other{}, false
		}
		return other{cmp.Or(names[key], keyName(key, "_")), now, now/before - 1}, true
	}
	own, ok := move(chain)
	least := min(alikeLeast, math.Abs(own.change)/2)
	if !ok || math.Abs(own.change) < 0.01 {
		return ""
	}
	var alike []other
	of, against := 0, 0
	for key := range byDay {
		o, ok := move(key)
		if !ok || key == chain || growthepieSums[key] {
			continue
		}
		of++
		switch {
		case math.Abs(o.change) < least:
		case (o.change > 0) == (own.change > 0):
			alike = append(alike, o)
		default:
			against++
		}
	}
	if of == 0 {
		return ""
	}
	slices.SortFunc(alike, func(a, b other) int { return cmp.Or(cmp.Compare(b.now, a.now), cmp.Compare(a.name, b.name)) })
	way := "down"
	if own.change > 0 {
		way = "up"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s on %s against %s before, by growthepie's numbers: %s, %s. Of the %d other chains it follows, %d went %s by %s or more over the same days, and %d went the other way by as much.",
		k.name(own.name), to.Format("2 January 2006"), spanName(days), amount(own.now, k.unit), signed(own.change), of, len(alike), way, percent(least), against)
	if len(alike) > 0 {
		fmt.Fprintf(&b, " The largest that went %s too:", way)
	}
	for i, o := range alike[:min(len(alike), breakdownApps)] {
		fmt.Fprintf(&b, " %d. %s, %s, %s.", i+1, o.name, amount(o.now, k.unit), signed(o.change))
	}
	return b.String()
}

// weekly is a number on the day to as a finding of its kind tells it:
// the sum or the mean of the 7 days to it, by its flow, or the day's
// own, and false when a day of them is not known.
func weekly(byDay map[string]float64, to time.Time, flow string) (float64, bool) {
	if flow == "" {
		v, ok := byDay[to.Format(time.DateOnly)]
		return v, ok
	}
	sum := 0.0
	for i := range week {
		v, ok := byDay[to.AddDate(0, 0, -i).Format(time.DateOnly)]
		if !ok {
			return 0, false
		}
		sum += v
	}
	if flow == Mean {
		sum /= week
	}
	return sum, true
}
