package discover

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"

	"ethertimes/engine/num"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The field is who acts in Ethereum: the protocols that hold money on
// it, by DefiLlama's list of every protocol, the biggest first. After
// each collection the app looks for the free homes of the biggest it
// reads nothing of, their blog's feed and their Discourse forum, and
// reads each home it finds from the next collection on, on probation
// like any source: a story of it in a brief makes it active, none in
// store.ProbationBriefs briefs retires it, and Tim removes it as any
// other. Nothing is hidden or suggested first, as Tim chose on 21
// December 2026: what he picks for the brief is the test. See
// docs/decisions/2026-12-21-the-field-mapped.md.

// FieldList is DefiLlama's list of every protocol, open to anyone with
// no key, the one the data reader reads too.
const FieldList = "https://api.llama.fi/lite/protocols2"

// FieldLeast is the least a protocol holds on Ethereum, in dollars, to be
// on the field: 216 protocols of DefiLlama's list held $10 million or
// more on 21 December 2026, and 182 names once those of one maker are
// taken together.
const FieldLeast = 10_000_000

// FieldEvery is how often the list is read: once a day, like
// DefiLlama's own list of new protocols, see events.Relist. The app
// keeps the field it read until then, and reads it again after a
// restart.
const FieldEvery = 20 * time.Hour

// FieldHomes is how many names of the field each collection asks for
// their homes, the biggest first, side by side. The field fills a batch
// at every Collect, starting with the first, as Tim asked on 21 December
// 2026: the app is used several times a day, so no Collect has to do it
// all, and none has to wait for another day. 182 names take about 10
// collections.
const FieldHomes = 20

// GapDays is how far back the field looks for the makers research left
// a question open on, see gapMakers: the briefs of the last few days,
// where research has been at work.
const GapDays = 3 * 24 * time.Hour

// HomeAgain is how long a name asked for its homes waits to be asked
// again, so one with none is not asked every day.
const HomeAgain = 90 * 24 * time.Hour

// homeKey is how Data.Looked notes a name's domain asked for its homes.
func homeKey(site string) string { return "home of " + site }

// maxField is the most protocols the list may name, and maxFieldBytes
// how large it may be: about 7 MB and 7,000 protocols on 21 December
// 2026.
const (
	maxField      = 40_000
	maxFieldBytes = 64 << 20
)

// Actor is one name on the field: a maker of protocols, by DefiLlama's
// name for it, its own site, and what its protocols hold on Ethereum.
type Actor struct {
	Name   string
	Site   string
	Locked float64
}

type fieldList struct {
	Protocols []fieldRow `json:"protocols"`
	Parents   []struct {
		ID   string  `json:"id"`
		Name string  `json:"name"`
		URL  *string `json:"url"`
	} `json:"parentProtocols"`
	Chains []string `json:"chains"`
}

// fieldRow is one protocol of the list.
type fieldRow struct {
	Name     string  `json:"name"`
	Holds    float64 `json:"tvl"`
	URL      *string `json:"url"`
	Category *string `json:"category"`
	Parent   *string `json:"parentProtocol"`
	Chains   struct {
		Ethereum *struct {
			Now *float64 `json:"tvl"`
		} `json:"Ethereum"`
	} `json:"chainTvls"`
}

// readList reads DefiLlama's list of every protocol.
func readList(doc []byte) (v fieldList, err error) {
	d := json.NewDecoder(bytes.NewReader(doc))
	if err := d.Decode(&v); err != nil {
		return v, fmt.Errorf("the answer is not DefiLlama's list of protocols: %w", err)
	}
	if d.More() {
		return v, fmt.Errorf("the answer is not DefiLlama's list of protocols")
	}
	if n := max(len(v.Protocols), len(v.Parents), len(v.Chains)); n > maxField {
		return v, fmt.Errorf("it lists %d protocols, more than %d", n, maxField)
	}
	return v, nil
}

