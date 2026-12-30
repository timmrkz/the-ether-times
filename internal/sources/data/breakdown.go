package data

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A finding says a number moved, and the drafts said no more than that:
// Fraxtal's transactions rose, and research went looking on the web for
// why, read pages about Solana, Abstract and tokenized stocks, and found
// nothing, report of 19 December 2026, issue 344. DefiLlama says which
// apps of a chain took the fees and the trades of the week, Frax Swap's
// fees up 141 % on Fraxtal, and what a protocol is, its category and
// whose it is. Breakdown reads that for research, as the first page of a
// data story, see research.Run.Numbers and the decision record of 20
// December 2026, so its facts are noted with their words like any page's.
// A spike of the base fee is read with its hours, see spike.go, and
// with what took the gas of its blocks, see trace.go.

// The addresses Breakdown reads of DefiLlama, each with the chain or the
// protocol in it, and the pages of DefiLlama that show what they say.
const (
	llamaChainFees = "https://api.llama.fi/overview/fees/%s?excludeTotalDataChart=true&excludeTotalDataChartBreakdown=true"
	llamaChainDexs = "https://api.llama.fi/overview/dexs/%s?excludeTotalDataChart=true&excludeTotalDataChartBreakdown=true"
	llamaChainPage = "https://defillama.com/chain/%s"
)

// breakdownApps is how many apps of a chain the breakdown names, the
// most fees or trades of the week first: five tell what moved a chain,
// the rest are its long tail.
const breakdownApps = 5

// breakdownChain is a chain's or a project's name as a growthepie or
// ETHBEAT place gives it, which DefiLlama takes as its own lower case
// key: fraxtal, arbitrum, zksync era. Anything else is no chain to ask.
var breakdownChain = regexp.MustCompile(`^[a-z0-9][a-z0-9 ._-]{0,39}$`)

// llamaKeys is what DefiLlama calls a chain whose key on growthepie, or
// on ETHBEAT for a chain growthepie does not follow, is another. It
// answers 500 for a key it does not know, so research of World Chain's
// rise of 27 % went without its apps, report of 22 December 2026. The
// keys are those of the live chains that have numbers there, asked of
// DefiLlama that day.
var llamaKeys = map[string]string{
	"bobanetwork":    "boba",
	"cronoszkevm":    "cronos zkevm",
	"derivev3":       "derive v3",
	"immutablezkevm": "immutable zkevm",
	"lighter":        "zklighter",
	"orderly":        "orderly network",
	"polygon_pos":    "polygon",
	"worldchain":     "world chain",
	"xlayer":         "x layer",
}

// llamaChain is what DefiLlama calls the chain growthepie knows by key.
func llamaChain(key string) string {
	return cmp.Or(llamaKeys[key], strings.ReplaceAll(key, "_", " "))
}

// Behind is what the dashboards say behind the number of a finding: how it
// moved, day by day, the pages to read, and Project, whose chain or
// protocol it is, Frax of Fraxtal, which the news may name in its place.
type Behind struct {
	Course  Course
	Project string
	Pages   []store.Linked
	// Who is who made the number move, in whole sentences with the numbers,
	// accounts and contracts by their address cut short, as people write
	// them: for the drafts as it stands, see store.Research.Who. Nobody is
	// what there was to see where it was looked for whole and nobody worth
	// naming did: many small accounts, or a contract nothing has a name for.
	// Both are empty where the app has nowhere to look, or a source did not
	// answer.
	Who, Nobody string
	// Senders is how reading the chain's own blocks ended, for the log, see
	// senders, empty when there was no chain to read.
	Senders string
	// Gave is what of it a tool would say too, by AskedAs, so research does not
	// read it twice.
	Gave map[string]Answer
}

