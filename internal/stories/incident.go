package stories

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// What comes of an event is told in other words than the event. On 26 December
// 2026 "Manta Pacific restarts block output" and "Bithumb Halts MANTA Transfers"
// were two stories, and so were the theft at Coinbase and the 604,000 USDC of it
// that Bybit froze, issue 659. The user merged both by hand, after the app had
// researched and drafted each twice. Their meaning is 0.69 to 0.80 alike, where a
// theme is, and a theme ties only to a story's first item, see Plan, or the
// news of every whale would be one. A name they share says as little alone:
// tried on the briefs of 12 to 27 December, 3 or 4 of 12 such ties were right.
//
// Together they are plenty. Two headlines that tell of the same kind of incident,
// something taken or something stopped, at the same name, and are alike in
// meaning as a theme is, are of one incident. On the briefs of 10 to 27 December
// this ties the two stories the user merged, two more that stood apart, and
// nothing that is other news. Of the pairs a name and a kind alone would tie, the
// nearest wrong one is 0.62 alike, two thefts at one exchange. Two flaws of one
// project that shared no more than the words CVE and API were 0.69, so those two
// are no names here, and neither is Christmas Eve, the day of two thefts.

// incident is what a headline says happened: of which kinds, the names it has,
// and of those the ones it says were stopped, see haltedIn. The zero incident is
// none.
type incident struct {
	kinds         kindOfIncident
	names, halted []string
}

type kindOfIncident uint8

const (
	taken kindOfIncident = 1 << iota
	stopped
	// leaked is data taken, not money. A headline that tells of it tells of no
	// theft, since the same company may have had both.
	leaked
)

// incidentWords are the first letters of the words a headline tells of an
// incident with. That something is down says it of a price too, so it is none.
var incidentWords = []struct {
	kind   kindOfIncident
	begins []string
}{
	{taken, strings.Fields("hack exploit heist theft thieves thief breach attack drain stole siphon compromise")},
	{stopped, strings.Fields("halt outage offline interrupt resum restart stall paus reopen")},
	{leaked, strings.Fields("data leak")},
}

// GeneralNames are words a name may be made of that say nothing of which
// news a text is about.
var GeneralNames = func() map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(`
		ethereum eth ether bitcoin btc crypto defi web3 ai us u.s usd eu uk u.k l1 l2 l2s tvl amm dao nft nfts stablecoin stablecoins
		ethereumfndn token tokens bridge protocol network chain layer finance foundation labs builder wallet exchange market mainnet
		january february march april may june july august september october november december
		jan feb mar apr jun jul aug sep sept oct nov dec utc
		monday tuesday wednesday thursday friday saturday sunday today day week month daily weekly monthly fully value cve api christmas eve
		the this that and for with from now new why
		update updated breaking alert exclusive news`) {
		out[w] = true
	}
	return out
}()

// incidentsOf is the incident each of items tells of. A word of a headline is a
// name when the items that tell of one write it with a capital inside a
// sentence, where a headline of its own writes every word with one, and hardly
// ever small.
func incidentsOf(items []store.Item) []incident {
	out := make([]incident, len(items))
	capital, small := map[string]int{}, map[string]int{}
	for i, it := range items {
		if it.Kind == "finding" || it.Code {
			continue
		}
		head := headOf(it)
		if out[i].kinds = incidentKinds(head); out[i].kinds == 0 {
			continue
		}
		// What DefiLlama's list says was hacked is a name for certain.
		if what, _, ok := listedOn(it); ok {
			capital[strings.ToLower(bareName(what))] = math.MaxInt32
		}
		inside := false
		for w := range strings.FieldsSeq(it.Text) {
			r, _ := utf8.DecodeRuneInString(bareName(w))
			switch low := strings.ToLower(bareName(w)); {
			case unicode.IsLower(r):
				small[low]++
			case inside && unicode.IsUpper(r):
				capital[low]++
			}
			inside = (unicode.IsLower(r) || inside) && !endsPart(w)
		}
	}
	for i := range out {
		if out[i].kinds != 0 {
			head := headOf(items[i])
			out[i].names = incidentNames(head, out[i].kinds, func(low string) bool { return capital[low] > 3*small[low] })
			out[i].halted = haltedIn(head, out[i].names)
		}
	}
	return out
}

