// Package events reads what happened on Ethereum's chains, one event an
// item, the news that starts on chain rather than in somebody's words:
// the hacks and exploits DefiLlama lists on Ethereum and the chains that
// run on it, each with what was lost, where and how, and the protocols
// DefiLlama lists anew there with real money in them, see listings.go.
// A list of events is a source of its own,
// store.KindEvents, which the app adds by itself and Tim can remove. It
// is one more kind read through sources.Reader, as the decision record
// 2026-12-09-sources-read-through-one-interface.md lays a kind out.
//
// The reader asks only the host it knows, at an address it holds, so a
// source or an answer can never point it at a host of somebody else's
// choosing. Every answer is untrusted: it is read by a parser made for
// it, held to a size, and fuzzed.
package events

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The addresses of DefiLlama's hacks: the page a person reads, which is
// the source's address, and the answer the reader reads, the whole list,
// open to anyone with no key.
const (
	Hacks    = "https://defillama.com/hacks"
	hacksAPI = "https://api.llama.fi/hacks"
)

// lists are the lists of events the reader knows, by their address.
var lists = map[string]string{Hacks: "DefiLlama hacks", Listings: "DefiLlama new listings"}

// Starting is the lists of events the app reads from its first
// collection on. One the app did not read before is added by itself.
func Starting() []store.Source {
	return []store.Source{{Kind: store.KindEvents, Address: Hacks}, {Kind: store.KindEvents, Address: Listings}}
}

// Known says the reader knows the list at address.
func Known(address string) bool {
	_, ok := lists[address]
	return ok
}

// Recognise knows a list of events by its page, "" for any other link.
func Recognise(link string) (string, error) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" {
		return "", nil
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	if address := "https://" + host + strings.TrimRight(u.Path, "/"); Known(address) {
		return address, nil
	}
	return "", nil
}

// Title is the list's name, its address for a list the reader does not
// know.
func Title(address string) string {
	return cmp.Or(lists[address], address)
}

// Page is the list's own page, "" for a list the reader does not know.
func Page(address string) string {
	if Known(address) {
		return address
	}
	return ""
}

// Lag is the days DefiLlama lists a hack after it happened, at the most
// the reader waits for: a hack is dated by its day, and listed hours or
// days later, so a read takes the hacks of the window's first day and the
// Lag days before it. The collection drops one it has seen before. The
// list of 16 December 2026 has a hack of the 6th after one of the 11th,
// listed 5 days late at the least, so a week leaves room.
const Lag = 7

// Floor is the least a hack must have cost, in dollars, to be news. A
// hack of a few thousand dollars is somebody's bad day and no story. One
// whose loss is not known yet is read, since it may be the largest.
const Floor = 100_000

// Reader reads the lists of events.
type Reader struct {
	Client *http.Client
	// Now is the time the list is read at, time.Now when nil.
	Now func() time.Time
}

func (r Reader) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// Remap is how long the reader keeps the chains on Ethereum it read
// before it asks DefiLlama for them again. A new layer 2 is rare, and
// the list of every chain is large.
const Remap = 7 * 24 * time.Hour

// cursor is where the next read carries on: the validators of the list of
// hacks, and the chains that run on Ethereum, as DefiLlama said when it
// was asked.
type cursor struct {
	sources.Validators
	Chains []string  `json:"chains,omitempty"`
	Asked  time.Time `json:"asked,omitzero"`
	// Listed is when the list of protocols was last read, see Relist.
	Listed time.Time `json:"listed,omitzero"`
}

func parseCursor(s string) cursor {
	c := cursor{Validators: sources.ParseValidators(s)}
	var raw cursor
	if s != "" && json.Unmarshal([]byte(s), &raw) == nil && len(raw.Chains) <= sources.MaxChains {
		c.Chains, c.Asked, c.Listed = raw.Chains, raw.Asked, raw.Listed
	}
	return c
}

func (c cursor) String() string {
	b, _ := json.Marshal(c)
	return string(b)
}