// breakdownOf is what the dashboards say behind the number of the finding
// it: its course, see Course, for every chart the reader knows, and a
// page for each place that says it, the first to be read first: for a
// finding of a chain of growthepie or ETHBEAT, who made its transactions,
// from its own blocks, see senders, the apps that moved
// the number and the other chains that moved the same way on growthepie,
// see movers, then the apps that took the most fees and trades of the
// week on DefiLlama, for a finding of a protocol of DefiLlama, what the
// protocol is, for one of a kind of DEX, what the DEX is that moved it, see
// kindMoved, and for a finding of the base fee of ultrasound.money,
// the hours of a spike, see spikeBreakdown. There is none when the
// finding is of none of them, or when a site knows nothing of it, as
// DefiLlama of most chains of ETHBEAT, for which it answers 500, or its
// answer could not be read: a breakdown is more to read, and research
// goes on without it as it went before. The answers are untrusted, read
// by code made for them, and each page is text a person can check on the
// link it gives. now is when they are asked.
func breakdownOf(ctx context.Context, client *http.Client, it store.Item, now time.Time) Behind {
	if it.Kind != "finding" {
		return Behind{}
	}
	kind, subject, _ := strings.Cut(it.Place, "/")
	subject, rest, _ := strings.Cut(subject, "/")
	u, err := url.Parse(it.URL)
	if err != nil {
		return Behind{}
	}
	host := strings.TrimPrefix(u.Hostname(), "www.")
	m := askedOf(it)
	m.now = now
	row := false
	if host == "defillama.com" && rest != "" {
		if k, s, ok := protocolOfRow(kind, rest); ok {
			kind, subject, rest, row = k, s, "", true
		}
	}
	most := anyMost(ctx, client)
	fetch := once(func(address string) ([]byte, error) { return most(address, breakdownMost) })
	if host == "defillama.com" && kind == "dexs-kinds" && rest != "" {
		c, who, got := kindMoved(fetch, most, rest, m)
		return Behind{Course: c, Who: who, Project: got.project, Pages: got.pages}
	}
	var course Course
	var got looked
	var sent sendersSaid
	var how string
	// The days are asked for beside the pages, so research waits for the
	// slowest answer and not for one more.
	atOnce(func() {
		switch {
		case row && m.row:
			course = rowCourse(fetch, kind, subject, m)
		case rest == "" && !row:
			course = courseOf(fetch, host, kind, subject, m)
		}
		// The course says on which day the number moved, so whose blocks
		// to read.
		if rest == "" && (host == "growthepie.com" || host == "ethbeat.org") {
			sent, how = senders(ctx, client, fetch, host, kind, subject, m, course)
		}
	}, func() {
		if subject != "" {
			got = behindOf(ctx, client, fetch, most, host, kind, subject, m)
		}
	})
	if too := sameDay(got.chains, got.chain, course); too != "" {
		course.Text = strings.TrimSpace(course.Text + " " + too)
	}
	return Behind{Course: course, Project: got.project, Pages: append(page(sent.page, sent.page.Text != ""), got.pages...), Senders: how, Who: sent.who, Nobody: sent.nobody, Gave: got.gave(sent, how, day(m.at))}
}

// protocolOfRow is the finding of one row of a list of DefiLlama as one
// of that row's protocol: its kind and its slug, which DefiLlama makes
// from the name the list shows. The list of kinds or of categories has no
// protocol in its rows. Titan Builder's 236 % was found in the list of
// fees, so research read nothing of what it is or of its days, report of
// 24 December 2026.
func protocolOfRow(list, name string) (kind, subject string, ok bool) {
	switch list {
	case "fees-list", "fees-category":
		kind = "protocol-fees"
	case "dexs-list", "dexs-kind":
		kind = "protocol-volume"
	default:
		return "", "", false
	}
	subject = slugOf(name)
	return kind, subject, slug.MatchString(subject)
}

// rowCourse is the course of a protocol's number in a list of Ethereum, by
// its days on Ethereum alone, as DefiLlama has them for each chain: those of
// Midas are of six, and of its 244 % of 28 December 2026 one day had made most.
func rowCourse(fetch func(string) ([]byte, error), kind, subject string, m asked) Course {
	list := "fees"
	if kind == "protocol-volume" {
		list = "dexs"
	}
	body, err := fetch(splitAddress(list, subject))
	if err != nil {
		return Course{}
	}
	s, err := parseSplit(body, []string{"Ethereum"})
	if err != nil {
		return Course{}
	}
	return courseOfDays(Daily(s.days, USD), m)
}

// summaryOf is the address of what DefiLlama says of a protocol, for a
// place of that kind.
func summaryOf(kind, subject string) string {
	if kind == "protocol-volume" {
		return protocolAddress("dexs", subject)
	}
	return protocolAddress("fees", subject)
}

// once is fetch with each address asked once, however many read its
// answer: the days of a protocol stand in the answer that says what it is.
func once(fetch func(string) ([]byte, error)) func(string) ([]byte, error) {
	var mu sync.Mutex
	asked := map[string]func() ([]byte, error){}
	return func(address string) ([]byte, error) {
		mu.Lock()
		ask, ok := asked[address]
		if !ok {
			ask = sync.OnceValues(func() ([]byte, error) { return fetch(address) })
			asked[address] = ask
		}
		mu.Unlock()
		return ask()
	}
}

