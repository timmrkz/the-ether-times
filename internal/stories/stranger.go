package stories

import (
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
// are two things that happened, as two hacks DefiLlama lists are. Of the 40
// such pairs that stood in one story from 14 to 26 December 2026 it holds 23
// apart. Two of them may be of one wallet all the same, Aave's borrower on the
// 17th and the thief of Binance on the 15th, each told of on two days with
// other amounts. Two stories on one whale are a repeat Tim can merge, and one
// story on two whales is false.

// stranger is somebody an item tells of without a name, by what it says they
// moved: the amounts of its headline, all of its amounts, and the addresses.
type stranger struct {
	head, all []amount
	addresses []string
}

var (
	// strangers are who a headline names by what they are alone. A hacker is
	// none: news of a hack names who was hacked.
	strangers = regexp.MustCompile(`(?i)\b(?:whale|wallet|address|trader|investor|buyer|holder|borrower)\b`)
	// kindsOfWallet are wallets that are a product or a place, and nobody.
	kindsOfWallet = regexp.MustCompile(`(?i)\b(?:hot|cold|hardware|smart|web3|crypto) wallet\b`)
	// addressStart is the start of an address, as posts cut it short.
	addressStart = regexp.MustCompile(`(?i)\b0x[0-9a-f]{4}`)
)

// strangerMoves is how large an amount is at least that somebody is known by.
// Smaller ones, the 40 of 40 days, two reports share by chance.
const strangerMoves = 1000

// strangerIn is who the headline of it, or the start of a post, tells of
// without a name, nil where it has no word for one or no amount.
func strangerIn(it store.Item) *stranger {
	head := it.Title
	if strings.TrimSpace(head) == "" {
		head = runes.Prefix(it.Text, 300)
	}
	// Nearly every headline names none, so that is asked first.
	if !strangers.MatchString(head) {
		return nil
	}
	head = withoutLinks(head)
	if !strangers.MatchString(kindsOfWallet.ReplaceAllString(head, "")) {
		return nil
	}
	moved := func(text string) []amount {
		return slices.DeleteFunc(amounts(text), func(a amount) bool { return a.percent || a.value < strangerMoves })
	}
	s := &stranger{head: moved(head)}
	if len(s.head) == 0 {
		return nil
	}
	text := it.Title + "\n" + it.Text
	for _, l := range it.Linked {
		text += "\n" + l.Title + "\n" + l.Text
	}
	s.all = moved(withoutLinks(text))
	s.addresses = addressStart.FindAllString(strings.ToLower(text), -1)
	return s
}

func withoutLinks(text string) string { return strings.TrimSpace(link.ReplaceAllString(text, " ")) }

// is says o may be the same one: an amount one of them is known by is in the
// other's news too, or an address is.
func (s *stranger) is(o *stranger) bool {
	among := func(head, all []amount) bool {
		return slices.ContainsFunc(head, func(a amount) bool { return holds(all, a) })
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