// headOf is the headline of it, without its links, and of a post the start of
// its text. Its first line alone often names nobody yet, "JUST IN:".
func headOf(it store.Item) string {
	head := strings.TrimSpace(it.Title)
	if head == "" {
		head = runes.Prefix(strings.TrimSpace(it.OneLine()), 300)
	}
	return link.ReplaceAllString(head, " ")
}

// incidentKinds is what kinds of incident head tells of.
func incidentKinds(head string) kindOfIncident {
	var kinds kindOfIncident
	for w := range wordsOfHead(head) {
		low := strings.ToLower(w)
		for _, k := range incidentWords {
			if slices.ContainsFunc(k.begins, func(b string) bool { return strings.HasPrefix(low, b) }) {
				kinds |= k.kind
			}
		}
	}
	if kinds&leaked != 0 {
		kinds &^= taken
	}
	return kinds
}

// incidentNames is the names in head, each once and in small letters. The chain
// something was taken on is no name of what was hit, but one that stopped is.
func incidentNames(head string, kinds kindOfIncident, name func(low string) bool) []string {
	var out []string
	for w := range wordsOfHead(head) {
		low := strings.ToLower(w)
		if r, _ := utf8.DecodeRuneInString(w); !unicode.IsUpper(r) && !unicode.IsDigit(r) || !name(low) ||
			GeneralNames[low] || slices.Contains(out, low) ||
			kinds&stopped == 0 && slices.Contains(chainWords, low) || incidentKinds(w) != 0 {
			continue
		}
		out = append(out, low)
	}
	return out
}

// haltedIn is those of names that head says were stopped: the ones after the
// word for it, up to where it tells what else happened, the BLUR of "Coinbase
// Halts BLUR Trading" and no Bithumb in "Manta Pacific Halts Blocks as Bithumb
// Freezes MANTA Transfers".
func haltedIn(head string, names []string) []string {
	var out []string
	after := false
	for w := range wordsOfHead(head) {
		low := strings.ToLower(w)
		switch {
		case incidentKinds(w)&stopped != 0:
			after = true
		case slices.Contains(clauseStarts, low):
			after = false
		case after && slices.Contains(names, low):
			out = append(out, low)
		}
	}
	return out
}

// clauseStarts are the words that begin what else a headline tells.
var clauseStarts = strings.Fields("after as amid while following when because over before until")

// chainWords are the names of the chains, see plainChains.
var chainWords = strings.Split(strings.ToLower(plainChains+"|"+wordChains), "|")

// wordsOfHead is the words of head, the two of Christmas-Day apart, without
// the marks around them.
func wordsOfHead(head string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for w := range strings.FieldsFuncSeq(head, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("-–—/", r) }) {
			if strings.HasPrefix(w, "#") {
				continue
			}
			if w = bareName(w); w != "" && !yield(w) {
				return
			}
		}
	}
}

// oneIncident is whether the items at i and j of all tell of one incident, by
// their headlines: of one kind, and every name of one is in the other, so
// CertiK's word on two thefts makes them no one. A headline that names a victim
// more, one another headline tells of without this one, is of two: "Panoptic
// and EVAA Lose $1.5M in Twin Exploits" would join the two. Neither is one that
// says something else was stopped: an outage at Coinbase is not its halt of
// BLUR.
func oneIncident(all []incident, i, j int) bool {
	a, b := all[i], all[j]
	kinds := a.kinds & b.kinds
	if kinds == 0 {
		return false
	}
	if len(a.names) > len(b.names) {
		a, b = b, a
	}
	in := func(names []string) func(string) bool {
		return func(n string) bool { return slices.Contains(names, n) }
	}
	if len(a.names) == 0 || slices.ContainsFunc(a.names, func(n string) bool { return !in(b.names)(n) }) {
		return false
	}
	return !slices.ContainsFunc(b.names, func(n string) bool {
		return !in(a.names)(n) && (kinds&stopped != 0 && in(b.halted)(n) || slices.ContainsFunc(all, func(o incident) bool {
			return o.kinds&kinds != 0 && in(o.names)(n) && !slices.ContainsFunc(a.names, in(o.names))
		}))
	})
}