// looked is what the pages of a breakdown are made from: the pages, the
// project, see Behind, and for a finding of a chain its key on growthepie
// and what movers read there of every chain.
type looked struct {
	pages          []store.Linked
	project, chain string
	chains         chainsRead
	// moved and apps are those of pages two tools of a chain give.
	moved, apps []store.Linked
}

// gave is what the tools of a chain would say, for those that were read: sent,
// how and at are of its blocks, see senders.
func (l looked) gave(sent sendersSaid, how string, at time.Time) map[string]Answer {
	if l.chain == "" {
		return nil
	}
	out := map[string]Answer{}
	of := Thing{Chain, l.chain, chainCalled(l.chain)}
	put := func(tool string, a Answer) {
		if a.Outcome == Said {
			out[AskedAs(tool, of)] = whose(a, of)
		}
	}
	put(whoMovedTool, sent.answer(how, at))
	put(movedWithTool, pagesSaid(l.moved, growthepie.Name, at))
	put(appsTool, pagesSaid(l.apps, llama.Name, at))
	return out
}

// behindOf is the pages of breakdownOf for a finding of that kind and
// subject on that host.
func behindOf(ctx context.Context, client *http.Client, fetch func(string) ([]byte, error), most func(string, int64) ([]byte, error), host, kind, subject string, m asked) looked {
	switch {
	case host == "growthepie.com" || (host == "ethbeat.org" && strings.HasPrefix(kind, "project-")):
		key := strings.ToLower(subject)
		if host == "ethbeat.org" {
			key = cmp.Or(ethbeatChains[key], key)
		}
		chain := llamaChain(key)
		if !breakdownChain.MatchString(chain) {
			return looked{}
		}
		// growthepie and DefiLlama are asked at once, so research waits
		// for the slower.
		out := looked{chain: key}
		atOnce(func() { out.moved, out.chains = movers(most, kind, key, m) }, func() {
			l, project, ok := chainBreakdown(fetch, chain, chainCalled(key), day(m.now).AddDate(0, 0, -llamaLag))
			out.apps, out.project = page(l, ok), project
		})
		out.pages = slices.Concat(out.moved, out.apps)
		return out
	case host == "ultrasound.money" && kind == "base_fee":
		return looked{pages: page(spikeBreakdown(fetch, tracing(ctx, client), m.at))}
	case host == "defillama.com" && (kind == "protocol-fees" || kind == "protocol-volume"):
		if !slug.MatchString(subject) {
			return looked{}
		}
		body, err := fetch(summaryOf(kind, subject))
		if err != nil {
			return looked{}
		}
		l, project, ok := protocolBreakdown(body, subject)
		return looked{pages: page(l, ok), project: project}
	}
	return looked{}
}

// page is l as the pages of a breakdown, none when it could not be read.
func page(l store.Linked, ok bool) []store.Linked {
	if !ok {
		return nil
	}
	return []store.Linked{l}
}

// askers is how Breakdown asks a source within ctx: get with a GET and
// post with a POST of JSON, each answer held to breakdownMost.
func askers(ctx context.Context, client *http.Client) (func(string) ([]byte, error), func(string, []byte) ([]byte, error)) {
	get := func(address string) ([]byte, error) {
		ans, err := sources.Fetch(ctx, client, sources.Call{Address: address, Most: breakdownMost})
		return ans.Body, err
	}
	post := func(address string, body []byte) ([]byte, error) {
		ans, err := sources.Fetch(ctx, client, sources.Call{Method: http.MethodPost, Address: address, Header: http.Header{"Content-Type": {"application/json"}}, Body: body, Most: breakdownMost})
		return ans.Body, err
	}
	return get, post
}

// anyMost asks as askers does, with the most of the answer to read.
func anyMost(ctx context.Context, client *http.Client) func(string, int64) ([]byte, error) {
	return func(address string, most int64) ([]byte, error) {
		ans, err := sources.Fetch(ctx, client, sources.Call{Address: address, Most: most})
		return ans.Body, err
	}
}

// tracing is how spikeBreakdown asks what took the gas of blocks, within
// traceWait.
func tracing(ctx context.Context, client *http.Client) func() (func(string) ([]byte, error), func(string, []byte) ([]byte, error), func()) {
	return func() (func(string) ([]byte, error), func(string, []byte) ([]byte, error), func()) {
		within, stop := context.WithTimeout(ctx, traceWait)
		get, post := askers(within, client)
		return get, post, stop
	}
}

// breakdownMost is the most of an answer Breakdown reads: Ethereum's
// fees, the largest, are about 1.6 MB, the chains of ETHBEAT far less.
const breakdownMost = 4 << 20

