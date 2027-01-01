package stories

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// Two pieces of news are at times two, however alike they read. A post on a
// whale who swapped 4,408 BTC and an article on another who sold 16,700 ETH
// stood in one story on 25 December 2026, and the email told them as one
// investor, issue 653. Words and meaning are nearly the same for any two
// whales, and nobody in the news has a name that would tell them apart.
//
// Somebody without a name is known by what they moved: every report of one
// wallet's 100,000 ETH says 100,000 ETH, or its worth. So two items that each
// tell of somebody unnamed and an amount, and share no amount and no address,
// are two things that happened, as two hacks DefiLlama lists are.
//
// A whale still at it is told of with new amounts each time, 3,914 BTC and
// three days later 4,408, and counts as another then. Two stories on one whale
// are a repeat, and one story on two whales is false.

// stranger is somebody an item tells of without a name, by what it says they
// moved: the amounts of its headline, all of its amounts, and the addresses.
type stranger struct {
	head, all []amount
	addresses []string
}

var (
	// strangers are who a headline names by what they are alone. Of a wallet
	// it says so itself, dormant or new, since Trump Media's wallet is Trump
	// Media's, and one the news only sends to is nobody's news. A hacker is
	// none: news of a hack names who was hacked. A buyer, a holder and an
	// investor are left out, since most headlines with one name somebody else.
	strangers     = regexp.MustCompile(`(?i)\b(?:whale|trader|borrower)\b|\bwallet \(?0x|(?:^|[^o] )\b(?:a|another|dormant|unlabell?ed|unknown|new|newly created|silent) (?:(?:bitcoin|ethereum|btc|eth) )?wallet\b`)
	strangerWords = []string{"whale", "trader", "borrower", "wallet"}
	// noStrangers are other things with such a word: an account that watches
	// whales, and what whales do as a crowd.
	noStrangers = regexp.MustCompile(`(?i)\bwhale (?:alerts?|shorts?|longs?|watch)\b|\bto (?:a|an|another) (?:new|unknown|unlabell?ed|dormant) wallet\b`)
	// addressStart is the start of an address, as posts cut it short.
	addressStart = regexp.MustCompile(`(?i)\b0x[0-9a-f]{4}`)
)

// strangerMoves is how large an amount is at least that somebody is known by.
// Smaller ones, 48 hours or 20 wallets, two reports share by chance.
const strangerMoves = 1000

// strangerIn is who the headline of it tells of without a name, a post's its
// first lines up to one with an amount, since "JUST IN:" tells of nobody, nil
// where it has no word for one or no amount.
func strangerIn(it store.Item) *stranger {
	head := cmp.Or(strings.TrimSpace(it.Title), runes.Prefix(strings.TrimSpace(it.Text), 300))
	// Nearly every headline has none of the words, and asking the patterns of
	// all of them made grouping a third slower.
	low := strings.ToLower(head)
	if !slices.ContainsFunc(strangerWords, func(w string) bool { return strings.Contains(low, w) }) {
		return nil
	}
	at := 0
	for line := range strings.Lines(head) {
		if at += len(line); len(strangerAmounts(line)) > 0 {
			break
		}
	}
	head = strings.ReplaceAll(head[:at], "\n", " ")
	if !strangers.MatchString(head) || !strangers.MatchString(noStrangers.ReplaceAllString(head, "")) {
		return nil
	}
	s := &stranger{head: strangerAmounts(head)}
	if len(s.head) == 0 {
		return nil
	}
	text := it.Title + "\n" + it.Text
	s.all = strangerAmounts(text)
	s.addresses = addressStart.FindAllString(strings.ToLower(text), -1)
	return s
}

// strangerAmounts is the amounts in text that somebody is known by.
func strangerAmounts(text string) []amount {
	text = link.ReplaceAllString(text, " ")
	return slices.DeleteFunc(amounts(text), func(a amount) bool { return a.percent || a.value < strangerMoves })
}

// is says o may be the same one: an amount one of them is known by is in the
// other's news too, as long or said shorter, or an address is.
func (s *stranger) is(o *stranger) bool {
	among := func(head, all []amount) bool {
		return slices.ContainsFunc(head, func(a amount) bool {
			return slices.ContainsFunc(all, func(b amount) bool {
				return same(a.value, b.value) && (shorterSaid(a.value, b.value) || shorterSaid(b.value, a.value))
			})
		})
	}
	return among(s.head, o.all) || among(o.head, s.all) ||
		slices.ContainsFunc(s.addresses, func(a string) bool { return slices.Contains(o.addresses, a) })
}

// happening is what an item tells of, as far as Go can tell two apart: an
// event, a hack DefiLlama lists once, or what a stranger did.
type happening struct {
	event bool
	who   *stranger
}

// happenings is what each of items tells of.
func happenings(items []store.Item) []happening {
	out := make([]happening, len(items))
	for i, it := range items {
		out[i] = happening{event: it.Kind == "event", who: strangerIn(it)}
	}
	return out
}

// apartFrom says h and o are two things that happened, whatever their words
// and their meaning say. One a key ties, a link to the other, is not asked.
func (h happening) apartFrom(o happening) bool {
	return h.event && o.event || h.who != nil && o.who != nil && !h.who.is(o.who)
}

// twoIn says an item of a and one of b, items by their places in tells, tell of
// two strangers, but for two a key ties, see ties.
func twoIn(tells []happening, keyed []map[int]bool, a, b []int) bool {
	return slices.ContainsFunc(b, func(j int) bool {
		return slices.ContainsFunc(a, func(i int) bool { return !keyed[i][j] && !tells[i].who.is(tells[j].who) })
	})
}

// OfAnother says a page tells of a stranger none of items tells of: each of
// them tells of one too, and of another. Research asks it, since a page on
// any whale reads as if it were about the story's.
func OfAnother(items []store.Item, title, text string) bool {
	who := strangerIn(store.Item{Title: title, Text: text})
	return who != nil && len(items) > 0 && !slices.ContainsFunc(items, func(it store.Item) bool {
		s := strangerIn(it)
		return s == nil || s.is(who)
	})
}