// Read reads a list of events, see hackItems and listedItems. Both hold only
// what happened on Ethereum, its layer 2s and the chains on them, and
// start Lag days before the window's first day. An unchanged list costs
// nothing. The chains on Ethereum are asked for once in Remap. A read that
// cannot learn them uses those it learned before, and with none it fails,
// since an event is news only on Ethereum.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	call := sources.Call{Address: hacksAPI}
	switch req.Source.Address {
	case Hacks:
	case Listings:
		call = sources.Call{Address: protocolsAPI, Most: maxIndex}
	default:
		return sources.Result{}, fmt.Errorf("the app does not read %q", req.Source.Address)
	}
	cur := parseCursor(req.Source.Cursor)
	now := r.now()
	if len(cur.Chains) == 0 || now.Sub(cur.Asked) >= Remap {
		chains, err := r.chains(ctx)
		switch {
		case err == nil:
			// Events left out before may be on a chain that is new to the
			// list, so the whole list is read again.
			cur = cursor{Chains: chains, Asked: now}
		case len(cur.Chains) == 0:
			return sources.Result{Cursor: req.Source.Cursor}, fmt.Errorf("the app could not learn which chains run on Ethereum: %w", err)
		}
	}
	if req.Source.Address == Listings {
		// The list of every protocol is one answer of about 10 MB that
		// cannot be asked in parts, so it is read once in Relist, not at
		// every collection, see Relist.
		if !cur.Listed.IsZero() && !cur.Listed.After(now) && now.Sub(cur.Listed) < Relist {
			return sources.Result{Cursor: cur.String(), Unchanged: true}, nil
		}
		cur.Listed = now
	}
	call.Validators = cur.Validators
	ans, err := sources.Fetch(ctx, r.Client, call)
	if err != nil {
		return sources.Result{Cursor: req.Source.Cursor}, err
	}
	if ans.Unchanged {
		return sources.Result{Cursor: cur.String(), Unchanged: true}, nil
	}
	since := req.Since.UTC()
	from := time.Date(since.Year(), since.Month(), since.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -Lag)
	var items []store.Item
	if req.Source.Address == Listings {
		items, err = listedItems(ans.Body, cur.Chains, from)
	} else {
		items, err = hackItems(ans.Body, cur.Chains, from)
	}
	if err != nil {
		return sources.Result{Cursor: req.Source.Cursor}, err
	}
	cur.Validators = ans.Validators
	return sources.Result{Items: items, Cursor: cur.String()}, nil
}

// hackItems are the hacks DefiLlama listed from the day from on, the newest
// first, on the chains on Ethereum and none under Floor.
func hackItems(doc []byte, chains []string, from time.Time) ([]store.Item, error) {
	all, err := ParseHacks(doc)
	if err != nil {
		return nil, err
	}
	var items []store.Item
	for _, h := range all {
		if h.At.Before(from) || h.Lost != nil && *h.Lost < Floor || !slices.ContainsFunc(h.Chains, func(c string) bool { return slices.Contains(chains, c) }) {
			continue
		}
		items = append(items, h.Item())
	}
	return items, nil
}

// chainsAPI is DefiLlama's index of everything it lists, which says of
// each chain the chain it runs on, open to anyone with no key. It is
// about 9 MB, so it is read once in Remap, and up to maxIndex, which
// also holds its list of every protocol, about 10 MB.
const (
	chainsAPI = "https://api.llama.fi/config"
	maxIndex  = 32 << 20
)

// chains asks DefiLlama which chains run on Ethereum.
func (r Reader) chains(ctx context.Context) ([]string, error) {
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: chainsAPI, Most: maxIndex})
	if err != nil {
		return nil, err
	}
	return sources.ParseChains(ans.Body)
}