// llamaApp is one app of a chain in DefiLlama's overview of its fees or
// its trades: what it took in the last 7 days and the 7 before.
type llamaApp struct {
	Name         string   `json:"displayName"`
	Category     string   `json:"category"`
	Parent       string   `json:"parentProtocol"`
	Total7d      *float64 `json:"total7d"`
	Total14dTo7d *float64 `json:"total14dto7d"`
}

// llamaOverview is DefiLlama's overview of a chain's fees or trades.
type llamaOverview struct {
	Chain        string     `json:"chain"`
	Total7d      *float64   `json:"total7d"`
	Total14dTo7d *float64   `json:"total14dto7d"`
	Protocols    []llamaApp `json:"protocols"`
}

// chainBreakdown is the apps of chain that took the most fees and
// trades in the last 7 days, each with the 7 days before, and the project
// the chain is of, see projectOf.
func chainBreakdown(fetch func(string) ([]byte, error), chain, called string, to time.Time) (page store.Linked, project string, ok bool) {
	key := url.PathEscape(chain)
	var kept parts
	var said []string
	name := ""
	asks := []struct{ address, what string }{
		{fmt.Sprintf(llamaChainFees, key), "Fees"},
		{fmt.Sprintf(llamaChainDexs, key), "Trading volume of the DEXs"},
	}
	// The two are asked at once, so research waits for the slower.
	bodies := make([][]byte, len(asks))
	var wg sources.Group
	for i, o := range asks {
		wg.Go(func() {
			if body, err := fetch(o.address); err == nil {
				bodies[i] = body
			}
		})
	}
	wg.Wait()
	for i, o := range asks {
		body := bodies[i]
		if body == nil {
			continue
		}
		var ov llamaOverview
		if json.Unmarshal(body, &ov) != nil {
			continue
		}
		if part := overviewText(&kept, ov, o.what, called, to); part != "" {
			said = append(said, part)
			name = cmp.Or(name, clip(ov.Chain))
			project = cmp.Or(project, projectOf(cmp.Or(name, chain), ov.Protocols))
		}
	}
	if len(said) == 0 {
		return store.Linked{}, "", false
	}
	name = cmp.Or(name, chain)
	return store.Linked{
		URL:   fmt.Sprintf(llamaChainPage, url.PathEscape(name)),
		Title: "The apps behind " + name + "'s fees and trades on DefiLlama",
		Text:  strings.Join(said, "\n"),

		Numbers: kept.numbers,
	}, project, true
}

// projectOf is the project a chain is of, by the apps on it: the first
// whose own project's name the chain's begins with, as Fraxtal's does with
// Frax Finance's Frax. News of Frax was why the token of Fraxtal jumped on
// 16 December 2026, and named no Fraxtal. "" when none does.
func projectOf(chain string, apps []llamaApp) string {
	for _, a := range apps {
		name := parentName(a.Parent)
		first, _, _ := strings.Cut(name, " ")
		if n := utf8.RuneCountInString(first); n >= projectLeast && n < utf8.RuneCountInString(chain) && strings.HasPrefix(strings.ToLower(chain), strings.ToLower(first)) {
			return name
		}
	}
	return ""
}

// projectLeast is the letters the first word of a project's name has at
// least to be looked for at the start of a chain's.
const projectLeast = 4

// overviewText is what one overview says: the chain's total of the last
// 7 days against the 7 before, then its breakdownApps largest apps the
// same way, with what kind of app each is and whose.
func overviewText(kept *parts, ov llamaOverview, what, called string, to time.Time) string {
	apps := slices.DeleteFunc(slices.Clone(ov.Protocols), func(a llamaApp) bool {
		return a.Total7d == nil || *a.Total7d <= 0 || clip(a.Name) == ""
	})
	if len(apps) == 0 {
		return ""
	}
	slices.SortStableFunc(apps, func(a, b llamaApp) int { return cmp.Compare(*b.Total7d, *a.Total7d) })
	var b strings.Builder
	chain := cmp.Or(clip(ov.Chain), "the chain")
	fmt.Fprintf(&b, "%s on %s %s", what, chain, store.Number{To: to, Days: week}.When())
	on := what + " on " + cmp.Or(called, chain)
	if ov.Total7d != nil {
		b.WriteString(": " + weekOf(kept.of(cmp.Or(called, chain), on), *ov.Total7d, ov.Total14dTo7d, USD, to, week))
	}
	b.WriteString(". The apps with the most:")
	for i, a := range apps[:min(len(apps), breakdownApps)] {
		fmt.Fprintf(&b, " %d. %s", i+1, clip(a.Name))
		var about []string
		if c := clip(a.Category); c != "" {
			about = append(about, c)
		}
		if p := parentName(a.Parent); p != "" && p != clip(a.Name) {
			about = append(about, "part of "+p)
		}
		if len(about) > 0 {
			b.WriteString(" (" + strings.Join(about, ", ") + ")")
		}
		b.WriteString(", " + weekOf(kept.of(clip(a.Name), on), *a.Total7d, a.Total14dTo7d, USD, to, week) + ".")
	}
	return b.String()
}