// ParseField reads DefiLlama's list of every protocol into the field:
// one name for the protocols of one maker, its parent in the list, with
// what they hold on Ethereum together, the biggest first. A name that
// holds less than FieldLeast, an exchange's own wallets, or one with no
// site a person can open is left out.
func ParseField(doc []byte) ([]Actor, error) {
	v, err := readList(doc)
	if err != nil {
		return nil, err
	}
	return v.field(), nil
}

// field is the field of the list, see ParseField.
func (v fieldList) field() []Actor {
	parents := map[string]Actor{}
	for _, p := range v.Parents {
		if name := sources.Plain(p.Name, sources.MaxTitle); name != "" && p.ID != "" {
			parents[p.ID] = Actor{Name: name, Site: openable(p.URL)}
		}
	}
	byName := map[string]*Actor{}
	var order []string
	for _, p := range v.Protocols {
		e := p.Chains.Ethereum
		if e == nil || e.Now == nil || *e.Now <= 0 || *e.Now > 1e13 || (p.Category != nil && *p.Category == "CEX") {
			continue
		}
		a := Actor{Name: sources.Plain(p.Name, sources.MaxTitle), Site: openable(p.URL)}
		key := a.Name
		if p.Parent != nil {
			if parent, ok := parents[*p.Parent]; ok {
				key, a.Name = *p.Parent, parent.Name
				a.Site = cmp.Or(parent.Site, a.Site)
			}
		}
		if a.Name == "" {
			continue
		}
		had := byName[key]
		if had == nil {
			had = &Actor{Name: a.Name}
			byName[key] = had
			order = append(order, key)
		}
		// The site of the parent, or else of the maker's biggest
		// protocol, speaks for all of them.
		if had.Site == "" || (a.Site != "" && *e.Now > had.Locked && p.Parent == nil) {
			had.Site = cmp.Or(a.Site, had.Site)
		}
		had.Locked += *e.Now
	}
	var out []Actor
	for _, key := range order {
		if a := byName[key]; a.Locked >= FieldLeast && a.Site != "" {
			out = append(out, *a)
		}
	}
	slices.SortStableFunc(out, func(a, b Actor) int { return cmp.Compare(b.Locked, a.Locked) })
	return out
}

// openable is the https address of a site a person can open, "" for any
// other.
func openable(s *string) string {
	if s == nil {
		return ""
	}
	u, err := url.Parse(strings.TrimSpace(*s))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || net.ParseIP(u.Hostname()) != nil {
		return ""
	}
	return "https://" + strings.ToLower(u.Host)
}

// domain is the name a maker owns of a host, by the list of public
// suffixes: app.sky.money and forum.sky.money are both sky.money's, and
// a project on a host where anyone may have a name, like a name.github.io,
// is its own. So is one on a gateway to ENS names, like
// tornadocash.eth.limo, which the list does not name.
func domain(host string) string {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || strings.Contains(host, "..") || net.ParseIP(host) != nil {
		return ""
	}
	d, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return ""
	}
	if gateways[d] && host != d && host != "www."+d {
		return host
	}
	return d
}

// gateways are the hosts that serve every ENS name as a name of their
// own, so a maker owns only its name there.
var gateways = map[string]bool{"eth.limo": true, "eth.link": true}

// domainOf is the domain of an address on the web, "" for none.
func domainOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return ""
	}
	return domain(u.Hostname())
}

// homePages are the places a maker's free news may live, by its domain: the
// page of its site, which may name its feed, its blog, and the hosts a
// Discourse forum of governance or research usually has.
func homePages(d string) []string {
	return []string{
		"https://" + d, "https://" + d + "/blog", "https://blog." + d,
		"https://forum." + d, "https://gov." + d, "https://governance." + d, "https://research." + d, "https://community." + d,
	}
}