// Hack is one hack of DefiLlama's list, as the reader keeps it.
type Hack struct {
	Name string
	// At is the day it happened, at its start in UTC.
	At time.Time
	// Lost is what was taken, in dollars, nil when it is not known yet,
	// and Returned what came back, nil for nothing or not known.
	Lost, Returned *float64
	Chains         []string
	// How is what kind of flaw it was and the technique, Target what was
	// hit, a DeFi protocol or a chain, and Bridge says it was a bridge.
	How    []string
	Target string
	Bridge bool
	Text   string
	// Whole is all of Text, which is its start.
	Whole string
	// page is DefiLlama's page of what was hacked, see page.
	page string
}

// The most a list can hold, and the most chains one hack names.
const (
	MaxHacks  = 10_000
	maxChains = 20
)

// ErrNotAList is an answer that is not DefiLlama's list of hacks.
var ErrNotAList = errors.New("the answer is not a list of hacks")

// llamaHack is one hack as DefiLlama's /hacks gives it.
type llamaHack struct {
	Date           *int64   `json:"date"`
	Name           string   `json:"name"`
	Classification *string  `json:"classification"`
	Technique      *string  `json:"technique"`
	Amount         *float64 `json:"amount"`
	Chain          []string `json:"chain"`
	BridgeHack     bool     `json:"bridgeHack"`
	TargetType     *string  `json:"targetType"`
	ReturnedFunds  *float64 `json:"returnedFunds"`
	DefillamaID    *string  `json:"defillamaId"`
	Description    *string  `json:"description"`
}

// ParseHacks reads DefiLlama's list of hacks, the newest first. A hack
// with no name or no day, or a day that is no day, is left out, and so
// is a number that is no amount.
func ParseHacks(doc []byte) ([]Hack, error) {
	d := json.NewDecoder(bytes.NewReader(doc))
	var raw []llamaHack
	if err := d.Decode(&raw); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotAList, err)
	}
	if d.More() {
		return nil, ErrNotAList
	}
	if len(raw) > MaxHacks {
		raw = raw[:MaxHacks]
	}
	out := make([]Hack, 0, len(raw))
	for _, r := range raw {
		name := sources.Plain(r.Name, sources.MaxTitle)
		// A date before 2010 or after the year 3000 is no hack's.
		if name == "" || r.Date == nil || *r.Date < 1_262_304_000 || *r.Date > 32_503_680_000 {
			continue
		}
		at := time.Unix(*r.Date, 0).UTC()
		h := Hack{Name: name, At: time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC),
			Lost: dollars(r.Amount), Returned: dollars(r.ReturnedFunds), Bridge: r.BridgeHack,
			Target: plain(r.TargetType, 60), Text: plain(r.Description, sources.MaxText-200), Whole: plain(r.Description, sources.MaxUncut)}
		for _, c := range r.Chain {
			if c := sources.Plain(c, 60); c != "" && !slices.Contains(h.Chains, c) && len(h.Chains) < maxChains {
				h.Chains = append(h.Chains, c)
			}
		}
		for _, w := range []*string{r.Classification, r.Technique} {
			if w := plain(w, 80); w != "" && w != "Unknown" && !slices.Contains(h.How, w) {
				h.How = append(h.How, w)
			}
		}
		h.page = page(plain(r.DefillamaID, 120), name)
		out = append(out, h)
	}
	slices.SortStableFunc(out, func(a, b Hack) int { return b.At.Compare(a.At) })
	return out, nil
}

// plain is a text DefiLlama gave, made plain and held to most runes, ""
// for none.
func plain(s *string, most int) string {
	if s == nil {
		return ""
	}
	return sources.Plain(*s, most)
}

// dollars is an amount DefiLlama gave, nil for none, for one below zero
// and for one too large to be any hack's.
func dollars(x *float64) *float64 {
	if x == nil || !(*x >= 0 && *x < 1e12) {
		return nil
	}
	return x
}

// slug is what DefiLlama names a protocol or a chain by in an address.
// One the reader builds an address from must be one, so an answer can
// never lead the link anywhere but DefiLlama's own pages.
var slug = regexp.MustCompile(`^[a-z0-9][a-z0-9.+()_-]{0,79}$`)