// weekOf is a week's total and how it compares with the week before it:
// "$4,152, $1,723 the week before, +141 %", or the total alone when the week
// before is not known or was nothing. of keeps the two apart, each of the days
// days to its last, 0 for what is held and not added up.
func weekOf(of counter, now float64, before *float64, unit string, to time.Time, days int) string {
	is := of.on(amount(now, unit), to, days)
	if before == nil || *before <= 0 {
		return is
	}
	is += ", " + of.on(amount(*before, unit), to.AddDate(0, 0, -week), days) + " the week before"
	if now / *before > weeksApart {
		return is
	}
	return is + ", " + signed(now / *before - 1)
}

// weeksApart is how many times the week before a week is where a percent says
// nothing any more: Sablier's trades on Arbitrum rose from $1,940 to $183
// million in the week to 28 December 2026, by 9,442,538 %.
const weeksApart = 100

// parentName is the name in DefiLlama's id of a protocol's parent,
// parent#frax-finance as Frax Finance.
func parentName(id string) string {
	p, ok := strings.CutPrefix(id, "parent#")
	if !ok || !slug.MatchString(p) {
		return ""
	}
	return keyName(p, "-")
}

// llamaSummary is what DefiLlama's summary of a protocol says of it.
type llamaSummary struct {
	Name        string   `json:"displayName"`
	Description string   `json:"description"`
	Category    string   `json:"category"`
	Parent      string   `json:"parentProtocol"`
	Chains      []string `json:"chains"`
	Total7d     *float64 `json:"total7d"`
	// Twitter is the protocol's account on X, as DefiLlama names it.
	Twitter string `json:"twitter"`
}

// protocolBreakdown is what a protocol is, as DefiLlama's summary says:
// its description, category, whose it is and the chains it runs on, and
// its account on X among the page's profiles, for Tags to suggest. project
// is whose it is.
func protocolBreakdown(body []byte, subject string) (page store.Linked, project string, ok bool) {
	var s llamaSummary
	if json.Unmarshal(body, &s) != nil {
		return store.Linked{}, "", false
	}
	name := clip(s.Name)
	if name == "" {
		return store.Linked{}, "", false
	}
	var b strings.Builder
	b.WriteString(name)
	if d := clipTo(s.Description, descriptionMost); d != "" {
		b.WriteString(": " + strings.TrimSuffix(d, ".") + ".")
	} else {
		b.WriteString(".")
	}
	if c := clip(s.Category); c != "" {
		b.WriteString(" DefiLlama counts it as " + c + ".")
	}
	if p := parentName(s.Parent); p != "" && p != name {
		project = p
		b.WriteString(" It is part of " + p + ".")
	}
	var chains []string
	for _, c := range s.Chains {
		if c = clip(c); c != "" && len(chains) < breakdownApps {
			chains = append(chains, c)
		}
	}
	if len(chains) > 0 {
		b.WriteString(" It runs on " + strings.Join(chains, ", "))
		if len(s.Chains) > len(chains) {
			fmt.Fprintf(&b, " and %d chains more", len(s.Chains)-len(chains))
		}
		b.WriteString(".")
	}
	var profiles []string
	if link, err := store.ProfileOf(store.PaidX, s.Twitter); err == nil {
		profiles = []string{link}
	}
	return store.Linked{
		URL:      llamaProtocolPage(subject),
		Title:    "What " + name + " is, on DefiLlama",
		Text:     b.String(),
		Profiles: profiles,
	}, project, true
}

// clipMost is the most letters of a name in an answer the breakdown
// says, and descriptionMost of a protocol's description.
const (
	clipMost        = 80
	descriptionMost = 400
)

// clip is a name from an answer on one line, at most clipMost letters.
func clip(s string) string { return clipTo(s, clipMost) }

// clipTo is s on one line, at most most letters.
func clipTo(s string, most int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > most {
		s = string(r[:most])
	}
	return s
}
