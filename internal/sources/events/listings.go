package events

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The addresses of the protocols DefiLlama lists anew: the page a person
// reads, which is the source's address, and the answer the reader
// reads, every protocol DefiLlama lists with the day it listed it, open to
// anyone with no key.
const (
	Listings     = "https://defillama.com/recent"
	protocolsAPI = "https://api.llama.fi/protocols"
)

// Relist is how long the reader waits before it reads the list of every
// protocol again. The list is one answer of about 10 MB, about 2.5 MB
// as it comes, which DefiLlama gives in no parts, so it cannot be read a
// little at each collection, as the user asked of large reads on 19 and
// 21 December 2026. Read once a day it costs one download a day, and a
// protocol listed since is still in the window, which reaches Lag days
// back.
const Relist = 20 * time.Hour

// Locked is the least a protocol listed anew must hold on Ethereum and
// the chains on it, in dollars, to be news. DefiLlama lists about 50
// protocols a week, nearly all of them with nothing in them yet: of the
// 111 it listed from 7 to 21 December 2026, Obex alone held over $100
// million, $229 million on Ethereum, and one bridge more held over $10
// million.
const Locked = 10_000_000

// Listing is one protocol DefiLlama listed, as the reader keeps it.
type Listing struct {
	Name, Slug, Category string
	// At is when DefiLlama listed it, which may be long after it began,
	// zero for one it gives no day of, one of its oldest.
	At time.Time
	// Locked is what it holds by each key DefiLlama counts it under, in
	// dollars: the chains, and what it lent, staked or holds of its own
	// token, "Ethereum-borrowed" or "staking", which On leaves out.
	Locked map[string]float64
	// Site is the protocol's own site, "" for none.
	Site string
	// Handle is its account on X, "" for none.
	Handle string
	Text   string
	// Whole is all of Text, which is its start.
	Whole string
}

// The most protocols a list can hold, and the most chains one names.
const (
	MaxProtocols = 50_000
	maxLocked    = 200
)

// llamaProtocol is one protocol as DefiLlama's /protocols gives it.
type llamaProtocol struct {
	Name        string                     `json:"name"`
	Slug        *string                    `json:"slug"`
	Category    *string                    `json:"category"`
	URL         *string                    `json:"url"`
	Description *string                    `json:"description"`
	Twitter     *string                    `json:"twitter"`
	ListedAt    *int64                     `json:"listedAt"`
	ChainTvls   map[string]json.RawMessage `json:"chainTvls"`
}

// ParseListings reads DefiLlama's list of protocols, the newest listed
// first and those with no day last. A protocol with no name or no slug is
// left out, one with a day that is no day too, and so is a number that is
// no amount.
func ParseListings(doc []byte) ([]Listing, error) {
	d := json.NewDecoder(bytes.NewReader(doc))
	var raw []llamaProtocol
	if err := d.Decode(&raw); err != nil {
		return nil, fmt.Errorf("the answer is not a list of protocols: %w", err)
	}
	if d.More() {
		return nil, fmt.Errorf("the answer is not a list of protocols")
	}
	if len(raw) > MaxProtocols {
		raw = raw[:MaxProtocols]
	}
	out := make([]Listing, 0, len(raw))
	for _, r := range raw {
		name, slug := sources.Plain(r.Name, sources.MaxTitle), plain(r.Slug, 80)
		// A day before 2010 or after the year 3000 is no listing's.
		if name == "" || !isSlug(slug) || r.ListedAt != nil && (*r.ListedAt < 1_262_304_000 || *r.ListedAt > 32_503_680_000) {
			continue
		}
		var at time.Time
		if r.ListedAt != nil {
			at = time.Unix(*r.ListedAt, 0).UTC()
		}
		l := Listing{Name: name, Slug: slug, Category: plain(r.Category, 60), At: at,
			Locked: map[string]float64{}, Site: site(plain(r.URL, 200)), Text: plain(r.Description, sources.MaxText-400), Whole: plain(r.Description, sources.MaxUncut)}
		if h := plain(r.Twitter, 40); handle.MatchString(h) {
			l.Handle = h
		}
		// Only the keys that are chains on Ethereum count, see On, so
		// "Ethereum-borrowed", "staking" and the like, what was lent or
		// staked, never do.
		for chain, v := range r.ChainTvls {
			c := sources.Plain(chain, 60)
			if c == "" || len(l.Locked) >= maxLocked {
				continue
			}
			if x, err := strconv.ParseFloat(string(v), 64); err == nil && x >= 0 && x < 1e13 {
				l.Locked[c] = x
			}
		}
		out = append(out, l)
	}
	slices.SortStableFunc(out, func(a, b Listing) int { return b.At.Compare(a.At) })
	return out, nil
}

// handle is an account's name on X.
var handle = regexp.MustCompile(`^[A-Za-z0-9_]{1,15}$`)

// site is a protocol's own site when it is one a person can open, "" for
// any other.
func site(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" {
		return ""
	}
	return u.String()
}

// listedItems are the protocols DefiLlama listed from the day from on,
// the newest first, that hold Locked or more on the chains on Ethereum.
// An exchange's own wallets are no protocol on chain, so none is read.
func listedItems(doc []byte, chains []string, from time.Time) ([]store.Item, error) {
	all, err := ParseListings(doc)
	if err != nil {
		return nil, err
	}
	var items []store.Item
	for _, l := range all {
		if l.At.Before(from) {
			break
		}
		if l.Category == "CEX" || l.On(chains) < Locked {
			continue
		}
		items = append(items, l.Item(chains))
	}
	return items, nil
}

// On is what the protocol holds on the chains named, in dollars.
func (l Listing) On(chains []string) float64 {
	var sum float64
	for c, x := range l.Locked {
		if slices.Contains(chains, c) {
			sum += x
		}
	}
	return sum
}

// Item is the listing as an item: what was listed and with how much on
// which chains in its title, and in its text what kind of protocol it
// is, when it was listed, its site and DefiLlama's account of it.
func (l Listing) Item(chains []string) store.Item {
	// The chains that hold a tenth or more of it, the largest first, at
	// most three, name where it is.
	total := l.On(chains)
	var where []string
	for c, x := range l.Locked {
		if slices.Contains(chains, c) && x >= total/10 {
			where = append(where, c)
		}
	}
	slices.SortFunc(where, func(a, b string) int { return cmp.Or(cmp.Compare(l.Locked[b], l.Locked[a]), strings.Compare(a, b)) })
	where = where[:min(len(where), 3)]
	title := l.Name + " listed on DefiLlama with $" + num.Words(total) + " on " + strings.Join(where, " and ")
	says := []string{"Listed on DefiLlama on " + l.At.Format("2 January 2006") + "."}
	if l.Category != "" {
		says = append(says, "What it is: "+l.Category+".")
	}
	if l.Site != "" {
		says = append(says, "Its site: "+l.Site)
	}
	all := strings.Join(append(slices.Clone(says), l.Whole), " ")
	if l.Text != "" {
		says = append(says, l.Text)
	}
	it := store.Item{
		ID:    sources.ItemID("listed", l.Slug),
		At:    l.At,
		URL:   "https://defillama.com/protocol/" + url.PathEscape(l.Slug),
		Title: sources.Plain(title, sources.MaxTitle),
		Text:  sources.Plain(strings.Join(says, " "), sources.MaxText),
		Uncut: sources.Plain(all, sources.MaxUncut),
		Kind:  "event",
	}
	it.Given = given(it, l.Name, append([][2]string{
		{"value locked", "$" + num.Words(total)}, {"what it is", l.Category}, {"site", l.Site},
	}, each("runs on", where)...))
	return it
}