// FieldResult is what one look at the field did.
type FieldResult struct {
	// Looked says the field was looked at: false when the look was
	// stopped.
	Looked bool
	// Names is how many names the field has, Asked how many of them were
	// asked for their homes, and Added the homes found and added.
	Names, Asked int
	Added        []store.Source
	// Faults are the faults of the app's own that ended the look at a name's
	// homes, by the name, for the app's log.
	Faults map[string]sources.Fault
	// LeftOut is each home found that was not added, with why: it gave
	// nothing in the last Read, or it writes in another language.
	LeftOut []LeftOut
}

// Field looks at the field after a collection: it reads the list, at
// most once in FieldEvery, and asks the FieldHomes biggest names the app
// reads nothing of on their own domain, and has not asked within
// HomeAgain, for their homes, side by side. Every home that gave an item
// in the last Read, in English, is added on probation, ByField, with why. A home of a
// domain the app has any source of, removed ones too, is never added, so
// one Tim removes stays removed. It runs only after a collection Tim
// pressed Collect for.
func (f *Finder) Field(ctx context.Context) (FieldResult, error) {
	var res FieldResult
	now := f.Store.Now()
	var looked map[string]time.Time
	have := map[string]bool{}
	f.Store.Read(func(d *store.Data) {
		looked = maps.Clone(d.Looked)
		for _, s := range d.Sources {
			if dm := domainOf(s.Address); dm != "" {
				have[dm] = true
			}
		}
		// A site Tim leaves out of the searches is left out here too.
		for _, site := range d.Excluded.Leave(sources.Retellers) {
			if dm := domain(site); dm != "" {
				have[dm] = true
			}
		}
	})
	field, err := f.theField(ctx, now)
	if err != nil {
		return res, err
	}
	res.Names = len(field)
	var left []Actor
	seen := map[string]bool{}
	for _, a := range field {
		dm := domainOf(a.Site)
		if dm == "" || have[dm] || seen[dm] {
			continue
		}
		if at, ok := looked[homeKey(dm)]; ok && now.Sub(at) < HomeAgain {
			continue
		}
		seen[dm] = true
		left = append(left, a)
	}
	// A maker research left a question open on in the last few days is
	// asked first, since its own page is where the answer most often
	// is, see gapMakers. Only when more names are left than one look
	// asks are the briefs read for it, and only those of GapDays.
	if len(left) > FieldHomes {
		briefs, err := f.briefsFrom(now.Add(-GapDays))
		if err != nil {
			return res, err
		}
		left = gapsFirst(left, gapMakers(kept(briefs, now)))
	}
	ask := left[:min(len(left), FieldHomes)]
	found := make([][]home, len(ask))
	done, faults := make([]bool, len(ask)), make([]*sources.Fault, len(ask))
	var wg sync.WaitGroup
	for i := range ask {
		wg.Go(func() {
			// A fault in what one name's homes answer leaves out that name
			// alone. It counts as asked, or the biggest names, asked first,
			// would hold up the rest of the field at every Collect.
			defer func() {
				if raised := recover(); raised != nil {
					fault := sources.Caught(raised)
					found[i], done[i], faults[i] = nil, true, &fault
				}
			}()
			found[i], done[i] = f.homesOf(ctx, ask[i])
		})
	}
	wg.Wait()
	stopped := ctx.Err() != nil
	err = f.Store.Update(func(d *store.Data) error {
		// What the app has is read again here, since Find sources or Tim
		// may have added a source while the homes were asked.
		all := make([]store.Source, 0, len(d.Sources))
		for _, s := range d.Sources {
			all = append(all, *s)
		}
		known := kinds{f.Kinds}.known(all)
		if d.Looked == nil {
			d.Looked = map[string]time.Time{}
		}
		for i, a := range ask {
			if !done[i] {
				continue
			}
			res.Asked++
			if faults[i] != nil {
				if res.Faults == nil {
					res.Faults = map[string]sources.Fault{}
				}
				res.Faults[a.Name] = *faults[i]
			}
			d.Looked[homeKey(domainOf(a.Site))] = now
			for _, h := range found[i] {
				src := h.Source
				key := keyOf(src.Kind, src.Address)
				if known[key] {
					continue
				}
				known[key] = true
				if h.why != "" {
					res.LeftOut = append(res.LeftOut, LeftOut{Source: src, Failed: []string{h.why}})
					continue
				}
				src.ID, src.State, src.Added, src.Since = d.NewID(), store.Probation, now, now
				d.Sources = append(d.Sources, &src)
				res.Added = append(res.Added, src)
			}
		}
		forget(d.Looked, now)
		return nil
	})
	res.Looked = !stopped
	return res, err
}