// isSlug says s is a slug, and holds no "..", which would take the
// address up out of the page it names.
func isSlug(s string) bool { return slug.MatchString(s) && !strings.Contains(s, "..") }

// page is DefiLlama's page of what was hacked, "" for none: a chain's page
// for a chain it names by "chain#", a protocol's for a protocol it names
// by "parent#", and for one it names by a number the protocol's page by
// its name, which is the slug of 603 of the 610 protocols it numbers. A
// hack with no ID is of something DefiLlama has no page of.
func page(id, name string) string {
	if c, ok := strings.CutPrefix(id, "chain#"); ok && isSlug(c) {
		return "https://defillama.com/chain/" + c
	}
	if p, ok := strings.CutPrefix(id, "parent#"); ok && isSlug(p) {
		return "https://defillama.com/protocol/" + p
	}
	if id == "" || strings.Trim(id, "0123456789") != "" {
		return ""
	}
	s := strings.ToLower(strings.Join(strings.Fields(name), "-"))
	if !isSlug(s) {
		return ""
	}
	return "https://defillama.com/protocol/" + url.PathEscape(s)
}

// Item is the hack as an item: what was hacked, for how much and where in
// its title, and in its text what kind of flaw it was, what came back and
// DefiLlama's account of it.
func (h Hack) Item() store.Item {
	title := h.Name + " hacked"
	if h.Lost != nil {
		title += ": " + Money(*h.Lost) + " lost"
	}
	if len(h.Chains) > 0 {
		title += " on " + strings.Join(h.Chains, " and ")
	}
	var says []string
	if len(h.How) > 0 {
		says = append(says, "What failed: "+strings.Join(h.How, ", ")+".")
	}
	if h.Target != "" {
		says = append(says, "What was hit: "+h.Target+".")
	}
	if h.Bridge {
		says = append(says, "It was a bridge.")
	}
	if h.Returned != nil && *h.Returned > 0 {
		says = append(says, Money(*h.Returned)+" came back.")
	}
	all := strings.Join(append(slices.Clone(says), h.Whole), " ")
	if h.Text != "" {
		says = append(says, h.Text)
	}
	link := cmp.Or(h.page, Hacks)
	it := store.Item{
		ID:    sources.ItemID("hack", h.At.Format(time.DateOnly), h.Name),
		At:    h.At,
		URL:   link,
		Title: sources.Plain(title, sources.MaxTitle),
		Text:  sources.Plain(strings.Join(says, " "), sources.MaxText),
		Uncut: sources.Plain(all, sources.MaxUncut),
		Kind:  "event",
	}
	is := slices.Concat([][2]string{{"what was hit", h.Target}}, each("hacked on", h.Chains), each("what failed", h.How))
	if h.Lost != nil {
		is = append(is, [2]string{"lost in a hack", Money(*h.Lost)})
	}
	if h.Returned != nil && *h.Returned > 0 {
		is = append(is, [2]string{"came back after a hack", Money(*h.Returned)})
	}
	it.Given = given(it, h.Name, is)
	return it
}

// given is what a list says of one thing, each what is said of it and what that is, as
// the item it tells. What the item's words leave out is not kept, see store.Given.
func given(it store.Item, of string, is [][2]string) []store.Given {
	var out []store.Given
	for _, x := range is {
		out = append(out, store.Given{Of: of, What: x[0], Is: x[1], To: it.At})
	}
	return store.GivenIn(it.Title+"\n"+it.Text, out)
}

// each is what said once of each of several.
func each(what string, several []string) [][2]string {
	var out [][2]string
	for _, x := range several {
		out = append(out, [2]string{what, x})
	}
	return out
}

// Money is an amount in dollars as a person reads it, "$157,000".
func Money(x float64) string { return "$" + num.Thousands(int(math.Round(x))) }
