package data

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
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

// Another chain moved the same way when it moved by alikeLeast, or by
// half of what the finding's own chain did when that is less, and by
// alikeFloor at the very least: value secured is news at 4 % in a week,
// and a chain's transactions vary by a few per cent in any week.
const (
	alikeLeast = 0.10
	alikeFloor = 0.03
)

// growthepie sums what its apps did over one week alone, its latest. A
// finding is read with them only when it is of a week that ends within
// appsApart of that one, and when the apps together moved the way the
// chain did by appsShare of it or more, as growth. Else they would give
// a reason for a move they had no part in: Arbitrum One's transactions
// were down 19 % to 19 December 2026 while those of its apps stood still
// in the week to the 21st.
const (
	appsApart = 2 * 24 * time.Hour
	appsShare = 0.5
)

// aboutMost is the most letters of what growthepie says of an app.
const aboutMost = 300

// A moved is how the movers of a kind of place are read: the kind of
// growthepie's fundamentals its number is, and the apps' share of it, a
// column of growthepieApps, with what the column counts and its unit. A
// number no column of the apps tells has none, like value secured, or
// the cost of a transaction and the gas used, which the fees paid do not
// say.
type moved struct{ kind, apps, what, unit string }

// movedKinds is how the movers of each kind of place of growthepie and
// ETHBEAT are read.
var movedKinds = map[string]moved{
	"txcount":          {"txcount", "txcount", "Transactions", Count},
	"daa":              {"daa", "daa", "Active addresses", Count},
	"fees":             {"fees", "gas_fees_eth", "Gas fees paid", ETH},
	"txcosts":          {kind: "txcosts"},
	"throughput":       {kind: "throughput"},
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
// that key: the apps whose part of the number changed the most, for a
// move of a week the apps had a part in, see appsApart, and the other
// chains whose number moved the same way over the finding's own days.
// Each is a page of its own, on the page of growthepie that shows it,
// and is left out when its answers cannot be read. The answers are untrusted, read
// by code made for them. The chains' days come with them, for sameDay.
func movers(fetch func(address string, most int64) ([]byte, error), kind, chain string, it store.Item) ([]store.Linked, chainsRead) {
	m, ok := movedKinds[kind]
	if !ok {
		return nil, chainsRead{}
	}
	days := movedDays(it)
	asks := []string{growthepieMaster, growthepieQuarter}
	if m.apps != "" && days == week {
		asks = append(asks, growthepieApps, growthepieProjects)
	}
	bodies := make([][]byte, 4)
	var wg sources.Group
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
	read := chainsRead{names: names, byDay: chainDays(m, bodies[1]), unit: growthepieKinds[m.kind].unit}
	all := chainMoves(m, read.byDay, it.At.UTC(), days)
	own, ok := all[chain]
	if !ok || math.Abs(own.change) < 0.01 {
		return nil, read
	}
	var out []store.Linked
	if text := appsText(m, bodies[2], bodies[3], chain, name, it.At, own.change); text != "" {
		out = append(out, store.Linked{URL: growthepieAppsPage, Title: "The apps on " + name + " on growthepie", Text: text})
	}
	if text := alikeText(m, all, names, chain, it.At.UTC(), days); text != "" {
		out = append(out, store.Linked{URL: growthepieKinds[m.kind].page(chain), Title: "The other chains beside " + name + " on growthepie", Text: text})
	}
	return out, read
}

// chainsRead is what movers read of every chain: its name and the days of
// its number, by its key, and the number's unit.
type chainsRead struct {
	names map[string]string
	byDay map[string]map[string]float64
	unit  string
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

// appMoved is an app's part of a chain's number in growthepie's latest
// week and in the one before.
type appMoved struct {
	key         string
	now, before float64
}

// appsText says the breakdownApps apps of chain whose part of the number
// changed the most in growthepie's latest week, up or down, each with
// the week before, and "" when growthepie knows none of its apps, or they
// did not move the chain, which changed by change in the week to the day
// at, see appsApart.
func appsText(m moved, doc, projects []byte, chain, name string, at time.Time, change float64) string {
	t, col, ok := readTable(doc, "owner_project", "origin_key", m.apps, "prev_"+m.apps)
	if !ok {
		return ""
	}
	// The week ends on the last whole day before the answer was made.
	updated, err := time.Parse(time.DateTime, t.Updated)
	to := day(updated).AddDate(0, 0, -1)
	if err != nil || to.Sub(day(at)).Abs() > appsApart {
		return ""
	}
	var apps []appMoved
	var all appMoved
	for _, r := range t.Data.Rows {
		key, _ := r[col[0]].(string)
		on, _ := r[col[1]].(string)
		now, ok1 := r[col[2]].(float64)
		before, ok2 := r[col[3]].(float64)
		if key == "" || on != chain || !ok1 || !ok2 || now < 0 || before < 0 || now > maxValue || before > maxValue {
			continue
		}
		all.now, all.before = all.now+now, all.before+before
		apps = append(apps, appMoved{key, now, before})
	}
	if all.now <= 0 || all.before <= 0 || math.Log(all.now/all.before)/math.Log1p(change) < appsShare {
		return ""
	}
	slices.SortStableFunc(apps, func(a, b appMoved) int {
		return cmp.Compare(math.Abs(b.now-b.before), math.Abs(a.now-a.before))
	})
	names, about := appNames(projects)
	var b strings.Builder
	fmt.Fprintf(&b, "%s on %s by app in the 7 days to %s, against the 7 days before, for the apps growthepie knows", m.what, name, to.Format("2 January 2006"))
	if m.apps != "daa" {
		// One address counts for every app it uses, so no sum of them says
		// how many there were.
		b.WriteString(", together " + amount(all.now, m.unit) + weekBefore(all.now, &all.before, m.unit))
	}
	b.WriteString(". The apps that changed the most, up or down:")
	for i, a := range apps[:min(len(apps), breakdownApps)] {
		fmt.Fprintf(&b, " %d. %s, %s", i+1, cmp.Or(names[a.key], keyName(a.key, "-")), amount(a.now, m.unit))
		if a.before > 0 {
			b.WriteString(weekBefore(a.now, &a.before, m.unit))
		} else {
			b.WriteString(", none the week before")
		}
		b.WriteString(".")
		if about[a.key] != "" {
			b.WriteString(" " + about[a.key])
		}
	}
	return b.String()
}

// nativeTransfers is growthepie's key for the plain transfers of ETH,
// which it lists among the apps as ETH.
const nativeTransfers = "eth"

// appNames is what growthepie's list of projects calls each app, by its
// key, and the first sentence of what it says of it. Its own kinds are
// not read: it calls the exchange Metric an oracle and Binance a
// decentralized exchange.
func appNames(doc []byte) (names, about map[string]string) {
	names, about = map[string]string{}, map[string]string{}
	t, at, ok := readTable(doc, "owner_project", "display_name", "description")
	if ok {
		for _, r := range t.Data.Rows {
			key, _ := r[at[0]].(string)
			name, _ := r[at[1]].(string)
			said, _ := r[at[2]].(string)
			names[key], about[key] = clip(name), firstSentence(said)
		}
	}
	names[nativeTransfers], about[nativeTransfers] = "Plain transfers of ETH", ""
	return names, about
}

// firstSentence is the first sentence of s, on one line, and "" when it
// is longer than aboutMost: half a sentence can say the opposite of the
// whole.
func firstSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.Index(s, ". "); i >= 0 {
		s = s[:i]
	}
	if s = strings.TrimSuffix(s, "."); s == "" || len([]rune(s)) > aboutMost {
		return ""
	}
	return s + "."
}

// movedDays is the days the move the finding it tells took, as its title
// says, and a week for one that names none, a record or a round number
// passed. The title of a row of a list goes on with what the list counts.
func movedDays(it store.Item) int {
	for _, m := range moves {
		if strings.HasSuffix(it.Title, " in "+m.name) || strings.Contains(it.Title, " % in "+m.name+" in ") {
			return m.days
		}
	}
	return week
}

// chainMoved is a chain's number on a day, and its change, a share.
type chainMoved struct {
	name        string
	now, change float64
}

// chainDays is the number of each chain in doc, growthepie's fundamentals
// of the last 90 days, by its key and the day.
func chainDays(m moved, doc []byte) map[string]map[string]float64 {
	var rows []growthepieRow
	byDay := map[string]map[string]float64{}
	if doc == nil || json.Unmarshal(doc, &rows) != nil {
		return byDay
	}
	for _, r := range rows {
		if r.Metric != growthepieMetrics[m.kind] || r.Value == nil || *r.Value < 0 || *r.Value > maxValue {
			continue
		}
		if byDay[r.Chain] == nil {
			byDay[r.Chain] = map[string]float64{}
		}
		byDay[r.Chain][r.Date] = *r.Value
	}
	return byDay
}

// chainMoves is how the number of each chain moved in the days to the day
// to, by its key, byDay as chainDays gives it.
func chainMoves(m moved, byDay map[string]map[string]float64, to time.Time, days int) map[string]chainMoved {
	out := map[string]chainMoved{}
	flow := growthepieKinds[m.kind].flow
	for key, values := range byDay {
		now, ok1 := weekly(values, to, flow)
		before, ok2 := weekly(values, to.AddDate(0, 0, -days), flow)
		if ok1 && ok2 && before > 0 {
			out[key] = chainMoved{now: now, change: now/before - 1}
		}
	}
	return out
}

// alikeText says which other chains of all moved the same way as chain
// in the days to the day to, the largest first, how many did and how
// many moved as much the other way, and "" when there is no other.
func alikeText(m moved, all map[string]chainMoved, names map[string]string, chain string, to time.Time, days int) string {
	k := growthepieKinds[m.kind]
	own := all[chain]
	least := max(alikeFloor, min(alikeLeast, math.Abs(own.change)/2))
	var alike []chainMoved
	of, against := 0, 0
	for key, o := range all {
		if key == chain || growthepieSums[key] {
			continue
		}
		of++
		switch {
		case math.Abs(o.change) < least:
		case (o.change > 0) == (own.change > 0):
			o.name = cmp.Or(names[key], keyName(key, "_"))
			alike = append(alike, o)
		default:
			against++
		}
	}
	if of == 0 {
		return ""
	}
	slices.SortFunc(alike, func(a, b chainMoved) int { return cmp.Or(cmp.Compare(b.now, a.now), cmp.Compare(a.name, b.name)) })
	way := "down"
	if own.change > 0 {
		way = "up"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s on %s against %s before, by growthepie's numbers: %s, %s. Of the %d other chains it follows, %d went %s by %s or more over the same days, and %d went the other way by as much.",
		k.name(cmp.Or(names[chain], keyName(chain, "_"))), to.Format("2 January 2006"), spanName(days), amount(own.now, k.unit), signed(own.change), of, len(alike), way, percent(least), against)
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