// theField is the field as the list said it at most FieldEvery ago,
// read again when older, or when the app has not read it since it
// started.
func (f *Finder) theField(ctx context.Context, now time.Time) ([]Actor, error) {
	f.fieldMu.Lock()
	defer f.fieldMu.Unlock()
	if err := f.readField(ctx, now); err != nil {
		return nil, err
	}
	return f.field, nil
}

// readField reads the list where what the app has of it is too old, with
// fieldMu held.
func (f *Finder) readField(ctx context.Context, now time.Time) error {
	if f.listed != nil && now.Sub(f.fieldRead) < FieldEvery {
		return nil
	}
	answer, err := sources.Fetch(ctx, f.Client, sources.Call{Address: f.fieldList(), Most: maxFieldBytes})
	if err != nil {
		return fmt.Errorf("DefiLlama's list of protocols could not be read: %w", err)
	}
	list, err := readList(answer.Body)
	if err != nil {
		return err
	}
	f.field, f.listed, f.fieldRead = list.field(), list.pages(), now
	return nil
}

// fieldList is the address of the list, FieldList unless a test serves
// its own.
func (f *Finder) fieldList() string { return cmp.Or(f.FieldList, FieldList) }

// home is a source found at a home of a name of the field, and why it is
// not worth adding, "" when it is, see Finder.newest.
type home struct {
	store.Source
	why string
}

// homesOf asks the homes of one name of the field what kind of source
// each is, through the kinds that probe, and reads each source found
// once, from Read back. A page of the maker's own site that names its
// feed speaks for the maker, wherever the feed is. Each source is said
// once, at the first home that gave it. done is false when the look was
// stopped before it was through, so the name is asked again.
func (f *Finder) homesOf(ctx context.Context, a Actor) (out []home, done bool) {
	dm := domainOf(a.Site)
	seen := map[string]bool{}
	why := fmt.Sprintf("Home of %s, which holds $%s on Ethereum", a.Name, num.Words(a.Locked))
	for _, link := range homePages(dm) {
		if ctx.Err() != nil {
			return nil, false
		}
		src, _, _ := f.ask(ctx, Site{Site: dm, Link: link, Weight: 2, By: ByField, Why: why})
		if src == nil || seen[keyOf(src.Kind, src.Address)] {
			continue
		}
		seen[keyOf(src.Kind, src.Address)] = true
		_, _, _, not := f.newest(ctx, *src)
		if ctx.Err() != nil {
			return nil, false
		}
		out = append(out, home{Source: *src, why: not})
	}
	return out, true
}

// gapsFirst is field with the names of makers, by makerKey, first, each
// part in the order it had.
func gapsFirst(field []Actor, makers map[string]bool) []Actor {
	if len(makers) == 0 {
		return field
	}
	var first, rest []Actor
	for _, a := range field {
		if makes(a, makers) {
			first = append(first, a)
		} else {
			rest = append(rest, a)
		}
	}
	return append(first, rest...)
}

// makes says a name of the field is one of makers: its own name, a name
// it starts with, like Lido for Lido Liquid Staking, or the name its
// domain spells, like sky for sky.money.
func makes(a Actor, makers map[string]bool) bool {
	name := makerKey(a.Name)
	for m := range makers {
		if name == m || strings.HasPrefix(name, m+" ") {
			return true
		}
	}
	label, _, _ := strings.Cut(domainOf(a.Site), ".")
	return label != "" && makers[label]
}
